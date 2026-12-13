package localui

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"time"

	"canvasexpertse/internal/canvas"
	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/platform"
	"canvasexpertse/internal/workflow"
	"canvasexpertse/internal/workspace"
)

type workloadInput struct {
	key        string
	root       string
	config     domain.CourseConfig
	credential platform.Credential
}
type workloadReply struct {
	State      string                     `json:"state"`
	Snapshot   *workflow.WorkloadSnapshot `json:"snapshot,omitempty"`
	Previous   *workflow.WorkloadSnapshot `json:"previous,omitempty"`
	ReasonCode string                     `json:"reason_code,omitempty"`
}
type workloadFlight struct {
	done   chan struct{}
	cancel context.CancelFunc
	result workloadReply
}
type workloadCache struct {
	key        string
	generation uint64
	success    *workflow.WorkloadSnapshot
	saved      time.Time
	flight     *workloadFlight
}

func init() { register(page{Path: "/workload", Unlocked: true, Handle: (*Hub).serveWorkload}) }
func (h *Hub) workloadClock() time.Time {
	if h.workloadNow != nil {
		return h.workloadNow()
	}
	return time.Now()
}
func (h *Hub) workloadIdentity() (workloadInput, error) {
	if h.workloadIdentityFn != nil {
		return h.workloadIdentityFn()
	}
	if h.root == "" {
		return workloadInput{}, errors.New("setup")
	}
	root, err := filepath.Abs(h.root)
	if err != nil {
		return workloadInput{}, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return workloadInput{}, err
	}
	loc, _, _, err := inspectRulesLocation(root)
	if err != nil {
		return workloadInput{}, err
	}
	rules, err := filepath.Abs(loc.RulesRoot)
	if err != nil {
		return workloadInput{}, err
	}
	rules, err = filepath.EvalSymlinks(rules)
	if err != nil {
		return workloadInput{}, err
	}
	var cfg domain.CourseConfig
	if _, err = workspace.ReadTeacherDocument(root, "context/courses.md", &cfg); err != nil {
		return workloadInput{}, err
	}
	credential, err := h.loadSavedCredential()
	if err != nil {
		return workloadInput{}, err
	}
	client, err := canvas.New(credential.Origin, credential.Token)
	if err != nil {
		return workloadInput{}, err
	}
	configured, err := canvas.New(cfg.Instance, "validate-origin-only")
	if err != nil || client.Origin() != configured.Origin() {
		return workloadInput{}, errors.New("origin")
	}
	courses := []domain.Course{}
	for _, c := range cfg.Courses {
		if c.Current && c.Owner == "" {
			courses = append(courses, domain.Course{ID: c.ID, Nickname: c.Nickname})
		}
	}
	if len(courses) == 0 {
		return workloadInput{}, errors.New("setup")
	}
	locks, err := workspace.ReadScoringLocks(root)
	if err != nil {
		return workloadInput{}, err
	}
	data, err := json.Marshal(struct {
		Root, Rules, Origin, Fingerprint string
		Courses                          []domain.Course
		Locks                            workspace.ScoringLocks
	}{root, rules, client.Origin(), credentialFingerprint(credential), courses, locks})
	if err != nil {
		return workloadInput{}, err
	}
	sum := sha256.Sum256(data)
	return workloadInput{key: hex.EncodeToString(sum[:]), root: root, config: cfg, credential: credential}, nil
}
func (h *Hub) listWorkload(ctx context.Context, in workloadInput) (*workflow.WorkloadSnapshot, error) {
	if h.workloadListFn != nil {
		return h.workloadListFn(ctx, in)
	}
	client, err := canvas.New(in.credential.Origin, in.credential.Token)
	if err != nil {
		return nil, err
	}
	service := workflow.Service{Root: in.root, Client: client, Config: in.config}
	report, err := service.PullWorkWithOptions(ctx, "", "", workflow.PullWorkOptions{Session: true, List: true})
	return report.Workload, err
}
func (h *Hub) invalidateWorkloadLocked(key string) {
	c := &h.workload
	if c.key == key {
		return
	}
	c.generation++
	if c.flight != nil {
		c.flight.cancel()
	}
	c.key = key
	c.flight = nil
	c.success = nil
	c.saved = time.Time{}
}
func (h *Hub) serveWorkload(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	if len(q) > 1 || len(q["refresh"]) > 1 || (len(q) > 0 && (len(q["refresh"]) != 1 || q.Get("refresh") != "1")) {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(workloadReply{State: "unavailable", ReasonCode: "invalid_request"})
		return
	}
	input, err := h.workloadIdentity()
	if err != nil {
		h.mu.Lock()
		h.invalidateWorkloadLocked("")
		h.mu.Unlock()
		_ = json.NewEncoder(w).Encode(workloadReply{State: "unavailable", ReasonCode: "setup_unavailable"})
		return
	}
	h.mu.Lock()
	h.invalidateWorkloadLocked(input.key)
	c := &h.workload
	if c.flight == nil && q.Get("refresh") != "1" && c.success != nil && h.workloadClock().Sub(c.saved) < 5*time.Minute {
		snapshot := c.success
		h.mu.Unlock()
		_ = json.NewEncoder(w).Encode(workloadReply{State: "complete", Snapshot: snapshot})
		return
	}
	flight := c.flight
	if flight == nil {
		base := h.ctx
		if base == nil {
			base = context.Background()
		}
		ctx, cancel := context.WithTimeout(base, 40*time.Second)
		flight = &workloadFlight{done: make(chan struct{}), cancel: cancel}
		c.flight = flight
		generation := c.generation
		go func() {
			defer cancel()
			snapshot, fetchErr := h.listWorkload(ctx, input)
			current, idErr := h.workloadIdentity()
			h.mu.Lock()
			defer h.mu.Unlock()
			defer close(flight.done)
			if h.workload.generation != generation || h.workload.key != input.key || h.workload.flight != flight || idErr != nil || current.key != input.key {
				if h.workload.generation == generation && h.workload.flight == flight {
					h.invalidateWorkloadLocked("")
				}
				flight.result = workloadReply{State: "unavailable", ReasonCode: "superseded"}
				return
			}
			h.workload.flight = nil
			switch {
			case ctx.Err() != nil || snapshot == nil || snapshot.State == "unavailable":
				h.workload.saved = time.Time{}
				flight.result = workloadReply{State: "unavailable", Previous: h.workload.success, ReasonCode: "discovery_unavailable"}
			case snapshot.State == "partial":
				h.workload.saved = time.Time{}
				flight.result = workloadReply{State: "partial", Snapshot: snapshot, ReasonCode: "incomplete_discovery"}
			case fetchErr == nil && snapshot.State == "complete":
				h.workload.success = snapshot
				h.workload.saved = h.workloadClock()
				flight.result = workloadReply{State: "complete", Snapshot: snapshot}
			default:
				h.workload.saved = time.Time{}
				flight.result = workloadReply{State: "unavailable", Previous: h.workload.success, ReasonCode: "discovery_unavailable"}
			}
		}()
	}
	h.mu.Unlock()
	select {
	case <-r.Context().Done():
		return
	case <-flight.done:
		_ = json.NewEncoder(w).Encode(flight.result)
	}
}

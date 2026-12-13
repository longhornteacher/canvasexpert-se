package localui

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/platform"
	"canvasexpertse/internal/workflow"
	"canvasexpertse/internal/workspace"
)

func TestWorkloadSharesFlightAndCaches(t *testing.T) {
	h := newTestHub()
	h.ctx = context.Background()
	now := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	h.workloadNow = func() time.Time { return now }
	h.workloadIdentityFn = func() (workloadInput, error) { return workloadInput{key: "a"}, nil }
	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	h.workloadListFn = func(ctx context.Context, _ workloadInput) (*workflow.WorkloadSnapshot, error) {
		if calls.Add(1) == 1 {
			close(started)
		}
		select {
		case <-release:
			return &workflow.WorkloadSnapshot{State: "complete", CheckedAt: now.Format(time.RFC3339), Courses: []workflow.WorkloadCourse{}}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	done := make(chan int, 2)
	request := func() {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", h.origin+"/workload", nil))
		done <- w.Code
	}
	go request()
	<-started
	go request()
	close(release)
	if <-done != 200 || <-done != 200 {
		t.Fatal("requests failed")
	}
	request()
	<-done
	if calls.Load() != 1 {
		t.Fatalf("calls %d", calls.Load())
	}
	now = now.Add(299 * time.Second)
	request()
	<-done
	if calls.Load() != 1 {
		t.Fatalf("cache expired early: %d", calls.Load())
	}
	now = now.Add(time.Second)
	request()
	<-done
	if calls.Load() != 2 {
		t.Fatalf("expired calls %d", calls.Load())
	}
}

func TestWorkloadPartialDoesNotMixPrevious(t *testing.T) {
	h := newTestHub()
	h.ctx = context.Background()
	h.workloadIdentityFn = func() (workloadInput, error) { return workloadInput{key: "same"}, nil }
	var calls int
	h.workloadListFn = func(context.Context, workloadInput) (*workflow.WorkloadSnapshot, error) {
		calls++
		state := "complete"
		if calls > 1 {
			state = "partial"
		}
		return &workflow.WorkloadSnapshot{State: state, CheckedAt: state, Courses: []workflow.WorkloadCourse{}}, nil
	}
	call := func(path string) workloadReply {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", h.origin+path, nil))
		var reply workloadReply
		_ = json.Unmarshal(w.Body.Bytes(), &reply)
		return reply
	}
	_ = call("/workload")
	partial := call("/workload?refresh=1")
	if partial.State != "partial" || partial.Previous != nil || partial.Snapshot == nil || partial.Snapshot.CheckedAt != "partial" {
		t.Fatalf("mixed response: %+v", partial)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", h.origin+"/workload?course=11", nil))
	if w.Code != 400 || w.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("unexpected request accepted: %d %s", w.Code, w.Body.String())
	}
}

func TestWorkloadDiscardsOldGenerationAndKeepsNew(t *testing.T) {
	h := newTestHub()
	h.ctx = context.Background()
	var key atomic.Value
	key.Store("a")
	h.workloadIdentityFn = func() (workloadInput, error) { return workloadInput{key: key.Load().(string)}, nil }
	started := make(chan struct{})
	release := make(chan struct{})
	h.workloadListFn = func(_ context.Context, in workloadInput) (*workflow.WorkloadSnapshot, error) {
		if in.key == "a" {
			close(started)
			<-release
		}
		return &workflow.WorkloadSnapshot{State: "complete", CheckedAt: in.key, Courses: []workflow.WorkloadCourse{}}, nil
	}
	request := func() workloadReply {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", h.origin+"/workload", nil))
		var out workloadReply
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Error(err)
		}
		return out
	}
	first := make(chan workloadReply, 1)
	go func() { first <- request() }()
	<-started
	key.Store("b")
	next := request()
	close(release)
	old := <-first
	if next.Snapshot == nil || next.Snapshot.CheckedAt != "b" || old.ReasonCode != "superseded" {
		t.Fatalf("new=%+v old=%+v", next, old)
	}
	cached := request()
	if cached.Snapshot == nil || cached.Snapshot.CheckedAt != "b" {
		t.Fatalf("old result replaced new: %+v", cached)
	}
}

func TestWorkloadCanceledWaiterAndPrevious(t *testing.T) {
	h := newTestHub()
	h.ctx = context.Background()
	h.workloadIdentityFn = func() (workloadInput, error) { return workloadInput{key: "key"}, nil }
	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	h.workloadListFn = func(ctx context.Context, _ workloadInput) (*workflow.WorkloadSnapshot, error) {
		if calls.Add(1) == 1 {
			close(started)
			<-release
			return &workflow.WorkloadSnapshot{State: "complete", CheckedAt: "first", Courses: []workflow.WorkloadCourse{}}, nil
		}
		return nil, errors.New("offline")
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", h.origin+"/workload", nil).WithContext(ctx))
		close(done)
	}()
	<-started
	cancel()
	<-done
	h.mu.Lock()
	flight := h.workload.flight
	h.mu.Unlock()
	close(release)
	<-flight.done
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", h.origin+"/workload", nil))
	var reply workloadReply
	_ = json.Unmarshal(w.Body.Bytes(), &reply)
	if reply.Snapshot == nil || reply.Snapshot.CheckedAt != "first" || calls.Load() != 1 {
		t.Fatalf("shared fetch lost: %+v %d", reply, calls.Load())
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", h.origin+"/workload?refresh=1", nil))
	var failed workloadReply
	_ = json.Unmarshal(w.Body.Bytes(), &failed)
	if failed.State != "unavailable" || failed.Previous == nil || failed.Previous.CheckedAt != "first" {
		t.Fatalf("previous lost: %+v", failed)
	}
}

func TestWorkloadIdentityTracksCredentialAndLocks(t *testing.T) {
	h, root := studentsHub(t)
	config, _, err := h.readConfig()
	if err != nil {
		t.Fatal(err)
	}
	config.Courses = []domain.Course{{ID: 11, Nickname: "Test", Current: true}}
	if err = workspace.WriteDocument(filepath.Join(root, "context", "courses.md"), config, ""); err != nil {
		t.Fatal(err)
	}
	token := "first"
	h.loadCredentialFn = func() (platform.Credential, error) {
		return platform.Credential{Origin: "https://school.example", Token: token}, nil
	}
	a, err := h.workloadIdentity()
	if err != nil {
		t.Fatal(err)
	}
	token = "second"
	b, err := h.workloadIdentity()
	if err != nil || a.key == b.key {
		t.Fatalf("credential identity unchanged: %v", err)
	}
	err = workspace.SaveScoringLock(root, workspace.ScoringLock{ScoringLockKey: workspace.ScoringLockKey{Origin: "https://school.example", CourseID: 11, AssignmentID: 1, UserID: 1}, Points: domain.MustDecimal("1"), Maximum: domain.MustDecimal("2")})
	if err != nil {
		t.Fatal(err)
	}
	c, err := h.workloadIdentity()
	if err != nil || b.key == c.key {
		t.Fatalf("lock identity unchanged: %v", err)
	}
}

func TestWorkloadShutdownCancelsFetch(t *testing.T) {
	h := newTestHub()
	ctx, cancel := context.WithCancel(context.Background())
	h.ctx = ctx
	h.workloadIdentityFn = func() (workloadInput, error) { return workloadInput{key: "a"}, nil }
	started := make(chan struct{})
	h.workloadListFn = func(ctx context.Context, _ workloadInput) (*workflow.WorkloadSnapshot, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	done := make(chan workloadReply, 1)
	go func() {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", h.origin+"/workload", nil))
		var out workloadReply
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		done <- out
	}()
	<-started
	cancel()
	reply := <-done
	if reply.State != "unavailable" {
		t.Fatalf("shutdown response: %+v", reply)
	}
}

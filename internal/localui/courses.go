package localui

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/platform"
	"canvasexpertse/internal/workspace"
)

const starterInstance = "canvas.example.edu"

type courseRow struct {
	ID                  int64
	Name, Code, Nick    string
	State               string
	FormerTeammate      bool
	Floor               string // honest-effort floor, percent of points; blank is none
	Minimum             string // minimum grade for missing or blank work, percent; blank is none
	Cutoff              string // late-work limit in school days; blank is none
	Active, Unpublished bool
}

type coursesData struct {
	Appearance              appearanceData
	Secret, Message, Notice string
	DraftKey                string
	ClearDraft              bool
	Rows                    []courseRow
	ActiveRows              []courseRow
	OtherRows               []courseRow
}

func init() {
	register(
		page{Path: "/courses", Methods: []string{http.MethodGet, http.MethodPost}, Template: "courses", Scripts: []string{"drafts.js", "appearance.js"},
			Nav:    []navSlot{{Primary: "Courses", Order: 30}},
			Handle: (*Hub).coursesPage},
	)
}

func (h *Hub) coursesPage(w http.ResponseWriter, r *http.Request) {
	if h.needWorkspace(w) {
		return
	}
	if r.Method == http.MethodPost {
		h.saveCourses(w, r)
		return
	}
	message, notice := h.takeFlash()
	config, _, err := h.readConfig()
	if err != nil {
		h.home(w, 400, "Could not read context/courses.md: "+err.Error(), "")
		return
	}
	ctx, cancel := h.reqCtx()
	defer cancel()
	list, _, fetchErr := h.fetchCourses(ctx)
	if fetchErr != nil && message == "" {
		message = "Could not list your Canvas courses (is Canvas connected?): " + fetchErr.Error()
	}
	configured := map[int64]domain.Course{}
	for _, c := range config.Courses {
		configured[c.ID] = c
	}
	var rows []courseRow
	seen := map[int64]bool{}
	for _, c := range list {
		seen[c.ID] = true
		row := courseRow{ID: c.ID, Name: c.Name, Code: c.Code, State: c.State, Unpublished: c.State == "unpublished", Nick: ""}
		if known, ok := configured[c.ID]; ok {
			row.Nick, row.Active, row.FormerTeammate, row.Floor, row.Minimum = known.Nickname, known.Current, known.Owner != "", floorText(known.EffortFloor), floorText(known.MinimumGrade)
			row.Cutoff = cutoffText(known.LateWork)
		}
		rows = append(rows, row)
	}
	// Keep Canvas' ordering within each state group while putting usable courses first.
	sort.SliceStable(rows, func(i, j int) bool {
		return !rows[i].Unpublished && rows[j].Unpublished
	})
	for _, c := range config.Courses {
		if !seen[c.ID] {
			rows = append(rows, courseRow{ID: c.ID, Name: c.Nickname, Nick: c.Nickname, Active: c.Current, FormerTeammate: c.Owner != "", Floor: floorText(c.EffortFloor), Minimum: floorText(c.MinimumGrade), Cutoff: cutoffText(c.LateWork)})
		}
	}
	var activeRows, otherRows []courseRow
	for _, row := range rows {
		if row.Active {
			activeRows = append(activeRows, row)
		} else {
			otherRows = append(otherRows, row)
		}
	}
	h.render(w, 200, tmpl("courses"), coursesData{Appearance: appearanceFor(h.root, h.secret), Secret: h.secret, Message: message, Notice: notice, DraftKey: "courses:" + h.secret, ClearDraft: r.URL.Query().Get("saved") == "1", Rows: rows, ActiveRows: activeRows, OtherRows: otherRows})
}

func (h *Hub) saveCourses(w http.ResponseWriter, r *http.Request) {
	if !h.checkPost(w, r) {
		return
	}
	config, body, err := h.readConfig()
	if err != nil {
		h.redirect(w, r, "/courses", "", "Could not read context/courses.md: "+err.Error())
		return
	}
	origin := ""
	if h.savedOriginFn != nil {
		origin = h.savedOriginFn()
	} else if c, credErr := platform.LoadCredential(); credErr == nil {
		origin = c.Origin
	}
	if origin != "" && (config.Instance == "" || strings.Contains(config.Instance, starterInstance) || len(config.Courses) == 0) {
		config.Instance = origin
	} else if origin != "" && config.Instance != origin {
		h.redirect(w, r, "/courses", "", "context/courses.md uses a different Canvas address than the one saved on this machine. Fix one of them first.")
		return
	}
	index := map[int64]int{}
	for i, c := range config.Courses {
		index[c.ID] = i
	}
	var added []domain.Course
	for _, raw := range r.PostForm["id"] {
		id, convErr := strconv.ParseInt(raw, 10, 64)
		if convErr != nil || id <= 0 {
			continue
		}
		nick := strings.TrimSpace(r.PostForm.Get("nick_" + raw))
		active := r.PostForm.Get("active_"+raw) == "on"
		floor, ok := parseFloor(r.PostForm.Get("floor_" + raw))
		if !ok {
			h.redirect(w, r, "/courses", "", "Not saved: the honest-effort floor is a percent from 1 to 100, such as 50, or blank for none.")
			return
		}
		minimum, minimumSent, ok := parseMinimum(r.PostForm, "minimum_"+raw)
		if !ok {
			h.redirect(w, r, "/courses", "", "Not saved: the minimum grade is a percent from 0 to 100, such as 20, or blank for none.")
			return
		}
		cutoff, cutoffSent, ok := parseCutoff(r.PostForm, "cutoff_"+raw)
		if !ok {
			h.redirect(w, r, "/courses", "", "Not saved: the late-work limit is a whole number of school days from 0 to 60, or blank for none.")
			return
		}
		if i, ok := index[id]; ok {
			if cutoffSent {
				config.Courses[i].LateWork = withCutoff(config.Courses[i].LateWork, cutoff)
			}
			if nick != "" {
				config.Courses[i].Nickname = nick
			}
			config.Courses[i].Current = active
			config.Courses[i].EffortFloor = floor
			if minimumSent {
				config.Courses[i].MinimumGrade = minimum
			}
			if m, f := config.Courses[i].MinimumGrade, config.Courses[i].EffortFloor; m != nil && f != nil && f.Cmp(*m) < 0 {
				h.redirect(w, r, "/courses", "", "Not saved: the honest-effort floor can't be lower than the minimum grade, or blank work would score above a real try.")
				return
			}
			continue
		}
		if !active {
			continue
		}
		if nick == "" {
			h.redirect(w, r, "/courses", "", "Every active course needs a nickname.")
			return
		}
		if minimum != nil && floor != nil && floor.Cmp(*minimum) < 0 {
			h.redirect(w, r, "/courses", "", "Not saved: the honest-effort floor can't be lower than the minimum grade, or blank work would score above a real try.")
			return
		}
		added = append(added, domain.Course{Nickname: nick, ID: id, Current: true, EffortFloor: floor, MinimumGrade: minimum, LateWork: withCutoff(nil, cutoff)})
	}
	config.Courses = append(config.Courses, added...)
	if err = domain.ValidateConfig(config); err != nil {
		h.redirect(w, r, "/courses", "", "Not saved: nicknames must be unique and file-safe (no / \\ : * ? \" < > |). "+err.Error())
		return
	}
	if err = workspace.WriteTeacherDocument(h.root, "context/courses.md", config, body); err != nil {
		h.redirect(w, r, "/courses", "", "Could not save context/courses.md.")
		return
	}
	active := 0
	for _, c := range config.Courses {
		if c.Current {
			active++
		}
	}
	h.loaded = nil
	h.redirect(w, r, "/courses?saved=1", fmt.Sprintf("Saved. %d active courses.", active), "")
}

func floorText(floor *domain.Decimal) string {
	if floor == nil {
		return ""
	}
	return floor.String()
}

// parseFloor reads the honest-effort floor box: blank is no floor, otherwise a
// percent above 0 and at most 100 (a trailing % is fine).
func parseFloor(raw string) (*domain.Decimal, bool) {
	raw = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(raw), "%"))
	if raw == "" {
		return nil, true
	}
	d, err := domain.ParseDecimal(raw)
	if err != nil || d.Sign() <= 0 || d.Cmp(domain.MustDecimal("100")) > 0 {
		return nil, false
	}
	return &d, true
}

// parseMinimum reads the minimum-grade box: blank is no minimum, otherwise a
// percent from 0 to 100 (a trailing % is fine). sent is false when an older
// open page had no such box, so the saved value is kept.
func parseMinimum(form map[string][]string, key string) (value *domain.Decimal, sent, ok bool) {
	values, sent := form[key]
	if !sent {
		return nil, false, true
	}
	raw := ""
	if len(values) > 0 {
		raw = values[0]
	}
	raw = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(raw), "%"))
	if raw == "" {
		return nil, true, true
	}
	d, err := domain.ParseDecimal(raw)
	if err != nil || d.Sign() < 0 || d.Cmp(domain.MustDecimal("100")) > 0 {
		return nil, true, false
	}
	return &d, true, true
}

func cutoffText(p *domain.LateWorkPolicy) string {
	if p == nil || p.LateCutoffSchoolDays == nil {
		return ""
	}
	return strconv.Itoa(*p.LateCutoffSchoolDays)
}

// parseCutoff reads the late-work limit box. sent is false for an older form
// without the box, which keeps the saved value.
func parseCutoff(form map[string][]string, key string) (cutoff *int, sent, ok bool) {
	raw, sent := form[key]
	if !sent {
		return nil, false, true
	}
	text := strings.TrimSpace(raw[0])
	if text == "" {
		return nil, true, true
	}
	n, err := strconv.Atoi(text)
	if err != nil || n < 0 || n > 60 {
		return nil, true, false
	}
	return &n, true, true
}

// withCutoff sets or clears the limit, keeping the course's other late-work lines.
func withCutoff(p *domain.LateWorkPolicy, cutoff *int) *domain.LateWorkPolicy {
	if p == nil {
		if cutoff == nil {
			return nil
		}
		return &domain.LateWorkPolicy{LateCutoffSchoolDays: cutoff}
	}
	out := *p
	out.LateCutoffSchoolDays = cutoff
	if out == (domain.LateWorkPolicy{}) {
		return nil
	}
	return &out
}

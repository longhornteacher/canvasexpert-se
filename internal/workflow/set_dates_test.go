package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
)

type datesCanvas struct {
	mu             sync.Mutex
	assignments    map[int]map[string]any
	overrides      map[int][]map[string]any
	cached         map[string]any // "a/u" -> cached_due_date
	events         []string
	bodies         []map[string]any
	nextID         int
	directResponse bool
	sparseResponse bool
}

func newDatesCanvas() *datesCanvas {
	d := &datesCanvas{assignments: map[int]map[string]any{}, overrides: map[int][]map[string]any{}, cached: map[string]any{}, nextID: 900}
	for a := 1; a <= 8; a++ {
		d.assignments[a] = map[string]any{"id": a, "course_id": 1, "name": fmt.Sprintf("Task %d", a), "published": true, "points_possible": 10,
			"due_at": "2026-11-10T17:00:00Z", "unlock_at": "2026-11-01T06:00:00Z", "lock_at": "2026-11-12T06:00:00Z", "only_visible_to_overrides": false}
	}
	return d
}

func (d *datesCanvas) ev(format string, a ...any) {
	d.events = append(d.events, fmt.Sprintf(format, a...))
}

func datesFixture(t *testing.T, d *datesCanvas) *Service {
	t.Helper()
	svc, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		d.mu.Lock()
		defer d.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		write := func(v any) { _ = json.NewEncoder(w).Encode(v) }
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/") // api v1 courses 1 assignments A [overrides|submissions [ID]]
		if r.URL.Path == "/api/v1/courses/1/enrollments" {
			write([]any{
				map[string]any{"user_id": 10, "course_section_id": 70, "enrollment_state": "active", "type": "StudentEnrollment", "user": map[string]any{"id": 10, "name": "Ten Private"}},
				map[string]any{"user_id": 11, "course_section_id": 70, "enrollment_state": "active", "type": "StudentEnrollment", "user": map[string]any{"id": 11, "name": "Eleven Private"}},
				map[string]any{"user_id": 12, "course_section_id": 71, "enrollment_state": "active", "type": "StudentEnrollment", "user": map[string]any{"id": 12, "name": "Twelve Private"}}})
			return
		}
		if len(parts) < 6 || parts[4] != "assignments" {
			http.NotFound(w, r)
			return
		}
		a, _ := strconv.Atoi(parts[5])
		as, ok := d.assignments[a]
		if !ok {
			http.NotFound(w, r)
			return
		}
		switch {
		case len(parts) == 6:
			out := map[string]any{}
			for k, v := range as {
				out[k] = v
			}
			out["overrides"] = d.overrides[a]
			write(out)
		case parts[6] == "submissions" && len(parts) == 7:
			var subs []any
			for _, u := range []int{10, 11, 12} {
				subs = append(subs, map[string]any{"user_id": u, "assignment_id": a, "assignment_visible": true})
			}
			write(subs)
		case parts[6] == "submissions":
			u, _ := strconv.Atoi(parts[7])
			s := map[string]any{"id": 1000 + u, "user_id": u, "assignment_id": a, "assignment_visible": true}
			if c, ok := d.cached[fmt.Sprintf("%d/%d", a, u)]; ok {
				s["cached_due_date"] = c
			}
			write(s)
		case parts[6] == "overrides":
			var body struct {
				Override map[string]any `json:"assignment_override"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if len(parts) == 7 && r.Method == http.MethodPost {
				d.nextID++
				o := map[string]any{"id": d.nextID, "assignment_id": a, "student_ids": body.Override["student_ids"]}
				for _, k := range []string{"due_at", "unlock_at", "lock_at"} {
					if v, has := body.Override[k]; has {
						o[k], o[k+"_overridden"] = v, true
					}
				}
				d.overrides[a] = append(d.overrides[a], o)
				d.ev("post:%d", a)
				d.bodies = append(d.bodies, body.Override)
				write(map[string]any{"id": d.nextID, "assignment_override": o})
				return
			}
			id, _ := strconv.Atoi(parts[7])
			for i, o := range d.overrides[a] {
				if overrideID(o) != id {
					continue
				}
				if r.Method == http.MethodDelete {
					d.overrides[a] = append(d.overrides[a][:i], d.overrides[a][i+1:]...)
					d.ev("delete:%d/%d", a, id)
					write(map[string]any{})
					return
				}
				for _, k := range []string{"due_at", "unlock_at", "lock_at"} {
					if v, has := body.Override[k]; has {
						o[k], o[k+"_overridden"] = v, true
					}
				}
				d.ev("put:%d/%d", a, id)
				d.bodies = append(d.bodies, body.Override)
				if d.sparseResponse {
					write(map[string]any{"id": id, "due_at": o["due_at"]})
				} else if d.directResponse {
					write(o)
				} else {
					write(map[string]any{"id": id, "assignment_override": o})
				}
				return
			}
			http.NotFound(w, r)
		default:
			http.NotFound(w, r)
		}
	})
	return svc
}

func TestSetDatesReportsDirectCanvasResponseWithoutInventingOverride(t *testing.T) {
	d := newDatesCanvas()
	d.directResponse = true
	d.overrides[1] = []map[string]any{ov(501, []int{10}, map[string]any{"due_at": "2026-11-11T17:00:00Z"})}
	d.cached["1/10"] = nil
	rep := runDates(t, datesFixture(t, d), false, DateRow{Student: "10", AssignmentID: 1, DueAt: "2026-11-14T17:00:00Z"})
	row := rep.Rows[0]
	observed, ok := row.Observed["own_override"].(map[string]any)
	if row.Status != "changed" || !ok || observed["due_at"] != "2026-11-14T11:00:00-06:00" {
		t.Fatalf("direct Canvas response not reported: %+v", row)
	}
	if strings.Contains(strings.Join(row.Notes, ";"), "another override") {
		t.Fatalf("invented cause for cached date: %+v", row.Notes)
	}
}

func TestSetDatesSparseResponseKeepsUnknownFields(t *testing.T) {
	d := newDatesCanvas()
	d.sparseResponse = true
	d.overrides[1] = []map[string]any{ov(501, []int{10}, map[string]any{"due_at": "2026-11-11T17:00:00Z"})}
	rep := runDates(t, datesFixture(t, d), false, DateRow{Student: "10", AssignmentID: 1, DueAt: "2026-11-14T17:00:00Z"})
	observed, ok := rep.Rows[0].Observed["own_override"].(map[string]any)
	if !ok || observed["due_at"] != "2026-11-14T11:00:00-06:00" || observed["lock_at"] != "unknown" || observed["unlock_at"] != "unknown" {
		t.Fatalf("sparse response invented fields: %+v", rep.Rows[0])
	}
}

type float64OrInt int

func ov(id int, students []int, extra map[string]any) map[string]any {
	o := map[string]any{"id": float64OrInt(id), "student_ids": students}
	for k, v := range extra {
		o[k] = v
		if k == "due_at" || k == "unlock_at" || k == "lock_at" {
			o[k+"_overridden"] = true
		}
	}
	return o
}

func expectedFrom(t *testing.T, row DatesRow) *DatesExpected {
	t.Helper()
	raw, _ := json.Marshal(row.Current)
	var e DatesExpected
	if err := json.Unmarshal(raw, &e); err != nil {
		t.Fatal(err)
	}
	return &e
}

func runDates(t *testing.T, svc *Service, preview bool, rows ...DateRow) DatesReport {
	t.Helper()
	rep, err := svc.SetDates(context.Background(), SetDatesInput{Course: "TEST", Rows: rows, Preview: preview})
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func TestSetDatesUpdatesOwnOverrideOneField(t *testing.T) {
	d := newDatesCanvas()
	d.overrides[1] = []map[string]any{ov(501, []int{10}, map[string]any{"due_at": "2026-11-11T17:00:00Z"})}
	svc := datesFixture(t, d)
	rep := runDates(t, svc, false, DateRow{Student: "10", AssignmentID: 1, DueAt: "2026-11-14T17:00:00Z"})
	if rep.Rows[0].Status != "changed" || fmt.Sprint(d.events) != "[put:1/501]" {
		t.Fatalf("%+v %v", rep.Rows[0], d.events)
	}
	if body := d.bodies[0]; len(body) != 1 || body["due_at"] != "2026-11-14T17:00:00Z" {
		t.Fatalf("only the given field should be sent beyond the override's own set dates: %v", body)
	}
	// A rerun writes nothing.
	d.events = nil
	if r := runDates(t, svc, false, DateRow{Student: "10", AssignmentID: 1, DueAt: "2026-11-14T17:00:00Z"}); r.Rows[0].Status != "nothing" || len(d.events) != 0 {
		t.Fatalf("rerun: %+v %v", r.Rows[0], d.events)
	}
}

func TestSetDatesHoldsSharedOverrideAndExclusion(t *testing.T) {
	d := newDatesCanvas()
	d.overrides[2] = []map[string]any{ov(502, []int{10, 11}, map[string]any{"due_at": "2026-11-11T17:00:00Z"})}
	d.overrides[3] = []map[string]any{ov(503, []int{10}, map[string]any{"unassign_item": true})}
	svc := datesFixture(t, d)
	rep := runDates(t, svc, false,
		DateRow{Student: "10", AssignmentID: 2, DueAt: "2026-11-14T17:00:00Z"},
		DateRow{Student: "10", AssignmentID: 2, Remove: true}, // duplicate pair
		DateRow{Student: "11", AssignmentID: 2, DueAt: "2026-11-14T17:00:00Z"},
		DateRow{Student: "10", AssignmentID: 3, Remove: true})
	if rep.Rows[0].Status != "held" || !strings.Contains(rep.Rows[0].Reason, "more than once") || rep.Rows[1].Status != "held" || !strings.Contains(rep.Rows[1].Reason, "more than once") {
		t.Fatalf("duplicates: %+v", rep.Rows[:2])
	}
	if !strings.Contains(rep.Rows[2].Reason, "shared override with 2 students") || !strings.Contains(rep.Rows[3].Reason, "unassigned from this assignment") || len(d.events) != 0 {
		t.Fatalf("shared/exclusion: %+v %v", rep.Rows[2:], d.events)
	}
}

func TestSetDatesCreateSendsAllThreeDatesKeepingSectionLock(t *testing.T) {
	d := newDatesCanvas()
	d.overrides[4] = []map[string]any{{"id": float64OrInt(700), "course_section_id": 70, "lock_at": "2026-11-20T06:00:00Z", "lock_at_overridden": true}}
	svc := datesFixture(t, d)
	prev := runDates(t, svc, true, DateRow{Student: "10", AssignmentID: 4, DueAt: "2026-11-12T17:00:00Z"})
	if prev.Rows[0].Status != "change" || len(d.events) != 0 {
		t.Fatalf("preview: %+v", prev.Rows[0])
	}
	rep := runDates(t, svc, false, DateRow{Student: "10", AssignmentID: 4, DueAt: "2026-11-12T17:00:00Z", Expected: expectedFrom(t, prev.Rows[0])})
	if rep.Rows[0].Status != "changed" || fmt.Sprint(d.events) != "[post:4]" {
		t.Fatalf("%+v %v", rep.Rows[0], d.events)
	}
	b := d.bodies[0]
	if b["due_at"] != "2026-11-12T17:00:00Z" || b["unlock_at"] != "2026-11-01T06:00:00Z" || b["lock_at"] != "2026-11-20T06:00:00Z" {
		t.Fatalf("a new override carries all three dates, the lock the section's: %v", b)
	}
	if fmt.Sprint(b["student_ids"]) != "[10]" {
		t.Fatalf("student_ids = %v", b["student_ids"])
	}
	// Rerun with the original expected writes nothing.
	d.events = nil
	if r := runDates(t, svc, false, DateRow{Student: "10", AssignmentID: 4, DueAt: "2026-11-12T17:00:00Z", Expected: expectedFrom(t, prev.Rows[0])}); r.Rows[0].Status != "nothing" || len(d.events) != 0 {
		t.Fatalf("rerun: %+v %v", r.Rows[0], d.events)
	}
}

func TestSetDatesRemoveAndNone(t *testing.T) {
	d := newDatesCanvas()
	d.overrides[1] = []map[string]any{ov(501, []int{10}, map[string]any{"due_at": "2026-11-11T17:00:00Z", "lock_at": "2026-11-13T17:00:00Z"})}
	svc := datesFixture(t, d)
	rep := runDates(t, svc, false,
		DateRow{Student: "10", AssignmentID: 1, LockAt: "none"},
		DateRow{Student: "12", AssignmentID: 1, Remove: true})
	if rep.Rows[0].Status != "changed" || d.bodies[0]["lock_at"] != nil || d.bodies[0]["due_at"] != "2026-11-11T17:00:00Z" {
		t.Fatalf("none clears one field and keeps the other: %+v %v", rep.Rows[0], d.bodies)
	}
	if rep.Rows[1].Status != "nothing" {
		t.Fatalf("inherited-only remove: %+v", rep.Rows[1])
	}
	rep = runDates(t, svc, false, DateRow{Student: "10", AssignmentID: 1, Remove: true})
	if rep.Rows[0].Status != "changed" || d.events[len(d.events)-1] != "delete:1/501" {
		t.Fatalf("remove: %+v %v", rep.Rows[0], d.events)
	}
	if r := runDates(t, svc, false, DateRow{Student: "10", AssignmentID: 1, Remove: true}); r.Rows[0].Status != "nothing" {
		t.Fatalf("second remove: %+v", r.Rows[0])
	}
}

func TestSetDatesVisibilityFlagAndLaterSectionDate(t *testing.T) {
	d := newDatesCanvas()
	d.assignments[5]["only_visible_to_overrides"] = true
	d.overrides[6] = []map[string]any{{"id": float64OrInt(700), "course_section_id": 70, "due_at": "2026-11-20T17:00:00Z", "due_at_overridden": true}}
	svc := datesFixture(t, d)
	rep := runDates(t, svc, true, DateRow{Student: "10", AssignmentID: 5, DueAt: "2026-11-12T17:00:00Z"})
	if !containsString(rep.Rows[0].Flags, "changes_visibility") {
		t.Fatalf("flags = %v", rep.Rows[0].Flags)
	}
	prev := runDates(t, svc, true, DateRow{Student: "10", AssignmentID: 6, DueAt: "2026-11-12T17:00:00Z"})
	row := prev.Rows[0]
	if row.Resulting["due_at"] != "2026-11-20T11:00:00-06:00" || !strings.Contains(strings.Join(row.Notes, ";"), "Canvas will keep the later due_at from section") || !containsString(row.Flags, "earlier_than_current") {
		t.Fatalf("preview: %+v", row)
	}
	d.cached["6/10"] = "2026-11-20T17:00:00Z"
	rep = runDates(t, svc, false, DateRow{Student: "10", AssignmentID: 6, DueAt: "2026-11-12T17:00:00Z"})
	if rep.Rows[0].Status != "changed" || !strings.Contains(strings.Join(rep.Rows[0].Notes, ";"), "cached due date differs") {
		t.Fatalf("apply: %+v", rep.Rows[0])
	}
}

func TestSetDatesStaleExpectedHoldsAndOtherAssignmentsStillApply(t *testing.T) {
	d := newDatesCanvas()
	d.overrides[1] = []map[string]any{ov(501, []int{10}, map[string]any{"due_at": "2026-11-11T17:00:00Z"})}
	d.assignments[7]["checkpoints"] = []any{map[string]any{"tag": "reply_to_topic"}}
	svc := datesFixture(t, d)
	prev := runDates(t, svc, true, DateRow{Student: "10", AssignmentID: 1, DueAt: "2026-11-14T17:00:00Z"})
	// The teacher changes the override in Canvas while reviewing the preview.
	d.overrides[1][0]["due_at"] = "2026-11-18T17:00:00Z"
	rep := runDates(t, svc, false,
		DateRow{Student: "10", AssignmentID: 1, DueAt: "2026-11-14T17:00:00Z", Expected: expectedFrom(t, prev.Rows[0])},
		DateRow{Student: "10", AssignmentID: 7, DueAt: "2026-11-14T17:00:00Z"},
		DateRow{Student: "11", AssignmentID: 8, DueAt: "2026-11-14T17:00:00Z"})
	if rep.Rows[0].Status != "held" || !strings.Contains(rep.Rows[0].Reason, "changed in Canvas since the preview") {
		t.Fatalf("stale: %+v", rep.Rows[0])
	}
	if rep.Rows[1].Status != "held" || !strings.Contains(rep.Rows[1].Reason, "per checkpoint") {
		t.Fatalf("checkpointed: %+v", rep.Rows[1])
	}
	if rep.Rows[2].Status != "changed" || fmt.Sprint(d.events) != "[post:8]" {
		t.Fatalf("independent assignment: %+v %v", rep.Rows[2], d.events)
	}
	if rep.Counts["held"] != 2 || rep.Counts["changed"] != 1 || fmt.Sprint(rep.Assignments) != "[1 7 8]" {
		t.Fatalf("report = %+v", rep)
	}
}

func TestSetDatesHoldsWhenOnlyOverrideIdentityChanges(t *testing.T) {
	d := newDatesCanvas()
	d.overrides[1] = []map[string]any{ov(501, []int{10}, map[string]any{"due_at": "2026-11-11T17:00:00Z"})}
	svc := datesFixture(t, d)
	row := DateRow{Student: "10", AssignmentID: 1, DueAt: "2026-11-14T17:00:00Z"}
	preview := runDates(t, svc, true, row)
	row.Expected = expectedFrom(t, preview.Rows[0])
	d.overrides[1][0]["id"] = float64OrInt(502)
	result := runDates(t, svc, false, row)
	if result.Rows[0].Status != "held" || !strings.Contains(result.Rows[0].Reason, "override is now id 502") || len(d.events) != 0 {
		t.Fatalf("changed override identity: %+v, writes=%v", result.Rows[0], d.events)
	}
}

func overrideID(o map[string]any) int {
	switch v := o["id"].(type) {
	case int:
		return v
	case float64OrInt:
		return int(v)
	}
	return -1
}

func TestSetDatesRequiresCompletePreview(t *testing.T) {
	d := newDatesCanvas()
	var e DatesExpected
	if err := json.Unmarshal([]byte(`{"due_at":"none","unlock_at":"none","lock_at":"none"}`), &e); err != nil {
		t.Fatal(err)
	}
	r := runDates(t, datesFixture(t, d), false, DateRow{Student: "10", AssignmentID: 1, Remove: true, Expected: &e})
	if r.Rows[0].Status != "held" || len(d.events) != 0 {
		t.Fatalf("incomplete preview: %+v", r)
	}
}

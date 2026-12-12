package workflow

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/workspace"
)

func TestCourseLateWorkLineOverridesGradingMd(t *testing.T) {
	two, five := 2, 5
	base := &domain.LateWorkPolicy{LateCutoffSchoolDays: &five, CorrectionSchoolDays: four()}
	got := base.Merged(&domain.LateWorkPolicy{LateCutoffSchoolDays: &two})
	if got.LateCutoffSchoolDays == nil || *got.LateCutoffSchoolDays != 2 || got.CorrectionWindow() != 4 {
		t.Fatalf("merged=%+v", got)
	}
}

func four() *int { n := 4; return &n }

func TestCourseCorrectionWindowOverridesGradingMd(t *testing.T) {
	zero, six := 0, 6
	global := &domain.LateWorkPolicy{CorrectionSchoolDays: four(), CloseAfterSchoolDays: 11}
	if got := global.Merged(&domain.LateWorkPolicy{CorrectionSchoolDays: &zero}); got.CorrectionWindow() != 0 || got.CloseAfterSchoolDays != 11 {
		t.Fatalf("course 0 should turn the window off: %+v", got)
	}
	if got := global.Merged(&domain.LateWorkPolicy{CorrectionSchoolDays: &six}); got.CorrectionWindow() != 6 {
		t.Fatalf("course window: %+v", got)
	}
	if got := global.Merged(&domain.LateWorkPolicy{CloseAfterSchoolDays: 5}); got.CorrectionWindow() != 4 {
		t.Fatalf("an unset course line keeps the shared window: %+v", got)
	}
	var none *domain.LateWorkPolicy
	if none.CorrectionWindow() != 0 || none.Merged(&domain.LateWorkPolicy{CloseAfterSchoolDays: 5}).CorrectionWindow() != 0 {
		t.Fatal("no policy is no window")
	}
}

// oldTimetable is a block as Engine versions before 2026-11-13 wrote it.
const oldTimetable = `<details data-cse="grading-timetable"><summary><strong>Grading timetable</strong> (late work and corrections)</summary><ul><li><strong>Due:</strong> Thu 11/05</li><li><strong>Last day for corrections:</strong> Wed 11/11</li></ul><p>Dates count school days only. Corrections are available as soon as you finish; check your feedback for rationales and exemplars.</p></details>`

func TestAssignmentPreservesAuthoredBodyAndLeavesLockUnset(t *testing.T) {
	live := Assignment{}
	s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "POST" && r.URL.Path == "/api/v1/courses/1/assignments":
			var payload struct {
				Assignment Assignment `json:"assignment"`
			}
			_ = json.NewDecoder(r.Body).Decode(&payload)
			if payload.Assignment.LockAt != nil {
				t.Error("unexpected lock_at on create")
			}
			live = payload.Assignment
			live.ID, live.CourseID = 10, 1
			_ = json.NewEncoder(w).Encode(live)
		case r.Method == "PUT" && r.URL.Path == "/api/v1/courses/1/assignments/10":
			var payload struct {
				Assignment map[string]json.RawMessage `json:"assignment"`
			}
			_ = json.NewDecoder(r.Body).Decode(&payload)
			if d, ok := payload.Assignment["description"]; ok {
				_ = json.Unmarshal(d, &live.Description)
			}
			if n, ok := payload.Assignment["name"]; ok {
				_ = json.Unmarshal(n, &live.Name)
			}
			_ = json.NewEncoder(w).Encode(live)
		case r.Method == "GET" && r.URL.Path == "/api/v1/courses/1/assignments/10":
			_ = json.NewEncoder(w).Encode(live)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.String())
			http.Error(w, "unexpected request", http.StatusBadRequest)
		}
	})
	if err := workspace.WriteTeacherDocument(s.Root, "context/grading.md", domain.GradingConfig{Schema: 1, LateWork: &domain.LateWorkPolicy{CloseAfterSchoolDays: 11}}, ""); err != nil {
		t.Fatal(err)
	}
	due := "2026-11-05T23:59:00-06:00"
	doc := domain.AssignmentDocument{Schema: 1, Kind: "assignment", Operation: "create", Course: "TEST", Title: "Copied", BodyFormat: "html", Points: domain.MustDecimal("100"), SubmissionTypes: []string{"online_text_entry"}, DueAt: &due}
	path := filepath.Join(s.Root, "drafts", "copied.md")
	if err := workspace.WriteDocument(path, doc, "<p>Write.</p>\n"+oldTimetable); err != nil {
		t.Fatal(err)
	}
	report, err := s.Push(context.Background(), path)
	if err != nil || report.Status != "completed" {
		t.Fatalf("create: %+v %v", report, err)
	}
	if strings.TrimSpace(live.Description) != "<p>Write.</p>\n"+oldTimetable {
		t.Fatalf("create altered body: %q", live.Description)
	}
	original := live.Description
	pulled, err := s.PullItem(context.Background(), "TEST", "10")
	if err != nil {
		t.Fatal(err)
	}
	var edit domain.AssignmentDocument
	body, err := workspace.ReadDocument(pulled, &edit)
	if err != nil {
		t.Fatal(err)
	}
	edit.Title = "Copied, renamed"
	if err = workspace.WriteDocument(pulled, edit, body); err != nil {
		t.Fatal(err)
	}
	report, err = s.Push(context.Background(), pulled)
	if err != nil || report.Status != "succeeded" {
		t.Fatalf("update: %+v %v", report, err)
	}
	if live.Description != original {
		t.Fatalf("edit altered body: %q", live.Description)
	}
}

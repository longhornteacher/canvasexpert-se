package workflow

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// sweepRow is one gradebook row after a teacher's missing-work sweep.
func sweepRow(t *testing.T, user int64, fields string) Submission {
	t.Helper()
	var s Submission
	if e := json.Unmarshal([]byte(`{"user_id":`+jsonInt(user)+`,"assignment_id":10,`+fields+`}`), &s); e != nil {
		t.Fatal(e)
	}
	return s
}

func jsonInt(v int64) string { b, _ := json.Marshal(v); return string(b) }

const (
	turnedIn  = `"attempt":1,"submitted_at":"2026-11-19T00:53:13Z","submission_type":"online_text_entry"`
	gradedNow = `"workflow_state":"graded","grade_matches_current_submission":true,"grader_id":29`
)

func TestClearedGradeIsNotScored(t *testing.T) {
	cleared := sweepRow(t, 5, turnedIn+`,`+gradedNow+`,"graded_at":"2026-11-19T19:09:23Z","score":null,"grade":null,"entered_score":null`)
	if liveHandled(cleared) {
		t.Fatal("a cleared grade must leave turned-in work unscored")
	}
	scored := sweepRow(t, 5, turnedIn+`,`+gradedNow+`,"graded_at":"2026-11-19T19:09:23Z","score":0,"entered_score":0,"grade":"0"`)
	if !liveHandled(scored) {
		t.Fatal("a real zero is a grade")
	}
}

func TestPlaceholderSuspects(t *testing.T) {
	missing := sweepRow(t, 6, gradedNow+`,"graded_at":"2026-11-19T19:09:25Z","score":20,"entered_score":20`)
	swept := sweepRow(t, 5, turnedIn+`,`+gradedNow+`,"graded_at":"2026-11-19T19:09:23Z","score":20,"entered_score":20`)
	scoredEarlier := sweepRow(t, 7, turnedIn+`,`+gradedNow+`,"graded_at":"2026-11-19T15:00:00Z","score":20,"entered_score":20`)
	otherScore := sweepRow(t, 8, turnedIn+`,`+gradedNow+`,"graded_at":"2026-11-19T19:09:40Z","score":85,"entered_score":85`)
	rubric := sweepRow(t, 9, turnedIn+`,`+gradedNow+`,"graded_at":"2026-11-19T19:09:41Z","score":20,"entered_score":20,"rubric_assessment":{"c1":{"points":20}}`)
	quizTool := sweepRow(t, 11, turnedIn+`,"workflow_state":"graded","grade_matches_current_submission":true,"grader_id":-794,"graded_at":"2026-11-19T19:09:41Z","score":20,"entered_score":20`)
	got := placeholderSuspects([]Submission{missing, swept, scoredEarlier, otherScore, rubric, quizTool})
	if len(got) != 1 || !got[5] {
		t.Fatalf("only the swept turned-in work is a suspect: %v", got)
	}
	if got := placeholderSuspects([]Submission{swept, scoredEarlier}); len(got) != 0 {
		t.Fatalf("no grade on missing work means no placeholder evidence: %v", got)
	}
}

// A placeholder left on turned-in work makes Canvas report nothing to grade;
// the session still pulls it, flagged.
func TestSessionPullsFlaggedPlaceholderFromFullyGradedAssignment(t *testing.T) {
	zero := 0
	assignment := fixtureAssignment()
	assignment.NeedsGradingCount = &zero
	missing := sweepRow(t, 6, gradedNow+`,"graded_at":"2026-11-19T19:09:25Z","score":20,"entered_score":20,"user":{"id":6,"name":"Missing Sample"}`)
	swept := sweepRow(t, 5, turnedIn+`,"body":"<p>My answer.</p>",`+gradedNow+`,"graded_at":"2026-11-19T19:09:23Z","score":20,"entered_score":20,"user":{"id":5,"name":"Synthetic Student"}`)
	scanned := false
	s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/courses/1/enrollments":
			_ = json.NewEncoder(w).Encode([]Enrollment{
				{UserID: 5, Type: "StudentEnrollment", State: "active", User: CanvasUser{ID: 5, Name: "Synthetic Student"}},
				{UserID: 6, Type: "StudentEnrollment", State: "active", User: CanvasUser{ID: 6, Name: "Missing Sample"}},
			})
		case "/api/v1/courses/1/assignments":
			_ = json.NewEncoder(w).Encode([]Assignment{assignment})
		case "/api/v1/courses/1/assignment_groups":
			_ = json.NewEncoder(w).Encode([]AssignmentGroup{})
		case "/api/v1/courses/1/students/submissions":
			if !strings.Contains(r.URL.RawQuery, "workflow_state=graded") || !strings.Contains(r.URL.RawQuery, "graded_since=") {
				t.Errorf("course scan must read recent graded rows only: %s", r.URL.RawQuery)
			}
			scanned = true
			_ = json.NewEncoder(w).Encode([]Submission{missing, swept})
		case "/api/v1/courses/1/assignments/10/submissions":
			_ = json.NewEncoder(w).Encode([]Submission{missing, swept})
		case "/api/v1/courses/1/assignments/10":
			_ = json.NewEncoder(w).Encode(assignment)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			http.NotFound(w, r)
		}
	})
	report, err := s.PullWorkWithOptions(context.Background(), "TEST", "", PullWorkOptions{Session: true})
	if err != nil {
		t.Fatal(err)
	}
	if !scanned || report.Students != 1 || len(report.Packets) != 1 {
		t.Fatalf("flagged work not pulled: %+v", report)
	}
	if got := report.Assignments[0]; got.PossiblePlaceholders != 1 || got.Handled != 0 {
		t.Fatalf("summary: %+v", got)
	}
	matches := 0
	_ = filepath.WalkDir(s.Root, func(path string, d fs.DirEntry, e error) error {
		if e == nil && !d.IsDir() {
			if raw, _ := os.ReadFile(path); strings.Contains(string(raw), "possible_placeholder: true") {
				matches++
			}
		}
		return nil
	})
	if matches != 1 {
		t.Fatalf("student-work file must carry the flag once, found %d", matches)
	}
}

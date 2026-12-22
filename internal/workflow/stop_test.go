package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

// A stop request leaves every unstarted student untouched; a rerun after the stop completes them.
func TestPostStopsBeforeTheNextStudentAndARerunContinues(t *testing.T) {
	live := fixtureSubmission(5)
	live.EnteredScore, live.Score = nil, nil
	gradeWrites := 0
	s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "submissions/5") {
			if r.Method == "PUT" {
				var request struct {
					Submission map[string]any `json:"submission"`
					Comment    struct {
						Text    string `json:"text_comment"`
						Attempt int    `json:"attempt"`
					} `json:"comment"`
				}
				_ = json.NewDecoder(r.Body).Decode(&request)
				if v, ok := request.Submission["posted_grade"]; ok {
					gradeWrites++
					n := json.Number(v.(string))
					live.EnteredScore, live.Score = &n, &n
				}
				if request.Comment.Text != "" {
					a := request.Comment.Attempt
					live.Comments = append(live.Comments, SubmissionComment{ID: 70, Comment: request.Comment.Text, Attempt: &a})
				}
			}
			_ = json.NewEncoder(w).Encode(live)
			return
		}
		_ = json.NewEncoder(w).Encode(noRubricAssignment())
	})
	path := writeNoRubricResults(t, s, overallBasis())

	RequestStop()
	t.Cleanup(ResetStop)
	report, err := s.Post(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if report.StoppedBefore != 1 || gradeWrites != 0 || len(report.Students) != 1 || report.Students[0].Status == "completed" {
		t.Fatalf("a stopped post must not start the student: %+v writes=%d", report, gradeWrites)
	}

	ResetStop()
	report, err = s.Post(context.Background(), path)
	if err != nil || report.StoppedBefore != 0 || gradeWrites != 1 || report.Students[0].Status != "completed" {
		t.Fatalf("the rerun should continue where the stop left off: %+v writes=%d err=%v", report, gradeWrites, err)
	}
}

// quizCreateServer is the fake Canvas used by the marker tests. listed is what the quiz list
// returns; every create request is counted.
func quizCreateServer(t *testing.T, listed string, creates, itemPosts *int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "GET" && r.URL.Path == "/api/quiz/v1/courses/1/quizzes":
			_, _ = io.WriteString(w, listed)
		case r.Method == "POST" && r.URL.Path == "/api/quiz/v1/courses/1/quizzes":
			*creates++
			_, _ = io.WriteString(w, `{"id":"55"}`)
		case r.Method == "POST" && r.URL.Path == "/api/quiz/v1/courses/1/quizzes/55/items":
			*itemPosts++
			_, _ = io.WriteString(w, `{"id":"1"}`)
		case r.Method == "GET" && r.URL.Path == "/api/quiz/v1/courses/1/quizzes/55/items":
			_, _ = io.WriteString(w, `[]`)
		case r.Method == "PUT" && r.URL.Path == "/api/v1/courses/1/assignments/55":
			_, _ = io.WriteString(w, `{"id":55,"published":true}`)
		case r.Method == "GET" && r.URL.Path == "/api/v1/courses/1/modules/9/items":
			_, _ = io.WriteString(w, `[]`)
		case r.Method == "POST" && r.URL.Path == "/api/v1/courses/1/modules/9/items":
			_, _ = io.WriteString(w, `{"id":1}`)
		case strings.HasSuffix(r.URL.Path, "/external_tools/sessionless_launch"):
			w.WriteHeader(404)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
		}
	}
}

// A stop (or kill) between the create request and the saved ID leaves a "creating" marker; the
// rerun adopts the one matching quiz instead of holding on "already exists" or duplicating it.
func TestPushQuizAdoptsTheQuizLeftByAStopBetweenCreateAndSavedID(t *testing.T) {
	var creates, itemPosts int
	s, _ := workflowFixture(t, quizCreateServer(t, `[{"id":"55","title":"Fear Check"}]`, &creates, &itemPosts))
	path := writeQF(t, qfFixture)
	if err := os.WriteFile(sidecarPath(path), []byte(`{"creating":"Fear Check"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	report, err := s.PushQuiz(t.Context(), "TEST", path)
	if err != nil || report.Status != "completed" || report.AssignmentID != 55 || creates != 0 || itemPosts != 8 {
		t.Fatalf("the earlier quiz should be adopted and finished: %+v err=%v creates=%d items=%d", report, err, creates, itemPosts)
	}
	if rec := readSidecar(path); rec.AssignmentID != 55 || rec.Creating != "" {
		t.Fatalf("the marker should be replaced by the saved ID: %+v", rec)
	}
	if _, err := os.Stat(sidecarPath(path) + ".tmp"); err == nil {
		t.Fatal("the atomic write left its temp file behind")
	}
}

func TestPushQuizMarkerWithNoMatchingQuizCreatesNormally(t *testing.T) {
	var creates, itemPosts int
	s, _ := workflowFixture(t, quizCreateServer(t, `[{"id":"3","title":"Other quiz"}]`, &creates, &itemPosts))
	path := writeQF(t, qfFixture)
	if err := os.WriteFile(sidecarPath(path), []byte(`{"creating":"Fear Check"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	report, err := s.PushQuiz(t.Context(), "TEST", path)
	if err != nil || report.Status != "completed" || creates != 1 {
		t.Fatalf("the create never landed, so it should be created once: %+v err=%v creates=%d", report, err, creates)
	}
}

func TestPushQuizMarkerWithSeveralMatchesHolds(t *testing.T) {
	var creates, itemPosts int
	s, _ := workflowFixture(t, quizCreateServer(t, `[{"id":"55","title":"Fear Check"},{"id":"56","title":"Fear Check"}]`, &creates, &itemPosts))
	path := writeQF(t, qfFixture)
	if err := os.WriteFile(sidecarPath(path), []byte(`{"creating":"Fear Check"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PushQuiz(t.Context(), "TEST", path); err == nil || !strings.Contains(err.Error(), "several") || creates != 0 || itemPosts != 0 {
		t.Fatalf("ambiguous earlier push must hold without writing: %v creates=%d items=%d", err, creates, itemPosts)
	}
}

// A typed held error maps to exit code 3 whatever its wording.
func TestHeldErrorIsRecognizedThroughWrapping(t *testing.T) {
	err := fmt.Errorf("context: %w", &HeldError{Msg: "anything at all"})
	if !IsHeld(err) || IsHeld(errors.New("held: looks held but is not typed")) {
		t.Fatal("IsHeld must follow the type, not the message")
	}
}

// ResetStop clears the stop flag between tests.
func ResetStop() { stopRequested.Store(false) }

// stopOnFirstWrite asks for a stop while the first Canvas write is in flight.
func stopOnFirstWrite(t *testing.T, s *Service) {
	t.Helper()
	s.Client.OnWrite = func(string, string, int, bool) { RequestStop() }
	t.Cleanup(ResetStop)
}

func wantStopped(t *testing.T, counts map[string]int, notes []string, finished string) {
	t.Helper()
	if counts[finished] != 1 || counts["not_started"] != 1 || !strings.Contains(strings.Join(notes, "\n"), "stopped before starting 1 item(s)") {
		t.Fatalf("a stop must finish the first row and report the second as not started: %v %v", counts, notes)
	}
}

func TestSetSubmissionStopsBetweenStudentsAndARerunContinues(t *testing.T) {
	scores := map[int]any{3: nil, 4: nil}
	s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		sub := func(id int) map[string]any {
			return map[string]any{"id": 100 + id, "user_id": id, "assignment_id": 10, "attempt": 1, "entered_score": scores[id], "excused": false, "submission_comments": []any{}}
		}
		var v any
		switch {
		case r.URL.Path == "/api/v1/courses/1/assignments/10":
			v = map[string]any{"id": 10, "course_id": 1, "name": "Task", "points_possible": 20, "grading_type": "points"}
		case r.URL.Path == "/api/v1/courses/1/enrollments":
			v = []any{map[string]any{"user_id": 3, "enrollment_state": "active", "user": map[string]any{"id": 3, "name": "Three"}}, map[string]any{"user_id": 4, "enrollment_state": "active", "user": map[string]any{"id": 4, "name": "Four"}}}
		case strings.HasSuffix(r.URL.Path, "/submissions"):
			v = []any{sub(3), sub(4)}
		case r.Method == "PUT":
			var id int
			_, _ = fmt.Sscanf(r.URL.Path, "/api/v1/courses/1/assignments/10/submissions/%d", &id)
			scores[id] = 8
			v = sub(id)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(v)
	})
	stopOnFirstWrite(t, s)
	in := SetSubmissionInput{Course: "TEST", AssignmentID: 10, Rows: []SubmissionRow{{Student: "3", Grade: "8"}, {Student: "4", Grade: "8"}}}
	report, err := s.SetSubmission(context.Background(), in)
	if err != nil || scores[4] != nil || report.Rows[1].StudentRef == "" {
		t.Fatalf("stopped run: %+v scores=%v err=%v", report, scores, err)
	}
	wantStopped(t, report.Counts, report.Notes, "changed")

	s.Client.OnWrite = nil
	ResetStop()
	report, err = s.SetSubmission(context.Background(), in)
	if err != nil || report.Rows[0].Status != "nothing" || report.Rows[1].Status != "changed" || len(report.Notes) != 0 {
		t.Fatalf("rerun: %+v err=%v", report, err)
	}
}

// Member rows of a shared group are written together, so a stop during that
// write still reports what happened to every one of them.
func TestSetSubmissionStopKeepsTheOutcomeOfEveryGroupMember(t *testing.T) {
	var events []string
	s := groupExcuseFixture(t, map[int]bool{10: false, 11: false}, false, &events)
	stopOnFirstWrite(t, s)
	report, err := s.SetSubmission(context.Background(), SetSubmissionInput{Course: "TEST", AssignmentID: 10, Rows: []SubmissionRow{{Student: "10", Grade: "8"}, {Student: "11", Grade: "8"}}})
	if err != nil || len(report.Rows) != 2 || report.Counts["changed"] != 2 {
		t.Fatalf("group members: %+v err=%v events=%v", report, err, events)
	}
}

func TestSetDatesStopsBetweenStudents(t *testing.T) {
	d := newDatesCanvas()
	s := datesFixture(t, d)
	stopOnFirstWrite(t, s)
	report := runDates(t, s, false, DateRow{Student: "10", AssignmentID: 1, DueAt: "2026-11-11T17:00:00Z"}, DateRow{Student: "11", AssignmentID: 1, DueAt: "2026-11-11T17:00:00Z"})
	wantStopped(t, report.Counts, report.Notes, "changed")
	if len(d.overrides[1]) != 1 {
		t.Fatalf("only the first student may be written: %+v", d.overrides[1])
	}
}

func TestSetQuizResultStopsBetweenStudents(t *testing.T) {
	f := newFudgeFixture(t, "2")
	stopOnFirstWrite(t, f.s)
	RequestStop()
	report, err := f.s.SetQuizResult(context.Background(), SetQuizResultInput{Course: "TEST", AssignmentID: 10, Rows: []QuizResultRow{{Student: f.ref(t, 5), FudgePoints: "4"}}})
	if err != nil || len(f.posts) != 0 || report.Rows[0].Status != "not_started" || report.Rows[0].StudentRef == "" || len(report.Notes) != 1 {
		t.Fatalf("a stopped quiz row must not be sent: %+v posts=%d err=%v", report, len(f.posts), err)
	}
}

func TestClearWorkStopsBetweenStudentsAndStillReadsBack(t *testing.T) {
	f := newClearFixture(t)
	stopOnFirstWrite(t, f.s)
	report, err := f.s.ClearWork(context.Background(), "TEST", 90, true, true, false)
	if err != nil || len(f.comments[4]) != 1 {
		t.Fatalf("student 4 must be untouched: %+v err=%v", f.comments[4], err)
	}
	// Student 3 has two writes (grade, then comment); both finish.
	if f.grades[3] != "" || len(f.comments[3]) != 1 {
		t.Fatalf("student 3 must be finished: %q %+v", f.grades[3], f.comments[3])
	}
	wantStopped(t, report.Counts, report.Notes, "changed")
}

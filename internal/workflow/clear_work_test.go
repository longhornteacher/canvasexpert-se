package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/workspace"
)

// clearFixture is a synthetic course with one ordinary points assignment (90)
// and students 3-4. Student 3 has a grade, a teacher comment (501) and their
// own comment (502). Student 4 has no grade and one teacher comment (503).
type clearFixture struct {
	s        *Service
	mu       sync.Mutex
	grades   map[int64]string
	comments map[int64][]clearComment
	writes   []string
	keepGone bool // when true the fake Canvas ignores DELETE, so the read-back must catch it
}

type clearComment struct {
	ID     int64
	Author int64
}

func newClearFixture(t *testing.T) *clearFixture {
	t.Helper()
	f := &clearFixture{
		grades: map[int64]string{3: "88"},
		comments: map[int64][]clearComment{
			3: {{501, 999}, {502, 3}},
			4: {{503, 999}},
		},
	}
	s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		f.mu.Lock()
		defer f.mu.Unlock()
		var id, user, comment int64
		switch {
		case r.URL.Path == "/api/v1/courses/1/enrollments":
			_, _ = io.WriteString(w, `[{"user_id":3,"type":"StudentEnrollment","enrollment_state":"active","user":{"id":3,"name":"Student 3"}},{"user_id":4,"type":"StudentEnrollment","enrollment_state":"active","user":{"id":4,"name":"Student 4"}}]`)
		case r.Method == "GET" && r.URL.Path == "/api/v1/courses/1/assignments/90":
			_, _ = io.WriteString(w, `{"id":90,"course_id":1,"name":"MAJOR - Fixture","points_possible":100,"grading_type":"points","published":true,"submission_types":["none"]}`)
		case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/submissions"):
			var subs []string
			for _, u := range []int64{3, 4} {
				grade := "null"
				if g, ok := f.grades[u]; ok && g != "" {
					grade = fmt.Sprintf("%q", g)
				}
				var cs []string
				for _, c := range f.comments[u] {
					cs = append(cs, fmt.Sprintf(`{"id":%d,"comment":"c","attempt":1,"author_id":%d}`, c.ID, c.Author))
				}
				subs = append(subs, fmt.Sprintf(`{"id":%d,"user_id":%d,"assignment_id":90,"attempt":1,"workflow_state":"graded","grade":%s,"submission_comments":[%s]}`, 9000+u, u, grade, strings.Join(cs, ",")))
			}
			_, _ = io.WriteString(w, "["+strings.Join(subs, ",")+"]")
		case r.Method == "PUT":
			_, _ = fmt.Sscanf(r.URL.Path, "/api/v1/courses/1/assignments/%d/submissions/%d", &id, &user)
			b, _ := io.ReadAll(r.Body)
			f.writes = append(f.writes, fmt.Sprintf("PUT %d/%d %s", id, user, b))
			var body struct {
				Submission struct {
					PostedGrade *string `json:"posted_grade"`
				} `json:"submission"`
			}
			_ = json.Unmarshal(b, &body)
			if body.Submission.PostedGrade != nil {
				f.grades[user] = *body.Submission.PostedGrade
			}
			_, _ = io.WriteString(w, `{"id":1}`)
		case r.Method == "DELETE":
			_, _ = fmt.Sscanf(r.URL.Path, "/api/v1/courses/1/assignments/%d/submissions/%d/comments/%d", &id, &user, &comment)
			f.writes = append(f.writes, fmt.Sprintf("DELETE %d/%d/%d", id, user, comment))
			if !f.keepGone {
				kept := f.comments[user][:0]
				for _, c := range f.comments[user] {
					if c.ID != comment {
						kept = append(kept, c)
					}
				}
				f.comments[user] = kept
			}
			_, _ = io.WriteString(w, `{"id":1}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
		}
	})
	f.s = s
	return f
}

func TestClearWorkPreviewWritesNothing(t *testing.T) {
	f := newClearFixture(t)
	report, err := f.s.ClearWork(context.Background(), "TEST", 90, true, true, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.writes) != 0 {
		t.Fatalf("preview wrote to Canvas: %v", f.writes)
	}
	if report.Counts["change"] != 2 {
		t.Fatalf("expected both students to be planned for clearing, got %v", report.Counts)
	}
	row := report.Rows[0]
	if row.Current["grade"] != "88" || row.Current["teacher_comments"] != 1 || row.Current["student_comments_kept"] != 1 {
		t.Fatalf("student 3 plan wrong: %+v", row)
	}
}

func TestClearWriteRemovesTeacherWorkAndKeepsStudentComments(t *testing.T) {
	f := newClearFixture(t)
	report, err := f.s.ClearWork(context.Background(), "TEST", 90, true, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if report.Counts["changed"] != 2 || report.Counts["held"] != 0 {
		t.Fatalf("expected both students cleared, got %+v", report.Counts)
	}
	if f.grades[3] != "" {
		t.Fatalf("grade for student 3 not cleared: %q", f.grades[3])
	}
	if len(f.comments[3]) != 1 || f.comments[3][0].ID != 502 {
		t.Fatalf("student 3's own comment must be kept, got %+v", f.comments[3])
	}
	if len(f.comments[4]) != 0 {
		t.Fatalf("teacher comment for student 4 not deleted: %+v", f.comments[4])
	}
	if !strings.Contains(strings.Join(f.writes, "\n"), `"posted_grade":""`) {
		t.Fatalf("expected a posted_grade clear, writes were %v", f.writes)
	}
}

func TestClearWriteHoldsWhenCanvasKeepsComment(t *testing.T) {
	f := newClearFixture(t)
	f.keepGone = true
	report, err := f.s.ClearWork(context.Background(), "TEST", 90, false, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if report.Counts["held"] == 0 {
		t.Fatalf("a comment still present after DELETE must be held, got %+v", report.Counts)
	}
}

func TestClearWorkNeedsAChoice(t *testing.T) {
	f := newClearFixture(t)
	if _, err := f.s.ClearWork(context.Background(), "TEST", 90, false, false, true); err == nil {
		t.Fatal("expected an error when neither grades nor comments are chosen")
	}
}

func TestClearWorkLockFlagsButDoesNotHold(t *testing.T) {
	f := newClearFixture(t)
	points, _ := domain.ParseDecimal("88")
	maximum, _ := domain.ParseDecimal("100")
	lock := workspace.ScoringLock{ScoringLockKey: workspace.ScoringLockKey{Origin: f.s.Client.Origin(), CourseID: 1, AssignmentID: 90, UserID: 3, Attempt: 1}, Points: points, Maximum: maximum}
	if err := workspace.SaveScoringLock(f.s.Root, lock); err != nil {
		t.Fatal(err)
	}
	report, err := f.s.ClearWork(context.Background(), "TEST", 90, true, true, true)
	if err != nil || report.Rows[0].Status != "change" || !containsString(report.Rows[0].Flags, "locked") {
		t.Fatalf("a lock must flag, not hold: err=%v row=%+v", err, report.Rows[0])
	}
}

func TestClearWorkClearsSharedGroupGradeOnceAndKeepsExcuse(t *testing.T) {
	var events []string
	s := groupExcuseFixture(t, map[int]bool{10: false, 11: true}, false, &events)
	report, err := s.ClearWork(context.Background(), "TEST", 10, true, false, false)
	if err != nil || len(report.Rows) != 1 {
		t.Fatalf("err=%v report=%+v", err, report)
	}
	row := report.Rows[0]
	if row.Status != "changed" && row.Status != "held" || len(row.Members) != 2 || !containsString(row.Flags, "excused") || !containsString(row.Flags, "group_write") {
		t.Fatalf("group row wrong: %+v", row)
	}
	if fmt.Sprint(events) != "[put:10 grade]" {
		t.Fatalf("the shared grade must be cleared once through one member: %v", events)
	}
}

package workflow

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/workspace"
)

// gradeFixture is a synthetic course with one ordinary 100-point assignment
// (90) with a rubric assessment. Student 3 turned it in late with 70 entered
// and a 10-point late deduction; student 4 is excused. Canvas's late policy is
// faked as a fixed 10 points off student 3's entered grade.
type gradeFixture struct {
	s       *Service
	mu      sync.Mutex
	entered map[int64]string
	puts    []string
	newQuiz bool
}

func newGradeFixture(t *testing.T) *gradeFixture {
	t.Helper()
	f := &gradeFixture{entered: map[int64]string{3: "70"}}
	s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		f.mu.Lock()
		defer f.mu.Unlock()
		sub := func(u int64) string {
			if u == 4 {
				return `{"id":9004,"user_id":4,"assignment_id":90,"attempt":1,"excused":true}`
			}
			e := f.entered[u]
			var x float64
			fmt.Sscan(e, &x)
			return fmt.Sprintf(`{"id":9003,"user_id":3,"assignment_id":90,"attempt":1,"workflow_state":"graded","late":true,"entered_score":%s,"points_deducted":10,"score":%v,"grade":"%v","rubric_assessment":{"c1":{"points":7}}}`, e, x-10, x-10)
		}
		switch {
		case r.URL.Path == "/api/v1/courses/1/enrollments":
			_, _ = io.WriteString(w, `[{"user_id":3,"type":"StudentEnrollment","enrollment_state":"active","user":{"id":3,"name":"Student 3"}},{"user_id":4,"type":"StudentEnrollment","enrollment_state":"active","user":{"id":4,"name":"Student 4"}}]`)
		case r.Method == "GET" && r.URL.Path == "/api/v1/courses/1/assignments/90":
			extra := ""
			if f.newQuiz {
				extra = `,"is_quiz_lti_assignment":true,"submission_types":["external_tool"]`
			}
			_, _ = fmt.Fprintf(w, `{"id":90,"course_id":1,"name":"Fixture Essay","points_possible":100,"grading_type":"points","published":true%s}`, extra)
		case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/submissions"):
			_, _ = io.WriteString(w, "["+sub(3)+","+sub(4)+"]")
		case r.Method == "PUT" && r.URL.Path == "/api/v1/courses/1/assignments/90/submissions/3":
			b, _ := io.ReadAll(r.Body)
			f.puts = append(f.puts, string(b))
			f.entered[3] = "80"
			_, _ = io.WriteString(w, sub(3))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
		}
	})
	f.s = s
	return f
}

func (f *gradeFixture) ref(t *testing.T, user int64) string {
	t.Helper()
	store, err := workspace.OpenStudents(f.s.Root)
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Upsert(f.s.Client.Origin(), user, fmt.Sprintf("Student %d", user), "", "", "")
	if err != nil || store.Save() != nil {
		t.Fatal(err)
	}
	return st.Ref
}

func TestSetGradePreviewShowsLateDeductionAndWritesNothing(t *testing.T) {
	f := newGradeFixture(t)
	report, err := f.s.SetGrade(context.Background(), "TEST", 90, []GradeTarget{{Student: f.ref(t, 3), Points: domain.MustDecimal("80")}}, true)
	if err != nil {
		t.Fatal(err)
	}
	row := report.Rows[0]
	if len(f.puts) != 0 || row.Status != "change" || row.Current != "70" || row.New != "80" || row.Deducted != "10" || row.Score != "60" {
		t.Fatalf("preview wrong: puts=%v row=%+v", f.puts, row)
	}
}

func TestSetGradeSendsOnlyPostedGrade(t *testing.T) {
	f := newGradeFixture(t)
	ref := f.ref(t, 3)
	targets := []GradeTarget{{Student: ref, Points: domain.MustDecimal("80")}}
	report, err := f.s.SetGrade(context.Background(), "TEST", 90, targets, false)
	if err != nil {
		t.Fatal(err)
	}
	row := report.Rows[0]
	if len(f.puts) != 1 || f.puts[0] != `{"submission":{"posted_grade":"80"}}` {
		t.Fatalf("expected one posted_grade-only write, got %v", f.puts)
	}
	if row.Status != "changed" || row.Score != "70" || row.Deducted != "10" {
		t.Fatalf("outcome should report Canvas's score after its own deduction: %+v", row)
	}
	again, err := f.s.SetGrade(context.Background(), "TEST", 90, targets, false)
	if err != nil || len(f.puts) != 1 || again.Rows[0].Status != "nothing" {
		t.Fatalf("rerun should write nothing: err=%v puts=%d row=%+v", err, len(f.puts), again.Rows[0])
	}
}

func TestSetGradeHoldsExcusedUnknownAndNegative(t *testing.T) {
	f := newGradeFixture(t)
	report, err := f.s.SetGrade(context.Background(), "TEST", 90, []GradeTarget{
		{Student: f.ref(t, 4), Points: domain.MustDecimal("80")},
		{Student: "nobody", Points: domain.MustDecimal("80")},
		{Student: f.ref(t, 3), Points: domain.MustDecimal("-5")},
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.puts) != 0 || report.Counts["held"] != 3 {
		t.Fatalf("all three should hold with nothing written: puts=%v rows=%+v", f.puts, report.Rows)
	}
}

func TestSetGradeRefusesNewQuiz(t *testing.T) {
	f := newGradeFixture(t)
	f.newQuiz = true
	_, err := f.s.SetGrade(context.Background(), "TEST", 90, []GradeTarget{{Student: f.ref(t, 3), Points: domain.MustDecimal("80")}}, false)
	if err == nil || !strings.Contains(err.Error(), "set_fudge_points") || len(f.puts) != 0 {
		t.Fatalf("a New Quiz should be refused toward set_fudge_points: err=%v puts=%v", err, f.puts)
	}
}

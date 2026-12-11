package workflow

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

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


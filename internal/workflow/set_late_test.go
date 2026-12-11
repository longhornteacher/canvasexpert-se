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

// setLateFixture: student 3 is 1 day late; student 4 is excused with a scoring
// lock-style state that must not stop the teacher's request.
type setLateFixture struct {
	s    *Service
	mu   sync.Mutex
	secs int64
	puts []string
}

func newSetLateFixture(t *testing.T) *setLateFixture {
	t.Helper()
	f := &setLateFixture{secs: 86400}
	s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		f.mu.Lock()
		defer f.mu.Unlock()
		sub := func(u int64) string {
			if u == 4 {
				return `{"id":9004,"user_id":4,"assignment_id":90,"attempt":1,"excused":true}`
			}
			status, late := "null", "false"
			if f.secs > 0 {
				status, late = `"late"`, "true"
			}
			return fmt.Sprintf(`{"id":9003,"user_id":3,"assignment_id":90,"attempt":1,"late":%s,"late_policy_status":%s,"seconds_late":%d,"entered_score":80,"points_deducted":%d,"score":%d}`, late, status, f.secs, f.secs/8640, 80-f.secs/8640)
		}
		switch {
		case r.URL.Path == "/api/v1/courses/1/enrollments":
			_, _ = io.WriteString(w, `[{"user_id":3,"type":"StudentEnrollment","enrollment_state":"active","user":{"id":3,"name":"Student 3"}},{"user_id":4,"type":"StudentEnrollment","enrollment_state":"active","user":{"id":4,"name":"Student 4"}}]`)
		case r.Method == "GET" && r.URL.Path == "/api/v1/courses/1/assignments/90":
			_, _ = io.WriteString(w, `{"id":90,"course_id":1,"name":"Fixture Essay","points_possible":100,"grading_type":"points","published":true}`)
		case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/submissions"):
			_, _ = io.WriteString(w, "["+sub(3)+","+sub(4)+"]")
		case r.Method == "PUT" && (r.URL.Path == "/api/v1/courses/1/assignments/90/submissions/3" || r.URL.Path == "/api/v1/courses/1/assignments/90/submissions/4"):
			b, _ := io.ReadAll(r.Body)
			f.puts = append(f.puts, string(b))
			if strings.Contains(string(b), `"none"`) {
				f.secs = 0
			} else {
				f.secs = 172800
			}
			_, _ = io.WriteString(w, sub(3))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
		}
	})
	f.s = s
	return f
}

func (f *setLateFixture) ref(t *testing.T, user int64) string {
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

func TestSetLatePreviewWritesNothing(t *testing.T) {
	f := newSetLateFixture(t)
	report, err := f.s.SetLate(context.Background(), "TEST", 90, []LateTarget{{Student: f.ref(t, 3), Days: domain.MustDecimal("2")}}, true)
	if err != nil {
		t.Fatal(err)
	}
	row := report.Rows[0]
	if len(f.puts) != 0 || row.Status != "change" || row.Current != "1" || row.New != "2" {
		t.Fatalf("preview wrong: puts=%v row=%+v", f.puts, row)
	}
}

func TestSetLateWritesDaysAndClears(t *testing.T) {
	f := newSetLateFixture(t)
	ref := f.ref(t, 3)
	report, err := f.s.SetLate(context.Background(), "TEST", 90, []LateTarget{{Student: ref, Days: domain.MustDecimal("2")}}, false)
	if err != nil || report.Rows[0].Status != "changed" || len(f.puts) != 1 || f.puts[0] != `{"submission":{"late_policy_status":"late","seconds_late_override":172800}}` {
		t.Fatalf("write wrong: err=%v puts=%v rows=%+v", err, f.puts, report.Rows)
	}
	again, _ := f.s.SetLate(context.Background(), "TEST", 90, []LateTarget{{Student: ref, Days: domain.MustDecimal("2")}}, false)
	if len(f.puts) != 1 || again.Rows[0].Status != "nothing" {
		t.Fatalf("rerun should write nothing: puts=%v row=%+v", f.puts, again.Rows[0])
	}
	cleared, _ := f.s.SetLate(context.Background(), "TEST", 90, []LateTarget{{Student: ref, Days: domain.MustDecimal("0")}}, false)
	if len(f.puts) != 2 || f.puts[1] != `{"submission":{"late_policy_status":"none"}}` || cleared.Rows[0].Status != "changed" {
		t.Fatalf("clear wrong: puts=%v row=%+v", f.puts, cleared.Rows[0])
	}
}

func TestSetLateHoldsOnlyUnknownNegativeAndDuplicate(t *testing.T) {
	f := newSetLateFixture(t)
	ref := f.ref(t, 3)
	report, err := f.s.SetLate(context.Background(), "TEST", 90, []LateTarget{
		{Student: "nobody", Days: domain.MustDecimal("1")},
		{Student: ref, Days: domain.MustDecimal("-1")},
	}, false)
	if err != nil || len(f.puts) != 0 || report.Counts["held"] != 2 {
		t.Fatalf("expected two holds and no writes: err=%v puts=%v rows=%+v", err, f.puts, report.Rows)
	}
}

func TestSetLateFractionalDaysAndExcusedAllowed(t *testing.T) {
	if got := daysToSeconds(domain.MustDecimal("1.5")); got != 129600 {
		t.Fatalf("1.5 days = %d seconds", got)
	}
	if got := daysText(129600); got != "1.5" {
		t.Fatalf("daysText = %q", got)
	}
	f := newSetLateFixture(t)
	report, err := f.s.SetLate(context.Background(), "TEST", 90, []LateTarget{{Student: f.ref(t, 4), Days: domain.MustDecimal("1")}}, false)
	if err != nil || len(f.puts) != 1 || report.Rows[0].Status != "changed" {
		t.Fatalf("an excused student should not stop a teacher's request: err=%v puts=%v rows=%+v", err, f.puts, report.Rows)
	}
}

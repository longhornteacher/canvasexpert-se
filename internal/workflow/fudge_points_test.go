package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"canvasexpertse/internal/canvas"
	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/workspace"
)

// fudgeFixture fakes Canvas and the New Quizzes hosts for one New Quiz (10)
// with student 5, whose result has a graded essay (12/15) and fudge points
// `fudge`, and student 6, who has no attempt.
type fudgeFixture struct {
	s     *Service
	mu    sync.Mutex
	fudge string
	posts []map[string]any
}

func newFudgeFixture(t *testing.T, fudge string) *fudgeFixture {
	t.Helper()
	f := &fudgeFixture{fudge: fudge}
	assignment := fixtureAssignment()
	assignment.NewQuiz = true
	assignmentJSON, _ := json.Marshal(assignment)
	withQuiz := fixtureSubmission(5)
	withQuiz.ExternalToolURL = "https://quiz-lti.instructure.com/lti/launch?participant_session_id=ps1&quiz_session_id=qs1"
	noAttempt := fixtureSubmission(6)
	subsJSON, _ := json.Marshal([]Submission{withQuiz, noAttempt})
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		f.mu.Lock()
		defer f.mu.Unlock()
		total := func() float64 {
			v := 17.0
			if f.fudge != "null" {
				var x float64
				fmt.Sscan(f.fudge, &x)
				v += x
			}
			return v
		}
		switch {
		case r.URL.Path == "/api/v1/courses/1/enrollments":
			io.WriteString(w, `[{"user_id":5,"type":"StudentEnrollment","enrollment_state":"active","user":{"id":5,"name":"Student 5"}},{"user_id":6,"type":"StudentEnrollment","enrollment_state":"active","user":{"id":6,"name":"Student 6"}}]`)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/courses/1/assignments/10":
			w.Write(assignmentJSON)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/courses/1/assignments/10/submissions":
			w.Write(subsJSON)
		case strings.HasSuffix(r.URL.Path, "/external_tools/sessionless_launch"):
			w.Header().Set("Content-Type", "text/html")
			io.WriteString(w, `<script>window.ENV={"ACCOUNT_ID":7,"NEW_QUIZZES":{"signature":"sig","params":{"backend_url":"https://backend.instructure.com"}}};</script>`)
		case r.URL.Path == "/api/v1/jwts":
			io.WriteString(w, `{"token":"workflow-jwt"}`)
		case r.URL.Path == "/api/native/launch":
			io.WriteString(w, `{"access_token":"native-jwt","entry_path":{"resourceId":55}}`)
		case r.URL.Path == "/api/participant_sessions/ps1/grade":
			io.WriteString(w, `{"host":"https://quiz.instructure.com","token":"grading-token","quiz_api_quiz_session_id":"qs1"}`)
		case r.URL.Path == "/api/quiz_sessions/qs1":
			fmt.Fprintf(w, `{"authoritative_result":{"id":"900","fudge_points":%s,"score":%v,"points_possible":20.0}}`, f.fudge, total())
		case r.URL.Path == "/api/quiz_sessions/qs1/results/900/session_item_results":
			io.WriteString(w, `[{"item_id":"8001","attempt":2,"score":12.0,"points_possible":15.0,"position":1,"graded_at":"2026-10-07T13:00:00Z","grading_method":"manual_grading","feedback":{"item_feedback":{},"grader_feedback":{"content":"<p>Kept.</p>"}},"scored_data":{"grade_status":"graded","value":"<p>x</p>"}},{"item_id":"8002","attempt":2,"score":5.0,"points_possible":5.0,"position":2,"graded_at":null,"grading_method":"auto","feedback":{},"scored_data":{"value":"a"}}]`)
		case r.Method == http.MethodPost && r.URL.Path == "/api/quiz_sessions/qs1/results":
			var body map[string]any
			dec := json.NewDecoder(r.Body)
			dec.UseNumber()
			_ = dec.Decode(&body)
			f.posts = append(f.posts, body)
			if v, ok := body["fudge_points"].(json.Number); ok {
				f.fudge = v.String()
			} else {
				f.fudge = "null"
			}
			w.WriteHeader(http.StatusCreated)
			fmt.Fprintf(w, `{"id":"901","score":%v,"points_possible":20.0}`, total())
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	})
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	dest, _ := url.Parse(server.URL)
	previous := http.DefaultTransport
	http.DefaultTransport = anyHostTransport{destination: dest, base: server.Client().Transport}
	client, err := canvas.New(server.URL, "FIXTURE-ONLY-TOKEN")
	http.DefaultTransport = previous
	if err != nil {
		t.Fatal(err)
	}
	f.s = &Service{Root: t.TempDir(), Client: client, Config: domain.CourseConfig{Schema: 1, Instance: server.URL, Aliases: true, Courses: []domain.Course{{Nickname: "TEST", ID: 1, Current: true}}}}
	return f
}

func (f *fudgeFixture) ref(t *testing.T, user int64) string {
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

func TestFudgePointsPreviewWritesNothing(t *testing.T) {
	f := newFudgeFixture(t, "2")
	report, err := f.s.SetFudgePoints(context.Background(), "TEST", 10, []FudgeTarget{{Student: f.ref(t, 5), Points: domain.MustDecimal("3.5")}}, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.posts) != 0 {
		t.Fatalf("preview wrote: %v", f.posts)
	}
	row := report.Rows[0]
	if row.Status != "change" || row.Current != "2" || row.New != "3.5" || row.QuizTotal != "19/20, 20.5 after" {
		t.Fatalf("preview row wrong: %+v", row)
	}
}

func TestFudgePointsChangeKeepsItems(t *testing.T) {
	f := newFudgeFixture(t, "2")
	report, err := f.s.SetFudgePoints(context.Background(), "TEST", 10, []FudgeTarget{{Student: f.ref(t, 5), Points: domain.MustDecimal("-1")}}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.posts) != 1 || report.Rows[0].Status != "changed" || report.Rows[0].QuizTotal != "16/20" {
		t.Fatalf("expected one write and 16/20: posts=%d row=%+v", len(f.posts), report.Rows[0])
	}
	body := f.posts[0]
	if body["fudge_points"] != json.Number("-1") {
		t.Fatalf("fudge_points sent %v", body["fudge_points"])
	}
	results := body["results"].([]any)
	first := results[0].(map[string]any)
	if len(results) != 2 || first["score"] != json.Number("12.0") || first["feedback"].(map[string]any)["graderFeedback"].(map[string]any)["content"] != "<p>Kept.</p>" {
		t.Fatalf("items must go back as read: %#v", results)
	}
}

func TestFudgePointsRemoveSendsNullAndRerunWritesNothing(t *testing.T) {
	f := newFudgeFixture(t, "2")
	ref := f.ref(t, 5)
	targets := []FudgeTarget{{Student: ref, Points: domain.MustDecimal("0")}}
	if _, err := f.s.SetFudgePoints(context.Background(), "TEST", 10, targets, false); err != nil {
		t.Fatal(err)
	}
	if len(f.posts) != 1 || f.posts[0]["fudge_points"] != nil {
		t.Fatalf("removing should send null once: %v", f.posts)
	}
	report, err := f.s.SetFudgePoints(context.Background(), "TEST", 10, targets, false)
	if err != nil || len(f.posts) != 1 || report.Rows[0].Status != "nothing" {
		t.Fatalf("rerun should write nothing: err=%v posts=%d row=%+v", err, len(f.posts), report.Rows[0])
	}
}

func TestFudgePointsHoldsUnknownAndNoAttempt(t *testing.T) {
	f := newFudgeFixture(t, "null")
	report, err := f.s.SetFudgePoints(context.Background(), "TEST", 10, []FudgeTarget{{Student: "nobody", Points: domain.MustDecimal("1")}, {Student: f.ref(t, 6), Points: domain.MustDecimal("1")}}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.posts) != 0 || report.Counts["held"] != 2 {
		t.Fatalf("both should hold with nothing written: posts=%d rows=%+v", len(f.posts), report.Rows)
	}
}

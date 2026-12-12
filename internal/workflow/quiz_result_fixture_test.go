package workflow

import (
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
	s            *Service
	mu           sync.Mutex
	fudge        string
	posts        []map[string]any
	itemScore    string
	itemComment  string
	version      string
	quizPossible string
	// secondAttempt is the attempt item 8002's row reports; 0 means 2.
	secondAttempt int
	// comments holds submission comments sent to student 5 (author 99).
	comments []SubmissionComment
	// failComment refuses the next submission comment.
	failComment bool
}

func newFudgeFixture(t *testing.T, fudge string) *fudgeFixture {
	t.Helper()
	f := &fudgeFixture{fudge: fudge, itemScore: "12.0", itemComment: "<p>Kept.</p>", version: "900", quizPossible: "20"}
	assignment := fixtureAssignment()
	assignment.NewQuiz = true
	assignmentJSON, _ := json.Marshal(assignment)
	withQuiz := fixtureSubmission(5)
	withQuiz.ExternalToolURL = "https://quiz-lti.instructure.com/lti/launch?participant_session_id=ps1&quiz_session_id=qs1"
	noAttempt := fixtureSubmission(6)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		f.mu.Lock()
		defer f.mu.Unlock()
		total := func() float64 {
			v := 5.0
			var item float64
			fmt.Sscan(f.itemScore, &item)
			v += item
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
			current := withQuiz
			current.Comments = f.comments
			_ = json.NewEncoder(w).Encode([]Submission{current, noAttempt})
		case r.URL.Path == "/api/v1/users/self":
			io.WriteString(w, `{"id":99}`)
		case r.Method == http.MethodPut && r.URL.Path == "/api/v1/courses/1/assignments/10/submissions/5":
			if f.failComment {
				f.failComment = false
				w.WriteHeader(http.StatusBadRequest)
				io.WriteString(w, `{"errors":[{"message":"refused"}]}`)
				return
			}
			var body struct {
				Comment struct {
					Text    string `json:"text_comment"`
					Attempt *int   `json:"attempt"`
				} `json:"comment"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			f.comments = append(f.comments, SubmissionComment{ID: int64(len(f.comments) + 1), Comment: body.Comment.Text, Attempt: body.Comment.Attempt, AuthorID: 99})
			_ = json.NewEncoder(w).Encode(withQuiz)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/courses/1/assignments/10/submissions/5":
			_ = json.NewEncoder(w).Encode(withQuiz)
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
			fmt.Fprintf(w, `{"authoritative_result":{"id":"%s","fudge_points":%s,"score":%v,"points_possible":%s}}`, f.version, f.fudge, total(), f.quizPossible)
		case r.URL.Path == "/api/quiz_sessions/qs1/results/"+f.version+"/session_item_results":
			comment, _ := json.Marshal(f.itemComment)
			fmt.Fprintf(w, `[{"item_id":"8001","attempt":2,"score":%s,"points_possible":15.0,"position":1,"graded_at":"2026-10-07T13:00:00Z","grading_method":"manual_grading","feedback":{"item_feedback":{},"grader_feedback":{"content":%s}},"scored_data":{"grade_status":"graded","value":"<p>x</p>"}},{"item_id":"8002","attempt":%d,"score":5.0,"points_possible":5.0,"position":2,"graded_at":null,"grading_method":"auto","feedback":{},"scored_data":{"value":"a"}}]`, f.itemScore, comment, max(f.secondAttempt, 2))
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
			item := body["results"].([]any)[0].(map[string]any)
			f.itemScore = item["score"].(json.Number).String()
			f.itemComment = item["feedback"].(map[string]any)["graderFeedback"].(map[string]any)["content"].(string)
			f.version = "901"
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

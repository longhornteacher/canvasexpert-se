package localui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/platform"
	"canvasexpertse/internal/workspace"
)

func correctionsHub(t *testing.T) (*Hub, string) {
	t.Helper()
	return correctionsHubWith(t, nil)
}

// correctionsHubWith serves extra routes before the shared ones; extra returns
// false for a path it does not handle.
func correctionsHubWith(t *testing.T, extra func(http.ResponseWriter, *http.Request) bool) (*Hub, string) {
	t.Helper()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if extra != nil && extra(w, r) {
			return
		}
		switch r.URL.Path {
		case "/api/v1/courses/7/assignments":
			fmt.Fprint(w, `[{"id":81,"course_id":7,"name":"Unit Test","points_possible":100,"assignment_group_id":2,"due_at":"2026-12-01T12:00:00Z"},{"id":82,"course_id":7,"name":"Daily Warmup","points_possible":10,"assignment_group_id":3,"due_at":"2026-12-10T12:00:00Z"}]`)
		case "/api/v1/courses/7/assignment_groups":
			fmt.Fprint(w, `[{"id":2,"name":"Major Grades"},{"id":3,"name":"Dailies"}]`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	previous := http.DefaultTransport
	http.DefaultTransport = server.Client().Transport
	t.Cleanup(func() { http.DefaultTransport = previous })
	h := newTestHub()
	h.root = makeWorkspace(t)
	h.loadCredentialFn = func() (platform.Credential, error) {
		return platform.Credential{Origin: server.URL, Token: "local-test"}, nil
	}
	config := domain.CourseConfig{Schema: 1, Instance: server.URL, Courses: []domain.Course{{ID: 7, Nickname: "Test Course", Current: true}}}
	if err := workspace.WriteDocument(filepath.Join(h.root, "context", "courses.md"), config, ""); err != nil {
		t.Fatal(err)
	}
	return h, h.root
}

func TestCorrectionsPageListsAssignmentsAndExplainsMissingSetup(t *testing.T) {
	h, _ := correctionsHub(t)
	page := hubGet(h, "/corrections?course=7")
	body := page.Body.String()
	if page.Code != 200 || !strings.Contains(body, "Unit Test") || !strings.Contains(body, "update your grading context") {
		t.Fatalf("assignments or setup message missing: %d %s", page.Code, body)
	}
	if strings.Index(body, "Daily Warmup") > strings.Index(body, "Unit Test") {
		t.Fatal("assignments are not most recent first")
	}
	if !strings.Contains(body, "<td>Major</td>") || !strings.Contains(body, "<td>Daily</td>") {
		t.Fatal("assignment group names did not decide Major or Daily")
	}
}

func TestCorrectionsPendingMajorEntriesSaveOnceAndRemove(t *testing.T) {
	h, root := correctionsHub(t)
	form := url.Values{"request_secret": {"nonce"}, "course": {"7"}, "assignment": {"81"}, "kind": {"major"}, "action": {"pending"},
		"assignment_name": {"Unit | Test"}, "pick": {"ref-a", "ref-b"}, "alias_ref-a": {"Pikachu"}, "alias_ref-b": {"Eevee"}}
	if got := hubPost(h, "/corrections", form, "http://invalid.example"); got.Code != http.StatusForbidden {
		t.Fatalf("accepted foreign form: %d", got.Code)
	}
	for i := 0; i < 2; i++ {
		if got := hubPost(h, "/corrections", form, h.origin); got.Code != http.StatusSeeOther {
			t.Fatalf("save failed: %d %s", got.Code, got.Body)
		}
	}
	data, err := os.ReadFile(filepath.Join(root, "context", "courses", "7", "corrections.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if strings.Count(text, "| ref-a |") != 1 || strings.Count(text, "- 81 | Unit / Test | ref-b | Eevee | ") != 1 || !strings.HasPrefix(text, "# Pending Major corrections") {
		t.Fatalf("unexpected file:\n%s", text)
	}
	if page := hubGet(h, "/corrections?course=7").Body.String(); !strings.Contains(page, "Pikachu") {
		t.Fatalf("pending entry not shown: %s", page)
	}
	form.Set("action", "pending_remove")
	form.Set("ref", "ref-a")
	if got := hubPost(h, "/corrections", form, h.origin); got.Code != http.StatusSeeOther {
		t.Fatalf("remove failed: %d", got.Code)
	}
	if left, _ := readPendingCorrections(root, 7); len(left) != 1 || left[0].Ref != "ref-b" {
		t.Fatalf("remove left %+v", left)
	}
}

const (
	correctionsStudents = `[{"id":101,"name":"Ana Sample"},{"id":102,"name":"Ben Sample"},{"id":103,"name":"Cam Sample"}]`
	// Ana: 6/10, untouched. Ben: 6, typed to 9 by hand. Cam: 6, then a new
	// attempt scored 9 with a comment.
	correctionsSubmissions = `[
{"id":1,"user_id":101,"assignment_id":82,"attempt":1,"entered_score":6,"score":5,"points_deducted":1,"graded_at":"2026-12-11T10:00:00Z","grader_id":9,"submission_comments":[]},
{"id":2,"user_id":102,"assignment_id":82,"attempt":1,"entered_score":9,"score":9,"graded_at":"2026-12-12T10:00:00Z","grader_id":9,"submission_comments":[]},
{"id":3,"user_id":103,"assignment_id":82,"attempt":2,"entered_score":9,"score":9,"graded_at":"2026-12-12T10:00:00Z","grader_id":9,"submission_comments":[{"author_id":9,"created_at":"2026-12-12T10:00:05Z","comment":"Stronger draft."}]}]`
	correctionsFeed = `[
{"user_id":101,"assignment_id":82,"entered_score":6,"graded_at":"2026-12-11T10:00:00Z"},
{"user_id":102,"assignment_id":82,"entered_score":6,"graded_at":"2026-12-11T10:00:00Z"},
{"user_id":103,"assignment_id":82,"entered_score":6,"graded_at":"2026-12-11T10:00:00Z"},
{"user_id":102,"assignment_id":82,"entered_score":9,"graded_at":"2026-12-12T10:00:00Z"},
{"user_id":103,"assignment_id":82,"entered_score":9,"graded_at":"2026-12-12T10:00:00Z"}]`
)

// gradedCorrectionsHub adds one graded Daily and records every Canvas write.
func gradedCorrectionsHub(t *testing.T) (*Hub, map[string]string, map[string]map[string]any) {
	t.Helper()
	writes := map[string]map[string]any{}
	h, root := correctionsHubWith(t, func(w http.ResponseWriter, r *http.Request) bool {
		path := strings.TrimPrefix(r.URL.Path, "/api/v1")
		if r.Method != http.MethodGet {
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			writes[r.Method+" "+path] = body
			fmt.Fprint(w, `{"id":1,"entered_score":8,"score":7}`)
			return true
		}
		switch path {
		case "/users/self":
			fmt.Fprint(w, `{"id":9}`)
		case "/courses/7/assignments/82":
			fmt.Fprint(w, `{"id":82,"course_id":7,"name":"Daily Warmup","points_possible":10,"grading_type":"points","assignment_group_id":3,"submission_types":["on_paper"]}`)
		case "/courses/7/enrollments":
			var users []map[string]any
			_ = json.Unmarshal([]byte(correctionsStudents), &users)
			out := []map[string]any{}
			for _, u := range users {
				out = append(out, map[string]any{"user_id": u["id"], "enrollment_state": "active", "user": u})
			}
			_ = json.NewEncoder(w).Encode(out)
		case "/courses/7/assignments/82/submissions", "/courses/7/students/submissions":
			fmt.Fprint(w, correctionsSubmissions)
		case "/courses/7/gradebook_history/feed":
			if r.URL.Query().Get("assignment_id") != "82" || r.URL.Query().Get("ascending") != "true" {
				t.Errorf("history read %s", r.URL.RawQuery)
			}
			fmt.Fprint(w, correctionsFeed)
		default:
			return false
		}
		return true
	})
	grading := "---\nschema: 1\ncorrections:\n  daily: half_back\n  major: agent\n  comment: \"Corrected {date}: {from} to {to}\"\n  teacher_call: \"My call {date}: {from} to {to}\"\n---\n"
	if err := os.WriteFile(filepath.Join(root, "context", "grading.md"), []byte(grading), 0o644); err != nil {
		t.Fatal(err)
	}
	previous := correctionsToday
	correctionsToday = func() time.Time { return time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { correctionsToday = previous })
	if page := hubGet(h, "/corrections?course=7&assignment=82"); page.Code != 200 {
		t.Fatalf("page = %d", page.Code)
	}
	students, err := workspace.OpenStudents(root)
	if err != nil {
		t.Fatal(err)
	}
	refs := map[string]string{}
	for _, st := range students.Rows {
		refs[strings.Fields(st.Name)[0]] = st.Ref
	}
	if len(refs) != 3 {
		t.Fatalf("students = %v", refs)
	}
	return h, refs, writes
}

func written(t *testing.T, writes map[string]map[string]any, user string) (grade, comment any) {
	t.Helper()
	body, ok := writes["PUT /courses/7/assignments/82/submissions/"+user]
	if !ok {
		t.Fatalf("no write for %s: %v", user, writes)
	}
	if s, ok := body["submission"].(map[string]any); ok {
		grade = s["posted_grade"]
	}
	if c, ok := body["comment"].(map[string]any); ok {
		comment = c["text_comment"]
	}
	return grade, comment
}

func TestCorrectionsPostWritesHalfBackAndKeepsHandScore(t *testing.T) {
	h, refs, writes := gradedCorrectionsHub(t)
	form := url.Values{"request_secret": {"nonce"}, "course": {"7"}, "assignment": {"82"}, "kind": {"daily"}, "action": {"post"},
		"pick": {refs["Ana"], refs["Ben"], refs["Cam"]}}
	if got := hubPost(h, "/corrections", form, h.origin); got.Code != http.StatusSeeOther {
		t.Fatalf("post = %d %s", got.Code, got.Body)
	}
	if len(writes) != 2 {
		t.Fatalf("a regraded attempt above half back must not be lowered unasked: %v", writes)
	}
	if grade, comment := written(t, writes, "101"); grade != "8" || comment != "Corrected Dec 21: 6 to 8" {
		t.Fatalf("half back wrote %v %v", grade, comment)
	}
	if grade, comment := written(t, writes, "102"); grade != nil || comment != "Corrected Dec 21: 6 to 9" {
		t.Fatalf("hand-entered score wrote %v %v", grade, comment)
	}
}

// The policy fills in a score; the teacher's typed score is the one posted.
func TestCorrectionsTeacherScoreBeatsPolicy(t *testing.T) {
	h, refs, writes := gradedCorrectionsHub(t)
	p := filepath.Join(h.root, "context", "grading.md")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(p, []byte(strings.Replace(string(b), "  major: agent\n", "  major: agent\n  cap_percent: 70\n", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	body := hubGet(h, "/corrections?course=7&assignment=82&kind=daily").Body.String()
	if !strings.Contains(body, `name="score_`+refs["Ana"]+`" value="7"`) || !strings.Contains(body, `name="score_`+refs["Cam"]+`" value=""`) || strings.Contains(body, "data-locked") {
		t.Fatalf("score boxes: %s", body)
	}
	form := url.Values{"request_secret": {"nonce"}, "course": {"7"}, "assignment": {"82"}, "kind": {"daily"}, "action": {"post"},
		"pick": {refs["Ana"], refs["Ben"], refs["Cam"]}, "score_" + refs["Ana"]: {"9.5"}, "score_" + refs["Ben"]: {""}, "score_" + refs["Cam"]: {"8"}}
	hubPost(h, "/corrections", form, h.origin)
	if grade, comment := written(t, writes, "101"); grade != "9.5" || comment != "Corrected Dec 21: 6 to 9.5" {
		t.Fatalf("typed score wrote %v %v", grade, comment)
	}
	if grade, _ := written(t, writes, "103"); grade != "8" || len(writes) != 2 {
		t.Fatalf("typed lower score wrote %v (%d writes)", grade, len(writes))
	}
}

func TestCorrectionsPostHoldsScoreChangedSincePageLoad(t *testing.T) {
	h, refs, writes := gradedCorrectionsHub(t)
	form := url.Values{"request_secret": {"nonce"}, "course": {"7"}, "assignment": {"82"}, "kind": {"daily"}, "action": {"post"},
		"pick": {refs["Ana"]}, "entered_" + refs["Ana"]: {"5"}}
	hubPost(h, "/corrections", form, h.origin)
	if len(writes) != 0 {
		t.Fatalf("posted over a changed score: %v", writes)
	}
}

func TestCorrectionsTrayAndMyCall(t *testing.T) {
	h, refs, writes := gradedCorrectionsHub(t)
	body := hubGet(h, "/corrections?course=7").Body.String()
	if strings.Count(body, `value="tray_call"`) != 1 || !strings.Contains(body, `name="ref" value="`+refs["Ben"]+`"`) || !strings.Contains(body, "your grading notes suggest 8") {
		t.Fatalf("tray should list only the hand edit: %s", body)
	}
	form := url.Values{"request_secret": {"nonce"}, "course": {"7"}, "assignment": {"82"}, "action": {"tray_call"},
		"ref": {refs["Ben"]}, "from": {"6"}, "to": {"9"}, "attempt": {"1"}}
	hubPost(h, "/corrections", form, h.origin)
	if grade, comment := written(t, writes, "102"); len(writes) != 1 || grade != nil || comment != "My call Dec 21: 6 to 9" {
		t.Fatalf("my call wrote %v %v (%d writes)", grade, comment, len(writes))
	}
}

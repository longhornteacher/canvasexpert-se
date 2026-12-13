package localui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/platform"
	"canvasexpertse/internal/workspace"
)

func TestScoringLocksPageRecordsBlankGradeAndReopens(t *testing.T) {
	const submission = `{"id":55,"assignment_id":81,"user_id":51,"attempt":2,"entered_score":null,"score":null,"user":{"id":51,"name":"Test Student"}}`
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("scoring locks must never write to Canvas: %s", r.Method)
			http.Error(w, "method", 405)
			return
		}
		switch r.URL.Path {
		case "/api/v1/courses/7/assignments/81":
			fmt.Fprint(w, `{"id":81,"course_id":7,"name":"Test Quiz","points_possible":100}`)
		case "/api/v1/courses/7/assignments/81/submissions":
			fmt.Fprint(w, "["+submission+"]")
		case "/api/v1/courses/7/assignments/81/submissions/51":
			fmt.Fprint(w, submission)
		default:
			t.Errorf("unexpected Canvas request %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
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
	roster, err := workspace.OpenStudents(h.root)
	if err != nil {
		t.Fatal(err)
	}
	student, err := roster.Upsert(server.URL, 51, "Test Student", "Test", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := roster.Save(); err != nil {
		t.Fatal(err)
	}
	path := scoringLocksPath + "?course=7&assignment=81"
	page := hubGet(h, path)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `value="51:2">Test Student (`+student.Alias+`) (attempt 2)`) {
		t.Fatalf("assignment selection did not render: %d %s", page.Code, page.Body)
	}
	form := url.Values{"request_secret": {"nonce"}, "canvas_origin": {server.URL}, "action": {"lock"}, "course": {"7"}, "assignment": {"81"}, "student": {"51:2"}, "scope": {"assignment"}, "points": {"0"}}
	if got := hubPost(h, scoringLocksPath, form, "http://invalid.example"); got.Code != http.StatusForbidden {
		t.Fatalf("accepted foreign form: %d", got.Code)
	}
	if got := hubPost(h, scoringLocksPath, form, h.origin); got.Code != http.StatusSeeOther || got.Header().Get("Location") != path {
		t.Fatalf("save did not redirect to assignment: %d %s", got.Code, got.Body)
	}
	page = hubGet(h, path)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Scoring lock saved") || !strings.Contains(page.Body.String(), "<td>0 / 100</td>") || !strings.Contains(page.Body.String(), "<td>Blank</td>") {
		t.Fatalf("saved zero and Canvas blank not separately shown: %d %s", page.Code, page.Body)
	}
	locks, err := workspace.ReadScoringLocks(h.root)
	if err != nil || !locks.Match(server.URL, 7, 81, 51, 3) {
		t.Fatalf("assignment lock not recorded: %+v %v", locks, err)
	}
	form.Set("action", "reopen")
	form.Set("student", "51")
	form.Set("attempt", "0")
	if got := hubPost(h, scoringLocksPath, form, h.origin); got.Code != http.StatusSeeOther {
		t.Fatalf("reopen did not redirect: %d %s", got.Code, got.Body)
	}
	locks, err = workspace.ReadScoringLocks(h.root)
	if err != nil || locks.HasAssignment(server.URL, 7, 81) {
		t.Fatalf("reopen did not remove lock: %+v %v", locks, err)
	}
}

func TestProtectedGradesAssignmentPickerAndOfflineFallback(t *testing.T) {
	var offline atomic.Bool
	var calls atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != http.MethodGet {
			t.Errorf("unexpected Canvas write %s", r.Method)
		}
		if r.URL.Path != "/api/v1/courses/7/assignments" {
			t.Errorf("unexpected request %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if offline.Load() {
			http.Error(w, "offline", 403)
			return
		}
		fmt.Fprint(w, `[{"id":9,"course_id":7,"name":"Same","due_at":"2026-12-14T16:00:00Z"},{"id":3,"course_id":7,"name":"Same"},{"id":4,"course_id":7,"name":""}]`)
	}))
	defer server.Close()
	previous := http.DefaultTransport
	http.DefaultTransport = server.Client().Transport
	t.Cleanup(func() { http.DefaultTransport = previous })
	h := newTestHub()
	h.root = makeWorkspace(t)
	h.loadCredentialFn = func() (platform.Credential, error) {
		return platform.Credential{Origin: server.URL, Token: "fixture"}, nil
	}
	config := domain.CourseConfig{Schema: 1, Instance: server.URL, Courses: []domain.Course{{ID: 7, Nickname: "Test", Current: true}}}
	if err := workspace.WriteDocument(filepath.Join(h.root, "context", "courses.md"), config, ""); err != nil {
		t.Fatal(err)
	}
	page := hubGet(h, "/scoring-locks?course=7")
	body := page.Body.String()
	if page.Code != 200 || !strings.Contains(body, `value="3"`) || !strings.Contains(body, `value="9"`) || !strings.Contains(body, "2026-12-14") || !strings.Contains(body, "Canvas assignment ID") {
		t.Fatalf("picker: %d %s", page.Code, body)
	}
	if strings.Index(body, `value="3"`) > strings.Index(body, `value="9"`) || !strings.Contains(body, "Untitled assignment") || !strings.Contains(body, "no due date") {
		t.Fatal("picker order or missing title/due date")
	}
	before := calls.Load()
	bad := hubGet(h, "/scoring-locks?course=999")
	if calls.Load() != before || !strings.Contains(bad.Body.String(), "choose one of your saved courses") {
		t.Fatal("invalid course read from Canvas")
	}
	offline.Store(true)
	page = hubGet(h, "/scoring-locks?course=7")
	if !strings.Contains(page.Body.String(), "Canvas assignment ID") || !strings.Contains(page.Body.String(), "Recorded locks") {
		t.Fatal("offline fallback missing")
	}
}

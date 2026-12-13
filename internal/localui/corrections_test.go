package localui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/platform"
	"canvasexpertse/internal/workspace"
)

func correctionsHub(t *testing.T) (*Hub, string) {
	t.Helper()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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

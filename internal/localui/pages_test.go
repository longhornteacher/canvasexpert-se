package localui

import (
	"encoding/json"
	"html/template"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/workspace"
)

// Every nav entry must lead to a registered page, and every page's CSP must
// follow its declaration.
func TestRegisteredPagesDriveNavAndCSP(t *testing.T) {
	h := newTestHub()
	for _, e := range navEntries() {
		path, _, _ := strings.Cut(e.href, "?")
		if pages[path] == nil {
			t.Errorf("nav entry %q points at unregistered %s", e.label, e.href)
		}
	}
	for path, p := range pages {
		w := httptest.NewRecorder()
		h.headers(w, httptest.NewRequest(http.MethodGet, h.origin+path, nil))
		csp := w.Header().Get("Content-Security-Policy")
		if has := strings.Contains(csp, "script-src 'self'"); has != (len(p.Scripts) > 0) {
			t.Errorf("%s: script-src %v, scripts %v", path, has, p.Scripts)
		}
		if has := strings.Contains(csp, "connect-src 'self'"); has != (p.Connect || hasAppearance(p)) {
			t.Errorf("%s: connect-src %v, Connect %v", path, has, p.Connect)
		}
	}
}

func TestCanvasHealthJSONUsesStableKeyAndSeparateLabel(t *testing.T) {
	h := newTestHub()
	h.canvasHealth = canvasHealthRejected
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, h.origin+"/_cse/canvas-health", nil))
	var got struct{ State, Label string }
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || got.State != "rejected" || got.Label == "" || got.Label == got.State {
		t.Fatalf("state key and label not separate: %q err=%v", w.Body.String(), err)
	}
}

func TestRenderTemplateFailureIsAPlain500(t *testing.T) {
	h := newTestHub()
	w := httptest.NewRecorder()
	h.render(w, 200, template.Must(template.New("x").Parse("partial {{.Missing.Field}}")), struct{ Missing *struct{ Field string } }{})
	if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "partial") {
		t.Fatalf("template error should not send a truncated page: %d %q", w.Code, w.Body.String())
	}
}

// /setup validates a token over the network, so it must not run under the hub
// lock that every other page waits on.
func TestSetupPageDoesNotNeedTheHubLock(t *testing.T) {
	h := newTestHub()
	h.mu.Lock()
	defer h.mu.Unlock()
	done := make(chan int, 1)
	go func() {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, h.origin+"/setup", nil))
		done <- w.Code
	}()
	select {
	case code := <-done:
		if code != http.StatusOK {
			t.Fatalf("setup page status %d", code)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("/setup waited for the hub lock")
	}
}

func TestWorkbenchNavigationAndToolbox(t *testing.T) {
	h := newTestHub()
	h.root = makeWorkspace(t)
	nav := hubNavFor("Home", "")
	for _, want := range []string{`href="/students"`, `href="/courses"`, `href="/toolbox"`, `href="/settings"`, `href="/how"`} {
		if !strings.Contains(nav, want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(nav, ">Classroom</a>") || strings.Contains(nav, ">Guide</a>") {
		t.Fatal("old primary navigation remains")
	}
	page := hubGet(h, "/toolbox")
	if page.Code != 200 || !strings.Contains(page.Body.String(), "All tasks") || !strings.Contains(page.Body.String(), "View prompt") {
		t.Fatalf("toolbox: %d %s", page.Code, page.Body.String())
	}
	if w := hubGet(h, "/toolbox?course=999"); w.Code != 400 || !strings.Contains(w.Body.String(), "Choose a course") {
		t.Fatalf("invalid scope: %d", w.Code)
	}
}

func TestToolboxCourseScopeIsValidatedAndRetained(t *testing.T) {
	h, root := studentsHub(t)
	cfg, _, err := h.readConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Courses = []domain.Course{{ID: 11, Nickname: "Course A", Current: true}, {ID: 22, Nickname: "Old", Current: false}}
	if err := workspace.WriteDocument(filepath.Join(root, "context", "courses.md"), cfg, ""); err != nil {
		t.Fatal(err)
	}
	w := hubGet(h, "/toolbox?course=11")
	body := w.Body.String()
	if w.Code != 200 || !strings.Contains(body, "Course A (course ID 11)") || !strings.Contains(body, `href="/students?course=11"`) {
		t.Fatalf("scope not retained: %d", w.Code)
	}
	if bad := hubGet(h, "/toolbox?course=22"); bad.Code != 400 {
		t.Fatalf("inactive scope accepted: %d", bad.Code)
	}
}

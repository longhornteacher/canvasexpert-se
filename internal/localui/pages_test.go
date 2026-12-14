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
		if code != http.StatusSeeOther {
			t.Fatalf("setup page status %d, want %d", code, http.StatusSeeOther)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("/setup waited for the hub lock")
	}
}

func TestWorkbenchNavigationAndRemovedTabs(t *testing.T) {
	h := newTestHub()
	h.root = makeWorkspace(t)
	nav := hubNavFor("Home", "")
	for _, want := range []string{`href="/students"`, `href="/courses"`, `href="/settings"`, `href="/how"`} {
		if !strings.Contains(nav, want) {
			t.Errorf("missing %s", want)
		}
	}
	for _, removed := range []string{`href="/toolbox"`, ">Toolbox</a>", ">Classroom</a>", ">Guide</a>"} {
		if strings.Contains(nav, removed) {
			t.Fatalf("removed navigation item remains: %s", removed)
		}
	}
	if w := hubGet(h, "/toolbox"); w.Code != http.StatusNotFound {
		t.Fatalf("/toolbox = %d, want 404", w.Code)
	}
	studentsNav := hubNavFor("Students", "")
	if strings.Contains(studentsNav, `class="hub-subnav"`) || strings.Contains(studentsNav, "Absences") || strings.Contains(studentsNav, "Protected grades") {
		t.Fatalf("Students sub-tabs should be removed: %s", studentsNav)
	}
}

func TestCoursesActiveFirstAndUnselectedCollapsible(t *testing.T) {
	h, root := studentsHub(t)
	cfg, _, err := h.readConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Courses = []domain.Course{{ID: 22, Nickname: "Old Course", Current: false}, {ID: 11, Nickname: "Active Course", Current: true}}
	if err := workspace.WriteDocument(filepath.Join(root, "context", "courses.md"), cfg, ""); err != nil {
		t.Fatal(err)
	}
	body := hubGet(h, "/courses").Body.String()
	activeIdx := strings.Index(body, "Active Course")
	otherDetailsIdx := strings.Index(body, `<details class="card courses-other">`)
	oldIdx := strings.Index(body, "Old Course")
	if activeIdx < 0 || otherDetailsIdx < 0 || oldIdx < 0 || !(activeIdx < otherDetailsIdx && otherDetailsIdx < oldIdx) {
		t.Fatalf("expected active course before collapsible other courses section: active=%d details=%d old=%d", activeIdx, otherDetailsIdx, oldIdx)
	}
}

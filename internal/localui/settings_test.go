package localui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	embedded "canvasexpertse"
	"canvasexpertse/internal/platform"
	"canvasexpertse/internal/workspace"
)

func TestRulesBrowsePopulatesDraftWithoutBindingAndCancellationKeepsIt(t *testing.T) {
	h := newTestHub()
	h.root = makeWorkspace(t)
	candidate := filepath.Join(t.TempDir(), "typed rules path")
	selected := t.TempDir()
	h.pickFolderFn = func(context.Context) (string, error) { return selected, nil }
	w := hubPost(h, "/rules/browse", url.Values{"request_secret": {h.secret}, "sync_root": {candidate}}, h.origin)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("browse returned %d", w.Code)
	}
	page := hubGet(h, w.Header().Get("Location")).Body.String()
	if !strings.HasPrefix(w.Header().Get("Location"), "/settings?") {
		t.Fatalf("Browse did not return to Settings: %s", w.Header().Get("Location"))
	}
	if !strings.Contains(page, `name="sync_root" value="`+selected+`"`) {
		t.Fatalf("chosen path was not populated: %s", page)
	}
	if _, err := os.Stat(filepath.Join(h.root, ".cse", "rules-location.json")); !os.IsNotExist(err) {
		t.Fatalf("Browse changed saved authority: %v", err)
	}
	h.pickFolderFn = func(context.Context) (string, error) { return "", nil }
	w = hubPost(h, "/rules/browse", url.Values{"request_secret": {h.secret}, "sync_root": {candidate}}, h.origin)
	page = hubGet(h, w.Header().Get("Location")).Body.String()
	if !strings.Contains(page, `name="sync_root" value="`+candidate+`"`) || !strings.Contains(page, "No folder picked") {
		t.Fatal("cancel did not preserve the typed draft")
	}
	if _, err := os.Stat(filepath.Join(h.root, ".cse", "rules-location.json")); !os.IsNotExist(err) {
		t.Fatalf("cancel changed saved authority: %v", err)
	}
	h.pickFolderFn = func(context.Context) (string, error) { return "", os.ErrPermission }
	w = hubPost(h, "/rules/browse", url.Values{"request_secret": {h.secret}, "sync_root": {candidate}}, h.origin)
	page = hubGet(h, w.Header().Get("Location")).Body.String()
	if !strings.Contains(page, `name="sync_root" value="`+candidate+`"`) || !strings.Contains(page, "paste the folder") {
		t.Fatal("chooser failure did not preserve paste fallback")
	}
	w = hubPost(h, "/rules-location", url.Values{"request_secret": {h.secret}, "action": {"save"}, "sync_root": {selected}}, h.origin)
	loc, err := workspace.GetRulesLocation(h.root)
	if w.Code != http.StatusSeeOther || err != nil || loc.Mode != "sync" || loc.RulesRoot != selected {
		t.Fatalf("explicit save did not bind the browsed folder: status=%d location=%+v err=%v", w.Code, loc, err)
	}
}

func TestSettingsSectionsKeepFormsAndUseTabScopedDrafts(t *testing.T) {
	h := newTestHub()
	h.root = makeWorkspace(t)
	mainPage := hubGet(h, "/settings")
	body := mainPage.Body.String()
	for _, removed := range []string{`class="hub-subnav"`, `>Connections</a>`, `>Preferences</a>`, `<summary>Advanced</summary>`, `Instruction files`, `Close CanvasExpert`} {
		if strings.Contains(body, removed) {
			t.Fatalf("Settings should not contain removed UI %q", removed)
		}
	}
	order := []string{
		`id="connections"`,
		`id="canvas-setup" open`,
		`id="rules"`,
		`<h2>Sync</h2>`,
		`id="preferences"`,
		`<h2>Hide names</h2>`,
		`<h2>Feedback voice</h2>`,
		`id="calendar"`,
		`<h2>School calendar</h2>`,
		`id="system"`,
		`<h2>System</h2>`,
		`id="appearance"`,
		`<h2>Appearance</h2>`,
	}
	last := -1
	for _, want := range order {
		idx := strings.Index(body, want)
		if idx < 0 {
			t.Fatalf("Settings page missing %q", want)
		}
		if idx < last {
			t.Fatalf("Settings section %q appeared out of order", want)
		}
		last = idx
	}
	if csp := mainPage.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") {
		t.Fatalf("Settings scripts are not allowed by CSP: %s", csp)
	}
	if !strings.Contains(body, `src="/_cse/drafts.js"`) || !strings.Contains(body, `data-draft-key="nonce"`) {
		t.Fatal("Settings draft retention is not attached to the current hub session")
	}
	script := hubGet(h, "/_cse/drafts.js").Body.String()
	if !strings.Contains(script, "sessionStorage") || strings.Contains(script, "localStorage") || strings.Contains(script, "request_secret") {
		t.Fatal("Settings drafts must be tab-scoped and exclude request secrets")
	}
}

func TestSettingsCollapsibleSetupBoxOpenStateAndRedirect(t *testing.T) {
	h := newTestHub()
	h.root = makeWorkspace(t)
	h.loadCredentialFn = func() (platform.Credential, error) {
		return platform.Credential{Origin: "https://school.instructure.com", Token: "tok"}, nil
	}
	h.setup.redirectSettings = func(w http.ResponseWriter, r *http.Request, target, notice, message string) {
		h.mu.Lock()
		h.redirect(w, r, target, notice, message)
		h.mu.Unlock()
	}
	// Connected by default: collapsible setup box is closed.
	closedBody := hubGet(h, "/settings").Body.String()
	if strings.Contains(closedBody, `id="canvas-setup" open`) || !strings.Contains(closedBody, `<summary>Replace Canvas token</summary>`) {
		t.Fatal("connected Settings should render the setup box collapsed")
	}
	// Explicit setup=1 opens the collapsible box.
	openBody := hubGet(h, "/settings?setup=1").Body.String()
	if !strings.Contains(openBody, `id="canvas-setup" open`) {
		t.Fatal("setup=1 did not expand the collapsible setup box")
	}
	// GET /setup in hub mode redirects to the collapsible setup box in Settings.
	w := hubGet(h, "/setup")
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/settings?setup=1#canvas-setup" {
		t.Fatalf("GET /setup = %d %q, want 303 to /settings?setup=1#canvas-setup", w.Code, w.Header().Get("Location"))
	}
	// POST /setup with return=settings redirects back to Settings on validation error without leaking the token.
	w = hubPost(h, "/setup", url.Values{"request_secret": {h.secret}, "return": {"settings"}, "origin": {"http://insecure.example"}, "token": {"SECRET-TOKEN"}}, h.origin)
	loc := w.Header().Get("Location")
	if w.Code != http.StatusSeeOther || !strings.HasPrefix(loc, "/settings?") || !strings.Contains(loc, "setup=1") || strings.Contains(loc, "SECRET-TOKEN") {
		t.Fatalf("POST /setup error redirect = %d %q", w.Code, loc)
	}
}

func TestRulesBrowseDoesNotHoldHubMutex(t *testing.T) {
	h := newTestHub()
	h.root = makeWorkspace(t)
	started, release := make(chan struct{}), make(chan struct{})
	h.pickFolderFn = func(context.Context) (string, error) {
		close(started)
		<-release
		return "", nil
	}
	browseDone := make(chan struct{})
	go func() {
		defer close(browseDone)
		hubPost(h, "/rules/browse", url.Values{"request_secret": {h.secret}}, h.origin)
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("folder chooser did not start")
	}
	// The chooser is still open: the hub mutex must be free right now.
	if !h.mu.TryLock() {
		t.Fatal("hub mutex is held while the native chooser is open")
	}
	h.mu.Unlock()
	// Settings must render before the chooser returns. A held lock would block
	// forever, so the timeout only bounds slow rendering, not the check.
	navDone := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		navDone <- hubGet(h, "/settings")
	}()
	select {
	case response := <-navDone:
		if response.Code != http.StatusOK {
			t.Fatalf("settings navigation returned %d", response.Code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("settings navigation waited for the native chooser")
	}
	close(release)
	select {
	case <-browseDone:
	case <-time.After(time.Second):
		t.Fatal("browse did not finish after chooser returned")
	}
}

func TestRulesTestChecksSavedAuthorityWithoutWritesOrDraftBinding(t *testing.T) {
	h := newTestHub()
	h.root = makeWorkspace(t)
	syncRoot := t.TempDir()
	if _, err := workspace.SetRulesLocation(h.root, syncRoot, embedded.WorkspaceTemplate, "workspace-template"); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(syncRoot, "context", "test-sentinel.txt")
	if err := os.WriteFile(sentinel, []byte("keep this"), 0o600); err != nil {
		t.Fatal(err)
	}
	bindingPath := filepath.Join(h.root, ".cse", "rules-location.json")
	bindingBefore, err := os.ReadFile(bindingPath)
	if err != nil {
		t.Fatal(err)
	}
	candidate := t.TempDir()
	w := hubPost(h, "/rules/test", url.Values{"request_secret": {h.secret}, "sync_root": {candidate}}, h.origin)
	page := hubGet(h, w.Header().Get("Location")).Body.String()
	if !strings.Contains(page, "Folder check: Available") || !strings.Contains(page, `name="sync_root" value="`+candidate+`"`) {
		t.Fatalf("test did not report saved-folder result while preserving the draft: %s", page)
	}
	bindingAfter, err := os.ReadFile(bindingPath)
	if err != nil || string(bindingAfter) != string(bindingBefore) {
		t.Fatalf("Test changed saved authority: %v", err)
	}
	if got, err := os.ReadFile(sentinel); err != nil || string(got) != "keep this" {
		t.Fatalf("Test changed UserSync contents: %q %v", got, err)
	}
}

func TestUseInstallKeepsExplicitReturnSemantics(t *testing.T) {
	h := newTestHub()
	h.root = makeWorkspace(t)
	syncRoot := t.TempDir()
	if _, err := workspace.SetRulesLocation(h.root, syncRoot, embedded.WorkspaceTemplate, "workspace-template"); err != nil {
		t.Fatal(err)
	}
	w := hubPost(h, "/rules-location", url.Values{"request_secret": {h.secret}, "action": {"local"}, "sync_root": {syncRoot}}, h.origin)
	loc, err := workspace.GetRulesLocation(h.root)
	if w.Code != http.StatusSeeOther || err != nil || loc.Mode != "local" {
		t.Fatalf("Use UserInstall failed to return to local rules: status=%d location=%+v err=%v", w.Code, loc, err)
	}
}

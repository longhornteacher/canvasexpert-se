package localui

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"canvasexpertse/internal/workflow"
)

func reviewModelFixture() workflow.ReviewModel {
	return workflow.ReviewModel{Kind: "Assignment scores", Title: "Essay", Cards: []workflow.ReviewCard{
		{Ref: "s-a", Attempt: 1, Total: "9 / 10", Submission: "student response", Comment: "Assessment: 9 / 10\n\nNice <b>work</b>", TeacherNote: "private-note", Late: "late 1d 3h", LateBasis: "school-day accommodation", Facts: []workflow.ReviewFact{{Label: "Current Canvas timing", Value: "status automatic; late=false; seconds=0"}, {Label: "Proposed timing", Value: "late 3600 seconds"}}, Digest: "d1"},
		{Ref: "s-b", Attempt: 1, Total: "5 / 10", Comment: "Needs more", RubricComments: []workflow.ReviewFact{{Label: "Evidence", Value: "Item 1: Specific.\nItem 2: Cite a line."}}, Digest: "d2"},
		{Ref: "s-c", Attempt: 1, Hold: "unreadable evidence", Digest: "d3"},
	}}
}

func reviewTestHandler(t *testing.T, posted *map[string]bool) *reviewHandler {
	model := reviewModelFixture()
	return &reviewHandler{origin: "http://127.0.0.1:1234", secret: "secret", path: filepath.Join(t.TempDir(), "results.md"), ctx: context.Background(), done: make(chan struct{}),
		build: func() (workflow.ReviewModel, error) { return model, nil },
		post: func(_ context.Context, skip map[string]bool) (ReviewPostResult, error) {
			*posted = skip
			return ReviewPostResult{Status: "completed", Summary: "ok"}, nil
		}}
}

func reviewForm(h *reviewHandler, token, action string, extra url.Values) *http.Request {
	m := reviewModelFixture()
	f := url.Values{"request_secret": {h.secret}, "token": {token}, "action": {action}, "ref_0": {"s-a"}, "ref_1": {"s-b"}, "ref_2": {"s-c"}, "status_0": {"approved"}, "status_1": {"approved"}}
	for k, v := range extra {
		f[k] = v
	}
	_ = m
	r := httptest.NewRequest(http.MethodPost, h.origin+"/submit", strings.NewReader(f.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Origin", h.origin)
	return r
}

func TestReviewPageShowsPlainTextAndMarksPrivateNotes(t *testing.T) {
	var skip map[string]bool
	h := reviewTestHandler(t, &skip)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, h.origin+"/review", nil))
	body := w.Body.String()
	if w.Code != 200 || !strings.Contains(body, "Nice &lt;b&gt;work&lt;/b&gt;") || !strings.Contains(body, "Teacher only (not posted)") || !strings.Contains(body, "school-day accommodation") || !strings.Contains(body, "Current Canvas timing") || !strings.Contains(body, "Proposed timing") || !strings.Contains(body, "On hold, won't post: unreadable evidence") {
		t.Fatal(body)
	}
	if strings.Index(body, `<pre class="work">student response</pre>`) < 0 || strings.Index(body, `<pre class="work">student response</pre>`) > strings.Index(body, `Feedback to be posted`) {
		t.Fatal("student evidence should appear before proposed feedback")
	}
	if !strings.Contains(body, "Rubric comments to be posted") || !strings.Contains(body, "<b>Evidence</b><pre>Item 1: Specific.\nItem 2: Cite a line.</pre>") {
		t.Fatal("rubric criterion comments should show with their line breaks")
	}
	for _, want := range []string{"Only approved items are posted", "prefers-color-scheme:dark", "color:var(--accent-ink)", "summary:focus-visible", "On hold"} {
		if !strings.Contains(body, want) {
			t.Errorf("review page missing styling or scope detail %q", want)
		}
	}
}

func TestReviewPostSkipsRevisedAndHeldAndSavesNotes(t *testing.T) {
	var skip map[string]bool
	h := reviewTestHandler(t, &skip)
	token := reviewModelFixture().ReviewDigest()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, reviewForm(h, token, "post", url.Values{"status_1": {"revise"}, "note_1": {"too harsh"}}))
	if w.Code != 200 || h.outcome == nil || h.outcome.Status != "completed" {
		t.Fatal(w.Code, w.Body.String())
	}
	if !skip["s-b"] || !skip["s-c"] || skip["s-a"] {
		t.Fatalf("wrong skip set: %v", skip)
	}
	if len(h.outcome.Revise) != 1 || h.outcome.Revise[0].Note != "too harsh" || len(h.outcome.Held) != 1 {
		t.Fatalf("%+v", h.outcome)
	}
	st, err := workflow.LoadReviewState(h.path)
	if err != nil || st.Items["s-b"].Status != "revise" || st.Items["s-b"].Note != "too harsh" {
		t.Fatal(st, err)
	}
	if _, err := os.Stat(h.path); !os.IsNotExist(err) {
		t.Fatal("review must not create or touch the results file")
	}
}

func TestReviewRefusesChangedFileAndSendRevisionsPostsNothing(t *testing.T) {
	var skip map[string]bool
	h := reviewTestHandler(t, &skip)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, reviewForm(h, "stale-token", "post", nil))
	if w.Code != 409 || skip != nil || h.outcome != nil {
		t.Fatal("stale page must not post", w.Code)
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, reviewForm(h, reviewModelFixture().ReviewDigest(), "revise", nil))
	if w.Code != 200 || skip != nil || h.outcome.Status != "held" {
		t.Fatal("send revisions must not post")
	}
}

func TestReviewRejectsWrongSecret(t *testing.T) {
	var skip map[string]bool
	h := reviewTestHandler(t, &skip)
	r := reviewForm(h, reviewModelFixture().ReviewDigest(), "post", url.Values{"request_secret": {"nope"}})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 || skip != nil {
		t.Fatal(w.Code)
	}
}

func TestReviewCreateWholeRefusesPostWithRevisionAndSandboxesFrames(t *testing.T) {
	model := workflow.ReviewModel{Kind: "New assignment", Title: "T", AllOrNothing: true, Notice: "limits", Cards: []workflow.ReviewCard{
		{Ref: "a", Frames: []workflow.ReviewFrame{{Label: "Directions", HTML: "<p onclick=x>Hi</p>"}}, Key: "B", Digest: "1"},
		{Ref: "b", Digest: "2"}}}
	called := false
	h := &reviewHandler{origin: "http://127.0.0.1:1234", secret: "secret", path: filepath.Join(t.TempDir(), "r.md"), ctx: context.Background(), done: make(chan struct{}),
		build: func() (workflow.ReviewModel, error) { return model, nil },
		post: func(context.Context, map[string]bool) (ReviewPostResult, error) {
			called = true
			return ReviewPostResult{Status: "completed"}, nil
		}}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, h.origin+"/review", nil))
	body := w.Body.String()
	if !strings.Contains(body, `<iframe sandbox srcdoc="&lt;p onclick=x&gt;Hi`) || !strings.Contains(body, "Answer key (teacher only)") || !strings.Contains(body, "Create in Canvas") {
		t.Fatal(body)
	}
	f := url.Values{"request_secret": {"secret"}, "token": {model.ReviewDigest()}, "action": {"post"}, "ref_0": {"a"}, "ref_1": {"b"}, "status_0": {"revise"}, "status_1": {"approved"}}
	r := httptest.NewRequest(http.MethodPost, h.origin+"/submit", strings.NewReader(f.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Origin", h.origin)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 409 || called || h.outcome != nil {
		t.Fatal("a created-whole item with a revision must not post", w.Code)
	}
}

func TestReviewWholeEditBlockedByHeldCard(t *testing.T) {
	model := workflow.ReviewModel{Kind: "Edit", Title: "T", AllOrNothing: true, Action: "Apply edit", Cards: []workflow.ReviewCard{{Ref: "edit", Hold: "Canvas changed", Digest: "1"}}}
	called := false
	h := &reviewHandler{origin: "http://127.0.0.1:1234", secret: "secret", path: filepath.Join(t.TempDir(), "r.md"), ctx: context.Background(), done: make(chan struct{}),
		build: func() (workflow.ReviewModel, error) { return model, nil },
		post: func(context.Context, map[string]bool) (ReviewPostResult, error) {
			called = true
			return ReviewPostResult{Status: "completed"}, nil
		}}
	f := url.Values{"request_secret": {"secret"}, "token": {model.ReviewDigest()}, "action": {"post"}, "ref_0": {"edit"}}
	r := httptest.NewRequest(http.MethodPost, h.origin+"/submit", strings.NewReader(f.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Origin", h.origin)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 409 || called || !strings.Contains(w.Body.String(), "Apply edit") {
		t.Fatal(w.Code, called)
	}
}

func TestReviewReportsActualPostOutcomeAndSavedPath(t *testing.T) {
	for _, status := range []string{"completed", "partial", "held"} {
		t.Run(status, func(t *testing.T) {
			var skip map[string]bool
			h := reviewTestHandler(t, &skip)
			h.post = func(context.Context, map[string]bool) (ReviewPostResult, error) {
				var err error
				if status != "completed" {
					err = errors.New("synthetic write failure")
				}
				return ReviewPostResult{Status: status, Summary: "actual outcome", Path: "archive/assignment.md"}, err
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, reviewForm(h, reviewModelFixture().ReviewDigest(), "post", nil))
			if w.Code != 200 || h.outcome.Status != status || h.outcome.Path != "archive/assignment.md" || !strings.Contains(w.Body.String(), "Review outcome: "+status) || !strings.Contains(w.Body.String(), "actual outcome") {
				t.Fatalf("status %d: %+v", w.Code, h.outcome)
			}
		})
	}
}

func TestReviewExtraActionAndTestButton(t *testing.T) {
	model := reviewModelFixture()
	model.PostLabel, model.Test = "Send approved emails", true
	model.Actions = []workflow.ReviewAction{{Value: "drafts", Label: "Fill Outlook Drafts only"}}
	var got string
	tested := 0
	h := &reviewHandler{origin: "http://127.0.0.1:1234", secret: "secret", path: filepath.Join(t.TempDir(), "results.md"), ctx: context.Background(), done: make(chan struct{}),
		build: func() (workflow.ReviewModel, error) { return model, nil },
		post: func(ctx context.Context, _ map[string]bool) (ReviewPostResult, error) {
			got = ReviewActionFrom(ctx)
			return ReviewPostResult{Status: "completed"}, nil
		},
		test: func(context.Context) (string, error) { tested++; return "Sent a test copy.", nil }}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, h.origin+"/review", nil))
	for _, want := range []string{"Send approved emails", "Fill Outlook Drafts only", "Send a test to me"} {
		if !strings.Contains(w.Body.String(), want) {
			t.Fatalf("page missing %q", want)
		}
	}
	r := reviewForm(h, model.ReviewDigest(), "post", nil)
	r.URL.Path = "/test"
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if tested != 1 || h.outcome != nil || !strings.Contains(w.Body.String(), "Sent a test copy.") {
		t.Fatalf("test button must not finish the review: tested=%d outcome=%v", tested, h.outcome)
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, reviewForm(h, model.ReviewDigest(), "drafts", nil))
	if got != "drafts" || h.outcome == nil {
		t.Fatalf("extra action not passed to the poster: %q", got)
	}
}

func TestReviewReadyProbeIsReadOnlyAndNonblocking(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	built := 0
	h := &reviewHandler{origin: "http://127.0.0.1:1234", secret: "private-secret", reviewID: "00112233445566778899aabbccddeeff", ctx: ctx, done: make(chan struct{}), build: func() (workflow.ReviewModel, error) { built++; return workflow.ReviewModel{}, nil }}
	probe := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodHead, h.origin+"/_cse/review-ready", nil))
		return w
	}
	w := probe()
	if w.Code != 204 || w.Header().Get("X-CSE-Review-ID") != h.reviewID || built != 0 || strings.Contains(w.Header().Get("X-CSE-Review-ID"), h.secret) {
		t.Fatalf("bad ready probe: %d %v", w.Code, w.Header())
	}
	h.mu.Lock()
	w = probe()
	h.mu.Unlock()
	if w.Code != 410 {
		t.Fatalf("busy review offered: %d", w.Code)
	}
	cancel()
	w = probe()
	if w.Code != 410 {
		t.Fatalf("canceled review offered: %d", w.Code)
	}
}

package localui

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"canvasexpertse/internal/hubcoord"
)

func TestWorkbenchReviewDiscoveryAndRevalidation(t *testing.T) {
	id := "00112233445566778899aabbccddeeff"
	var ready atomic.Bool
	ready.Store(true)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead || r.URL.Path != "/_cse/review-ready" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if !ready.Load() {
			w.WriteHeader(410)
			return
		}
		w.Header().Set("X-CSE-Review-ID", id)
		w.WriteHeader(204)
	}))
	defer server.Close()
	h := newTestHub()
	h.root = t.TempDir()
	release := hubcoord.MarkReview(h.root, server.URL, "private subject", id)
	defer release()
	list := hubGet(h, "/workbench/reviews")
	var got struct {
		Reviews []string `json:"reviews"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &got); err != nil || len(got.Reviews) != 1 || got.Reviews[0] != id || strings.Contains(list.Body.String(), server.URL) || strings.Contains(list.Body.String(), "private subject") {
		t.Fatalf("bad discovery: %s %v", list.Body.String(), err)
	}
	opened := hubGet(h, "/workbench/review?id="+id)
	if opened.Code != http.StatusSeeOther || opened.Header().Get("Location") != server.URL+"/review" || opened.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("bad open: %d %v", opened.Code, opened.Header())
	}
	ready.Store(false)
	closed := hubGet(h, "/workbench/review?id="+id)
	if closed.Code != http.StatusGone || !strings.Contains(closed.Body.String(), "This review has closed") {
		t.Fatalf("closed review: %d %s", closed.Code, closed.Body.String())
	}
}

func TestReadyReviewRejectsMismatchRedirectAndLegacy(t *testing.T) {
	id := "00112233445566778899aabbccddeeff"
	for _, tc := range []struct {
		name   string
		status int
		header string
	}{{"wrong id", 204, "11223344556677889900aabbccddeeff"}, {"redirect", 302, id}, {"gone", 410, id}} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("X-CSE-Review-ID", tc.header)
				if tc.status == 302 {
					w.Header().Set("Location", "http://example.invalid/")
				}
				w.WriteHeader(tc.status)
			}))
			defer server.Close()
			rec := hubcoord.PageRecord{Kind: "review", URL: server.URL, ReviewID: id}
			if readyReview(context.Background(), rec) {
				t.Fatal("invalid review accepted")
			}
		})
	}
	if readyReview(context.Background(), hubcoord.PageRecord{Kind: "review", URL: "http://127.0.0.1:1"}) || readyReview(context.Background(), hubcoord.PageRecord{Kind: "review", URL: "http://example.com:123", ReviewID: id}) {
		t.Fatal("legacy or foreign review accepted")
	}
}
func TestReadyReviewsReturnsOnlyOpaqueSortedIDs(t *testing.T) {
	h := newTestHub()
	h.root = t.TempDir()
	ids := []string{"11223344556677889900aabbccddeeff", "00112233445566778899aabbccddeeff"}
	for _, id := range ids {
		id := id
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-CSE-Review-ID", id)
			w.WriteHeader(204)
		}))
		defer srv.Close()
		defer hubcoord.MarkReview(h.root, srv.URL, "private", id)()
	}
	w := hubGet(h, "/workbench/reviews")
	var result struct {
		Reviews []string `json:"reviews"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || len(result.Reviews) != 2 || result.Reviews[0] != ids[1] || result.Reviews[1] != ids[0] {
		t.Fatalf("reviews: %s %v", w.Body.String(), err)
	}
}

func TestReadyReviewTimesOutWithoutDeletingMarker(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-release }))
	defer server.Close()
	defer close(release)
	id := "00112233445566778899aabbccddeeff"
	root := t.TempDir()
	defer hubcoord.MarkReview(root, server.URL, "", id)()
	if readyReview(context.Background(), hubcoord.PageRecord{Kind: "review", URL: server.URL, ReviewID: id}) {
		t.Fatal("timed out review offered")
	}
	if len(hubcoord.OpenPageRecords(root)) != 1 {
		t.Fatal("failed HTTP probe removed marker")
	}
}

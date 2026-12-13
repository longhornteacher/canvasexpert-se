package localui

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sort"
	"time"

	"canvasexpertse/internal/hubcoord"
)

func init() {
	register(page{Path: "/workbench/reviews", Unlocked: true, Handle: (*Hub).workbenchReviews}, page{Path: "/workbench/review", Unlocked: true, Handle: (*Hub).workbenchReview})
}
func validReviewID(id string) bool {
	if len(id) != 32 {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}
func readyReview(ctx context.Context, r hubcoord.PageRecord) bool {
	if r.Kind != "review" || !validReviewID(r.ReviewID) || !hubcoord.ValidLocalOrigin(r.URL) {
		return false
	}
	transport := &http.Transport{Proxy: nil, DisableKeepAlives: true}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 500 * time.Millisecond, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, r.URL+"/_cse/review-ready", nil)
	if err != nil {
		return false
	}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusNoContent && resp.Header.Get("X-CSE-Review-ID") == r.ReviewID
}
func (h *Hub) readyReviews(ctx context.Context) []hubcoord.PageRecord {
	if h.root == "" {
		return []hubcoord.PageRecord{}
	}
	records := hubcoord.OpenPageRecords(h.root)
	counts := map[string]int{}
	for _, r := range records {
		if r.Kind == "review" && validReviewID(r.ReviewID) {
			counts[r.ReviewID]++
		}
	}
	out := make([]hubcoord.PageRecord, 0)
	for _, r := range records {
		if counts[r.ReviewID] == 1 && readyReview(ctx, r) {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ReviewID < out[j].ReviewID })
	return out
}
func (h *Hub) workbenchReviews(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	ids := []string{}
	for _, rec := range h.readyReviews(r.Context()) {
		ids = append(ids, rec.ReviewID)
	}
	_ = json.NewEncoder(w).Encode(struct {
		Reviews []string `json:"reviews"`
	}{ids})
}
func (h *Hub) workbenchReview(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	q := r.URL.Query()
	id := q.Get("id")
	if len(q) == 1 && len(q["id"]) == 1 && validReviewID(id) {
		var match hubcoord.PageRecord
		count := 0
		if h.root != "" {
			for _, rec := range hubcoord.OpenPageRecords(h.root) {
				if rec.Kind == "review" && rec.ReviewID == id {
					match = rec
					count++
				}
			}
		}
		if count == 1 && readyReview(r.Context(), match) {
			http.Redirect(w, r, match.URL+"/review", http.StatusSeeOther)
			return
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusGone)
	_, _ = w.Write([]byte(`<!doctype html><html lang="en"><meta charset="utf-8"><title>Review closed</title><h1>This review has closed</h1><a href="/">Back to Home</a></html>`))
}

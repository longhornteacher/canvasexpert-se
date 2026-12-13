package hubcoord

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenPagesListsLivePagesAndDropsClosedOnes(t *testing.T) {
	root := t.TempDir()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	release := MarkPage(root, "review", "http://"+listener.Addr().String(), filepath.Join(root, "courses", "results.md"))
	if open := OpenPages(root); len(open) != 1 || open[0] != "review" {
		t.Fatalf("open page not listed: %v", open)
	}
	if rec, ok := FindPage(root, "review", filepath.Join(root, "courses", "results.md")); !ok || rec.URL != "http://"+listener.Addr().String() {
		t.Fatalf("page not found by its file: %+v %v", rec, ok)
	}
	if _, ok := FindPage(root, "review", filepath.Join(root, "courses")); !ok {
		t.Fatal("page not found by its folder")
	}
	if _, ok := FindPage(root, "review", filepath.Join(root, "courses", "other.md")); ok {
		t.Fatal("another file matched")
	}
	_ = listener.Close()
	if open := OpenPages(root); len(open) != 0 {
		t.Fatalf("closed page still listed: %v", open)
	}
	entries, _ := os.ReadDir(filepath.Join(CanonicalRoot(root), ".cse", pagesDir))
	if len(entries) != 0 {
		t.Fatalf("stale record kept: %d", len(entries))
	}
	release() // removing an already-dropped record is harmless
	if MarkPage("", "review", "http://127.0.0.1:1", "") == nil {
		t.Fatal("empty root must return a no-op release")
	}
}

func TestReviewMarkersHaveIndependentIDs(t *testing.T) {
	root := t.TempDir()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	origin := "http://" + listener.Addr().String()
	releaseA := MarkReview(root, origin, "", "00112233445566778899aabbccddeeff")
	defer releaseA()
	releaseB := MarkReview(root, origin, "", "11223344556677889900aabbccddeeff")
	defer releaseB()
	legacy := MarkPage(root, "review", origin, "")
	defer legacy()
	records := OpenPageRecords(root)
	if len(records) != 3 {
		t.Fatalf("review markers: %+v", records)
	}
	seen := map[string]bool{}
	for _, r := range records {
		seen[r.ReviewID] = true
	}
	if !seen[""] || !seen["00112233445566778899aabbccddeeff"] || !seen["11223344556677889900aabbccddeeff"] {
		t.Fatalf("ids: %+v", seen)
	}
	releaseA()
	if len(OpenPageRecords(root)) != 2 {
		t.Fatal("closing one marker removed another")
	}
}

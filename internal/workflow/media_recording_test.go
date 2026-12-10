package workflow

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// Canvas's media download can answer with a DASH playlist instead of the
// recording (seen live 2026-12-10); that is not the student's recording and
// must not be saved as one. When the recording is already among the uploads,
// the media download is not attempted at all.
func TestMediaRecordingRejectsPlaylistAndSkipsDuplicate(t *testing.T) {
	var fetched int
	s, server := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		fetched++
		_, _ = io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?>`+"\n"+`<MPD xmlns="urn:mpeg:dash:schema:mpd:2011"></MPD>`)
	})
	sub := Submission{Type: "media_recording", Attempt: 1}
	sub.MediaComment = &struct {
		URL         string `json:"url"`
		DisplayName string `json:"display_name"`
		MediaType   string `json:"media_type"`
		ContentType string `json:"content-type"`
	}{URL: server.URL + "/users/5/media_download?type=mp4", DisplayName: "item.m4v"}
	dir := filepath.Join("courses", "T", "a", "attachments", "s-1", "attempt-1")

	item := s.mediaRecording(context.Background(), dir, sub)
	if item == nil || item.HasOriginal() || item.Status != "failed" || item.Reason == "" {
		t.Fatalf("playlist kept as a recording: %+v", item)
	}
	if _, err := os.Stat(filepath.Join(s.Root, dir, "recording-item.m4v")); !os.IsNotExist(err) {
		t.Fatalf("playlist file left in the packet: %v", err)
	}

	fetched = 0
	sub.Attachments = []Attachment{{ID: 9, Filename: "reading.webm", ContentType: "video"}}
	if item := s.mediaRecording(context.Background(), dir, sub); item != nil || fetched != 0 {
		t.Fatalf("downloaded a duplicate of the uploaded recording: %+v (%d requests)", item, fetched)
	}
}

func TestIsRecordingFile(t *testing.T) {
	for _, c := range []struct {
		ct, name string
		want     bool
	}{{"video", "x", true}, {"audio/mpeg", "x", true}, {"", "Reading.WEBM", true}, {"application/pdf", "essay.pdf", false}} {
		if got := isRecordingFile(c.ct, c.name); got != c.want {
			t.Errorf("%q %q: %v", c.ct, c.name, got)
		}
	}
}

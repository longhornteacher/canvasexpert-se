package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"canvasexpertse/internal/media"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// read_audio returns a recording's audio track as MCP audio content plus a
// text block describing it; plain audio files pass through unchanged, and
// files it cannot open, or audio over the limit, are refused with a reason.
func TestReadAudioReturnsAudioContent(t *testing.T) {
	ctx := context.Background()
	s := &Server{root: t.TempDir()}
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "test"}, nil)
	s.registerAudioTool(server)
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "test"}, nil)
	st, ct := mcp.NewInMemoryTransports()
	ss, err := server.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()

	video, err := os.ReadFile(filepath.Join("..", "media", "testdata", "video-with-audio.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	var want bytes.Buffer
	if _, err := media.ExtractAudio(bytes.NewReader(video), int64(len(video)), &want); err != nil {
		t.Fatal(err)
	}
	mp3 := append([]byte("ID3\x03\x00\x00\x00\x00\x00\x00"), bytes.Repeat([]byte{0xAA}, 50)...)
	dir := filepath.Join(s.root, "courses", "c", "packet", "attachments", "s-1", "attempt-1")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for name, b := range map[string][]byte{"rec.webm": video, "rec.mp3": mp3, "real.webm": {0x1A, 0x45, 0xDF, 0xA3, 1, 2, 3, 4}, "notes.txt": []byte("hello")} {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	rel := "courses/c/packet/attachments/s-1/attempt-1/"
	call := func(name string, wantError bool) *mcp.CallToolResult {
		t.Helper()
		r, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "read_audio", Arguments: map[string]any{"path": rel + name}})
		if err != nil {
			t.Fatal(err)
		}
		if r.IsError != wantError {
			t.Fatalf("%s isError=%v content=%v", name, r.IsError, r.Content)
		}
		return r
	}

	r := call("rec.webm", false)
	var meta audioMeta
	if len(r.Content) != 2 || json.Unmarshal([]byte(r.Content[0].(*mcp.TextContent).Text), &meta) != nil {
		t.Fatalf("want a text block and an audio block: %v", r.Content)
	}
	audio, ok := r.Content[1].(*mcp.AudioContent)
	if !ok || audio.MIMEType != "audio/mp4" || !bytes.Equal(audio.Data, want.Bytes()) {
		t.Fatalf("audio content wrong: %T", r.Content[1])
	}
	if meta.Path != rel+"rec.webm" || meta.Codec != "mp4a" || meta.DurationSeconds != 5 || meta.AudioBytes != int64(want.Len()) || meta.AudioKbps == 0 {
		t.Fatalf("metadata wrong: %+v", meta)
	}

	r = call("rec.mp3", false)
	if a := r.Content[1].(*mcp.AudioContent); a.MIMEType != "audio/mpeg" || !bytes.Equal(a.Data, mp3) {
		t.Fatalf("mp3 not passed through: %+v", a)
	}
	for name, why := range map[string]string{"real.webm": "WebM", "notes.txt": "not a recognized"} {
		r = call(name, true)
		if !strings.Contains(r.Content[0].(*mcp.TextContent).Text, why) {
			t.Fatalf("%s: %v", name, r.Content)
		}
	}
	old := audioLimit
	audioLimit = int64(want.Len()) - 1
	defer func() { audioLimit = old }()
	r = call("rec.webm", true)
	if !strings.Contains(r.Content[0].(*mcp.TextContent).Text, "too long") {
		t.Fatalf("over-limit audio: %v", r.Content)
	}
	if r, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "read_audio", Arguments: map[string]any{"path": ".cse/x.mp4"}}); err != nil || !r.IsError {
		t.Fatalf("private path was not refused: %v %v", r, err)
	}
}

package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"canvasexpertse/internal/media"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type AudioReadInput struct {
	Path string `json:"path" jsonschema:"Workspace-relative recording under courses/, such as a pulled student attempt's audio or video file"`
}

const audioReadDescription = "Return a recording's sound as MCP audio content, for an agent that can listen. " +
	"A video or audio MP4/MOV (including Canvas recordings saved with a .webm name) is cut to its audio track without re-encoding, " +
	"which usually makes it a tenth of the size; MP3, WAV, Ogg and FLAC files are returned as they are. " +
	"The audio must be at most 20 MiB (about 20 minutes of typical speech audio). " +
	"A text block gives {path, mime_type, codec, duration_seconds, audio_bytes, audio_kbps, source}. " +
	"If your client does not pass audio to you, this result is not useful: use a transcription tool instead. Read-only; never writes."

// audioLimit is the largest audio returned in one result. Tests lower it.
var audioLimit = int64(maxWorkspaceAsset)

func (s *Server) registerAudioTool(server *mcp.Server) {
	readOnly := mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: boolPointer(false)}
	mcp.AddTool(server, &mcp.Tool{Name: "read_audio", Description: audioReadDescription, Annotations: &readOnly}, func(_ context.Context, _ *mcp.CallToolRequest, in AudioReadInput) (*mcp.CallToolResult, any, error) {
		p, err := s.coursePath(in.Path)
		if err != nil {
			return nil, nil, err
		}
		audio, meta, err := readAudio(p)
		if err != nil {
			return nil, nil, err
		}
		meta.Path = s.relativePath(p)
		text, err := json.Marshal(meta)
		if err != nil {
			return nil, nil, err
		}
		return &mcp.CallToolResult{Content: []mcp.Content{
			&mcp.TextContent{Text: string(text)},
			&mcp.AudioContent{Data: audio, MIMEType: meta.MIMEType},
		}}, nil, nil
	})
}

type audioMeta struct {
	Path            string  `json:"path"`
	MIMEType        string  `json:"mime_type"`
	Codec           string  `json:"codec,omitempty"`
	DurationSeconds float64 `json:"duration_seconds,omitempty"`
	AudioBytes      int64   `json:"audio_bytes"`
	AudioKbps       float64 `json:"audio_kbps,omitempty"`
	Source          string  `json:"source"`
}

func readAudio(path string) ([]byte, audioMeta, error) {
	var meta audioMeta
	f, err := os.Open(path)
	if err != nil {
		return nil, meta, errors.New("recording not found")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, meta, errors.New("not a regular file")
	}
	head := make([]byte, 12)
	n, _ := io.ReadFull(f, head)
	head = head[:n]

	if n >= 8 && string(head[4:8]) == "ftyp" {
		var buf bytes.Buffer
		got, err := media.ExtractAudio(f, info.Size(), &limitedWriter{w: &buf, left: audioLimit})
		if errors.Is(err, errAudioTooLarge) {
			return nil, meta, fmt.Errorf("the audio track is over %d bytes, too long to return in one result", audioLimit)
		}
		if err != nil {
			return nil, meta, fmt.Errorf("could not take the audio out of this file: %v", err)
		}
		meta = audioMeta{MIMEType: "audio/mp4", Codec: got.Codec, DurationSeconds: round1(got.DurationSeconds), AudioBytes: got.Bytes, Source: "audio track copied from the original without re-encoding"}
		if got.DurationSeconds > 0 {
			meta.AudioKbps = round1(float64(got.Bytes) * 8 / 1000 / got.DurationSeconds)
		}
		return buf.Bytes(), meta, nil
	}

	mimeType := ""
	switch {
	case bytes.HasPrefix(head, []byte("ID3")) || (n >= 2 && head[0] == 0xFF && head[1]&0xE0 == 0xE0):
		mimeType = "audio/mpeg"
	case n >= 12 && string(head[:4]) == "RIFF" && string(head[8:12]) == "WAVE":
		mimeType = "audio/wav"
	case bytes.HasPrefix(head, []byte("OggS")):
		mimeType = "audio/ogg"
	case bytes.HasPrefix(head, []byte("fLaC")):
		mimeType = "audio/flac"
	case bytes.HasPrefix(head, []byte{0x1A, 0x45, 0xDF, 0xA3}):
		return nil, meta, errors.New("this is a WebM/Matroska file, which read_audio cannot open yet; use a transcription tool or ask the teacher to listen in SpeedGrader")
	default:
		return nil, meta, errors.New("not a recognized audio or video file")
	}
	if info.Size() > audioLimit {
		return nil, meta, fmt.Errorf("the audio file is %d bytes, over the %d-byte limit for one result", info.Size(), audioLimit)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, meta, err
	}
	return b, audioMeta{MIMEType: mimeType, AudioBytes: int64(len(b)), Source: "original file"}, nil
}

var errAudioTooLarge = errors.New("audio too large")

type limitedWriter struct {
	w    io.Writer
	left int64
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	if int64(len(p)) > l.left {
		return 0, errAudioTooLarge
	}
	l.left -= int64(len(p))
	return l.w.Write(p)
}

func round1(v float64) float64 { return float64(int64(v*10+0.5)) / 10 }

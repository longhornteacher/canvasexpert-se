package media

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mkbox(typ string, parts ...[]byte) []byte {
	body := bytes.Join(parts, nil)
	b := make([]byte, 8, 8+len(body))
	binary.BigEndian.PutUint32(b, uint32(8+len(body)))
	copy(b[4:], typ)
	return append(b, body...)
}

func u32s(v ...uint32) []byte {
	b := make([]byte, 4*len(v))
	for i, x := range v {
		binary.BigEndian.PutUint32(b[i*4:], x)
	}
	return b
}

type synthTrack struct {
	handler   string
	entry     string
	sizes     []uint32 // sample sizes
	stsc      [][2]uint32
	timescale uint32
	duration  uint32
	fill      byte
}

// synthMP4 lays out a non-fragmented MP4 with interleaved chunks of each
// track, moov first. It returns the file and each track's samples in order.
func synthMP4(tracks []synthTrack, co64 bool) ([]byte, [][]byte) {
	type tchunk struct{ data []byte }
	chunks := make([][]tchunk, len(tracks))
	samples := make([][]byte, len(tracks))
	for ti, t := range tracks {
		s := 0
		var sampleList [][]byte
		for i, sz := range t.sizes {
			d := bytes.Repeat([]byte{t.fill + byte(i)}, int(sz))
			sampleList = append(sampleList, d)
			samples[ti] = append(samples[ti], d...)
		}
		chunkCount := 0
		for r, run := range t.stsc {
			last := uint32(1 << 30)
			if r+1 < len(t.stsc) {
				last = t.stsc[r+1][0]
			}
			for c := run[0]; c < last && s < len(sampleList); c++ {
				var data []byte
				for k := uint32(0); k < run[1]; k++ {
					data = append(data, sampleList[s]...)
					s++
				}
				chunks[ti] = append(chunks[ti], tchunk{data})
				chunkCount++
			}
		}
	}
	build := func(offsets [][]uint64) []byte {
		var traks [][]byte
		for ti, t := range tracks {
			stscBody := u32s(0, uint32(len(t.stsc)))
			for _, r := range t.stsc {
				stscBody = append(stscBody, u32s(r[0], r[1], 1)...)
			}
			stszBody := u32s(0, 0, uint32(len(t.sizes)))
			stszBody = append(stszBody, u32s(t.sizes...)...)
			var co []byte
			if co64 {
				body := u32s(0, uint32(len(offsets[ti])))
				for _, o := range offsets[ti] {
					x := make([]byte, 8)
					binary.BigEndian.PutUint64(x, o)
					body = append(body, x...)
				}
				co = mkbox("co64", body)
			} else {
				body := u32s(0, uint32(len(offsets[ti])))
				for _, o := range offsets[ti] {
					body = append(body, u32s(uint32(o))...)
				}
				co = mkbox("stco", body)
			}
			stsd := mkbox("stsd", u32s(0, 1), mkbox(t.entry, make([]byte, 8)))
			stbl := mkbox("stbl", stsd, mkbox("stts", u32s(0, 1, uint32(len(t.sizes)), 1024)), mkbox("stsc", stscBody), mkbox("stsz", stszBody), co)
			hdlr := mkbox("hdlr", u32s(0, 0), []byte(t.handler), make([]byte, 12), []byte("x\x00"))
			mdhd := mkbox("mdhd", u32s(0, 0, 0, t.timescale, t.duration, 0))
			tkhd := mkbox("tkhd", u32s(0, 0, 0, uint32(ti+1), 0, t.duration/t.timescale*1000), make([]byte, 60))
			traks = append(traks, mkbox("trak", tkhd, mkbox("mdia", mdhd, hdlr, mkbox("minf", stbl))))
		}
		mvhd := mkbox("mvhd", u32s(0, 0, 0, 1000, 999999), make([]byte, 80))
		return mkbox("moov", append([][]byte{mvhd}, traks...)...)
	}
	ftyp := mkbox("ftyp", []byte("isom"), u32s(512), []byte("isomiso2avc1mp41"))
	// First pass sizes the moov; offsets do not change its size.
	zero := make([][]uint64, len(tracks))
	for ti := range tracks {
		zero[ti] = make([]uint64, len(chunks[ti]))
	}
	moovSize := len(build(zero))
	pos := uint64(len(ftyp) + moovSize + 8)
	offsets := make([][]uint64, len(tracks))
	var data []byte
	for i := 0; ; i++ {
		any := false
		for ti := range tracks {
			if i < len(chunks[ti]) {
				any = true
				offsets[ti] = append(offsets[ti], pos+uint64(len(data)))
				data = append(data, chunks[ti][i].data...)
			}
		}
		if !any {
			break
		}
	}
	file := append(append(ftyp, build(offsets)...), mkbox("mdat", data)...)
	return file, samples
}

func videoAndAudio() []synthTrack {
	return []synthTrack{
		{handler: "vide", entry: "avc1", sizes: []uint32{300, 120, 130, 110, 90}, stsc: [][2]uint32{{1, 1}}, timescale: 12, duration: 60, fill: 0x10},
		{handler: "soun", entry: "mp4a", sizes: []uint32{20, 21, 22, 23, 24, 25, 26}, stsc: [][2]uint32{{1, 2}, {3, 3}}, timescale: 48000, duration: 240000, fill: 0x80},
	}
}

func extract(t *testing.T, in []byte) ([]byte, AudioInfo) {
	t.Helper()
	var out bytes.Buffer
	info, err := ExtractAudio(bytes.NewReader(in), int64(len(in)), &out)
	if err != nil {
		t.Fatal(err)
	}
	if info.Bytes != int64(out.Len()) {
		t.Fatalf("reported %d bytes, wrote %d", info.Bytes, out.Len())
	}
	return out.Bytes(), info
}

// The audio-only file holds exactly the audio samples, in order, and is
// itself a valid MP4: extracting from it again gives the same samples.
func TestExtractAudioCopiesSamplesExactly(t *testing.T) {
	for _, co64 := range []bool{false, true} {
		in, samples := synthMP4(videoAndAudio(), co64)
		out, info := extract(t, in)
		if info.Codec != "mp4a" || info.DurationSeconds != 5 {
			t.Fatalf("co64=%v info %+v", co64, info)
		}
		if !bytes.HasSuffix(out, samples[1]) || bytes.Contains(out, samples[0][:300]) {
			t.Fatalf("co64=%v: audio samples not copied exactly, or video kept", co64)
		}
		again, info2 := extract(t, out)
		if !bytes.Equal(again, out) || info2 != info {
			t.Fatalf("co64=%v: extracted file does not round-trip", co64)
		}
	}
}

func TestExtractAudioRefusals(t *testing.T) {
	videoOnly, _ := synthMP4(videoAndAudio()[:1], false)
	frag := append(append([]byte(nil), videoOnly...), mkbox("moof")...)
	for name, c := range map[string]struct {
		in   []byte
		want string
	}{
		"no audio":   {videoOnly, "no audio track"},
		"fragmented": {frag, "fragmented"},
		"not mp4":    {[]byte("ID3\x04 not an mp4 at all"), "not an MP4"},
		"truncated":  {func() []byte { b, _ := synthMP4(videoAndAudio(), false); return b[:len(b)-40] }(), "cut short"},
	} {
		_, err := ExtractAudio(bytes.NewReader(c.in), int64(len(c.in)), &bytes.Buffer{})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", name, err, c.want)
		}
	}
}

// TestWriteFixture keeps testdata/video-with-audio.mp4 (used by the MCP
// read_audio test) in step with the builder. Run with CSE_WRITE_FIXTURE=1.
func TestWriteFixture(t *testing.T) {
	in, _ := synthMP4(videoAndAudio(), false)
	p := filepath.Join("testdata", "video-with-audio.mp4")
	if os.Getenv("CSE_WRITE_FIXTURE") == "1" {
		if err := os.WriteFile(p, in, 0644); err != nil {
			t.Fatal(err)
		}
	}
	b, err := os.ReadFile(p)
	if err != nil || !bytes.Equal(b, in) {
		t.Fatalf("fixture out of date; rerun with CSE_WRITE_FIXTURE=1: %v", err)
	}
}

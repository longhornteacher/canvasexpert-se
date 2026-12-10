// Package media extracts the audio track of a student recording without
// decoding it, so an agent that can listen gets a file a fraction of the size.
package media

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// maxMoov bounds the index read into memory. A one-hour recording's index is
// a few megabytes; anything far larger is not a classroom recording.
const maxMoov = 64 << 20

// AudioInfo describes an extracted audio track.
type AudioInfo struct {
	Codec           string  // sample entry type, for example mp4a
	DurationSeconds float64 // from the track's media header
	Bytes           int64   // size of the written file
}

// ErrNotMP4 reports input that is not an MP4/MOV file.
var ErrNotMP4 = errors.New("not an MP4 or MOV file")

type box struct {
	typ       string
	off, size int64 // whole box, relative to its parent's byte slice or the file
	hdr       int64
}

func readBoxHeader(b []byte, off int64) (box, error) {
	if off+8 > int64(len(b)) {
		return box{}, errors.New("truncated box header")
	}
	size := int64(binary.BigEndian.Uint32(b[off:]))
	bx := box{typ: string(b[off+4 : off+8]), off: off, hdr: 8}
	switch size {
	case 0:
		size = int64(len(b)) - off
	case 1:
		if off+16 > int64(len(b)) {
			return box{}, errors.New("truncated large box header")
		}
		size = int64(binary.BigEndian.Uint64(b[off+8:]))
		bx.hdr = 16
	}
	if size < bx.hdr || off+size > int64(len(b)) {
		return box{}, fmt.Errorf("box %q has an impossible size", bx.typ)
	}
	bx.size = size
	return bx, nil
}

// children lists the boxes inside b[start:end].
func children(b []byte, start, end int64) ([]box, error) {
	var out []box
	for off := start; off < end; {
		bx, err := readBoxHeader(b[:end], off)
		if err != nil {
			return nil, err
		}
		out = append(out, bx)
		off += bx.size
	}
	return out, nil
}

func find(b []byte, parent box, typ string) (box, bool) {
	kids, err := children(b, parent.off+parent.hdr, parent.off+parent.size)
	if err != nil {
		return box{}, false
	}
	for _, k := range kids {
		if k.typ == typ {
			return k, true
		}
	}
	return box{}, false
}

func path(b []byte, from box, types ...string) (box, bool) {
	cur := from
	for _, t := range types {
		next, ok := find(b, cur, t)
		if !ok {
			return box{}, false
		}
		cur = next
	}
	return cur, true
}

// topLevel walks the file's top-level boxes without reading their payloads.
func topLevel(r io.ReaderAt, size int64) ([]box, error) {
	var out []box
	h := make([]byte, 16)
	for off := int64(0); off+8 <= size; {
		if _, err := r.ReadAt(h[:8], off); err != nil {
			return nil, err
		}
		bs := int64(binary.BigEndian.Uint32(h))
		bx := box{typ: string(h[4:8]), off: off, hdr: 8}
		switch bs {
		case 0:
			bs = size - off
		case 1:
			if _, err := r.ReadAt(h[8:16], off+8); err != nil {
				return nil, err
			}
			bs = int64(binary.BigEndian.Uint64(h[8:]))
			bx.hdr = 16
		}
		if bs < bx.hdr {
			return nil, fmt.Errorf("box %q has an impossible size", bx.typ)
		}
		if off+bs > size {
			return nil, fmt.Errorf("the file is cut short (its %q box runs past the end); pull the work again", bx.typ)
		}
		bx.size = bs
		out = append(out, bx)
		off += bs
	}
	return out, nil
}

// ExtractAudio writes the first audio track of an MP4/MOV recording to w as
// an audio-only MP4 (.m4a), copying the compressed samples unchanged.
func ExtractAudio(r io.ReaderAt, size int64, w io.Writer) (AudioInfo, error) {
	var info AudioInfo
	head := make([]byte, 8)
	if size < 8 {
		return info, ErrNotMP4
	}
	if _, err := r.ReadAt(head, 0); err != nil || string(head[4:8]) != "ftyp" {
		return info, ErrNotMP4
	}
	boxes, err := topLevel(r, size)
	if err != nil {
		return info, err
	}
	var moovBox box
	found := false
	for _, bx := range boxes {
		switch bx.typ {
		case "moov":
			moovBox, found = bx, true
		case "moof":
			return info, errors.New("fragmented MP4 is not supported")
		}
	}
	if !found {
		return info, errors.New("the file has no index (moov box)")
	}
	if moovBox.size > maxMoov {
		return info, errors.New("the file's index is too large")
	}
	moov := make([]byte, moovBox.size)
	if _, err := r.ReadAt(moov, moovBox.off); err != nil {
		return info, err
	}
	root := box{typ: "moov", off: 0, size: moovBox.size, hdr: moovBox.hdr}
	kids, err := children(moov, root.hdr, root.size)
	if err != nil {
		return info, err
	}
	var mvhd, trak box
	var haveMvhd, haveTrak bool
	for _, k := range kids {
		switch k.typ {
		case "mvhd":
			mvhd, haveMvhd = k, true
		case "trak":
			if haveTrak {
				continue
			}
			if h, ok := path(moov, k, "mdia", "hdlr"); ok && h.size >= h.hdr+12 && string(moov[h.off+h.hdr+8:h.off+h.hdr+12]) == "soun" {
				trak, haveTrak = k, true
			}
		}
	}
	if !haveMvhd {
		return info, errors.New("the file has no movie header")
	}
	if !haveTrak {
		return info, errors.New("the recording has no audio track")
	}
	stbl, ok := path(moov, trak, "mdia", "minf", "stbl")
	if !ok {
		return info, errors.New("the audio track has no sample table")
	}
	if stsd, ok := find(moov, stbl, "stsd"); ok && stsd.size >= stsd.hdr+16 {
		info.Codec = string(moov[stsd.off+stsd.hdr+12 : stsd.off+stsd.hdr+16])
	}
	if mdhd, ok := path(moov, trak, "mdia", "mdhd"); ok {
		info.DurationSeconds = mediaDuration(moov[mdhd.off+mdhd.hdr : mdhd.off+mdhd.size])
	}
	chunks, err := chunkTable(moov, stbl)
	if err != nil {
		return info, err
	}
	for _, c := range chunks {
		if c.off < 0 || c.size < 0 || c.off+c.size > size {
			return info, errors.New("the file is cut short (an audio chunk lies past the end); pull the work again")
		}
	}

	// Output: ftyp, moov (mvhd + the audio trak), mdat. The trak keeps its
	// size because chunk offsets are rewritten in place.
	ftyp := []byte("\x00\x00\x00\x1cftypM4A \x00\x00\x00\x00M4A isommp42")
	trakBytes := append([]byte(nil), moov[trak.off:trak.off+trak.size]...)
	mvhdBytes := append([]byte(nil), moov[mvhd.off:mvhd.off+mvhd.size]...)
	setMovieDuration(mvhdBytes[mvhd.hdr:], trackDuration(trakBytes))
	moovSize := 8 + int64(len(mvhdBytes)) + int64(len(trakBytes))
	var dataSize int64
	for _, c := range chunks {
		dataSize += c.size
	}
	mdatHdr := int64(8)
	if 8+dataSize > 0xFFFFFFFF {
		mdatHdr = 16
	}
	next := int64(len(ftyp)) + moovSize + mdatHdr
	co, ok := find(trakBytes, box{off: 0, size: int64(len(trakBytes)), hdr: trak.hdr}, "mdia")
	if ok {
		co, ok = path(trakBytes, co, "minf", "stbl")
	}
	if !ok {
		return info, errors.New("the audio track has no sample table")
	}
	offBox, is64, ok := chunkOffsetBox(trakBytes, co)
	if !ok {
		return info, errors.New("the audio track has no chunk offsets")
	}
	entries := trakBytes[offBox.off+offBox.hdr+8 : offBox.off+offBox.size]
	for i, c := range chunks {
		if is64 {
			binary.BigEndian.PutUint64(entries[i*8:], uint64(next))
		} else {
			if next > 0xFFFFFFFF {
				return info, errors.New("the audio is too large for 32-bit chunk offsets")
			}
			binary.BigEndian.PutUint32(entries[i*4:], uint32(next))
		}
		next += c.size
	}

	bw := bufio.NewWriterSize(w, 256<<10)
	written := int64(0)
	put := func(b []byte) error {
		n, err := bw.Write(b)
		written += int64(n)
		return err
	}
	moovHdr := make([]byte, 8)
	binary.BigEndian.PutUint32(moovHdr, uint32(moovSize))
	copy(moovHdr[4:], "moov")
	for _, b := range [][]byte{ftyp, moovHdr, mvhdBytes, trakBytes} {
		if err := put(b); err != nil {
			return info, err
		}
	}
	mh := make([]byte, mdatHdr)
	if mdatHdr == 16 {
		binary.BigEndian.PutUint32(mh, 1)
		copy(mh[4:], "mdat")
		binary.BigEndian.PutUint64(mh[8:], uint64(16+dataSize))
	} else {
		binary.BigEndian.PutUint32(mh, uint32(8+dataSize))
		copy(mh[4:], "mdat")
	}
	if err := put(mh); err != nil {
		return info, err
	}
	for _, c := range chunks {
		n, err := io.Copy(bw, io.NewSectionReader(r, c.off, c.size))
		written += n
		if err != nil {
			return info, err
		}
		if n != c.size {
			return info, io.ErrUnexpectedEOF
		}
	}
	if err := bw.Flush(); err != nil {
		return info, err
	}
	info.Bytes = written
	return info, nil
}

type chunk struct{ off, size int64 }

func chunkOffsetBox(b []byte, stbl box) (box, bool, bool) {
	if bx, ok := find(b, stbl, "stco"); ok {
		return bx, false, true
	}
	if bx, ok := find(b, stbl, "co64"); ok {
		return bx, true, true
	}
	return box{}, false, false
}

func fullBoxPayload(b []byte, bx box, min int64) ([]byte, error) {
	p := b[bx.off+bx.hdr : bx.off+bx.size]
	if int64(len(p)) < min {
		return nil, fmt.Errorf("box %q is truncated", bx.typ)
	}
	return p, nil
}

// chunkTable resolves each chunk's file offset and byte size from stco/co64,
// stsc and stsz.
func chunkTable(b []byte, stbl box) ([]chunk, error) {
	offBox, is64, ok := chunkOffsetBox(b, stbl)
	if !ok {
		return nil, errors.New("the audio track has no chunk offsets")
	}
	p, err := fullBoxPayload(b, offBox, 8)
	if err != nil {
		return nil, err
	}
	n := int64(binary.BigEndian.Uint32(p[4:]))
	width := int64(4)
	if is64 {
		width = 8
	}
	if 8+n*width > int64(len(p)) {
		return nil, errors.New("chunk offset table is truncated")
	}
	chunks := make([]chunk, n)
	for i := range chunks {
		if is64 {
			chunks[i].off = int64(binary.BigEndian.Uint64(p[8+int64(i)*8:]))
		} else {
			chunks[i].off = int64(binary.BigEndian.Uint32(p[8+int64(i)*4:]))
		}
	}

	stscBox, ok := find(b, stbl, "stsc")
	if !ok {
		return nil, errors.New("the audio track has no sample-to-chunk table")
	}
	sc, err := fullBoxPayload(b, stscBox, 8)
	if err != nil {
		return nil, err
	}
	runs := int64(binary.BigEndian.Uint32(sc[4:]))
	if 8+runs*12 > int64(len(sc)) {
		return nil, errors.New("sample-to-chunk table is truncated")
	}
	stszBox, ok := find(b, stbl, "stsz")
	if !ok {
		return nil, errors.New("the audio track has no sample size table")
	}
	sz, err := fullBoxPayload(b, stszBox, 12)
	if err != nil {
		return nil, err
	}
	uniform := int64(binary.BigEndian.Uint32(sz[4:]))
	samples := int64(binary.BigEndian.Uint32(sz[8:]))
	if uniform == 0 && 12+samples*4 > int64(len(sz)) {
		return nil, errors.New("sample size table is truncated")
	}
	sample := int64(0)
	for r := int64(0); r < runs; r++ {
		first := int64(binary.BigEndian.Uint32(sc[8+r*12:])) - 1
		per := int64(binary.BigEndian.Uint32(sc[8+r*12+4:]))
		last := n
		if r+1 < runs {
			last = int64(binary.BigEndian.Uint32(sc[8+(r+1)*12:])) - 1
		}
		if first < 0 || last > n || first > last {
			return nil, errors.New("sample-to-chunk table is inconsistent")
		}
		for c := first; c < last; c++ {
			for k := int64(0); k < per; k++ {
				if sample >= samples {
					return nil, errors.New("sample tables disagree on the number of samples")
				}
				if uniform != 0 {
					chunks[c].size += uniform
				} else {
					chunks[c].size += int64(binary.BigEndian.Uint32(sz[12+sample*4:]))
				}
				sample++
			}
		}
	}
	if sample != samples {
		return nil, errors.New("sample tables disagree on the number of samples")
	}
	return chunks, nil
}

// mediaDuration reads seconds from an mdhd payload.
func mediaDuration(p []byte) float64 {
	if len(p) < 4 {
		return 0
	}
	if p[0] == 1 {
		if len(p) < 32 {
			return 0
		}
		ts := binary.BigEndian.Uint32(p[20:])
		if ts == 0 {
			return 0
		}
		return float64(binary.BigEndian.Uint64(p[24:])) / float64(ts)
	}
	if len(p) < 20 {
		return 0
	}
	ts := binary.BigEndian.Uint32(p[12:])
	if ts == 0 {
		return 0
	}
	return float64(binary.BigEndian.Uint32(p[16:])) / float64(ts)
}

// trackDuration reads the tkhd duration (movie timescale) from a trak, or -1.
func trackDuration(trak []byte) int64 {
	root := box{off: 0, size: int64(len(trak)), hdr: 8} // trak boxes never need a 64-bit header
	tk, ok := find(trak, root, "tkhd")
	if !ok {
		return -1
	}
	p := trak[tk.off+tk.hdr : tk.off+tk.size]
	if len(p) > 0 && p[0] == 1 {
		if len(p) < 36 {
			return -1
		}
		return int64(binary.BigEndian.Uint64(p[28:]))
	}
	if len(p) < 24 {
		return -1
	}
	return int64(binary.BigEndian.Uint32(p[20:]))
}

// setMovieDuration makes mvhd's duration the audio track's, so players show
// the audio length rather than the longer of the original tracks.
func setMovieDuration(p []byte, d int64) {
	if d < 0 || len(p) < 4 {
		return
	}
	if p[0] == 1 {
		if len(p) >= 32 {
			binary.BigEndian.PutUint64(p[24:], uint64(d))
		}
		return
	}
	if len(p) >= 20 && d <= 0xFFFFFFFF {
		binary.BigEndian.PutUint32(p[16:], uint32(d))
	}
}

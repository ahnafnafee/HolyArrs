package youtube

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"sort"
)

// Join writes one ordinary MP4 from a fragmented picture file and a
// fragmented sound file (the form YouTube sends them in). No picture or
// sound is re-encoded: the samples are copied and listed in one index at
// the front, which every player and media server reads.

var errMP4 = errors.New("not a readable MP4")

const (
	maxBox     = 16 << 20 // one moov or moof
	maxSamples = 2_000_000
)

type sample struct {
	size uint32
	dur  uint32
	cts  int32
	sync bool
}

// chunk is a run of samples that lie together in a source file.
type chunk struct {
	offset int64
	bytes  int64
	n      int
	at     float64 // its start, in seconds
	track  int
	out    int64 // its place in the written file
}

type track struct {
	trak      []byte // the source trak box's body
	timescale uint32
	samples   []sample
	chunks    []*chunk
	duration  uint64
}

type box struct {
	kind string
	body []byte
}

// boxes splits b into its child boxes.
func boxes(b []byte) ([]box, error) {
	var out []box
	for len(b) > 0 {
		if len(b) < 8 {
			return nil, errMP4
		}
		n, head := uint64(binary.BigEndian.Uint32(b)), uint64(8)
		if n == 1 && len(b) >= 16 {
			n, head = binary.BigEndian.Uint64(b[8:]), 16
		} else if n == 0 {
			n = uint64(len(b))
		}
		if n < head || n > uint64(len(b)) {
			return nil, errMP4
		}
		out = append(out, box{string(b[4:8]), b[head:n]})
		b = b[n:]
	}
	return out, nil
}

func child(b []byte, path ...string) []byte {
	for _, kind := range path {
		list, err := boxes(b)
		if err != nil {
			return nil
		}
		b = nil
		for _, x := range list {
			if x.kind == kind {
				b = x.body
				break
			}
		}
		if b == nil {
			return nil
		}
	}
	return b
}

type defaults struct{ dur, size, flags uint32 }

// readTrack reads a fragmented file's one track and where its samples are.
func readTrack(f io.ReaderAt, end int64) (*track, []byte, error) {
	t := &track{}
	var mvhd []byte
	var def defaults
	var head [16]byte
	for pos := int64(0); pos+8 <= end; {
		k, _ := f.ReadAt(head[:], pos)
		if k < 8 {
			return nil, nil, errMP4
		}
		n, hl := int64(binary.BigEndian.Uint32(head[:])), int64(8)
		if n == 1 && k == 16 {
			n, hl = int64(binary.BigEndian.Uint64(head[8:])), 16
		} else if n == 0 {
			n = end - pos
		}
		if n < hl || pos+n > end {
			return nil, nil, errMP4
		}
		kind := string(head[4:8])
		if kind == "moov" || kind == "moof" {
			if n > maxBox {
				return nil, nil, errMP4
			}
			body := make([]byte, n-hl)
			if _, err := f.ReadAt(body, pos+hl); err != nil {
				return nil, nil, errMP4
			}
			if kind == "moov" {
				mvhd = child(body, "mvhd")
				t.trak = child(body, "trak")
				mdhd := child(t.trak, "mdia", "mdhd")
				if len(mvhd) < 100 || len(mdhd) < 20 || (mdhd[0] == 1 && len(mdhd) < 32) {
					return nil, nil, errMP4
				}
				if mdhd[0] == 1 {
					t.timescale = binary.BigEndian.Uint32(mdhd[20:])
				} else {
					t.timescale = binary.BigEndian.Uint32(mdhd[12:])
				}
				if trex := child(body, "mvex", "trex"); len(trex) >= 24 {
					def = defaults{binary.BigEndian.Uint32(trex[12:]), binary.BigEndian.Uint32(trex[16:]), binary.BigEndian.Uint32(trex[20:])}
				}
			} else if err := t.fragment(body, pos, end, def); err != nil {
				return nil, nil, err
			}
		}
		pos += n
	}
	if t.trak == nil || t.timescale == 0 || len(t.samples) == 0 {
		return nil, nil, errMP4
	}
	return t, mvhd, nil
}

// fields reads big-endian numbers one after another; short input turns bad.
type fields struct {
	b   []byte
	bad bool
}

func (f *fields) u32() uint32 {
	if len(f.b) < 4 {
		f.bad = true
		return 0
	}
	v := binary.BigEndian.Uint32(f.b)
	f.b = f.b[4:]
	return v
}

func (t *track) fragment(moof []byte, at, end int64, trex defaults) error {
	traf := child(moof, "traf")
	list, err := boxes(traf)
	if err != nil {
		return errMP4
	}
	def, base, next := trex, at, at
	for _, x := range list {
		r := &fields{b: x.body}
		flags := r.u32() & 0xffffff
		switch x.kind {
		case "tfhd":
			r.u32() // track id
			if flags&0x1 != 0 {
				hi, lo := r.u32(), r.u32()
				base = int64(uint64(hi)<<32 | uint64(lo))
				next = base
			}
			if flags&0x2 != 0 {
				r.u32()
			}
			if flags&0x8 != 0 {
				def.dur = r.u32()
			}
			if flags&0x10 != 0 {
				def.size = r.u32()
			}
			if flags&0x20 != 0 {
				def.flags = r.u32()
			}
		case "trun":
			count := int(r.u32())
			offset := next
			if flags&0x1 != 0 {
				offset = base + int64(int32(r.u32()))
			}
			first, hasFirst := uint32(0), flags&0x4 != 0
			if hasFirst {
				first = r.u32()
			}
			if count < 0 || count > maxSamples-len(t.samples) || offset < 0 {
				return errMP4
			}
			c := &chunk{offset: offset, n: count, at: float64(t.duration) / float64(t.timescale)}
			for i := range count {
				s, sf := sample{size: def.size, dur: def.dur}, def.flags
				if flags&0x100 != 0 {
					s.dur = r.u32()
				}
				if flags&0x200 != 0 {
					s.size = r.u32()
				}
				if flags&0x400 != 0 {
					sf = r.u32()
				} else if i == 0 && hasFirst {
					sf = first
				}
				if flags&0x800 != 0 {
					s.cts = int32(r.u32())
				}
				if r.bad {
					return errMP4
				}
				s.sync = sf&0x10000 == 0
				t.samples = append(t.samples, s)
				t.duration += uint64(s.dur)
				c.bytes += int64(s.size)
			}
			next = offset + c.bytes
			if next > end {
				return errMP4
			}
			if count > 0 {
				t.chunks = append(t.chunks, c)
			}
		}
		if r.bad {
			return errMP4
		}
	}
	return nil
}

// Join writes picture and sound into one MP4 at out.
func Join(picture, sound, out string) (err error) {
	var tracks []*track
	var files []*os.File
	var mvhd []byte
	defer func() {
		for _, f := range files {
			_ = f.Close()
		}
	}()
	for i, path := range []string{picture, sound} {
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		files = append(files, f)
		st, err := f.Stat()
		if err != nil {
			return err
		}
		t, head, err := readTrack(f, st.Size())
		if err != nil {
			return err
		}
		if i == 0 {
			mvhd = head
		}
		tracks = append(tracks, t)
	}

	var chunks []*chunk
	var total int64
	for i, t := range tracks {
		for _, c := range t.chunks {
			c.track = i
			chunks = append(chunks, c)
			total += c.bytes
		}
	}
	// Picture and sound lie side by side in time, so a player never seeks
	// far between them.
	sort.SliceStable(chunks, func(i, j int) bool { return chunks[i].at < chunks[j].at })
	if total > math.MaxUint32-maxBox {
		return errors.New("trailer file too large")
	}

	ftyp := makeBox("ftyp", []byte("isom\x00\x00\x02\x00isomiso2avc1mp41"))
	// The index's size does not depend on the offsets, so it is built once
	// to measure and again with the real places.
	moov, err := makeMoov(mvhd, tracks)
	if err != nil {
		return err
	}
	at := int64(len(ftyp) + len(moov) + 8)
	for _, c := range chunks {
		c.out = at
		at += c.bytes
	}
	if moov, err = makeMoov(mvhd, tracks); err != nil {
		return err
	}

	w, err := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := w.Close(); err == nil {
			err = cerr
		}
	}()
	head := append(append(ftyp, moov...), be32(uint32(total+8))...)
	if _, err = w.Write(append(head, "mdat"...)); err != nil {
		return err
	}
	for _, c := range chunks {
		if _, err = io.CopyN(w, io.NewSectionReader(files[c.track], c.offset, c.bytes), c.bytes); err != nil {
			return err
		}
	}
	return w.Sync()
}

func be32(v ...uint32) []byte {
	b := make([]byte, 0, 4*len(v))
	for _, x := range v {
		b = binary.BigEndian.AppendUint32(b, x)
	}
	return b
}

func makeBox(kind string, body ...[]byte) []byte {
	n := 8
	for _, b := range body {
		n += len(b)
	}
	out := append(be32(uint32(n)), kind...)
	for _, b := range body {
		out = append(out, b...)
	}
	return out
}

// movieScale is the written file's time scale: milliseconds.
const movieScale = 1000

func makeMoov(mvhd []byte, tracks []*track) ([]byte, error) {
	var traks []byte
	var longest uint32
	for i, t := range tracks {
		ms := uint32(t.duration * movieScale / uint64(t.timescale))
		longest = max(longest, ms)
		trak, err := t.makeTrak(uint32(i+1), ms)
		if err != nil {
			return nil, err
		}
		traks = append(traks, trak...)
	}
	// Version 0: creation, modification, scale, duration, then the same
	// 80 bytes of rate, volume and matrix, and the next track's id.
	body := 4
	if mvhd[0] == 1 {
		body += 28
	} else {
		body += 16
	}
	if len(mvhd) < body+80 {
		return nil, errMP4
	}
	head := makeBox("mvhd", be32(0, 0, 0, movieScale, longest), mvhd[body:body+76], be32(uint32(len(tracks)+1)))
	return makeBox("moov", head, traks), nil
}

// makeTrak rewrites the source trak: its id, its durations and its sample
// lists. The source's start offset (its one edit) is kept, so picture and
// sound stay in step.
func (t *track) makeTrak(id, ms uint32) ([]byte, error) {
	tkhd := child(t.trak, "tkhd")
	mdia := child(t.trak, "mdia")
	mdhd := child(mdia, "mdhd")
	hdlr := child(mdia, "hdlr")
	minf := child(mdia, "minf")
	stsd := child(minf, "stbl", "stsd")
	start := 4 + 20
	if len(tkhd) > 0 && tkhd[0] == 1 {
		start = 4 + 32
	}
	if len(tkhd) < start+60 || hdlr == nil || minf == nil || stsd == nil {
		return nil, errMP4
	}
	// flags 3: the track is on and part of the movie.
	tail := append([]byte(nil), tkhd[start:start+60]...)
	tail[10], tail[11] = 0, 0 // no alternate group: both tracks play
	newTkhd := makeBox("tkhd", be32(3, 0, 0, id, 0, ms), tail)

	lang := []byte{0x55, 0xc4, 0, 0} // "und"
	if at := len(mdhd) - 4; at >= 20 {
		lang = mdhd[at:]
	}
	newMdhd := makeBox("mdhd", be32(0, 0, 0, t.timescale, uint32(t.duration)), lang)

	var media []byte
	list, err := boxes(minf)
	if err != nil {
		return nil, errMP4
	}
	for _, x := range list {
		if x.kind != "stbl" {
			media = append(media, makeBox(x.kind, x.body)...)
		}
	}
	newMinf := makeBox("minf", media, t.makeStbl(stsd))
	return makeBox("trak", newTkhd, t.makeEdts(ms), makeBox("mdia", newMdhd, makeBox("hdlr", hdlr), newMinf)), nil
}

func (t *track) makeStbl(stsd []byte) []byte {
	var stts, ctts, stss, stsz, stsc, stco []byte
	var sttsN, cttsN, stssN, stscN uint32
	var runDur, durN, runCts, ctsN uint32
	offsets, negative := false, false
	for i, s := range t.samples {
		if i > 0 && s.dur != runDur {
			stts, sttsN, durN = append(stts, be32(durN, runDur)...), sttsN+1, 0
		}
		runDur, durN = s.dur, durN+1
		if i > 0 && uint32(s.cts) != runCts {
			ctts, cttsN, ctsN = append(ctts, be32(ctsN, runCts)...), cttsN+1, 0
		}
		runCts, ctsN = uint32(s.cts), ctsN+1
		offsets = offsets || s.cts != 0
		negative = negative || s.cts < 0
		if s.sync {
			stss, stssN = append(stss, be32(uint32(i+1))...), stssN+1
		}
		stsz = append(stsz, be32(s.size)...)
	}
	stts, sttsN = append(stts, be32(durN, runDur)...), sttsN+1
	ctts, cttsN = append(ctts, be32(ctsN, runCts)...), cttsN+1
	last := -1
	for i, c := range t.chunks {
		if c.n != last {
			stsc, stscN, last = append(stsc, be32(uint32(i+1), uint32(c.n), 1)...), stscN+1, c.n
		}
		stco = append(stco, be32(uint32(c.out))...)
	}
	body := [][]byte{makeBox("stsd", stsd), makeBox("stts", be32(0, sttsN), stts)}
	if offsets {
		version := uint32(0)
		if negative {
			version = 1 << 24
		}
		body = append(body, makeBox("ctts", be32(version, cttsN), ctts))
	}
	if stssN > 0 && int(stssN) != len(t.samples) {
		body = append(body, makeBox("stss", be32(0, stssN), stss))
	}
	body = append(body,
		makeBox("stsc", be32(0, stscN), stsc),
		makeBox("stsz", be32(0, 0, uint32(len(t.samples))), stsz),
		makeBox("stco", be32(0, uint32(len(t.chunks))), stco))
	return makeBox("stbl", body...)
}

// makeEdts carries the source's start offset: H.264 with B-frames shows its
// first picture a frame after it is decoded, and the edit says where the
// track really starts. Without one nothing is written.
func (t *track) makeEdts(ms uint32) []byte {
	elst := child(t.trak, "edts", "elst")
	r := &fields{b: elst}
	version := r.u32() >> 24
	if r.u32() == 0 || r.bad {
		return nil
	}
	var start int64
	if version == 1 {
		r.u32()
		r.u32()
		hi, lo := r.u32(), r.u32()
		start = int64(uint64(hi)<<32 | uint64(lo))
	} else {
		r.u32()
		start = int64(int32(r.u32()))
	}
	if r.bad || start <= 0 || start > int64(t.duration) {
		return nil
	}
	return makeBox("edts", makeBox("elst", be32(0, 1, ms, uint32(start), 1<<16)))
}

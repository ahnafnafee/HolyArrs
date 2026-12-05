package tags

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func box(kind string, body ...[]byte) []byte {
	b := bytes.Join(body, nil)
	out := make([]byte, 8, 8+len(b))
	binary.BigEndian.PutUint32(out, uint32(8+len(b)))
	copy(out[4:], kind)
	return append(out, b...)
}

func dataBox(flags byte, payload []byte) []byte {
	return box("data", []byte{0, 0, 0, flags, 0, 0, 0, 0}, payload)
}

func textItem(kind, v string) []byte { return box(kind, dataBox(1, []byte(v))) }

func numItem(kind string, n, of int) []byte {
	p := []byte{0, 0, byte(n >> 8), byte(n), byte(of >> 8), byte(of), 0, 0}
	return box(kind, dataBox(0, p))
}

func freeform(name, v string) []byte {
	return box("----", box("mean", []byte{0, 0, 0, 0}, []byte("com.apple.iTunes")),
		box("name", []byte{0, 0, 0, 0}, []byte(name)), dataBox(1, []byte(v)))
}

// m4a builds an MP4 file: ftyp, the movie box (with the tag items) and audio
// data, in the order given by movieFirst.
func m4a(movieFirst bool, items ...[]byte) []byte {
	ilst := box("ilst", items...)
	meta := box("meta", []byte{0, 0, 0, 0}, box("hdlr", make([]byte, 24)), ilst, box("free", make([]byte, 40)))
	moov := box("moov", mvhd(0, 44100, 44100*215), box("udta", meta))
	mdat := box("mdat", make([]byte, 5000))
	ftyp := box("ftyp", []byte("M4A \x00\x00\x00\x00M4A mp42isom"))
	if movieFirst {
		return bytes.Join([][]byte{ftyp, moov, mdat}, nil)
	}
	return bytes.Join([][]byte{ftyp, mdat, moov}, nil)
}

func TestMP4(t *testing.T) {
	items := [][]byte{
		textItem("\xa9nam", "Young Black Male"),
		textItem("\xa9ART", "2Pac"),
		textItem("\xa9alb", "2Pacalypse Now"),
		textItem("aART", "2Pac"),
		numItem("trkn", 1, 13),
		numItem("disk", 2, 2),
		box("covr", dataBox(14, make([]byte, 300000))),
		freeform("MusicBrainz Album Id", "ce37f6b9-fa75-4e59-950f-716ec7e91637"),
		freeform("MusicBrainz Track Id", "cf3de2a9-4080-4f02-9008-62a646f0e22d"),
		freeform("MusicBrainz Release Group Id", "8a2ccd1c-1c6c-4f6e-8d8f-2a1a1b1c1d1e"),
	}
	for _, first := range []bool{true, false} {
		got, err := Read(bytes.NewReader(m4a(first, items...)))
		if err != nil {
			t.Fatalf("movieFirst=%v: %v", first, err)
		}
		want := Tags{Title: "Young Black Male", Artist: "2Pac", Album: "2Pacalypse Now", AlbumArtist: "2Pac", Track: 1, Disc: 2,
			ReleaseID: "ce37f6b9-fa75-4e59-950f-716ec7e91637", RecordingID: "cf3de2a9-4080-4f02-9008-62a646f0e22d",
			ReleaseGroupID: "8a2ccd1c-1c6c-4f6e-8d8f-2a1a1b1c1d1e"}
		if got != want {
			t.Errorf("movieFirst=%v:\n got %+v\nwant %+v", first, got, want)
		}
	}
}

// mvhd builds a movie header of version ver: timescale ticks a second, dur ticks long.
func mvhd(ver byte, scale uint32, dur uint64) []byte {
	b := make([]byte, 100)
	b[0] = ver
	if ver == 1 {
		b = make([]byte, 112)
		b[0] = 1
		binary.BigEndian.PutUint32(b[20:], scale)
		binary.BigEndian.PutUint64(b[24:], dur)
	} else {
		binary.BigEndian.PutUint32(b[12:], scale)
		binary.BigEndian.PutUint32(b[16:], uint32(dur))
	}
	return box("mvhd", b)
}

// m4aKeys builds a QuickTime-style file: a keys box names each ilst item,
// which is numbered from 1; values are UTF-8 text. The meta box has no
// version and flags, as some QuickTime writers leave them out.
func m4aKeys(names []string, values ...string) []byte {
	var kb [][]byte
	kb = append(kb, []byte{0, 0, 0, 0, 0, 0, 0, byte(len(names))})
	var items [][]byte
	for i, n := range names {
		kb = append(kb, box("mdta", []byte(n)))
		items = append(items, box(string([]byte{0, 0, 0, byte(i + 1)}), dataBox(1, []byte(values[i]))))
	}
	meta := box("meta", box("hdlr", make([]byte, 24)), box("keys", kb...), box("ilst", items...))
	return bytes.Join([][]byte{box("ftyp", []byte("qt  \x00\x00\x00\x00")), box("moov", mvhd(0, 600, 600*61), meta), box("mdat", make([]byte, 100))}, nil)
}

func TestMP4Keys(t *testing.T) {
	got, err := Read(bytes.NewReader(m4aKeys(
		[]string{"com.apple.quicktime.title", "artist", "album", "album_artist", "track", "disc", "MusicBrainz Album Id", "MusicBrainz Track Id", "comment"},
		"Young Black Male", "2Pac", "2Pacalypse Now", "2Pac", "1/13", "2", "CE37F6B9-FA75-4E59-950F-716EC7E91637", "cf3de2a9-4080-4f02-9008-62a646f0e22d", "x")))
	want := Tags{Title: "Young Black Male", Artist: "2Pac", Album: "2Pacalypse Now", AlbumArtist: "2Pac", Track: 1, Disc: 2,
		ReleaseID: "ce37f6b9-fa75-4e59-950f-716ec7e91637", RecordingID: "cf3de2a9-4080-4f02-9008-62a646f0e22d"}
	if err != nil || got != want {
		t.Errorf("got %+v, %v\nwant %+v", got, err, want)
	}
}

func TestMP4Length(t *testing.T) {
	ftyp := box("ftyp", []byte("M4A \x00\x00\x00\x00"))
	file := func(h []byte) []byte {
		return bytes.Join([][]byte{ftyp, box("mdat", make([]byte, 64)), box("moov", h)}, nil)
	}
	for name, c := range map[string]struct {
		b    []byte
		want int
	}{
		"tagged file":    {m4a(false, textItem("©alb", "a")), 215000},
		"version 0":      {file(mvhd(0, 1000, 61500)), 61500},
		"version 1":      {file(mvhd(1, 48000, 48000*3600)), 3600000},
		"keys file":      {m4aKeys([]string{"title"}, "a"), 61000},
		"no scale":       {file(mvhd(0, 0, 100)), 0},
		"unknown length": {file(mvhd(0, 1000, 0xFFFFFFFF)), 0},
		"over a day":     {file(mvhd(1, 1, 200000)), 0},
		"short header":   {file(box("mvhd", make([]byte, 10))), 0},
		"no movie":       {bytes.Join([][]byte{ftyp, box("mdat", make([]byte, 64))}, nil), 0},
	} {
		if got := Length(bytes.NewReader(c.b), int64(len(c.b))); got != c.want {
			t.Errorf("%s: got %d, want %d", name, got, c.want)
		}
	}
}

func TestMP4NoTags(t *testing.T) {
	for name, b := range map[string][]byte{
		"no ilst":       bytes.Join([][]byte{box("ftyp", []byte("M4A \x00\x00\x00\x00")), box("moov", box("mvhd", make([]byte, 100)))}, nil),
		"empty ilst":    m4a(true),
		"only ftyp":     box("ftyp", []byte("M4A \x00\x00\x00\x00")),
		"bad track":     m4a(true, numItem("trkn", 0, 0)),
		"junk freeform": m4a(true, freeform("MusicBrainz Album Id", "not an id")),
	} {
		if got, err := Read(bytes.NewReader(b)); err == nil || !got.Empty() {
			t.Errorf("%s: got %+v, %v", name, got, err)
		}
	}
}

func TestMP4Hostile(t *testing.T) {
	good := m4a(true, textItem("\xa9alb", "Album"))
	for n := 0; n < len(good); n += 7 { // every truncation is safe
		_, _ = Read(bytes.NewReader(good[:n]))
	}
	huge := append([]byte{}, good...)
	binary.BigEndian.PutUint32(huge[0:4], 0xFFFFFFF0) // ftyp claims more than the file
	if got, _ := Read(bytes.NewReader(huge)); !got.Empty() {
		t.Errorf("oversize box gave %+v", got)
	}
	// A box nested in itself many times stops at the box limit.
	loop := box("ftyp", []byte("M4A "))
	for i := 0; i < 20000; i++ {
		loop = append(loop, box("moov")...)
	}
	_, _ = Read(bytes.NewReader(loop))
}

// Values a keys-style file may hold: an integer track (type 21) and UTF-16 text (type 2).
func TestMP4ValueTypes(t *testing.T) {
	keys := box("keys", []byte{0, 0, 0, 0, 0, 0, 0, 3}, box("mdta", []byte("track")), box("mdta", []byte("disc")), box("mdta", []byte("title")))
	ilst := box("ilst",
		box("\x00\x00\x00\x01", dataBox(21, []byte{0, 7})),
		box("\x00\x00\x00\x02", dataBox(22, []byte{2})),
		box("\x00\x00\x00\x03", dataBox(2, []byte{0, 'Y', 0, 'o', 0xD8, 0x3C, 0xDF, 0xB5})))
	b := bytes.Join([][]byte{box("ftyp", []byte("qt  \x00\x00\x00\x00")), box("moov", box("meta", []byte{0, 0, 0, 0}, box("hdlr", make([]byte, 24)), keys, ilst))}, nil)
	got, err := Read(bytes.NewReader(b))
	if want := (Tags{Title: "Yo\U0001F3B5", Track: 7, Disc: 2}); err != nil || got != want {
		t.Errorf("got %+v, %v; want %+v", got, err, want)
	}
}

// A fragmented file keeps its length in mvex > mehd; a hostile 64-bit
// duration that would wrap gives no length.
func TestMP4LengthFragmentedAndOverflow(t *testing.T) {
	ftyp := box("ftyp", []byte("iso6\x00\x00\x00\x00"))
	mehd := func(ver byte, d uint64) []byte {
		if ver == 1 {
			b := make([]byte, 12)
			b[0] = 1
			binary.BigEndian.PutUint64(b[4:], d)
			return box("mehd", b)
		}
		b := make([]byte, 8)
		binary.BigEndian.PutUint32(b[4:], uint32(d))
		return box("mehd", b)
	}
	for name, c := range map[string]struct {
		moov []byte
		want int
	}{
		"mehd v0":   {box("moov", mvhd(0, 1000, 0), box("mvex", mehd(0, 90500))), 90500},
		"mehd v1":   {box("moov", mvhd(1, 48000, 0), box("mvex", box("trex", make([]byte, 24)), mehd(1, 48000*30))), 30000},
		"mvhd wins": {box("moov", mvhd(0, 1000, 5000), box("mvex", mehd(0, 9000))), 5000},
		"wraps":     {box("moov", mvhd(1, 1, 1<<62)), 0},
		"no mehd":   {box("moov", mvhd(0, 1000, 0), box("mvex", box("trex", make([]byte, 24)))), 0},
	} {
		b := bytes.Join([][]byte{ftyp, c.moov, box("moof", make([]byte, 16)), box("mdat", make([]byte, 64))}, nil)
		if got := Length(bytes.NewReader(b), int64(len(b))); got != c.want {
			t.Errorf("%s: got %d, want %d", name, got, c.want)
		}
	}
}

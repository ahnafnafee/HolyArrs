package downloads

import "testing"

func TestSpaceEdgeAmountsAndCharge(t *testing.T) {
	// Huge or negative sizes stay bounded and never go negative.
	r := spaceRow{size: 1 << 62, progress: -3, protocol: "usenet"}
	left, out, cp := r.amounts(160, 0, 0)
	if left <= 0 || out <= 0 || cp <= 0 || left > 1<<56 {
		t.Fatalf("huge: %d %d %d", left, out, cp)
	}
	// A finished plain movie file needs only its copy, no unpack output.
	r = spaceRow{size: 10 << 30, progress: 1, media: true, name: "Movie.2020.mkv", protocol: "torrent"}
	left, out, cp = r.amounts(160, 0, 0)
	if left != 0 || out != 0 || cp != 10<<30 {
		t.Fatalf("plain: %d %d %d", left, out, cp)
	}
	// Exact RAR total from the importer wins over the estimate; written bytes are subtracted.
	r = spaceRow{size: 50 << 30, progress: 1, protocol: "usenet"}
	_, out, _ = r.amounts(160, 79<<30, 30<<30)
	if out != 49<<30 {
		t.Fatalf("rar total: %d", out)
	}
	// A request that fits drive A but not drive B spends nothing on A.
	a, b := &volume{path: "/a", left: 100}, &volume{path: "/b", left: 10}
	if w := charge("x", map[*volume]int64{a: 50, b: 20}, false); w == nil || w.Short != 10 {
		t.Fatalf("want wait short 10, got %+v", w)
	}
	if a.left != 100 || b.left != 10 {
		t.Fatalf("rejected request spent: %d %d", a.left, b.left)
	}
	// Unknown drive always waits.
	if w := charge("y", map[*volume]int64{nil: 0}, false); w == nil || !w.Unknown {
		t.Fatalf("unknown drive should wait: %+v", w)
	}
}

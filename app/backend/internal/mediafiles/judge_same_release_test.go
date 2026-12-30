package mediafiles

import (
	"slices"
	"testing"
)

// TestSameReleaseIsNeverBetter: a Release with the name of the download the
// current file came from, written with other separators (a torrent's
// spaces, a Usenet post's dots), is not taken as an upgrade though its
// points come out higher. Its PROPER still is.
func TestSameReleaseIsNeverBetter(t *testing.T) {
	rules := GoodEveryday()
	rules.GoodEnoughAt = "2160p_remux"
	rel := release(row{Name: "Saltwater.Choir.2022.1080p.WEB-DL.H.265-TINCAN"})
	f := File{Size: 1 << 30, MediaInfo: map[string]any{"torrent_name": "Saltwater Choir 2022 1080p WEB-DL H 265-TINCAN"}}
	cur := CurrentOfOwnedFile(f, "Saltwater Choir 2022 1080p WEB-DL", Version{}, Title{}, rules)
	if cur.Download == "" {
		t.Fatal("the current file does not keep its download's name")
	}
	if v := Judge(rel, setFor(t, rel, &cur), rules); !slices.Contains(codes(v, "fail"), "better.same_release") {
		t.Fatalf("the same release was taken: %s\n%s", v.Outcome, dump(v))
	}
	other := cur
	other.Download = "Saltwater.Choir.2022.1080p.WEB-DL.x264-TINCAN"
	if v := Judge(rel, setFor(t, rel, &other), rules); v.Outcome != "chosen" {
		t.Fatalf("a better release was refused: %s\n%s", v.Outcome, dump(v))
	}
	proper := release(row{Name: "Saltwater.Choir.2022.PROPER.1080p.WEB-DL.H.265-TINCAN"})
	if v := Judge(proper, setFor(t, proper, &cur), rules); slices.Contains(codes(v, "fail"), "better.same_release") {
		t.Fatalf("a PROPER counted as the same release\n%s", dump(v))
	}
}

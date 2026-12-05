package mediafiles

import (
	"slices"
	"testing"
)

// TestPackedNever: the optional "packed" never-trait refuses a Release whose
// name says it is an archive, or whose known files hold archives and no video.
func TestPackedNever(t *testing.T) {
	const plain = "The.Lantern.Keepers.2021.1080p.WEB-DL.DDP5.1.H.264-GRP"
	cases := []struct {
		name  string
		on    bool
		rel   string
		files []string
		fail  bool
	}{
		{"off, name says rar", false, plain + ".RAR", nil, false},
		{"on, plain name", true, plain, nil, false},
		{"on, name says rar", true, plain + ".RAR", nil, true},
		{"on, name says 7z", true, plain + ".7z", nil, true},
		{"on, only rar parts", true, plain, []string{"x/a.rar", "x/a.r00", "x/a.r01"}, true},
		{"on, name says zip only in a title", true, "Zip.2013.1080p.WEB-DL.DDP5.1.H.264-GRP", nil, false},
		{"on, title word Rar", true, "Rar.2020.1080p.WEB-DL.DDP5.1.H.264-GRP", nil, false},
		{"on, music tracks beside scans.zip", true, plain, []string{"a/01.flac", "a/scans.zip"}, false},
		{"on, only a zip", true, plain, []string{"a.zip", "a.nfo"}, true},
		{"on, video beside archive", true, plain, []string{"a.mkv", "extras.rar"}, false},
		{"on, video only", true, plain, []string{"a.MKV"}, false},
		{"on, file list unknown", true, plain, nil, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rules := GoodEveryday()
			if c.on {
				rules.Never = append(slices.Clone(rules.Never), "packed")
			}
			rel := release(row{Name: c.rel})
			rel.Files = c.files
			v := Judge(rel, setFor(t, rel, nil), rules)
			if got := slices.Contains(codes(v, "fail"), "hard.safety:packed"); got != c.fail {
				t.Fatalf("refused=%v want %v (fails %v)", got, c.fail, codes(v, "fail"))
			}
		})
	}
}

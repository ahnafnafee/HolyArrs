package mediafiles

import (
	"testing"
	"time"
)

func TestRemuxName(t *testing.T) {
	const file = "Harbor.of.Glass.2018.1080p.BluRay.x264-GRP"
	cases := []struct {
		name, file, release string
		remux               bool
	}{
		{"remux release, bluray file", file, "Harbor.of.Glass.2018.1080p.BluRay.REMUX.AVC-GRP", true},
		{"bdremux word", file, "Harbor.of.Glass.2018.1080p.BDRemux-GRP", true},
		{"file name without resolution", "Harbor.of.Glass.BluRay-GRP", "Harbor.of.Glass.2018.1080p.REMUX-GRP", true},
		{"no release", file, "", false},
		{"plain bluray release", file, file, false},
		{"web release", file, "Harbor.of.Glass.2018.1080p.WEB-DL-GRP", false},
		{"web file in remux release", "Harbor.of.Glass.2018.1080p.WEB-DL-GRP", "Harbor.of.Glass.2018.1080p.REMUX-GRP", false},
		{"4K remux release, 1080p file", file, "Harbor.of.Glass.2018.2160p.UHD.BluRay.REMUX-GRP", false},
		{"file already remux", "Harbor.of.Glass.2018.1080p.REMUX-GRP", "Harbor.of.Glass.2018.1080p.REMUX-GRP", true},
		{"season pack, episode file", "Copper.Valley.S01E02.1080p.BluRay.x264-GRP", "Copper.Valley.S01.1080p.BluRay.REMUX.AVC-GRP", true},
	}
	rules := GoodEveryday()
	for _, c := range cases {
		got := RemuxName(c.file, c.release)
		step, _ := StepOf(got, rules)
		if isRemux := step == "1080p_remux"; isRemux != c.remux {
			t.Errorf("%s: step %q from %q, want remux %v", c.name, step, got, c.remux)
		}
	}
}

// The pick reads a placed file through JudgeName: a BluRay-named file that came in a remux release must read as the remux, or the same remux looks like an upgrade forever.
func TestJudgeNameReadsRemuxRelease(t *testing.T) {
	rules := GoodEveryday()
	info := map[string]any{"torrent_name": "Copper.Valley.S01.1080p.BluRay.REMUX.AVC-GRP"}
	cur := CurrentOf(JudgeName("Copper.Valley.S01E02.1080p.BluRay.x264-GRP", info), 0, time.Time{}, rules)
	if cur.Step != "1080p_remux" {
		t.Errorf("step %q, want 1080p_remux", cur.Step)
	}
	if cur.Group != "GRP" {
		t.Errorf("group %q, want GRP", cur.Group)
	}
	if s := CurrentOf(JudgeName("Copper.Valley.S01E02.1080p.BluRay.x264-GRP", nil), 0, time.Time{}, rules).Step; s != "1080p_bluray" {
		t.Errorf("no torrent name: step %q, want 1080p_bluray", s)
	}
}

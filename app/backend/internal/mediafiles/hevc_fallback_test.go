package mediafiles

import "testing"

func TestHEVCFallback(t *testing.T) {
	rules := GoodEveryday()
	rules.MustHave = []string{"hevc"}
	h264 := release(row{Name: "The.Lantern.Keepers.2021.1080p.WEBRip.x264.AAC-TINCAN"})
	hevc := release(row{Name: "The.Lantern.Keepers.2021.720p.WEB-DL.H.265-QUILL"})
	av1 := release(row{Name: "The.Lantern.Keepers.2021.1080p.WEB-DL.AV1-QUILL"})
	judge := func(r ReleaseFacts) Verdict { return Judge(r, setFor(t, r, nil), rules) }
	if v := judge(h264); !v.Passed {
		t.Fatal(dump(v))
	}
	if v := judge(av1); v.Passed {
		t.Fatal("AV1 should not pass this codec rule")
	}
	candidates := []ReleaseFacts{h264, hevc}
	verdicts := []Verdict{judge(h264), judge(hevc)}
	Rank(candidates, verdicts, rules)
	if verdicts[1].Rank != 1 {
		t.Fatal("eligible HEVC should rank ahead of higher-quality H.264")
	}
	verdicts = []Verdict{judge(h264), judge(hevc)}
	verdicts[1].Passed = false
	Rank(candidates, verdicts, rules)
	if verdicts[0].Rank != 1 {
		t.Fatal("H.264 should rank first when HEVC fails another rule")
	}
}

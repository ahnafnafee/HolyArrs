package mediafiles

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/dlclark/regexp2"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// benchTraits makes n synced traits shaped like TRaSH and Profilarr formats
// (group tiers, codecs, services, HDR, editions, audio, unwanted, language),
// each with its own patterns, and rules that score them all.
func benchTraits(n int) PickRulesBody {
	ts := make([]OwnTrait, 0, n)
	rules := GoodEveryday()
	rules.Traits = nil
	for i := 1; i <= n; i++ {
		var specs []OwnSpec
		switch i % 8 {
		case 0:
			groups := ""
			for g := 0; g < 20; g++ {
				if g > 0 {
					groups += "|"
				}
				groups += fmt.Sprintf("GRP%dX%d", i, g)
			}
			specs = []OwnSpec{{Name: "groups", Kind: "group", Value: "^(" + groups + ")$"},
				{Name: "web", Kind: "source", Value: "web_dl,web_rip"}}
		case 1:
			specs = []OwnSpec{{Name: "x265", Kind: "name", Value: fmt.Sprintf(`[xh][ ._-]?265|\bHEVC(\b|\d)|\bX%dC\b`, i), Required: true},
				{Name: "Not 2160p", Kind: "resolution", Value: "2160", Negate: true, Required: true}}
		case 2:
			specs = []OwnSpec{{Name: "service", Kind: "name", Value: fmt.Sprintf(`\b(amzn|amazon|svc%d)\b(?=[ ._-]web[ ._-]?(dl|rip)?\b)`, i)},
				{Name: "web", Kind: "source", Value: "web_dl,web_rip"}}
		case 3:
			specs = []OwnSpec{{Name: "DV", Kind: "name", Value: fmt.Sprintf(`(?<!HDR10[ ._-])\b(DV|DoVi|DVHDR%d)\b`, i), Required: true},
				{Name: "not SDR", Kind: "name", Value: `\bSDR\b`, Negate: true, Required: true}}
		case 4:
			specs = []OwnSpec{{Name: "edition", Kind: "name", Value: fmt.Sprintf(`(?<=\b[12]\d{3}\b).*\b(Extended|Uncut|Uncensored|Ed%d)\b`, i)}}
		case 5:
			specs = []OwnSpec{{Name: "audio", Kind: "name", Value: fmt.Sprintf(`\b(DD|E-?AC-?3|DDP|AU%d)[ ._-]?(5[ ._]1|7[ ._]1)\b`, i)}}
		case 6:
			specs = []OwnSpec{{Name: "unwanted", Kind: "name", Value: fmt.Sprintf(`(?<!\bTRUE)\b(LQ|LowQuality|BR-?DISK|UW%d)\b`, i)},
				{Name: "x264", Kind: "name", Value: `[xh][ ._-]?264`, Negate: true}}
		case 7:
			specs = []OwnSpec{{Name: "not original", Kind: "language", Value: "!original", Required: true},
				{Name: "not multi", Kind: "name", Value: fmt.Sprintf(`\b(MULTi|DUAL%d)\b`, i), Negate: true}}
		}
		ts = append(ts, OwnTrait{Meta: database.Meta{ID: int64(i)}, Name: fmt.Sprintf("Format %d", i), Match: "name", Specs: specs})
		rules.Traits = append(rules.Traits, TraitPoints{Trait: OwnTraitKey(int64(i)), Points: (i%21 - 10) * 100})
	}
	SetOwnTraits(ts)
	return rules
}

var benchNames = []string{
	"Movie.Title.2024.1080p.AMZN.WEB-DL.DDP5.1.H.264-GRP%dX3",
	"Movie.Title.2024.2160p.WEB-DL.DV.HDR10.DDP5.1.Atmos.H.265-FLUX%d",
	"Movie.Title.2024.Extended.1080p.BluRay.x264-SPARKS%d",
	"Movie.Title.2024.720p.WEBRip.x265.AAC2.0-RARBG%d",
	"Movie.Title.2024.MULTi.1080p.WEB.H264-FW%d",
	"Movie.Title.2024.1080p.BluRay.REMUX.AVC.DTS-HD.MA.7.1-FGT%d",
	"Movie Title 2024 1080p NF WEB-DL DDP5 1 HEVC-NTb%d",
	"Movie.Title.2024.German.DL.1080p.WEB.h265-LQ%d",
}

func benchSearch(n int) ([]ReleaseFacts, []SlotSet) {
	ref := TitleRef{ID: 1, Name: "Movie Title", Year: 2024, Runtime: 120, Kind: "movie", OriginalLanguage: "en"}
	now := time.Now().Add(-6 * time.Hour)
	rels := make([]ReleaseFacts, n)
	sets := make([]SlotSet, n)
	for i := range rels {
		name := fmt.Sprintf(benchNames[i%len(benchNames)], i)
		p := releasename.Parse(name, releasename.Hints{Size: 6 << 30})
		rels[i] = ReleaseFacts{Name: name, Parse: p, Size: 6 << 30, Protocol: "torrent", Seeders: ptr(40), PublishedAt: now}
		m := MatchTitle(p, []TitleRef{ref})
		sets[i] = SlotSet{Match: m, SlotIDs: []int64{1}, RuntimeMinutes: 120, Out: true, MinSeeders: ptr(1)}
	}
	return rels, sets
}

// BenchmarkJudgeTraits judges one Release, and a 200-Release search (judge
// every one, then rank), against rules with 64 and with 256 synced traits.
// A file already in the Library is set, so its points are counted too.
func BenchmarkJudgeTraits(b *testing.B) {
	for _, n := range []int{64, 113, 256} {
		rules := benchTraits(n)
		cur := CurrentOf("Movie.Title.2024.720p.WEB-DL.x264-OLD", 3<<30, time.Now().Add(-48*time.Hour), rules)
		rels, sets := benchSearch(200)
		for i := range sets {
			sets[i].Current = &cur
		}
		b.Run(fmt.Sprintf("one/traits=%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_ = Judge(rels[0], sets[0], rules)
			}
		})
		b.Run(fmt.Sprintf("search200/traits=%d", n), func(b *testing.B) {
			b.ReportAllocs()
			vs := make([]Verdict, len(rels))
			for b.Loop() {
				for i := range rels {
					vs[i] = Judge(rels[i], sets[i], rules)
				}
				Rank(rels, vs, rules)
			}
		})
	}
	SetOwnTraits(nil)
}

// BenchmarkBigGroupList judges one Release against one trait shaped like
// TRaSH's largest formats (Anime LQ Groups, 137 group tests), and against
// one at the SpecMaxTests bound, when no group fits (every test runs).
func BenchmarkBigGroupList(b *testing.B) {
	p := releasename.Parse("Show.S01E01.1080p.WEB-DL.x264-GOOD", releasename.Hints{})
	for _, n := range []int{137, SpecMaxTests} {
		SetOwnTraits([]OwnTrait{{Meta: database.Meta{ID: 1}, Name: "LQ", Source: "import", Specs: bigGroupList(n)}})
		b.Run(fmt.Sprintf("tests=%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_, _ = ownMatches(1, p)
			}
		})
	}
	SetOwnTraits(nil)
}

// BenchmarkLongPattern: what a release group list at the old bound and at
// the group bound costs. match runs it against the groups of typical
// Release names (none in it, so every name in the list is tried, and the
// last one, so the whole list is walked to a fit); compile is what reading
// it costs once; retained-B is the memory one compiled list keeps.
func BenchmarkLongPattern(b *testing.B) {
	groups := []string{"NTb", "FLUX", "FraMeSToR", "SPARKS", "playWEB", "CtrlHD", "DON", "SubsPlease", "YTS", "HDHOME"}
	for _, size := range []int{SpecMaxPattern, SpecMaxGroupPattern} {
		// Anchored, and the unanchored word form many formats use.
		anchored := groupList(size)
		words := `\b(` + anchored[len(`^(?:`):len(anchored)-len(`)$`)] + `)\b`
		for _, shape := range []struct{ name, pattern string }{{"anchored", anchored}, {"words", words}} {
			re, err := CompileSpecPattern("group", shape.pattern)
			if err != nil {
				b.Fatal(err)
			}
			id := fmt.Sprintf("bytes=%d/%s", size, shape.name)
			for _, in := range []struct {
				name   string
				groups []string
				want   bool
			}{{"miss", groups, false}, {"last", []string{"LASTGRP"}, true}} {
				b.Run(id+"/match/"+in.name, func(b *testing.B) {
					b.ReportAllocs()
					i := 0
					for b.Loop() {
						ok, err := re.MatchString(in.groups[i%len(in.groups)])
						if err != nil || ok != in.want {
							b.Fatal(ok, err)
						}
						i++
					}
				})
			}
			b.Run(id+"/compile", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					if _, err := CompileSpecPattern("group", shape.pattern); err != nil {
						b.Fatal(err)
					}
				}
			})
			b.Run(id+"/retained", func(b *testing.B) {
				const n = 500
				var before, after runtime.MemStats
				keep := make([]*regexp2.Regexp, n)
				for b.Loop() {
					clear(keep)
					runtime.GC()
					runtime.ReadMemStats(&before)
					for i := range keep {
						keep[i], _ = CompileSpecPattern("group", shape.pattern)
					}
					runtime.GC()
					runtime.ReadMemStats(&after)
				}
				b.ReportMetric(float64(after.HeapAlloc-before.HeapAlloc)/n, "retained-B")
				runtime.KeepAlive(keep)
			})
		}
	}
}

// BenchmarkLookbehindPattern is the shape Dictionarry's group tiers use, a
// list behind a lookbehind for a separator, run as a group test runs it:
// against the parsed group only. miss and last are ordinary groups. prefix
// is the slow case: a long leading [bracket], which the parser reads as
// the group, where every word starts like each listed name.
func BenchmarkLookbehindPattern(b *testing.B) {
	// A leading bracket of about size bytes, as the parser reads it.
	bracket := func(b *testing.B, size int) string {
		text := strings.TrimSpace(strings.Repeat("Grp1 ", size/5))
		g := releasename.Parse("["+text+"] Show - 01 (1080p).mkv", releasename.Hints{}).Group.Value
		if g != text {
			b.Fatalf("parsed group of %d bytes, want %d", len(g), len(text))
		}
		return g
	}
	for _, size := range []int{SpecMaxPattern, SpecMaxGroupPattern} {
		list := groupList(size - 11)
		pattern := `(?<=^|[\s.-])(` + list[len(`^(?:`):len(list)-len(`)$`)] + `)\b`
		if len(pattern) != size {
			b.Fatalf("pattern of %d bytes, want %d", len(pattern), size)
		}
		re, err := CompileSpecPattern("group", pattern)
		if err != nil {
			b.Fatal(err)
		}
		run := func(name string, want bool, groups ...string) {
			b.Run(fmt.Sprintf("bytes=%d/%s", size, name), func(b *testing.B) {
				i := 0
				for b.Loop() {
					ok, err := re.MatchString(groups[i%len(groups)])
					if err != nil || ok != want {
						b.Fatal(ok, err)
					}
					i++
				}
			})
		}
		run("miss", false, "NTb", "FLUX", "FraMeSToR", "SPARKS", "playWEB", "CtrlHD", "DON", "SubsPlease", "YTS", "HDHOME")
		run("last", true, "LASTGRP")
		for _, n := range []int{250, 1000, 4000, 16000} {
			run(fmt.Sprintf("prefix=%d", n), false, bracket(b, n))
		}
	}
}

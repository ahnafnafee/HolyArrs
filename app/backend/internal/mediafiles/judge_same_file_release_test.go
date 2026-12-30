package mediafiles

import (
	"slices"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// A show with a named season, the way Sonarr names Bleach season 17.
func namedSeasonShow() []TitleRef {
	return []TitleRef{{ID: 1, Name: "Bleach", Kind: "show", SeasonNames: map[int]string{17: "Thousand-Year Blood War"}}}
}

// importedFile is a Library file an old app brought over: it keeps the
// release's name as its release name and no download name.
func importedFile(name string) File {
	return File{Size: 1900 << 20, ReleaseName: &name, MediaInfo: map[string]any{}}
}

func showRelease(name string) ReleaseFacts {
	p := ParseForLibrary(name, releasename.Hints{Size: 1900 << 20, Show: true}, namedSeasonShow())
	return ReleaseFacts{Name: name, Parse: p, Size: 1900 << 20, Protocol: "torrent"}
}

func goodEnoughFar() PickRulesBody {
	rules := GoodEveryday()
	rules.GoodEnoughAt = "2160p_remux"
	return rules
}

// TestSameReleaseAsFileIsNotAFix: a Release named like the file's own
// release name is the file, however it counts as "fixed". The file here is
// given no fix, as when its name and the Release's are read differently, so
// the Release looks like a fix of the very file it is (B1).
func TestSameReleaseAsFileIsNotAFix(t *testing.T) {
	const name = "[Knight-Subs] Bleach Thousand-Year Blood War - E42v2 - Son of Darkness (1080p CR WEB-DL Dual-Audio DDP2 0 AAC H 264)"
	rules := goodEnoughFar()
	rel := showRelease(name)
	cur := CurrentOfOwnedFile(importedFile(name), name, Version{}, Title{}, rules)
	cur.Fix = 0
	if rel.Parse.Fix != 1 {
		t.Fatalf("the release reads as fix %d, want 1: the test shows nothing", rel.Parse.Fix)
	}
	for _, tc := range []struct{ label, name string }{
		{"identical", name},
		{"with a file extension", name + ".mkv"},
		{"other separators", "[Knight-Subs].Bleach.Thousand-Year.Blood.War.-.E42v2.-.Son.of.Darkness.(1080p.CR.WEB-DL.Dual-Audio.DDP2.0.AAC.H.264)"},
		{"other case", "[KNIGHT-SUBS] BLEACH THOUSAND-YEAR BLOOD WAR - E42V2 - SON OF DARKNESS (1080P CR WEB-DL DUAL-AUDIO DDP2 0 AAC H 264)"},
	} {
		t.Run(tc.label, func(t *testing.T) {
			r := showRelease(tc.name)
			if Gains(r, rules, &cur) {
				t.Fatalf("the file's own release gains over the file")
			}
			var v Verdict
			v.better(r, rules, &cur, stepIndex(rules, StepFor(r.Parse)), sumPoints(r.Parse, rules), 0)
			if !slices.Contains(codes(v, "fail"), "better.same_release") {
				t.Fatalf("not refused as the same release:\n%s", dump(v))
			}
		})
	}
	// The fix still counts for another release: the file here is v1.
	v1 := "[Knight-Subs] Bleach Thousand-Year Blood War - E42 - Son of Darkness (1080p CR WEB-DL Dual-Audio DDP2 0 AAC H 264)"
	old := CurrentOfOwnedFile(importedFile(v1), v1, Version{}, Title{}, rules)
	if !Gains(rel, rules, &old) {
		t.Fatalf("the v2 does not replace the v1 any more")
	}
}

// The same holds for a movie whose file the old app named like the Release,
// through the Judge, and for a name the parser reads no fix from at all
// (a trailing "v4" after the tags, B1's HatSubs episode).
func TestSameReleaseAsFileIsRefusedByJudge(t *testing.T) {
	rules := goodEnoughFar()
	movie := "Saltwater.Choir.2022.PROPER.1080p.WEB-DL.H.265-TINCAN"
	rel := release(row{Name: movie})
	cur := CurrentOfOwnedFile(importedFile(movie), movie, Version{}, Title{}, rules)
	cur.Fix = 0 // read without the PROPER, as a file read by another parser would be
	if v := Judge(rel, setFor(t, rel, &cur), rules); v.Outcome != "refused" || !slices.Contains(codes(v, "fail"), "better.same_release") {
		t.Fatalf("the movie's own release was taken: %s\n%s", v.Outcome, dump(v))
	}
	other := cur
	other.Release = "Saltwater.Choir.2022.1080p.WEB-DL.H.265-TINCAN"
	if v := Judge(rel, setFor(t, rel, &other), rules); !slices.Contains(codes(v, "pass"), "better.fix") {
		t.Fatalf("a PROPER of another name stopped counting:\n%s", dump(v))
	}

	show := "[HatSubs] One Piece 1000 (BD 1080p 10-bit Opus) v4 [7FEC1AF3]"
	sr := showRelease(show)
	sc := CurrentOfOwnedFile(importedFile(show), show, Version{}, Title{}, rules)
	if Gains(sr, rules, &sc) {
		t.Fatalf("the HatSubs release gains over its own file")
	}
}

// A plus is part of the name: HDR10+ is not HDR10, so the Release is not
// the file just because its letters and digits agree.
func TestSameReleaseKeepsThePlus(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"Show.S01E01.2160p.WEB-DL.DV.HDR10+.H.265-GRP", "Show.S01E01.2160p.WEB-DL.DV.HDR10.H.265-GRP", false},
		{"Show.S01E01.2160p.WEB-DL.DDP5.1-GRP", "Show.S01E01.2160p.WEB-DL.DDP5.1-GRP.mkv", true},
		{"Show.S01E01.2160p.WEB-DL.DDP5.1-GRP", "Show S01E01 2160p WEB-DL DDP5 1-GRP.torrent", true},
		{"Show.S01E01.1080p.WEB-DL-GRP", "Show.S01E01.1080p.WEB-DL-GRP2", false},
		{"", "", false},
	} {
		if got := sameRelease(tc.a, tc.b); got != tc.want {
			t.Errorf("sameRelease(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
	}
}

// What the fixed re-release rule does with a PROPER or REPACK of another
// release group than the file's, by mode. Only the identical release is
// excluded above; the rest is the rule's to say (take_any is Sonarr's and
// Radarr's "prefer and upgrade", the default of an imported rule).
func TestFixFromAnotherGroupFollowsProperPolicy(t *testing.T) {
	const proper = "The.Lantern.Keepers.2021.PROPER.1080p.WEB-DL.H.265-QUILL"
	pts := sumPoints(release(row{Name: proper}).Parse, GoodEveryday())
	for _, tc := range []struct {
		mode      string
		group     string
		curPoints int
		want      bool
	}{
		{"take_any", "TINCAN", pts, true},
		{"take_any", "TINCAN", pts + 1, false},
		{"same_group_only", "TINCAN", pts, false},
		{"same_group_only", "QUILL", pts, true},
		{"prefer_only", "QUILL", pts, false},
		{"ignore", "QUILL", pts, false},
	} {
		t.Run(tc.mode+"/"+tc.group, func(t *testing.T) {
			rules := goodEnoughFar()
			rules.ProperPolicy = ProperPolicy{Mode: tc.mode}
			rel := release(row{Name: proper})
			cur := &Current{Step: "1080p_web", Points: tc.curPoints, Group: tc.group, Release: "The.Lantern.Keepers.2021.1080p.WEB-DL.H.265-" + tc.group}
			v := Judge(rel, setFor(t, rel, cur), rules)
			if got := slices.Contains(codes(v, "pass"), "better.fix"); got != tc.want {
				t.Fatalf("better.fix = %v, want %v\n%s", got, tc.want, dump(v))
			}
		})
	}
}

// A media server's copy is a file too: the Release it is named like is never
// better than it, a v2 of a v1 copy still is.
func TestSameReleaseAsServerCopyIsNotAFix(t *testing.T) {
	const v2 = "[Knight-Subs] Bleach Thousand-Year Blood War - E42v2 - Son of Darkness (1080p CR WEB-DL Dual-Audio DDP2 0 AAC H 264)"
	rules := goodEnoughFar()
	rel := showRelease(v2)
	if cur := (ServerCopy{Name: v2}).Current(Title{}, rules); cur == nil || Gains(rel, rules, cur) {
		t.Fatalf("the copy's own release gains over it: %+v", cur)
	}
	if cur := (ServerCopy{Name: strings.Replace(v2, "E42v2", "E42", 1)}).Current(Title{}, rules); cur == nil || !Gains(rel, rules, cur) {
		t.Fatalf("the v2 does not replace the v1 copy: %+v", cur)
	}
}

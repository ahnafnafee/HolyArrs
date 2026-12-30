package mediafiles

import "testing"

// A file whose show has a named season keeps the version its name gives the
// episode ("E42v2"), so only a higher version is a fix of it, whichever group
// made either one.
func TestNamedSeasonFileKeepsItsVersion(t *testing.T) {
	name := func(group, episode string) string {
		return "[" + group + "] Bleach Thousand-Year Blood War - " + episode + " - Son of Darkness (1080p CR WEB-DL Dual-Audio DDP2 0 AAC H 264)"
	}
	rules := goodEnoughFar()
	for _, tc := range []struct {
		label, file, release string
		want                 bool
	}{
		{"v2 over another group's v2", name("Knight-Subs", "E42v2"), name("Moon-Subs", "E42v2"), false},
		{"and the other way round", name("Moon-Subs", "E42v2"), name("Knight-Subs", "E42v2"), false},
		{"v2 over v3", name("Knight-Subs", "E42v3"), name("Knight-Subs", "E42v2"), false},
		{"v2 over another group's v3", name("Knight-Subs", "E42v3"), name("Moon-Subs", "E42v2"), false},
		{"v3 over v2", name("Knight-Subs", "E42v2"), name("Knight-Subs", "E42v3"), true},
		{"v2 over v1", name("Knight-Subs", "E42"), name("Knight-Subs", "E42v2"), true},
		{"v1 over v2", name("Knight-Subs", "E42v2"), name("Knight-Subs", "E42"), false},
	} {
		t.Run(tc.label, func(t *testing.T) {
			rel := showRelease(tc.release)
			cur := CurrentOfOwnedFile(importedFile(tc.file), tc.file, Version{}, Title{}, rules)
			if got := Gains(rel, rules, &cur); got != tc.want {
				t.Fatalf("gains = %v, want %v (release fix %d, file fix %d)", got, tc.want, rel.Parse.Fix, cur.Fix)
			}
		})
	}
}

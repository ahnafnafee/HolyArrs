package mediafiles

import (
	"slices"
	"testing"
)

// A fixed copy from another group does not repair the file in the Library,
// so it may not replace it with fewer points (#1935).
func TestTakeAnyFixFromAnotherGroupKeepsPoints(t *testing.T) {
	rules := GoodEveryday()
	const proper = "The.Lantern.Keepers.2021.PROPER.1080p.WEB-DL.H.265-QUILL"
	pts := sumPoints(release(row{Name: proper}).Parse, rules)
	for _, tc := range []struct {
		name  string
		group string
		cur   int
		want  bool
	}{
		{"same group, fewer points", "QUILL", pts + 1000, true},
		{"same group, other case", "quill", pts + 1000, true},
		{"other group, fewer points", "TINCAN", pts + 1000, false},
		{"other group, one point fewer", "TINCAN", pts + 1, false},
		{"other group, equal points", "TINCAN", pts, true},
		{"other group, more points", "TINCAN", pts - 5, true},
		{"file without a group, fewer points", "", pts + 1000, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rel := release(row{Name: proper})
			cur := &Current{Step: "1080p_web", Points: tc.cur, Group: tc.group}
			v := Judge(rel, setFor(t, rel, cur), rules)
			if got := slices.Contains(codes(v, "pass"), "better.fix"); got != tc.want {
				t.Fatalf("better.fix = %v, want %v: %+v", got, tc.want, v.Reasons)
			}
		})
	}
}

// The reporter's path: imported rules judge with betterImported. The PROPER
// from another group with far fewer points now falls to "not better".
func TestTakeAnyFixImportedRules(t *testing.T) {
	rules := FourK()
	rules.Synced = &SyncedProfile{From: "import", App: "radarr"}
	for _, tc := range []struct {
		name, group, want string
		cur               int
	}{
		{"other group, far fewer points", "GROUPA", "better.not_better", 23800},
		{"same group, fewer points", "GROUPB", "better.fix", 23800},
		{"other group, no fewer points", "GROUPA", "better.fix", -1000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rel := release(row{Name: "The.Lantern.Keepers.2021.PROPER.2160p.WEB-DL.H.265-GROUPB"})
			cur := &Current{Step: "2160p_web", Points: tc.cur, Group: tc.group}
			v := Judge(rel, setFor(t, rel, cur), rules)
			if !slices.Contains(codes(v, "pass"), tc.want) && !slices.Contains(codes(v, "fail"), tc.want) {
				t.Fatalf("want %s: %+v", tc.want, v.Reasons)
			}
		})
	}
}

// REPACK, PROPER2 and REAL from the same group stay fixes under take_any;
// a REPACK from another group with fewer points does not.
func TestTakeAnyFixKinds(t *testing.T) {
	rules := GoodEveryday()
	for _, tc := range []struct {
		name, tag, group string
		want             bool
	}{
		{"repack same group", "REPACK", "QUILL", true},
		{"proper2 same group", "PROPER2", "QUILL", true},
		{"real proper same group", "REAL.PROPER", "QUILL", true},
		{"repack other group", "REPACK", "TINCAN", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rel := release(row{Name: "The.Lantern.Keepers.2021." + tc.tag + ".1080p.WEB-DL.H.265-QUILL"})
			cur := &Current{Step: "1080p_web", Points: 9999, Group: tc.group}
			v := Judge(rel, setFor(t, rel, cur), rules)
			if got := slices.Contains(codes(v, "pass"), "better.fix"); got != tc.want {
				t.Fatalf("better.fix = %v, want %v: %+v", got, tc.want, v.Reasons)
			}
		})
	}
}

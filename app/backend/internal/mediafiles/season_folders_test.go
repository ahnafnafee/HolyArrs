package mediafiles

import "testing"

// A show's own season folder choice wins over the naming setting; with
// none it follows the setting.
func TestForShowSeasonFolders(t *testing.T) {
	for _, tc := range []struct {
		setting bool
		choice  string
		want    bool
	}{
		{true, "", true}, {false, "", false},
		{true, SeasonFoldersOff, false}, {false, SeasonFoldersOn, true},
	} {
		s := NamingDefaults()
		s.SeasonFolders = tc.setting
		show := NameFacts{Title: "Lab Show", Year: 2025}
		if folder := SeasonFolder(s.ForShow(Title{SeasonFolders: tc.choice}), show, 1); (folder != "") != tc.want {
			t.Fatalf("setting %v choice %q: season folder %q", tc.setting, tc.choice, folder)
		}
	}
}

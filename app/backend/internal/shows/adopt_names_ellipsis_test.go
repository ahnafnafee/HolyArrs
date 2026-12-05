package shows

import (
	"fmt"
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

func TestSameCutNames(t *testing.T) {
	cases := []struct {
		file, ep string
		want     bool
	}{
		{"Until We Meet Again…", "Until We Meet Again...", true},
		{"Until We Meet Again...", "Until We Meet Again…", true},
		{"Until We Meet Again...", "Until We Meet Again...", true},
		{"Until We Meet Again…", "Until We Meet Again", true},
		{"Until We Meet Again", "Until We Meet Again...", true},
		{"Until We Meet...", "Until We Meet Again...", false},
		{"Until We Meet...", "Until We Meet Again", false},
		{"Reunion (1)...", "Reunion (2)", false},
		{"Reunion", "Reunion", true},
	}
	for _, c := range cases {
		if got := formOf(c.file).same(formOf(c.ep)); got != c.want {
			t.Errorf("same(%q, %q) = %v, want %v", c.file, c.ep, got, c.want)
		}
	}
}

// A file whose episode name ends in an ellipsis is placed by name when it is
// the whole of one episode's name, with or without the ellipsis there (#1255);
// a name that may be another episode's name cut short is not.
func TestByTitleCutNames(t *testing.T) {
	x := newEpisodeIndex(metadata.Show{Episodes: []metadata.Episode{
		{Season: 1, Number: 62, Name: "The Return"},
		{Season: 1, Number: 63, Name: "The Return of Goku"},
		{Season: 1, Number: 64, Name: "Until We Meet Again..."},
		{Season: 1, Number: 65, Name: "Farewell"},
	}})
	for _, c := range []struct {
		file string
		want []int
	}{
		{"Until We Meet Again…", []int{2}},
		{"Until We Meet Again...", []int{2}},
		{"Until We Meet...", nil},
		{"Farewell...", []int{3}},
		{"The Return...", nil}, // may be "The Return of Goku" cut
		{"The Return", []int{0}},
		{"The Return of Goku", []int{1}},
	} {
		got, _ := x.byTitle(namesOf(c.file), 1)
		if !slices.Equal(got, c.want) {
			t.Errorf("byTitle(%q) = %v, want %v", c.file, got, c.want)
		}
	}
}

// The reported case: a show listing episodes 59 to 64 in one season, files
// numbered by a split-season order. All six files link by name, the last one
// whose name ends in "…" included.
func TestEllipsisFileLinksAcrossOrders(t *testing.T) {
	names := []string{"Goku's Ultimate Attack", "Piccolo's Decision", "Super 17", "Dragon Ball Z: Ultimate Showdown", "Shenron Returns", "Until We Meet Again..."}
	files := []string{"Goku's Ultimate Attack", "Piccolo's Decision", "Super 17", "Dragon Ball Z - Ultimate Showdown", "Shenron Returns", "Until We Meet Again…"}
	for _, source := range []string{"Until We Meet Again...", "Until We Meet Again…", "Until We Meet Again"} {
		sh := metadata.Show{}
		for i, n := range names {
			if i == len(names)-1 {
				n = source
			}
			sh.Episodes = append(sh.Episodes, metadata.Episode{Season: 1, Number: 59 + i, Name: n})
		}
		var vids []library.AdoptVideo
		for i, f := range files {
			vids = append(vids, library.AdoptVideo{Path: fmt.Sprintf("Dragon Ball GT (1996) - S03E%02d - %s [HDTV-1080p][8bit][x265][AAC 2.0][IT].mkv", 19+i, f), Size: 1 << 20})
		}
		for i, got := range mapEpisodeFiles(vids, sh, "aired") {
			if len(got.Keys) != 1 || got.Keys[0] != [2]int{1, 59 + i} {
				t.Errorf("source %q: %s -> %v %q, want S01E%d", source, got.Path, got.Keys, got.Why, 59+i)
			}
		}
	}
}

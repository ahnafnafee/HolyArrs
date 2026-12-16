package migrate

import (
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// Sonarr's per-series season folder switch becomes the show's own choice,
// a show without it follows the naming setting, and it is not left on the
// not moved list.
func TestPlanSonarrSeasonFolder(t *testing.T) {
	show := func(id int64, tvdb string, extra map[string]any) Title {
		return Title{SourceID: id, Kind: "show", Name: "Show " + tvdb, IDs: map[string]string{"tvdb": tvdb}, Path: "/tv/Show " + tvdb, Monitored: true, Extra: extra}
	}
	sonarr := &Snapshot{Kind: Sonarr, Folders: []Folder{{Path: "/tv"}}, Titles: []Title{
		show(1, "201", map[string]any{"season_folder": false}),
		show(2, "202", map[string]any{"season_folder": true}),
		show(3, "203", map[string]any{}),
	}}
	sonarr.finish()
	p := BuildPlan([]Input{{1, sonarr}}, Choices{})
	for tvdb, want := range map[string]string{"201": mediafiles.SeasonFoldersOff, "202": mediafiles.SeasonFoldersOn, "203": ""} {
		if got := item(t, p, GroupTitles, "title:show:tvdb:"+tvdb).Title.SeasonFolders; got != want {
			t.Fatalf("%s: season folders %q, want %q", tvdb, got, want)
		}
	}
	for _, n := range p.NotMoved {
		if strings.HasPrefix(n.What, "season_folder (on") {
			t.Fatalf("still not moved: %+v", n)
		}
	}
}

// A moved show keeps Sonarr's season folder switch, with its folder and
// without one.
func TestMoveShowTakesSonarrSeasonFolder(t *testing.T) {
	saved := cunkExtra
	cunkExtra = map[string]any{"season_folder": false}
	t.Cleanup(func() { cunkExtra = saved })
	right := cunk(map[string]string{"tmdb": "211", "tvdb": "414217", "imdb": "tt16867040"})
	for _, files := range [][]string{cunkFiles, nil} {
		l, _ := cunkSetup(t, cunkSonarr, []metadata.Show{right}, files...)
		if got := lineOf(t, l.move(t, Choices{}).Report, cunkKey); got.Result != ResAdopted && got.Result != ResCreated {
			t.Fatalf("files %v: %+v", files, got)
		}
		var sf string
		if err := l.st.Read().QueryRow(`SELECT season_folders FROM titles WHERE json_extract(source_ids, '$.tvdb') = '414217'`).Scan(&sf); err != nil {
			t.Fatalf("files %v: %v", files, err)
		}
		if sf != mediafiles.SeasonFoldersOff {
			t.Fatalf("files %v: season folders %q", files, sf)
		}
	}
}

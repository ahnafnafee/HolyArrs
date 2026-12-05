package migrate

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// Sonarr's series type becomes the show's episode order and its new items
// choice the show's new seasons choice, from the API's words or a backup's
// numbers; neither is left on the not moved list, and an unknown value is.
func TestPlanSonarrSeriesTypeAndNewSeasons(t *testing.T) {
	show := func(id int64, tvdb string, extra map[string]any) Title {
		n := strconv.FormatInt(id, 10)
		return Title{SourceID: id, Kind: "show", Name: "Show " + n, IDs: map[string]string{"tvdb": tvdb}, Path: "/tv/Show " + n, Monitored: true, Extra: extra}
	}
	sonarr := &Snapshot{Kind: Sonarr, Folders: []Folder{{Path: "/tv"}}, Titles: []Title{
		show(1, "101", map[string]any{"show_type": "anime", "new_seasons": "none"}),
		show(2, "102", map[string]any{"show_type": "Daily", "new_seasons": "all"}),
		show(3, "103", map[string]any{"show_type": "2", "new_seasons": "1"}),
		show(4, "104", map[string]any{"show_type": "standard"}),
		show(5, "105", map[string]any{"show_type": "cartoon", "new_seasons": "some"}),
	}}
	sonarr.finish()
	p := BuildPlan([]Input{{1, sonarr}}, Choices{})
	for _, c := range []struct{ tvdb, order, seasons, detail string }{
		{"101", library.OrderAbsolute, "none", "episode order: absolute; new seasons: none"},
		{"102", library.OrderDaily, "all", "episode order: daily"},
		{"103", library.OrderAbsolute, "none", "episode order: absolute"},
		{"104", library.OrderAired, "", ""},
		{"105", "", "", ""},
	} {
		it := item(t, p, GroupTitles, "title:show:tvdb:"+c.tvdb)
		if it.Title.EpisodeOrder != c.order || it.Title.NewSeasons != c.seasons || !strings.Contains(it.Detail, c.detail) {
			t.Fatalf("%s: order %q new seasons %q detail %q", c.tvdb, it.Title.EpisodeOrder, it.Title.NewSeasons, it.Detail)
		}
	}
	for _, n := range p.NotMoved {
		if strings.HasPrefix(n.What, "show_type (on") || strings.HasPrefix(n.What, "new_seasons (on") {
			t.Fatalf("still not moved: %+v", n)
		}
	}
	for _, k := range []string{"show_type", "new_seasons"} {
		found := false
		for _, n := range p.NotMoved {
			found = found || strings.HasPrefix(n.What, "Show 5: "+k) && strings.Contains(n.Why, "this server's default")
		}
		if !found {
			t.Fatalf("unknown %s not listed: %+v", k, p.NotMoved)
		}
	}
}

// A moved anime show takes the absolute order and Sonarr's new seasons
// choice, with its folder and with none; its files named by season and
// episode are still placed, and this server's defaults stay.
func TestMoveShowTakesSonarrSeriesType(t *testing.T) {
	saved := cunkExtra
	cunkExtra = map[string]any{"show_type": "anime", "new_seasons": "none"}
	t.Cleanup(func() { cunkExtra = saved })
	right := cunk(map[string]string{"tmdb": "211", "tvdb": "414217", "imdb": "tt16867040"})
	aired := time.Date(2022, 9, 1, 0, 0, 0, 0, time.UTC)
	right.Episodes = []metadata.Episode{{Season: 1, Number: 1, Absolute: 1, AirDate: &aired, AirDay: "2022-09-01"}, {Season: 1, Number: 2, Absolute: 2, AirDate: &aired, AirDay: "2022-09-01"}}
	for _, files := range [][]string{cunkFiles, nil} {
		l, _ := cunkSetup(t, cunkSonarr, []metadata.Show{right}, files...)
		if got := lineOf(t, l.move(t, Choices{}).Report, cunkKey); got.Result != ResAdopted && got.Result != ResCreated {
			t.Fatalf("files %v: %+v", files, got)
		}
		var order, seasons string
		if err := l.st.Read().QueryRow(`SELECT episode_order, new_parts_policy FROM titles WHERE json_extract(source_ids, '$.tvdb') = '414217'`).Scan(&order, &seasons); err != nil {
			t.Fatalf("files %v: %v", files, err)
		}
		if order != library.OrderAbsolute || seasons != "none" {
			t.Fatalf("files %v: order %q new seasons %q", files, order, seasons)
		}
		// Files named by season and episode still find their episodes.
		if n := l.count(t, showFilled); n != len(files) {
			t.Fatalf("files %v: %d episodes have a file", files, n)
		}
		defs, err := library.ReadShowDefaults(t.Context(), l.st.Read())
		if err != nil || defs.EpisodeOrder != library.OrderAired || defs.NewSeasons != "all" {
			t.Fatalf("this server's defaults changed: %+v %v", defs, err)
		}
	}
}

package migrate

import (
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/subtitles"
)

// subtitleSearchOff reads Bazarr with Sonarr or Radarr switched off: Bazarr
// searches nothing for that side.
func (b *builder) subtitleSearchOff(sub *SubtitleSetup) {
	var off []string
	for _, x := range []struct{ key, kind string }{{"use_radarr", "movies"}, {"use_sonarr", "shows"}} {
		if v, ok := sub.Defaults[x.key]; ok && isOff(v) {
			off = append(off, x.kind)
		}
	}
	if len(off) > 0 && len(off) < 2 {
		detail := "no subtitle search for movies"
		if off[0] == "shows" {
			detail = "no subtitle search for shows"
		}
		b.add(GroupSubtitles, Item{Key: "subtitles:search_off", Name: "Subtitle search off", From: b.from("subtitles.defaults", -1),
			Detail: detail, Why: "Bazarr does not search subtitles for them", Subtitles: &SubtitlePlan{SearchOff: off}})
	}
}

// subtitleSearchOff turns subtitle search off for the kinds Bazarr skipped.
func (r *run) subtitleSearchOff(it Item, cur subtitles.Settings) (string, string) {
	sp := it.Subtitles
	next := cur
	for _, k := range sp.SearchOff {
		switch k {
		case "movies":
			next.SearchMovies = false
		case "shows":
			next.SearchShows = false
		}
	}
	if next.SearchMovies == cur.SearchMovies && next.SearchShows == cur.SearchShows {
		return ResAlready, "subtitle search is already off for them"
	}
	if r.dry {
		return ResChange, it.Detail
	}
	before, _ := json.Marshal([]bool{cur.SearchMovies, cur.SearchShows})
	after, _ := json.Marshal([]bool{next.SearchMovies, next.SearchShows})
	err := subtitles.SaveSettings(r.ctx, r.m.Store, next, r.by, func(tx *sql.Tx) error {
		return r.markTx(tx, it.Key, "subtitle_search", 0, string(before), string(after))
	})
	return result(err, ResChanged, it.Detail)
}

// isOff reads an on/off value from an old app's settings: false, "False", 0.
func isOff(v any) bool {
	switch x := v.(type) {
	case bool:
		return !x
	case string:
		s := strings.ToLower(strings.TrimSpace(x))
		return s == "false" || s == "0" || s == "no" || s == "off"
	case float64:
		return x == 0
	case int:
		return x == 0
	case int64:
		return x == 0
	}
	return false
}

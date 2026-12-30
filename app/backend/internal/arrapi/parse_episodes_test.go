package arrapi

import (
	"fmt"
	"testing"
)

func episodeLabels(v map[string]any) string {
	out := []string{}
	l, _ := v["episodes"].([]any)
	for _, x := range l {
		e := x.(map[string]any)
		out = append(out, fmt.Sprintf("%vx%v", e["seasonNumber"], e["episodeNumber"]))
	}
	return fmt.Sprint(out)
}

// The episodes answered are the ones an import of that name would fill:
// releases may number a show another way, hold several seasons, or give
// the episode's name.
func TestParseEpisodesAsTheImportPicksThem(t *testing.T) {
	r := newParseRig(t)
	anime := r.addTitle("show", "Long Anime", 2010, `{"tvdb":"5"}`, map[int][]int{1: {1, 2, 13, 14}})
	r.exec(`UPDATE items SET numbers = json_set(numbers, '$.alt_season', 2, '$.alt_episode', json_extract(numbers, '$.episode') - 12) WHERE title_id = ? AND json_extract(numbers, '$.episode') > 12`, anime)
	office := r.addTitle("show", "The Office", 2005, `{"tvdb":"73244"}`, map[int][]int{0: {1}, 1: {1, 2}, 2: {1}, 7: {12, 13}})
	r.exec(`UPDATE items SET name = 'Ultimatum' WHERE title_id = ? AND json_extract(numbers, '$.episode') = 12`, office)
	r.exec(`UPDATE items SET name = 'The Seminar' WHERE title_id = ? AND json_extract(numbers, '$.episode') = 13`, office)
	r.exec(`UPDATE items SET air_day = '2005-03-24' WHERE title_id = ? AND json_extract(numbers, '$.season') = 1 AND json_extract(numbers, '$.episode') = 1`, office)
	for name, want := range map[string]string{
		"Long Anime S02E01 1080p WEB-DL-GRP":           "[1x13]",
		"Long Anime S02 1080p WEB-DL-GRP":              "[1x13 1x14]",
		"Long Anime S01E02 1080p WEB-DL-GRP":           "[1x2]",
		"[Grp] Long Anime - 113 [1080p]":               "[1x13]",
		"The Office S01-S02 1080p BluRay-GRP":          "[1x1 1x2 2x1]",
		"The.Office.S07E13.Ultimatum.1080p.WEB-DL-GRP": "[7x12]",
		"The.Office.S07E13.1080p.WEB-DL-GRP":           "[7x13]",
		"The.Office.S01E02E03.1080p.WEB-DL-GRP":        "[1x2]", // the Library has no 1x3
		"The Office S00E01 1080p WEB-DL-GRP":           "[0x1]",
		"The.Office.2005.03.24.1080p.WEB-DL-GRP":       "[1x1]",
		"The Office S01E99 1080p WEB-DL-GRP":           "[]",
	} {
		if _, v := r.parse("sonarr", name); episodeLabels(v) != want || sub(v, "series") == nil {
			t.Errorf("%q: episodes %s, want %s (series %v)", name, episodeLabels(v), want, sub(v, "series")["title"])
		}
	}
}

// A release may name a season by its own name.
func TestParseSeasonGivenByItsName(t *testing.T) {
	r := newParseRig(t)
	id := r.addTitle("show", "Long Anime", 2010, `{"tvdb":"5"}`, map[int][]int{1: {1, 2, 3}, 2: {1, 2, 3}})
	r.exec(`UPDATE parts SET name = 'Rising' WHERE title_id = ? AND number = 2`, id)
	_, v := r.parse("sonarr", "[Grp] Long Anime Rising - 03 [1080p]")
	if s := sub(v, "series"); s["id"] != float64(id) || episodeLabels(v) != "[2x3]" {
		t.Errorf("series %v, episodes %s", s["title"], episodeLabels(v))
	}
	// A film of that name is not the season.
	if _, v := r.parse("sonarr", "Long Anime Rising 2012 1080p BluRay x264-GRP"); sub(v, "series") != nil {
		t.Errorf("a film answered as a season: %v %s", sub(v, "series")["title"], episodeLabels(v))
	}
}

// Only a show's last episode ends it: an ended show's first season does not.
func TestParseFinaleIsToldByTheWholeShow(t *testing.T) {
	r := newParseRig(t)
	id := r.addTitle("show", "Short Show", 2010, `{"tvdb":"5"}`, map[int][]int{1: {1, 2}, 2: {1}})
	r.exec(`UPDATE titles SET status = 'ended' WHERE id = ?`, id)
	for name, want := range map[string]any{"Short Show S01E01 1080p-GRP": nil, "Short Show S01E02 1080p-GRP": "season", "Short Show S02E01 1080p-GRP": "series"} {
		_, v := r.parse("sonarr", name)
		l := v["episodes"].([]any)
		if len(l) != 1 || l[0].(map[string]any)["finaleType"] != want {
			t.Errorf("%q: %v, want finaleType %v", name, l, want)
		}
	}
}

func TestParseLanguagesAndRevision(t *testing.T) {
	r := newParseRig(t)
	for _, c := range []struct {
		side, name, info, lang string
		version                float64
		repack                 bool
	}{
		{"sonarr", "Modern Family S11E13 GERMAN 1080p WEB-DL-GRP", "parsedEpisodeInfo", "German", 1, false},
		{"sonarr", "Modern Family S11E13 PROPER 1080p WEB-DL-GRP", "parsedEpisodeInfo", "Unknown", 2, false},
		{"radarr", "The Fast and the Furious Tokyo Drift 2006 FRENCH REPACK 1080p WEB-DL-GRP", "parsedMovieInfo", "French", 2, true},
	} {
		_, v := r.parse(c.side, c.name)
		info := sub(v, c.info)
		for where, l := range map[string]any{"top": v["languages"], "info": info["languages"]} {
			if ls, _ := l.([]any); len(ls) != 1 || ls[0].(map[string]any)["name"] != c.lang {
				t.Errorf("%q %s: languages %v, want %s", c.name, where, l, c.lang)
			}
		}
		if rev := sub(sub(info, "quality"), "revision"); rev["version"] != c.version || rev["isRepack"] != c.repack {
			t.Errorf("%q: revision %v", c.name, rev)
		}
	}
}

// Of two shows with one name, the one that has the episode is meant. When
// both or neither have it, only a year or an id tells; no show is guessed.
func TestParseSharedNameGoesToTheShowWithTheEpisode(t *testing.T) {
	r := newParseRig(t)
	uk := r.addTitle("show", "The Office", 2001, `{"tvdb":"78107"}`, map[int][]int{1: {1}})
	us := r.addTitle("show", "The Office", 2005, `{"tvdb":"73244"}`, map[int][]int{1: {1}, 7: {13}})
	for name, want := range map[string]any{
		"The.Office.S01E01.1080p.WEB-DL-GRP": nil, "The.Office.2001.S01E01.1080p.WEB-DL-GRP": float64(uk), "The.Office.S07E13.1080p.WEB-DL-GRP": float64(us),
		"The.Office.S07.1080p.WEB-DL-GRP": float64(us), "The.Office.S20E01.1080p.WEB-DL-GRP": nil,
		"The Office {tvdb-73244} S01E01 1080p WEB-DL-GRP": float64(us),
		"Another Name - 12 {tvdb-73244} [1080p]":          float64(us),
		"The Office {tvdb-999} S01E01 1080p WEB-DL-GRP":   nil,
	} {
		if _, v := r.parse("sonarr", name); sub(v, "series")["id"] != want {
			t.Errorf("%q: series %v, want %v", name, sub(v, "series")["id"], want)
		}
	}
}

// A batch answers the episodes the Library has, also when it lacks one.
func TestParseAnimeBatch(t *testing.T) {
	r := newParseRig(t)
	r.addTitle("show", "Long Anime", 2010, `{"tvdb":"5"}`, map[int][]int{1: {1, 2, 3}})
	for name, want := range map[string]string{"[Grp] Long Anime - 101-103 [1080p]": "[1x1 1x2 1x3]", "[Grp] Long Anime - 101-104 [1080p]": "[1x1 1x2 1x3]"} {
		if _, v := r.parse("sonarr", name); episodeLabels(v) != want {
			t.Errorf("%q: %s, want %s (%v)", name, episodeLabels(v), want, v["parsedEpisodeInfo"])
		}
	}
}

// A name that carries another film's id is that film, not one of the
// same name and year.
func TestParseIDInTheNameIsNeverContradicted(t *testing.T) {
	r := newParseRig(t)
	id := r.addTitle("movie", "Pinocchio", 2022, `{"tmdb":"532639"}`, nil)
	for name, want := range map[string]any{
		"Pinocchio.2022.1080p.WEB-DL-GRP": float64(id), "Pinocchio 2022 {tmdb-532639} 1080p WEB-DL-GRP": float64(id),
		"Pinocchio 2022 {tmdb-555604} 1080p WEB-DL-GRP": nil,
	} {
		if _, v := r.parse("radarr", name); sub(v, "movie")["id"] != want {
			t.Errorf("%q: movie %v, want %v", name, sub(v, "movie")["id"], want)
		}
	}
}

package arrapi

import (
	"encoding/json"
	"fmt"
	"net/url"
	"testing"
)

// parseRig is a Library with the shows and movies Qui and cross-seed ask
// about, under the ids their real entries carry.
type parseRig struct {
	*hookRig
	titles map[string]int64
}

func (h *hookRig) addTitle(kind, name string, year int, ids string, seasons map[int][]int) int64 {
	h.t.Helper()
	id := h.exec(`INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, year, source_ids, metadata_source, why_added, state, keep_up_to_date)
		VALUES (?, '{}', ?, '{}', ?, ?, ?, ?, ?, 'tmdb', 'import', 'active', 1)`, pinStamp, pinStamp, kind, name, name, year, ids)
	for season, eps := range seasons {
		part := h.exec(`INSERT INTO parts (created_at, created_by, updated_at, updated_by, title_id, kind, number, name, keep_up_to_date) VALUES (?, '{}', ?, '{}', ?, 'season', ?, ?, 1)`,
			pinStamp, pinStamp, id, season, fmt.Sprintf("Season %d", season))
		for _, e := range eps {
			h.exec(`INSERT INTO items (created_at, created_by, updated_at, updated_by, title_id, part_id, kind, numbers, name, air_date, keep_up_to_date)
				VALUES (?, '{}', ?, '{}', ?, ?, 'episode', ?, ?, '2020-02-13T02:00:00Z', 1)`, pinStamp, pinStamp, id, part, fmt.Sprintf(`{"season":%d,"episode":%d,"absolute":%d}`, season, e, 100+e), fmt.Sprintf("Episode %d", e))
		}
	}
	return id
}

func newParseRig(t *testing.T) *parseRig {
	h := newHookRig(t)
	r := &parseRig{hookRig: h, titles: map[string]int64{}}
	r.titles["family"] = h.addTitle("show", "Modern Family", 2009, `{"tmdb":"1421","tvdb":"95011","tvmaze":"80","imdb":"tt1442437"}`, map[int][]int{11: {12, 13}})
	r.titles["simpsons"] = h.addTitle("show", "The Simpsons", 1989, `{"tmdb":"456","tvdb":"71663","tvmaze":"83","imdb":"tt0096697"}`, map[int][]int{37: {1, 2, 3}, 38: {10}})
	r.titles["fairy"] = h.addTitle("show", "Fairy Tail", 2009, `{"tmdb":"46261","tvdb":"79895","imdb":"tt1528406"}`, map[int][]int{1: {25}})
	r.titles["drift"] = h.addTitle("movie", "The Fast and the Furious: Tokyo Drift", 2006, `{"tmdb":"9615","imdb":"tt0463985"}`, nil)
	return r
}

func (r *parseRig) parse(side, name string) (int, map[string]any) {
	r.t.Helper()
	code, body := r.do(side, "GET", "parse?title="+url.QueryEscape(name), "")
	var v map[string]any
	if body != "" {
		if err := json.Unmarshal([]byte(body), &v); err != nil {
			r.t.Fatalf("%s %q: %v: %s", side, name, err, body)
		}
	}
	return code, v
}

func sub(m map[string]any, k string) map[string]any {
	v, _ := m[k].(map[string]any)
	return v
}

// Qui and cross-seed turn a torrent name into ids with Sonarr's and
// Radarr's /parse. The old apps answer a Library title with the ids of its
// series or movie; here it was a 404 (checked against live Sonarr 4 and
// Radarr 5 answers).
func TestParseSonarrNamesTheLibraryShow(t *testing.T) {
	r := newParseRig(t)
	for _, c := range []struct {
		name         string
		show         string
		season       float64
		eps          []float64
		full         bool
		wantEpisodes int
	}{
		{"Modern Family S11E13 Paris 1080p HEVC x265-MeGusta", "family", 11, []float64{13}, false, 1},
		{"The.Simpsons.S38E10.Don't.Marge.with.Texas.1080p.DSNP.WEB-DL.DD+5.1.H.264-playWEB.mkv", "simpsons", 38, []float64{10}, false, 1},
		{"The Simpsons S37 REPACK 1080p DSNP WEB-DL DDP5 1 H 264 DUAL-SiGLA", "simpsons", 37, []float64{}, true, 3},
	} {
		code, v := r.parse("sonarr", c.name)
		if code != 200 {
			t.Fatalf("%q: %d", c.name, code)
		}
		s := sub(v, "series")
		if s == nil || s["id"] != float64(r.titles[c.show]) {
			t.Fatalf("%q: series = %v", c.name, s)
		}
		if s["tvdbId"] == float64(0) || s["tmdbId"] == float64(0) || s["tvMazeId"] == float64(0) || s["imdbId"] == "" {
			t.Fatalf("%q: ids missing: %v", c.name, s)
		}
		p := sub(v, "parsedEpisodeInfo")
		if p["seasonNumber"] != c.season || fmt.Sprint(p["episodeNumbers"]) != fmt.Sprint(c.eps) || p["fullSeason"] != c.full || p["releaseTitle"] == "" {
			t.Fatalf("%q: parsedEpisodeInfo = %v", c.name, p)
		}
		if got := len(v["episodes"].([]any)); got != c.wantEpisodes {
			t.Fatalf("%q: %d episodes, want %d", c.name, got, c.wantEpisodes)
		}
	}
	// A season pack, REPACK and the group, as Sonarr reads them.
	_, v := r.parse("sonarr", "The Simpsons S37 REPACK 1080p DSNP WEB-DL DDP5 1 H 264 DUAL-SiGLA")
	p := sub(v, "parsedEpisodeInfo")
	if p["releaseType"] != "seasonPack" || p["releaseGroup"] != "SiGLA" || sub(sub(p, "quality"), "revision")["isRepack"] != true {
		t.Fatalf("pack: %v", p)
	}
}

// An anime release numbered by running number finds its show.
func TestParseSonarrAnimeAbsoluteNumber(t *testing.T) {
	r := newParseRig(t)
	_, v := r.parse("sonarr", "[Placebo] Fairy Tail - 125 (BD 1920x1080 AVC FLAC PGS) [29513A0F]")
	p := sub(v, "parsedEpisodeInfo")
	if p["isAbsoluteNumbering"] != true || fmt.Sprint(p["absoluteEpisodeNumbers"]) != "[125]" || p["releaseGroup"] != "Placebo" {
		t.Fatalf("parsedEpisodeInfo = %v", p)
	}
	if s := sub(v, "series"); s["id"] != float64(r.titles["fairy"]) || s["tvdbId"] != float64(79895) {
		t.Fatalf("series = %v", s)
	}
	if got := len(v["episodes"].([]any)); got != 1 {
		t.Fatalf("%d episodes by running number", got)
	}
}

// A name the Library does not have is still answered 200, with what the
// name says and no series, like the old apps; an empty title is a 204.
func TestParseSonarrUnknownNames(t *testing.T) {
	r := newParseRig(t)
	code, v := r.parse("sonarr", "Big.Brother.Au.S17E33.REPACK.1080p.TEN.WEB-DL.AAC2.0.H.264-WH.mkv")
	if code != 200 || v["series"] != nil || len(v["episodes"].([]any)) != 0 {
		t.Fatalf("unknown show: %d %v", code, v)
	}
	if p := sub(v, "parsedEpisodeInfo"); p["seriesTitle"] != "Big Brother Au" || p["seasonNumber"] != float64(17) || fmt.Sprint(p["episodeNumbers"]) != "[33]" {
		t.Fatalf("parsedEpisodeInfo = %v", p)
	}
	// A movie name is no episode: the old apps answer it with the title alone.
	code, v = r.parse("sonarr", "The.Fast.and.the.Furious.Tokyo.Drift.2006.1080p.MA.WEB-DL.DDP5.1.Atmos.H.264-FLUX.mkv")
	if code != 200 || v["series"] != nil || v["title"] == "" {
		t.Fatalf("movie name on the Sonarr side: %d %v", code, v)
	}
	if code, _ := r.parse("sonarr", ""); code != 204 {
		t.Fatalf("empty title: %d", code)
	}
}

// Radarr's answer carries the movie of the Library with its tmdb and imdb
// ids, the year and the group the name reads.
func TestParseRadarrNamesTheLibraryMovie(t *testing.T) {
	r := newParseRig(t)
	for _, name := range []string{
		"The.Fast.and.the.Furious.Tokyo.Drift.2006.1080p.MA.WEB-DL.DDP5.1.Atmos.H.264-FLUX.mkv",
		"The Fast and the Furious Tokyo Drift 2006 2160p MA WEB-DL DTS-HD MA 5 1 DV HDR H 265-XEBEC",
		// A year one off is how the old apps still tie a name to its movie.
		"The.Fast.and.the.Furious.Tokyo.Drift.2007.1080p.BluRay.x264-GRP",
	} {
		code, v := r.parse("radarr", name)
		m := sub(v, "movie")
		if code != 200 || m["id"] != float64(r.titles["drift"]) || m["tmdbId"] != float64(9615) || m["imdbId"] != "tt0463985" || m["year"] != float64(2006) {
			t.Fatalf("%q: %d movie = %v", name, code, m)
		}
	}
	_, v := r.parse("radarr", "The.Fast.and.the.Furious.Tokyo.Drift.2006.1080p.MA.WEB-DL.DDP5.1.Atmos.H.264-FLUX.mkv")
	p := sub(v, "parsedMovieInfo")
	if p["year"] != float64(2006) || p["releaseGroup"] != "FLUX" || p["releaseTitle"] != "The.Fast.and.the.Furious.Tokyo.Drift.2006.1080p.MA.WEB-DL.DDP5.1.Atmos.H.264-FLUX" {
		t.Fatalf("parsedMovieInfo = %v", p)
	}
	// An id in the name finds the movie whatever the title says.
	_, v = r.parse("radarr", "Tokyo.Drift.Remastered.{imdb-tt0463985}.1080p.WEB-DL-GRP")
	if m := sub(v, "movie"); m["id"] != float64(r.titles["drift"]) {
		t.Fatalf("by imdb id: %v", v)
	}
}

// Another year, another film: the movie is not named, but the name is
// still read (the old apps answer a parsedMovieInfo with no movie).
func TestParseRadarrUnknownAndEpisodeNames(t *testing.T) {
	r := newParseRig(t)
	code, v := r.parse("radarr", "The.Fast.and.the.Furious.Tokyo.Drift.2019.1080p.WEB-DL.x264-GRP")
	if code != 200 || v["movie"] != nil || sub(v, "parsedMovieInfo")["year"] != float64(2019) {
		t.Fatalf("other year: %d %v", code, v)
	}
	code, v = r.parse("radarr", "Zzyzx Qwerty 2031 1080p BluRay x264-NOPE")
	if code != 200 || v["movie"] != nil {
		t.Fatalf("unknown movie: %d %v", code, v)
	}
	// An episode name is no movie: title and score only.
	code, v = r.parse("radarr", "Modern Family S11E13 Paris 1080p HEVC x265-MeGusta")
	if code != 200 || v["movie"] != nil || v["parsedMovieInfo"] != nil || v["title"] == "" {
		t.Fatalf("episode name on the Radarr side: %d %v", code, v)
	}
	if code, _ := r.parse("radarr", ""); code != 204 {
		t.Fatalf("empty title: %d", code)
	}
}

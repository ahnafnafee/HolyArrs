package arrapi

import "testing"

// Found by asking live Sonarr 4 and Radarr 5 and this app for the same
// real names: a Library can hold several shows of one name; a release named
// "X AKA Y 1999" is X; a name with no source is read as HDTV; and a bracket
// hash is the release hash.
func newOnePieceRig(t *testing.T) *parseRig {
	h := newHookRig(t)
	r := &parseRig{hookRig: h, titles: map[string]int64{}}
	r.titles["old"] = h.addTitle("show", "One Piece", 1999, `{"tmdb":"37854","tvdb":"81797","tvmaze":"1505","imdb":"tt0388629"}`, map[int][]int{23: {3}})
	r.titles["live"] = h.addTitle("show", "ONE PIECE", 2023, `{"tmdb":"111110","tvdb":"392276","imdb":"tt11737520"}`, map[int][]int{2: {1}})
	return r
}

func TestParseSeveralShowsOfOneName(t *testing.T) {
	r := newOnePieceRig(t)
	for _, c := range []struct {
		name string
		tvdb float64
	}{
		{"One.Piece.S23E03.1080p.WEB.H264-ANOZU", 81797},
		{"One Piece AKA One Piece: Wan pîsu 1999 S18 REPACK3 1080p CR WEB-DL Dual-Audio DD+ 2.0 H.264-VARYG", 81797},
		{"One Piece 2023 S02E01 1080p NF WEB-DL DDP5 1 H 264-GRP", 392276},
	} {
		code, v := r.parse("sonarr", c.name)
		s := sub(v, "series")
		if code != 200 || s == nil || s["tvdbId"] != c.tvdb {
			t.Errorf("%q: %d series=%v, want tvdb %v", c.name, code, s, c.tvdb)
		}
	}
	// A year that names no show of the name is still no match.
	if _, v := r.parse("sonarr", "One Piece 2031 S01E01 1080p WEB-DL-GRP"); sub(v, "series") != nil {
		t.Errorf("a year no show began in matched: %v", v["series"])
	}
}

func TestParseNameWithNoSourceIsHDTV(t *testing.T) {
	r := newParseRig(t)
	for name, want := range map[string]string{
		"Modern Family S11E13 Paris 1080p HEVC x265-MeGusta": "HDTV-1080p",
		"Modern Family S11E13 Paris 720p HEVC x265-MeGusta":  "HDTV-720p",
		"Modern Family S11E13 Paris 480p x264-GRP":           "SDTV",
	} {
		_, v := r.parse("sonarr", name)
		q := sub(sub(sub(v, "parsedEpisodeInfo"), "quality"), "quality")
		if q["name"] != want {
			t.Errorf("%q: quality %v, want %s", name, q["name"], want)
		}
	}
}

func TestParseReleaseHashIsTheBracketHash(t *testing.T) {
	r := newOnePieceRig(t)
	_, v := r.parse("sonarr", "[HatSubs] One Piece 999 (BD 1080p 10-bit Opus) v3 [EEE88720]")
	if got := sub(v, "parsedEpisodeInfo")["releaseHash"]; got != "EEE88720" {
		t.Errorf("releaseHash = %v", got)
	}
}

// Qui decodes the same few keys of every answer; a name that matches
// nothing still has them, as the old apps' empty answers do.
func TestParseUnknownNameKeepsTheShape(t *testing.T) {
	r := newParseRig(t)
	_, s := r.parse("sonarr", "Nothing Known Here S01E01 1080p WEB-DL DDP5 1 H 264-GRP")
	_, m := r.parse("radarr", "Nothing Known Here 2019 1080p WEB-DL DDP5 1 H 264-GRP")
	for side, v := range map[string]map[string]any{"sonarr": s, "radarr": m} {
		for _, k := range []string{"title", "languages", "customFormats", "customFormatScore"} {
			if _, ok := v[k]; !ok {
				t.Errorf("%s: no %q in %v", side, k, v)
			}
		}
		if v["series"] != nil || v["movie"] != nil {
			t.Errorf("%s: matched nothing known: %v", side, v)
		}
	}
	if _, ok := s["episodes"].([]any); !ok {
		t.Errorf("sonarr episodes = %v, want []", s["episodes"])
	}
	// A name of the other kind answers the same empty shape, not 404.
	_, o := r.parse("radarr", "Modern Family S11E13 Paris 1080p HEVC x265-MeGusta")
	if _, ok := o["languages"]; !ok || o["movie"] != nil {
		t.Errorf("a show name asked of radarr: %v", o)
	}
}

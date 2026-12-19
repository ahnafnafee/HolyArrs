package metadata

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

type extrasSink struct{ sent []string }

func (s *extrasSink) RoundTrip(r *http.Request) (*http.Response, error) {
	s.sent = append(s.sent, r.URL.Path)
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("{}")), Request: r}, nil
}

// Your own keys with the extras on: the server is asked for the extras and
// for nothing else; with them off, for nothing at all (#1325).
func TestOwnKeysExtrasReachOnlyTheExtras(t *testing.T) {
	extras := []string{"/metadata/v1/installations", "/metadata/v1/lists/service-top", "/metadata/v1/wikidata/title/movie/603", "/metadata/v1/wikidata/person/6384", "/metadata/v1/wikidata/award-winners", "/metadata/v1/anime/map", "/metadata/v1/music/charts", "/metadata/v1/music/charts/rising", "/metadata/v1/music/new", "/metadata/v1/lists/music-trending", "/metadata/v1/music/lists/shelves"}
	others := []string{"/metadata/v1/tmdb/3/movie/603", "/metadata/v1/img/a.jpg", "/metadata/v1/music/artist-data", "/metadata/v1/music/cover/x", "/metadata/v1/wikidata/artist/x", "/metadata/v1/ratings/movie/603", "/metadata/v1/art/movie/603", "/metadata/v1/trailers/movie/603", "/metadata/v1/control", "/metadata/v1/search"}
	m := NewModes(func(string) string { return "" })
	if err := m.Set(ModeOwn); err != nil {
		t.Fatal(err)
	}
	sink := &extrasSink{}
	g := &Gate{Next: sink, Modes: m}
	ask := func(path string) error {
		req, _ := http.NewRequest(http.MethodGet, "https://api.holyarrs.com"+path, nil)
		resp, err := g.RoundTrip(req)
		if err == nil {
			resp.Body.Close()
		}
		return err
	}
	for _, p := range append(slices.Clone(extras), others...) {
		if err := ask(p); !errors.Is(err, ErrSourceOff) {
			t.Fatalf("switch off, %s: %v", p, err)
		}
	}
	if err := m.SetExtras(ExtraIDs); err != nil {
		t.Fatal(err)
	}
	for _, p := range extras {
		if err := ask(p); err != nil {
			t.Fatalf("extra %s: %v", p, err)
		}
	}
	for _, p := range others {
		if err := ask(p); !errors.Is(err, ErrSourceOff) {
			t.Fatalf("not an extra, %s: %v", p, err)
		}
	}
	if !slices.Equal(sink.sent, extras) {
		t.Fatalf("sent %v", sink.sent)
	}
	// Off stays off whatever the switch says.
	_ = m.Set(ModeOff)
	if err := ask("/metadata/v1/anime/map"); !errors.Is(err, ErrSourceOff) {
		t.Fatalf("off: %v", err)
	}
}

func TestOwnKeysExtrasSources(t *testing.T) {
	none := func(string) bool { return false }
	for _, id := range []string{"streaming", "wiki", "anime", "charts"} {
		if SourceOn(id, ModeOwn, none) || !SourceOn(id, ModeOwn, none, id) || SourceOn(id, ModeOff, none, id) {
			t.Fatalf("%s", id)
		}
		// Each tick box turns on its own row only.
		for _, other := range ExtraIDs {
			if other != id && SourceOn(other, ModeOwn, none, id) {
				t.Fatalf("%s turned on %s", id, other)
			}
		}
	}
	if slices.Contains(ModeHosts(ModeOwn, none), "api.holyarrs.com") || !slices.Contains(ModeHosts(ModeOwn, none, "wiki"), "api.holyarrs.com") {
		t.Fatal("hosts")
	}
}

func TestOwnKeysExtrasDockerSetting(t *testing.T) {
	for raw, want := range map[string]string{"own+extras": "streaming,charts,wiki,anime", "Own Keys + Extras": "streaming,charts,wiki,anime",
		"own+streaming+wiki": "streaming,wiki", "own + Anime": "anime", "own": "", "full": ""} {
		m := NewModes(func(k string) string {
			if k == EnvMode {
				return raw
			}
			return ""
		})
		if m.BadValue() != "" || !m.Locked() || strings.Join(m.ActiveExtras(), ",") != want {
			t.Fatalf("%q: bad %q extras %v", raw, m.BadValue(), m.ActiveExtras())
		}
		if err := m.SetExtras([]string{"wiki"}); !errors.Is(err, ErrModeLocked) {
			t.Fatalf("%q: locked: %v", raw, err)
		}
	}
	// An unknown part is like any unknown value: lookups off, Health names it.
	m := NewModes(func(k string) string {
		if k == EnvMode {
			return "own+wikki"
		}
		return ""
	})
	if m.BadValue() != "own+wikki" || m.Current() != ModeOff || m.Extras() {
		t.Fatalf("unknown part: %q %q", m.BadValue(), m.Current())
	}
}

// Each tick box opens only its own paths (plus the sign-up).
func TestOwnKeysEachExtraOpensItsOwnPaths(t *testing.T) {
	paths := map[string]string{"streaming": "/metadata/v1/lists/service-top", "charts": "/metadata/v1/music/charts/rising", "wiki": "/metadata/v1/wikidata/title/movie/603", "anime": "/metadata/v1/anime/map"}
	for _, id := range ExtraIDs {
		m := NewModes(func(string) string { return "" })
		_ = m.Set(ModeOwn)
		_ = m.SetExtras([]string{id})
		g := &Gate{Next: &extrasSink{}, Modes: m}
		for other, p := range paths {
			req, _ := http.NewRequest(http.MethodGet, "https://api.holyarrs.com"+p, nil)
			resp, err := g.RoundTrip(req)
			if err == nil {
				resp.Body.Close()
			}
			if (other == id) != (err == nil) {
				t.Fatalf("%s on, %s: %v", id, p, err)
			}
		}
		req, _ := http.NewRequest(http.MethodGet, "https://api.holyarrs.com/metadata/v1/installations", nil)
		if _, err := g.RoundTrip(req); err != nil {
			t.Fatalf("%s on, sign-up: %v", id, err)
		}
	}
}

// "on" from the single switch of older versions means all four.
func TestOwnKeysExtrasUpgradeAndAPI(t *testing.T) {
	h, srv := modeRig(t, nil)
	ctx := context.Background()
	if err := h.Store.Write(ctx, func(tx *sql.Tx) error {
		return database.PutSetting(tx, ModeGroup, ExtrasKey, "on", database.System, time.Now())
	}); err != nil {
		t.Fatal(err)
	}
	m := NewModes(func(string) string { return "" })
	m.LoadMode(ctx, h.Store.Read())
	if !slices.Equal(m.ExtraList(), ExtraIDs) {
		t.Fatalf("upgrade: %v", m.ExtraList())
	}
	list := func(a map[string]any) string {
		var out []string
		for _, v := range a["extras"].([]any) {
			out = append(out, v.(string))
		}
		return strings.Join(out, ",")
	}
	st, a := modeCall(t, srv, "PUT", "/api/v1/settings/metadata", `{"mode":"own","extras":["wiki","streaming"]}`)
	if st != 200 || list(a) != "streaming,wiki" || !h.Modes.ExtraOn("wiki") || h.Modes.ExtraOn("anime") {
		t.Fatalf("list: %d %v", st, a)
	}
	again := NewModes(func(string) string { return "" })
	again.LoadMode(ctx, h.Store.Read())
	if strings.Join(again.ActiveExtras(), ",") != "streaming,wiki" {
		t.Fatalf("after a restart: %v", again.ActiveExtras())
	}
	if _, a = modeCall(t, srv, "PUT", "/api/v1/settings/metadata", `{"extras":true}`); list(a) != "streaming,charts,wiki,anime" {
		t.Fatalf("true: %v", a)
	}
	if _, a = modeCall(t, srv, "PUT", "/api/v1/settings/metadata", `{"extras":false}`); list(a) != "" || h.Modes.Extras() {
		t.Fatalf("false: %v", a)
	}
	if st, _ := modeCall(t, srv, "PUT", "/api/v1/settings/metadata", `{"extras":["weather"]}`); st != 400 {
		t.Fatalf("unknown extra: %d", st)
	}
	if _, a = modeCall(t, srv, "PUT", "/api/v1/settings/metadata", `{"mode":"own+anime"}`); list(a) != "anime" {
		t.Fatalf("own+anime: %v", a)
	}
}

// The real calls, through the Service and the Gate: with the extras on,
// Top 10s, Wikipedia facts and anime maps answer; TMDB, search and pictures
// are never sent; "Count this install" off still rides along (#1325).
func TestOwnKeysExtrasThroughTheService(t *testing.T) {
	var got []string
	var countOff []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.URL.Path)
		countOff = append(countOff, r.Header.Get(CountryCountHeader))
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/metadata/v1/lists/service-top":
			_, _ = io.WriteString(w, `{"region":"US","services":[{"service":"netflix","name":"Netflix","source":"streaming-availability","items":[{"rank":1,"tmdb_id":603,"kind":"movie","title":"The Matrix"}]}]}`)
		case strings.HasPrefix(r.URL.Path, "/metadata/v1/wikidata/title/"):
			_, _ = io.WriteString(w, `{"qid":"Q83495","tallies":[{"family":"oscar","wins":4,"nominations":4}],"awards":[]}`)
		case r.URL.Path == "/metadata/v1/anime/map":
			_, _ = io.WriteString(w, `{"entries":[{"tmdb":1429,"anilist":16498}],"titles":[]}`)
		default:
			http.Error(w, "no", http.StatusNotFound)
		}
	}))
	defer srv.Close()
	m := NewModes(func(string) string { return "" })
	_ = m.Set(ModeOwn)
	g := &Gate{Next: srv.Client().Transport, Modes: m}
	g.SetCountryCount(false)
	s, err := NewService(ServiceOptions{URL: srv.URL, HTTP: &http.Client{Transport: g}, AllowLocal: true,
		Access: func(context.Context) (string, error) { return "fixture-installation", nil }})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := s.ServiceTop(ctx, "US"); !SourceOff(err) {
		t.Fatalf("switch off: %v", err)
	}
	_ = m.SetExtras(ExtraIDs)
	top, err := s.ServiceTop(ctx, "US")
	if err != nil || len(top.Services) != 1 || top.Services[0].Items[0].TMDBID != 603 {
		t.Fatalf("top 10: %+v %v", top, err)
	}
	if w, err := s.WikiTitle(ctx, "movie", "603"); err != nil || w.QID != "Q83495" {
		t.Fatalf("wiki: %+v %v", w, err)
	}
	if a, err := s.AnimeMap(ctx, "tmdb_tv", "1429"); err != nil || len(a.Entries) != 1 {
		t.Fatalf("anime: %+v %v", a, err)
	}
	_, _ = s.search(ctx, "tmdb", "movie", "matrix", 1, 10) // must not be sent (checked below)
	_, _ = s.Control(ctx)
	if !slices.Equal(got, []string{"/metadata/v1/lists/service-top", "/metadata/v1/wikidata/title/movie/603", "/metadata/v1/anime/map"}) {
		t.Fatalf("sent %v", got)
	}
	for _, h := range countOff {
		if h != "off" {
			t.Fatalf("count header %q", h)
		}
	}
}

func TestOwnKeysExtrasNoClimbing(t *testing.T) {
	m := NewModes(func(string) string { return "" })
	_ = m.Set(ModeOwn)
	_ = m.SetExtras(ExtraIDs)
	g := &Gate{Next: &extrasSink{}, Modes: m}
	for _, u := range []string{"/metadata/v1/anime/map/../tmdb/3/movie/1", "/metadata/v1/wikidata/title/..%2f..%2ftmdb", "/metadata/v1/lists/service-top/../../metadata/v1/search"} {
		req, _ := http.NewRequest(http.MethodGet, "https://api.holyarrs.com"+u, nil)
		if _, err := g.RoundTrip(req); !SourceOff(err) {
			t.Fatalf("%s: %v", u, err)
		}
	}
}

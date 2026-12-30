package metadata

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func hostedTVDBServer(t *testing.T, h http.HandlerFunc) HostedTVDB {
	t.Helper()
	hs := httptest.NewServer(h)
	t.Cleanup(hs.Close)
	s, err := NewService(ServiceOptions{URL: hs.URL, HTTP: hs.Client(), AllowLocal: true,
		Access: func(context.Context) (string, error) { return "tok", nil }})
	if err != nil {
		t.Fatal(err)
	}
	return HostedTVDB{Service: s}
}

func TestHostedTVDBShow(t *testing.T) {
	p := hostedTVDBServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("no credential on %s", r.URL.Path)
		}
		switch r.URL.Path {
		case "/metadata/v1/shows/tvdb/121361":
			_, _ = w.Write([]byte(`{"tvdb_id":121361,"name":"Juego de Tronos","name_en":"Game of Thrones","aliases":["GoT","Mira gratis en : vercineo.net",""],"year":"2011","status":"Ended","imdb_id":"tt0944947","tmdb_id":1399,"attribution":"x"}`))
		case "/metadata/v1/shows/tvdb/121361/episodes":
			_, _ = w.Write([]byte(`{"episodes":[{"tvdb_id":2,"season":1,"episode":2,"absolute":2,"air_date":"2011-04-24","name":"The Kingsroad"},{"tvdb_id":1,"season":1,"episode":1,"absolute":1,"air_date":"2011-04-17","name":"Winter Is Coming"},{"tvdb_id":9,"season":0,"episode":1,"absolute":5,"name":"Making of"},{"tvdb_id":3,"season":1,"episode":1,"name":"Repeat"},{"tvdb_id":0,"season":1,"episode":9,"name":"No id"}]}`))
		default:
			http.NotFound(w, r)
		}
	})
	sh, err := p.Show(context.Background(), "tvdb:121361")
	if err != nil {
		t.Fatal(err)
	}
	if sh.Source != "tvdb" || sh.Name != "Game of Thrones" || sh.Year != 2011 || sh.Status != "ended" || sh.IDs["imdb"] != "tt0944947" || sh.IDs["tmdb"] != "1399" {
		t.Errorf("show %+v", sh)
	}
	if len(sh.OtherNames) != 2 || sh.OtherNames[0] != "Juego de Tronos" || sh.OtherNames[1] != "GoT" {
		t.Errorf("other names %q (the advert alias must be dropped)", sh.OtherNames)
	}
	if len(sh.Episodes) != 3 || sh.Episodes[1].Name != "Winter Is Coming" || sh.Episodes[1].AirDay != "2011-04-17" || sh.Episodes[0].Absolute != 0 {
		t.Errorf("episodes %+v", sh.Episodes)
	}
}

func TestHostedTVDBErrors(t *testing.T) {
	code, body := 0, ""
	p := hostedTVDBServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	})
	for _, c := range []struct {
		code int
		body string
		want error
	}{
		{404, `{"error":{"code":"source_disabled"}}`, errTVDBServerOff},
		{404, `{"error":{"code":"not_found"}}`, ErrShowNotFound},
		{202, `{}`, ErrServicePending},
		{400, ``, errTVDBServerOff},
		{500, ``, ErrServiceUnavailable},
		{200, `nope`, ErrServiceInvalid},
	} {
		code, body = c.code, c.body
		if _, err := p.Show(context.Background(), "tvdb:5"); !errors.Is(err, c.want) {
			t.Errorf("%d %s: got %v want %v", c.code, c.body, err, c.want)
		}
	}
	code = 200
	for _, b := range []string{
		`{"tvdb_id":6,"name":"Other show"}`,    // not the show asked for
		`{"tvdb_id":5,"name":"bad\u0007name"}`, // control character
		`{"tvdb_id":5,"name":""}`,              // no name
	} {
		body = b
		if _, err := p.Show(context.Background(), "tvdb:5"); !errors.Is(err, ErrServiceInvalid) {
			t.Errorf("%s: got %v want invalid", b, err)
		}
	}
	if _, err := p.Show(context.Background(), "tmdb:5"); !errors.Is(err, errTVDBServerOff) {
		t.Errorf("a TMDB id must go to TMDB, got %v", err)
	}
}

type fakeShows struct {
	sh  Show
	err error
}

func (f fakeShows) SearchShows(context.Context, string) ([]Show, error) { return []Show{f.sh}, f.err }
func (f fakeShows) Show(context.Context, string) (Show, error)          { return f.sh, f.err }

func TestTVDBOrTMDBOrder(t *testing.T) {
	own, hosted, tmdb := Show{Name: "own"}, Show{Name: "hosted"}, Show{Name: "tmdb"}
	noKey := fakeShows{err: ErrNoTVDBKey}
	off := fakeShows{err: errTVDBServerOff}
	for _, c := range []struct {
		name              string
		tvdb, host, tmdbP ShowProvider
		want              string
		err               error
	}{
		{"own key wins", fakeShows{sh: own}, fakeShows{sh: hosted}, fakeShows{sh: tmdb}, "own", nil},
		{"server without own key", noKey, fakeShows{sh: hosted}, fakeShows{sh: tmdb}, "hosted", nil},
		{"server off falls to TMDB", noKey, off, fakeShows{sh: tmdb}, "tmdb", nil},
		{"pending stays", noKey, fakeShows{err: ErrServicePending}, fakeShows{sh: tmdb}, "", ErrServicePending},
		{"nothing answers", noKey, off, fakeShows{err: ErrServiceUnavailable}, "", ErrNoTVDBKey},
	} {
		got, err := TVDBOrTMDB{TVDB: c.tvdb, Hosted: c.host, TMDB: c.tmdbP}.Show(context.Background(), "tvdb:1")
		if got.Name != c.want || c.err == nil && err != nil || c.err != nil && !errors.Is(err, c.err) {
			t.Errorf("%s: got %q %v", c.name, got.Name, err)
		}
	}
}

// A search result's seasons and status cost one request, through the source
// the app wires too.
func TestHostedTVDBSummaryIsOneRequest(t *testing.T) {
	var asked []string
	body := `{"tvdb_id":5,"status":"Ended","episodes":[{"tvdb_id":1,"season":1,"episode":1},{"tvdb_id":2,"season":1,"episode":2},{"tvdb_id":3,"season":0,"episode":1},{"tvdb_id":4,"season":-1}]}`
	p := hostedTVDBServer(t, func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		_, _ = w.Write([]byte(body))
	})
	sh, err := TVDBOrTMDB{TVDB: &TVDB{}, Hosted: p}.ShowSummary(context.Background(), "tvdb:5")
	if err != nil || sh.Status != "ended" || len(sh.Seasons) != 2 || sh.Seasons[0].Number != 1 || sh.Seasons[1].Number != 0 {
		t.Fatalf("%+v %v", sh, err)
	}
	if len(asked) != 1 || asked[0] != "/metadata/v1/shows/tvdb/5/episodes" {
		t.Fatalf("asked %v", asked)
	}
	body = `{"episodes":[]}`
	if sh, err = p.ShowSummary(context.Background(), "tvdb:5"); err != nil || sh.Status != "" || len(sh.Seasons) != 0 {
		t.Fatalf("no episodes: %+v %v", sh, err)
	}
	for _, id := range []string{"tmdb:5", "tvdb:0", "tvdb:x", "5"} {
		if _, err := p.ShowSummary(context.Background(), id); err == nil {
			t.Errorf("%s must not be asked", id)
		}
	}
	if len(asked) != 2 {
		t.Fatalf("asked %v", asked)
	}
}

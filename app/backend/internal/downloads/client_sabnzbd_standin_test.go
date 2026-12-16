package downloads

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"
)

// SAB-like apps such as Decypharr send the category list in other shapes.
// Each must be read, and one that cannot be read must not stop a send.
func TestSabCategoryListShapes(t *testing.T) {
	cases := []struct {
		name, body string
		want       bool
	}{
		{"sabnzbd", `{"categories":["*","tv","movies"]}`, true},
		{"objects in the field", `{"categories":[{"name":"tv"},{"name":"movies"}]}`, true},
		{"bare list of objects", `[{"name":"*"},{"name":"tv"}]`, true},
		{"bare list of names", `["tv","movies"]`, true},
		{"objects, missing", `[{"name":"movies"}]`, false},
		{"names, missing", `{"categories":["movies"]}`, false},
	}
	for _, c := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(c.body))
		}))
		ok, err := NewSabnzbd(srv.URL, "k", srv.Client()).HasCategory(context.Background(), "TV")
		srv.Close()
		if err != nil || ok != c.want {
			t.Errorf("%s: %v, %v; want %v", c.name, ok, err, c.want)
		}
	}
	// Anything else stays an error, as for SABnzbd itself: a 200 page from a
	// proxy must not pass as "the category is there".
	for _, body := range []string{`{"categories":"tv"}`, `{"queue":{}}`, `<html></html>`, `[1,2]`} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(body))
		}))
		ok, err := NewSabnzbd(srv.URL, "k", srv.Client()).HasCategory(context.Background(), "tv")
		srv.Close()
		if err == nil || ok {
			t.Errorf("%s: %v, %v; want an error", body, ok, err)
		}
	}
}

// A list of objects gives exactly their names, none left over from the
// first reading as plain names.
func TestSabCategoryObjectsGiveOnlyTheirNames(t *testing.T) {
	for body, want := range map[string][]string{
		`[{"name":"Fílmes"}]`:                    {"Fílmes"},
		`{"categories":[{"name":"tv"},{"x":1}]}`: {"tv"},
		`[{"name":null}]`:                        {},
	} {
		got, err := sabCategories([]byte(body))
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %q, %v; want %q", body, got, err, want)
		}
	}
}

// The category picker reads the same shapes.
func TestSabCategoryPickerReadsObjects(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"name":"*"},{"name":"tv"},{"name":""},{"name":"movies"}]`))
	}))
	defer srv.Close()
	cats, err := NewSabnzbd(srv.URL, "k", srv.Client()).ListCategories(context.Background())
	if err != nil || !reflect.DeepEqual(cats, []string{"tv", "movies"}) {
		t.Fatalf("%q, %v", cats, err)
	}
}

// A client without server_stats is not asked for it on every status read;
// it is asked again after a while, in case it gained it.
func TestSabServerStatsNotAskedAgainAfter404(t *testing.T) {
	asked := 0
	has := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("mode") {
		case "queue":
			_, _ = w.Write([]byte(`{"queue":{"paused":false,"kbpersec":"0"}}`))
		case "server_stats":
			asked++
			if !has {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write([]byte(`{"total":5,"month":4,"day":3,"servers":{}}`))
		}
	}))
	defer srv.Close()
	now := time.Now()
	s := NewSabnzbd(srv.URL, "k", srv.Client())
	s.now = func() time.Time { return now }
	for i := 0; i < 3; i++ {
		if _, err := s.Status(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.ServerStats(context.Background()); err == nil {
		t.Fatal("server stats from a client without them")
	}
	if asked != 1 {
		t.Fatalf("asked for server_stats %d times, want 1", asked)
	}
	has, now = true, now.Add(sabStatsRetry+time.Second)
	st, err := s.Status(context.Background())
	if err != nil || asked != 2 || st.AllTimeDown != 5 {
		t.Fatalf("after the wait: asked %d times, total %d, %v", asked, st.AllTimeDown, err)
	}
}

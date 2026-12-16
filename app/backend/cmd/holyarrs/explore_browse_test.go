package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/discover"
)

// route: GET /api/v1/explore/browse/section
// route: GET /api/v1/explore/browse/category
// Browse sections answer tile lists with unique backdrops, refuse unknown
// sections, and a category view lists its titles.
func TestSearchBrowseSectionsAndCategory(t *testing.T) {
	a, s, _ := exploreRig(t)
	srv := httptest.NewServer(a.Handler())
	defer srv.Close()
	get := func(path string, want int) map[string]any {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatalf("%s = %d, want %d", path, resp.StatusCode, want)
		}
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return out
	}
	br := get("/api/v1/explore/browse?type=shows", 200)
	if s, ok := br["sections"].([]any); !ok || len(s) != 7 {
		t.Fatalf("sections %v", br["sections"])
	}
	used := map[string]bool{}
	for _, sec := range []string{"genres", "moods", "eras"} {
		got := get("/api/v1/explore/browse/section?type=shows&section="+sec, 200)
		tiles, ok := got["tiles"].([]any)
		if !ok {
			t.Fatalf("%s tiles %v", sec, got)
		}
		for _, x := range tiles {
			b := x.(map[string]any)["backdrop"].(string)
			if b == "" || used[b] {
				t.Fatalf("backdrop %q empty or repeated", b)
			}
			used[b] = true
		}
	}
	get("/api/v1/explore/browse/section?type=shows&section=nope", 400)
	get("/api/v1/explore/browse/section?type=nope&section=moods", 400)
	c := get("/api/v1/explore/browse/category?type=movies&id=action", 200)
	if _, ok := c["items"].([]any); !ok || c["name"] != "Action" {
		t.Fatalf("category %v", c)
	}
	// Its cards carry the title's logo, as Explore's do (#1174). The first ask
	// queued the art filler, which may overwrite the seeded row until it is done.
	first := c["items"].([]any)[0].(map[string]any)
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		if err := s.Write(context.Background(), func(tx *sql.Tx) error {
			_, err := tx.Exec(`INSERT OR REPLACE INTO card_art (kind, tmdb_id, lang, art, logo, has_title, fetched_at) VALUES ('movie', ?, 'en', '', 'https://img/cat-logo.png', 0, ?)`, first["tmdb_id"], database.FormatTime(time.Now()))
			return err
		}); err != nil {
			t.Fatal(err)
		}
		again := get("/api/v1/explore/browse/category?type=movies&id=action", 200)
		got := again["items"].([]any)[0].(map[string]any)
		if got["card_logo"] == "https://img/cat-logo.png" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("category card %v has no logo", got)
		}
	}
	get("/api/v1/explore/browse/category?type=movies&id=limited", 404)
	get("/api/v1/explore/browse/category?type=movies&id=nope", 404)
}

// A section still building answers at once with building, never blocking.
func TestSearchBrowseSectionBuilding(t *testing.T) {
	a, _, _ := exploreRig(t)
	srv := httptest.NewServer(a.Handler())
	defer srv.Close()
	old := discover.BrowseWait
	discover.BrowseWait = 20 * time.Millisecond
	defer func() { discover.BrowseWait = old }()
	sh := a.disc.BrowseShare("shows", false, "")
	hold := make(chan struct{})
	sh.SetBusy("genres", hold)
	start := time.Now()
	resp, err := http.Get(srv.URL + "/api/v1/explore/browse/section?type=shows&section=moods")
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	if out["building"] != true || time.Since(start) > 5*time.Second {
		t.Fatalf("answer %v after %v", out, time.Since(start))
	}
	sh.SetBusy("genres", nil)
	close(hold)
	// Built in the background: asking again soon answers tiles.
	for i := 0; i < 100; i++ {
		resp, err = http.Get(srv.URL + "/api/v1/explore/browse/section?type=shows&section=moods")
		if err != nil {
			t.Fatal(err)
		}
		out = map[string]any{}
		_ = json.NewDecoder(resp.Body).Decode(&out)
		resp.Body.Close()
		if out["building"] == nil {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("still building: %v", out)
}

// route: GET /api/v1/search
// Plain-words search cards outside the Library carry the title's logo, as
// Explore's do (#1174).
func TestPlainSearchMoreCarriesCardLogos(t *testing.T) {
	a, s, _ := exploreRig(t)
	srv := httptest.NewServer(a.Handler())
	defer srv.Close()
	more := func() []map[string]any {
		resp, err := http.Get(srv.URL + "/api/v1/search?q=drama%20movies")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out struct {
			More []map[string]any `json:"more"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || len(out.More) == 0 {
			t.Fatalf("more %v, %v", out.More, err)
		}
		return out.More
	}
	id := more()[0]["tmdb_id"]
	// The first ask queued the art filler, which may overwrite the seeded row until it is done.
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		if err := s.Write(context.Background(), func(tx *sql.Tx) error {
			_, err := tx.Exec(`INSERT OR REPLACE INTO card_art (kind, tmdb_id, lang, art, logo, has_title, fetched_at) VALUES ('movie', ?, 'en', '', 'https://img/plain-logo.png', 0, ?)`, id, database.FormatTime(time.Now()))
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if got := more()[0]; got["card_logo"] == "https://img/plain-logo.png" {
			return
		} else if time.Now().After(deadline) {
			t.Fatalf("plain search card %v has no logo", got)
		}
	}
}

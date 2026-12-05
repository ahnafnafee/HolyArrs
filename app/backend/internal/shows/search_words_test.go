package shows

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

// Typed words reach the season and episode jobs of a list-only
// search, a search for other words is queued apart, and a search that picks
// by itself refuses them.
func TestSearchTypedWords(t *testing.T) {
	svc, s, _, _ := addShowService(t)
	ctx := context.Background()
	addShowFolder(t, s)
	id, _, err := svc.AddShow(ctx, "tmdb:100", ShowAddOptions{}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	var ti mediafiles.Title
	if err := mediafiles.LoadTitle(ctx, s.Read(), id, &ti); err != nil {
		t.Fatal(err)
	}
	var slotID int64
	if err := s.Read().QueryRow("SELECT s.id FROM slots s JOIN items i ON i.id = s.item_id WHERE i.title_id = ? ORDER BY s.id LIMIT 1", id).Scan(&slotID); err != nil {
		t.Fatal(err)
	}
	h := &SearchHandlers{Store: s, Queue: svc.Queue}
	no, yes, season := false, true, 1
	w := func(v string) *string { return &v }
	call := func(in sources.TitleSearchIn) int {
		rec := httptest.NewRecorder()
		h.Search(rec, httptest.NewRequest(http.MethodPost, "/", nil), ti, in)
		return rec.Code
	}
	count := func(kind, words string) int {
		var n int
		_ = s.Read().QueryRow("SELECT COUNT(*) FROM jobs WHERE kind = ? AND json_extract(params, '$.words') IS ?", kind, words).Scan(&n)
		return n
	}
	if c := call(sources.TitleSearchIn{Choose: &no, Season: &season, Words: w(" Shingeki  no Kyojin ")}); c != http.StatusAccepted {
		t.Fatalf("season: status %d", c)
	}
	if count("search_season", "Shingeki no Kyojin") != 1 {
		t.Fatal("season job without the cleaned words")
	}
	if c := call(sources.TitleSearchIn{Choose: &no, SlotID: &slotID, Words: w("Attack on Titan")}); c != http.StatusAccepted {
		t.Fatalf("episode: status %d", c)
	}
	if c := call(sources.TitleSearchIn{Choose: &no, SlotID: &slotID, Words: w("AoT Final")}); c != http.StatusAccepted {
		t.Fatalf("episode 2: status %d", c)
	}
	if count("search_slot", "Attack on Titan") != 1 || count("search_slot", "AoT Final") != 1 {
		t.Fatal("a search for other words was swallowed by the first")
	}
	for _, in := range []sources.TitleSearchIn{
		{Choose: &yes, SlotID: &slotID, Words: w("Attack on Titan")},
		{SlotID: &slotID, Words: w("Attack on Titan")},
		{Choose: &no, SlotID: &slotID, Words: w("ab")},
	} {
		if c := call(in); c != http.StatusBadRequest {
			t.Fatalf("%+v: want 400, got %d", in, c)
		}
	}
}

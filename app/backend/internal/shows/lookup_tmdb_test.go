package shows

import (
	"context"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

type fakeFinder struct{ ids map[string]string }

func (f fakeFinder) ShowTMDBMatch(_ context.Context, id string) (string, string, error) {
	if v, ok := f.ids[id]; ok {
		return v, "https://img/w1280/" + v + ".jpg", nil
	}
	return "", "", metadata.ErrShowNotFound
}

// TVMaze results get their tmdb id so search can offer Add and details.
func TestFillTMDBIDs(t *testing.T) {
	list := []metadata.Show{
		{Name: "A", IDs: map[string]string{"tvmaze": "1", "tvdb": "200"}},
		{Name: "B", IDs: map[string]string{"tvmaze": "2", "imdb": "tt9"}},
		{Name: "C", IDs: map[string]string{"tvmaze": "3"}},
		{Name: "D", IDs: map[string]string{"tvmaze": "4", "tmdb": "7", "tvdb": "999"}},
	}
	fillTMDBIDs(context.Background(), fakeFinder{ids: map[string]string{"tvdb:200": "100", "imdb:tt9": "101", "tvdb:999": "8"}}, list)
	want := []string{"100", "101", "", "7"}
	for i, w := range want {
		if got := list[i].IDs["tmdb"]; got != w {
			t.Errorf("%s: tmdb %q, want %q", list[i].Name, got, w)
		}
	}
	// The found show's wide picture comes along, so its search card is not a cut poster (#1174).
	wantBack := []string{"https://img/w1280/100.jpg", "https://img/w1280/101.jpg", "", ""}
	for i, w := range wantBack {
		if got := list[i].Backdrop; got != w {
			t.Errorf("%s: backdrop %q, want %q", list[i].Name, got, w)
		}
	}
}

// A wide picture the show already has is kept.
func TestFillTMDBIDsKeepsBackdrop(t *testing.T) {
	list := []metadata.Show{{IDs: map[string]string{"tvdb": "200"}, Backdrop: "own"}}
	fillTMDBIDs(context.Background(), fakeFinder{ids: map[string]string{"tvdb:200": "100"}}, list)
	if list[0].IDs["tmdb"] != "100" || list[0].Backdrop != "own" {
		t.Fatalf("got %v %q", list[0].IDs, list[0].Backdrop)
	}
}

// The TMDB show source the app wires (wrapped for anime numbers) still
// finds TMDB ids, or TVmaze and TVDB results lose their TMDB id and
// card art (#1174).
func TestWiredTMDBSourceFinds(t *testing.T) {
	src := (&metadata.Service{}).AnimeShows(&metadata.TMDB{})
	if _, ok := src.(tmdbFinder); !ok {
		t.Fatal("the wired TMDB show source does not find TMDB ids")
	}
}

func TestFillTMDBIDsNoFinder(t *testing.T) {
	list := []metadata.Show{{IDs: map[string]string{"tvdb": "1"}}}
	fillTMDBIDs(context.Background(), nil, list)
	if list[0].IDs["tmdb"] != "" {
		t.Fatal("no finder, no change")
	}
}

// A result that already has a TMDB id but no wide picture gets the picture
// only when the find names that same show; its own id is never replaced.
func TestFillTMDBIDsPictureOnlyForSameShow(t *testing.T) {
	list := []metadata.Show{
		{Name: "same", IDs: map[string]string{"tvdb": "200", "tmdb": "100"}},
		{Name: "other", IDs: map[string]string{"tvdb": "201", "tmdb": "55"}},
	}
	fillTMDBIDs(context.Background(), fakeFinder{ids: map[string]string{"tvdb:200": "100", "tvdb:201": "101"}}, list)
	if list[0].IDs["tmdb"] != "100" || list[0].Backdrop != "https://img/w1280/100.jpg" {
		t.Errorf("same: %v %q", list[0].IDs, list[0].Backdrop)
	}
	if list[1].IDs["tmdb"] != "55" || list[1].Backdrop != "" {
		t.Errorf("other: %v %q", list[1].IDs, list[1].Backdrop)
	}
}

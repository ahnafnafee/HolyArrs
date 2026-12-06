package sources

import (
	"context"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// askedFor lists the search texts a Source was sent.
func askedFor(ts *tvServer) []string {
	var out []string
	for _, q := range ts.queries {
		out = append(out, q.Get("q"))
	}
	return out
}

// A season with a name of its own is searched by that name too, and a pack
// named only with it ("Copper Valley Rising 01-03") is found, matched to the
// show and taken for the season's episodes.
func TestSearchSeasonByItsName(t *testing.T) {
	ts := &tvServer{answer: func(q url.Values) []string {
		if strings.Contains(q.Get("q"), "Rising") {
			return []string{"Copper.Valley.Rising.01-03.1080p.WEB-DL.H.264-QUILL"}
		}
		return nil
	}}
	f := seedShow(t, ts.start(t), nil)
	exec(t, f.fixture, "UPDATE parts SET name = 'Rising' WHERE id = ?", f.parts[1])
	var chosen []int64
	sr := &Searcher{Store: f.s, OnChosen: func(_ context.Context, slotID, _ int64) { chosen = append(chosen, slotID) }}
	if j := runKind(t, f.fixture, sr, jobs.KindSearchSeason, &domain.Subject{Type: "part", ID: f.parts[1]}, map[string]any{"version_id": f.verID, "bulk": true}); j.State != "done" {
		t.Fatalf("job %s %+v", j.State, j.Error)
	}
	if !slices.Contains(askedFor(ts), "Copper Valley Rising") {
		t.Errorf("asked for %q, want Copper Valley Rising among them", askedFor(ts))
	}
	rel := relByName(t, f.fixture, "Copper.Valley.Rising.01-03.1080p.WEB-DL.H.264-QUILL")
	if rel.State != "chosen" || len(rel.MatchedSlotIDs) != 3 {
		t.Errorf("release %s with slots %v, reasons %v", rel.State, rel.MatchedSlotIDs, reasonCodes(rel))
	}
}

// A season with only a number gets no extra search.
func TestSearchSeasonWithoutNameAsksOnce(t *testing.T) {
	ts := &tvServer{answer: func(url.Values) []string { return nil }}
	f := seedShow(t, ts.start(t), nil)
	sr := &Searcher{Store: f.s}
	runKind(t, f.fixture, sr, jobs.KindSearchSeason, &domain.Subject{Type: "part", ID: f.parts[1]}, map[string]any{"version_id": f.verID, "bulk": true})
	for _, q := range askedFor(ts) {
		if strings.Contains(q, "Season") {
			t.Errorf("asked for %q", q)
		}
	}
}

// An episode of a named season is searched by the season's name too.
func TestSearchEpisodeByItsSeasonName(t *testing.T) {
	ts := &tvServer{answer: func(url.Values) []string { return nil }}
	f := seedShow(t, ts.start(t), nil)
	exec(t, f.fixture, "UPDATE parts SET name = 'Rising' WHERE id = ?", f.parts[1])
	sr := &Searcher{Store: f.s}
	runKind(t, f.fixture, sr, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S01E02"]}, nil)
	if !slices.Contains(askedFor(ts), "Copper Valley Rising") {
		t.Errorf("asked for %q", askedFor(ts))
	}
}

// A show named by one short word is also asked for with its year, for the
// season and for one episode, and a release named with the year is taken
// (#1500: "You S01" found only other shows). A longer name gets no extra search.
func TestSearchShortNameWithYear(t *testing.T) {
	ts := &tvServer{answer: func(q url.Values) []string {
		if strings.Contains(q.Get("q"), "2018") {
			// Second, so its link differs from the first answer's.
			return []string{"Can.You.Hide.S01.1080p.WEB-DL.H.264-QUILL", "You.2018.S01.1080p.WEB-DL.H.264-QUILL"}
		}
		return []string{"Can.You.Hide.S01.1080p.WEB-DL.H.264-QUILL"}
	}}
	f := seedShow(t, ts.start(t), nil)
	exec(t, f.fixture, "UPDATE titles SET name = 'You', year = 2018 WHERE id = ?", f.titleID)
	sr := &Searcher{Store: f.s}
	if j := runKind(t, f.fixture, sr, jobs.KindSearchSeason, &domain.Subject{Type: "part", ID: f.parts[1]}, map[string]any{"version_id": f.verID, "bulk": true}); j.State != "done" {
		t.Fatalf("job %s %+v", j.State, j.Error)
	}
	if !slices.Contains(askedFor(ts), "You 2018") {
		t.Errorf("season: asked for %q, want You 2018 among them", askedFor(ts))
	}
	if rel := relByName(t, f.fixture, "You.2018.S01.1080p.WEB-DL.H.264-QUILL"); rel.State != "chosen" {
		t.Errorf("release %s, reasons %v", rel.State, reasonCodes(rel))
	}
	ts.queries = nil
	runKind(t, f.fixture, sr, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S02E01"]}, nil)
	if !slices.Contains(askedFor(ts), "You 2018") {
		t.Errorf("episode: asked for %q", askedFor(ts))
	}
	exec(t, f.fixture, "UPDATE titles SET name = 'Copper Valley' WHERE id = ?", f.titleID)
	ts.queries = nil
	runKind(t, f.fixture, sr, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S02E02"]}, nil)
	for _, q := range askedFor(ts) {
		if strings.Contains(q, "2018") {
			t.Errorf("long name asked %q", q)
		}
	}
}

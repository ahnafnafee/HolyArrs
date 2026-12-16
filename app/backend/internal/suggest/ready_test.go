package suggest

import "testing"

// A watched Library title seeds the member on top of its Library weight, and
// one they did not watch adds nothing.
func TestSeeds_WatchedAddsWeight(t *testing.T) {
	lib := []LibTitle{
		{TMDBID: "1", Kind: "movie", Name: "Seen", Added: day0, Watched: day0},
		{TMDBID: "2", Kind: "movie", Name: "Not seen", Added: day0},
	}
	w := map[string]float64{}
	for _, s := range Seeds(7, false, lib, nil, day0) {
		w[s.Key()] = s.Weight
	}
	if !near(w["movie:1"], 1.0+WatchWeight) || !near(w["movie:2"], 1.0) {
		t.Fatalf("weights %v", w)
	}
}

// The bump tips a close call toward a Library title the member has not
// watched, and never lifts a watched one or beats a clearly better match.
func TestRank_ReadyBump(t *testing.T) {
	s := Scorer{Now: day0, MaxPop: 100}
	mk := func(id string, ready bool, vote float64) Item {
		return Item{TMDBID: id, Kind: "movie", Name: id, Owned: true, Ready: ready, Vote: vote, Votes: 5000, Pop: 50, Genres: []string{}}
	}
	got := s.Rank(TypeBest, []Item{mk("a", false, 7.5), mk("b", true, 7.4), mk("c", true, 5.0)})
	if got[0].TMDBID != "b" || got[1].TMDBID != "a" || got[2].TMDBID != "c" {
		t.Fatalf("order %v %v %v", got[0].TMDBID, got[1].TMDBID, got[2].TMDBID)
	}
	// A weak title you have does not beat a strong one you do not.
	if got[2].TMDBID != "c" {
		t.Fatalf("weak match won: %v", got)
	}
}

// With watch history as a signal, the Ready to watch row holds the Library
// titles not watched; without it there is no row and nothing is marked ready.
func TestBuild_ReadyRow(t *testing.T) {
	ready := []Item{
		{TMDBID: "9001", Kind: "movie", Name: "On the shelf", Year: 2020, Genres: []string{"Drama"}, Owned: true},
		{TMDBID: "9002", Kind: "movie", Name: "Also there", Year: 2021, Genres: []string{"Drama"}, Owned: true},
		{TMDBID: "9003", Kind: "movie", Name: "Seen it", Year: 2019, Genres: []string{"Drama"}, Owned: true},
	}
	in := Input{Member: 7, Seeds: seedsN(5, 7), Owned: map[string]bool{"movie:9001": true, "movie:9002": true, "movie:9003": true}, Ready: ready[:2], Watching: true, Watched: map[string]bool{"movie:9003": true}}
	p, _ := build(t, in)
	var row *Row
	for i := range p.Rows {
		if p.Rows[i].Type == TypeReady {
			row = &p.Rows[i]
		}
	}
	if row == nil || len(row.Items) != 2 || row.Title != "Ready to watch" || !row.Items[0].Ready {
		t.Fatalf("ready row %+v", row)
	}
	in.Watching = false
	p, _ = build(t, in)
	for _, r := range p.Rows {
		if r.Type == TypeReady {
			t.Fatal("ready row without watch history")
		}
	}
}

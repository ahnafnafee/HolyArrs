package sources

import (
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func TestCleanSearchWords(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		in, want string
		ok       bool
	}{
		{"  Dune   Deuxieme  Partie ", "Dune Deuxieme Partie", true},
		{"ab", "ab", false},
		{"a b", "a b", false},
		{"!!! ??? ...", "!!! ??? ...", false},
		{"", "", false},
		{"   ", "", false},
		{"M*A*S*H", "M*A*S*H", true},
		{"Shingeki no Kyojin", "Shingeki no Kyojin", true},
		{"進撃の巨人", "進撃の巨人", true},
		{strings.Repeat("a", 120), strings.Repeat("a", 120), true},
		{strings.Repeat("a", 121), strings.Repeat("a", 121), false},
		{"Ab1", "Ab1", true},
		{"line\nbreak\ttab", "line break tab", true},
	} {
		got, ok := mediafiles.CleanSearchWords(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("CleanSearchWords(%q) = %q, %v; want %q, %v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestTitleSearchIn_AddWords(t *testing.T) {
	t.Parallel()
	f, tr := false, true
	s := func(v string) *string { return &v }
	for _, tc := range []struct {
		name    string
		in      TitleSearchIn
		wantKey string
		bad     bool
	}{
		{"none", TitleSearchIn{Choose: &f}, "", false},
		{"blank", TitleSearchIn{Choose: &f, Words: s("  ")}, "", false},
		{"list only", TitleSearchIn{Choose: &f, Words: s(" Dune  2 movie ")}, ":words:Dune 2 movie", false},
		{"auto pick refused", TitleSearchIn{Choose: &tr, Words: s("Dune 2")}, "", true},
		{"no choose refused", TitleSearchIn{Words: s("Dune 2")}, "", true},
		{"too short", TitleSearchIn{Choose: &f, Words: s("ab")}, "", true},
	} {
		p := map[string]any{}
		key, msg := tc.in.AddWords(p)
		if key != tc.wantKey || (msg != "") != tc.bad {
			t.Errorf("%s: key %q msg %q", tc.name, key, msg)
		}
		if _, has := p[wordsParam]; has != (tc.wantKey != "") {
			t.Errorf("%s: params %v", tc.name, p)
		}
	}
}

func TestPinWords(t *testing.T) {
	t.Parallel()
	q := Query{Title: "Dune: Part Two", Year: 2024, IMDb: "tt1", TMDb: 2, TVDB: 3, TVMaze: 4, TV: true, Season: 1, Episode: "2", Words: "S01E02",
		Aliases: []string{"Dune 2"}, other: nameAsk{n: 3}}
	pinWords(&q, "Dune Deuxieme Partie")
	if q.Title != "Dune Deuxieme Partie" || q.Year != 0 || q.IMDb != "" || q.TMDb+q.TVDB+q.TVMaze != 0 || q.Aliases != nil || q.other.n != 0 {
		t.Fatalf("not pinned: %+v", q)
	}
	if !q.TV || q.Season != 1 || q.Episode != "2" || q.Words != "S01E02" {
		t.Fatalf("lost the episode: %+v", q)
	}
	before := Query{Title: "x", IMDb: "tt1"}
	pinWords(&before, "")
	if before.Title != "x" || before.IMDb != "tt1" {
		t.Fatalf("empty words changed the query: %+v", before)
	}
}

// The whole hand search: the site is asked by exactly the typed words (no
// id), and the Releases found under them are judged as the movie's, not
// refused as another title. Without words the same site is asked by id.
func TestSearchSlot_TypedWords(t *testing.T) {
	site := &idSite{byWords: frenchReleases}
	srv := serve(t, site.handler)
	f := seed(t, srv.URL+"/api")
	j := runKind(t, f, &Searcher{Store: f.s}, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID},
		map[string]any{"by_hand": true, "choose": false, wordsParam: "Dune Deuxieme Partie"})
	if j.State != "done" {
		t.Fatalf("job %s %+v", j.State, j.Error)
	}
	if len(site.asks) == 0 {
		t.Fatal("site not asked")
	}
	for _, a := range site.asks {
		if a.Get("q") != "Dune Deuxieme Partie" || a.Get("imdbid") != "" || a.Get("tmdbid") != "" {
			t.Fatalf("want only the typed words, asked %v", site.asks)
		}
	}
	var matched int
	if err := f.s.Read().QueryRow(`SELECT count(*) FROM releases WHERE job_id = ? AND json_array_length(matched_slot_ids) > 0`, j.ID).Scan(&matched); err != nil {
		t.Fatal(err)
	}
	if matched != len(frenchReleases) {
		t.Fatalf("want all %d matched to the movie, got %d (result %v)", len(frenchReleases), matched, j.Result)
	}
	// The stored names are untouched: nothing is saved.
	var aliases string
	if err := f.s.Read().QueryRow(`SELECT aliases FROM titles WHERE id = ?`, titleOf(t, f)).Scan(&aliases); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(aliases, "Deuxieme") {
		t.Fatalf("typed words were saved: %s", aliases)
	}
}

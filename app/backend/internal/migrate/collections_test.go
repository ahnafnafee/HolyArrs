package migrate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
	"github.com/HolyArrs/holyarrs/app/backend/internal/movies"
)

const matrixKey = "collection:tmdb:2344"

var noExclusions = map[string]any{"/api/v3/exclusions": []any{}}

func liveCollections(answer any) map[string]any {
	return map[string]any{"/api/v3/exclusions": []any{}, "/api/v3/collection": answer}
}

func planKeys(p *Plan, group string) []string {
	var keys []string
	for _, it := range p.Group(group).Items {
		keys = append(keys, it.Key)
	}
	return keys
}

func movieIDsOf(it Item) []string {
	var ids []string
	for _, m := range it.Collection.Movies {
		ids = append(ids, m.TMDB)
	}
	return ids
}

// The collections Radarr monitors are read from both a live app and a backup,
// and each becomes one item of the plan.
func TestMonitoredCollectionsArePlanned(t *testing.T) {
	routes := liveCollections([]any{
		map[string]any{"id": 1, "tmdbId": 2344, "title": "The Matrix Collection", "monitored": true, "movies": []any{map[string]any{"tmdbId": 603, "title": "The Matrix"}}},
		map[string]any{"id": 2, "tmdbId": 10, "title": "Quiet Collection", "monitored": false},
	})
	routes["/api/v3/movie"] = []any{
		map[string]any{"id": 1, "tmdbId": 603, "title": "The Matrix", "path": "/movies/The Matrix (1999)", "collection": map[string]any{"title": "The Matrix Collection", "tmdbId": 2344, "images": []any{}}},
		map[string]any{"id": 2, "tmdbId": 605, "title": "Big", "path": "/movies/Big (2021)", "collection": "odd"},
		map[string]any{"id": 3, "tmdbId": 606, "title": "Alone", "path": "/movies/Alone (2022)", "collection": nil},
	}
	u, key := radarrAPIWith(t, routes)
	db := filepath.Join(t.TempDir(), "radarr.db")
	makeDB(t, db, append(radarrDB(),
		`CREATE TABLE Collections (Id INTEGER PRIMARY KEY, TmdbId INTEGER, QualityProfileId INTEGER, RootFolderPath TEXT, SearchOnAdd INTEGER, Title TEXT, Monitored INTEGER)`,
		`INSERT INTO Collections VALUES (1, 2344, 1, '/movies', 1, 'The Matrix Collection', 1), (2, 10, 1, '/movies', 1, 'Quiet Collection', 0)`,
		`ALTER TABLE MovieMetadata ADD COLUMN CollectionTmdbId INTEGER`, `UPDATE MovieMetadata SET CollectionTmdbId = 2344 WHERE Id IN (10, 11)`)...)
	for name, src := range map[string]Source{"live": api(Radarr, u, key), "backup": file(Radarr, db)} {
		s := read(t, src)
		if want := []Collection{{TMDB: 2344, Name: "The Matrix Collection"}}; !slices.Equal(s.Collections, want) {
			t.Fatalf("%s: collections %+v", name, s.Collections)
		}
		p := BuildPlan([]Input{{1, s}}, Choices{})
		if got := planKeys(p, GroupCollections); !slices.Equal(got, []string{matrixKey}) {
			t.Fatalf("%s: planned %v", name, got)
		}
		if it := item(t, p, GroupCollections, matrixKey); partOf(it) != "movies" || it.Collection.SourceID != "tmdb:2344" || !slices.Equal(movieIDsOf(it), []string{"603"}) || !strings.Contains(it.Detail, "Keep complete") {
			t.Fatalf("%s: item %+v", name, it)
		}
	}
	at := func(g string) int { return slices.Index(GroupOrder, g) }
	if at(GroupCollections) < at(GroupTitles) || at(GroupCollections) < at(GroupNeverAdd) {
		t.Fatal("collections must come after the titles and the Never-add list")
	}
}

// Each collection carries all its movies' details, so the whole answer can be
// far over the cap of an answer read in one piece.
func TestHugeCollectionListIsRead(t *testing.T) {
	var all []any
	for i := 1; i <= 60; i++ {
		all = append(all, map[string]any{"id": i, "tmdbId": i, "title": fmt.Sprintf("Set %d", i), "monitored": true,
			"movies": []any{map[string]any{"overview": strings.Repeat("x", 1000)}}})
	}
	u, key := radarrAPIWith(t, liveCollections(all))
	src := api(Radarr, u, key)
	src.Limits = Limits{MaxAnswer: 16 << 10}
	if s := read(t, src); len(s.Collections) != 60 || hasNote(s, "collections") {
		t.Fatalf("read %d, notes %v", len(s.Collections), s.Notes)
	}
}

// A Radarr without the route still imports; stopping the read stops it.
func TestCollectionListMissingOrStopped(t *testing.T) {
	u, key := radarrAPIWith(t, noExclusions)
	if s := read(t, api(Radarr, u, key)); len(s.Collections) != 0 || len(s.Titles) != 2 || !hasNote(s, "the app has no collections list; skipped") {
		t.Fatalf("collections %+v, notes %v", s.Collections, s.Notes)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	u, key = radarrAPIWith(t, liveCollections(func(*http.Request) any { cancel(); return "[" }))
	if _, err := Read(ctx, api(Radarr, u, key)); !errors.Is(err, context.Canceled) {
		t.Fatalf("stopped read: %v", err)
	}
}

// Keep complete must never add a movie the owner had excluded, so it stays
// off, with one line and its reason, unless every exclusion of every Radarr
// comes over, whichever Radarr is read first.
func TestCollectionsNeedTheExclusions(t *testing.T) {
	bad := Exclusion{IDs: map[string]string{"tmdb": "999"}, Name: "Bad Movie"}
	many := make([]Exclusion, MaxPlanOthers+1)
	for i := range many {
		many[i] = Exclusion{IDs: map[string]string{"tmdb": fmt.Sprint(i + 1)}, Name: "Bad"}
	}
	for name, tc := range map[string]struct {
		excl []Exclusion
		note string
		skip []string
		why  string // "" when it is planned
	}{
		"none":              {},
		"all come over":     {excl: []Exclusion{bad, bad}},
		"none, list left":   {skip: []string{GroupNeverAdd}},
		"list left out":     {excl: []Exclusion{bad}, skip: []string{GroupNeverAdd}, why: "you left the Never-add list out"},
		"not read":          {note: "the app has no exclusions list; skipped", why: "could not be read"},
		"not read, old":     {note: "exclusion lists are read from a backup only", why: "could not be read"},
		"not in the backup": {note: "the backup has no ImportExclusions table; skipped", why: "could not be read"},
		"one without an id": {excl: []Exclusion{bad, {Name: "No id"}}, why: "did not come over"},
		"over the cap":      {excl: many, why: "did not come over"},
	} {
		s := &Snapshot{Kind: Radarr, Exclusions: tc.excl, Collections: []Collection{{TMDB: 2344, Name: "Set"}, {TMDB: 7, Name: "Other"}}}
		if tc.note != "" {
			s.Notes = []string{tc.note}
		}
		plain := &Snapshot{Kind: Radarr, Address: "http://b", Collections: []Collection{{TMDB: 2344, Name: "Set"}}}
		for i, in := range [][]Input{{{1, s}}, {{1, s}, {2, plain}}, {{2, plain}, {1, s}}} {
			p := BuildPlan(in, Choices{Skip: tc.skip})
			var left []NotMoved
			for _, n := range p.NotMoved {
				if n.From == "radarr collections" {
					left = append(left, n)
				}
			}
			if planned := len(planKeys(p, GroupCollections)); tc.why == "" && (planned != 2 || len(left) != 0) || tc.why != "" && (planned != 0 || len(left) != 1) {
				t.Errorf("%s, order %d: planned %d, not moved %+v", name, i, planned, left)
			} else if tc.why != "" && (left[0].Group != GroupCollections || !strings.HasPrefix(left[0].What, "Movie collections (2): ") || !strings.Contains(left[0].What, "Other") ||
				!strings.Contains(left[0].Why, tc.why) || !strings.Contains(left[0].Why, whereNote)) {
				t.Errorf("%s, order %d: %+v", name, i, left[0])
			}
		}
	}
	for _, id := range []int64{0, -5} {
		p := BuildPlan([]Input{{1, &Snapshot{Kind: Radarr, Collections: []Collection{{TMDB: id, Name: "Set"}}}}}, Choices{})
		if n, ok := notMoved(p, "radarr collections[0]"); !ok || !strings.Contains(n.Why, "no TMDB id") || len(planKeys(p, GroupCollections)) != 0 {
			t.Errorf("id %d: %+v", id, n)
		}
	}
}

// Radarr answering its exclusions with anything but a list is not "none".
func TestExclusionsThatAreNoList(t *testing.T) {
	for name, tc := range map[string]struct {
		answer any
		unread bool
	}{
		"empty": {[]any{}, false}, "empty pages": {map[string]any{"totalRecords": 0, "records": []any{}}, false},
		"null": {"null", true}, "an object": {map[string]any{"message": "no"}, true}, "null records": {map[string]any{"records": nil}, true},
	} {
		u, key := radarrAPIWith(t, map[string]any{"/api/v3/exclusions": tc.answer})
		if s := read(t, api(Radarr, u, key)); exclusionsUnread(s) != tc.unread || len(s.Exclusions) != 0 {
			t.Errorf("%s: %+v, notes %v", name, s.Exclusions, s.Notes)
		}
	}
}

// A plan without collections keeps the hash it had before the group came, so
// an import queued across the update still runs.
func TestPlanHashWithoutCollections(t *testing.T) {
	without := func(p *Plan) *Plan {
		q := *p
		q.Groups = slices.DeleteFunc(slices.Clone(p.Groups), func(g Group) bool { return g.Name == GroupCollections })
		return &q
	}
	s := &Snapshot{Kind: Radarr, Titles: []Title{{Kind: "movie", Name: "The Matrix", IDs: map[string]string{"tmdb": "603"}, Path: "/movies/M"}}, Folders: []Folder{{Path: "/movies"}}}
	if p := BuildPlan([]Input{{1, s}}, Choices{}); PlanHash(p) != PlanHash(without(p)) {
		t.Error("an empty collections group changes the hash")
	}
	s.Collections = []Collection{{TMDB: 2344, Name: "Set"}}
	p := BuildPlan([]Input{{1, s}}, Choices{})
	if PlanHash(p) == PlanHash(without(p)) || PlanHash(p) == PlanHash(BuildPlan([]Input{{1, s}}, Choices{Skip: []string{GroupCollections}})) {
		t.Error("the hash does not cover the collections")
	}
}

// collectionSource is a details source that also lists one TMDB collection.
type collectionSource struct {
	*metadata.Static
	parts []metadata.DiscoverItem
}

func (s *collectionSource) ExploreList(context.Context, string, string, url.Values) ([]metadata.DiscoverItem, error) {
	return nil, nil
}
func (s *collectionSource) PersonCredits(context.Context, string) ([]metadata.DiscoverItem, error) {
	return nil, nil
}
func (s *collectionSource) GenreID(context.Context, string, string) (int64, error) { return 0, nil }
func (s *collectionSource) CollectionParts(context.Context, string) ([]metadata.DiscoverItem, error) {
	return s.parts, nil
}

// newCollectionLab is a move lab whose Radarr monitors The Matrix Collection:
// it has 603, excluded 999, and lacks 604 (out) and 605 (not out yet).
func newCollectionLab(t *testing.T, more ...Title) *moveLab {
	t.Helper()
	l := newMoveLabWith(t, func(radarr, _, _ *Snapshot) {
		radarr.Collections = []Collection{{TMDB: 2344, Name: "The Matrix Collection"}}
		radarr.Folders = append(radarr.Folders, Folder{Path: "/other"})
		radarr.Titles = append(radarr.Titles, more...)
		for i := range radarr.Titles {
			radarr.Titles[i].Collection = 2344
		}
	})
	src := &collectionSource{Static: &metadata.Static{}}
	for _, m := range []struct{ id, name, out string }{{"603", "The Matrix", "1999-03-31"}, {"604", "The Matrix Reloaded", "2003-05-15"},
		{"605", "The Matrix Later", "2999-01-01"}, {"999", "Bad Movie", "2004-01-01"}} {
		src.Movies = append(src.Movies, metadata.Movie{Name: m.name, Year: 1999, IDs: map[string]string{"tmdb": m.id}, CollectionKnown: true,
			Collection: &metadata.MovieCollection{ID: "2344", Name: "The Matrix Collection"}})
		src.parts = append(src.parts, metadata.DiscoverItem{TMDBID: m.id, Kind: "movie", Name: m.name, Released: m.out})
	}
	// 7002 is now 7222, as TMDB merged it.
	src.Movies = append(src.Movies, metadata.Movie{Name: "Merged", Year: 2010, IDs: map[string]string{"tmdb": "7222", "imdb": "tt7002"}, CollectionKnown: true,
		Collection: &metadata.MovieCollection{ID: "2344", Name: "The Matrix Collection"}})
	l.mv.Library.Metadata = src
	return l
}

func (l *moveLab) keptOn(t *testing.T) int {
	t.Helper()
	return l.count(t, "SELECT count(*) FROM movie_collections WHERE keep_complete = 1")
}

func (l *moveLab) setKeep(t *testing.T, on bool) {
	t.Helper()
	id := l.count(t, "SELECT id FROM movie_collections WHERE source_id = 'tmdb:2344'")
	if err := movies.SetKeepComplete(context.Background(), l.mv.Library, int64(id), on); err != nil {
		t.Fatal(err)
	}
}

// The import turns Keep complete on, once; the daily run then adds only the
// movie that is out, not here and not excluded; undo turns it off again.
func TestImportKeepsCollectionsComplete(t *testing.T) {
	ctx := context.Background()
	l := newCollectionLab(t)
	if l1 := lineOf(t, l.mv.Run(ctx, 0, l.plan(t), true, domain.System, nil), matrixKey); l1.Result != ResChange || l.count(t, "SELECT count(*) FROM movie_collections") != 0 {
		t.Fatalf("dry run %+v", l1)
	}
	first := l.move(t, Choices{Skip: []string{GroupCollections}})
	if got := lineOf(t, first.Report, matrixKey); got.Result != ResSkipped || l.keptOn(t) != 0 {
		t.Fatalf("group left out: %+v", got)
	}
	if n, err := l.mv.Library.CompleteSeries(ctx, domain.System); err != nil || n != 0 {
		t.Fatalf("off: added %d, %v", n, err)
	}
	second := l.move(t, Choices{})
	if got := lineOf(t, second.Report, matrixKey); got.Result != ResChanged || l.keptOn(t) != 1 || !hasNext(second.Report, "Keep complete is on for") || hasNext(first.Report, "Keep complete is on for") {
		t.Fatalf("import %+v", got)
	}
	third := l.move(t, Choices{})
	if got := lineOf(t, third.Report, matrixKey); got.Result != ResAlready || l.count(t, "SELECT count(*) FROM move_made WHERE key = ?", matrixKey) != 1 {
		t.Fatalf("again %+v", got)
	}
	if n, err := l.mv.Library.CompleteSeries(ctx, domain.System); err != nil || n != 1 {
		t.Fatalf("on: added %d, %v", n, err)
	}
	if n := l.count(t, "SELECT count(*) FROM titles WHERE json_extract(source_ids, '$.tmdb') = '604'"); n != 1 || l.count(t, "SELECT count(*) FROM titles") != 2 {
		t.Fatalf("604 is here %d times", n)
	}
	// Off by the owner's hand stays off.
	l.setKeep(t, false)
	l.move(t, Choices{})
	if l.keptOn(t) != 0 {
		t.Fatal("importing again turned it back on")
	}
	l.setKeep(t, true)
	if got := lineOf(t, l.undo(t, second.ID).Report, matrixKey); got.Result != ResRemoved || l.keptOn(t) != 0 {
		t.Fatalf("undo %+v", got)
	}
	// What the daily run added since stays.
	if n := l.count(t, "SELECT count(*) FROM titles WHERE state != 'removed' AND json_extract(source_ids, '$.tmdb') = '604'"); n != 1 {
		t.Fatal("undo took a movie the daily run added")
	}
}

// Undo leaves a switch that is not the import's any more, and turns its own
// off before the titles leave.
func TestUndoKeepComplete(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(l *moveLab)
		want   string
		on     int
	}{
		"untouched": {func(*moveLab) {}, ResRemoved, 0},
		"owner off": {func(l *moveLab) { l.setKeep(t, false) }, ResKept, 0},
		"another collection now": {func(l *moveLab) {
			if err := l.st.Write(context.Background(), func(tx *sql.Tx) error {
				_, err := tx.Exec("UPDATE movie_collections SET source_id = 'tmdb:7'")
				return err
			}); err != nil {
				t.Fatal(err)
			}
		}, ResKept, 1},
	} {
		l := newCollectionLab(t)
		mv := l.move(t, Choices{})
		if l.keptOn(t) != 1 {
			t.Fatalf("%s: not on after the import", name)
		}
		tc.change(l)
		rep := l.undo(t, mv.ID).Report
		at := func(key string) int { return slices.IndexFunc(rep.Lines, func(x Line) bool { return x.Key == key }) }
		if got := lineOf(t, rep, matrixKey); got.Result != tc.want || l.keptOn(t) != tc.on || at(matrixKey) > at("title:movie:tmdb:603") {
			t.Errorf("%s: %+v, on %d", name, got, l.keptOn(t))
		}
	}
}

// Undoing the import that brought the exclusions keeps those of movies while
// another import's Keep complete is on: it would download them.
func TestUndoKeepsExclusionsKeepCompleteNeeds(t *testing.T) {
	const bad, never = "never_add:movie:tmdb:999", "SELECT count(*) FROM never_add"
	for _, on := range []bool{true, false} {
		l := newCollectionLab(t)
		first := l.move(t, Choices{Skip: []string{GroupCollections}})
		l.move(t, Choices{})
		want, left := ResKept, 1
		if !on {
			l.setKeep(t, false)
			want, left = ResRemoved, 0
		}
		if got := lineOf(t, l.undo(t, first.ID).Report, bad); got.Result != want || l.count(t, never) != left {
			t.Errorf("on %v: %+v", on, got)
		}
	}
	// One import that did both takes both back.
	l := newCollectionLab(t)
	if got := lineOf(t, l.undo(t, l.move(t, Choices{}).ID).Report, bad); got.Result != ResRemoved || l.count(t, never) != 0 {
		t.Errorf("one import: %+v", got)
	}
}

// What the import finds or may not do leaves the switch as it is.
func TestImportLeavesKeepCompleteAlone(t *testing.T) {
	ctx := context.Background()
	// On before the import: nothing to do, and nothing for undo to take back.
	l := newCollectionLab(t)
	l.move(t, Choices{Skip: []string{GroupCollections}})
	l.setKeep(t, true)
	mv := l.move(t, Choices{})
	if got := lineOf(t, mv.Report, matrixKey); got.Result != ResAlready {
		t.Fatalf("already on: %+v", got)
	}
	if l.undo(t, mv.ID); l.keptOn(t) != 1 {
		t.Fatal("undo turned off a switch the import did not turn on")
	}

	// None of its movies here: no row is left switched on for later.
	l = newCollectionLab(t)
	if got := lineOf(t, l.move(t, Choices{Skip: []string{GroupTitles}}).Report, matrixKey); got.Result != ResSkipped || !strings.Contains(got.Detail, "Library") || l.keptOn(t) != 0 {
		t.Fatalf("no movie here: %+v", got)
	}
	// Once its movie is in, importing again turns it on.
	if got := lineOf(t, l.move(t, Choices{}).Report, matrixKey); got.Result != ResChanged || l.keptOn(t) != 1 {
		t.Fatalf("movie here now: %+v", got)
	}

	// Movies off.
	l = newCollectionLab(t)
	l.parts["movies"] = true
	if got := lineOf(t, l.move(t, Choices{}).Report, matrixKey); got.Result != ResSkipped || l.keptOn(t) != 0 {
		t.Fatalf("part off: %+v", got)
	}

	// An excluded movie that failed to come over.
	l = newCollectionLab(t)
	if err := l.st.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("CREATE TRIGGER no_never BEFORE INSERT ON never_add BEGIN SELECT RAISE(ABORT, 'no'); END")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if got := lineOf(t, l.move(t, Choices{}).Report, matrixKey); got.Result != ResFailed || l.keptOn(t) != 0 {
		t.Fatalf("exclusion failed: %+v", got)
	}
}

// A movie of the collection that stays in Radarr would be downloaded again,
// so Keep complete stays off; the dry run says the same as the import.
func TestCollectionWithMoviesLeftInRadarr(t *testing.T) {
	at := func(path string) Title {
		return Title{SourceID: 2, Kind: "movie", Name: "The Matrix Reloaded", Year: 2003, IDs: map[string]string{"tmdb": "604"}, Path: path}
	}
	noID, merged, gone, excluded := at("/movies/No id (2003)"), oldMovie(2, "7002", "tt7002", "Merged (2010)"), oldMovie(2, "7001", "tt7001", "Dropped (2010)"), at("not a full path")
	gone.Name = "Dropped"
	noID.IDs, excluded.IDs = nil, map[string]string{"tmdb": "999"}
	for name, tc := range map[string]struct {
		movie Title
		ch    Choices
		kept  string // its name when it stayed in Radarr
		live  bool   // only the import can tell, by asking TMDB
	}{
		"all here":            {movie: at("/movies/Reloaded (2003)")},
		"merged by TMDB":      {movie: merged},
		"gone from TMDB":      {movie: gone, kept: "Dropped (2010)", live: true},
		"on the never list":   {movie: excluded},
		"folder left out":     {movie: at("/other/Reloaded (2003)"), ch: Choices{LeaveFolders: []string{"/other"}}, kept: "The Matrix Reloaded (2003)"},
		"no place":            {movie: at("not a full path"), kept: "The Matrix Reloaded (2003)"},
		"a file, not found":   {movie: at("/movies/afile"), kept: "The Matrix Reloaded (2003)"},
		"no id to know it by": {movie: noID, kept: "The Matrix Reloaded (2003)"},
	} {
		t.Run(name, func(t *testing.T) {
			l := newCollectionLab(t, tc.movie)
			onDiskFile(t, filepath.Join(l.movies, "afile"))
			tc.ch.PathRules, tc.ch.People = l.rules, l.people
			p, err := LoadPlan(context.Background(), l.st, l.snaps, tc.ch)
			if err != nil {
				t.Fatal(err)
			}
			dry, want, on := ResChange, ResChanged, 1
			if tc.kept != "" {
				dry, want, on = ResSkipped, ResSkipped, 0
			}
			if tc.live {
				dry = ResChange
			}
			d := lineOf(t, l.mv.Run(context.Background(), 0, p, true, domain.System, nil), matrixKey)
			got := lineOf(t, l.move(t, tc.ch).Report, matrixKey)
			if d.Result != dry || got.Result != want || l.keptOn(t) != on || !tc.live && d.Detail != got.Detail || (tc.kept != "") != strings.Contains(got.Detail, "1 of its movies stayed in Radarr ("+tc.kept+")") {
				t.Fatalf("dry %s %q, import %s %q, on %d", d.Result, d.Detail, got.Result, got.Detail, l.keptOn(t))
			}
		})
	}

	// Titles left out, with only part of the collection here from before.
	l := newCollectionLab(t, at("/other/Reloaded (2003)"))
	l.move(t, Choices{Skip: []string{GroupCollections}, LeaveFolders: []string{"/other"}})
	if got := lineOf(t, l.move(t, Choices{Skip: []string{GroupTitles}}).Report, matrixKey); got.Result != ResSkipped || !strings.Contains(got.Detail, "stayed in Radarr") || l.keptOn(t) != 0 {
		t.Fatalf("titles left out: %+v", got)
	}
	if got := lineOf(t, l.move(t, Choices{}).Report, matrixKey); got.Result != ResChanged || l.keptOn(t) != 1 {
		t.Fatalf("brought over since: %+v", got)
	}

	// Nothing of it comes over: the dry run says so too.
	l = newCollectionLab(t)
	p, err := LoadPlan(context.Background(), l.st, l.snaps, Choices{PathRules: l.rules, People: l.people, Skip: []string{GroupTitles}})
	if err != nil {
		t.Fatal(err)
	}
	if got := lineOf(t, l.mv.Run(context.Background(), 0, p, true, domain.System, nil), matrixKey); got.Result != ResSkipped || !strings.Contains(got.Detail, "none of its movies") {
		t.Fatalf("dry run with titles left out: %+v", got)
	}
}

// Radarrs imported one after another: Keep complete is on already when the
// second leaves a movie of the collection behind, so the line warns of it.
func TestSecondRadarrLeavesMovieOfKeptCollection(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name     string
		before   func(l *moveLab) // after the first import
		skip     []string         // of the first import
		excluded bool             // Radarr B excluded 604 instead of leaving it behind
		want     string
		detail   string
		on       int
	}{
		{name: "on by the import", want: ResSkipped, detail: "1 of its movies stayed in Radarr (The Matrix Reloaded (2003))", on: 1},
		{name: "on by the owner", skip: []string{GroupCollections}, before: func(l *moveLab) { l.setKeep(t, true) }, want: ResSkipped, detail: "1 of its movies stayed in Radarr (The Matrix Reloaded (2003))", on: 1},
		{name: "off by the owner since", before: func(l *moveLab) { l.setKeep(t, false) }, want: ResAlready, detail: "imported before"},
		{name: "excluded, list left out", excluded: true, detail: "or off if it is already on", on: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newCollectionLab(t)
			l.move(t, Choices{Skip: tc.skip})
			if tc.before != nil {
				tc.before(l)
			}
			b := &Snapshot{Kind: Radarr, Version: "6.4.4", Via: ViaAPI, Address: "http://b", Folders: []Folder{{Path: "/other"}}, Collections: []Collection{{TMDB: 2344, Name: "The Matrix Collection"}}}
			ch := Choices{PathRules: l.rules, LeaveFolders: []string{"/other"}}
			if tc.excluded {
				b.Exclusions, ch.Skip = []Exclusion{{IDs: map[string]string{"tmdb": "604"}, Name: "The Matrix Reloaded"}}, []string{GroupNeverAdd}
			} else {
				b.Titles = []Title{{SourceID: 1, Kind: "movie", Name: "The Matrix Reloaded", Year: 2003, IDs: map[string]string{"tmdb": "604"}, Path: "/other/Reloaded", Collection: 2344}}
			}
			b.finish()
			l.keep(t, b)
			p, err := LoadPlan(ctx, l.st, l.snaps, ch)
			if err != nil {
				t.Fatal(err)
			}
			for _, rep := range []*Report{l.mv.Run(ctx, 0, p, true, domain.System, nil), l.move(t, ch).Report} {
				var res, detail string
				if tc.excluded {
					i := slices.IndexFunc(rep.NotMoved, func(n NotMoved) bool { return n.From == "radarr collections" })
					if i < 0 {
						t.Fatalf("dry %v: no line", rep.Dry)
					}
					detail = rep.NotMoved[i].Why
				} else {
					got := lineOf(t, rep, matrixKey)
					res, detail = got.Result, got.Detail
				}
				if res != tc.want || !strings.Contains(detail, tc.detail) || res == ResSkipped && !strings.Contains(detail, "is already on") || l.keptOn(t) != tc.on {
					t.Errorf("dry %v: %s %q, on %d", rep.Dry, res, detail, l.keptOn(t))
				}
			}
		})
	}
}

// Two Radarrs with one collection: the movies of both count.
func TestCollectionMoviesOfEveryRadarr(t *testing.T) {
	snap := func(addr, tmdb string) *Snapshot {
		return &Snapshot{Kind: Radarr, Address: addr, Collections: []Collection{{TMDB: 2344, Name: "Set"}},
			Titles: []Title{{Kind: "movie", Name: tmdb, IDs: map[string]string{"tmdb": tmdb}, Collection: 2344}}}
	}
	p := BuildPlan([]Input{{1, snap("http://a", "605")}, {2, snap("http://b", "603")}}, Choices{})
	if got := movieIDsOf(item(t, p, GroupCollections, matrixKey)); !slices.Equal(got, []string{"603", "605"}) {
		t.Fatalf("movies %v", got)
	}
}

// A movie left behind in either Radarr counts, whichever is read first, and
// a long list is cut to three names and the count.
func TestCollectionMovieLeftInOtherRadarr(t *testing.T) {
	for _, flip := range []bool{false, true} {
		l := newCollectionLab(t)
		b := &Snapshot{Kind: Radarr, Version: "6.4.4", Via: ViaAPI, Address: "http://b", Folders: []Folder{{Path: "/other"}}, Collections: []Collection{{TMDB: 2344, Name: "The Matrix Collection"}}}
		for i := range 4 {
			b.Titles = append(b.Titles, Title{SourceID: int64(i + 1), Kind: "movie", Name: fmt.Sprintf("Part %d", i), IDs: map[string]string{"tmdb": fmt.Sprint(700 + i)}, Path: fmt.Sprintf("/other/Part %d", i), Collection: 2344})
		}
		b.finish()
		saved, err := Save(context.Background(), l.st, 1, b)
		if err != nil {
			t.Fatal(err)
		}
		if l.snaps = append(l.snaps, saved.ID); flip {
			slices.Reverse(l.snaps)
		}
		got := lineOf(t, l.move(t, Choices{LeaveFolders: []string{"/other"}}).Report, matrixKey)
		if got.Result != ResSkipped || !strings.Contains(got.Detail, "4 of its movies stayed in Radarr (Part 0, Part 1, Part 2…)") || l.keptOn(t) != 0 {
			t.Errorf("flip %v: %+v", flip, got)
		}
	}
}

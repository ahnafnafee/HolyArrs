package requests

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// ownOnStore seeds a media server named name that holds one title (kind,
// ref) in a library counted as owned, as its scheduled read would.
func ownOnStore(t *testing.T, st *database.Store, name, kind, ref string) {
	t.Helper()
	err := st.Write(context.Background(), func(tx *sql.Tx) error {
		res, err := tx.Exec(`INSERT INTO media_servers(created_at, created_by, updated_at, updated_by, name, kind, url) VALUES ('a', '{}', 'a', '{}', ?, 'plex', 'http://plex.lan:32400')`, name)
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		_, err = tx.Exec(`INSERT INTO media_server_owned(media_server_id, kind, ref, item, read_at) VALUES (?, ?, ?, '1', 'a')`, id, kind, ref)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// A movie list skips a movie already on a media server and adds the rest
// as before (#1067).
func TestSync_MovieListSkipsOwned(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	ownOnStore(t, e.s, "Debrid Plex", "movie", "tmdb:900002")
	l, err := AddOutsideList(ctx, e.s, OutsideListInput{Name: "Lab list", Kind: ListTMDB, Ref: "42"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	res, err := e.svc.Sync(ctx, l.ID, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if res.Found != 2 || res.Owned != 1 || res.Added != 1 || res.Failed != 0 {
		t.Fatalf("result %+v", res)
	}
	ts := titles(t, e.s)
	if ts["Paper Harbour"].ID != 0 || ts["Quiet Orchard"].ID == 0 {
		t.Fatalf("titles %+v", ts)
	}
	got, _ := GetOutsideList(ctx, e.s.Read(), l.ID)
	if !strings.Contains(got.LastResult, "1 skipped as already on a media server") {
		t.Fatalf("last result %q", got.LastResult)
	}
}

// A show list skips a show already on a media server and adds the rest as
// before (#1067).
func TestSync_ShowListSkipsOwned(t *testing.T) {
	e, _ := showEnv(t)
	ctx := context.Background()
	ownOnStore(t, e.s, "Jelly", "show", "tvdb:710001")
	l, err := AddOutsideList(ctx, e.s, OutsideListInput{Name: "Shows", Kind: ListTMDB, Ref: "61", TitleKind: "show", Seasons: SeasonsFirst, NewSeasons: "none"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	res, err := e.svc.Sync(ctx, l.ID, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if res.Found != 3 || res.Owned != 1 || res.Added != 2 || res.Failed != 0 {
		t.Fatalf("result %+v", res)
	}
	ts := titles(t, e.s)
	if ts["Ferry Lights"].ID != 0 || ts["Gull Watch"].ID == 0 || ts["Not Here"].ID == 0 {
		t.Fatalf("titles %+v", ts)
	}
}

// A Plex watchlist does not ask for a movie or show already on a media
// server and says where it is; a title not owned is asked for as before
// (#1067).
func TestWatchlistSkipsOwned(t *testing.T) {
	r, f, w := watchRig(t)
	ctx := context.Background()
	if err := SaveWatchlistSwitches(ctx, r.st, r.ana.UserID, WatchlistSwitches{Movies: true, Shows: true}); err != nil {
		t.Fatal(err)
	}
	ownOnStore(t, r.st, "Debrid Plex", "movie", "tmdb:693134")
	ownOnStore(t, r.st, "Jelly", "show", "tvdb:200")
	f.set("tok-ana",
		plexMovie("k-dune", "Dune: Part Two", 2024, "tmdb://693134"),
		plexMovie("k-paper", "Paper Harbour", 2023, "tmdb://900002"),
		map[string]any{"ratingKey": "k-show", "type": "show", "title": "Lab Show", "year": "2025", "Guid": []map[string]string{{"id": "tvdb://200"}}},
	)
	res, err := w.Pass(ctx, r.ana.UserID)
	if err != nil {
		t.Fatal(err)
	}
	if res.Asked != 1 {
		t.Fatalf("asked %d", res.Asked)
	}
	got := itemStates(t, r, r.ana.UserID)
	if got["k-dune"] != WatchInLibrary || got["k-show"] != WatchInLibrary || got["k-paper"] != WatchAsked {
		t.Fatalf("states %v", got)
	}
	notes := map[string]string{}
	rows, err := r.st.Read().Query("SELECT plex_key, note FROM plex_watchlist_items WHERE user_id = ?", r.ana.UserID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var k, n string
		if err := rows.Scan(&k, &n); err != nil {
			t.Fatal(err)
		}
		notes[k] = n
	}
	if notes["k-dune"] != "Skipped: it is already on Debrid Plex." || notes["k-show"] != "Skipped: it is already on Jelly." {
		t.Fatalf("notes %v", notes)
	}
	var n int
	_ = r.st.Read().QueryRow("SELECT count(*) FROM asks WHERE tmdb_id = '693134' OR json_extract(source_ids, '$.tvdb') = '200'").Scan(&n)
	if n != 0 {
		t.Fatalf("owned titles asked for: %d", n)
	}
}

package shows

import (
	"context"
	"database/sql"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// #1973: a show kept in HD and 4K counts each season per Version, so the page
// can show the 4K copy's own counts; a show with one Version gets none.
func TestSeasonsCountEachVersion(t *testing.T) {
	svc, s, _, _ := addShowService(t)
	ctx := context.Background()
	lf := addShowFolder(t, s)
	id, _, err := svc.AddShow(ctx, "tmdb:100", ShowAddOptions{Seasons: "all", NewSeasons: "none"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	var ti mediafiles.Title
	if err := mediafiles.LoadTitle(ctx, s.Read(), id, &ti); err != nil {
		t.Fatal(err)
	}
	counted := func() ([]SeasonSummary, error) {
		ss, err := Seasons(ctx, s.Read(), id, now)
		if err == nil {
			err = AddVersionCounts(ctx, s.Read(), ti, ss, now)
		}
		return ss, err
	}
	one, err := counted()
	if err != nil {
		t.Fatal(err)
	}
	for _, ss := range one {
		if ss.ByVersion != nil {
			t.Fatalf("one Version: season %d has per-Version counts %+v", ss.Number, ss.ByVersion)
		}
	}
	on := true
	uhd, err := library.AddVersion(ctx, s, id, library.VersionInput{Label: "4K", LibraryFolderID: lf.ID, KeepUpToDate: &on}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	var main int64
	if err := s.Read().QueryRow("SELECT id FROM versions WHERE title_id = ? AND is_main = 1", id).Scan(&main); err != nil {
		t.Fatal(err)
	}
	ep := episodes(t, s, id)
	// The 4K copy has S01E01; the main Version has S01E01 and S01E02.
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE slots SET state = 'in_library' WHERE item_id IN (?, ?) AND version_id = ?`, ep["S01E01"].ItemID, ep["S01E02"].ItemID, main)
		if err == nil {
			_, err = tx.Exec(`UPDATE slots SET state = 'in_library' WHERE item_id = ? AND version_id = ?`, ep["S01E01"].ItemID, uhd.ID)
		}
		if err == nil {
			_, err = tx.Exec(`UPDATE slots SET state = 'downloading' WHERE item_id = ? AND version_id = ?`, ep["S01E02"].ItemID, uhd.ID)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	giveSlotFiles(t, s)
	two, err := counted()
	if err != nil {
		t.Fatal(err)
	}
	for _, ss := range two {
		if len(ss.ByVersion) != 2 {
			t.Fatalf("season %d: want counts for both Versions, got %+v", ss.Number, ss.ByVersion)
		}
	}
	// A Version without a slot for an episode still counts it (as the main counts do with no slot).
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`DELETE FROM slots WHERE item_id = ? AND version_id = ?`, ep["S01E02"].ItemID, uhd.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if two, err = counted(); err != nil {
		t.Fatal(err)
	}
	for _, ss := range two {
		if ss.Number != 1 {
			continue
		}
		m, k := ss.ByVersion[main], ss.ByVersion[uhd.ID]
		if ss.InLibrary != 2 || m.InLibrary != 2 {
			t.Fatalf("main: season %d, by version %+v", ss.InLibrary, m)
		}
		if k.InLibrary != 1 || k.Downloading != 0 {
			t.Fatalf("4K counts %+v", k)
		}
		return
	}
	t.Fatal("no season 1")
}

// With an episode order, each Version's counts use the order's seasons, and an
// episode outside the order is left out, as in the main counts.
func TestVersionCountsFollowEpisodeOrder(t *testing.T) {
	svc, s, _, _ := addShowService(t)
	ctx := context.Background()
	lf := addShowFolder(t, s)
	id, _, err := svc.AddShow(ctx, "tmdb:100", ShowAddOptions{Seasons: "all", NewSeasons: "none"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	on := true
	uhd, err := library.AddVersion(ctx, s, id, library.VersionInput{Label: "4K", LibraryFolderID: lf.ID, KeepUpToDate: &on}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	ep := episodes(t, s, id)
	// The order keeps S01E01 in its season 1 and leaves S01E02 out; 4K has both.
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		for _, q := range []struct {
			sql  string
			args []any
		}{
			{"UPDATE titles SET episode_group_id = 'g1' WHERE id = ?", []any{id}},
			{"UPDATE items SET numbers = json_set(numbers, '$.alt_season', 1, '$.alt_episode', 1) WHERE id = ?", []any{ep["S01E01"].ItemID}},
			{"UPDATE slots SET state = 'in_library' WHERE item_id IN (?, ?) AND version_id = ?", []any{ep["S01E01"].ItemID, ep["S01E02"].ItemID, uhd.ID}},
		} {
			if _, err := tx.Exec(q.sql, q.args...); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	giveSlotFiles(t, s)
	var ti mediafiles.Title
	if err := mediafiles.LoadTitle(ctx, s.Read(), id, &ti); err != nil {
		t.Fatal(err)
	}
	ss, err := Seasons(ctx, s.Read(), id, now)
	if err == nil {
		err = AddVersionCounts(ctx, s.Read(), ti, ss, now)
	}
	if err != nil {
		t.Fatal(err)
	}
	got := map[int]int{}
	for _, x := range ss {
		got[x.Number] = x.ByVersion[uhd.ID].InLibrary
	}
	if got[1] != 1 {
		t.Fatalf("4K in library by order season: %v", got)
	}
}

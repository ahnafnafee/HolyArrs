package shows

import (
	"context"
	"database/sql"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

type countingLister struct {
	database.Lister
	queries int
}

func (c *countingLister) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	c.queries++
	return c.Lister.QueryContext(ctx, query, args...)
}

func seedShowForBatch(t *testing.T, s *database.Store, idx int, withSeasons bool) mediafiles.Title {
	t.Helper()
	var titleID int64
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		now := database.FormatTime(time.Now().UTC())
		res, err := tx.Exec(`INSERT INTO titles (kind, name, sort_name, year, state, metadata_source, why_added, new_parts_policy, pack_window, status, source_ids, aliases, genres, people, created_at, created_by, updated_at, updated_by)
			VALUES ('show', ?, ?, 2020, 'active', 'tmdb', 'by_hand', 'all', 0, 'running', '{}', '[]', '[]', '[]', ?, '{"kind":"system"}', ?, '{"kind":"system"}')`,
			fmt.Sprintf("Show %02d", idx), fmt.Sprintf("show %02d", idx), now, now)
		if err != nil {
			return err
		}
		titleID, err = res.LastInsertId()
		if err != nil {
			return err
		}
		var pickID, folderID int64
		if err := tx.QueryRow(`SELECT id FROM pick_rules LIMIT 1`).Scan(&pickID); err != nil {
			pr, err := tx.Exec(`INSERT INTO pick_rules (name, rules, created_at, created_by, updated_at, updated_by) VALUES ('Default', '{}', ?, '{"kind":"system"}', ?, '{"kind":"system"}')`, now, now)
			if err != nil {
				return err
			}
			pickID, _ = pr.LastInsertId()
		}
		if err := tx.QueryRow(`SELECT id FROM library_folders LIMIT 1`).Scan(&folderID); err != nil {
			lf, err := tx.Exec(`INSERT INTO library_folders (kind, label, path, created_at, created_by, updated_at, updated_by) VALUES ('show', 'TV', '/tv', ?, '{"kind":"system"}', ?, '{"kind":"system"}')`, now, now)
			if err != nil {
				return err
			}
			folderID, _ = lf.LastInsertId()
		}
		// Add a main version and a second 4K version to verify only the main version's slot is counted.
		vRes, err := tx.Exec(`INSERT INTO versions (title_id, label, is_main, four_k, pick_rules_id, library_folder_id, folder_name, shared_folder, created_at, created_by, updated_at, updated_by)
			VALUES (?, 'Main', 1, 0, ?, ?, ?, 0, ?, '{"kind":"system"}', ?, '{"kind":"system"}')`, titleID, pickID, folderID, fmt.Sprintf("Show %02d", idx), now, now)
		if err != nil {
			return err
		}
		mainVer, _ := vRes.LastInsertId()
		v2Res, err := tx.Exec(`INSERT INTO versions (title_id, label, is_main, four_k, pick_rules_id, library_folder_id, folder_name, shared_folder, created_at, created_by, updated_at, updated_by)
			VALUES (?, '4K', 0, 1, ?, ?, ?, 0, ?, '{"kind":"system"}', ?, '{"kind":"system"}')`, titleID, pickID, folderID, fmt.Sprintf("Show %02d 4K", idx), now, now)
		if err != nil {
			return err
		}
		otherVer, _ := v2Res.LastInsertId()

		if !withSeasons {
			return nil
		}
		// Season 0 (specials, not kept up to date) + Season 1 (kept up to date)
		for _, sn := range []struct {
			num  int
			keep int
		}{{0, 0}, {1, 1}} {
			pRes, err := tx.Exec(`INSERT INTO parts (title_id, kind, number, name, keep_up_to_date, source_ids, pressings, created_at, created_by, updated_at, updated_by)
				VALUES (?, 'season', ?, ?, ?, '{}', '[]', ?, '{"kind":"system"}', ?, '{"kind":"system"}')`,
				titleID, sn.num, fmt.Sprintf("Season %d", sn.num), sn.keep, now, now)
			if err != nil {
				return err
			}
			partID, _ := pRes.LastInsertId()

			past := database.FormatTime(time.Now().UTC().Add(-48 * time.Hour))
			future := database.FormatTime(time.Now().UTC().Add(48 * time.Hour))
			for epNum, ep := range []struct {
				air   string
				state string
			}{{past, "failed"}, {future, "wanted"}} {
				iRes, err := tx.Exec(`INSERT INTO items (title_id, part_id, kind, name, numbers, air_date, keep_up_to_date, source_ids, created_at, created_by, updated_at, updated_by)
					VALUES (?, ?, 'episode', ?, ?, ?, ?, '{}', ?, '{"kind":"system"}', ?, '{"kind":"system"}')`,
					titleID, partID, fmt.Sprintf("Ep %d", epNum+1), fmt.Sprintf(`{"season":%d,"episode":%d}`, sn.num, epNum+1), ep.air, sn.keep, now, now)
				if err != nil {
					return err
				}
				itemID, _ := iRes.LastInsertId()
				for _, vid := range []int64{mainVer, otherVer} {
					if _, err := tx.Exec(`INSERT INTO slots (item_id, version_id, state, last_reason, created_at, created_by, updated_at, updated_by)
						VALUES (?, ?, ?, 'no release found', ?, '{"kind":"system"}', ?, '{"kind":"system"}')`, itemID, vid, ep.state, now, now); err != nil {
						return err
					}
				}
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var got mediafiles.Title
	if err := database.Get(context.Background(), s.Read(), "titles", titleID, &got); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestInfosOfMatchesInfoOf(t *testing.T) {
	t.Parallel()
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })

	ts := []mediafiles.Title{
		seedShowForBatch(t, s, 1, true),
		seedShowForBatch(t, s, 2, true),
		seedShowForBatch(t, s, 3, false),
	}

	got, err := InfosOf(context.Background(), s.Read(), ts)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(ts) {
		t.Fatalf("got %d infos, want %d", len(got), len(ts))
	}
	for _, title := range ts {
		// InfoOf now goes through InfosOf, so check the batched seasons
		// against the single-show Seasons path instead.
		want, err := Seasons(context.Background(), s.Read(), title.ID, time.Now())
		if err != nil {
			t.Fatalf("Seasons(%d): %v", title.ID, err)
		}
		if !reflect.DeepEqual(got[title.ID].Seasons, want) {
			t.Fatalf("title %d seasons mismatch:\n got: %+v\nwant: %+v", title.ID, got[title.ID].Seasons, want)
		}
		one, err := InfoOf(context.Background(), s.Read(), title)
		if err != nil || !reflect.DeepEqual(one, got[title.ID]) {
			t.Fatalf("InfoOf(%d) differs from InfosOf: %v", title.ID, err)
		}
	}
}

func TestInfosOfQueryCountIsConstant(t *testing.T) {
	t.Parallel()
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })

	var ts []mediafiles.Title
	for i := 1; i <= 15; i++ {
		ts = append(ts, seedShowForBatch(t, s, i, true))
	}

	c1 := &countingLister{Lister: s.Read()}
	if _, err := InfosOf(context.Background(), c1, ts[:1]); err != nil {
		t.Fatal(err)
	}
	c15 := &countingLister{Lister: s.Read()}
	if _, err := InfosOf(context.Background(), c15, ts); err != nil {
		t.Fatal(err)
	}
	if c15.queries != c1.queries {
		t.Fatalf("InfosOf query count grew with show count: 1 show=%d, 15 shows=%d", c1.queries, c15.queries)
	}
	if c15.queries > 5 {
		t.Fatalf("InfosOf ran %d queries for 15 shows, want <= 5", c15.queries)
	}
}

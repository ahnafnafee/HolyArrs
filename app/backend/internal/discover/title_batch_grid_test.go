package discover

import (
	"context"
	"database/sql"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/requests"
)

func TestWithTitleBatchGridMatchesFullBatchForGridFields(t *testing.T) {
	t.Parallel()
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })

	now := database.FormatTime(time.Now().UTC())
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		var pickID int64
		if err := tx.QueryRow(`SELECT id FROM pick_rules LIMIT 1`).Scan(&pickID); err != nil {
			return err
		}
		lf, err := tx.Exec(`INSERT INTO library_folders (kind, label, path, look_only, created_at, created_by, updated_at, updated_by) VALUES ('movie', 'Movies', '/movies', 1, ?, '{"kind":"system"}', ?, '{"kind":"system"}')`, now, now)
		if err != nil {
			return err
		}
		folderID, _ := lf.LastInsertId()
		u1, err := tx.Exec(`INSERT INTO users (name, role, password_hash, created_at, created_by, updated_at, updated_by) VALUES ('alice', 'owner', 'x', ?, '{"kind":"system"}', ?, '{"kind":"system"}')`, now, now)
		if err != nil {
			return err
		}
		uid1, _ := u1.LastInsertId()
		u2, err := tx.Exec(`INSERT INTO users (name, role, password_hash, created_at, created_by, updated_at, updated_by) VALUES ('bob', 'member', 'x', ?, '{"kind":"system"}', ?, '{"kind":"system"}')`, now, now)
		if err != nil {
			return err
		}
		uid2, _ := u2.LastInsertId()

		for i := 1; i <= 5; i++ {
			name := fmt.Sprintf("Film %02d", i)
			tr, err := tx.Exec(`INSERT INTO titles (kind, name, sort_name, year, state, metadata_source, why_added, new_parts_policy, pack_window, status, source_ids, aliases, genres, people, created_at, created_by, updated_at, updated_by)
				VALUES ('movie', ?, ?, 2021, 'active', 'tmdb', 'by_hand', 'all', 0, 'released', ?, '[]', '["Action"]', '[]', ?, '{"kind":"system"}', ?, '{"kind":"system"}')`,
				name, fmt.Sprintf("film %02d", i), fmt.Sprintf(`{"tmdb":"%d"}`, 5000+i), now, now)
			if err != nil {
				return err
			}
			tid, _ := tr.LastInsertId()
			vr, err := tx.Exec(`INSERT INTO versions (title_id, label, is_main, four_k, pick_rules_id, library_folder_id, folder_name, shared_folder, audio_languages, created_at, created_by, updated_at, updated_by)
				VALUES (?, 'Main', 1, 0, ?, ?, ?, 0, '["en"]', ?, '{"kind":"system"}', ?, '{"kind":"system"}')`, tid, pickID, folderID, name, now, now)
			if err != nil {
				return err
			}
			vid, _ := vr.LastInsertId()
			ir, err := tx.Exec(`INSERT INTO items (title_id, kind, keep_up_to_date, source_ids, created_at, created_by, updated_at, updated_by)
				VALUES (?, 'movie', 1, '{}', ?, '{"kind":"system"}', ?, '{"kind":"system"}')`, tid, now, now)
			if err != nil {
				return err
			}
			iid, _ := ir.LastInsertId()
			fr, err := tx.Exec(`INSERT INTO files (version_id, relative_path, size, role, state, origin, placed_by, quality, media_info, added_at, created_at, created_by, updated_at, updated_by)
				VALUES (?, ?, 4096, 'main', 'present', 'imported', 'move', '{"resolution":2160,"source":"remux"}', '{"video_codec":"hevc","audio_codec":"truehd"}', ?, ?, '{"kind":"system"}', ?, '{"kind":"system"}')`,
				vid, name+"/"+name+".mkv", now, now, now)
			if err != nil {
				return err
			}
			fid, _ := fr.LastInsertId()
			if _, err := tx.Exec(`INSERT INTO slots (item_id, version_id, state, file_id, created_at, created_by, updated_at, updated_by)
				VALUES (?, ?, 'in_library', ?, ?, '{"kind":"system"}', ?, '{"kind":"system"}')`, iid, vid, fid, now, now); err != nil {
				return err
			}
			ar, err := tx.Exec(`INSERT INTO asks (kind, tmdb_id, name, title_id, state, asked_by, asked_at, created_at, created_by, updated_at, updated_by)
				VALUES ('movie', ?, ?, ?, 'available', ?, ?, ?, '{"kind":"system"}', ?, '{"kind":"system"}')`, fmt.Sprintf("%d", 5000+i), name, tid, uid1, now, now, now)
			if err != nil {
				return err
			}
			aid, _ := ar.LastInsertId()
			for _, uid := range []int64{uid1, uid2} {
				if _, err := tx.Exec(`INSERT INTO ask_people (ask_id, user_id, asked_at) VALUES (?, ?, ?)`, aid, uid, now); err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	ts, err := mediafiles.SearchTitlesOfKind(context.Background(), s, "", "movie")
	if err != nil {
		t.Fatal(err)
	}
	vh := &ViewHandlers{Store: s, Asks: &requests.Service{Store: s}}
	sel := mediafiles.SelectTitleKind("movie")

	fullFacts, err := WithTitleFacts(WithLookupMemo(context.Background()), s.Read(), sel)
	if err != nil {
		t.Fatal(err)
	}
	fullCtx, err := vh.WithTitleBatch(fullFacts, sel)
	if err != nil {
		t.Fatal(err)
	}

	gridFacts, err := WithTitleFacts(WithLookupMemo(context.Background()), s.Read(), sel)
	if err != nil {
		t.Fatal(err)
	}
	gridCtx, err := vh.WithTitleBatchGrid(gridFacts, sel)
	if err != nil {
		t.Fatal(err)
	}

	for _, title := range ts {
		fullV, err := vh.View(fullCtx, title)
		if err != nil {
			t.Fatal(err)
		}
		gridV, err := vh.View(gridCtx, title)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(gridV.Versions, fullV.Versions) {
			t.Fatalf("title %d versions mismatch:\ngrid=%+v\nfull=%+v", title.ID, gridV.Versions, fullV.Versions)
		}
		if !reflect.DeepEqual(gridV.Asks, fullV.Asks) {
			t.Fatalf("title %d asks mismatch:\ngrid=%+v\nfull=%+v", title.ID, gridV.Asks, fullV.Asks)
		}
		if len(gridV.Slots) != len(fullV.Slots) {
			t.Fatalf("title %d slots len %d != %d", title.ID, len(gridV.Slots), len(fullV.Slots))
		}
		for i := range gridV.Slots {
			gs, fs := gridV.Slots[i], fullV.Slots[i]
			if gs.ID != fs.ID || gs.Version != fs.Version || gs.VersionID != fs.VersionID || gs.State != fs.State || gs.Reason != fs.Reason {
				t.Fatalf("title %d slot %d mismatch:\ngrid=%+v\nfull=%+v", title.ID, i, gs, fs)
			}
			if (gs.File == nil) != (fs.File == nil) {
				t.Fatalf("title %d slot %d file nil mismatch", title.ID, i)
			}
			if gs.File != nil && (gs.File.ID != fs.File.ID || gs.File.State != fs.File.State || !reflect.DeepEqual(gs.File.Quality, fs.File.Quality)) {
				t.Fatalf("title %d slot %d file grid fields mismatch:\ngrid=%+v\nfull=%+v", title.ID, i, gs.File, fs.File)
			}
		}
		if !gridV.Versions[0].LookOnly {
			t.Fatalf("title %d expected LookOnly=true from unified lookupMemo", title.ID)
		}
	}
}

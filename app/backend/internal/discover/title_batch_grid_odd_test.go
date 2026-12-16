package discover

import (
	"context"
	"database/sql"
	"reflect"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/requests"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

// The grid read and the full read give the same Library view for odd rows:
// play-length facts in every shape, a pick stuck with a short-fraction time,
// and a 4K copy (#2021).
func TestGridReadMatchesFullReadOnOddRows(t *testing.T) {
	t.Parallel()
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	now := database.FormatTime(time.Now().UTC())
	old := time.Now().UTC().Add(-2 * sources.ChoiceWait).Format("2006-01-02T15:04:05.000Z")
	who := `{"kind":"system"}`
	facts := []string{`{}`, `{"runtime_seconds":null}`, `{"runtime_seconds":"5160"}`, `{"runtime_seconds":5160.7}`, `null`, `{"runtime_seconds":5160}`, `{"runtime_seconds":10020}`}
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		var pick int64
		if err := tx.QueryRow(`SELECT id FROM pick_rules LIMIT 1`).Scan(&pick); err != nil {
			return err
		}
		ex := func(q string, a ...any) int64 {
			r, err := tx.Exec(q, a...)
			if err != nil {
				t.Fatal(err)
			}
			id, _ := r.LastInsertId()
			return id
		}
		lf := ex(`INSERT INTO library_folders (kind,label,path,created_at,created_by,updated_at,updated_by) VALUES ('movie','M','/m',?,?,?,?)`, now, who, now, who)
		for i, mi := range facts {
			name := "Film " + string(rune('A'+i))
			tid := ex(`INSERT INTO titles (kind,name,sort_name,year,state,metadata_source,why_added,new_parts_policy,pack_window,status,source_ids,aliases,genres,people,runtime_minutes,created_at,created_by,updated_at,updated_by) VALUES ('movie',?,?,2021,'active','tmdb','by_hand','all',0,'released','{}','[]','[]','[]',167,?,?,?,?)`, name, name, now, who, now, who)
			vid := ex(`INSERT INTO versions (title_id,label,is_main,four_k,pick_rules_id,library_folder_id,folder_name,created_at,created_by,updated_at,updated_by) VALUES (?,'Main',1,?,?,?,?,?,?,?,?)`, tid, i%2, pick, lf, name, now, who, now, who)
			iid := ex(`INSERT INTO items (title_id,kind,keep_up_to_date,source_ids,created_at,created_by,updated_at,updated_by) VALUES (?,'movie',1,'{}',?,?,?,?)`, tid, now, who, now, who)
			fid := ex(`INSERT INTO files (version_id,relative_path,size,role,state,origin,placed_by,quality,media_info,added_at,created_at,created_by,updated_at,updated_by) VALUES (?,?,1,'main','present','adopted','none','{"resolution":1080}',?,?,?,?,?,?)`, vid, name+".mkv", mi, now, now, who, now, who)
			state := "in_library"
			if i == 0 {
				state = "chosen" // stuck pick, written with a 3-digit fraction
			}
			ex(`INSERT INTO slots (item_id,version_id,state,file_id,created_at,created_by,updated_at,updated_by) VALUES (?,?,?,?,?,?,?,?)`, iid, vid, state, fid, now, who, old, who)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	vh := &ViewHandlers{Store: s, Asks: &requests.Service{Store: s}}
	ts, err := mediafiles.SearchTitlesOfKind(context.Background(), s, "", "movie")
	if err != nil {
		t.Fatal(err)
	}
	for _, sel := range []mediafiles.TitleSelection{mediafiles.SelectTitleKind("movie"), mediafiles.SelectTitleIDs(ts)} {
		full, _ := WithTitleFacts(WithLookupMemo(context.Background()), s.Read(), sel)
		grid, _ := WithTitleFacts(WithLookupMemo(context.Background()), s.Read(), sel)
		if full, err = vh.WithTitleBatch(full, sel); err != nil {
			t.Fatal(err)
		}
		if grid, err = vh.WithTitleBatchGrid(grid, sel); err != nil {
			t.Fatal(err)
		}
		marked, stuck := 0, 0
		for _, x := range ts {
			f, _ := vh.View(full, x)
			g, _ := vh.View(grid, x)
			if !reflect.DeepEqual(f.Versions, g.Versions) {
				t.Errorf("%s versions: full %+v grid %+v", x.Name, f.Versions, g.Versions)
			}
			fs, gs := f.Slots[0], g.Slots[0]
			if fs.LengthOff != gs.LengthOff || fs.Reason != gs.Reason || fs.State != gs.State {
				t.Errorf("%s slot: full %q/%q grid %q/%q", x.Name, fs.LengthOff, fs.Reason, gs.LengthOff, gs.Reason)
			}
			if gs.LengthOff != "" {
				marked++
			}
			if gs.Reason == sources.StuckChoiceReason {
				stuck++
			}
		}
		if marked != 2 || stuck != 1 { // 5160 s and 5160.7 s are 86 min of a 167 min film; text "5160" is not a number to either read
			t.Errorf("want 2 marked and 1 stuck, got %d and %d", marked, stuck)
		}
	}
}

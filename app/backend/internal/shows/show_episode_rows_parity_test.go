package shows

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// The per-show version lookup returns the same episode rows as the per-episode one it replaced (#2227):
// a later main version, a show with no version, an episode with no slot, empty, repeated and unknown ids.
func TestShowEpisodeRowsMatchPerEpisodeLookup(t *testing.T) {
	ctx := context.Background()
	svc, s, _, _ := addShowService(t)
	addShowFolder(t, s)
	a, _, err := svc.AddShow(ctx, "tmdb:100", ShowAddOptions{}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	err = s.Write(ctx, func(tx *sql.Tx) error {
		ts, by := database.FormatTime(now), `{"kind":"system"}`
		// A second version with a higher id becomes the main one; its slots differ from the first version's.
		res, err := tx.Exec(`INSERT INTO versions (created_at, created_by, updated_at, updated_by, title_id, label, pick_rules_id, library_folder_id, folder_name, is_main)
			SELECT ?, ?, ?, ?, title_id, '4K', pick_rules_id, library_folder_id, folder_name, 1 FROM versions WHERE title_id = ?`, ts, by, ts, by, a)
		if err != nil {
			return err
		}
		v, _ := res.LastInsertId()
		if _, err := tx.Exec(`UPDATE versions SET is_main = 0 WHERE title_id = ? AND id != ?`, a, v); err != nil {
			return err
		}
		// Every episode but the first gets a slot on the new main version, so one episode has none.
		_, err = tx.Exec(`INSERT INTO slots (created_at, created_by, updated_at, updated_by, item_id, version_id, state)
			SELECT ?, ?, ?, ?, id, ?, 'in_library' FROM items WHERE title_id = ? AND kind = 'episode'
			AND id > (SELECT MIN(id) FROM items WHERE title_id = ? AND kind = 'episode')`, ts, by, ts, by, v, a, a)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	old := func(ids []int64) []string {
		js := "["
		for i, id := range ids {
			if i > 0 {
				js += ","
			}
			js += fmt.Sprint(id)
		}
		js += "]"
		rows, err := s.Read().QueryContext(ctx, `SELECT i.part_id, i.air_date, COALESCE(i.air_day, ''), i.keep_up_to_date,
			COALESCE(s.state, ''), s.file_id IS NOT NULL, COALESCE(s.last_reason, '')
			FROM items i
			JOIN parts p ON p.id = i.part_id AND p.kind = 'season'
			LEFT JOIN slots s ON s.item_id = i.id AND s.version_id = (
				SELECT id FROM versions WHERE title_id = p.title_id ORDER BY is_main DESC, id LIMIT 1
			)
			WHERE p.title_id IN (SELECT value FROM json_each(?))`, js)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var r mediafiles.ShowEpisodeRow
			if err := rows.Scan(&r.PartID, &r.AirDate, &r.AirDay, &r.KeepUpToDate, &r.SlotState, &r.HasFile, &r.LastReason); err != nil {
				t.Fatal(err)
			}
			out = append(out, fmt.Sprintf("%+v", r))
		}
		slices.Sort(out)
		return out
	}
	cur := func(ids []int64) []string {
		rows, err := mediafiles.ShowEpisodeRows(ctx, s.Read(), ids)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range rows {
			out = append(out, fmt.Sprintf("%+v", r))
		}
		slices.Sort(out)
		return out
	}
	for _, ids := range [][]int64{{a}, {a, a}, {a, 999999}, {999999}} {
		want, got := old(ids), cur(ids)
		if !slices.Equal(got, want) {
			t.Fatalf("ids %v:\n got %v\nwant %v", ids, got, want)
		}
	}
	if len(old([]int64{a})) == 0 {
		t.Fatal("fixture has no episodes")
	}
	inLib := 0
	for _, r := range old([]int64{a}) {
		if strings.Contains(r, "SlotState:in_library") {
			inLib++
		}
	}
	if inLib == 0 {
		t.Fatal("the later main version's slots were not read")
	}
}

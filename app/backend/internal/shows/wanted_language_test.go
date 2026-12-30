package shows

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

// An episode file found on disk is judged by its own tracks (French here): its
// Version's languages count, else those of the Pick rules.
func TestFoundEpisodeIsJudgedByItsTracks(t *testing.T) {
	for _, c := range []struct {
		name, rules, version string
		good                 bool
	}{
		{"wanted by the rules", `["fr"]`, `[]`, true},
		{"not wanted by the rules", `["de"]`, `[]`, false},
		{"wanted by the Version", `["de"]`, `["fr"]`, true},
		{"not wanted by the Version", `["fr"]`, `["de"]`, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			svc, s, _, _ := addShowService(t)
			ctx := context.Background()
			lf := addShowFolder(t, s)
			showTree(t, lf.Path)
			res, err := svc.Adopt(ctx, lf.ID, []library.AdoptChoice{{Folder: "Lab Show (2025)", ID: "tmdb:100"}}, domain.System)
			if err != nil || res[0].Error != "" {
				t.Fatalf("adopt: %+v %v", res, err)
			}
			if err := s.Write(ctx, func(tx *sql.Tx) error {
				if _, err := tx.Exec("UPDATE pick_rules SET body = json_set(body, '$.language', json_object('wanted', json(?), 'original_ok', json('false')))", c.rules); err != nil {
					return err
				}
				_, err := tx.Exec("UPDATE versions SET audio_languages = ?", c.version)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			writeInspectionMP4(t, filepath.Join(lf.Path, "Lab Show (2025)", "Season 2", "Lab.Show.S02E03.1080p.WEB-DL.H264-GRP.mp4"))
			if r, err := svc.Rescan(ctx, domain.System); err != nil || r.Found != 1 {
				t.Fatalf("rescan %+v %v", r, err)
			}
			sl := slotRow(t, s, episodes(t, s, res[0].TitleID)["S02E03"].SlotID)
			if sl.FileID == nil || sl.GoodEnough != c.good {
				t.Fatalf("slot %+v, want good enough %v", sl, c.good)
			}
		})
	}
}

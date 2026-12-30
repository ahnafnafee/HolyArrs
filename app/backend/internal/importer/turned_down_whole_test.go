package importer

import (
	"context"
	"database/sql"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A pack a person turned down whole while it downloaded stays turned down for
// every episode, whatever its import then finds about one of them.
func TestImportKeepsAWholeTurnDown(t *testing.T) {
	for name, world := range map[string]func(*testing.T) showWorld{
		"an episode is missing":            func(t *testing.T) showWorld { return showSetup(t, []int{1, 2, 3}, ep(1), ep(2)) },
		"an episode is less than its name": func(t *testing.T) showWorld { return mixedPack(t, true) },
	} {
		t.Run(name, func(t *testing.T) {
			w := world(t)
			if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
				_, err := tx.Exec("UPDATE releases SET state = 'turned_down'")
				return err
			}); err != nil {
				t.Fatal(err)
			}
			if _, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System); err != nil {
				t.Fatal(err)
			}
			if rel := w.release(t); rel.State != "turned_down" || rel.Verdict["turned_down_slot_ids"] != nil {
				t.Errorf("the Release is %s for %v, want turned down whole", rel.State, rel.Verdict["turned_down_slot_ids"])
			}
		})
	}
}

// A Release turned down for one Version's language is turned down whole when
// another Version refuses its file for what it is, so it is not picked again.
func TestRejectAfterAnotherVersionsTurnDown(t *testing.T) {
	const base = "Dune.Part.Two.2024.1080p.WEB.H264-HOLYARRS"
	for why, whole := range map[string]bool{"the file is empty": true, wrongAudioLead + " the file has ja": false} {
		t.Run(why, func(t *testing.T) {
			w, relID, _ := upgradeWorld(t, base, base, "")
			ctx := context.Background()
			if err := w.s.Write(ctx, func(tx *sql.Tx) error {
				_, err := tx.Exec("UPDATE releases SET verdict = json_set(verdict, '$.turned_down_slot_ids', json_array(999))")
				return err
			}); err != nil {
				t.Fatal(err)
			}
			var d domain.Download
			if err := database.Get(ctx, w.s.Read(), "downloads", w.dlID, &d); err != nil {
				t.Fatal(err)
			}
			imp := &mediafiles.Import{DownloadID: &w.dlID}
			if _, err := (&Importer{Store: w.s}).reject(ctx, imp, slotOf(t, w), d, why, domain.System, false, false); err != nil {
				t.Fatal(err)
			}
			var rel domain.Release
			if err := database.Get(ctx, w.s.Read(), "releases", relID, &rel); err != nil {
				t.Fatal(err)
			}
			if ids := rel.Verdict["turned_down_slot_ids"]; rel.State != "turned_down" || (ids == nil) != whole {
				t.Errorf("the Release is %s for %v, want whole %v", rel.State, ids, whole)
			}
		})
	}
}

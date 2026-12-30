package downloads

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A Version removed after its hands-off download leaves nothing that names the
// next Version added, which gets a Slot id of its own.
func TestVersionAddedAfterHandsOffRemoveIsItsOwn(t *testing.T) {
	for _, state := range []string{"finished", "seeding"} {
		t.Run(state, func(t *testing.T) {
			w, m := setup(t)
			ctx := context.Background()
			var titleID, folderID int64
			if err := w.s.Read().QueryRow("SELECT title_id, library_folder_id FROM versions").Scan(&titleID, &folderID); err != nil {
				t.Fatal(err)
			}
			w.exec(t, "UPDATE library_folders SET path = ?", t.TempDir())
			w.exec(t, "UPDATE slots SET state = 'wanted', chosen_release_id = NULL")
			add := func() (mediafiles.Version, int64) {
				t.Helper()
				v, err := library.AddVersion(ctx, w.s, titleID, library.VersionInput{Label: "4K", LibraryFolderID: folderID}, nil, w.now(), domain.System)
				if err != nil {
					t.Fatal(err)
				}
				var sid int64
				if err := w.s.Read().QueryRow("SELECT id FROM slots WHERE version_id = ?", v.ID).Scan(&sid); err != nil {
					t.Fatal(err)
				}
				return v, sid
			}
			choose := func(sid int64) {
				t.Helper()
				w.slotID = sid
				w.exec(t, "UPDATE releases SET matched_slot_ids = json_array(?), state = 'chosen' WHERE id = ?", sid, w.relID)
				w.exec(t, "UPDATE slots SET state = 'chosen', chosen_release_id = ? WHERE id = ?", w.relID, sid)
			}
			complete := func() int64 {
				t.Helper()
				id, err := m.Grab(ctx, w.slotID, w.relID, domain.System)
				if err != nil {
					t.Fatal(err)
				}
				w.outsideTorrent("holyarrs", "stoppedUP", 1)
				mustSync(t, ctx, m)
				if state == "seeding" {
					w.exec(t, "UPDATE downloads SET state = ? WHERE id = ?", state, id)
				}
				if d := w.download(t, id); d.State != state {
					t.Fatalf("download is %s, want %s", d.State, state)
				}
				return id
			}
			handsOff := func(on bool) {
				t.Helper()
				if err := parts.SetHandsOff(ctx, w.s, nil, on, domain.System); err != nil {
					t.Fatal(err)
				}
			}
			im := &importer.Importer{Store: w.s}

			v, sid := add()
			choose(sid)
			handsOff(true)
			old := complete()
			if _, err := im.Import(ctx, old, false, domain.System); err != nil {
				t.Fatal(err)
			}
			if err := library.RemoveVersionByHand(ctx, w.s, titleID, v.ID, domain.System); err != nil {
				t.Fatal(err)
			}
			one := func(q string) string {
				t.Helper()
				var s sql.NullString
				if err := w.s.Read().QueryRow(q).Scan(&s); err != nil {
					t.Fatal(err)
				}
				return s.String
			}

			// The old row has no Slot now: the Downloads page still lists it under
			// its Release name, and its own page opens.
			web := webRig(t, &Web{Store: w.s})
			rel := one("SELECT name FROM releases")
			if list := string(do(t, "GET", web.URL+"/api/v1/downloads/view", "", 200)); !strings.Contains(list, rel) {
				t.Errorf("the old download lost its name: %s", list)
			}
			do(t, "GET", fmt.Sprintf("%s/api/v1/downloads/%d/detail", web.URL, old), "", 200)
			mustSync(t, ctx, m)
			m.ClearNow(ctx)
			if state == "seeding" {
				if err := m.Remove(ctx, old, RemoveChoice{InClient: "leave"}, domain.System, "you"); err != nil {
					t.Errorf("Remove download: %v", err)
				}
			}

			again, sid2 := add()
			if sid2 == sid {
				t.Fatalf("the new Version got the removed one's Slot id %d", sid)
			}
			if ds, err := database.Select[domain.Download](ctx, w.s.Read(), "downloads", ""); err != nil || len(ds) != 1 || slices.Contains(ds[0].SlotIDs, sid2) {
				t.Errorf("the old download names the new Version: %+v %v (%d)", ds, err, len(ds))
			}
			handsOff(false)
			if err := m.ImportAgain(ctx, old, domain.System); !errors.Is(err, ErrNotWaiting) {
				t.Errorf("Import again of the old download: %v", err)
			}
			if st := one("SELECT state FROM slots WHERE id = (SELECT max(id) FROM slots)"); st != "wanted" && st != "not_out_yet" {
				t.Errorf("new Slot is %s", st)
			}
			// It can be removed, and added once more.
			if err := library.RemoveVersionByHand(ctx, w.s, titleID, again.ID, domain.System); err != nil {
				t.Fatalf("the new Version cannot be removed: %v", err)
			}
			_, sid3 := add()

			// The same Release again is sent and queues its own import.
			handsOff(true)
			choose(sid3)
			w.mu.Lock()
			w.finshed = nil
			w.mu.Unlock()
			// The torrent is still in the client, so the old row may be taken
			// afresh for it.
			id := complete()
			w.mu.Lock()
			queued := slices.Contains(w.finshed, id)
			w.mu.Unlock()
			if !queued {
				t.Fatalf("import not queued: OnFinished %v", w.finshed)
			}
			if _, err := im.Import(ctx, id, false, domain.System); err != nil {
				t.Fatal(err)
			}
			if st := w.slot(t).State; st != mediafiles.SlotInLibrary {
				t.Fatalf("new Slot is %s after its own import", st)
			}
		})
	}
}

package sources

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A wanted Slot still pointing at a Download that failed is searched again and
// can take a new Release. One whose Download may still bring files, or was
// removed by a person, is left alone.
func TestHandleSearchMissing_SlotOfFailedDownload(t *testing.T) {
	for state, want := range map[string]bool{
		"failed": true, "vanished": true, "cleaned": false, "cleaned with its Downloader": true,
		"sent": false, "queued": false, "downloading": false, "stalled": false, "paused": false, "finished": false, "seeding": false,
	} {
		t.Run(state, func(t *testing.T) {
			lf := &liveFeed{}
			lf.set(feedOf(item(web1080, time.Now().Add(-2*time.Hour), 50, "")))
			f := seed(t, lf.url(t))
			if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
				dr := &domain.Downloader{Name: "q", Adapter: "qbittorrent", Protocol: "torrent", URL: "http://q", Category: "c", PathMap: []domain.PathMap{}, AfterImport: "leave", State: "ok"}
				if _, err := database.Insert(tx, "downloaders", dr, domain.System); err != nil {
					return err
				}
				rowState, reason := state, (*string)(nil)
				if state == "cleaned with its Downloader" {
					gone := "the Downloader was removed"
					rowState, reason = "cleaned", &gone
				}
				d := &domain.Download{DownloaderID: dr.ID, SlotIDs: []int64{f.slotID}, ExternalID: "a", State: rowState, StateReason: reason, FilesSeen: []domain.SeenFile{}, StartedBy: domain.System}
				if _, err := database.Insert(tx, "downloads", d, domain.System); err != nil {
					return err
				}
				_, err := tx.Exec("UPDATE slots SET state = 'wanted', active_download_id = ? WHERE id = ?", d.ID, f.slotID)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			var picked []int64
			sr := &Searcher{Store: f.s, NoDownloadWaited: noDownloadWaited, OnChosen: func(_ context.Context, slotID, _ int64) { picked = append(picked, slotID) }}
			j := runKind(t, f, sr, jobs.KindSearchMissing, nil, nil)
			if j.State != "done" {
				t.Fatalf("missing search %s %+v", j.State, j.Error)
			}
			if n, _ := j.Result["slots"].(float64); (n == 1) != want {
				t.Fatalf("missing search listed %v Slots, want listed %v", n, want)
			}
			if !want {
				return
			}
			if j := runKind(t, f, sr, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, map[string]any{"bulk": true}); j.State != "done" {
				t.Fatalf("search %s %+v", j.State, j.Error)
			}
			if sl := slotState(t, f); sl.State != mediafiles.SlotChosen || len(picked) == 0 || picked[0] != f.slotID {
				t.Fatalf("slot %s, picked %v; want it chosen", sl.State, picked)
			}
		})
	}
}

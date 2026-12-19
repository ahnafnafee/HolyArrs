package sources

import (
	"context"
	"database/sql"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// An episode or a track whose last Download failed is listed again by the
// missing search like a movie; one whose Download still runs is not.
func TestSearchMissing_FailedDownloadEpisodeAndTrack(t *testing.T) {
	for _, kind := range []string{"show", "artist"} {
		t.Run(kind, func(t *testing.T) {
			lf := &liveFeed{}
			lf.set(feedOf())
			var f fixture
			var slotID int64
			if kind == "show" {
				sf := seedShow(t, lf.url(t), nil)
				f, slotID = sf.fixture, sf.slots["S01E01"]
			} else {
				af := seedArtist(t, lf.url(t))
				f = af.fixture
				if err := f.s.Read().QueryRow("SELECT min(id) FROM slots WHERE state = 'wanted' AND id != ?", f.slotID).Scan(&slotID); err != nil {
					t.Fatal(err)
				}
			}
			listed := func(state string) float64 {
				t.Helper()
				if state != "" {
					if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
						dr := &domain.Downloader{Name: "q" + state, Adapter: "qbittorrent", Protocol: "torrent", URL: "http://q", Category: "c", PathMap: []domain.PathMap{}, AfterImport: "leave", State: "ok"}
						if _, err := database.Insert(tx, "downloaders", dr, domain.System); err != nil {
							return err
						}
						d := &domain.Download{DownloaderID: dr.ID, SlotIDs: []int64{slotID}, ExternalID: state, State: state, FilesSeen: []domain.SeenFile{}, StartedBy: domain.System}
						if _, err := database.Insert(tx, "downloads", d, domain.System); err != nil {
							return err
						}
						_, err := tx.Exec("UPDATE slots SET state = 'wanted', active_download_id = ? WHERE id = ?", d.ID, slotID)
						return err
					}); err != nil {
						t.Fatal(err)
					}
				}
				sr := &Searcher{Store: f.s, NoDownloadWaited: noDownloadWaited}
				j := runKind(t, f, sr, jobs.KindSearchMissing, nil, map[string]any{"which": "missing"})
				if j.State != "done" {
					t.Fatalf("missing search %s %+v", j.State, j.Error)
				}
				n, _ := j.Result["slots"].(float64)
				return n
			}
			base := listed("")
			if base == 0 {
				t.Fatal("nothing listed to begin with")
			}
			if n := listed("failed"); n != base {
				t.Fatalf("after a failed download %v listed, want %v", n, base)
			}
			if n := listed("downloading"); n != base-1 {
				t.Fatalf("with a running download %v listed, want %v", n, base-1)
			}
		})
	}
}

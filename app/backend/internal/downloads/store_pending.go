package downloads

import (
	"context"
	"encoding/json"
	"log"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

// gonePendingStates are the states of a download whose files will never
// reach the Library. Any other download a Slot still waits on counts, a
// finished or seeding one that is not imported yet too: its files still have
// to be placed.
const gonePendingStates = "'failed', 'vanished', 'cleaned'"

// PendingDownloads reads the downloads with the given ids whose files are
// still on their way into the Library, for the storage groups: what each brings in all and still has to
// fetch (from the files the Downloader listed, 0 while none are listed), and
// where it is saved as HolyArrs sees it. A read that fails is logged and
// counts nothing, so it never stops a title from being added.
func PendingDownloads(db database.Lister) library.PendingDownloads {
	return func(ctx context.Context, ids []int64) map[int64]library.PendingDownload {
		out := map[int64]library.PendingDownload{}
		if len(ids) == 0 {
			return out
		}
		in, err := json.Marshal(ids)
		if err != nil {
			return out
		}
		dls, err := database.Select[domain.Download](ctx, db, "downloads",
			"id IN (SELECT value FROM json_each(?)) AND state NOT IN ("+gonePendingStates+")", string(in))
		if err != nil {
			log.Printf("downloads: reading running downloads for the storage groups: %v", err)
			return out
		}
		maps := map[int64][]domain.PathMap{}
		if ds, err := database.Select[domain.Downloader](ctx, db, "downloaders", "1 = 1"); err == nil {
			for _, d := range ds {
				maps[d.ID] = d.PathMap
			}
		}
		for _, d := range dls {
			var p library.PendingDownload
			for _, f := range d.FilesSeen {
				p.Size += max(f.Size, 0)
				p.Left += int64(float64(max(f.Size, 0)) * (1 - min(max(f.Progress, 0), 1)))
			}
			// No file list yet (SABnzbd never sends one, a magnet waits for
			// its metadata): the release's size stands in.
			if p.Size == 0 && d.ReleaseID != nil {
				if rs, err := database.Select[domain.Release](ctx, db, "releases", "id = ?", *d.ReleaseID); err == nil && len(rs) == 1 && rs[0].Size > 0 {
					p.Size = rs[0].Size
					p.Left = int64(float64(p.Size) * (1 - min(max(d.Progress, 0), 1)))
				}
			}
			if d.SavePath != "" {
				if ours, ok := domain.MapPath(d.SavePath, maps[d.DownloaderID]); ok {
					p.SavePath = ours
				} else {
					p.SavePath = d.SavePath
				}
			}
			out[d.ID] = p
		}
		return out
	}
}

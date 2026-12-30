package downloads

import (
	"context"
	"log"
	"path/filepath"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// importUnreadAgain asks once for the imports that waited for a path pair of
// Downloader id, which has new pairs now, so nobody opens each card. It works
// in the background. A download the pairs do not cover keeps its card as it
// is: another try would only raise its alert again.
func (m *Manager) importUnreadAgain(ctx context.Context, id int64, by domain.Actor) {
	ctx = context.WithoutCancel(ctx)
	go func() {
		var dr domain.Downloader
		if database.Get(ctx, m.Store.Read(), "downloaders", id, &dr) != nil {
			return
		}
		roots := []string{mapLocal(m.SavePath, dr.PathMap)}
		for _, pm := range dr.PathMap {
			roots = append(roots, pm.Ours)
		}
		waiting, err := mediafiles.WaitingImports(ctx, m.Store.Read())
		if err != nil {
			log.Printf("downloads: could not read waiting imports: %v", err)
			return
		}
		// One held for Review stays there whole: a pair never lets it in unchecked.
		asked := map[int64]bool{}
		for _, w := range waiting {
			if strings.HasPrefix(w.Reason, importer.ReviewHeldPrefix) {
				asked[w.DownloadID] = true
			}
		}
		for _, w := range waiting {
			if asked[w.DownloadID] {
				continue
			}
			var d domain.Download
			if database.Get(ctx, m.Store.Read(), "downloads", w.DownloadID, &d) != nil || d.DownloaderID != id ||
				!underAny(filepath.Clean(mapLocal(d.SavePath, dr.PathMap)), roots) {
				asked[w.DownloadID] = true
				continue
			}
			// Before 1.4.20 a folder that was not read said that no file matched.
			waits := importer.NeedsPathPair
			if len(d.FilesSeen) == 0 || folderAsFile(d, dr) {
				waits = importer.CanImportAgain
			}
			// Asked again as the import starts, for a hold that came meanwhile.
			retry := func(reason string) bool {
				return waits(reason) && !strings.HasPrefix(reason, importer.ReviewHeldPrefix)
			}
			if !retry(w.Reason) {
				continue
			}
			asked[w.DownloadID] = true
			if err := m.importAgainWith(ctx, d.ID, by, retry); err != nil {
				log.Printf("downloads: import of download %d after new path pairs: %v", d.ID, err)
			}
		}
	}()
}

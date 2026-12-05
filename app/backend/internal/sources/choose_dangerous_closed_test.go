package sources

import (
	"context"
	"errors"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// A download that failed for dangerous files and was closed with its removed
// Downloader keeps its Release blocked: by the Release, by its hash and after
// the turned-down list is cleared.
func TestDangerousFiles_ClosedWithRemovedDownloaderStayRefused(t *testing.T) {
	const h = "0123456789abcdef0123456789abcdef01234567"
	f := seed(t, "http://127.0.0.1:1/api")
	ctx := context.Background()
	a := addRelease(t, f, web1080, "turned_down")
	exec(t, f, `UPDATE releases SET info_hash = ?, verdict = json('{"outcome":"chosen","passed":true,"reasons":[]}') WHERE id = ?`, h, a)
	failedDownload(t, f, a, h, "dangerous files: Dune.mkv.exe")
	exec(t, f, `UPDATE downloads SET state = 'cleaned' WHERE release_id = ?`, a)
	sr := &Searcher{Store: f.s}
	if !sr.dangerousSeen(ctx).hashes[h] {
		t.Fatal("hash of the closed dangerous download is not remembered")
	}
	if _, err := sr.RemoveTurnedDown(ctx, 0, domain.System); err != nil {
		t.Fatal(err)
	}
	if r := relByName(t, f, web1080); r.State != "refused" {
		t.Fatalf("after clearing: %s", r.State)
	}
	var nf *NeedsForceError
	if _, err := sr.Choose(ctx, a, f.slotID, false, domain.System); !errors.As(err, &nf) {
		t.Fatalf("picked without force: %v", err)
	}
}

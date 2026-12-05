package importer

import (
	"context"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// An imported File keeps the Downloader's protocol, so Preferred protocol
// first can tell a Usenet copy from a torrent one later.
func TestImportStoresProtocol(t *testing.T) {
	w := setup(t)
	ctx := context.Background()
	if _, err := (&Importer{Store: w.s}).Import(ctx, w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	files, _ := database.Select[mediafiles.File](ctx, w.s.Read(), "files", "")
	if len(files) != 1 || files[0].MediaInfo["protocol"] != "torrent" {
		t.Fatalf("files %+v", files)
	}
}

// A File imported by hand from a download keeps its protocol too; one
// imported from a plain folder has none.
func TestByHandInfoProtocol(t *testing.T) {
	w := setup(t)
	ctx := context.Background()
	if got := byHandInfo(ctx, w.s.Read(), releasename.Result{}, w.dlID)["protocol"]; got != "torrent" {
		t.Errorf("from download: %v", got)
	}
	if _, ok := byHandInfo(ctx, w.s.Read(), releasename.Result{}, 0)["protocol"]; ok {
		t.Error("from a folder: protocol set")
	}
}

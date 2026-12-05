package shows

import (
	"context"
	"database/sql"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// Choosing an episode order queues a rescan of the show's folder, so a file named by
// the order's numbers is linked at once (#1082).
func TestRegroupLinksFilesNamedByTheOrder(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	src := &fakeShows{}
	sh := trappedShow()
	src.set(sh, "tmdb:64485")
	ti := seedShow(t, s, sh, library.SeasonsAll)
	svc := showService(s, metadata.ShowSources{"tmdb": src})
	svc.Queue = jobs.New(s, jobs.Options{})
	svc.EpisodeGroups = &fakeGroups{}
	var root string
	if err := s.Read().QueryRow("SELECT path FROM library_folders LIMIT 1").Scan(&root); err != nil {
		t.Fatal(err)
	}
	rel := filepath.ToSlash(filepath.Join("Lab Show", "Season 3", "Trapped.S03E03.1080p.WEB.H264-GRP.mkv"))
	writeFile(t, filepath.Join(root, filepath.FromSlash(rel)), "the group's third episode")
	cut := trappedCut
	if _, err := svc.Edit(ctx, ti.ID, library.TitleChange{EpisodeGroupID: &cut}, false, domain.System); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Regroup(ctx, ti.ID, nil, domain.System); err != nil {
		t.Fatal(err)
	}
	var queued int
	if err := s.Read().QueryRow("SELECT count(*) FROM jobs WHERE dedupe_key = ?", library.KindRescanTitle+":"+strconv.FormatInt(ti.ID, 10)).Scan(&queued); err != nil || queued != 1 {
		t.Fatalf("rescan job queued %d %v", queued, err)
	}
	// What that job does: the file is linked by the order's numbers.
	if _, err := svc.RescanTitle(ctx, ti.ID, domain.System); err != nil {
		t.Fatal(err)
	}
	var slot int64
	err := s.Read().QueryRow("SELECT s.id FROM files f JOIN slots s ON s.file_id = f.id WHERE f.relative_path = ?", rel).Scan(&slot)
	if err != nil || slot != groupedRows(t, s, ti.ID)[4].Slot {
		t.Fatalf("file not linked to TMDB E4 (the order's S03E03): slot %d %v", slot, err)
	}

	// A rescan already running read the old numbers: a new one queues behind it.
	key := library.KindRescanTitle + ":" + strconv.FormatInt(ti.ID, 10)
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE jobs SET state = 'running' WHERE dedupe_key = ?", key)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Regroup(ctx, ti.ID, nil, domain.System); err != nil {
		t.Fatal(err)
	}
	if err := s.Read().QueryRow("SELECT count(*) FROM jobs WHERE dedupe_key = ? AND state = 'queued'", key+":again").Scan(&queued); err != nil || queued != 1 {
		t.Fatalf("rescan behind the running one: %d %v", queued, err)
	}
}

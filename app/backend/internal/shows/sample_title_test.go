package shows

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

// A rescan links an episode whose own name has the word "sample", and leaves
// a clip of it alone.
func TestRescanEpisodeNamedSample(t *testing.T) {
	svc, s, _, _ := addShowService(t)
	ctx := context.Background()
	lf := addShowFolder(t, s)
	showTree(t, lf.Path)
	res, err := svc.Adopt(ctx, lf.ID, []library.AdoptChoice{{Folder: "Lab Show (2025)", ID: "tmdb:100"}}, domain.System)
	if err != nil || res[0].Error != "" {
		t.Fatalf("%+v %v", res, err)
	}
	slot := episodes(t, s, res[0].TitleID)["S02E03"].SlotID
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE items SET name = 'The Free Sample' WHERE id = (SELECT item_id FROM slots WHERE id = ?)", slot)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(lf.Path, "Lab Show (2025)", "Season 2")
	writeFile(t, filepath.Join(dir, "Lab.Show.S02E03.The.Free.Sample.1080p.WEB-sample.mkv"), "clip, longer than the other")
	if r, err := svc.Rescan(ctx, domain.System); err != nil || r.Found != 0 {
		t.Fatalf("the clip: %+v %v", r, err)
	}
	writeFile(t, filepath.Join(dir, "Lab.Show.S02E03.The.Free.Sample.1080p.WEB.mkv"), "new")
	if r, err := svc.Rescan(ctx, domain.System); err != nil || r.Found != 1 {
		t.Fatalf("the episode: %+v %v", r, err)
	}
	var n int
	if err := s.Read().QueryRow("SELECT count(*) FROM files WHERE relative_path LIKE '%Free.Sample.1080p.WEB.mkv' AND slot_ids = json_array(?)", slot).Scan(&n); err != nil || n != 1 {
		t.Fatalf("linked %d %v", n, err)
	}
}

// Scanning and adding a show folder take such an episode too.
func TestAdoptEpisodeNamedSample(t *testing.T) {
	svc, s, tmdb, _ := addShowService(t)
	ctx := context.Background()
	sh := labShow("tmdb", "100")
	for i, e := range sh.Episodes {
		if e.Season == 1 && e.Number == 1 {
			sh.Episodes[i].Name = "The Free Sample"
		}
	}
	tmdb.set(sh, "tmdb:100", "tvdb:200", "imdb:tt0100")
	lf := addShowFolder(t, s)
	dir := filepath.Join(lf.Path, "Lab Show (2025)", "Season 1")
	writeFile(t, filepath.Join(dir, "Lab.Show.S01E01.The.Free.Sample.1080p.WEB.mkv"), "episode")
	writeFile(t, filepath.Join(dir, "Lab.Show.S01E01.The.Free.Sample.1080p.WEB-sample.mkv"), "clip, longer than the episode")
	p, err := PlanShowAdoptFrom(ctx, s.Read(), svc.Shows, lf.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if c := byFolder(p)["Lab Show (2025)"]; c.Episodes != 1 || len(c.Videos) != 1 {
		t.Errorf("scan: %+v", c)
	}
	res, err := svc.Adopt(ctx, lf.ID, []library.AdoptChoice{{Folder: "Lab Show (2025)", ID: "tmdb:100"}}, domain.System)
	if err != nil || res[0].Error != "" {
		t.Fatalf("%+v %v", res, err)
	}
	var got string
	if err := s.Read().QueryRow("SELECT group_concat(relative_path) FROM files").Scan(&got); err != nil || got != "Lab Show (2025)/Season 1/Lab.Show.S01E01.The.Free.Sample.1080p.WEB.mkv" {
		t.Errorf("files %q %v", got, err)
	}
}

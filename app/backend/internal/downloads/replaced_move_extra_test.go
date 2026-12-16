package downloads

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// multiMoveEngine fakes a qBittorrent instance with many torrents, counting
// List and Get calls and supporting per-hash SetCategory failures.
type multiMoveEngine struct {
	seedEngine
	jobs      map[string]Job
	order     []string
	listCalls int
	getCalls  int
	moves     []string
	failHash  map[string]error
}

func newMultiMoveEngine(jobs ...Job) *multiMoveEngine {
	e := &multiMoveEngine{jobs: map[string]Job{}, failHash: map[string]error{}}
	for _, j := range jobs {
		h := strings.ToLower(j.ID)
		e.jobs[h] = j
		e.order = append(e.order, h)
	}
	return e
}

func (e *multiMoveEngine) List(_ context.Context, _ string) ([]Job, error) {
	e.listCalls++
	out := make([]Job, 0, len(e.order))
	for _, h := range e.order {
		j := e.jobs[h]
		// Real qBittorrent List() does not populate Files.
		j.Files = nil
		out = append(out, j)
	}
	return out, nil
}

func (e *multiMoveEngine) Get(_ context.Context, id string) (Job, error) {
	e.getCalls++
	j, ok := e.jobs[strings.ToLower(id)]
	if !ok {
		return Job{}, ErrNotFound
	}
	return j, nil
}

func (e *multiMoveEngine) SetLocation(context.Context, []string, string) error { return nil }
func (e *multiMoveEngine) SetTorrentLimits(context.Context, []string, int64, int64) error {
	return nil
}

func (e *multiMoveEngine) SetCategory(_ context.Context, id, category string) error {
	h := strings.ToLower(id)
	if err := e.failHash[h]; err != nil {
		return err
	}
	j, ok := e.jobs[h]
	if !ok {
		return ErrNotFound
	}
	j.Category = category
	e.jobs[h] = j
	e.moves = append(e.moves, h+"|"+category)
	return nil
}

func TestMoveReplacedMovesCrossSeedsAndKeepsOutside(t *testing.T) {
	w, m, id, _ := replacedDownload(t, "Dune (2024)/Dune.mkv")
	hCrossPath := strings.Repeat("b", 40)
	hCrossFiles := strings.Repeat("c", 40)
	hOutside := strings.Repeat("d", 40)

	me := newMultiMoveEngine(
		Job{ID: hash, Name: "Dune.2024.2160p", Category: "holyarrs", ContentPath: "/data/dl/Dune.2024.2160p.mkv", Size: 20 << 20,
			Files: []File{{Name: "Dune.2024.2160p/Dune.2024.2160p.mkv", Size: 20 << 20}}},
		Job{ID: hCrossPath, Name: "Dune.2024.2160p [cross1]", Category: "holyarrs.cross", ContentPath: "/data/dl/Dune.2024.2160p.mkv", Size: 20 << 20},
		Job{ID: hCrossFiles, Name: "Dune.2024.2160p [cross2]", Category: "holyarrs.cross", ContentPath: "/data/dl2/Dune.2024.2160p", Size: 20 << 20,
			Files: []File{{Name: "Dune.Alt/Dune.2024.2160p.mkv", Size: 20 << 20}, {Name: "Dune.Alt/info.nfo", Size: 120}}},
		Job{ID: hOutside, Name: "Dune.2024.2160p [mine]", Category: "personal", ContentPath: "/data/dl/Dune.2024.2160p.mkv", Size: 20 << 20},
	)
	m.Engine = func(domain.Downloader) (Engine, error) { return me, nil }
	m.Forget(w.download(t, id).DownloaderID)

	m.MoveReplaced(context.Background(), replRoot, "Dune (2024)/Dune.mkv")

	want := map[string]bool{
		hash + "|holyarrs-old":        true,
		hCrossPath + "|holyarrs-old":  true,
		hCrossFiles + "|holyarrs-old": true,
	}
	if len(me.moves) != len(want) {
		t.Fatalf("expected %d moves, got %v", len(want), me.moves)
	}
	for _, mv := range me.moves {
		if !want[mv] {
			t.Fatalf("unexpected move %q", mv)
		}
	}
	if me.jobs[hOutside].Category != "personal" {
		t.Fatalf("outside category torrent moved: %q", me.jobs[hOutside].Category)
	}
}

func TestMoveReplacedCrossSeedWaitsForPartialSeasonPack(t *testing.T) {
	w, m, id, _ := replacedDownload(t, "Show/S01E01.mkv", "Show/S01E02.mkv")
	libraryFile(t, w, "Show/S01E01.mkv", "replaced")
	libraryFile(t, w, "Show/S01E02.mkv", "present")

	hCross := strings.Repeat("b", 40)
	me := newMultiMoveEngine(
		Job{ID: hash, Name: "Show.S01", Category: "holyarrs", ContentPath: "/data/dl/Show.S01", Size: 40 << 20},
		Job{ID: hCross, Name: "Show.S01 [cross]", Category: "holyarrs.cross", ContentPath: "/data/dl/Show.S01", Size: 40 << 20},
	)
	m.Engine = func(domain.Downloader) (Engine, error) { return me, nil }
	m.Forget(w.download(t, id).DownloaderID)

	// Only episode 1 replaced: neither primary nor cross-seed may move.
	m.MoveReplaced(context.Background(), replRoot, "Show/S01E01.mkv")
	if len(me.moves) != 0 {
		t.Fatalf("moved while S01E02 still present: %v", me.moves)
	}

	// Now episode 2 is replaced too: both primary and cross-seed move.
	if err := execSQL(w, `UPDATE files SET state = 'replaced' WHERE relative_path = 'Show/S01E02.mkv'`); err != nil {
		t.Fatal(err)
	}
	m.MoveReplaced(context.Background(), replRoot, "Show/S01E02.mkv")
	if len(me.moves) != 2 {
		t.Fatalf("expected primary + cross-seed to move, got %v", me.moves)
	}
}

func TestMoveReplacedAdoptedHardlinkAndRemotePathMap(t *testing.T) {
	w, m, id, _ := replacedDownload(t, "Other/Unrelated.mkv")
	dlDir := t.TempDir()
	libDir := t.TempDir()

	// Create a hardlinked movie file in dlDir and a renamed copy in libDir,
	// then stat and delete the Library file (simulating HoldingDays == 0).
	dlFile := filepath.Join(dlDir, "Arrival.2016.2160p.REMUX-GRP.mkv")
	if err := os.WriteFile(dlFile, make([]byte, 4096), 0o600); err != nil {
		t.Fatal(err)
	}
	libSub := filepath.Join(libDir, "Arrival (2016)")
	if err := os.MkdirAll(libSub, 0o700); err != nil {
		t.Fatal(err)
	}
	libFile := filepath.Join(libSub, "Arrival (2016) [2160p Remux].mkv")
	if err := os.Link(dlFile, libFile); err != nil {
		t.Fatal(err)
	}
	oldInfo, err := statKeep(libFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(libFile); err != nil {
		t.Fatal(err)
	}

	// Configure a Docker-style remote path mapping on the Downloader.
	pm, _ := json.Marshal([]domain.PathMap{{Theirs: "/remote/dl", Ours: dlDir}})
	if err := execSQL(w, fmt.Sprintf(`UPDATE downloaders SET path_map = '%s'`, string(pm))); err != nil {
		t.Fatal(err)
	}

	hAdopted := strings.Repeat("e", 40)
	hCross := strings.Repeat("f", 40)
	me := newMultiMoveEngine(
		Job{ID: hAdopted, Name: "Arrival.2016.2160p.REMUX-GRP.mkv", Category: "holyarrs",
			ContentPath: "/remote/dl/Arrival.2016.2160p.REMUX-GRP.mkv", Size: oldInfo.Size()},
		Job{ID: hCross, Name: "Arrival.2016.2160p.REMUX-GRP.mkv [cross]", Category: "holyarrs.cross",
			ContentPath: "/remote/dl/Arrival.2016.2160p.REMUX-GRP.mkv", Size: oldInfo.Size()},
	)
	m.Engine = func(domain.Downloader) (Engine, error) { return me, nil }
	m.Forget(w.download(t, id).DownloaderID)

	m.MoveReplacedFiles(context.Background(), []ReplacedFile{{
		Root: libDir,
		Rel:  "Arrival (2016)/Arrival (2016) [2160p Remux].mkv",
		Size: oldInfo.Size(),
		Info: oldInfo,
	}})

	if len(me.moves) != 2 {
		t.Fatalf("expected adopted torrent + cross-seed to move via PathMap + inode, got %v", me.moves)
	}
}

func TestMoveReplacedAdoptedSeasonPackWaitsForLastEpisode(t *testing.T) {
	w, m, id, _ := replacedDownload(t, "Other/Unrelated.mkv")
	dlDir := t.TempDir()
	libDir := t.TempDir()
	packDir := filepath.Join(dlDir, "Severance.S01")
	showDir := filepath.Join(libDir, "Severance")
	if err := os.MkdirAll(packDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(showDir, 0o700); err != nil {
		t.Fatal(err)
	}

	ep1DL := filepath.Join(packDir, "Severance.S01E01.mkv")
	ep2DL := filepath.Join(packDir, "Severance.S01E02.mkv")
	if err := os.WriteFile(ep1DL, make([]byte, 8192), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ep2DL, make([]byte, 9216), 0o600); err != nil {
		t.Fatal(err)
	}
	ep1Lib := filepath.Join(showDir, "S01E01.mkv")
	ep2Lib := filepath.Join(showDir, "S01E02.mkv")
	if err := os.Link(ep1DL, ep1Lib); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(ep2DL, ep2Lib); err != nil {
		t.Fatal(err)
	}

	// Point the seeded library_folder at libDir and insert ep2 as present.
	if err := execSQL(w, fmt.Sprintf(`UPDATE library_folders SET path = '%s'`, libDir)); err != nil {
		t.Fatal(err)
	}
	var titleID int64
	if err := w.s.Read().QueryRow(`SELECT title_id FROM versions LIMIT 1`).Scan(&titleID); err != nil {
		t.Fatal(err)
	}
	if err := execSQL(w, `INSERT INTO files (slot_ids, version_id, relative_path, size, added_at, origin, placed_by, role, state, created_at, created_by, updated_at, updated_by)
		SELECT '[]', id, 'Severance/S01E02.mkv', 9216, '2026-01-01T00:00:00Z', 'adopted', 'hardlink', 'main', 'present', '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}' FROM versions LIMIT 1`); err != nil {
		t.Fatal(err)
	}

	ep1Info, _ := statKeep(ep1Lib)
	_ = os.Remove(ep1Lib)

	hPack := strings.Repeat("a", 40)
	me := newMultiMoveEngine(Job{
		ID: hPack, Name: "Severance.S01.1080p", Category: "holyarrs",
		SavePath: dlDir, ContentPath: packDir, Size: 8192 + 9216,
		Files: []File{
			{Name: "Severance.S01/Severance.S01E01.mkv", Size: 8192},
			{Name: "Severance.S01/Severance.S01E02.mkv", Size: 9216},
		},
	})
	m.Engine = func(domain.Downloader) (Engine, error) { return me, nil }
	m.Forget(w.download(t, id).DownloaderID)

	// Replacing only ep1 must keep the adopted season pack in place.
	m.MoveReplacedFiles(context.Background(), []ReplacedFile{{
		Root: libDir, Rel: "Severance/S01E01.mkv", TitleID: titleID, Size: 8192, Info: ep1Info,
	}})
	if len(me.moves) != 0 {
		t.Fatalf("adopted season pack moved while S01E02 still present: %v", me.moves)
	}

	// Now replace ep2 too: the season pack moves.
	ep2Info, _ := statKeep(ep2Lib)
	_ = os.Remove(ep2Lib)
	if err := execSQL(w, `UPDATE files SET state = 'replaced' WHERE relative_path = 'Severance/S01E02.mkv'`); err != nil {
		t.Fatal(err)
	}
	m.MoveReplacedFiles(context.Background(), []ReplacedFile{{
		Root: libDir, Rel: "Severance/S01E02.mkv", TitleID: titleID, Size: 9216, Info: ep2Info,
	}})
	if len(me.moves) != 1 || me.moves[0] != hPack+"|holyarrs-old" {
		t.Fatalf("expected adopted season pack to move after last episode, got %v", me.moves)
	}
}

func TestMoveReplacedBigListSingleListCallAndRestartRetry(t *testing.T) {
	w, m, id, _ := replacedDownload(t, "Other/Unrelated.mkv")
	dlDir := t.TempDir()
	libDir := t.TempDir()

	// Seed 2,000 unrelated torrents plus 2 matching music-album torrents (primary + cross-seed).
	albumDir := filepath.Join(dlDir, "Daft.Punk.Discovery.FLAC")
	libAlbum := filepath.Join(libDir, "Daft Punk/Discovery")
	if err := os.MkdirAll(albumDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(libAlbum, 0o700); err != nil {
		t.Fatal(err)
	}
	var batch []ReplacedFile
	var albumFiles []File
	var totalSize int64
	for i := 1; i <= 3; i++ {
		sz := int64(4096 + i*512)
		totalSize += sz
		src := filepath.Join(albumDir, fmt.Sprintf("0%d - Track.flac", i))
		dst := filepath.Join(libAlbum, fmt.Sprintf("0%d - Track.flac", i))
		if err := os.WriteFile(src, make([]byte, sz), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Link(src, dst); err != nil {
			t.Fatal(err)
		}
		fi, _ := statKeep(dst)
		_ = os.Remove(dst)
		batch = append(batch, ReplacedFile{Root: libDir, Rel: fmt.Sprintf("Daft Punk/Discovery/0%d - Track.flac", i), Size: sz, Info: fi})
		albumFiles = append(albumFiles, File{Name: fmt.Sprintf("Daft.Punk.Discovery.FLAC/0%d - Track.flac", i), Size: sz})
	}

	jobs := make([]Job, 0, 2002)
	for i := 0; i < 2000; i++ {
		jobs = append(jobs, Job{
			ID:          fmt.Sprintf("%040x", i+10),
			Name:        fmt.Sprintf("Unrelated.Movie.%d.1080p", i),
			Category:    "holyarrs",
			ContentPath: fmt.Sprintf("/other/unrelated/%d.mkv", i),
			Size:        int64(100<<20) + int64(i),
		})
	}
	h1 := strings.Repeat("1", 40)
	h2 := strings.Repeat("2", 40)
	jobs = append(jobs,
		Job{ID: h1, Name: "Daft.Punk.Discovery.FLAC", Category: "holyarrs", SavePath: dlDir, ContentPath: albumDir, Size: totalSize, Files: albumFiles},
		Job{ID: h2, Name: "Daft.Punk.Discovery.FLAC [cross]", Category: "holyarrs.cross", SavePath: dlDir, ContentPath: albumDir, Size: totalSize, Files: albumFiles},
	)

	me := newMultiMoveEngine(jobs...)
	me.failHash[h2] = errors.New("temporary qbit error")
	m.Engine = func(domain.Downloader) (Engine, error) { return me, nil }
	m.Forget(w.download(t, id).DownloaderID)

	// First pass: 1 List() call for all 3 tracks; h1 moves, h2 fails.
	m.MoveReplacedFiles(context.Background(), batch)
	if me.listCalls != 1 {
		t.Fatalf("expected exactly 1 List() call for 3-track batch, got %d", me.listCalls)
	}
	if me.getCalls > 2 {
		t.Fatalf("expected <= 2 Get() calls across 2,002 torrents, got %d", me.getCalls)
	}
	if len(me.moves) != 1 || me.moves[0] != h1+"|holyarrs-old" {
		t.Fatalf("expected only h1 moved on first pass, got %v", me.moves)
	}

	// Retry after restart: h1 is already in holyarrs-old (skipped), h2 now moves.
	delete(me.failHash, h2)
	m.MoveReplacedFiles(context.Background(), batch)
	if len(me.moves) != 2 || me.moves[1] != h2+"|holyarrs-old" {
		t.Fatalf("expected retry to move only h2, got %v", me.moves)
	}
}

// statKeep stats p the way the importer does (through os.OpenRoot), which
// reads the file's identity at once, so os.SameFile still works after p is
// deleted. A plain os.Stat reads it lazily on Windows.
func statKeep(p string) (os.FileInfo, error) {
	r, err := os.OpenRoot(filepath.Dir(p))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return r.Stat(filepath.Base(p))
}

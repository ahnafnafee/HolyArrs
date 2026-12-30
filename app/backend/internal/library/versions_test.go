package library

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
)

func fourKRules(t *testing.T, s *database.Store) int64 {
	t.Helper()
	var id int64
	if err := s.Read().QueryRow("SELECT id FROM pick_rules WHERE name = ?", mediafiles.FourKName).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func versionsOf(t *testing.T, s *database.Store, titleID int64) []mediafiles.Version {
	t.Helper()
	vs, err := database.Select[mediafiles.Version](context.Background(), s.Read(), "versions", "title_id = ? ORDER BY id", titleID)
	if err != nil {
		t.Fatal(err)
	}
	return vs
}

func TestAddMovieWithHDAnd4KVersions(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	hd, uhd := addFolder(t, s), addFolder(t, s)
	pr4k := fourKRules(t, s)
	id, err := AddMovie(ctx, s, dune, AddOptions{LibraryFolderID: hd.ID,
		MoreVersions: []VersionInput{{Label: "4K", PickRulesID: pr4k, LibraryFolderID: uhd.ID}}}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	vs, sl := versionsOf(t, s, id), slotsOf(t, s, id)
	if len(vs) != 2 || len(sl) != 2 {
		t.Fatalf("versions %+v slots %+v", vs, sl)
	}
	if !vs[0].IsMain || vs[1].IsMain || vs[1].Label != "4K" || vs[1].PickRulesID != pr4k || vs[1].LibraryFolderID != uhd.ID ||
		vs[1].FolderName != vs[0].FolderName {
		t.Fatalf("versions %+v", vs)
	}
	if sl[0].ItemID != sl[1].ItemID || sl[1].VersionID != vs[1].ID || sl[1].State != mediafiles.SlotWanted {
		t.Fatalf("slots %+v", sl)
	}
}

func TestAddVersionRules(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	lf := addFolder(t, s)
	pr4k := fourKRules(t, s)
	id, err := AddMovie(ctx, s, future, AddOptions{}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	// Same Library folder: the 4K copy gets its own folder name.
	v, err := AddVersion(ctx, s, id, VersionInput{Label: "4K", PickRulesID: pr4k, LibraryFolderID: lf.ID}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if v.FolderName != "The Lantern Keepers (2027) [4K]" || v.IsMain {
		t.Fatalf("version %+v", v)
	}
	sl := slotsOf(t, s, id)
	if len(sl) != 2 || sl[1].State != mediafiles.SlotNotOutYet {
		t.Fatalf("slots %+v", sl) // the gate is the Title's, so the new Slot waits too
	}
	if _, err := AddVersion(ctx, s, id, VersionInput{Label: "4k", LibraryFolderID: lf.ID}, nil, now, domain.System); !errors.Is(err, ErrVersionLabel) {
		t.Fatalf("same label: %v", err)
	}
	if _, err := AddVersion(ctx, s, id, VersionInput{Label: " "}, nil, now, domain.System); !errors.Is(err, ErrVersionLabel) {
		t.Fatalf("empty label: %v", err)
	}
	if _, err := AddVersion(ctx, s, id, VersionInput{Label: "x", PickRulesID: 999}, nil, now, domain.System); !errors.Is(err, ErrNoPickRules) {
		t.Fatalf("bad rules: %v", err)
	}
	if _, err := AddVersion(ctx, s, 999, VersionInput{Label: "x"}, nil, now, domain.System); !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("no title: %v", err)
	}

	// Editing one Version leaves the other alone; the title-wide edit changes only the main one.
	ge := versionsOf(t, s, id)[0].PickRulesID
	keep := false
	if _, err := EditVersion(ctx, s, id, v.ID, VersionChange{PickRulesID: &ge, KeepUpToDate: &keep}, domain.System); err != nil {
		t.Fatal(err)
	}
	vs := versionsOf(t, s, id)
	if vs[1].PickRulesID != ge || vs[1].KeepUpToDate || !vs[0].KeepUpToDate {
		t.Fatalf("after edit %+v", vs)
	}
	svc := &Service{Store: s, Now: func() time.Time { return now }}
	if _, err := svc.Edit(ctx, id, TitleChange{PickRulesID: &pr4k}, false, domain.System); err != nil {
		t.Fatal(err)
	}
	vs = versionsOf(t, s, id)
	if vs[0].PickRulesID != pr4k || vs[1].PickRulesID != ge {
		t.Fatalf("title edit should change only the main Version: %+v", vs)
	}
}

func TestVersionDownloaderRoutingCanBeSetAndCleared(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	hd, uhd := addFolder(t, s), addFolder(t, s)
	var downloaderID int64
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		d := &domain.Downloader{Name: "Version qBittorrent", Adapter: "qbittorrent", Protocol: "torrent",
			URL: "http://127.0.0.1:8080", Category: "movies-4k", Priority: 1,
			PathMap: []domain.PathMap{}, AfterImport: "leave", State: "ok", AllowLocal: true}
		_, err := database.Insert(tx, "downloaders", d, domain.System)
		downloaderID = d.ID
		return err
	}); err != nil {
		t.Fatal(err)
	}

	id, err := AddMovie(ctx, s, dune, AddOptions{LibraryFolderID: hd.ID,
		MoreVersions: []VersionInput{{Label: "4K", LibraryFolderID: uhd.ID, DownloaderID: &downloaderID}}},
		nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	vs := versionsOf(t, s, id)
	if len(vs) != 2 || vs[1].DownloaderID == nil || *vs[1].DownloaderID != downloaderID {
		t.Fatalf("Version route was not saved: %+v", vs)
	}

	automatic := int64(0)
	if _, err := EditVersion(ctx, s, id, vs[1].ID, VersionChange{DownloaderID: &automatic}, domain.System); err != nil {
		t.Fatal(err)
	}
	vs = versionsOf(t, s, id)
	if vs[1].DownloaderID != nil {
		t.Fatalf("zero should clear the Version route, got %v", *vs[1].DownloaderID)
	}
}

func TestVersionDownloaderRejectsUnknownOrRemovedDownloaders(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	lf := addFolder(t, s)
	titleID, err := AddMovie(ctx, s, future, AddOptions{}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}

	missing := int64(987654)
	if _, err := AddVersion(ctx, s, titleID, VersionInput{Label: "4K", LibraryFolderID: lf.ID, DownloaderID: &missing}, nil, now, domain.System); !errors.Is(err, ErrVersionDownloader) {
		t.Fatalf("unknown Downloader: %v", err)
	}

	var removedID int64
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		d := &domain.Downloader{Name: "Removed qBittorrent", Adapter: "qbittorrent", Protocol: "torrent",
			URL: "http://127.0.0.1:8081", Category: "movies-4k", Priority: 1,
			PathMap: []domain.PathMap{}, AfterImport: "leave", State: "disabled", AllowLocal: true, Removed: true}
		_, err := database.Insert(tx, "downloaders", d, domain.System)
		removedID = d.ID
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := AddVersion(ctx, s, titleID, VersionInput{Label: "4K", LibraryFolderID: lf.ID, DownloaderID: &removedID}, nil, now, domain.System); !errors.Is(err, ErrVersionDownloader) {
		t.Fatalf("removed Downloader: %v", err)
	}
}

func TestRemoveVersion(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	lf := addFolder(t, s)
	id, _ := AddMovie(ctx, s, dune, AddOptions{MoreVersions: []VersionInput{{Label: "4K", LibraryFolderID: lf.ID}}}, nil, now, domain.System)
	vs := versionsOf(t, s, id)
	if err := RemoveVersion(ctx, s, id, vs[0].ID, domain.System); !errors.Is(err, ErrMainVersion) {
		t.Fatalf("main: %v", err)
	}
	if err := RemoveVersion(ctx, s, 999, vs[1].ID, domain.System); !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("wrong title: %v", err)
	}
	if err := RemoveVersion(ctx, s, id, vs[1].ID, domain.System); err != nil {
		t.Fatal(err)
	}
	if len(versionsOf(t, s, id)) != 1 || len(slotsOf(t, s, id)) != 1 {
		t.Fatal("4K Version or its Slot is still there")
	}
}

func TestRemoveVersionRefusesWhileBusy(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	lf := addFolder(t, s)
	id, _ := AddMovie(ctx, s, dune, AddOptions{MoreVersions: []VersionInput{{Label: "4K", LibraryFolderID: lf.ID}}}, nil, now, domain.System)
	v := versionsOf(t, s, id)[1]
	exec := func(q string, args ...any) {
		t.Helper()
		if err := s.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec(q, args...); return err }); err != nil {
			t.Fatal(err)
		}
	}
	// A Slot downloading: refused.
	exec("UPDATE slots SET state = 'downloading' WHERE version_id = ?", v.ID)
	if err := RemoveVersion(ctx, s, id, v.ID, domain.System); !errors.Is(err, ErrVersionBusy) {
		t.Fatalf("downloading: %v", err)
	}
	exec("UPDATE slots SET state = 'wanted' WHERE version_id = ?", v.ID)
	// A file that is missing (it may come back): refused.
	exec(`INSERT INTO files (created_at, created_by, updated_at, updated_by, version_id, relative_path, added_at, origin, placed_by, state)
		VALUES ('2026-01-01T00:00:00Z', 'system', '2026-01-01T00:00:00Z', 'system', ?, 'a.mkv', '2026-01-01T00:00:00Z', 'imported', 'move', 'missing')`, v.ID)
	if err := RemoveVersion(ctx, s, id, v.ID, domain.System); !errors.Is(err, ErrVersionHasFiles) {
		t.Fatalf("missing file: %v", err)
	}
	// Only gone or replaced files: removed.
	exec("UPDATE files SET state = 'gone' WHERE version_id = ?", v.ID)
	if err := RemoveVersion(ctx, s, id, v.ID, domain.System); err != nil {
		t.Fatal(err)
	}
}

// A download hands-off mode is done with holds no Version, also once the
// mode is off again; nothing of it lands afterwards.
func TestRemoveVersionAfterHandsOffDownload(t *testing.T) {
	for _, state := range []string{"finished", "seeding"} {
		for _, stillOn := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, mode still on %v", state, stillOn), func(t *testing.T) {
				s := open(t)
				ctx := context.Background()
				lf := addFolder(t, s)
				id, _ := AddMovie(ctx, s, dune, AddOptions{MoreVersions: []VersionInput{{Label: "4K", LibraryFolderID: lf.ID}}}, nil, now, domain.System)
				v := versionsOf(t, s, id)[1]
				var dlID int64
				exec := func(q string, args ...any) {
					t.Helper()
					if err := s.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec(q, args...); return err }); err != nil {
						t.Fatal(err)
					}
				}
				var slotID int64
				if err := s.Read().QueryRow("SELECT id FROM slots WHERE version_id = ?", v.ID).Scan(&slotID); err != nil {
					t.Fatal(err)
				}
				if err := s.Write(ctx, func(tx *sql.Tx) error {
					box := &domain.Downloader{Name: "box", Protocol: "torrent", Adapter: "qbittorrent", URL: "http://127.0.0.1:1", AfterImport: "leave", State: "ok"}
					drID, err := database.Insert(tx, "downloaders", box, domain.System)
					if err != nil {
						return err
					}
					d := &domain.Download{DownloaderID: drID, SlotIDs: []int64{slotID}, ExternalID: "abc", State: state, StartedBy: domain.System}
					dlID, err = database.Insert(tx, "downloads", d, domain.System)
					return err
				}); err != nil {
					t.Fatal(err)
				}
				exec("UPDATE slots SET state = 'downloading', active_download_id = ? WHERE version_id = ?", dlID, v.ID)
				handsOff := func(on bool) {
					t.Helper()
					if err := parts.SetHandsOff(ctx, s, nil, on, domain.System); err != nil {
						t.Fatal(err)
					}
				}
				busy := func(when string) {
					t.Helper()
					if err := RemoveVersionByHand(ctx, s, id, v.ID, domain.System); !errors.Is(err, ErrVersionBusy) {
						t.Fatalf("%s: %v", when, err)
					}
				}
				handsOff(true)
				busy("finished, not looked at yet")
				im := &importer.Importer{Store: s}
				if _, err := im.Import(ctx, dlID, false, domain.System); err != nil {
					t.Fatal(err)
				}
				exec("UPDATE downloads SET state = 'downloading' WHERE id = ?", dlID)
				busy("downloading again")
				exec("UPDATE downloads SET state = ? WHERE id = ?", state, dlID)
				for _, slot := range []string{"importing", "needs_a_decision"} {
					exec("UPDATE slots SET state = ? WHERE version_id = ?", slot, v.ID)
					busy(slot)
				}
				exec("UPDATE slots SET state = 'in_library' WHERE version_id = ?", v.ID)
				handsOff(stillOn)
				if err := RemoveVersionByHand(ctx, s, id, v.ID, domain.System); err != nil {
					t.Fatal(err)
				}
				handsOff(false)
				if _, err := im.Import(ctx, dlID, false, domain.System); err == nil {
					t.Fatal("the removed Version's download was imported")
				}
			})
		}
	}
}

func TestVersionCategory(t *testing.T) {
	for in, want := range map[string]string{"": "", "  movies-4k ": "movies-4k", "Movies 4K": "Movies 4K"} {
		if got, err := versionCategory(in); err != nil || got != want {
			t.Errorf("%q: %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"*", "a\nb", strings.Repeat("x", 65), "tv/4k", `a\\b`} {
		if _, err := versionCategory(in); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
}

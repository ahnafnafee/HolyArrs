package library

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Only a download that is coming, an import that began and did not end, or a
// Slot waiting for a person holds a Version.
func TestVersionIdleWithFinishedDownload(t *testing.T) {
	const why = mediafiles.HandsOffDownloadedWhy
	for _, c := range []struct {
		name, slot, reason, dl, imp string
		holds, busy                 bool
	}{
		{"hands-off, as marked", "in_library", why, "finished", "", false, false},
		{"hands-off, then adopted", "in_library", "adopted an existing copy", "seeding", "", false, false},
		{"hands-off, then adopted below good enough", "better_wanted", "adopted below good enough, so a better copy is sought", "seeding", "", false, false},
		{"hands-off, then file deleted", "wanted", "its file was deleted", "seeding", "", false, false},
		{"card, no import record", "needs_a_decision", why, "finished", "", true, true},
		{"searched again from its card", "searching", "", "finished", "", true, true},
		{"stopped on its card", "wanted", "", "finished", "", true, false},
		{"searching, nothing held", "searching", "", "finished", "", false, false},
		{"card, waiting import", "needs_a_decision", "x", "finished", "waiting_for_you", true, true},
		{"import being placed", "in_library", "x", "finished", "placing", false, true},
		{"pack that owes this one", "wanted", "x", "finished", "partly_done", false, true},
		{"failed import", "wanted", "x", "finished", "failed", false, true},
		{"finished, not looked at", "downloading", "", "finished", "", true, true},
		{"importing", "importing", "", "finished", "", true, true},
		{"new grab", "chosen", why, "finished", "", false, true},
		{"still coming", "in_library", why, "downloading", "", false, true},
		{"paused", "in_library", why, "paused", "", false, true},
		{"normal import", "in_library", "x", "seeding", "done", false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := open(t)
			ctx := context.Background()
			lf := addFolder(t, s)
			id, _ := AddMovie(ctx, s, dune, AddOptions{MoreVersions: []VersionInput{{Label: "4K", LibraryFolderID: lf.ID}}}, nil, now, domain.System)
			v := versionsOf(t, s, id)[1]
			finishedDownload(t, s, v.ID, c.dl, c.imp, c.slot, c.reason, c.holds)
			err := versionIdle(ctx, s.Read(), v.ID)
			if c.busy != errors.Is(err, ErrVersionBusy) || !c.busy && err != nil {
				t.Fatalf("want busy %v, got %v", c.busy, err)
			}
		})
	}
}

// finishedDownload gives a Version's Slot a download in state dl, with an import
// in state imp unless that is empty.
func finishedDownload(t *testing.T, s *database.Store, version int64, dl, imp, slot, reason string, holds bool) (dlID int64) {
	t.Helper()
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		var sid int64
		if err := tx.QueryRow("SELECT id FROM slots WHERE version_id = ?", version).Scan(&sid); err != nil {
			return err
		}
		box := &domain.Downloader{Name: "box", Protocol: "torrent", Adapter: "qbittorrent", URL: "http://127.0.0.1:1", AfterImport: "leave", State: "ok"}
		dr, err := database.Insert(tx, "downloaders", box, domain.System)
		if err != nil {
			return err
		}
		if dlID, err = database.Insert(tx, "downloads", &domain.Download{DownloaderID: dr, SlotIDs: []int64{sid}, ExternalID: "x", State: dl, StartedBy: domain.System}, domain.System); err != nil {
			return err
		}
		if imp != "" {
			if _, err := database.Insert(tx, "imports", &mediafiles.Import{DownloadID: &dlID, Kind: "movie", Mode: "auto", State: imp, Plan: []mediafiles.PlanStep{}, Result: []mediafiles.PlaceResult{}}, domain.System); err != nil {
				return err
			}
		}
		var act any
		if holds {
			act = dlID
		}
		_, err = tx.Exec("UPDATE slots SET state = ?, last_reason = ?, active_download_id = ? WHERE id = ?", slot, reason, act, sid)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return dlID
}

// Another program files the hands-off download into the Library folder, the
// mode goes off, and the person deletes that copy and then removes the Version.
func TestDeleteThenRemoveVersionAfterHandsOff(t *testing.T) {
	svc, s, lf, id, vs, fs := twoCopyWorld(t)
	ctx := context.Background()
	runSQL(t, s, "UPDATE slots SET file_id = NULL WHERE version_id = ?", vs[1].ID)
	d := finishedDownload(t, s, vs[1].ID, "seeding", "", "downloading", "", true)
	if err := parts.SetHandsOff(ctx, s, nil, true, domain.System); err != nil {
		t.Fatal(err)
	}
	im := &importer.Importer{Store: s}
	if _, err := im.Import(ctx, d, false, domain.System); err != nil {
		t.Fatal(err)
	}
	if err := parts.SetHandsOff(ctx, s, nil, false, domain.System); err != nil {
		t.Fatal(err)
	}
	runSQL(t, s, "UPDATE slots SET file_id = ?, last_reason = 'adopted an existing copy' WHERE version_id = ?", fs[1].ID, vs[1].ID)
	if _, err := svc.StopVersion(ctx, id, vs[1].ID, RemoveChoice{DeleteFiles: true}, true, domain.System); err != nil {
		t.Errorf("delete the 4K files: %v", err)
		return
	}
	if onDisk(lf, fs[1].RelativePath) || !onDisk(lf, fs[0].RelativePath) {
		t.Error("only the 4K file should leave")
	}
	if err := RemoveVersionAsked(ctx, s, id, vs[1].ID, true, domain.System); err != nil {
		t.Errorf("then remove the Version: %v", err)
	}
	if _, err := im.Import(ctx, d, false, domain.System); err == nil {
		t.Error("the old download was imported")
	}
}

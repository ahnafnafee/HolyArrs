package downloads

import (
	"context"
	"database/sql"
	"fmt"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A download on two Slots that is retried for one of them is still the last
// try of the other, so it stays a problem (#2456).
func TestDownloadsViewFailedPackPartlyRetried(t *testing.T) {
	t.Parallel()
	x := seed41(t, mediafiles.SlotNeedsADecision, "failed")
	owner := webserver.Caller{UserID: 1, Role: webserver.RoleOwner, Via: "session"}
	var dl1, s1, client int64
	if err := x.s.Read().QueryRow(`SELECT id, downloader_id FROM downloads LIMIT 1`).Scan(&dl1, &client); err != nil {
		t.Fatal(err)
	}
	if err := x.s.Read().QueryRow(`SELECT id FROM slots LIMIT 1`).Scan(&s1); err != nil {
		t.Fatal(err)
	}
	var s2 int64
	err := x.s.Write(context.Background(), func(tx *sql.Tx) error {
		var title, item, pr, lf int64
		if err := tx.QueryRow(`SELECT v.title_id, s.item_id, v.pick_rules_id, v.library_folder_id FROM slots s JOIN versions v ON v.id = s.version_id WHERE s.id = ?`, s1).Scan(&title, &item, &pr, &lf); err != nil {
			return err
		}
		ver := &mediafiles.Version{TitleID: title, Label: "4K", PickRulesID: pr, LibraryFolderID: lf, FolderName: "Salt Choir 4K", KeepUpToDate: true}
		if _, err := database.Insert(tx, "versions", ver, domain.System); err != nil {
			return err
		}
		sl := &mediafiles.Slot{ItemID: item, VersionID: ver.ID, State: mediafiles.SlotNeedsADecision}
		if _, err := database.Insert(tx, "slots", sl, domain.System); err != nil {
			return err
		}
		s2 = sl.ID
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	exec41(t, x.s, `UPDATE downloads SET slot_ids = ? WHERE id = ?`, fmt.Sprintf("[%d,%d]", s1, s2), dl1)
	exec41(t, x.s, `UPDATE slots SET active_download_id = ? WHERE id = ?`, dl1, s2)
	// A newer try for the first Slot only, which failed too.
	exec41(t, x.s, `INSERT INTO downloads (downloader_id, external_id, slot_ids, state, started_by, created_at, created_by, updated_at, updated_by)
		VALUES (?, 'ext-2', ?, 'failed', '{"id":1,"kind":"user"}', '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}')`, client, fmt.Sprintf("[%d]", s1))
	var dl2 int64
	if err := x.s.Read().QueryRow(`SELECT MAX(id) FROM downloads`).Scan(&dl2); err != nil {
		t.Fatal(err)
	}
	exec41(t, x.s, `UPDATE slots SET active_download_id = ? WHERE id = ?`, dl2, s1)
	rows := map[int64]DownloadRow{}
	for _, r := range viewAs(t, x, owner) {
		rows[r.ID] = r
	}
	if rows[dl1].Replaced {
		t.Fatalf("pack still holds the second Slot, must stay a problem: %+v", rows[dl1])
	}
	if rows[dl2].Replaced {
		t.Fatalf("newest try must stay a problem: %+v", rows[dl2])
	}
	// Once the second Slot is retried too, the pack is replaced.
	exec41(t, x.s, `UPDATE slots SET active_download_id = ? WHERE id = ?`, dl2, s2)
	exec41(t, x.s, `UPDATE downloads SET slot_ids = ? WHERE id = ?`, fmt.Sprintf("[%d,%d]", s1, s2), dl2)
	rows = map[int64]DownloadRow{}
	for _, r := range viewAs(t, x, owner) {
		rows[r.ID] = r
	}
	if !rows[dl1].Replaced {
		t.Fatalf("every Slot retried: pack must be replaced: %+v", rows[dl1])
	}
}

// ?client= reads one Downloader's rows, but a newer try on another
// Downloader still replaces the old one when the Slot no longer points at
// either (its Downloader was removed), so the row does not flip (#2456).
func TestDownloadsViewFailedNewerTryOtherClient(t *testing.T) {
	t.Parallel()
	x := seed41(t, mediafiles.SlotNeedsADecision, "failed")
	owner := webserver.Caller{UserID: 1, Role: webserver.RoleOwner, Via: "session"}
	var dl1, s1, client int64
	if err := x.s.Read().QueryRow(`SELECT id, downloader_id FROM downloads LIMIT 1`).Scan(&dl1, &client); err != nil {
		t.Fatal(err)
	}
	if err := x.s.Read().QueryRow(`SELECT id FROM slots LIMIT 1`).Scan(&s1); err != nil {
		t.Fatal(err)
	}
	exec41(t, x.s, `INSERT INTO downloaders (id, name, adapter, protocol, url, created_at, created_by, updated_at, updated_by)
		VALUES (99, 'qb2', 'qbittorrent', 'torrent', 'http://127.0.0.1:9999', '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}')`)
	exec41(t, x.s, `INSERT INTO downloads (downloader_id, external_id, slot_ids, state, started_by, created_at, created_by, updated_at, updated_by)
		VALUES (99, 'ext-2', ?, 'failed', '{"id":1,"kind":"user"}', '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}')`, fmt.Sprintf("[%d]", s1))
	exec41(t, x.s, `UPDATE slots SET active_download_id = NULL WHERE id = ?`, s1)
	full := map[int64]DownloadRow{}
	for _, r := range viewAs(t, x, owner) {
		full[r.ID] = r
	}
	if !full[dl1].Replaced {
		t.Fatalf("full view: old try must be replaced: %+v", full[dl1])
	}
	one := viewAt(t, x, owner, fmt.Sprintf("/api/v1/downloads/view?client=%d", client))
	if len(one) != 1 || !one[0].Replaced {
		t.Fatalf("?client= view must agree with the full view: %+v", one)
	}
	// A newer try a person removed (cleaned) does not count: the list does not show it.
	exec41(t, x.s, `UPDATE downloads SET state = 'cleaned', cleaned_at = updated_at WHERE downloader_id = 99`)
	if r := viewAt(t, x, owner, fmt.Sprintf("/api/v1/downloads/view?client=%d", client)); len(r) != 1 || r[0].Replaced {
		t.Fatalf("removed newer try: old one is the problem again: %+v", r)
	}
	if r := viewAs(t, x, owner); len(r) != 1 || r[0].Replaced {
		t.Fatalf("removed newer try, full view: %+v", r)
	}
}

// A Slot can still point at a newer try a person removed; the old failed try
// is then the only one left and stays a problem (#2456).
func TestDownloadsViewFailedNewerTryRemoved(t *testing.T) {
	t.Parallel()
	x := seed41(t, mediafiles.SlotNeedsADecision, "failed")
	owner := webserver.Caller{UserID: 1, Role: webserver.RoleOwner, Via: "session"}
	var dl1, s1, client int64
	if err := x.s.Read().QueryRow(`SELECT id, downloader_id FROM downloads LIMIT 1`).Scan(&dl1, &client); err != nil {
		t.Fatal(err)
	}
	if err := x.s.Read().QueryRow(`SELECT id FROM slots LIMIT 1`).Scan(&s1); err != nil {
		t.Fatal(err)
	}
	exec41(t, x.s, `INSERT INTO downloads (downloader_id, external_id, slot_ids, state, started_by, created_at, created_by, updated_at, updated_by, cleaned_at)
		VALUES (?, 'ext-2', ?, 'cleaned', '{"id":1,"kind":"user"}', '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z')`, client, fmt.Sprintf("[%d]", s1))
	exec41(t, x.s, `UPDATE slots SET active_download_id = (SELECT MAX(id) FROM downloads) WHERE id = ?`, s1)
	if r := viewAs(t, x, owner); len(r) != 1 || r[0].ID != dl1 || r[0].Replaced {
		t.Fatalf("only live try must stay a problem: %+v", r)
	}
}

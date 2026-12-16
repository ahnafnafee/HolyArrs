package downloads

import (
	"context"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// The page's own rows are the newest 100 live downloads. Cleaned rows are
// not on the page, so they must not take a place in that window and make a
// live own row look like an outside one in a live patch.
func TestOwnRowsUsesTheViewsLiveWindow(t *testing.T) {
	t.Parallel()
	x := seed41(t, mediafiles.SlotDownloading, "downloading")
	var did int64
	if err := x.s.Read().QueryRow("SELECT downloader_id FROM downloads WHERE id = ?", x.dlID).Scan(&did); err != nil {
		t.Fatal(err)
	}
	// 100 newer cleaned rows fill an unfiltered newest-100 window.
	exec41(t, x.s, `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 100)
		INSERT INTO downloads (id, created_at, created_by, updated_at, updated_by, downloader_id, external_id, state, started_by)
		SELECT 1000 + i, 't', '{}', 't', '{}', ?, 'dead' || printf('%03d', i), 'cleaned', '{}' FROM n`, did)
	var ext string
	if err := x.s.Read().QueryRow("SELECT lower(external_id) FROM downloads WHERE id = ?", x.dlID).Scan(&ext); err != nil {
		t.Fatal(err)
	}
	key := LiveKey(did, ext)
	own := x.dl.ownRows(context.Background(), did, []string{ext}, false)
	if !own.keys[key] {
		t.Fatalf("the live row is on the page, but ownRows left it out: %+v", own.keys)
	}
}

// DownloadsView keeps every open download on the page however old, so live
// patches must treat an older active or slot-held download as an own row too,
// while still leaving older finished history outside the 100-row window.
func TestOwnRowsKeepsOldOpenDownloads(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		slotState mediafiles.SlotState
		dlState   string
		wantOwn   bool
	}{
		{name: "old_downloading", slotState: mediafiles.SlotDownloading, dlState: "downloading", wantOwn: true},
		{name: "old_importing_slot", slotState: mediafiles.SlotImporting, dlState: "finished", wantOwn: true},
		{name: "old_needs_decision_slot", slotState: mediafiles.SlotNeedsADecision, dlState: "finished", wantOwn: true},
		{name: "old_finished_history", slotState: mediafiles.SlotInLibrary, dlState: "finished", wantOwn: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			x := seed41(t, tc.slotState, tc.dlState)
			var did int64
			if err := x.s.Read().QueryRow("SELECT downloader_id FROM downloads WHERE id = ?", x.dlID).Scan(&did); err != nil {
				t.Fatal(err)
			}
			// 100 newer finished rows push the seeded row past the 100-row history window.
			exec41(t, x.s, `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 100)
				INSERT INTO downloads (id, created_at, created_by, updated_at, updated_by, downloader_id, external_id, state, started_by)
				SELECT 1000 + i, 't', '{}', 't', '{}', ?, 'fin' || printf('%03d', i), 'finished', '{}' FROM n`, did)
			var ext string
			if err := x.s.Read().QueryRow("SELECT lower(external_id) FROM downloads WHERE id = ?", x.dlID).Scan(&ext); err != nil {
				t.Fatal(err)
			}
			key := LiveKey(did, ext)
			own := x.dl.ownRows(context.Background(), did, []string{ext}, false)
			if got := own.keys[key]; got != tc.wantOwn {
				t.Fatalf("%s: own.keys[%q] = %v, want %v", tc.name, key, got, tc.wantOwn)
			}
		})
	}
}

// A Downloader may answer with an id in another case than the stored one
// (rTorrent says hashes in capitals); the row is still an own row.
func TestOwnRowsMatchesIdsInAnyCase(t *testing.T) {
	t.Parallel()
	x := seed41(t, mediafiles.SlotDownloading, "downloading")
	var did int64
	var ext string
	if err := x.s.Read().QueryRow("SELECT downloader_id, external_id FROM downloads WHERE id = ?", x.dlID).Scan(&did, &ext); err != nil {
		t.Fatal(err)
	}
	for _, said := range []string{strings.ToUpper(ext), strings.ToLower(ext)} {
		own := x.dl.ownRows(context.Background(), did, []string{said}, false)
		if !own.keys[LiveKey(did, said)] {
			t.Fatalf("client said %q for stored %q, ownRows left it out", said, ext)
		}
	}
	if own := x.dl.ownRows(context.Background(), did, nil, false); len(own.keys) != 0 {
		t.Fatalf("nothing moved, but ownRows found %v", own.keys)
	}
}

// A member who asked for the title still gets an old open download's live
// numbers when 100 newer finished rows sit above it.
func TestOwnRowsFindsWhoAskedForAnOldOpenDownload(t *testing.T) {
	t.Parallel()
	x := seed41(t, mediafiles.SlotDownloading, "downloading")
	exec41(t, x.s, `INSERT INTO users (id, created_at, created_by, updated_at, updated_by, name, role, password_hash) VALUES
		(1, 't', '{}', 't', '{}', 'owner', 'owner', 'x'), (2, 't', '{}', 't', '{}', 'ana', 'member', 'x')`)
	exec41(t, x.s, `INSERT INTO asks (id, created_at, created_by, updated_at, updated_by, kind, tmdb_id, name, state, title_id, asked_by, asked_at)
		SELECT 1, 't', '{}', 't', '{}', 'movie', '1', 'Salt Choir', 'approved', t.id, 2, 't' FROM titles t LIMIT 1`)
	exec41(t, x.s, `INSERT INTO ask_people (ask_id, user_id, asked_at) VALUES (1, 2, 't')`)
	var did int64
	var ext string
	if err := x.s.Read().QueryRow("SELECT downloader_id, external_id FROM downloads WHERE id = ?", x.dlID).Scan(&did, &ext); err != nil {
		t.Fatal(err)
	}
	exec41(t, x.s, `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 100)
		INSERT INTO downloads (id, created_at, created_by, updated_at, updated_by, downloader_id, external_id, state, started_by)
		SELECT 1000 + i, 't', '{}', 't', '{}', ?, 'fin' || printf('%03d', i), 'finished', '{}' FROM n`, did)
	said := strings.ToUpper(ext)
	own := x.dl.ownRows(context.Background(), did, []string{said}, true)
	k := LiveKey(did, said)
	if !own.keys[k] || !own.users[k][2] {
		t.Fatalf("own=%v users=%v, want the row and member 2", own.keys[k], own.users[k])
	}
}

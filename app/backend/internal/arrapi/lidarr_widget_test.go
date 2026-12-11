package arrapi

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The Lidarr side counts and lists the way Lidarr does: one queue row per
// album in a download, missing albums newest release first, and only albums
// that are kept up to date, released and short of a track.
func TestLidarrSide_AlbumsAsLidarrCountsThem(t *testing.T) {
	r := newPinRig(t)
	srv := Lidarr(Deps{Store: r.st, Now: func() time.Time { return pinClock }})
	artist := r.exec(`INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, metadata_source, why_added, keep_up_to_date)
		VALUES (?, '{}', ?, '{}', 'artist', 'A Band', 'a band', 'local', 'import', 1)`, pinStamp, pinStamp)
	version := r.exec(`INSERT INTO versions (created_at, created_by, updated_at, updated_by, title_id, label, pick_rules_id, library_folder_id, folder_name, is_main)
		VALUES (?, '{}', ?, '{}', ?, 'Main', ?, ?, 'A Band', 1)`, pinStamp, pinStamp, artist, r.rules, r.folder)
	album := func(name, date string, keep int, state string) []int64 {
		p := r.exec(`INSERT INTO parts (created_at, created_by, updated_at, updated_by, title_id, kind, name, included, keep_up_to_date, release_date)
			VALUES (?, '{}', ?, '{}', ?, 'album', ?, 1, ?, ?)`, pinStamp, pinStamp, artist, name, keep, date)
		var slots []int64
		for range 2 {
			i := r.exec(`INSERT INTO items (created_at, created_by, updated_at, updated_by, title_id, part_id, kind, keep_up_to_date)
				VALUES (?, '{}', ?, '{}', ?, ?, 'track', ?)`, pinStamp, pinStamp, artist, p, keep)
			slots = append(slots, r.exec(`INSERT INTO slots (created_at, created_by, updated_at, updated_by, item_id, version_id, state)
				VALUES (?, '{}', ?, '{}', ?, ?, ?)`, pinStamp, pinStamp, i, version, state))
		}
		return slots
	}
	old := album("Old One", "2001-01-01T00:00:00.000000000Z", 1, "wanted")
	newer := album("Zed Newer", "2020-01-01T00:00:00.000000000Z", 1, "wanted")
	album("Not Kept", "2010-01-01T00:00:00.000000000Z", 0, "wanted")
	album("Not Out", "2030-01-01T00:00:00.000000000Z", 1, "not_out_yet")

	// One download holding both kept albums (a discography pack).
	dl := r.exec(`INSERT INTO downloaders (created_at, created_by, updated_at, updated_by, name, adapter, protocol, url)
		VALUES (?, '{}', ?, '{}', 'qb', 'qbittorrent', 'torrent', 'http://x')`, pinStamp, pinStamp)
	ids, _ := json.Marshal(append(append([]int64{}, old...), newer...))
	r.exec(`INSERT INTO downloads (created_at, created_by, updated_at, updated_by, downloader_id, slot_ids, external_id, progress, state, started_by)
		VALUES (?, '{}', ?, '{}', ?, ?, 'pack', 0.5, 'downloading', '{}')`, pinStamp, pinStamp, dl, string(ids))

	get := func(p string) string {
		t.Helper()
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest("GET", "/lidarr/api/v1/"+p, nil))
		if rec.Code != 200 {
			t.Fatalf("%s: %d %s", p, rec.Code, rec.Body)
		}
		return rec.Body.String()
	}
	has := func(p string, want ...string) {
		t.Helper()
		b := get(p)
		for _, w := range want {
			if !strings.Contains(b, w) {
				t.Errorf("%s: want %s in %s", p, w, b)
			}
		}
	}
	// A pack of two albums is two queue rows, as in Lidarr.
	has("queue/status", `"totalCount":2`, `"count":2`)
	// Kept, released, missing: two albums. Newest release first by default.
	b := get("wanted/missing")
	if !strings.Contains(b, `"totalRecords":2`) || !strings.Contains(b, `"sortKey":"releaseDate"`) ||
		strings.Index(b, "Zed Newer") > strings.Index(b, "Old One") || strings.Contains(b, "Not Out") || strings.Contains(b, "Not Kept") {
		t.Errorf("missing: %s", b)
	}
	has("wanted/missing", `"releaseDate":"2020-01-01T00:00:00Z"`)
	// Sorting by title still works, and the not kept album shows with monitored=false.
	b = get("wanted/missing?sortKey=albums.title&sortDirection=ascending")
	if !strings.Contains(b, `"sortKey":"albums.title"`) || strings.Index(b, "Old One") > strings.Index(b, "Zed Newer") {
		t.Errorf("by title: %s", b)
	}
	has("wanted/missing?monitored=false", `"totalRecords":1`, "Not Kept")
	if bytes.Contains([]byte(get("wanted/missing?monitored=false")), []byte("Not Out")) {
		t.Error("an album not out yet is never missing")
	}
}

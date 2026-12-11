package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/requests"
)

// An approved ask carries the progress of the downloads for its own part of
// the title, for people who approve only.
//
// route: GET /api/v1/asks
// route: GET /api/v1/asks/{id}
func TestAskDownloadProgress(t *testing.T) {
	t.Parallel()
	r := newShowAskRig(t)
	ctx := context.Background()
	exec := func(q string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := r.st.Write(ctx, func(tx *sql.Tx) error {
			res, err := tx.Exec(q, args...)
			if err == nil {
				id, _ = res.LastInsertId()
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	a := askOf(t, r.ana.call("POST", "/api/v1/asks", `{"kind":"show","id":"tmdb:100","seasons":[1]}`, 201))
	got := askOf(t, r.owner.call("POST", fmt.Sprintf("/api/v1/asks/%d/approve", a.ID), `{}`, 200))
	if got.TitleID == nil {
		t.Fatalf("approved %+v", got)
	}
	one := fmt.Sprintf("/api/v1/asks/%d", a.ID)
	read := func(s *signedIn) requests.View {
		t.Helper()
		var single, listed = requests.View{}, struct {
			Asks []requests.View `json:"asks"`
		}{}
		_ = json.Unmarshal(s.call("GET", one, "", 200), &single)
		_ = json.Unmarshal(s.call("GET", "/api/v1/asks?kind=show", "", 200), &listed)
		x, _ := json.Marshal(single.Download)
		y, _ := json.Marshal(listed.Asks[0].Download)
		if string(x) != string(y) {
			t.Fatalf("one %s, list %s", x, y)
		}
		return single
	}
	if d := read(r.owner).Download; d != nil {
		t.Fatalf("nothing downloading yet: %+v", d)
	}

	var seasonOne, seasonTwo []int64
	rows, err := r.st.Read().QueryContext(ctx, `SELECT s.id, p.number FROM slots s JOIN items i ON i.id = s.item_id JOIN parts p ON p.id = i.part_id
		WHERE i.title_id = ? ORDER BY p.number, s.id`, *got.TitleID)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id, n int64
		_ = rows.Scan(&id, &n)
		switch n {
		case 1:
			seasonOne = append(seasonOne, id)
		case 2:
			seasonTwo = append(seasonTwo, id)
		}
	}
	rows.Close()
	if len(seasonOne) < 2 || len(seasonTwo) < 1 {
		t.Fatalf("slots %v %v", seasonOne, seasonTwo)
	}

	const at = "2026-12-07T10:00:00Z"
	client := exec(`INSERT INTO downloaders (created_at, created_by, updated_at, updated_by, name, adapter, protocol, url) VALUES (?, '{}', ?, '{}', 'qb', 'qbittorrent', 'torrent', 'http://x')`, at, at)
	grab := func(slot int64, state string, progress float64, eta any, ext string) int64 {
		id := exec(`INSERT INTO downloads (created_at, created_by, updated_at, updated_by, downloader_id, slot_ids, external_id, progress, eta, state, started_by)
			VALUES (?, '{}', ?, '{}', ?, ?, ?, ?, ?, ?, '{}')`, at, at, client, fmt.Sprintf("[%d]", slot), ext, progress, eta, state)
		exec("UPDATE slots SET active_download_id = ?, state = 'downloading' WHERE id = ?", id, slot)
		return id
	}
	// Another season's download is not this ask's.
	grab(seasonTwo[0], "downloading", 0.9, 10, "other")
	if d := read(r.owner).Download; d != nil {
		t.Fatalf("season 2 counted for a season 1 ask: %+v", d)
	}
	first := grab(seasonOne[0], "downloading", 0.5, 60, "a")
	grab(seasonOne[1], "stalled", 0, nil, "b")
	d := read(r.owner).Download
	if d == nil || d.Phase != "downloading" || d.Downloads != 2 || d.Progress != 0.25 || d.Size != 0 || d.ETA != nil {
		t.Fatalf("two downloads, no sizes, one without an estimate: %+v", d)
	}
	// The person who asked sees the same progress on their own ask.
	if v := read(r.ana); v.Download == nil || v.Download.Progress != d.Progress || v.Download.Phase != d.Phase || v.Step == nil {
		t.Fatalf("member %+v", v)
	}
	if b := string(r.ana.call("GET", "/api/v1/asks", "", 200)); !strings.Contains(b, `"download":`) {
		t.Fatalf("member list %s", b)
	}
	// Finished and waiting for its import counts as downloaded.
	exec("UPDATE downloads SET state = 'finished' WHERE id = ?", first)
	exec("UPDATE downloads SET state = 'downloading', eta = 30, progress = 0.5 WHERE external_id = 'b'")
	d = read(r.owner).Download
	if d == nil || d.Phase != "downloading" || d.Progress != 0.75 || d.ETA == nil || *d.ETA != 30 {
		t.Fatalf("one done, one moving: %+v", d)
	}
	// With sizes known the bigger download weighs more, and nothing left shows as 0.
	source := exec(`INSERT INTO sources (created_at, created_by, updated_at, updated_by, name, protocol, format, url) VALUES (?, '{}', ?, '{}', 's', 'torrent', 'torznab', 'http://x')`, at, at)
	for ext, size := range map[string]int64{"a": 3000, "b": 1000} {
		rel := exec(`INSERT INTO releases (created_at, created_by, updated_at, updated_by, source_id, name, link_ref, size, protocol, found_by) VALUES (?, '{}', ?, '{}', ?, ?, ?, ?, 'torrent', 'feed')`, at, at, source, ext, ext, size)
		exec("UPDATE downloads SET release_id = ? WHERE external_id = ?", rel, ext)
	}
	d = read(r.owner).Download
	if d == nil || d.Size != 4000 || d.SizeDone == nil || *d.SizeDone != 3500 || *d.SizeLeft != 500 || d.Progress != 0.875 {
		t.Fatalf("sizes: %+v", d)
	}
	exec("UPDATE downloads SET progress = 1 WHERE external_id = 'b'")
	if b := string(r.owner.call("GET", one, "", 200)); !strings.Contains(b, `"size_left":0`) {
		t.Fatalf("nothing left: %s", b)
	}
	// Imported: the slot lets go of it.
	exec("UPDATE slots SET active_download_id = NULL WHERE id IN (?, ?)", seasonOne[0], seasonOne[1])
	if d := read(r.owner).Download; d != nil {
		t.Fatalf("imported: %+v", d)
	}
}

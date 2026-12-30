package arrapi

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// Every History row keeps its own id, as in the old apps.
func TestImportRowsHaveTheirOwnIDs(t *testing.T) {
	r := newPhoneRig(t)
	title, items := r.show("Lab Show", "1", true, 2, func(int) string { return "" })
	s1, s2 := r.slotOf(items[0]), r.slotOf(items[1])
	e := &domain.Event{Actor: domain.System, Kind: "import_done", TitleID: &title, SlotID: &s1, Summary: "pack", Data: map[string]any{
		"from": "/c", "paths": []map[string]string{
			{"from": "/c/a.mkv", "to": "/tv/a.mkv", "slots": fmt.Sprint(s1)},
			{"from": "/c/b.mkv", "to": "/tv/b.mkv", "slots": fmt.Sprint(s2)}}}}
	if err := r.st.AddEvent(t.Context(), e); err != nil {
		t.Fatal(err)
	}
	_, b := r.call("sonarr", "GET", "history?eventType=3", "")
	var page struct{ Records []struct{ ID int64 } }
	if err := json.Unmarshal(b, &page); err != nil || len(page.Records) != 2 || page.Records[0].ID == page.Records[1].ID || max(page.Records[0].ID, page.Records[1].ID) > math.MaxInt32 {
		t.Fatalf("rows: %s", b)
	}
}

// A download still waiting to be imported is left to HolyArrs's own screen:
// turning it down now would search while its file is still coming in.
func TestFailingAGrabStillWaitingForImport(t *testing.T) {
	r := newPhoneRig(t)
	title, items := r.show("Lab Show", "1", true, 1, func(int) string { return "" })
	s1 := r.slotOf(items[0])
	rel := r.release(nil, "Lab.Show.S01E01.1080p", "chosen", true, []int64{s1}, "", "")
	dl := r.exec(`INSERT INTO downloaders (created_at, created_by, updated_at, updated_by, name, adapter, protocol, url)
		VALUES (?, '{}', ?, '{}', 'sab', 'sabnzbd', 'usenet', 'http://sab:8080')`, pinStamp, pinStamp)
	down := r.exec(`INSERT INTO downloads (created_at, created_by, updated_at, updated_by, downloader_id, slot_ids, external_id, progress, state, started_by)
		VALUES (?, '{}', ?, '{}', ?, ?, 'nzo_wait', 1, 'finished', '{}')`, pinStamp, pinStamp, dl, fmt.Sprintf("[%d]", s1))
	r.exec("UPDATE slots SET active_download_id = ?, state = 'importing' WHERE id = ?", down, s1)
	e := &domain.Event{Actor: domain.System, Kind: "download_sent", TitleID: &title, SlotID: &s1, DownloadID: &down, Summary: "sent", Data: map[string]any{"release_id": rel}}
	if err := r.st.AddEvent(t.Context(), e); err != nil {
		t.Fatal(err)
	}
	code, b := r.call("sonarr", "POST", fmt.Sprintf("history/failed/%d", e.ID), "{}")
	var state string
	_ = r.st.Read().QueryRow("SELECT state FROM releases WHERE id = ?", rel).Scan(&state)
	if code != 409 || state != "chosen" {
		t.Fatalf("waiting import: %d %s, release %s", code, b, state)
	}
}

// A tool that asks twice gets one search, not two.
func TestFailingAGrabTwiceSearchesOnce(t *testing.T) {
	r := newPhoneRig(t)
	title := r.movie("Lab Movie", "123", 1)
	rel := r.release(nil, "Lab.Movie.1080p", "chosen", true, []int64{}, "", "")
	e := &domain.Event{Actor: domain.System, Kind: "download_sent", TitleID: &title, Summary: "sent", Data: map[string]any{"release_id": rel}}
	if err := r.st.AddEvent(t.Context(), e); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if code, b := r.call("radarr", "POST", "history/failed/"+itoa(e.ID), "{}"); code != 200 {
			t.Fatalf("mark failed: %d %s", code, b)
		}
	}
	var n int
	if err := r.st.Read().QueryRow("SELECT count(*) FROM jobs WHERE state = 'queued' AND kind LIKE 'search%'").Scan(&n); err != nil || n != 1 {
		t.Fatalf("searches queued: %d %v", n, err)
	}
}

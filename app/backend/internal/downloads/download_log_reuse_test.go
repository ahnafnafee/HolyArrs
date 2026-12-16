package downloads

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A download's Log shows only its own current life (#2265). Older lines under the same number
// stay in History: a row that started afresh for a new send, or a number handed out again after
// the main database went back to an older copy while History kept its lines.
func TestDownloadLogShowsOnlyThisLife(t *testing.T) {
	t.Parallel()
	type line struct {
		at      time.Duration // from the moment the row was made; negative is before it
		kind    string
		summary string
	}
	// Lines are written in the order listed, so a later line can carry an earlier time.
	for _, c := range []struct {
		name  string
		lines []line
		want  []string // newest first
	}{
		{"started afresh for a new send", []line{
			{1 * time.Second, "download_sent", "Sent Old.Release to SABnzbd"},
			{2 * time.Second, "download_failed", "Import failed"},
			{3 * time.Second, "download_sent", "Sent New.Release to SABnzbd"},
			{4 * time.Second, "download_queued", "Queued"},
		}, []string{"Queued", "Sent New.Release to SABnzbd"}},
		{"a state line written before the send line", []line{
			{1 * time.Second, "download_sent", "Sent Old.Release to SABnzbd"},
			{4 * time.Second, "download_queued", "Queued"},
			{3 * time.Second, "download_sent", "Sent New.Release to SABnzbd"},
		}, []string{"Queued", "Sent New.Release to SABnzbd"}},
		{"number handed out again", []line{
			{-time.Hour, "download_sent", "Sent Other.Release to SABnzbd"},
			{-time.Hour + time.Second, "download_finished", "Finished"},
			{time.Second, "download_queued", "Queued"},
		}, []string{"Queued"}},
		{"number handed out again to a new send", []line{
			{-time.Hour, "download_sent", "Sent Other.Release to SABnzbd"},
			{-50 * time.Millisecond, "download_sent", "Sent New.Release to SABnzbd"},
			{time.Second, "download_queued", "Queued"},
		}, []string{"Queued", "Sent New.Release to SABnzbd"}},
		{"never sent by HolyArrs", []line{
			{0, "download_queued", "Queued"},
			{2 * time.Second, "download_finished", "Finished"},
		}, []string{"Finished", "Queued"}},
		{"nothing logged yet", nil, []string{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			x := seed41(t, mediafiles.SlotDownloading, "downloading")
			ctx := context.Background()
			var made string
			if err := x.s.Read().QueryRow("SELECT created_at FROM downloads WHERE id = ?", x.dlID).Scan(&made); err != nil {
				t.Fatal(err)
			}
			born, err := time.Parse(database.TimeLayout, made)
			if err != nil {
				t.Fatal(err)
			}
			for _, l := range c.lines {
				id := x.dlID
				if err := x.s.AddEvent(ctx, &database.Event{At: born.Add(l.at), Kind: l.kind, DownloadID: &id, Summary: l.summary}); err != nil {
					t.Fatal(err)
				}
			}
			var d DownloadDetailView
			_ = json.Unmarshal(do(t, "GET", x.srv.URL+"/api/v1/downloads/"+itoa(x.dlID)+"/detail", "", 200), &d)
			got := []string{}
			for _, l := range d.Log {
				got = append(got, l.Summary)
			}
			if len(got) != len(c.want) {
				t.Fatalf("log %q, want %q", got, c.want)
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Fatalf("log %q, want %q", got, c.want)
				}
			}
		})
	}
}

// Through a real send: a new row's Log opens with its send line, and a row that started afresh
// for the same torrent shows none of its earlier life.
func TestDownloadLogThroughARealSend(t *testing.T) {
	t.Parallel()
	logOf := func(t *testing.T, w *world, id int64) []string {
		t.Helper()
		rows, err := downloadLog(context.Background(), w.s.ReadEvents(), w.download(t, id))
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var got []string
		for rows.Next() {
			var at, kind, summary string
			if err := rows.Scan(&at, &kind, &summary); err != nil {
				t.Fatal(err)
			}
			got = append(got, kind+": "+summary)
		}
		return got
	}
	for _, reused := range []bool{false, true} {
		t.Run(map[bool]string{false: "new row", true: "row started afresh"}[reused], func(t *testing.T) {
			t.Parallel()
			w, m, c, did := resendRig(t, resendEngines[0].harness)
			if reused {
				old := w.oldRow(t, did, c.release.InfoHash, "failed")
				for _, k := range []string{"download_sent", "download_failed"} {
					if err := w.s.AddEvent(context.Background(), &database.Event{Kind: k, DownloadID: &old, Summary: "Old.Release " + k}); err != nil {
						t.Fatal(err)
					}
				}
			}
			id, err := m.Grab(context.Background(), w.slotID, w.relID, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			got := logOf(t, w, id)
			if len(got) == 0 || !strings.HasPrefix(got[len(got)-1], "download_sent: Sent ") {
				t.Fatalf("log does not open with the send: %q", got)
			}
			for _, l := range got {
				if strings.Contains(l, "Old.Release") {
					t.Fatalf("earlier life in the Log: %q", got)
				}
			}
		})
	}
}

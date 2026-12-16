package downloads

import (
	"slices"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// The Downloads filters need each row's category, tags and whether HolyArrs
// started it itself, for its own downloads too.
func TestDownloadsViewOwnRowFilterFields(t *testing.T) {
	t.Parallel()
	x := seed41(t, mediafiles.SlotDownloading, "downloading")
	var id, downloader int64
	var ext string
	if err := x.s.Read().QueryRow("SELECT id, downloader_id, external_id FROM downloads").Scan(&id, &downloader, &ext); err != nil {
		t.Fatal(err)
	}
	x.dl.DLSync = &Sync{Store: &Store{}, DB: x.s}
	x.dl.DLSync.Store.Apply(downloader, 0, "", []Job{{ID: ext, Category: "films", Tags: []string{"4k", "keep"}}}, time.Now())
	for kind, automatic := range map[string]bool{"system": true, "job": true, "user": false} {
		exec41(t, x.s, `UPDATE downloads SET started_by = '{"id":1,"kind":"`+kind+`"}'`)
		rows := view(t, x.srv.URL+"/api/v1/downloads/view").Downloads
		if len(rows) != 1 {
			t.Fatalf("rows %+v", rows)
		}
		if r := rows[0]; r.Category != "films" || !slices.Equal(r.Tags, []string{"4k", "keep"}) || r.Automatic != automatic {
			t.Fatalf("started by %s: category %q tags %v automatic %v", kind, r.Category, r.Tags, r.Automatic)
		}
	}
}

func TestTorrentTagsRead(t *testing.T) {
	t.Parallel()
	if j := jobFromTorrent(qbitTorrent{Tags: "4k, keep"}); !slices.Equal(j.Tags, []string{"4k", "keep"}) {
		t.Fatalf("qBittorrent tags %v", j.Tags)
	}
	if j := jobFromTorrent(qbitTorrent{}); j.Tags != nil {
		t.Fatalf("no tags %v", j.Tags)
	}
	if j := (transmissionTorrent{Labels: []string{"films", "keep"}}).job("films"); !slices.Equal(j.Tags, []string{"keep"}) {
		t.Fatalf("Transmission tags %v", j.Tags)
	}
}

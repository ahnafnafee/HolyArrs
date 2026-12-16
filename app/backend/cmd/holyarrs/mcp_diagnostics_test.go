package main

import (
	"context"
	"database/sql"
	"strconv"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// download_detail reads the real detail route, which the REST read scope
// does not reach, and marks the release text on the way out.
func TestMCPDownloadDetailOverRealRoutes(t *testing.T) {
	f := newAIFix(t)
	f.turnOn(true)
	var id int64
	if err := f.s.WriteCore(context.Background(), func(tx *sql.Tx) error {
		dr, err := database.Insert(tx, "downloaders", &domain.Downloader{Name: "qB", Adapter: "qbittorrent", Protocol: "torrent", URL: "http://127.0.0.1:1", AfterImport: "leave", State: "ok"}, domain.System)
		if err != nil {
			return err
		}
		id, err = database.Insert(tx, "downloads", &domain.Download{DownloaderID: dr, SlotIDs: []int64{}, State: "failed"}, domain.System)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	m, msg := f.tool(f.ownKey, "download_detail", `{"id":`+strconv.FormatInt(id, 10)+`}`)
	if msg != "" {
		t.Fatal(msg)
	}
	if m["downloader"] != "qB" || m["log"] == nil || m["download"] == nil {
		t.Fatalf("detail: %#v", m)
	}
	if _, msg := f.tool(f.memKey, "download_detail", `{"id":`+strconv.FormatInt(id, 10)+`}`); msg == "" {
		t.Fatal("a member read a download's detail")
	}
}

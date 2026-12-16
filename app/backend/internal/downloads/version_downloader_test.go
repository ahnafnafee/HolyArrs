package downloads

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func setVersionDownloader(t *testing.T, w *world, downloaderID int64) {
	t.Helper()
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE versions SET downloader_id = ?
			WHERE id = (SELECT version_id FROM slots WHERE id = ?)`, downloaderID, w.slotID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestGrabGoesToTheVersionsOwnDownloader(t *testing.T) {
	w, m := setup(t)
	lab := w.downloader(t, 1)
	pinned := w.addDownloader(t, &domain.Downloader{Name: "Version qBittorrent", Adapter: "qbittorrent", Protocol: "torrent", URL: lab.URL,
		Priority: 40, AllowLocal: true, Category: "holyarrs", CategoryMovies: "movies-4k"})
	setVersionDownloader(t, w, pinned)

	id, err := m.Grab(context.Background(), w.slotID, w.relID, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if got := w.download(t, id).DownloaderID; got != pinned {
		t.Fatalf("sent to Downloader %d, want Version's Downloader %d", got, pinned)
	}
	if len(w.fake.added) != 1 || w.fake.added[0]["category"] != "movies-4k" {
		t.Fatalf("sent with category %v, want the selected Downloader's movie category movies-4k", w.fake.added)
	}
}

func TestGrabDoesNotFallBackWhenTheVersionsDownloaderIsResting(t *testing.T) {
	w, m := setup(t)
	lab := w.downloader(t, 1)
	pinned := w.addDownloader(t, &domain.Downloader{Name: "Version qBittorrent", Adapter: "qbittorrent", Protocol: "torrent", URL: lab.URL, Priority: 40, AllowLocal: true})
	setVersionDownloader(t, w, pinned)
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE downloaders SET backoff_until = ? WHERE id = ?", database.FormatTime(time.Now().Add(time.Hour)), pinned)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := m.Grab(context.Background(), w.slotID, w.relID, domain.System); err == nil {
		t.Fatal("Grab fell back while the Version's Downloader was resting")
	}
	if len(w.fake.added) != 0 {
		t.Fatalf("sent to another Downloader: %+v", w.fake.added)
	}
}

func TestVersionsDownloaderTakesPrecedenceOverSourcesDownloader(t *testing.T) {
	w, m := setup(t)
	lab := w.downloader(t, 1)
	sourcePinned := w.addDownloader(t, &domain.Downloader{Name: "Source qBittorrent", Adapter: "qbittorrent", Protocol: "torrent", URL: lab.URL, Priority: 40, AllowLocal: true})
	versionPinned := w.addDownloader(t, &domain.Downloader{Name: "Version qBittorrent", Adapter: "qbittorrent", Protocol: "torrent", URL: lab.URL, Priority: 45, AllowLocal: true})
	sendSourceTo(t, w, sourcePinned)
	setVersionDownloader(t, w, versionPinned)

	id, err := m.Grab(context.Background(), w.slotID, w.relID, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if got := w.download(t, id).DownloaderID; got != versionPinned {
		t.Fatalf("sent to Downloader %d, want Version's Downloader %d", got, versionPinned)
	}
}

func TestGrabUsesTheVersionsCategoryAndKeepsWatchingIt(t *testing.T) {
	w, m := setup(t)
	d := w.downloader(t, 1)
	setCategory := func(c string) {
		t.Helper()
		if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
			_, err := tx.Exec(`UPDATE versions SET category = ?
				WHERE id = (SELECT version_id FROM slots WHERE id = ?)`, c, w.slotID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	setCategory("movies-4k")

	if _, err := m.Grab(context.Background(), w.slotID, w.relID, domain.System); err != nil {
		t.Fatal(err)
	}
	if len(w.fake.added) != 1 || w.fake.added[0]["category"] != "movies-4k" {
		t.Fatalf("sent with %v, want category movies-4k", w.fake.added)
	}
	var got domain.Downloader
	watched := func(id int64, c string) bool {
		t.Helper()
		if err := database.Get(context.Background(), w.s.Read(), "downloaders", id, &got); err != nil {
			t.Fatal(err)
		}
		return hasCategory(got.Categories(), c)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if err := w.s.Write(context.Background(), func(tx *sql.Tx) error { _, err := tx.Exec(q, args...); return err }); err != nil {
			t.Fatal(err)
		}
	}
	var sent string
	if err := w.s.Read().QueryRow("SELECT category FROM downloads").Scan(&sent); err != nil || sent != "movies-4k" {
		t.Fatalf("download category %q, %v", sent, err)
	}
	// Clearing it keeps the old name watched while our Download still sits there.
	setCategory("")
	if !watched(d.ID, "movies-4k") || hasCategory(got.OwnCategories(), "movies-4k") {
		t.Fatalf("categories %v, own %v", got.Categories(), got.OwnCategories())
	}
	// Once that Download is gone from the client, nothing holds the name.
	exec("UPDATE downloads SET state = 'cleaned'")
	if watched(d.ID, "movies-4k") {
		t.Fatalf("still watching %v", got.Categories())
	}
	// Another app's category typed by mistake and changed at once is not kept.
	setCategory("radarr")
	setCategory("movies-4k")
	if watched(d.ID, "radarr") || !watched(d.ID, "movies-4k") {
		t.Fatalf("categories %v", got.Categories())
	}
	// A Version pinned to another Downloader is watched only there.
	other := w.addDownloader(t, &domain.Downloader{Name: "4K box", Adapter: "qbittorrent", Protocol: "torrent", URL: d.URL, Priority: 30, AllowLocal: true})
	exec("UPDATE versions SET downloader_id = ? WHERE id = (SELECT version_id FROM slots WHERE id = ?)", other, w.slotID)
	if watched(d.ID, "movies-4k") || !watched(other, "movies-4k") {
		t.Fatalf("pinned category on the wrong Downloader")
	}
	exec("UPDATE versions SET downloader_id = NULL")
	setCategory("")
	added := w.addDownloader(t, &domain.Downloader{Name: "Added later", Adapter: "qbittorrent", Protocol: "torrent", URL: d.URL, Priority: 40, AllowLocal: true})
	if err := database.Get(context.Background(), w.s.Read(), "downloaders", added, &got); err != nil {
		t.Fatal(err)
	}
	// The name is gone from every Version, so a new Downloader has no use for it.
	if hasCategory(got.Categories(), "movies-4k") {
		t.Fatalf("categories %v", got.Categories())
	}
}

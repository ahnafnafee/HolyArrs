package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

const groupKey = "k-group-secret-77"

// Following a release group notes each new Release from it in what the
// feed check already reads (#1623): the stored link keeps the Source key
// hidden, the list never shows a link, names match whatever their case or
// dots, Download and auto download reach the Downloader with the key put
// back, unfollowing removes the rows, and the list keeps 500 at most.
//
// route: GET /api/v1/followed-groups
// route: POST /api/v1/followed-groups
// route: PUT /api/v1/followed-groups/{id}
// route: DELETE /api/v1/followed-groups/{id}
// route: GET /api/v1/followed-groups/releases
// route: POST /api/v1/followed-groups/releases/{id}/download
func TestFollowedGroupsFromFeed(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	v, err := secrets.Open(ctx, st, make([]byte, secrets.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	q := jobs.New(st, jobs.Options{Workers: 1, BaseBackoff: time.Hour, PollInterval: 5 * time.Millisecond})
	a := buildHandlers(services{Store: st, Queue: q, Metadata: metadata.Lab(), Version: "test", Secrets: v})
	srv := httptest.NewServer(a.Handler())
	t.Cleanup(srv.Close)

	var idx *httptest.Server
	idx = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		item := func(name, n string) string {
			link := fmt.Sprintf("%s/dl/%s.torrent?apikey=%s", idx.URL, n, groupKey)
			return fmt.Sprintf(`<item><title>%s</title><guid>%s</guid><link>%s</link><size>1000</size><pubDate>Mon, 07 Dec 2026 10:00:00 +0000</pubDate>
<enclosure url="%s" length="1000" type="application/x-bittorrent"/><torznab:attr name="seeders" value="12"/></item>`, name, n, strings.ReplaceAll(link, "&", "&amp;"), link)
		}
		_, _ = fmt.Fprintf(w, `<?xml version="1.0"?><rss version="2.0" xmlns:torznab="http://torznab.com/schemas/2015/feed"><channel>%s%s%s</channel></rss>`,
			item("Salt.Choir.2024.1080p.WEB.h264-QxR", "1"),
			item("Other.Movie.2024.1080p.WEB.h264-NTb", "2"),
			item("Lantern.Road.S01E02.1080p.WEB.h264-FLUX", "3"))
	}))
	t.Cleanup(idx.Close)

	var mu sync.Mutex
	var added []string
	qb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.URL.Path == "/api/v2/torrents/add" {
			mu.Lock()
			added = append(added, r.PostForm.Get("urls"))
			mu.Unlock()
		}
		_, _ = w.Write([]byte("Ok."))
	}))
	t.Cleanup(qb.Close)
	err = st.Write(ctx, func(tx *sql.Tx) error {
		_, err := database.Insert(tx, "downloaders", &domain.Downloader{Writable: true, Name: "Q", Adapter: "qbittorrent", Protocol: "torrent", URL: qb.URL,
			Category: "holyarrs", Priority: 1, PathMap: []domain.PathMap{}, AfterImport: "leave", State: "ok", AllowLocal: true}, domain.System)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	do(t, "POST", srv.URL+"/api/v1/sources", fmt.Sprintf(`{"name":"Lab","format":"torznab","url":"%s/api","api_key":%q,"allow_local_network":true}`, idx.URL, groupKey), 201)

	// Followed: "qxr" in any case, and FLUX set to download on its own.
	var g1, g2 struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(do(t, "POST", srv.URL+"/api/v1/followed-groups", `{"name":"qxr"}`, 201), &g1)
	_ = json.Unmarshal(do(t, "POST", srv.URL+"/api/v1/followed-groups", `{"name":"F.L.U.X"}`, 201), &g2)
	do(t, "POST", srv.URL+"/api/v1/followed-groups", `{"name":"QXR"}`, 409)
	do(t, "PUT", srv.URL+fmt.Sprintf("/api/v1/followed-groups/%d", g2.ID), `{"auto_download":true}`, 204)

	// With nothing wanted, the schedule probe still finds work: new releases from a followed group.
	if due, _, err := a.s.Search.ProbeFeed(ctx, time.Now()); err != nil || !due {
		t.Fatalf("probe: due %v, err %v", due, err)
	}
	feed := func() {
		t.Helper()
		q := jobs.New(st, jobs.Options{Workers: 1, BaseBackoff: time.Hour, PollInterval: 5 * time.Millisecond})
		a.s.Search.Register(q)
		if err := q.Start(ctx); err != nil {
			t.Fatal(err)
		}
		defer q.Stop()
		id, _, err := q.Enqueue(ctx, jobs.KindFeedCheck, nil, nil, "", domain.System)
		if err != nil {
			t.Fatal(err)
		}
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			var j domain.Job
			if err := database.Get(ctx, st.Read(), "jobs", id, &j); err != nil {
				t.Fatal(err)
			}
			if j.State == "done" {
				return
			}
			if j.State == "failed" {
				t.Fatalf("feed check failed: %+v", j)
			}
		}
		t.Fatal("feed check did not finish")
	}
	feed()

	var stored []string
	rows, err := st.Read().Query("SELECT name || ' ' || link_ref FROM group_releases ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		stored = append(stored, s)
	}
	_ = rows.Close()
	if len(stored) != 2 || !strings.HasPrefix(stored[0], "Salt.Choir") || !strings.HasPrefix(stored[1], "Lantern.Road") {
		t.Fatalf("stored %v", stored)
	}
	for _, s := range stored {
		if strings.Contains(s, groupKey) {
			t.Fatalf("a Source key was stored: %s", s)
		}
	}

	// FLUX went to the Downloader on its own, with the key put back.
	mu.Lock()
	if len(added) != 1 || !strings.Contains(added[0], "/dl/3.torrent") || !strings.Contains(added[0], groupKey) {
		t.Fatalf("auto download sent %v", added)
	}
	mu.Unlock()

	body := do(t, "GET", srv.URL+fmt.Sprintf("/api/v1/followed-groups/releases?group=%d", g1.ID), "", 200)
	if strings.Contains(string(body), "/dl/") || strings.Contains(string(body), groupKey) || strings.Contains(string(body), "link") {
		t.Fatalf("the list shows a link: %s", body)
	}
	var list []struct {
		ID          int64   `json:"id"`
		Group       string  `json:"group"`
		Source      string  `json:"source"`
		SentAt      *string `json:"sent_at"`
		ParsedTitle string  `json:"parsed_title"`
		Year        int     `json:"year"`
	}
	_ = json.Unmarshal(body, &list)
	if len(list) != 1 || list[0].Group != "qxr" || list[0].Source != "Lab" || list[0].SentAt != nil || list[0].ParsedTitle != "Salt Choir" || list[0].Year != 2024 {
		t.Fatalf("list %s", body)
	}

	// Download sends it and marks it sent.
	do(t, "POST", srv.URL+fmt.Sprintf("/api/v1/followed-groups/releases/%d/download", list[0].ID), "", 200)
	mu.Lock()
	if len(added) != 2 || !strings.Contains(added[1], "/dl/1.torrent") || !strings.Contains(added[1], groupKey) {
		t.Fatalf("download sent %v", added)
	}
	mu.Unlock()
	_ = json.Unmarshal(do(t, "GET", srv.URL+"/api/v1/followed-groups/releases", "", 200), &list)
	if len(list) != 2 || list[1].SentAt == nil {
		t.Fatalf("after download %+v", list)
	}

	var groups []struct {
		Name     string `json:"name"`
		Releases int    `json:"releases"`
	}
	_ = json.Unmarshal(do(t, "GET", srv.URL+"/api/v1/followed-groups", "", 200), &groups)
	if len(groups) != 2 || groups[0].Name != "F.L.U.X" || groups[0].Releases != 1 {
		t.Fatalf("groups %+v", groups)
	}

	// The list keeps 30 days and 500 rows at most.
	err = st.Write(ctx, func(tx *sql.Tx) error {
		for i := 0; i < 520; i++ {
			seen := database.FormatTime(time.Now().UTC().Add(-time.Duration(i+1) * time.Minute))
			if i == 0 {
				seen = database.FormatTime(time.Now().UTC().Add(-40 * 24 * time.Hour))
			}
			if _, err := tx.Exec(`INSERT INTO group_releases (group_id, source_id, name, link_ref, protocol, seen_at)
				SELECT ?, id, ?, '', 'torrent', ? FROM sources LIMIT 1`, g1.ID, fmt.Sprintf("Old.%d-QxR", i), seen); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	feed()
	var n, old int
	_ = st.Read().QueryRow("SELECT count(*), count(CASE WHEN name = 'Old.0-QxR' THEN 1 END) FROM group_releases").Scan(&n, &old)
	if n != 500 || old != 0 {
		t.Fatalf("kept %d rows, the 40-day-old one %d times", n, old)
	}
	mu.Lock()
	if len(added) != 2 {
		t.Fatalf("a release was sent twice: %v", added)
	}
	mu.Unlock()

	// Unfollowing removes the group's releases.
	do(t, "DELETE", srv.URL+fmt.Sprintf("/api/v1/followed-groups/%d", g1.ID), "", 204)
	_ = st.Read().QueryRow("SELECT count(*) FROM group_releases WHERE group_id = ?", g1.ID).Scan(&n)
	if n != 0 {
		t.Fatalf("%d releases left after unfollowing", n)
	}
}

package sources

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// #1978: a release the site lists only under words saved on the title is
// found by automatic search and judged as that title's.
func TestSearchSlot_SavedWords(t *testing.T) {
	const name = "Diuna Czesc Druga (2024) 1080p WEB-DL H264"
	for _, saved := range []string{"[]", `["Diuna Czesc Druga"]`} {
		site := func(w http.ResponseWriter, r *http.Request) {
			v := r.URL.Query()
			if v.Get("t") == "caps" {
				_, _ = w.Write([]byte(`<caps><searching><search available="yes" supportedParams="q"/><movie-search available="yes" supportedParams="q"/></searching><categories><category id="2000" name="Movies"/></categories></caps>`))
				return
			}
			item := ""
			if v.Get("q") == "diuna czesc druga" || v.Get("q") == "Diuna Czesc Druga" {
				item = fmt.Sprintf(`<item><title>%s</title><guid>1</guid><pubDate>%s</pubDate><enclosure url="https://site/get/1.torrent" length="%d" type="application/x-bittorrent"/><torznab:attr name="seeders" value="40"/></item>`,
					name, time.Now().UTC().Add(-time.Hour).Format(time.RFC1123Z), int64(1500)<<20)
			}
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><rss version="2.0" xmlns:torznab="http://torznab.com/schemas/2015/feed"><channel>` + item + `</channel></rss>`))
		}
		f := seed(t, serve(t, site).URL+"/api")
		if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE titles SET search_words = ?, aliases = ?", saved, saved)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		j := runKind(t, f, &Searcher{Store: f.s}, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, map[string]any{"choose": false})
		if j.State != "done" {
			t.Fatalf("%s: job %s %+v", saved, j.State, j.Error)
		}
		want := 0
		if saved != "[]" {
			want = 1
		}
		var n int
		if err := f.s.Read().QueryRow("SELECT count(*) FROM releases r WHERE r.name = ?", name).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if got, _ := j.Result["releases"].(float64); int(got) != want || n != want {
			t.Fatalf("%s: want %d releases, got %d stored, result %v", saved, want, n, j.Result)
		}
	}
}

// #1978: the same for a show's episode: the saved words are searched with the
// season and episode, by words only.
func TestSearch_EpisodeSavedWords(t *testing.T) {
	const name = "Kupfer.Tal.S01E02.1080p.WEB-DL.H.264-QUILL"
	ts := &tvServer{answer: func(q url.Values) []string {
		if q.Get("q") == "Kupfer Tal" && q.Get("tvdbid") == "" && q.Get("ep") == "2" {
			return []string{name}
		}
		return nil
	}}
	f := seedShow(t, ts.start(t), nil)
	if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE titles SET search_words = '["Kupfer Tal"]', aliases = '["Kupfer Tal"]' WHERE kind = 'show'`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	j := runKind(t, f.fixture, &Searcher{Store: f.s}, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S01E02"]}, nil)
	if st := f.state(t, "S01E02"); j.State != "done" || st != mediafiles.SlotChosen {
		t.Fatalf("job %s %+v, slot %s, asked %v", j.State, j.Result, st, ts.queries)
	}
}

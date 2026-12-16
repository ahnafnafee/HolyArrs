package shows

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// A Source given the id of one deleted earlier, or whose Release got a
// deleted Release's id, shows only its own Events in History.
func TestSourceHistorySkipsAnEarlierSourcesEvents(t *testing.T) {
	ctx := context.Background()
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	added := time.Now().UTC().Add(-time.Hour)
	at := func(d time.Duration) string { return database.FormatTime(added.Add(d)) }
	err = s.Write(ctx, func(tx *sql.Tx) error {
		for _, q := range []string{
			`INSERT INTO sources(id,created_at,created_by,updated_at,updated_by,name,protocol,format,url) VALUES(7,'` + at(0) + `','{}','2026-01-01T00:00:00Z','{}','New source','torrent','torznab','http://owned-source')`,
			`INSERT INTO releases(id,created_at,created_by,updated_at,updated_by,source_id,name,link_ref,protocol,found_by) VALUES(30,'2026-01-01T00:00:00Z','{}','2026-01-01T00:00:00Z','{}',7,'Show.S01E01','r','torrent','feed')`,
		} {
			if _, err := tx.Exec(q); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		err = s.WriteEvents(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec(`INSERT INTO events(at,actor,kind,summary,data,created_at,created_by,updated_at,updated_by) VALUES
				(?,'{}','source_paused','old pause','{"source_id":7}','2026-01-01T00:00:00Z','{}','2026-01-01T00:00:00Z','{}'),
				(?,'{}','download_sent','old grab','{"release_id":30}','2026-01-01T00:00:00Z','{}','2026-01-01T00:00:00Z','{}'),
				(?,'{}','source_paused','own pause','{"source_id":7}','2026-01-01T00:00:00Z','{}','2026-01-01T00:00:00Z','{}'),
				(?,'{}','download_sent','own grab','{"release_id":30}','2026-01-01T00:00:00Z','{}','2026-01-01T00:00:00Z','{}')`,
				at(-48*time.Hour), at(-47*time.Hour), at(time.Minute), at(2*time.Minute))
			return err
		})
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		query string
		want  int
	}{
		{"source=7", 2},
		{"source=7&from=2000-01-01", 2},
		{"source=8", 0}, // no such Source: nothing names it
	} {
		rec := httptest.NewRecorder()
		ListEvents(s, nil)(rec, httptest.NewRequest("GET", "/api/v1/events?"+tc.query, nil))
		var got struct {
			Total int `json:"total"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.Total != tc.want {
			t.Errorf("%s: total %d (%v), want %d; %s", tc.query, got.Total, err, tc.want, fmt.Sprint(rec.Code))
		}
	}
}

package downloads

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// A torrent that another Downloader's history already names is neither taken
// in nor asked for on every pass.
func TestOutsideTorrentKnownInAnotherDownloader(t *testing.T) {
	for name, known := range map[string]string{"same spelling": hash, "upper case": strings.ToUpper(hash)} {
		t.Run(name, func(t *testing.T) {
			w, m, _ := outsideWorld(t, "holyarrs")
			autoImportOn(t, w)
			exec41(t, w.s, `CREATE TEMP TABLE second AS SELECT * FROM downloaders WHERE id = 1`)
			exec41(t, w.s, `UPDATE second SET id = 2, name = 'Second'`)
			exec41(t, w.s, `INSERT INTO downloaders SELECT * FROM second`)
			exec41(t, w.s, fmt.Sprintf(`INSERT INTO downloads (created_at, created_by, updated_at, updated_by, downloader_id, slot_ids, external_id, progress, state, started_by)
				VALUES ('a', '{}', 'a', '{}', 2, '[%d]', '%s', 1, 'cleaned', '{}')`, w.slotID, known))
			before := w.s.WriteCount()
			for range 3 {
				w.clock = w.clock.Add(time.Minute)
				m.adoptOutside(context.Background())
			}
			if n := downloadCount(t, w); n != 1 || len(w.finshed) != 0 {
				t.Fatalf("taken in again: %d downloads, %v", n, w.finshed)
			}
			if n := w.s.WriteCount() - before; n != 0 {
				t.Fatalf("a known torrent was looked at again: %d writes", n)
			}
		})
	}
}

// With many outside torrents the search must start at the title's items, not
// at every Slot without a file.
func TestOutsideTorrentsSearchStartsAtTheTitle(t *testing.T) {
	w, _ := setup(t)
	rows, err := w.s.Read().Query("EXPLAIN QUERY PLAN " + adoptOutsideSQL)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(plan, " | "); strings.Contains(got, "slots_file") || !strings.Contains(got, "SEARCH s USING") {
		t.Fatalf("plan: %s", got)
	}
}

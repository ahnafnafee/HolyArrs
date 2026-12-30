package sources

import (
	"context"
	"strings"
	"testing"
)

// There can be very many Job rows, so the Releases sheet finds a title's search
// Jobs by their subject, never by reading them all.
func TestTitleSearchJobsAreReadBySubject(t *testing.T) {
	st, _ := openStore(t)
	for name, query := range map[string]string{
		"latest": latestSearchJobsSQL(""),
		"last":   "SELECT id FROM jobs WHERE " + lastSearchWhere(""),
	} {
		rows, err := st.Read().QueryContext(context.Background(), "EXPLAIN QUERY PLAN "+query, 1, "a", "b", "c")
		if err != nil {
			t.Fatal(err)
		}
		bySubject := 0
		for rows.Next() {
			var id, parent, unused int
			var detail string
			if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(detail+" ", " jb ") {
				continue
			}
			if name == "latest" && detail == "SEARCH jb USING INTEGER PRIMARY KEY (rowid=?)" {
				continue
			}
			if !strings.Contains(detail, "jobs_subject (kind=? AND <expr>=?)") {
				t.Errorf("%s: a step reads more Jobs than the title's: %s", name, detail)
			}
			bySubject++
		}
		_ = rows.Close()
		if bySubject != 2 {
			t.Errorf("%s: %d steps on jobs, want one for Slots and one for parts", name, bySubject)
		}
	}
}

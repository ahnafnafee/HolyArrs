package sources

import (
	"context"
	"database/sql"
	"net/url"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// An episode the old app has under another number is also searched by that
// number, and the release is chosen for it. An episode whose own number is
// the first part there, or in a running or daily order, asks nothing more.
func TestSearchAsksTheOldAppsNumber(t *testing.T) {
	for _, c := range []struct {
		name, alias, order, release string
		asks                        bool
	}{
		{"another number", `{"season":8,"episode":21}`, "aired", "Copper.Valley.S08E21.1080p.WEB-DL.H.264-QUILL", true},
		{"two parts, both other numbers", `{"season":8,"episode":21,"through":22}`, "aired", "Copper.Valley.S08E21E22.1080p.WEB-DL.H.264-QUILL", true},
		{"last part is its own number", `{"season":8,"episode":21,"through":22}`, "aired", "Copper.Valley.S08E21E22.1080p.WEB-DL.H.264-QUILL", true},
		{"first part is its own number", `{"season":1,"episode":2,"through":9}`, "aired", "", false},
		{"no alias", "", "aired", "", false},
		{"absolute order", `{"season":8,"episode":21}`, "absolute", "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			asked := false
			ts := &tvServer{answer: func(q url.Values) []string {
				if q.Get("season") == "8" && q.Get("ep") == "21" {
					asked = true
					return []string{c.release}
				}
				return nil
			}}
			f := seedShow(t, ts.start(t), nil)
			setOrder(t, f, c.order)
			if c.name == "last part is its own number" {
				setAlt(t, f, "S01E02", 8, 22)
			}
			if c.alias != "" {
				if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
					_, err := tx.Exec("UPDATE items SET numbers = json_set(numbers, '$.alias', json(?)) WHERE id = ?", c.alias, f.items["S01E02"])
					return err
				}); err != nil {
					t.Fatal(err)
				}
			}
			runKind(t, f.fixture, &Searcher{Store: f.s}, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S01E02"]}, nil)
			if asked != c.asks {
				t.Fatalf("asked by the old number: %v, want %v (%v)", asked, c.asks, ts.queries)
			}
			if !c.asks {
				return
			}
			if st := f.state(t, "S01E02"); st != mediafiles.SlotChosen {
				t.Fatalf("S01E02 is %s", st)
			}
			if r := relByName(t, f.fixture, c.release); r.State != "chosen" {
				t.Fatalf("%s is %s %v", c.release, r.State, reasonCodes(r))
			}
		})
	}
}

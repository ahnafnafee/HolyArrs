package downloads

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// copyDownloads adds n finished copies of the rig's download, each with its
// own hash, newer than the rig's own.
func copyDownloads(t *testing.T, x *dl41, n int) {
	t.Helper()
	rs, err := x.s.Read().QueryContext(context.Background(), "SELECT name FROM pragma_table_info('downloads') WHERE name != 'id'")
	if err != nil {
		t.Fatal(err)
	}
	var cols []string
	for rs.Next() {
		var c string
		if err := rs.Scan(&c); err != nil {
			t.Fatal(err)
		}
		cols = append(cols, c)
	}
	_ = rs.Close()
	list := strings.Join(cols, ", ")
	pick := make([]string, len(cols))
	for i, c := range cols {
		switch c {
		case "external_id":
			pick[i] = "?"
		case "state":
			pick[i] = "'finished'"
		case "progress":
			pick[i] = "1"
		default:
			pick[i] = c
		}
	}
	for i := 0; i < n; i++ {
		exec41(t, x.s, "INSERT INTO downloads ("+list+") SELECT "+strings.Join(pick, ", ")+" FROM downloads WHERE id = ?", fmt.Sprintf("%040x", i+1), x.dlID)
	}
}

type historyAnswer struct {
	Downloads []DownloadRow     `json:"downloads"`
	OwnRest   map[string]RestOf `json:"own_rest"`
}

func historyView(t *testing.T, url string) historyAnswer {
	t.Helper()
	var v historyAnswer
	if err := json.Unmarshal(do(t, "GET", url, "", 200), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func restCount(rest map[string]RestOf, stage string) int {
	n := 0
	for _, e := range rest {
		n += e.Stages[stage]
	}
	return n
}

// A long history never hides a download still in its Downloader, and the
// finished ones the answer leaves out are counted, so the tabs show real totals.
func TestDownloadsViewLongHistory(t *testing.T) {
	t.Parallel()
	x := seed41(t, mediafiles.SlotDownloading, "downloading")
	copyDownloads(t, x, 120)
	exec41(t, x.s, "UPDATE slots SET state = ? WHERE id = ?", string(mediafiles.SlotInLibrary), x.slotID)

	v := historyView(t, x.srv.URL+"/api/v1/downloads/view?limit=100")
	own, oldest := 0, false
	for _, r := range v.Downloads {
		if r.ClientItem {
			continue
		}
		own++
		if r.ID == x.dlID {
			oldest = r.Phase == "downloading"
		}
	}
	if own != 101 || !oldest {
		t.Fatalf("own rows %d (want the 100 newest and the one still downloading), oldest still downloading on the page: %v", own, oldest)
	}
	if got := restCount(v.OwnRest, "done"); got != 20 {
		t.Fatalf("own_rest done %d, want 20: %+v", got, v.OwnRest)
	}
	for k, e := range v.OwnRest {
		if e.Protocol != "torrent" {
			t.Fatalf("own_rest[%s] protocol %q", k, e.Protocol)
		}
	}

	// Asking for more than the whole history sends it all, and nothing is left to count.
	all := historyView(t, x.srv.URL+"/api/v1/downloads/view?limit=1000")
	if len(all.Downloads) != 121 || len(all.OwnRest) != 0 {
		t.Fatalf("limit=1000: %d rows, own_rest %+v", len(all.Downloads), all.OwnRest)
	}
}

// A limit over the most one answer carries is cut to that most, not
// quietly turned back into the default of 100.
func TestDownloadsViewLimitIsCut(t *testing.T) {
	t.Parallel()
	x := seed41(t, mediafiles.SlotInLibrary, "finished")
	copyDownloads(t, x, 150)
	v := historyView(t, x.srv.URL+fmt.Sprintf("/api/v1/downloads/view?limit=%d", ViewMax+1))
	if len(v.Downloads) != 151 || len(v.OwnRest) != 0 {
		t.Fatalf("%d rows, own_rest %+v", len(v.Downloads), v.OwnRest)
	}
}

package arrapi

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

// The season pass choice "existing" keeps only the episodes that have a
// file, as the old apps do: the episode without one is switched off.
func TestSeasonPassExisting(t *testing.T) {
	r := newPhoneRig(t)
	show, items := r.show("Lab Show", "4242", true, 2, func(k int) string { return pinDay(-k) })
	file := r.exec(`INSERT INTO files (created_at, created_by, updated_at, updated_by, version_id, relative_path, added_at, origin, placed_by, size)
		SELECT ?, '{}', ?, '{}', s.version_id, 'Lab Show/Season 1/S01E01.mkv', ?, 'imported', 'move', 1000 FROM slots s WHERE s.item_id = ?`, pinStamp, pinStamp, pinStamp, items[0])
	r.exec("UPDATE slots SET state = 'in_library', file_id = ? WHERE item_id = ?", file, items[0])
	body := `{"series":[{"id":` + itoa(show) + `,"monitored":true}],"monitoringOptions":{"monitor":"existing"}}`
	d := r.deps()
	d.Library = &library.Service{Store: r.st, Queue: r.q}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/sonarr/api/v3/seasonpass", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	Sonarr(d).ServeHTTP(rec, req)
	if b, _ := io.ReadAll(rec.Body); rec.Code != 202 {
		t.Fatalf("seasonpass: %d %s", rec.Code, b)
	}
	for i, want := range []int{1, 0} {
		var keep int
		if err := r.st.Read().QueryRow("SELECT keep_up_to_date FROM items WHERE id = ?", items[i]).Scan(&keep); err != nil || keep != want {
			t.Fatalf("episode %d kept %d, want %d (%v)", i+1, keep, want, err)
		}
	}
}

package arrapi

import (
	"encoding/json"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// seasonFolder reads the show's real choice: the naming setting until the
// show has its own. Sending back the value it read changes nothing; a
// different value, one by one or through the editor, becomes the show's.
func TestSeriesSeasonFolder(t *testing.T) {
	r := newPhoneRig(t)
	show, _ := r.show("Lab Show", "4242", true, 1, func(k int) string { return pinDay(-k) })
	call := func(method, path, body string) []byte {
		t.Helper()
		d := r.deps()
		d.Library = &library.Service{Store: r.st, Queue: r.q}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, "/sonarr/api/v3/"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		Sonarr(d).ServeHTTP(rec, req)
		b, _ := io.ReadAll(rec.Body)
		if rec.Code >= 300 {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, b)
		}
		return b
	}
	check := func(api bool, stored string) {
		t.Helper()
		var s struct {
			SeasonFolder bool `json:"seasonFolder"`
		}
		if err := json.Unmarshal(call("GET", "series/"+itoa(show), ""), &s); err != nil || s.SeasonFolder != api {
			t.Fatalf("seasonFolder %v, want %v (%v)", s.SeasonFolder, api, err)
		}
		var got string
		if err := r.st.Read().QueryRow("SELECT season_folders FROM titles WHERE id = ?", show).Scan(&got); err != nil || got != stored {
			t.Fatalf("stored %q, want %q (%v)", got, stored, err)
		}
	}
	check(true, "")
	call("PUT", "series/"+itoa(show), `{"id":`+itoa(show)+`,"seasonFolder":true}`)
	check(true, "")
	call("PUT", "series/"+itoa(show), `{"id":`+itoa(show)+`,"seasonFolder":false}`)
	check(false, "off")
	call("PUT", "series/editor", `{"seriesIds":[`+itoa(show)+`],"seasonFolder":true}`)
	check(true, "on")
	ns, err := mediafiles.ReadNaming(t.Context(), r.st.Read())
	if err != nil {
		t.Fatal(err)
	}
	ns.SeasonFolders = false
	if err := mediafiles.PutNamingSettings(t.Context(), r.st, ns, domain.System); err != nil {
		t.Fatal(err)
	}
	r.exec("UPDATE titles SET season_folders = '' WHERE id = ?", show)
	check(false, "")
}

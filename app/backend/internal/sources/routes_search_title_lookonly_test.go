package sources

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A search that may pick a Release is refused at once, with the reason, when
// every copy it asks for is in a look-only Library folder. A search that only
// lists Releases still runs, and so does one with a copy that can take it.
func TestSearchTitleRefusesLookOnly(t *testing.T) {
	f := seed(t, "http://127.0.0.1:1/")
	var title int64
	if err := f.s.Read().QueryRow("SELECT title_id FROM versions").Scan(&title); err != nil {
		t.Fatal(err)
	}
	m := http.NewServeMux()
	handed := func(w http.ResponseWriter, _ *http.Request, _ mediafiles.Title, _ TitleSearchIn) {
		w.WriteHeader(http.StatusAccepted)
	}
	(&TitleSearchHandlers{Store: f.s, Queue: jobs.New(f.s, jobs.Options{}), Show: handed, Artist: handed}).Routes(m)
	search := func(name, body string, want int) {
		t.Helper()
		rec := httptest.NewRecorder()
		m.ServeHTTP(rec, httptest.NewRequest("POST", "/api/v1/titles/"+strconv.FormatInt(title, 10)+"/search", strings.NewReader(body)))
		if rec.Code != want {
			t.Fatalf("%s %q: %d, want %d: %s", name, body, rec.Code, want, rec.Body)
		}
		if want == http.StatusConflict && !strings.Contains(rec.Body.String(), mediafiles.ErrLookOnly.Error()) {
			t.Fatalf("%s %q: no reason: %s", name, body, rec.Body)
		}
	}
	slot := `{"slot_id":` + strconv.FormatInt(f.slotID, 10) + `}`

	exec(t, f, "UPDATE library_folders SET look_only = 1")
	for _, kind := range []string{"movie", "show", "artist"} {
		exec(t, f, "UPDATE titles SET kind = ?", kind)
		search(kind, "", 409)
		search(kind, `{"choose":true}`, 409)
		search(kind, slot, 409)
		search(kind, `{"choose":false}`, 202)
	}

	// A second copy in a normal folder: the Title can be searched, its
	// look-only copy alone still can't.
	exec(t, f, "UPDATE titles SET kind = 'movie'")
	if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		lf := &mediafiles.LibraryFolder{Path: t.TempDir(), Kind: "movie", Label: "Other", Health: "ok", SameDiskAs: []int64{}}
		if _, err := database.Insert(tx, "library_folders", lf, domain.System); err != nil {
			return err
		}
		var item, pr int64
		if err := tx.QueryRow("SELECT item_id FROM slots").Scan(&item); err != nil {
			return err
		}
		if err := tx.QueryRow("SELECT pick_rules_id FROM versions").Scan(&pr); err != nil {
			return err
		}
		v := &mediafiles.Version{TitleID: title, Label: "4K", PickRulesID: pr, LibraryFolderID: lf.ID, FolderName: "Dune Part Two (2024)", KeepUpToDate: true}
		if _, err := database.Insert(tx, "versions", v, domain.System); err != nil {
			return err
		}
		_, err := database.Insert(tx, "slots", &mediafiles.Slot{ItemID: item, VersionID: v.ID, State: mediafiles.SlotWanted}, domain.System)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	search("two copies", "", 202)
	var queued, onLookOnly int
	_ = f.s.Read().QueryRow("SELECT count(*), coalesce(sum(json_extract(subject, '$.id') = ?), 0) FROM jobs WHERE kind = 'search_slot' AND dedupe_key LIKE 'hand_search_slot:%'", f.slotID).Scan(&queued, &onLookOnly)
	if queued != 1 || onLookOnly != 0 {
		t.Fatalf("two copies: %d hand searches, %d on the look-only copy; want 1 and 0", queued, onLookOnly)
	}
	search("look-only copy", slot, 409)
}

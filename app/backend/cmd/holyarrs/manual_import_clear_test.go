package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// The page's own route clears the Usenet job once the last video of it that
// no import could place is placed by hand.
func TestImportByHandRouteClearsTheUsenetJob(t *testing.T) {
	t.Parallel()
	srv, st, _ := lbLibSetup(t)
	url := srv.URL
	lbDo(t, "POST", url+"/api/v1/library-folders", fmt.Sprintf(`{"path":%q,"kind":"movie"}`, t.TempDir()), 201)
	lbDo(t, "POST", url+"/api/v1/titles", `{"id":"tmdb:693134"}`, 201)
	job := t.TempDir()
	lbDo(t, "PUT", url+"/api/v1/settings/import-folders", fmt.Sprintf(`{"extra_folders":[%q]}`, job), 200)
	src := filepath.Join(job, "Dune.Part.Two.2024.1080p.WEB-DL.x264-HOLYARRS.mkv")
	if err := os.WriteFile(src, []byte("video"), 0o644); err != nil {
		t.Fatal(err)
	}
	sab := &usenetFake{}
	did := addSab(t, st, sab.server(t))
	var slotID int64
	if err := st.Read().QueryRow("SELECT id FROM slots").Scan(&slotID); err != nil {
		t.Fatal(err)
	}
	if err := st.Write(context.Background(), func(tx *sql.Tx) error {
		if _, err := tx.Exec("UPDATE downloaders SET clear_finished = 1 WHERE id = ?", did); err != nil {
			return err
		}
		so := &domain.Source{Name: "S", Protocol: "usenet", Format: "newznab", URL: "http://example.invalid", Kinds: []string{}, Categories: map[string][]int{}, State: "enabled", Extra: map[string]string{}}
		if _, err := database.Insert(tx, "sources", so, domain.System); err != nil {
			return err
		}
		rel := &domain.Release{SourceID: so.ID, Name: "Dune.Part.Two.2024.1080p.WEB-DL.x264-HOLYARRS", LinkRef: "http://example.invalid/release.nzb", Protocol: "usenet", Size: 5,
			Flags: []string{}, Parsed: map[string]any{}, MatchedSlotIDs: []int64{}, Verdict: map[string]any{}, FoundBy: "auto_search", State: "chosen"}
		if _, err := database.Insert(tx, "releases", rel, domain.System); err != nil {
			return err
		}
		dl := &domain.Download{DownloaderID: did, ReleaseID: &rel.ID, SlotIDs: []int64{}, ExternalID: sabNew, State: "finished", FilesSeen: []domain.SeenFile{}, StartedBy: domain.System}
		if _, err := database.Insert(tx, "downloads", dl, domain.System); err != nil {
			return err
		}
		imp := &mediafiles.Import{DownloadID: &dl.ID, FromPath: job, Kind: "episodes", Mode: "auto", State: "partly_done", Result: []mediafiles.PlaceResult{},
			Plan: []mediafiles.PlanStep{{SourceFile: src, TargetSlotIDs: []int64{}, Method: "skip", Why: []string{}, Unmatched: true}}}
		_, err := database.Insert(tx, "imports", imp, domain.System)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	b := lbDo(t, "POST", url+"/api/v1/manual-import", fmt.Sprintf(`{"items":[{"path":%q,"slot_id":%d}]}`, src, slotID), 200)
	if !strings.Contains(string(b), `"placed":1`) {
		t.Fatalf("import %s", b)
	}
	if !strings.Contains(sab.saw(), ":delete:"+sabNew) {
		t.Fatalf("the job stayed in SABnzbd: %q", sab.saw())
	}
}

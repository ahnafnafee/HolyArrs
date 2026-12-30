package sources

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// checkParams asks for Dune: Part Two with the Good everyday Pick rules.
func checkParams(t *testing.T, f fixture) map[string]any {
	t.Helper()
	var pr int64
	if err := f.s.Read().QueryRow("SELECT id FROM pick_rules WHERE name = ?", mediafiles.GoodEverydayName).Scan(&pr); err != nil {
		t.Fatal(err)
	}
	return map[string]any{"tmdb": 693134, "imdb": "tt15239678", "name": "Dune: Part Two", "year": 2024, "pick_rules_id": pr, "by_hand": true}
}

// A check before the movie is in the Library lists the releases judged by
// the chosen Pick rules, stores nothing and moves no Slot.
func TestReleaseCheck_ListsWithoutStoring(t *testing.T) {
	f := seed(t, feedServer(t, duneFeed))
	sr := &Searcher{Store: f.s}
	j := runKind(t, f, sr, jobs.KindReleaseCheck, nil, checkParams(t, f))
	if j.State != "done" {
		t.Fatalf("check job %s: %+v", j.State, j.Error)
	}
	views, ok := sr.CheckResult(j.ID)
	if !ok || len(views) != 4 {
		t.Fatalf("want 4 releases, got %d (%v)", len(views), ok)
	}
	byName := map[string]ReleaseView{}
	for _, v := range views {
		byName[v.Name] = v
		if v.ID <= 0 {
			t.Errorf("%s has no id to pick it by", v.Name)
		}
	}
	if !byName["Dune.Part.Two.2024.1080p.WEB.H264-HOLYARRS"].Passed {
		t.Error("the 1080p WEB release should pass Good everyday")
	}
	if cam := byName["Dune.Part.Two.2024.HDCAM.x264-BAD"]; cam.Passed || !cam.NeedsForce {
		t.Errorf("the camera copy should fail and need force: %+v", cam)
	}
	if byName["Arcane.S01E01.1080p.WEB.H264-HOLYARRS"].Passed {
		t.Error("another title's release should not pass")
	}
	var n int
	_ = f.s.Read().QueryRow("SELECT count(*) FROM releases").Scan(&n)
	if n != 0 {
		t.Errorf("a check stored %d releases", n)
	}
	if st := slotState(t, f).State; st != mediafiles.SlotWanted {
		t.Errorf("a check moved the Slot to %s", st)
	}
}

// Picking a checked release once the movie is added stores it for the
// movie's Slot and chooses it; a failed one needs force.
func TestReleaseCheck_PickAfterAdd(t *testing.T) {
	f := seed(t, feedServer(t, duneFeed))
	sr := &Searcher{Store: f.s}
	j := runKind(t, f, sr, jobs.KindReleaseCheck, nil, checkParams(t, f))
	views, _ := sr.CheckResult(j.ID)
	var good, cam int64
	for _, v := range views {
		switch v.Name {
		case "Dune.Part.Two.2024.1080p.WEB.H264-HOLYARRS":
			good = v.ID
		case "Dune.Part.Two.2024.HDCAM.x264-BAD":
			cam = v.ID
		}
	}
	var titleID int64
	_ = f.s.Read().QueryRow("SELECT title_id FROM items LIMIT 1").Scan(&titleID)
	ctx := context.Background()
	by := domain.Actor{Kind: "user", ID: 1}

	var nf *NeedsForceError
	if _, err := sr.CheckPick(ctx, j.ID, cam, titleID, false, by); !errors.As(err, &nf) {
		t.Fatalf("camera copy without force: %v", err)
	}
	if st := slotState(t, f).State; st != mediafiles.SlotWanted {
		t.Fatalf("a refused pick moved the Slot to %s", st)
	}
	ch, err := sr.CheckPick(ctx, j.ID, good, titleID, false, by)
	if err != nil {
		t.Fatal(err)
	}
	if ch.SlotID != f.slotID || slotState(t, f).State != mediafiles.SlotChosen {
		t.Fatalf("choice %+v, slot %s", ch, slotState(t, f).State)
	}
	if rel := relByName(t, f, "Dune.Part.Two.2024.1080p.WEB.H264-HOLYARRS"); rel.State != "chosen" || rel.FoundBy != "hand_search" {
		t.Fatalf("release %s found by %s", rel.State, rel.FoundBy)
	}
	if _, err := sr.CheckPick(ctx, j.ID+99, good, titleID, false, by); !errors.Is(err, ErrCheckGone) {
		t.Fatalf("unknown check: %v", err)
	}
}

// A checked release's files are read from that release's own link, with
// the Source's key taken out as a stored link has it, and its protocol. A
// stored release with the same id belongs to another movie and is never read.
func TestReleaseCheck_FilesOfTheCheckedRelease(t *testing.T) {
	key := "zz9secret"
	feed := strings.Replace(duneFeed, "http://src/dune720.torrent", "http://src/dl/dune720.torrent?passkey="+key, 1)
	feed = strings.Replace(feed, "</channel>", `<item><title>Dune.Part.Two.2024.1080p.WEB-DL.DDP5.1-NZBGRP</title><pubDate>Sat, 10 Oct 2026 09:00:00 +0000</pubDate>
<enclosure url="http://src/dune.nzb" length="29588180" type="application/x-nzb"/></item></channel>`, 1)
	f := seed(t, feedServer(t, feed))
	if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE sources SET secret_ref = 7 WHERE id = ?", f.srcID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	sr := &Searcher{Store: f.s, Secrets: fakeSecrets{7: key}}
	j := runKind(t, f, sr, jobs.KindReleaseCheck, nil, checkParams(t, f))
	views, _ := sr.CheckResult(j.ID)
	ids := map[string]int64{}
	for _, v := range views {
		ids[v.Name] = v.ID
	}
	id, nzb := ids["Dune.Part.Two.2024.720p.HDTV.x264-OTHER"], ids["Dune.Part.Two.2024.1080p.WEB-DL.DDP5.1-NZBGRP"]
	if id == 0 || nzb == 0 {
		t.Fatalf("check found %v", ids)
	}
	err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO releases (id, created_at, created_by, updated_at, updated_by, source_id, name, link_ref, protocol, found_by)
			VALUES (?, '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}', ?, 'Another.Movie.1997.1080p.BluRay-GRP', 'http://src/another.torrent', 'torrent', 'feed')`, id, f.srcID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	var read []domain.Release
	sr.ReleaseFiles = func(_ context.Context, rel domain.Release) (any, error) {
		read = append(read, rel)
		return map[string]any{"files": []any{}, "total": 0}, nil
	}
	h := &Handlers{Store: f.s, Search: func() *Searcher { return sr }, Catalog: rigCatalog{}, OldApps: rigOldApps{},
		PartOn: func(parts.Part) bool { return true }}
	rt := webserver.NewRouter()
	h.Routes(rt)
	srv := httptest.NewServer(rt)
	t.Cleanup(srv.Close)

	base := srv.URL + "/api/v1/releases/check/" + strconv.FormatInt(j.ID, 10) + "/files/"
	do(t, "GET", base+strconv.FormatInt(id, 10), "", http.StatusOK)
	do(t, "GET", base+strconv.FormatInt(nzb, 10), "", http.StatusOK)
	if len(read) != 2 {
		t.Fatalf("read %d releases, want 2", len(read))
	}
	tor, usenet := read[0], read[1]
	if tor.Name != "Dune.Part.Two.2024.720p.HDTV.x264-OTHER" || tor.SourceID != f.srcID || tor.Protocol != "torrent" {
		t.Fatalf("read %+v, want the checked 720p release", tor)
	}
	if strings.Contains(tor.LinkRef, key) || !strings.HasPrefix(tor.LinkRef, "http://src/dl/dune720.torrent?passkey=") {
		t.Fatalf("link %q, want the 720p link with its key taken out", tor.LinkRef)
	}
	if usenet.Name != "Dune.Part.Two.2024.1080p.WEB-DL.DDP5.1-NZBGRP" || usenet.Protocol != "usenet" || usenet.LinkRef != "http://src/dune.nzb" {
		t.Fatalf("read %+v, want the checked usenet release", usenet)
	}
	// A release the kept check does not have, or a bad id, is not found.
	do(t, "GET", base+strconv.Itoa(len(views)+1), "", http.StatusNotFound)
	for _, bad := range []string{"0", "-1", "x"} {
		do(t, "GET", base+bad, "", http.StatusNotFound)
	}
	// A Job that is not a release check is not found, as the check's own list says.
	q := jobs.New(f.s, jobs.Options{})
	other, _, err := q.Enqueue(context.Background(), jobs.KindFeedCheck, nil, nil, "", domain.System)
	if err != nil {
		t.Fatal(err)
	}
	checkURL := func(id int64) string { return srv.URL + "/api/v1/releases/check/" + strconv.FormatInt(id, 10) }
	do(t, "GET", checkURL(other)+"/files/1", "", http.StatusNotFound)
	do(t, "GET", checkURL(other+99)+"/files/1", "", http.StatusNotFound)
	// A check still queued has no results yet, and an old check's results are gone: both answer 410.
	queued, _, err := q.Enqueue(context.Background(), jobs.KindReleaseCheck, nil, checkParams(t, f), "", domain.System)
	if err != nil {
		t.Fatal(err)
	}
	do(t, "GET", checkURL(queued)+"/files/1", "", http.StatusGone)
	sr.checks.mu.Lock()
	delete(sr.checks.m, j.ID)
	sr.checks.mu.Unlock()
	do(t, "GET", base+strconv.FormatInt(id, 10), "", http.StatusGone)
	if len(read) != 2 {
		t.Fatalf("a release that is not in the check was read: %+v", read[2:])
	}
}

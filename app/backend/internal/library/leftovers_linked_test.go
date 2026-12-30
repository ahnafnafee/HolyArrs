package library

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// A music file a track points at is never unmatched, even while its row
// still says found: not on the artist page, not in the Library count, and a
// scan leaves it alone. Files no listed track points at stay listed.
func TestLinkedTracksAreNotUnmatched(t *testing.T) {
	w := newUWorld(t)
	ctx := context.Background()
	id := w.ids["Main Band"]
	for _, n := range []string{"Short/01 - Alpha", "Short/02 - Beta", "Grown/01 - First", "Bootlegs/01 - Nope"} {
		flacFile(t, filepath.Join(w.lf.Path, "Main Band", filepath.FromSlash(n)+".flac"), 200000, 100)
	}
	if _, err := w.svc.Rescan(ctx, domain.System); err != nil {
		t.Fatal(err)
	}
	fileOf := func(rel string) int64 {
		var fid int64
		if err := w.s.Read().QueryRow("SELECT id FROM files WHERE relative_path = ?", "Main Band/"+rel).Scan(&fid); err != nil {
			t.Fatal(rel, err)
		}
		return fid
	}
	alpha, beta, first, nope := fileOf("Short/01 - Alpha.flac"), fileOf("Short/02 - Beta.flac"), fileOf("Grown/01 - First.flac"), fileOf("Bootlegs/01 - Nope.flac")
	link := func(fid, slot int64, slotIDs string) {
		runSQL(t, w.s, "UPDATE slots SET file_id = ?, state = 'in_library' WHERE id = ?", fid, slot)
		runSQL(t, w.s, "UPDATE files SET origin = 'found', leftover_reason = 'music_no_track', slot_ids = json(?) WHERE id = ?", slotIDs, fid)
	}
	runSQL(t, w.s, "UPDATE slots SET file_id = NULL, state = 'wanted'")
	link(alpha, w.slots["Short"][0], "[1]") // linked, the ids kept on the file as well
	link(beta, w.slots["Short"][1], "[]")   // linked, but the file does not say so
	link(first, w.slots["Grown"][0], "[1]") // linked only to a track that is gone from the album
	runSQL(t, w.s, "UPDATE items SET dropped_at = '2026-01-01T00:00:00Z' WHERE id = ?", w.items["Grown"][0])
	// Ids on the file, but no track points at it.
	runSQL(t, w.s, "UPDATE files SET origin = 'found', leftover_reason = 'music_no_album', slot_ids = '[1]' WHERE id = ?", nope)

	check := func(when string) {
		t.Helper()
		ls, _, err := w.svc.LeftoverList(ctx, id)
		if err != nil {
			t.Fatal(when, err)
		}
		got := map[int64]bool{}
		for _, l := range ls {
			got[l.FileID] = true
		}
		if len(got) != 2 || !got[first] || !got[nope] {
			t.Errorf("%s: listed %v, want %d and %d", when, got, first, nope)
		}
		if n, _, err := w.svc.UnmatchedMusic(ctx); err != nil || n != 2 {
			t.Errorf("%s: Library count %d %v, want 2", when, n, err)
		}
	}
	check("before a scan")
	if _, err := w.svc.Rescan(ctx, domain.System); err != nil {
		t.Fatal(err)
	}
	check("after a scan")
	// The scan puts the linked files right and leaves the others as they were.
	for fid, want := range map[int64]string{alpha: "adopted", beta: "adopted", first: "found", nope: "found"} {
		if f := fileRow(t, w.s, fid); f.Origin != want || want == "adopted" && (f.LeftoverReason != nil || len(f.SlotIDs) != 1) {
			t.Errorf("%s: %s %v, want %s", f.RelativePath, f.Origin, f.SlotIDs, want)
		}
	}
	if got := linkedPaths(t, w.s); got[w.slots["Short"][0]] != "Main Band/Short/01 - Alpha.flac" || got[w.slots["Short"][1]] != "Main Band/Short/02 - Beta.flac" {
		t.Errorf("a scan changed the links: %v", got)
	}

	// It is no leftover to match, but it can be taken off its track.
	out, err := w.svc.MatchLeftovers(ctx, id, []LeftoverMatch{{FileID: alpha, EpisodeIDs: []int64{w.items["Grown"][1]}}}, false, domain.System)
	if err != nil || out[0].Refused != "not_a_leftover" {
		t.Errorf("match a linked file: %+v %v", out, err)
	}
	if n, err := w.svc.UnmatchLeftovers(ctx, id, []int64{alpha, nope}, domain.System); err != nil || n != 1 {
		t.Errorf("unmatch: %d %v, want 1", n, err)
	}
	if got := linkedPaths(t, w.s); got[w.slots["Short"][0]] != "" {
		t.Errorf("still linked: %v", got)
	}
}

// Deleting a leftover never takes the copy that fills the movie.
func TestRemoveLeftoverKeepsTheLinkedCopy(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	lf := addFolder(t, s)
	rel := "Heat (1995)/Heat.1995.1080p.BluRay.mkv"
	writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(rel)), strings.Repeat("h", 50))
	svc := &Service{Store: s, Metadata: adoptTMDB, Now: func() time.Time { return now }}
	res, _ := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Heat (1995)", TMDB: "949"}}, domain.System)
	id := res[0].TitleID
	fid := *slotsOf(t, s, id)[0].FileID
	runSQL(t, s, "UPDATE files SET origin = 'found', leftover_reason = 'movie_has_file' WHERE id = ?", fid)
	if ls, err := svc.Leftovers(ctx, id); err != nil || len(ls) != 0 {
		t.Errorf("listed %+v %v", ls, err)
	}
	if out, err := svc.MatchLeftovers(ctx, id, []LeftoverMatch{{FileID: fid}}, true, domain.System); err != nil || out[0].Refused != "not_a_leftover" {
		t.Errorf("match: %+v %v", out, err)
	}
	var kept ErrFileKept
	if _, err := svc.RemoveLeftover(ctx, id, fid, domain.System); !errors.As(err, &kept) || !onDisk(lf, rel) {
		t.Fatalf("delete: %v", err)
	}
	// A scan of the title makes it an ordinary copy again: it can be deleted.
	if _, err := svc.RescanTitle(ctx, id, domain.System); err != nil {
		t.Fatal(err)
	}
	if p, err := svc.RemoveFileOf(ctx, id, fid, RemoveChoice{DeleteFiles: true}, true, domain.System); err != nil || len(p.Held) != 1 {
		t.Errorf("delete after a scan: %+v %v", p, err)
	}
}

// Restoring a deleted leftover in place of the copy the movie has makes it
// the movie's copy: it is adopted, no leftover, and can be deleted again.
func TestSwappedInLeftoverIsAdopted(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	lf := addFolder(t, s)
	dir := filepath.Join(lf.Path, "Heat (1995)")
	main, extra := filepath.Join(dir, "Heat.1995.1080p.BluRay.mkv"), filepath.Join(dir, "Heat.1995.720p.WEB.mkv")
	writeFile(t, main, strings.Repeat("h", 50))
	writeFile(t, extra, strings.Repeat("c", 20))
	svc := &Service{Store: s, Metadata: adoptTMDB, Now: func() time.Time { return now }}
	res, _ := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Heat (1995)", TMDB: "949"}}, domain.System)
	id := res[0].TitleID
	cp := foundByName(t, s, id)[filepath.Base(extra)]
	if _, err := svc.RemoveLeftover(ctx, id, cp.ID, domain.System); err != nil {
		t.Fatal(err)
	}
	// The movie's copy now sits where the leftover was.
	runSQL(t, s, "UPDATE files SET relative_path = ? WHERE id = ?", cp.RelativePath, *slotsOf(t, s, id)[0].FileID)
	writeFile(t, extra, strings.Repeat("h", 50))
	r, _, err := svc.RestoreHeld(ctx, []int64{cp.ID}, RestoreSwap, domain.System)
	if err != nil || len(r) != 1 || r[0].Result != "restored" {
		t.Fatalf("restore %+v %v", r, err)
	}
	sl := slotsOf(t, s, id)[0]
	f := fileRow(t, s, cp.ID)
	if sl.FileID == nil || *sl.FileID != cp.ID || f.Origin != "adopted" || f.LeftoverReason != nil || len(f.SlotIDs) != 1 || f.SlotIDs[0] != sl.ID {
		t.Fatalf("slot %+v file %+v", sl, f)
	}
	if ls, err := svc.Leftovers(ctx, id); err != nil || len(ls) != 0 {
		t.Errorf("listed %+v %v", ls, err)
	}
	if p, err := svc.RemoveFileOf(ctx, id, cp.ID, RemoveChoice{DeleteFiles: true}, true, domain.System); err != nil || len(p.Held) != 1 {
		t.Errorf("delete it again: %+v %v", p, err)
	}
}

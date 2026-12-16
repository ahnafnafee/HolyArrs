package library

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func TestCheckDiskFindsAndFixesStaleRecords(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	lf := addFolder(t, s)
	adoptTree(t, lf.Path)
	svc := &Service{Store: s, Metadata: adoptTMDB}
	if _, err := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Dune - Part Two (2024)", TMDB: "693134"}, {Folder: "Heat (1995) {tmdb-949}", TMDB: "949"}}, domain.System); err != nil {
		t.Fatal(err)
	}
	count := func(q string) (n int) {
		t.Helper()
		if err := s.Read().QueryRow(q).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	files := count("SELECT count(*) FROM files")
	if err := os.RemoveAll(filepath.Join(lf.Path, "Dune - Part Two (2024)")); err != nil {
		t.Fatal(err)
	}

	r, err := svc.CheckDisk(ctx, lf.ID)
	if err != nil {
		t.Fatal(err)
	}
	if r.GoneN == 0 || r.TitlesN != 1 || r.BackN != 0 || r.Empty || r.Reason != "" {
		t.Fatalf("report: %+v", r)
	}
	if count("SELECT count(*) FROM files WHERE state = 'missing'") != 0 {
		t.Fatal("a check changed records")
	}

	var ids []int64
	for _, e := range r.Gone {
		ids = append(ids, e.FileID)
	}
	res, err := svc.FixDisk(ctx, lf.ID, DiskFix{Missing: ids, Present: ids}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if res.Missing != len(ids) || res.Present != 0 || res.Skipped != len(ids) {
		t.Fatalf("fix: %+v", res)
	}
	if count("SELECT count(*) FROM files") != files {
		t.Fatal("a fix deleted records")
	}

	// The title with nothing on disk stays listed until the owner removes it.
	if r, err = svc.CheckDisk(ctx, lf.ID); err != nil || r.GoneN != 0 || r.TitlesN != 1 {
		t.Fatalf("after fix: %+v, %v", r, err)
	}
}

func TestCheckDiskEmptyAndMissingFolder(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	lf := addFolder(t, s)
	adoptTree(t, lf.Path)
	svc := &Service{Store: s, Metadata: adoptTMDB}
	if _, err := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Heat (1995) {tmdb-949}", TMDB: "949"}}, domain.System); err != nil {
		t.Fatal(err)
	}
	ents, err := os.ReadDir(lf.Path)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		if err := os.RemoveAll(filepath.Join(lf.Path, e.Name())); err != nil {
			t.Fatal(err)
		}
	}
	r, err := svc.CheckDisk(ctx, lf.ID)
	if err != nil || !r.Empty || r.GoneN == 0 {
		t.Fatalf("empty: %+v, %v", r, err)
	}
	fix := DiskFix{Missing: []int64{r.Gone[0].FileID}}
	if _, err := svc.FixDisk(ctx, lf.ID, fix, domain.System); !errors.Is(err, ErrNotMounted) {
		t.Fatalf("unconfirmed empty folder: %v", err)
	}
	fix.Mounted = true
	if res, err := svc.FixDisk(ctx, lf.ID, fix, domain.System); err != nil || res.Missing != 1 {
		t.Fatalf("confirmed: %+v, %v", res, err)
	}

	if err := os.Remove(lf.Path); err != nil {
		t.Fatal(err)
	}
	if r, err = svc.CheckDisk(ctx, lf.ID); err != nil || r.Reason == "" || r.Checked != 0 || r.TitlesN != 0 {
		t.Fatalf("folder gone: %+v, %v", r, err)
	}
}

// Most files gone while something is left in the folder (a share that
// dropped): the report says so and nothing is marked missing unasked.
func TestCheckDiskMostlyGoneNeedsMounted(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	lf := addFolder(t, s)
	adoptTree(t, lf.Path)
	svc := &Service{Store: s, Metadata: adoptTMDB}
	if _, err := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Dune - Part Two (2024)", TMDB: "693134"}, {Folder: "Heat (1995) {tmdb-949}", TMDB: "949"}}, domain.System); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"Dune - Part Two (2024)", "Heat (1995) {tmdb-949}"} {
		if err := os.RemoveAll(filepath.Join(lf.Path, d)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(lf.Path, ".placeholder"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := svc.CheckDisk(ctx, lf.ID)
	if err != nil || r.Empty || !r.MostlyGone || r.GoneN < 2 {
		t.Fatalf("report: %+v, %v", r, err)
	}
	fix := DiskFix{Missing: []int64{r.Gone[0].FileID}}
	if _, err := svc.FixDisk(ctx, lf.ID, fix, domain.System); !errors.Is(err, ErrNotMounted) {
		t.Fatalf("unconfirmed: %v", err)
	}
	fix.Mounted = true
	if res, err := svc.FixDisk(ctx, lf.ID, fix, domain.System); err != nil || res.Missing != 1 {
		t.Fatalf("confirmed: %+v, %v", res, err)
	}
}

func TestMostlyGoneMatchesRescan(t *testing.T) {
	for _, c := range []struct {
		gone, known int
		want        bool
	}{{1, 1, false}, {2, 2, true}, {2, 3, false}, {9, 10, false}, {10, 19, true}, {10, 20, false}} {
		if got := mostlyGone(c.gone, c.known); got != c.want {
			t.Errorf("mostlyGone(%d, %d) = %v", c.gone, c.known, got)
		}
	}
}

// Removing titles: each is looked at again, an at-risk folder needs mounted,
// and no file is touched.
func TestFixDiskRemovesOnlyTitlesStillOffDisk(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	lf := addFolder(t, s)
	adoptTree(t, lf.Path)
	svc := &Service{Store: s, Metadata: adoptTMDB}
	if _, err := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Dune - Part Two (2024)", TMDB: "693134"}, {Folder: "Heat (1995) {tmdb-949}", TMDB: "949"}}, domain.System); err != nil {
		t.Fatal(err)
	}
	dune := filepath.Join(lf.Path, "Dune - Part Two (2024)")
	kept := filepath.Join(t.TempDir(), "dune")
	if err := os.Rename(dune, kept); err != nil {
		t.Fatal(err)
	}
	r, err := svc.CheckDisk(ctx, lf.ID)
	if err != nil || len(r.Titles) != 1 {
		t.Fatalf("report: %+v, %v", r, err)
	}
	id := r.Titles[0].ID
	heat := func() (id int64) {
		_ = s.Read().QueryRow("SELECT id FROM titles WHERE name LIKE 'Heat%'").Scan(&id)
		return id
	}()

	// Back on disk since the check, and a title with its files there: both stay.
	if err := os.Rename(kept, dune); err != nil {
		t.Fatal(err)
	}
	res, err := svc.FixDisk(ctx, lf.ID, DiskFix{Remove: []int64{id, heat}}, domain.System)
	if err != nil || res.Removed != 0 || res.Skipped != 2 {
		t.Fatalf("stale remove: %+v, %v", res, err)
	}

	if err := os.Rename(dune, kept); err != nil {
		t.Fatal(err)
	}
	if res, err = svc.FixDisk(ctx, lf.ID, DiskFix{Remove: []int64{id}}, domain.System); err != nil || res.Removed != 1 {
		t.Fatalf("remove: %+v, %v", res, err)
	}
	var state string
	_ = s.Read().QueryRow("SELECT state FROM titles WHERE id = ?", id).Scan(&state)
	if state != "removed" {
		t.Fatalf("title state %q", state)
	}
	if _, err := os.Stat(kept); err != nil {
		t.Fatal("a file was touched")
	}

	// The whole folder emptied: removing needs mounted.
	ents, err := os.ReadDir(lf.Path)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		if err := os.RemoveAll(filepath.Join(lf.Path, e.Name())); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.FixDisk(ctx, lf.ID, DiskFix{Remove: []int64{heat}}, domain.System); !errors.Is(err, ErrNotMounted) {
		t.Fatalf("unmounted remove: %v", err)
	}
	if res, err = svc.FixDisk(ctx, lf.ID, DiskFix{Remove: []int64{heat}, Mounted: true}, domain.System); err != nil || res.Removed != 1 {
		t.Fatalf("confirmed remove: %+v, %v", res, err)
	}
}

// A file renamed only in letter case is not reported gone: a rescan relinks it.
func TestCheckDiskCaseRenameIsNotGone(t *testing.T) {
	skipUnlessCaseSensitive(t)
	ctx := context.Background()
	s := open(t)
	lf := addFolder(t, s)
	adoptTree(t, lf.Path)
	svc := &Service{Store: s, Metadata: adoptTMDB}
	if _, err := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Heat (1995) {tmdb-949}", TMDB: "949"}}, domain.System); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(lf.Path, "Heat (1995) {tmdb-949}"), filepath.Join(lf.Path, "HEAT (1995) {tmdb-949}")); err != nil {
		t.Fatal(err)
	}
	if r, err := svc.CheckDisk(ctx, lf.ID); err != nil || r.GoneN != 0 || r.TitlesN != 0 {
		t.Fatalf("report: %+v, %v", r, err)
	}
}

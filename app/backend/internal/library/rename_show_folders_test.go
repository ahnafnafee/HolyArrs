package library

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

type showWorld struct {
	svc *Service
	s   *database.Store
	lf  mediafiles.LibraryFolder
}

func newShowWorld(t *testing.T) *showWorld {
	t.Helper()
	s := open(t)
	lf, err := AddFolder(context.Background(), s, FolderInput{Path: t.TempDir(), Kind: "show", Label: "Shows"}, nil, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	return &showWorld{svc: &Service{Store: s, Now: func() time.Time { return now }}, s: s, lf: lf}
}

type testShow struct {
	id, version int64
	files       []mediafiles.File
}

// addShow records a show in folder with eps imported episodes of season 1,
// each written to disk at its release name.
func (w *showWorld) addShow(t *testing.T, name string, year int, folder string, eps int) testShow {
	t.Helper()
	ctx := context.Background()
	var out testShow
	err := w.s.Write(ctx, func(tx *sql.Tx) error {
		ti := mediafiles.Title{Kind: "show", Name: name, SortName: strings.ToLower(name), Year: &year, Aliases: []string{},
			SourceIDs: map[string]string{"tmdb": fmt.Sprint(1000 + len(name) + year)}, MetadataSource: "tmdb", NewPartsPolicy: "all",
			ReleaseGate: "released", Status: "running", State: "active", GateDriver: "none", WhyAdded: "by_hand", MusicTypes: []string{}, Artwork: []string{},
			MusicSecondary: []string{}, MusicStatuses: []string{}, Genres: []string{}, People: []string{}, Directors: []string{}, Tags: []string{}}
		id, err := database.Insert(tx, "titles", &ti, domain.System)
		if err != nil {
			return err
		}
		var rules int64
		if err := tx.QueryRow("SELECT id FROM pick_rules ORDER BY id LIMIT 1").Scan(&rules); err != nil {
			return err
		}
		v := mediafiles.Version{TitleID: id, Label: "Main", PickRulesID: rules, LibraryFolderID: w.lf.ID, FolderName: folder, IsMain: true, AudioLanguages: []string{}}
		vid, err := database.Insert(tx, "versions", &v, domain.System)
		if err != nil {
			return err
		}
		out.id, out.version = id, vid
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= eps; i++ {
		out.files = append(out.files, w.addEpisode(t, out, name, folder, i))
	}
	return out
}

func (w *showWorld) addEpisode(t *testing.T, sh testShow, name, folder string, n int) mediafiles.File {
	t.Helper()
	ctx := context.Background()
	release := fmt.Sprintf("%s.S01E%02d.1080p.WEB.H264-GRP", strings.ReplaceAll(name, " ", "."), n)
	rel := path.Join(folder, release+".mkv")
	writeFile(t, filepath.Join(w.lf.Path, filepath.FromSlash(rel)), "video:"+rel)
	var f mediafiles.File
	err := w.s.Write(ctx, func(tx *sql.Tx) error {
		season, ep, title := 1, n, fmt.Sprintf("Part %d", n)
		it := mediafiles.Item{TitleID: sh.id, Kind: "episode", Numbers: mediafiles.Numbers{Season: &season, Episode: &ep}, Name: &title, SourceIDs: map[string]string{}}
		itemID, err := database.Insert(tx, "items", &it, domain.System)
		if err != nil {
			return err
		}
		sl := mediafiles.Slot{ItemID: itemID, VersionID: sh.version, State: mediafiles.SlotInLibrary}
		slotID, err := database.Insert(tx, "slots", &sl, domain.System)
		if err != nil {
			return err
		}
		f = mediafiles.File{SlotIDs: []int64{slotID}, VersionID: sh.version, RelativePath: rel, Size: 10, AddedAt: now, Languages: []string{},
			MediaInfo: map[string]any{}, ReleaseName: &release, Origin: "imported", PlacedBy: "hardlink", Role: "main", State: "present"}
		f.ID, err = database.Insert(tx, "files", &f, domain.System)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func (w *showWorld) exists(rel string) bool {
	_, err := os.Lstat(filepath.Join(w.lf.Path, filepath.FromSlash(rel)))
	return err == nil
}

func (w *showWorld) folderOf(t *testing.T, version int64) string {
	t.Helper()
	var f string
	if err := w.s.Read().QueryRow("SELECT folder_name FROM versions WHERE id = ?", version).Scan(&f); err != nil {
		t.Fatal(err)
	}
	return f
}

func (w *showWorld) pathOf(t *testing.T, fileID int64) string {
	t.Helper()
	var p string
	if err := w.s.Read().QueryRow("SELECT relative_path FROM files WHERE id = ?", fileID).Scan(&p); err != nil {
		t.Fatal(err)
	}
	return p
}

func setShowNaming(t *testing.T, s *database.Store, change func(*mediafiles.NamingSettings)) {
	t.Helper()
	ns, err := mediafiles.ReadNaming(context.Background(), s.Read())
	if err != nil {
		t.Fatal(err)
	}
	change(&ns)
	if err := mediafiles.PutNamingSettings(context.Background(), s, ns, domain.System); err != nil {
		t.Fatal(err)
	}
}

func planShows(t *testing.T, w *showWorld, on bool, ids ...int64) ([]RenameStep, string) {
	t.Helper()
	plan, hash, err := PlanRenameHashedWith(context.Background(), w.s.Read(), ids, on)
	if err != nil {
		t.Fatal(err)
	}
	return plan, hash
}

func keptWhy(plan []RenameStep, title int64) string {
	for _, st := range plan {
		if st.TitleID == title && st.FolderKept != "" {
			return st.FolderKept
		}
	}
	return ""
}

// Off: the plan is the one of today (same hash) and the folder stays.
// On: the folder is renamed, every stored path follows, artwork and a
// subtitle go with it and the old folder is gone.
func TestRenameShowFolderOffAndOn(t *testing.T) {
	w := newShowWorld(t)
	ctx := context.Background()
	sh := w.addShow(t, "Lab Show", 2025, "lab.show.old", 2)
	writeFile(t, filepath.Join(w.lf.Path, "lab.show.old", "poster.jpg"), "art")
	writeFile(t, filepath.Join(w.lf.Path, "lab.show.old", "extras", "notes.txt"), "notes")
	sub := strings.TrimSuffix(sh.files[0].RelativePath, ".mkv") + ".en.srt"
	writeFile(t, filepath.Join(w.lf.Path, filepath.FromSlash(sub)), "1\n00:00:01,000 --> 00:00:02,000\nhi\n")
	// Rows that are not episodes on disk still follow the folder.
	var art, gone int64
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		a := mediafiles.File{VersionID: sh.version, RelativePath: "lab.show.old/poster.jpg", AddedAt: now, Languages: []string{}, SlotIDs: []int64{},
			MediaInfo: map[string]any{}, Origin: "imported", PlacedBy: "copy", Role: "artwork", State: "present"}
		var err error
		if art, err = database.Insert(tx, "files", &a, domain.System); err != nil {
			return err
		}
		g := mediafiles.File{VersionID: sh.version, RelativePath: "lab.show.old/Lab.Show.S01E09.mkv", AddedAt: now, Languages: []string{}, SlotIDs: []int64{},
			MediaInfo: map[string]any{}, Origin: "imported", PlacedBy: "move", Role: "main", State: "gone"}
		gone, err = database.Insert(tx, "files", &g, domain.System)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	plain, err := PlanRename(ctx, w.s.Read(), []int64{sh.id})
	if err != nil {
		t.Fatal(err)
	}
	_, hashOld, _ := PlanRenameHashed(ctx, w.s.Read(), []int64{sh.id})
	off, hashOff := planShows(t, w, false, sh.id)
	if hashOff != hashOld || len(off) != len(plain) {
		t.Fatalf("off differs from today: %s %s", hashOff, hashOld)
	}
	for _, st := range off {
		if !strings.HasPrefix(st.To, "lab.show.old/") || st.FolderTo != "" {
			t.Fatalf("off moved the folder: %+v", st)
		}
	}
	on, hashOn := planShows(t, w, true, sh.id)
	if hashOn == hashOff {
		t.Fatal("same hash with show folders on")
	}
	for _, st := range on {
		if st.FolderTo != "Lab Show (2025)" || !strings.HasPrefix(st.To, "Lab Show (2025)/Season 1/") || st.Skip != "" {
			t.Fatalf("on: %+v", st)
		}
	}
	if n, err := w.svc.ApplyRename(ctx, on, 0, domain.System); err != nil || n != 2 {
		t.Fatalf("renamed %d %v", n, err)
	}
	if got := w.folderOf(t, sh.version); got != "Lab Show (2025)" {
		t.Fatalf("version folder %q", got)
	}
	for _, f := range sh.files {
		if p := w.pathOf(t, f.ID); !strings.HasPrefix(p, "Lab Show (2025)/Season 1/") || !w.exists(p) {
			t.Fatalf("episode at %q", p)
		}
	}
	if p := w.pathOf(t, art); p != "Lab Show (2025)/poster.jpg" || !w.exists(p) {
		t.Fatalf("artwork at %q", p)
	}
	if p := w.pathOf(t, gone); p != "Lab Show (2025)/Lab.Show.S01E09.mkv" {
		t.Fatalf("gone row at %q", p)
	}
	if !w.exists("Lab Show (2025)/extras/notes.txt") || w.exists("lab.show.old") {
		t.Fatal("the rest did not follow, or the old folder stays")
	}
	var subs int
	_ = w.s.Read().QueryRow("SELECT COUNT(*) FROM rename_steps WHERE part = 'subtitle' AND state = 'done'").Scan(&subs)
	if subs != 1 {
		t.Fatalf("subtitle steps done %d", subs)
	}
	if again, _ := planShows(t, w, true, sh.id); len(again) != 0 {
		t.Fatalf("still to do: %+v", again)
	}
}

// A crash at each stage leaves a run the next recovery finishes.
func TestRenameShowFolderCrashes(t *testing.T) {
	for _, stage := range []string{"before_move", "after_move", "before_folder"} {
		t.Run(stage, func(t *testing.T) {
			w := newShowWorld(t)
			ctx := context.Background()
			sh := w.addShow(t, "Lab Show", 2025, "lab.show.old", 2)
			writeFile(t, filepath.Join(w.lf.Path, "lab.show.old", "fanart.jpg"), "art")
			plan, _ := planShows(t, w, true, sh.id)
			renameCrash = func(at string) error {
				if at == stage {
					return errors.New("power cut")
				}
				return nil
			}
			_, err := w.svc.ApplyRename(ctx, plan, 0, domain.System)
			renameCrash = nil
			if err == nil {
				t.Fatal("no crash")
			}
			// A cut-off run counts as pending, so no new folder plan is made meanwhile.
			if _, err := w.svc.RecoverRenames(ctx, domain.System); err != nil {
				t.Fatalf("recover: %v", err)
			}
			if got := w.folderOf(t, sh.version); got != "Lab Show (2025)" {
				t.Fatalf("version folder %q", got)
			}
			var pending int
			_ = w.s.Read().QueryRow("SELECT COUNT(*) FROM rename_steps WHERE state = 'pending'").Scan(&pending)
			if pending != 0 {
				t.Fatalf("%d steps pending", pending)
			}
			// A crash before a file moved failed that step: the show stays
			// whole in one folder either way, and every row is on disk.
			folder := w.folderOf(t, sh.version)
			for _, f := range sh.files {
				p := w.pathOf(t, f.ID)
				if !strings.HasPrefix(p, folder+"/") || !w.exists(p) {
					t.Fatalf("episode row %q, folder %q", p, folder)
				}
			}
			if folder == "Lab Show (2025)" && (w.exists("lab.show.old") || !w.exists("Lab Show (2025)/fanart.jpg")) {
				t.Fatal("old folder left behind")
			}
		})
	}
}

// Shows whose folder must stay say why, and their folder stays.
func TestRenameShowFolderSkips(t *testing.T) {
	ctx := context.Background()
	t.Run("found file", func(t *testing.T) {
		w := newShowWorld(t)
		sh := w.addShow(t, "Lab Show", 2025, "lab.show.old", 1)
		_ = w.s.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE files SET origin = 'found' WHERE id = ?", sh.files[0].ID)
			return err
		})
		plan, _ := planShows(t, w, true, sh.id)
		if why := keptWhy(plan, sh.id); !strings.Contains(why, "found on disk") {
			t.Fatalf("plan %+v", plan)
		}
	})
	t.Run("shared folder", func(t *testing.T) {
		w := newShowWorld(t)
		sh := w.addShow(t, "Lab Show", 2025, "lab.show.old", 1)
		_ = w.s.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE versions SET shared_folder = 1 WHERE id = ?", sh.version)
			return err
		})
		plan, _ := planShows(t, w, true, sh.id)
		if why := keptWhy(plan, sh.id); !strings.Contains(why, "shared") {
			t.Fatalf("plan %+v", plan)
		}
		if _, err := w.svc.ApplyRename(ctx, plan, 0, domain.System); err != nil {
			t.Fatal(err)
		}
		if w.folderOf(t, sh.version) != "lab.show.old" || !w.exists("lab.show.old") {
			t.Fatal("moved")
		}
	})
	t.Run("another show uses the folder", func(t *testing.T) {
		w := newShowWorld(t)
		sh := w.addShow(t, "Lab Show", 2025, "lab.show.old", 1)
		w.addShow(t, "Other", 2020, "LAB.SHOW.OLD", 0)
		plan, _ := planShows(t, w, true, sh.id)
		if why := keptWhy(plan, sh.id); !strings.Contains(why, "another show") {
			t.Fatalf("plan %+v", plan)
		}
	})
	t.Run("target exists", func(t *testing.T) {
		w := newShowWorld(t)
		sh := w.addShow(t, "Lab Show", 2025, "lab.show.old", 1)
		writeFile(t, filepath.Join(w.lf.Path, "Lab Show (2025)", "keep.txt"), "x")
		plan, _ := planShows(t, w, true, sh.id)
		if why := keptWhy(plan, sh.id); !strings.Contains(why, "already there") {
			t.Fatalf("plan %+v", plan)
		}
		for _, st := range plan {
			if st.To != "" && !strings.HasPrefix(st.To, "lab.show.old/") {
				t.Fatalf("moves anyway: %+v", st)
			}
		}
	})
	t.Run("two shows same target", func(t *testing.T) {
		w := newShowWorld(t)
		a := w.addShow(t, "Lab Show", 2025, "lab.show.a", 1)
		b := w.addShow(t, "Lab Show", 2025, "lab.show.b", 1)
		plan, _ := planShows(t, w, true, a.id, b.id)
		moving := 0
		for _, st := range plan {
			if st.FolderTo != "" {
				moving++
			}
		}
		why := keptWhy(plan, a.id) + keptWhy(plan, b.id)
		if moving != 1 || !strings.Contains(why, "in this rename") {
			t.Fatalf("plan %+v", plan)
		}
	})
	t.Run("untracked video", func(t *testing.T) {
		w := newShowWorld(t)
		sh := w.addShow(t, "Lab Show", 2025, "lab.show.old", 1)
		writeFile(t, filepath.Join(w.lf.Path, "lab.show.old", "bonus.mkv"), "v")
		plan, _ := planShows(t, w, true, sh.id)
		if why := keptWhy(plan, sh.id); !strings.Contains(why, "bonus.mkv") {
			t.Fatalf("plan %+v", plan)
		}
	})
}

// A case-only change renames the folder and the next plan is empty.
func TestRenameShowFolderCaseOnly(t *testing.T) {
	w := newShowWorld(t)
	ctx := context.Background()
	sh := w.addShow(t, "Lab Show", 2025, "lab show (2025)", 2)
	plan, _ := planShows(t, w, true, sh.id)
	if len(plan) != 2 || plan[0].FolderTo != "Lab Show (2025)" {
		t.Fatalf("plan %+v", plan)
	}
	if _, err := w.svc.ApplyRename(ctx, plan, 0, domain.System); err != nil {
		t.Fatal(err)
	}
	if w.folderOf(t, sh.version) != "Lab Show (2025)" || !ExactName(filepath.Join(w.lf.Path, "Lab Show (2025)")) {
		t.Fatal("case not changed")
	}
	if !FoldsCase(w.lf.Path) && w.exists("lab show (2025)") {
		t.Fatal("old folder left")
	}
	if again, _ := planShows(t, w, true, sh.id); len(again) != 0 {
		t.Fatalf("again %+v", again)
	}
}

// A second copy keeps its [label]; a show without season folders moves
// its episodes straight into the new folder.
func TestRenameShowFolderLabelAndFlatSeasons(t *testing.T) {
	w := newShowWorld(t)
	ctx := context.Background()
	setShowNaming(t, w.s, func(ns *mediafiles.NamingSettings) { ns.SeasonFolders = false })
	sh := w.addShow(t, "Lab Show", 2025, "lab.show [4K]", 1)
	_ = w.s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE versions SET is_main = 0, label = '4K' WHERE id = ?", sh.version)
		return err
	})
	plan, _ := planShows(t, w, true, sh.id)
	if len(plan) != 1 || plan[0].FolderTo != "Lab Show (2025) [4K]" || path.Dir(plan[0].To) != "Lab Show (2025) [4K]" {
		t.Fatalf("plan %+v", plan)
	}
	if _, err := w.svc.ApplyRename(ctx, plan, 0, domain.System); err != nil {
		t.Fatal(err)
	}
	if w.folderOf(t, sh.version) != "Lab Show (2025) [4K]" || w.exists("lab.show [4K]") {
		t.Fatal("not moved")
	}
}

// Without season folders and with show folders off, a rename never moves
// a show's folder by guessing from its file.
func TestRenameShowFolderNoGuessWhenOff(t *testing.T) {
	w := newShowWorld(t)
	ctx := context.Background()
	setShowNaming(t, w.s, func(ns *mediafiles.NamingSettings) { ns.SeasonFolders = false })
	sh := w.addShow(t, "Lab Show", 2025, "lab.show.old", 1)
	plan, _ := planShows(t, w, false, sh.id)
	if _, err := w.svc.ApplyRename(ctx, plan, 0, domain.System); err != nil {
		t.Fatal(err)
	}
	if w.folderOf(t, sh.version) != "lab.show.old" {
		t.Fatal("folder changed")
	}
}

// A plan over 10,000 shows with show folders on stays quick.
func TestRenameShowFolderPlanScales(t *testing.T) {
	if testing.Short() {
		t.Skip("slow")
	}
	w := newShowWorld(t)
	ctx := context.Background()
	const n = 10000
	err := w.s.Write(ctx, func(tx *sql.Tx) error {
		var rules int64
		if err := tx.QueryRow("SELECT id FROM pick_rules ORDER BY id LIMIT 1").Scan(&rules); err != nil {
			return err
		}
		for i := 0; i < n; i++ {
			year := 2000
			name := fmt.Sprintf("Show %05d", i)
			ti := mediafiles.Title{Kind: "show", Name: name, SortName: name, Year: &year, Aliases: []string{}, SourceIDs: map[string]string{},
				MetadataSource: "tmdb", NewPartsPolicy: "all", ReleaseGate: "released", Status: "running", State: "active", GateDriver: "none", WhyAdded: "by_hand",
				MusicTypes: []string{}, Artwork: []string{}, MusicSecondary: []string{}, MusicStatuses: []string{}, Genres: []string{}, People: []string{}, Directors: []string{}, Tags: []string{}}
			id, err := database.Insert(tx, "titles", &ti, domain.System)
			if err != nil {
				return err
			}
			v := mediafiles.Version{TitleID: id, Label: "Main", PickRulesID: rules, LibraryFolderID: w.lf.ID, FolderName: fmt.Sprintf("show.%05d", i), IsMain: true, AudioLanguages: []string{}}
			if _, err := database.Insert(tx, "versions", &v, domain.System); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sh := w.addShow(t, "Lab Show", 2025, "lab.show.old", 1)
	start := time.Now()
	plan, _ := planShows(t, w, true)
	if d := time.Since(start); d > 30*time.Second {
		t.Fatalf("plan took %v", d)
	}
	if len(plan) != 1 || plan[0].TitleID != sh.id || plan[0].FolderTo == "" {
		t.Fatalf("plan %+v", plan)
	}
}

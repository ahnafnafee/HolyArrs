package library

import (
	"cmp"
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// #3007: folder names and cut names read the tag, too.
func TestEditionTagFolderAndCutNames(t *testing.T) {
	for _, n := range []string{"Blade Runner {edition-Final Cut} (1982)", "Blade Runner (1982) {edition-Final Cut}", "Blade.Runner.(1982).{edition-Final.Cut}", "Blade Runner 1982 {edition-Final Cut}"} {
		if title, year := FolderName(n); title != "Blade Runner" || year != 1982 {
			t.Errorf("FolderName(%q) = %q %d", n, title, year)
		}
	}
	if title, year := FolderName("Movie Uncut (2010) {edition-4K Restoration}"); title != "Movie Uncut" || year != 2010 {
		t.Errorf("quality words in the tag cut the title: %q %d", title, year)
	}
	for in, want := range map[string]string{
		"Movie (1994) - {edition-Final Cut}":                   "Final Cut",
		"Movie (1994) - Black and White {edition-Noir}":        "Noir",
		"Dune - Part Two (2024) {edition-Final Cut}":           "Final Cut",
		"Movie (1994) - International Cut":                     "International Cut",
		"Dune - Part Two (2024) {edition-" + longEdition + "}": "Other cut",
	} {
		if got := CutName(in); got != want {
			t.Errorf("CutName(%q) = %q, want %q", in, got, want)
		}
	}
}

const longEdition = "Extended Director's Cut Remastered in Black and White"

// #3007: an adopted copy gets the edition of its tag, and a rename keeps it.
func TestEditionTagAdoptedCopyKeepsItsName(t *testing.T) {
	for _, edition := range []string{"Final Cut", "Director's Cut", longEdition} {
		svc, s, lf, id := renameWorld(t)
		ctx := context.Background()
		v := versionsOf(t, s, id)[0]
		rel := v.FolderName + "/Dune - Part Two (2024) {edition-" + edition + "}.mkv"
		writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(rel)), "video")
		f, err := svc.AdoptMovieCopy(ctx, id, v.ID, CopyAdoption{RelativePath: rel}, domain.System)
		if err != nil {
			t.Fatal(err)
		}
		if got := f.MediaInfo["edition"]; got != edition {
			t.Fatalf("edition %v, want %q", got, edition)
		}
		if err := mediafiles.PutNamingSettings(ctx, s, mediafiles.NamingSettings{FilePattern: "{title} ({year})", FolderPattern: mediafiles.DefaultFolderPattern,
			Colon: mediafiles.ColonSpaceDashSpace, Illegal: mediafiles.IllegalReplace, RenameOnImport: true}, domain.System); err != nil {
			t.Fatal(err)
		}
		steps, err := PlanRename(ctx, s.Read(), []int64{id})
		if err != nil {
			t.Fatal(err)
		}
		for _, st := range steps {
			if st.Skip == "" && st.To != rel {
				t.Errorf("rename would change %q to %q", st.From, st.To)
			}
		}
	}
}

// #3007: a file added before the tag was read gets its edition on the next
// rescan, once; a confirmed edition stays, and a rename keeps the tag before.
func TestEditionTagHealsAnAddedCopy(t *testing.T) {
	for name, c := range map[string]struct{ stored, source, tag, want string }{
		"unknown":        {"", "unknown", "Final Cut", "Final Cut"},
		"part of it":     {"Extended", "name", "Ultimate Extended Edition", "Ultimate Extended Edition"},
		"same cut":       {"Extended", "name", "Extended Edition", "Extended Edition"},
		"confirmed":      {"Workprint", "confirmed", "Final Cut", "Workprint"},
		"two tags":       {"", "unknown", "Final Cut} {edition-Workprint", ""},
		"nothing to say": {"", "unknown", "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			svc, s, lf, id := renameWorld(t)
			ctx := context.Background()
			v := versionsOf(t, s, id)[0]
			rel := v.FolderName + "/Dune - Part Two (2024) {edition-" + c.tag + "}.mkv"
			writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(rel)), "video")
			f, err := svc.AdoptMovieCopy(ctx, id, v.ID, CopyAdoption{RelativePath: rel}, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			f.MediaInfo["edition"], f.MediaInfo["edition_source"] = c.stored, c.source // as 1.4.17 stored it
			if err := svc.updateFileInspection(ctx, f.ID, f.MediaInfo, domain.System); err != nil {
				t.Fatal(err)
			}
			if got := fileFacts(mediafiles.Title{}, fileRow(t, s, f.ID)).Edition; got != c.want {
				t.Errorf("a rename before the rescan uses %q, want %q", got, c.want)
			}
			if _, err := svc.Rescan(ctx, domain.System); err != nil {
				t.Fatal(err)
			}
			row := fileRow(t, s, f.ID)
			if got := row.MediaInfo["edition"]; got != c.want {
				t.Errorf("after a rescan %v, want %q", got, c.want)
			}
			if row.MediaInfo["inspection_size"] == nil {
				t.Error("the other facts were lost")
			}
			if _, again := withTagEdition(row.RelativePath, row.MediaInfo); again {
				t.Error("the next rescan would write it again")
			}
		})
	}
}

// #3007: a Version that asks for an edition stops looking for a better copy
// once a rescan reads that edition from its file's tag.
func TestEditionTagSettlesItsVersion(t *testing.T) {
	for tag, good := range map[string]bool{"{edition-The Final Cut}": true, "{edition-Workprint}": false, "Final Cut {edition-4K}": true} {
		svc, s, lf, id := renameWorld(t)
		ctx := context.Background()
		f := putFile(t, s, lf, id, "Dune - Part Two (2024)/Dune - Part Two (2024) "+tag+".mkv", "Dune.Part.Two.2024.2160p.UHD.BluRay.Remux.TrueHD.Atmos.7.1.HEVC-GRP", "imported")
		if err := s.Write(ctx, func(tx *sql.Tx) error {
			if _, err := tx.Exec("UPDATE versions SET edition = 'Final Cut' WHERE id = ?", f.VersionID); err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE files SET media_info = json('{"edition":"","edition_source":"unknown"}') WHERE id = ?`, f.ID); err != nil {
				return err
			}
			_, err := tx.Exec("UPDATE slots SET state = 'better_wanted', good_enough = 0, file_id = ? WHERE version_id = ?", f.ID, f.VersionID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Rescan(ctx, domain.System); err != nil {
			t.Fatal(err)
		}
		wantSlot(t, s, id, good)
	}
}

// #3007: a leftover cut made its own Version asks for the edition a Release
// can name, and its file keeps the wording of its tag.
func TestEditionTagLeftoverVersion(t *testing.T) {
	for tag, asks := range map[string]string{"Ultimate Extended Edition": "Extended", "Workprint": "Workprint", "4K": "Extended", "Restored": "Restored"} {
		svc, s, lf, id := renameWorld(t)
		ctx := context.Background()
		folder := versionsOf(t, s, id)[0].FolderName
		rel := folder + "/Dune - Part Two (2024) {edition-" + tag + "}.mkv"
		if tag == "4K" { // the rest of the name says the cut
			rel = folder + "/Dune - Part Two (2024) Extended {edition-4K}.mkv"
		} else if tag == "Restored" {
			rel = folder + "/Dune - Part Two (2024) {edition-Restored} [Criterion Collection].mkv"
		}
		writeFile(t, filepath.Join(lf.Path, folder, "Dune - Part Two (2024) - International Cut.mkv"), "other")
		writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(rel)), "cut")
		if _, err := svc.Rescan(ctx, domain.System); err != nil {
			t.Fatal(err)
		}
		found, err := database.Select[mediafiles.File](ctx, s.Read(), "files", "relative_path = ?", rel)
		if err != nil || len(found) != 1 {
			t.Fatalf("leftover %v %v", found, err)
		}
		v, err := svc.LeftoverVersion(ctx, id, found[0].ID, "", domain.System)
		if err != nil {
			t.Fatal(err)
		}
		f, err := database.Select[mediafiles.File](ctx, s.Read(), "files", "version_id = ? AND state = 'present'", v.ID)
		if err != nil || len(f) != 1 {
			t.Fatalf("files %v %v", f, err)
		}
		if want := cmp.Or(map[string]string{"4K": "Extended"}[tag], tag); v.Label != tag || v.Edition != asks || f[0].MediaInfo["edition"] != want {
			t.Errorf("Version %q asks %q, file has %v", v.Label, v.Edition, f[0].MediaInfo["edition"])
		}
	}
}

// #3007: a movie added from its folder gets the edition its folder's tag
// says, as Plex reads it.
func TestEditionTagOnTheFolder(t *testing.T) {
	s := open(t)
	lf := addFolder(t, s)
	folder := "Dune - Part Two (2024) {edition-Final Cut}"
	rel := folder + "/Dune - Part Two (2024).mkv"
	writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(rel)), "video")
	id, err := AddMovie(context.Background(), s, dune, AddOptions{Adopt: &Adoption{FolderName: folder, File: rel, Size: 5}}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if f := fileRow(t, s, *slotsOf(t, s, id)[0].FileID); f.MediaInfo["edition"] != "Final Cut" {
		t.Errorf("edition %v", f.MediaInfo["edition"])
	}
}

// #3007: a tag the naming pattern writes is never read back, so names stay
// as they are however often files are renamed and rescanned.
func TestEditionTagOfOurOwnPattern(t *testing.T) {
	for _, pattern := range []string{"{title} ({year}) {edition-{resolution}} [{Edition Tags}]", "{title} ({year}) {edition-{Edition Tags} {resolution}}",
		"{title} ({year}) {edition-{Edition Tags}}", "{title} ({year})"} {
		for _, edition := range []string{"Extended", ""} {
			svc, s, lf, id := renameWorld(t)
			ctx := context.Background()
			f := putFile(t, s, lf, id, "Dune - Part Two (2024)/a.mkv", "Dune.Part.Two.2024."+edition+".2160p.BluRay.x265-GRP", "imported")
			f.MediaInfo["edition"], f.MediaInfo["edition_source"] = edition, "name"
			if err := svc.updateFileInspection(ctx, f.ID, f.MediaInfo, domain.System); err != nil {
				t.Fatal(err)
			}
			if err := mediafiles.PutNamingSettings(ctx, s, mediafiles.NamingSettings{FilePattern: pattern, FolderPattern: mediafiles.DefaultFolderPattern,
				Colon: mediafiles.ColonSpaceDashSpace, Illegal: mediafiles.IllegalReplace, RenameOnImport: true}, domain.System); err != nil {
				t.Fatal(err)
			}
			first := ""
			for range 3 {
				steps, err := PlanRename(ctx, s.Read(), []int64{id})
				if err != nil {
					t.Fatal(err)
				}
				if _, err := svc.ApplyRename(ctx, steps, 0, domain.System); err != nil {
					t.Fatal(err)
				}
				if _, err := svc.Rescan(ctx, domain.System); err != nil {
					t.Fatal(err)
				}
				row := fileRow(t, s, f.ID)
				if first == "" {
					first = row.RelativePath
				}
				if row.RelativePath != first || row.MediaInfo["edition"] != edition {
					t.Errorf("%s: %q became %q, edition %v", pattern, first, row.RelativePath, row.MediaInfo["edition"])
				}
			}
		}
	}
}

// #3007: a movie added without an edition keeps none when a rename writes a
// quality in the tag, and a cut beside a tag that names none survives one.
func TestEditionTagAddedThenRenamed(t *testing.T) {
	for name, want := range map[string]any{"Dune - Part Two (2024) 1080p": nil, "Dune - Part Two (2024) Extended {edition-4K}": "Extended"} {
		s := open(t)
		lf := addFolder(t, s)
		svc := &Service{Store: s, Now: func() time.Time { return now }}
		ctx := context.Background()
		rel := "Dune - Part Two (2024)/" + name + ".mkv"
		writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(rel)), "video")
		id, err := AddMovie(ctx, s, dune, AddOptions{Adopt: &Adoption{FolderName: "Dune - Part Two (2024)", File: rel, Size: 5}}, nil, now, domain.System)
		if err != nil {
			t.Fatal(err)
		}
		if err := mediafiles.PutNamingSettings(ctx, s, mediafiles.NamingSettings{FilePattern: "{title} ({year}) {edition-{resolution}}", FolderPattern: mediafiles.DefaultFolderPattern,
			Colon: mediafiles.ColonSpaceDashSpace, Illegal: mediafiles.IllegalReplace, RenameOnImport: true}, domain.System); err != nil {
			t.Fatal(err)
		}
		steps, err := PlanRename(ctx, s.Read(), []int64{id})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.ApplyRename(ctx, steps, 0, domain.System); err != nil {
			t.Fatal(err)
		}
		f := fileRow(t, s, *slotsOf(t, s, id)[0].FileID)
		writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(f.RelativePath)), "changed on disk") // so the rescan reads it again
		if _, err := svc.Rescan(ctx, domain.System); err != nil {
			t.Fatal(err)
		}
		f = fileRow(t, s, f.ID)
		if cut := mediafiles.CopyCut(f.RelativePath, f.MediaInfo); f.MediaInfo["edition"] != want || want != nil && cut != want {
			t.Errorf("%s is now %s: edition %v, cut %q", name, f.RelativePath, f.MediaInfo["edition"], cut)
		}
	}
}

// A movie added from a name with two editions, or with none while its
// release name has one, keeps them in a renamed file.
func TestRenameKeepsReleaseEditions(t *testing.T) {
	for name, release := range map[string]string{"Dune.Part.Two.2024.Extended.Remastered.1080p.BluRay.x264-GRP": "", "Dune - Part Two (2024) Bluray-1080p": "Dune.Part.Two.2024.Extended.Remastered.1080p.BluRay.x264-GRP"} {
		s := open(t)
		lf := addFolder(t, s)
		svc := &Service{Store: s, Now: func() time.Time { return now }}
		ctx := context.Background()
		rel := "Dune - Part Two (2024)/" + name + ".mkv"
		writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(rel)), "video")
		id, err := AddMovie(ctx, s, dune, AddOptions{Adopt: &Adoption{FolderName: "Dune - Part Two (2024)", File: rel, Size: 5}}, nil, now, domain.System)
		if err != nil {
			t.Fatal(err)
		}
		if release != "" { // as a move from Radarr records it
			if err := s.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec("UPDATE files SET release_name = ?", release); return err }); err != nil {
				t.Fatal(err)
			}
		}
		if err := mediafiles.PutNamingSettings(ctx, s, mediafiles.NamingSettings{FilePattern: "{title} ({year}) {edition-{Edition Tags}}", FolderPattern: mediafiles.DefaultFolderPattern,
			Colon: mediafiles.ColonSpaceDashSpace, Illegal: mediafiles.IllegalReplace, RenameOnImport: true}, domain.System); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			steps, err := PlanRename(ctx, s.Read(), []int64{id})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := svc.ApplyRename(ctx, steps, 0, domain.System); err != nil {
				t.Fatal(err)
			}
			if _, err := svc.Rescan(ctx, domain.System); err != nil {
				t.Fatal(err)
			}
			if f := fileRow(t, s, *slotsOf(t, s, id)[0].FileID); filepath.Base(f.RelativePath) != "Dune - Part Two (2024) {edition-Extended Remastered}.mkv" {
				t.Errorf("%s became %s", name, f.RelativePath)
			}
		}
	}
}

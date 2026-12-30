package library

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

func tagMovie(id, name string, year int, imdb string, other ...string) metadata.Movie {
	return metadata.Movie{Name: name, Year: year, OtherNames: other, IDs: map[string]string{"tmdb": id, "imdb": imdb}}
}

// Which tag counts: the File's, in brackets, when the folder has none.
func TestFileIDTag(t *testing.T) {
	for _, tc := range []struct{ folder, file, want string }{
		{"8½ (1963)", "8½ (1963) {tmdb-422} [Bluray-1080p].mp4", "tmdb:422"},
		{"Tony (2010)", "Tony (2010) {tmdb-32904} {edition-Uncut}[Bluray-1080p].mp4", "tmdb:32904"},
		{"Heat (1995)", "Heat [imdbid-tt0113277] [tmdbid-949].mkv", "tmdb:949"},
		{"Heat (1995)", "Heat [imdb-tt0113277].mkv", "imdb:tt0113277"},
		{"Genre/Heat (1995)", "Heat {tmdb-949}.mkv", "tmdb:949"},
		{"Heat (1995)", "Heat [tt0113277].mkv", "imdb:tt0113277"},
		{"Heat (1995)", "Heat tt0113277.mkv", ""},
		{"Heat (1995) [tt0113277]", "Heat {tmdb-5}.mkv", ""},
		{"Heat (1995)", "Heat tmdb 949.mkv", ""},
		{"Heat (1995)", "Heat {tvdb-949}.mkv", ""},
		{"Heat (1995)", "Heat {tmdb-tt0113277}.mkv", ""},
		{"Heat (1995) {tmdb-5}", "Heat {tmdb-949}.mkv", ""},
	} {
		got := ""
		if tags := fileTags(tc.folder, tc.folder+"/"+tc.file); len(tags) > 0 {
			got = tags[0]
		}
		if got != tc.want {
			t.Errorf("%s/%s: %q, want %q", tc.folder, tc.file, got, tc.want)
		}
	}
	if fileTags("Heat {tmdb-949}.mkv", "Heat {tmdb-949}.mkv") != nil || fileTags("Heat (1995)", "") != nil {
		t.Error("a loose video and a folder without a video have no file tag")
	}
}

// The scan reads the tag, and what each folder comes out as.
func TestScanFileIDTag(t *testing.T) {
	s := open(t)
	lf := addFolder(t, s)
	md := &metadata.Static{Movies: []metadata.Movie{
		tagMovie("1", "Tony", 2010, ""), tagMovie("2", "Tony", 2010, "tt0000002"), tagMovie("949", "Heat", 1995, "tt0113277"),
		tagMovie("348", "Alien", 1979, ""), tagMovie("406", "Hate", 1980, "", "La Haine"), tagMovie("9", "V/H/S/94", 2021, ""),
	}}
	for path, body := range map[string]string{
		"Tony (2010)/Tony (2010) {tmdb-2}.mkv":                  "a",
		"Tony Two (2010)/Tony {imdb-tt0000002}.mkv":             "a",
		"V+H+S+94 (2023)/V H S 94 (2021) {tmdb-9}.mkv":          "a",
		"La Haine (1995)/La Haine {tmdb-406}.mkv":               "a",
		"Heat/Alien (1979) {tmdb-348}.mkv":                      "a",
		"Tony (2010) {imdb-tt0000002} {tmdb-99999999}/Tony.mkv": "a",
		"Heat (1995) tt9999999 {tmdb-949}/Heat.mkv":             "a",
		"Tony (2010) tt0000002/Tony.mkv":                        "a",
		"Heat (1995)/Alien (1979) {tmdb-348}.mkv":               "a",
		"Heat [1995]/Heat {tmdb-99999999}.mkv":                  "a",
		"Heat.1995/Heat.mkv":                                    "bigger",
		"Heat.1995/Other {tmdb-348}.mkv":                        "a",
		"Heat - 1995/Heat {tmdb-949}.mkv":                       "a",
		"Heat - 1995/Featurettes/Making {tmdb-348}.mkv":         "bigger",
	} {
		writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(path)), body)
	}
	p, err := PlanAdopt(context.Background(), s.Read(), md, lf.ID)
	if err != nil {
		t.Fatal(err)
	}
	got := byFolder(p)
	for folder, want := range map[string]struct{ status, tmdb string }{
		"Tony (2010)":     {"matched", "2"},
		"Tony Two (2010)": {"matched", "2"},
		"V+H+S+94 (2023)": {"matched", "9"},
		"La Haine (1995)": {"matched", "406"}, // by its other name
		"Heat (1995)":     {"unsure", "348"},  // another movie's file: a person looks
		"Heat":            {"unsure", "348"},  // no year to go by, and another name
		"Tony (2010) {imdb-tt0000002} {tmdb-99999999}": {"matched", "2"},   // a dead TMDB id, the IMDb one works
		"Heat (1995) tt9999999 {tmdb-949}":             {"matched", "949"}, // the TMDB id comes first
		"Tony (2010) tt0000002":                        {"matched", "2"},   // a bare IMDb id
		"Heat [1995]":                                  {"matched", "949"}, // nobody knows the id: the name
		"Heat.1995":                                    {"matched", "949"}, // the File has no tag
		"Heat - 1995":                                  {"matched", "949"}, // extras don't count
	} {
		if c := got[folder]; c.Status != want.status || c.Match == nil || c.Match.TMDB != want.tmdb {
			t.Errorf("%s: %s %+v", folder, c.Status, c.Match)
		}
	}
	if o := got["Heat (1995)"].Others; len(o) == 0 || o[0].TMDB != "949" {
		t.Errorf("the folder's own movie is offered next: %+v", o)
	}
}

// A raised number after a bracketed title is no title, a fraction is.
func TestBracketTitleNumbers(t *testing.T) {
	for folder, want := range map[string]string{
		"[REC]² (2009)": "[REC] ²", "[REC] (2007)": "[REC]",
		"8½ (1963)": "8½", "8½ (1963) [Criterion]": "8½", "8½ (1963) [YTS.MX]": "8½", "8½ (1963) [Bluray-1080p]": "8½",
	} {
		if name, _ := FolderName(folder); name != want {
			t.Errorf("%s: %q, want %q", folder, name, want)
		}
	}
}

// A guess is never taken for one more copy of a movie in the Library: not
// ticked for a 4K folder, not recorded on it in the same folder, not for a
// loose file. Once a person says it is, it is.
func TestGuessIsNoCopy(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	main, pr4k := addFolder(t, s), fourKRules(t, s)
	uhd, err := AddFolder(ctx, s, FolderInput{Path: t.TempDir(), Kind: "movie", Label: "Movies 4K", DefaultPickRules: &pr4k}, nil, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	md := &metadata.Static{Movies: []metadata.Movie{tagMovie("949", "Heat", 1995, "")}}
	writeFile(t, filepath.Join(main.Path, "Heat (1995)", "Heat.1995.mkv"), "h")
	svc := &Service{Store: s, Metadata: md, Now: func() time.Time { return now }}
	res, _ := svc.Adopt(ctx, main.ID, []AdoptChoice{{Folder: "Heat (1995)", TMDB: "949"}}, domain.System)
	id := res[0].TitleID
	for _, root := range []string{main.Path, uhd.Path} {
		writeFile(t, filepath.Join(root, "Heat (2025)", "Heat.2025.2160p.mkv"), "n")
	}
	writeFile(t, filepath.Join(uhd.Path, "Heat (2024).mkv"), "l")
	writeFile(t, filepath.Join(uhd.Path, "Heat (2023)", "Heat.2023.en.srt"), "s")
	writeFile(t, filepath.Join(uhd.Path, "Heat (1995)", "Heat.1995.2160p.mkv"), "s")
	scan := func(lf mediafiles.LibraryFolder) (map[string]AdoptCandidate, int) {
		t.Helper()
		p, err := PlanAdopt(ctx, s.Read(), md, lf.ID)
		if err != nil {
			t.Fatal(err)
		}
		svc.recordPlanCopies(ctx, lf, &p, domain.System)
		var n int
		if err := s.Read().QueryRow("SELECT count(*) FROM files WHERE relative_path LIKE 'Heat (2025)%'").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return byFolder(p), n
	}
	for _, lf := range []mediafiles.LibraryFolder{main, uhd} {
		got, recorded := scan(lf)
		c := got["Heat (2025)"]
		if c.Status != "unsure" || c.TitleID != 0 || c.Version != "" || !strings.HasPrefix(c.Why, "best match Heat (1995) at ") || recorded != 0 {
			t.Errorf("%s: %d recorded, %+v", lf.Path, recorded, c)
		}
	}
	got, _ := scan(uhd)
	if c := got["Heat (1995)"]; c.Status != "version" || c.Version != "4K" || c.TitleID != id || c.Match.TitleID != 0 {
		t.Errorf("a sure match is still a copy: %+v", c)
	}
	if c := got["Heat (2024).mkv"]; c.Status != "unsure" || c.Match != nil || c.TitleID != 0 || len(c.Others) != 1 || c.Others[0].TitleID != id {
		t.Errorf("a single file: listed, not picked: %+v", c)
	}
	if c := got["Heat (2023)"]; c.Status != "no_video" || c.TitleID != 0 {
		t.Errorf("a guess without a video: %+v", c)
	}
	if res, _ := svc.Adopt(ctx, main.ID, []AdoptChoice{{Folder: "Heat (2025)", TMDB: "949"}}, domain.System); !res[0].ExtraCopies {
		t.Fatalf("a person's choice: %+v", res[0])
	}
	if got, recorded := scan(main); got["Heat (2025)"].Status != "in_library" || recorded != 1 {
		t.Errorf("chosen before: %d recorded, %+v", recorded, got["Heat (2025)"])
	}
}

// A folder a person said is a copy stays that, also when its name fits
// another movie better, and videos added to it later are recorded too.
func TestChosenCopyIsRemembered(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	lf := addFolder(t, s)
	md := &metadata.Static{Movies: []metadata.Movie{tagMovie("949", "Heat", 1995, ""), tagMovie("348", "Alien", 1979, "")}}
	writeFile(t, filepath.Join(lf.Path, "Heat (1995)", "Heat.1995.mkv"), "h")
	writeFile(t, filepath.Join(lf.Path, "Alien (1979)", "copy.mkv"), "bigger")
	svc := &Service{Store: s, Metadata: md, Now: func() time.Time { return now }}
	res, _ := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Heat (1995)", TMDB: "949"}, {Folder: "Alien (1979)", TMDB: "949"}}, domain.System)
	if !res[1].ExtraCopies {
		t.Fatalf("%+v", res)
	}
	if a, f, _ := adoptTally(res[1:]); a != 0 || f != 0 {
		t.Errorf("extra copies are no failure: %d adopted, %d failed", a, f)
	}
	writeFile(t, filepath.Join(lf.Path, "Alien (1979)", "later.mkv"), "bigger than the first")
	p, err := PlanAdopt(ctx, s.Read(), md, lf.ID)
	if err != nil {
		t.Fatal(err)
	}
	if c := byFolder(p)["Alien (1979)"]; c.Status != "in_library" || c.TitleID != res[0].TitleID {
		t.Fatalf("scan again: %+v", c)
	}
	svc.recordPlanCopies(ctx, lf, &p, domain.System)
	var n int
	if err := s.Read().QueryRow("SELECT count(*) FROM files WHERE relative_path LIKE 'Alien (1979)/%'").Scan(&n); err != nil || n != 2 {
		t.Errorf("%d recorded, %v", n, err)
	}
}

// A sure second cut in a collection folder is still an extra copy of the movie
// in this Library folder; from another one it can't come in by itself.
func TestCollectionFileCopies(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	lf := addFolder(t, s)
	other, err := AddFolder(ctx, s, FolderInput{Path: t.TempDir(), Kind: "movie", Label: "Drive 2"}, nil, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	md := &metadata.Static{Movies: []metadata.Movie{tagMovie("348", "Alien", 1979, ""), tagMovie("679", "Aliens", 1986, "")}}
	writeFile(t, filepath.Join(lf.Path, "Alien (1979)", "Alien.mkv"), "a")
	for _, root := range []string{lf.Path, other.Path} {
		writeFile(t, filepath.Join(root, "Alien Collection", "Alien (1979).mkv"), "b")
		writeFile(t, filepath.Join(root, "Alien Collection", "Aliens (1986).mkv"), "c")
	}
	svc := &Service{Store: s, Metadata: md, Now: func() time.Time { return now }}
	if res, _ := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Alien (1979)", TMDB: "348"}}, domain.System); res[0].Error != "" {
		t.Fatal(res[0].Error)
	}
	for _, f := range []mediafiles.LibraryFolder{lf, other} {
		p, err := PlanAdopt(ctx, s.Read(), md, f.ID)
		if err != nil {
			t.Fatal(err)
		}
		svc.recordPlanCopies(ctx, f, &p, domain.System)
		if c := byFolder(p)["Alien Collection/Alien (1979).mkv"]; c.Status != "in_library" {
			t.Errorf("%s: %+v", f.Label, c)
		}
	}
	var n int
	if err := s.Read().QueryRow("SELECT count(*) FROM files WHERE relative_path = 'Alien Collection/Alien (1979).mkv'").Scan(&n); err != nil || n != 1 {
		t.Errorf("%d recorded, %v", n, err)
	}
}

// What a rescan notes inside a title's own folder is no copy a person chose,
// and an id tag on the file beats a record of an earlier wrong guess.
func TestNotesAreNoChosenCopies(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	lf := addFolder(t, s)
	md := &metadata.Static{Movies: []metadata.Movie{tagMovie("348", "Alien", 1979, ""), tagMovie("679", "Aliens", 1986, ""), tagMovie("949", "Heat", 1995, "")}}
	writeFile(t, filepath.Join(lf.Path, "Alien Collection", "Alien", "Alien.mkv"), "a")
	svc := &Service{Store: s, Metadata: md, Now: func() time.Time { return now }}
	res, _ := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Alien Collection", TMDB: "348"}}, domain.System)
	if res[0].Error != "" {
		t.Fatal(res[0].Error)
	}
	id := res[0].TitleID
	writeFile(t, filepath.Join(lf.Path, "Alien Collection", "Aliens (1986)", "Aliens.1986.mkv"), "b")
	if _, err := svc.RescanTitle(ctx, id, domain.System); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(lf.Path, "Heat (1995)", "Heat {tmdb-949}.mkv"), "h")
	if _, err := svc.recordExtraCopies(ctx, lf, versionsOf(t, s, id)[0], "Heat (1995)", domain.System); err != nil {
		t.Fatal(err)
	}
	var notes int
	if err := s.Read().QueryRow("SELECT count(*) FROM files WHERE relative_path LIKE '%Aliens.1986.mkv' OR relative_path LIKE 'Heat%'").Scan(&notes); err != nil || notes != 2 {
		t.Fatalf("the test needs both on record: %d %v", notes, err)
	}
	p, err := PlanAdopt(ctx, s.Read(), md, lf.ID)
	if err != nil {
		t.Fatal(err)
	}
	for folder, tmdb := range map[string]string{"Alien Collection/Aliens (1986)": "679", "Heat (1995)": "949"} {
		if c := byFolder(p)[folder]; c.Status != "matched" || c.Match == nil || c.Match.TMDB != tmdb {
			t.Errorf("%s: %+v", folder, c)
		}
	}
	// Brought in as their own movies, they are no longer Alien's; a protection
	// a person gave the note goes along.
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE files SET protected = 1 WHERE relative_path LIKE 'Heat%'")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(lf.Path, "Alien Collection", "Alien", "Alien cut.mkv"), "c")
	res, _ = svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Heat (1995)", TMDB: "949"}, {Folder: "Alien Collection/Aliens (1986)", TMDB: "679"}}, domain.System)
	if _, err := svc.RescanTitle(ctx, id, domain.System); err != nil {
		t.Fatal(err)
	}
	rows, err := s.Read().Query("SELECT v.title_id, f.relative_path FROM files f JOIN versions v ON v.id = f.version_id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]int64{}
	for rows.Next() {
		var title int64
		var rel string
		if err := rows.Scan(&title, &rel); err != nil {
			t.Fatal(err)
		}
		if got[rel] != 0 {
			t.Errorf("%s is on record twice", rel)
		}
		got[rel] = title
	}
	for rel, want := range map[string]int64{"Heat (1995)/Heat {tmdb-949}.mkv": res[0].TitleID, "Alien Collection/Aliens (1986)/Aliens.1986.mkv": res[1].TitleID,
		"Alien Collection/Alien/Alien.mkv": id, "Alien Collection/Alien/Alien cut.mkv": id} {
		if want == 0 || got[rel] != want {
			t.Errorf("%s is title %d's, want %d (%+v)", rel, got[rel], want, res)
		}
	}
	var protected string
	if err := s.Read().QueryRow("SELECT group_concat(relative_path) FROM files WHERE protected = 1").Scan(&protected); err != nil || protected != "Heat (1995)/Heat {tmdb-949}.mkv" {
		t.Errorf("protected: %q %v", protected, err)
	}
	// An import run again leaves the title's own notes as they are.
	writeFile(t, filepath.Join(lf.Path, "Heat (1995)", "Heat cut.mkv"), "x")
	if _, err := svc.RescanTitle(ctx, res[0].TitleID, domain.System); err != nil {
		t.Fatal(err)
	}
	mark := func(q string) (n int) {
		if err := s.Write(ctx, func(tx *sql.Tx) error {
			r, err := tx.Exec(q + " WHERE relative_path = 'Heat (1995)/Heat cut.mkv' AND origin = 'found'")
			if err == nil {
				k, _ := r.RowsAffected()
				n = int(k)
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if mark("UPDATE files SET release_name = 'marked'") != 1 {
		t.Fatal("no note to keep")
	}
	if res, _ := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Heat (1995)", TMDB: "949"}}, domain.System); res[0].Error != "" {
		t.Fatal(res[0].Error)
	}
	var kept string
	if err := s.Read().QueryRow("SELECT release_name FROM files WHERE relative_path = 'Heat (1995)/Heat cut.mkv'").Scan(&kept); err != nil || kept != "marked" {
		t.Errorf("run again: the note is now %q, %v", kept, err)
	}
}

// What a person said also stands when an id leads nowhere or to a movie that
// doesn't fit, and when the title is kept as a loose file.
func TestChosenCopyOutlivesDoubt(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	lf := addFolder(t, s)
	md := &metadata.Static{Movies: []metadata.Movie{tagMovie("949", "Heat", 1995, ""), tagMovie("348", "Alien", 1979, "")}}
	folders := []string{"Heat (2025) {tmdb-99999999}", "Heat (1995)", "Heat", "Alien (1979) {tmdb-99999999}"}
	writeFile(t, filepath.Join(lf.Path, "Heat (1995).mkv"), "h")
	writeFile(t, filepath.Join(lf.Path, folders[0], "x.mkv"), "a")
	writeFile(t, filepath.Join(lf.Path, folders[1], "Alien (1979) {tmdb-348}.mkv"), "b")
	writeFile(t, filepath.Join(lf.Path, folders[2], "y.mkv"), "c")
	svc := &Service{Store: s, Metadata: md, Now: func() time.Time { return now }}
	res, _ := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Heat (1995).mkv", TMDB: "949"}}, domain.System)
	if res[0].Error != "" {
		t.Fatal(res[0].Error)
	}
	writeFile(t, filepath.Join(lf.Path, folders[3], "z.mkv"), "d")
	for _, want := range []string{"unsure", "in_library"} {
		p, err := PlanAdopt(ctx, s.Read(), md, lf.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, folder := range folders {
			if c := byFolder(p)[folder]; c.Status != want && !(want == "unsure" && c.Status == "matched" && folder == folders[3]) || want == "in_library" && c.TitleID != res[0].TitleID {
				t.Errorf("%s: %s, want %s", folder, c.Status, want)
			}
			if want == "unsure" {
				if r, _ := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: folder, TMDB: "949"}}, domain.System); !r[0].ExtraCopies {
					t.Fatalf("%s: %+v", folder, r[0])
				}
			}
		}
	}
}

// A folder without a video brings no copy, which would only be searched for,
// except in the move from an old app. A folder of which nothing is recorded
// (a hard link of the File) is not said to be.
func TestNothingToCopy(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	main, pr4k := addFolder(t, s), fourKRules(t, s)
	uhd, err := AddFolder(ctx, s, FolderInput{Path: t.TempDir(), Kind: "movie", Label: "Movies 4K", DefaultPickRules: &pr4k}, nil, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	md := &metadata.Static{Movies: []metadata.Movie{tagMovie("949", "Heat", 1995, "")}}
	svc := &Service{Store: s, Metadata: md, Now: func() time.Time { return now }}
	writeFile(t, filepath.Join(main.Path, "Heat (1995)", "Heat.mkv"), "h")
	res, _ := svc.Adopt(ctx, main.ID, []AdoptChoice{{Folder: "Heat (1995)", TMDB: "949"}}, domain.System)
	id := res[0].TitleID
	writeFile(t, filepath.Join(uhd.Path, "Heat (1995)", "Heat.en.srt"), "s")
	writeFile(t, filepath.Join(uhd.Path, "Heat extras", "Trailers", "Heat.mkv"), "t")
	p, err := PlanAdopt(ctx, s.Read(), md, uhd.ID)
	if err != nil {
		t.Fatal(err)
	}
	if c := byFolder(p)["Heat (1995)"]; c.Status != "in_library" || c.TitleID != id {
		t.Errorf("scan: %+v", c)
	}
	for _, folder := range []string{"Heat (1995)", "Heat extras"} {
		if r, _ := svc.Adopt(ctx, uhd.ID, []AdoptChoice{{Folder: folder, TMDB: "949"}}, domain.System); r[0].Error == "" || len(versionsOf(t, s, id)) != 1 {
			t.Errorf("%s: %+v, %d copies", folder, r[0], len(versionsOf(t, s, id)))
		}
	}
	twin := filepath.Join(main.Path, "Heat twin", "Heat.mkv")
	writeFile(t, twin, "x")
	if err := os.Remove(twin); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(filepath.Join(main.Path, "Heat (1995)", "Heat.mkv"), twin); err != nil {
		t.Skip("no hard links here")
	}
	if r, _ := svc.Adopt(ctx, main.ID, []AdoptChoice{{Folder: "Heat twin", TMDB: "949"}}, domain.System); r[0].ExtraCopies || r[0].Error == "" {
		t.Errorf("hard link: %+v", r[0])
	}
	if r, _ := svc.Adopt(ctx, uhd.ID, []AdoptChoice{{Folder: "Heat (1995)", TMDB: "949", FromMove: true}}, domain.System); r[0].Error != "" || len(versionsOf(t, s, id)) != 2 {
		t.Errorf("move: %+v", r[0])
	}
}

// Two movies of one name and year: the one in the Library comes first, and
// a person still checks which one it is.
func TestScanTieLibraryFirst(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	main, pr4k := addFolder(t, s), fourKRules(t, s)
	uhd, err := AddFolder(ctx, s, FolderInput{Path: t.TempDir(), Kind: "movie", Label: "Movies 4K", DefaultPickRules: &pr4k}, nil, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	md := &metadata.Static{Movies: []metadata.Movie{tagMovie("1", "Tony", 2010, ""), tagMovie("2", "Tony", 2010, "")}}
	for _, root := range []string{main.Path, uhd.Path} {
		writeFile(t, filepath.Join(root, "Tony (2010)", "Tony.2010.mkv"), "t")
	}
	writeFile(t, filepath.Join(uhd.Path, "Tony (2010).mkv"), "t")
	svc := &Service{Store: s, Metadata: md, Now: func() time.Time { return now }}
	if res, _ := svc.Adopt(ctx, main.ID, []AdoptChoice{{Folder: "Tony (2010)", TMDB: "2"}}, domain.System); res[0].Error != "" {
		t.Fatal(res[0].Error)
	}
	p, err := PlanAdopt(ctx, s.Read(), md, uhd.ID)
	if err != nil {
		t.Fatal(err)
	}
	if c := byFolder(p)["Tony (2010)"]; c.Status != "unsure" || c.Match.TMDB != "2" || len(c.Others) != 1 || c.Others[0].TMDB != "1" || c.Match.TitleID == 0 || c.Others[0].TitleID != 0 {
		t.Fatalf("%+v %+v", c, c.Match)
	}
	if c := byFolder(p)["Tony (2010).mkv"]; c.Status != "unsure" || c.Match != nil || len(c.Others) != 2 {
		t.Errorf("a loose file, both offered and none picked: %+v", c)
	}
}

func TestLibraryFirst(t *testing.T) {
	for _, tc := range []struct{ in, owned, want string }{
		{"abc", "", "abc"}, {"abc", "a", "abc"}, {"abc", "b", "bac"}, {"abc", "c", "cab"},
		{"abc", "bc", "abc"}, {"abc", "ab", "abc"}, {"abX", "X", "abX"}, {"yz", "z", "zy"}, {"", "", ""},
	} {
		var ms []AdoptMatch
		for _, r := range tc.in {
			m := AdoptMatch{TMDB: string(r), Score: 1}
			switch r {
			case 'X':
				m.Score = 0.95
			case 'y', 'z': // folders without a year
				m.Score = 0.85
			}
			ms = append(ms, m)
		}
		LibraryFirst(ms, func(m AdoptMatch) (int64, error) { return int64(strings.Count(tc.owned, m.TMDB)), nil })
		got := ""
		for _, m := range ms {
			got += m.TMDB
		}
		if got != tc.want {
			t.Errorf("%q owning %q: %q", tc.in, tc.owned, got)
		}
	}
}

// The read ahead asks for what the scan will ask for.
func TestPrefetchFileIDTag(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "A (2001)", "A {tmdb-7}.mkv"), "a")
	writeFile(t, filepath.Join(root, "B (2002)", "B {imdb-tt0000008}.mkv"), "a")
	writeFile(t, filepath.Join(root, "C (2003)", "C.mkv"), "a")
	for rel, want := range map[string]string{"A (2001)": "/movie/7", "B (2002)": "/find/tt0000008", "C (2003)": "/search/movie", "D (2004) {imdb-tt0000009}": "/find/tt0000009", "Gone (2005)": "/search/movie"} {
		if got := movieRead(root, rel).Path; got != want {
			t.Errorf("%s: %s", rel, got)
		}
	}
}

// What a person marked is never lost: a protected note stays until the File
// has the protection, and a title's own notes stay, a loose movie's too.
func TestMarkedNotesStay(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	lf := addFolder(t, s)
	md := &metadata.Static{Movies: []metadata.Movie{tagMovie("949", "Heat", 1995, ""), tagMovie("348", "Alien", 1979, "")}}
	svc := &Service{Store: s, Metadata: md, Now: func() time.Time { return now }}
	writeFile(t, filepath.Join(lf.Path, "Alien (1979).mkv"), "a")
	writeFile(t, filepath.Join(lf.Path, "Heat", "big.mkv"), "bigger")
	writeFile(t, filepath.Join(lf.Path, "Heat", "small.mkv"), "s")
	res, _ := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Alien (1979).mkv", TMDB: "348"}, {Folder: "Heat", TMDB: "348"}}, domain.System)
	if res[0].Error != "" || !res[1].ExtraCopies {
		t.Fatalf("%+v", res)
	}
	alien := res[0].TitleID
	exec := func(q string) {
		t.Helper()
		if err := s.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec(q); return err }); err != nil {
			t.Fatal(err)
		}
	}
	exec("UPDATE files SET protected = 1 WHERE relative_path LIKE 'Heat/%'")
	res, _ = svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Heat", TMDB: "949"}}, domain.System)
	if res[0].Error != "" {
		t.Fatal(res[0].Error)
	}
	count := func(where string, args ...any) (n int) {
		t.Helper()
		if err := s.Read().QueryRow("SELECT count(*) FROM files f JOIN versions v ON v.id = f.version_id WHERE "+where, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if count("relative_path = 'Heat/big.mkv' AND protected = 1 AND title_id = ?", res[0].TitleID) != 1 || count("relative_path = 'Heat/big.mkv' AND title_id = ?", alien) != 0 {
		t.Error("the File takes the protection and the note goes")
	}
	if count("relative_path = 'Heat/small.mkv' AND protected = 1") != 1 {
		t.Error("a protected note without a File stays")
	}
	// Another title whose own folder lies inside this one keeps its notes.
	exec("UPDATE versions SET folder_name = 'Heat/Alien' WHERE folder_name = ''")
	exec("UPDATE files SET relative_path = 'Heat/Alien/cut.mkv', protected = 0 WHERE relative_path = 'Heat/small.mkv'")
	svc.dropOthersNotes(ctx, lf, "Heat", res[0].TitleID, nil)
	if count("relative_path = 'Heat/Alien/cut.mkv' AND title_id = ?", alien) != 1 {
		t.Error("a note in its title's own folder stays")
	}
	exec("UPDATE versions SET folder_name = '' WHERE folder_name = 'Heat/Alien'")
	// The loose movie's file, unlinked by hand, then the same import again.
	exec("UPDATE slots SET file_id = NULL WHERE file_id = (SELECT id FROM files WHERE relative_path = 'Alien (1979).mkv')")
	exec("UPDATE files SET origin = 'found', slot_ids = '[]' WHERE relative_path = 'Alien (1979).mkv'")
	if res, _ := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Alien (1979).mkv", TMDB: "348"}}, domain.System); res[0].Error != "" || count("relative_path = 'Alien (1979).mkv'") != 1 {
		t.Errorf("own note: %+v, %d on record", res[0], count("relative_path = 'Alien (1979).mkv'"))
	}
}

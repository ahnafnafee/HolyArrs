package migrate

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// mergedLab has a metadata server that knows The Matrix and one movie TMDB
// merged: 7002 is now 7222.
func mergedLab(t *testing.T, change func(radarr, seerr *Snapshot)) *moveLab {
	t.Helper()
	l := newMoveLabWith(t, func(radarr, _, seerr *Snapshot) { change(radarr, seerr) })
	l.mv.Library.Metadata = &metadata.Static{Movies: []metadata.Movie{
		{Name: "The Matrix", Year: 1999, IDs: map[string]string{"tmdb": "603", "imdb": "tt0133093"}},
		{Name: "Merged", Year: 2010, IDs: map[string]string{"tmdb": "7222", "imdb": "tt7002"}},
	}}
	err := l.st.Write(context.Background(), func(tx *sql.Tx) error {
		if _, err := tx.Exec("INSERT INTO secrets (id, created_at, created_by, updated_at, updated_by, kind, value) VALUES (9100, '', '', '', '', 'move_credential', 'sealed')"); err != nil {
			return err
		}
		_, err := tx.Exec("INSERT INTO move_credentials (kind, secret_id, created_at, created_by) VALUES ('radarr', 9100, '', '')")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func (l *moveLab) keysKept(t *testing.T) bool {
	t.Helper()
	return l.count(t, "SELECT count(*) FROM move_credentials") > 0
}

func oldMovie(id int64, tmdb, imdb, folder string) Title {
	ids := map[string]string{"tmdb": tmdb}
	if imdb != "" {
		ids["imdb"] = imdb
	}
	return Title{SourceID: id, Kind: "movie", Name: folder, Year: 2010, IDs: ids, Path: "/movies/" + folder, Monitored: true, ProfileID: 2,
		History: []PastEvent{{OldID: id, Kind: "import_done", At: "2025-05-02T10:00:00Z", Release: folder + ".1080p", Size: 10}}}
}

func (l *moveLab) movieFile(t *testing.T, folder string) string {
	t.Helper()
	p := filepath.Join(l.movies, folder, "Merged.2010.1080p.mkv")
	onDiskFile(t, p)
	return p
}

// A movie under its new id brings its History, its blocklist and its request
// along, and one TMDB dropped leaves its blocklist behind with it: neither
// fails, so the old apps' keys are forgotten.
func TestMoveMergedMovieBringsWhatBelongsToIt(t *testing.T) {
	for _, files := range []bool{true, false} {
		t.Run(fmt.Sprint("files ", files), func(t *testing.T) {
			l := mergedLab(t, func(radarr, seerr *Snapshot) {
				radarr.Titles = append(radarr.Titles, oldMovie(11, "7002", "tt7002", "Merged (2010)"), oldMovie(12, "7001", "tt7001", "Dropped (2010)"))
				radarr.Blocklist = []Blocked{{TitleID: 11, Name: "Merged.2010.720p-BAD", Protocol: "torrent"}, {TitleID: 12, Name: "Dropped.2010.720p-BAD", Protocol: "torrent"}}
				seerr.Requests = append(seerr.Requests, Request{SourceID: 8, Kind: "movie", IDs: map[string]string{"tmdb": "7002"}, State: "approved", By: 2, ByName: "Ana", Created: "2026-09-01T10:00:00Z"})
			})
			if files {
				l.movieFile(t, "Merged (2010)")
			}
			mv := l.move(t, Choices{})
			for _, ln := range mv.Report.Lines {
				if ln.Result == ResFailed {
					t.Errorf("%s failed: %s", ln.Key, ln.Detail)
				}
			}
			if l.keysKept(t) {
				t.Error("the old app's key is still kept")
			}
			if got := lineOf(t, mv.Report, "turned_down:movie:tmdb:7001:dropped.2010.720p-bad"); got.Result != ResSkipped {
				t.Errorf("blocklist of the dropped movie: %s %q", got.Result, got.Detail)
			}
			if n := l.count(t, "SELECT count(*) FROM releases WHERE state = 'turned_down' AND name = 'Merged.2010.720p-BAD'"); n != 1 {
				t.Errorf("the merged movie has %d turned down releases, want 1", n)
			}
			if n := l.count(t, "SELECT count(*) FROM asks a JOIN titles t ON t.id = a.title_id WHERE json_extract(t.source_ids, '$.tmdb') = '7222'"); n != 1 {
				t.Errorf("%d requests on the merged movie, want 1", n)
			}
			if n := l.events(t, "SELECT count(*) FROM events WHERE json_extract(data, '$.moved_from') = 'Radarr' AND at LIKE '2025-05-02%'"); n != 1 {
				t.Errorf("%d History rows, want the merged movie's one", n)
			}
		})
	}
}

// When the movie an old id was merged into is in the Library already, the
// import changes nothing of it, and undoing the import leaves it there.
func TestMoveMergedMovieAlreadyHereIsLeftAlone(t *testing.T) {
	for _, c := range []struct{ name, folder string }{
		{"the same folder", "Merged (2010)"},
		{"a second folder", "Merged Old (2010)"},
		{"no folder", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := mergedLab(t, func(radarr, _ *Snapshot) {
				radarr.Titles = append(radarr.Titles, oldMovie(13, "7222", "tt7002", "Merged (2010)"))
			})
			kept := []string{l.movieFile(t, "Merged (2010)")}
			l.move(t, Choices{})
			const row = "SELECT v.pick_rules_id * 100 + v.keep_up_to_date FROM titles t JOIN versions v ON v.title_id = t.id AND v.is_main = 1 WHERE t.state != 'removed' AND json_extract(t.source_ids, '$.tmdb') = '7222'"
			before := l.count(t, row)

			old := oldMovie(11, "7002", "tt7002", "Merged Gone (2010)")
			if c.folder != "" {
				old.Path = "/movies/" + c.folder
				kept = append(kept, l.movieFile(t, c.folder))
			}
			old.Monitored, old.ProfileID = false, 3
			second := &Snapshot{Kind: Radarr, Version: "6.4.4", Via: ViaAPI, Folders: []Folder{{Path: "/movies"}}, Titles: []Title{old},
				QualityProfiles: []Profile{{ID: 3, Name: "HD-1080p", Cutoff: "Bluray-1080p"}}}
			second.finish()
			l.keep(t, second)
			mv := l.move(t, Choices{})
			if got := lineOf(t, mv.Report, "title:movie:tmdb:7002"); got.Result != ResAlready {
				t.Errorf("line %s %q, want already here", got.Result, got.Detail)
			}
			if after := l.count(t, row); after != before {
				t.Errorf("its rules and Keep up to date changed: %d, was %d", after, before)
			}
			if n := l.count(t, "SELECT count(*) FROM versions v JOIN titles t ON t.id = v.title_id WHERE json_extract(t.source_ids, '$.tmdb') = '7222'"); n != 1 {
				t.Errorf("%d versions, want 1", n)
			}
			l.undo(t, mv.ID)
			if after := l.count(t, row); after != before {
				t.Errorf("after undo: %d, was %d", after, before)
			}
			for _, f := range kept {
				if _, err := os.Stat(f); err != nil {
					t.Error(err)
				}
			}
		})
	}
}

// Radarr lists both ids: the movie comes over with the folder of the id TMDB
// has now, whichever is read first, and with the old entry's folder when only
// that one has files.
func TestMoveMergedMovieBesideItsNewEntry(t *testing.T) {
	for _, oldFirst := range []bool{true, false} {
		for _, both := range []bool{true, false} {
			t.Run(fmt.Sprint("old first ", oldFirst, ", both have files ", both), func(t *testing.T) {
				l := mergedLab(t, func(radarr, _ *Snapshot) {
					a, b := oldMovie(11, "7002", "tt7002", "Merged Old (2010)"), oldMovie(13, "7222", "tt7002", "Merged (2010)")
					if !oldFirst {
						a, b = b, a
					}
					radarr.Titles = append(radarr.Titles, a, b)
				})
				files, folder := []string{l.movieFile(t, "Merged Old (2010)")}, "Merged Old (2010)"
				if both {
					files, folder = append(files, l.movieFile(t, "Merged (2010)")), "Merged (2010)"
				}
				mv := l.move(t, Choices{})
				now, old := ResAdopted, ResAlready
				if !both {
					now, old = ResCreated, ResAdopted
				}
				if got := lineOf(t, mv.Report, "title:movie:tmdb:7222"); got.Result != now {
					t.Errorf("the entry TMDB has now: %s %q, want %s", got.Result, got.Detail, now)
				}
				if got := lineOf(t, mv.Report, "title:movie:tmdb:7002"); got.Result != old || !strings.Contains(got.Detail, "merged") {
					t.Errorf("the old entry: %s %q, want %s", got.Result, got.Detail, old)
				}
				if n := l.count(t, "SELECT count(*) FROM versions v JOIN titles t ON t.id = v.title_id JOIN files f ON f.version_id = v.id AND f.state = 'present' WHERE json_extract(t.source_ids, '$.tmdb') = '7222' AND v.folder_name = ?", folder); n != 1 {
					t.Errorf("the movie does not use %s with its file (%d)", folder, n)
				}
				l.undo(t, mv.ID)
				if n := l.count(t, "SELECT count(*) FROM titles WHERE state != 'removed' AND json_extract(source_ids, '$.tmdb') = '7222'"); n != 0 {
					t.Errorf("%d titles left after undo", n)
				}
				for _, f := range files {
					if _, err := os.Stat(f); err != nil {
						t.Error(err)
					}
				}
			})
		}
	}
}

// The entry TMDB has now is in a folder the owner leaves behind: the old one
// still brings the movie over, rather than waiting for one that never comes.
func TestMoveMergedMovieWhoseNewEntryIsLeftOut(t *testing.T) {
	l := mergedLab(t, func(radarr, _ *Snapshot) {
		other := oldMovie(13, "7222", "tt7002", "Merged (2010)")
		other.Path = "/other/Merged (2010)"
		radarr.Folders = append(radarr.Folders, Folder{Path: "/other"})
		radarr.Titles = append(radarr.Titles, oldMovie(11, "7002", "tt7002", "Merged Old (2010)"), other)
	})
	l.movieFile(t, "Merged Old (2010)")
	mv := l.move(t, Choices{LeaveFolders: []string{"/other"}})
	if got := lineOf(t, mv.Report, "title:movie:tmdb:7222"); got.Result != ResSkipped {
		t.Errorf("the left out entry: %s %q", got.Result, got.Detail)
	}
	if got := lineOf(t, mv.Report, "title:movie:tmdb:7002"); got.Result != ResAdopted {
		t.Errorf("the old entry: %s %q", got.Result, got.Detail)
	}
	if n := l.count(t, "SELECT count(*) FROM titles WHERE json_extract(source_ids, '$.tmdb') = '7222'"); n != 1 {
		t.Errorf("%d movies, want the merged one", n)
	}
}

// Seerr read after Radarr, in an import of its own: its request still finds
// the movie that came in under the id it was merged into.
func TestMoveRequestForMergedMovieInALaterImport(t *testing.T) {
	l := mergedLab(t, func(radarr, seerr *Snapshot) {
		seerr.Users, seerr.Requests = seerr.Users[:1], nil
		radarr.Titles = append(radarr.Titles, oldMovie(11, "7002", "tt7002", "Merged (2010)"))
	})
	l.movieFile(t, "Merged (2010)")
	l.move(t, Choices{})
	seerr := &Snapshot{Kind: Seerr, Via: ViaAPI, Users: []User{{SourceID: 1, Name: "luis", Admin: true, Owner: true}, {SourceID: 2, Name: "Ana", Permissions: []string{"REQUEST"}}},
		Requests: []Request{{SourceID: 8, Kind: "movie", IDs: map[string]string{"tmdb": "7002"}, State: "approved", By: 2, ByName: "Ana", Created: "2026-09-01T10:00:00Z"}}}
	seerr.finish()
	l.keep(t, seerr)
	mv := l.move(t, Choices{})
	if n := l.count(t, "SELECT count(*) FROM asks a JOIN titles t ON t.id = a.title_id WHERE a.tmdb_id = '7222' AND json_extract(t.source_ids, '$.tmdb') = '7222'"); n != 1 {
		t.Errorf("%d requests on the merged movie, want 1: %+v", n, lineOf(t, mv.Report, "ask:seerr:8"))
	}
	if mv = l.move(t, Choices{}); l.count(t, "SELECT count(*) FROM asks WHERE tmdb_id IN ('7002', '7222')") != 1 {
		t.Errorf("importing again made the request twice: %+v", lineOf(t, mv.Report, "ask:seerr:8"))
	}
}

// goneThenAway knows its movies until it said one is gone and proved it knows
// others; from then on it answers "no such movie" to everything.
type goneThenAway struct {
	metadata.Provider
	proved bool
}

func (g *goneThenAway) Movie(ctx context.Context, id string) (metadata.Movie, error) {
	if g.proved {
		return metadata.Movie{}, metadata.ErrNotFound
	}
	m, err := g.Provider.Movie(ctx, id)
	g.proved = id == "tmdb:"+alwaysThere
	return m, err
}

// Every movie called gone has its own proof: one that really is gone does not
// vouch for a server that breaks later in the same import.
func TestMoveAsksForProofForEveryGoneMovie(t *testing.T) {
	l := mergedLab(t, func(*Snapshot, *Snapshot) {})
	r := &run{m: l.mv, ctx: context.Background(), rep: &Report{}}
	l.mv.Library.Metadata = &goneThenAway{Provider: l.mv.Library.Metadata}
	item := func(id string) Item {
		return Item{Name: id, Title: &TitlePlan{Kind: "movie", ID: "tmdb:" + id, IDs: map[string]string{"tmdb": id, "imdb": "tt" + id}}}
	}
	if res, d, done := r.checkMovie(item("7001"), true); res != ResSkipped || !done {
		t.Fatalf("the movie that is gone: %s %q", res, d)
	}
	r.deferred = false
	if res, d, done := r.checkMovie(item("7222"), true); res != ResFailed || !done || !r.deferred || r.movieGone("7222") {
		t.Errorf("a movie after the server broke: %s %q, tried again %v", res, d, r.deferred)
	}
	// With no files Adopt is never asked, so the wait is this check's to ask for.
	r.deferred, l.mv.Library.Metadata = false, failingIDs{all: metadata.ErrServiceUnavailable}
	if res, d, _ := r.checkMovie(item("7222"), true); res != ResFailed || !r.deferred {
		t.Errorf("a movie with no files while the server is away: %s %q, tried again %v", res, d, r.deferred)
	}
}

// failingIDs answers the ids it holds with that error.
type failingIDs struct {
	metadata.Provider
	errs map[string]error
	all  error
}

func (f failingIDs) Movie(ctx context.Context, id string) (metadata.Movie, error) {
	if f.all != nil {
		return metadata.Movie{}, f.all
	}
	if err := f.errs[id]; err != nil {
		return metadata.Movie{}, err
	}
	return f.Provider.Movie(ctx, id)
}

// A metadata server that answers "no such movie" to everything (a wrong
// address, a proxy in between) or is away for the IMDb question proves
// nothing: the movies fail, stay out of the Not imported list, and the old
// app's key is kept for the next try.
func TestMoveNeverCallsAMovieGoneWhileTheServerIsAway(t *testing.T) {
	for name, f := range map[string]failingIDs{
		"404 for everything":  {all: metadata.ErrNotFound},
		"away for IMDb":       {errs: map[string]error{"imdb:tt7001": metadata.ErrServiceUnavailable}},
		"too busy for IMDb":   {errs: map[string]error{"imdb:tt7001": metadata.ErrRateLimited}},
		"away for the check":  {errs: map[string]error{"tmdb:603": metadata.ErrServiceUnavailable}},
		"away for everything": {all: metadata.ErrServiceUnavailable},
	} {
		for _, files := range []bool{true, false} {
			t.Run(fmt.Sprint(name, ", files ", files), func(t *testing.T) {
				l := mergedLab(t, func(radarr, _ *Snapshot) {
					radarr.Titles = append(radarr.Titles, oldMovie(12, "7001", "tt7001", "Dropped (2010)"))
				})
				if files {
					l.movieFile(t, "Dropped (2010)")
				}
				f.Provider = l.mv.Library.Metadata
				l.mv.Library.Metadata = f
				// The import waits for the server; the first wait ends it here.
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				waits := 0
				ctx = library.WithAdoptWait(ctx, func(int, time.Duration) { waits++; cancel() })
				by := domain.Actor{Kind: "user", ID: 1}
				p := l.plan(t)
				mv, err := l.mv.Start(context.Background(), l.snaps, Choices{PathRules: l.rules, People: l.people}, PlanHash(p), by)
				if err != nil {
					t.Fatal(err)
				}
				rep := l.mv.Run(ctx, mv.ID, p, false, by, nil)
				if waits == 0 {
					t.Error("the import did not wait for the server")
				}
				if got := lineOf(t, rep, "title:movie:tmdb:7001"); got.Result != ResFailed || strings.Contains(got.Detail, "any more") {
					t.Errorf("%s %q, want failed", got.Result, got.Detail)
				}
				for _, n := range rep.NotMoved {
					if n.Group == GroupTitles {
						t.Errorf("listed as not imported: %+v", n)
					}
				}
				if err := l.mv.setState(context.Background(), mv.ID, "done", rep); err != nil {
					t.Fatal(err)
				}
				if !l.keysKept(t) {
					t.Error("the old app's key was forgotten")
				}
			})
		}
	}
}

// backAtProof says "no such movie" to everything until it is asked whether
// it works; from that question on it does.
type backAtProof struct {
	metadata.Provider
	back bool
}

func (b *backAtProof) Movie(ctx context.Context, id string) (metadata.Movie, error) {
	if b.back = b.back || id == "tmdb:"+alwaysThere; !b.back {
		return metadata.Movie{}, metadata.ErrNotFound
	}
	return b.Provider.Movie(ctx, id)
}

// A server that comes back just as it is asked for proof does not make the
// movie it missed a moment before a gone one.
func TestMoveServerBackAtTheProofMakesNoMovieGone(t *testing.T) {
	l := mergedLab(t, func(radarr, _ *Snapshot) {
		radarr.Titles = append(radarr.Titles, oldMovie(13, "7222", "tt7002", "Merged (2010)"))
	})
	l.movieFile(t, "Merged (2010)")
	r := &run{m: l.mv, ctx: context.Background(), rep: &Report{}}
	works := l.mv.Library.Metadata
	l.mv.Library.Metadata = &backAtProof{Provider: works}
	it := Item{Name: "Merged", Title: &TitlePlan{Kind: "movie", ID: "tmdb:7222", IDs: map[string]string{"tmdb": "7222", "imdb": "tt7002"}}}
	if res, d, done := r.checkMovie(it, false); done || r.movieGone("7222") || len(r.rep.NotMoved) != 0 {
		t.Errorf("a movie TMDB has: %s %q, gone %v", res, d, r.movieGone("7222"))
	}
	l.mv.Library.Metadata = &backAtProof{Provider: works}
	mv := l.move(t, Choices{})
	if got := lineOf(t, mv.Report, "title:movie:tmdb:7222"); got.Result == ResSkipped {
		t.Errorf("left behind: %q", got.Detail)
	}
}

// Both entries hold a file of the same name: what Radarr recorded for the old
// one's file is not written onto the file of the movie it was merged into,
// also when only their Library folders differ or the old one has a 4K copy.
func TestMoveMergedMovieKeepsTheQualityOfItsOwnFile(t *testing.T) {
	const file = "Merged.2010.1080p.mkv"
	for name, c := range map[string]struct {
		root, folder string
		fourK        bool
	}{
		"another folder":                   {"/movies", "Merged Old (2010)", false},
		"the same folder name, other root": {"/second", "Merged (2010)", false},
		"with a 4K copy":                   {"/movies", "Merged Old (2010)", true},
	} {
		t.Run(name, func(t *testing.T) {
			second, uhd := t.TempDir(), t.TempDir()
			l := mergedLab(t, func(radarr, _ *Snapshot) {
				radarr.QualityProfiles = []Profile{{ID: 2, Name: "HD-1080p", Cutoff: "Bluray-1080p"}}
				a, b := oldMovie(11, "7002", "tt7002", c.folder), oldMovie(13, "7222", "tt7002", "Merged (2010)")
				a.Path = c.root + "/" + c.folder
				if c.root != "/movies" {
					radarr.Folders = append(radarr.Folders, Folder{Path: c.root})
				}
				a.Files, b.Files = []TitleFile{{Name: file, Quality: "WEBDL-720p"}}, []TitleFile{{Name: file, Quality: "Bluray-1080p"}}
				radarr.Titles = append(radarr.Titles, a, b)
			})
			l.rules = append(l.rules, PathRule{From: "/second", To: filepath.ToSlash(second)}, PathRule{From: "/movies4k", To: filepath.ToSlash(uhd)})
			l.movieFile(t, "Merged (2010)")
			if c.root == "/movies" {
				l.movieFile(t, c.folder)
			} else {
				onDiskFile(t, filepath.Join(second, c.folder, file))
			}
			if c.fourK {
				old := oldMovie(1, "7002", "tt7002", c.folder)
				old.Path, old.Files = "/movies4k/"+c.folder, []TitleFile{{Name: file, Quality: "Remux-2160p"}}
				onDiskFile(t, filepath.Join(uhd, c.folder, file))
				s := &Snapshot{Kind: Radarr, Via: ViaAPI, Folders: []Folder{{Path: "/movies4k"}}, Titles: []Title{old},
					QualityProfiles: []Profile{{ID: 2, Name: "Ultra-HD", Cutoff: "Remux-2160p"}}}
				s.finish()
				saved, err := Save(context.Background(), l.st, 1, s)
				if err != nil {
					t.Fatal(err)
				}
				l.snaps = append(l.snaps, saved.ID)
				four := false
				for _, g := range l.plan(t).Groups {
					for _, it := range g.Items {
						four = four || it.Key == "title:movie:tmdb:7002" && it.Title.FourK != nil
					}
				}
				if !four {
					t.Fatal("the old entry has no 4K copy in the plan")
				}
			}
			mv := l.move(t, Choices{})
			if got := lineOf(t, mv.Report, "title:movie:tmdb:7002"); got.Result != ResAlready || strings.Contains(got.Detail, "updated") {
				t.Errorf("the old entry: %s %q", got.Result, got.Detail)
			}
			if n := l.count(t, "SELECT count(*) FROM files f JOIN versions v ON v.id = f.version_id JOIN titles t ON t.id = v.title_id WHERE f.state = 'present' AND json_extract(t.source_ids, '$.tmdb') = '7222' AND json_extract(f.media_info, '$."+mediafiles.RecordedQualityKey+"') = 'Bluray-1080p'"); n != 1 {
				t.Errorf("%d files with the quality of the current entry, want 1", n)
			}
		})
	}
}

// awayAfter answers that many lookups of one id, then is away.
type awayAfter struct {
	metadata.Provider
	id   string
	left int
}

func (a *awayAfter) Movie(ctx context.Context, id string) (metadata.Movie, error) {
	if id == a.id {
		if a.left--; a.left < 0 {
			return metadata.Movie{}, metadata.ErrServiceUnavailable
		}
	}
	return a.Provider.Movie(ctx, id)
}

// An old entry that had to wait for the current one also waits for a metadata
// server that went away in the meantime.
func TestMoveMergedMovieWaitsForTheServerOnItsLastTurn(t *testing.T) {
	l := mergedLab(t, func(radarr, _ *Snapshot) {
		other := oldMovie(13, "7222", "tt7002", "Merged (2010)")
		other.Path = "/other/Merged (2010)"
		radarr.Folders = append(radarr.Folders, Folder{Path: "/other"})
		radarr.Titles = append(radarr.Titles, oldMovie(11, "7002", "tt7002", "Merged Old (2010)"), other)
	})
	l.movieFile(t, "Merged Old (2010)")
	l.mv.Library.Metadata = &awayAfter{Provider: l.mv.Library.Metadata, id: "imdb:tt7002", left: 1}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	waits := 0
	ctx = library.WithAdoptWait(ctx, func(int, time.Duration) { waits++; cancel() })
	by, choices := domain.Actor{Kind: "user", ID: 1}, Choices{PathRules: l.rules, People: l.people, LeaveFolders: []string{"/other"}}
	p, err := LoadPlan(context.Background(), l.st, l.snaps, choices)
	if err != nil {
		t.Fatal(err)
	}
	mv, err := l.mv.Start(context.Background(), l.snaps, choices, PlanHash(p), by)
	if err != nil {
		t.Fatal(err)
	}
	rep := l.mv.Run(ctx, mv.ID, p, false, by, nil)
	if got := lineOf(t, rep, "title:movie:tmdb:7002"); got.Result != ResFailed || waits == 0 {
		t.Errorf("%s %q after %d waits, want it to wait", got.Result, got.Detail, waits)
	}
}

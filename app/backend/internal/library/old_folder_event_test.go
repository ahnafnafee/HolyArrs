package library

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// oldFolders reads the old_folder of each stored event of kind, oldest first,
// "" for an event without one.
func oldFolders(t *testing.T, s *database.Store, kind string) []string {
	t.Helper()
	es, _, err := s.Events(context.Background(), database.EventFilter{Kinds: []string{kind}})
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for i := len(es) - 1; i >= 0; i-- {
		old, _ := es[i].Data["old_folder"].(string)
		out = append(out, old)
	}
	return out
}

// Media servers hear of the folder a title left only from this event.
func TestMoveNamesTheOldFolder(t *testing.T) {
	for _, c := range []struct {
		name, kind string
		rels       []string
		old        string // below the Library folder it leaves
	}{
		{"movie", "movie", []string{duneDir + "/Dune.mkv"}, duneDir},
		{"movie in a flat folder", "movie", []string{"Dune.mkv"}, ""},
		{"show", "show", []string{duneDir + "/Season 01/e1.mkv", duneDir + "/Season 02/e1.mkv"}, duneDir},
		{"artist", "artist", []string{duneDir + "/Harbour Songs (2019)/01.flac"}, duneDir},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newMoveWorld(t, c.kind, c.rels...)
			if j := w.move(1); j.State != "done" {
				t.Fatalf("%+v", j)
			}
			if got, want := oldFolders(t, w.s, domain.EventTitleMoved), filepath.Join(w.from.Path, c.old); len(got) != 1 || got[0] != want {
				t.Fatalf("old folders %q, want %q", got, want)
			}
		})
	}
}

// The app went down once the Library was written: the move that goes on has no
// plan any more, and still names the folder the title left.
func TestMoveCutOffNamesTheOldFolder(t *testing.T) {
	w := newMoveWorld(t, "movie", duneDir+"/Dune.mkv")
	writeFile(t, w.at(w.from, "Arrival (2016)/x.mkv"), "another title") // an empty folder would look like a drive that is away
	w.twoDisks(nil)
	w.worked(w.move(1))
	from, to := w.at(w.from, duneDir), w.at(w.to, duneDir)
	w.saved(moveNotes{Plan: MovePlan{VersionID: w.version(), FromDir: from, ToDir: to, Steps: []MoveStep{{From: w.at(w.from, w.rels[0]), To: w.at(w.to, w.rels[0])}}},
		FromRoot: w.from.Path, ToRoot: w.to.Path})
	w.worked(w.start(1))
	if got := oldFolders(t, w.s, domain.EventTitleMoved); len(got) != 2 || got[1] != from {
		t.Fatalf("old folders %q, want %q last", got, from)
	}
}

// A title without files has nothing in a media server, and no folder there.
func TestMoveWithoutFilesNamesNoOldFolder(t *testing.T) {
	w := newMoveWorld(t, "movie", duneDir+"/Dune.mkv")
	w.write("DELETE FROM files")
	if j := w.move(1); j.State != "done" {
		t.Fatalf("%+v", j)
	}
	if got := oldFolders(t, w.s, domain.EventTitleMoved); len(got) != 1 || got[0] != "" {
		t.Fatalf("old folders %q", got)
	}
}

// Only the file that takes the movie's folder along names the old one; a new
// name inside the same folder names none.
func TestRenameNamesTheMovieFolderItLeft(t *testing.T) {
	s := open(t)
	lf := addFolder(t, s)
	ctx := context.Background()
	id, err := AddMovie(ctx, s, dune, AddOptions{}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	svc := &Service{Store: s, Now: func() time.Time { return now }}
	putFile(t, s, lf, id, duneDir+"/wrong name.mkv", "Dune.Part.Two.2024.2160p.BluRay.x265-HOLYARRS", "imported")
	for _, pattern := range []string{"{title} ({year})", "{title} ({year}) {quality}"} {
		setFolderPattern(t, s, pattern)
		plan, err := PlanRename(ctx, s.Read(), []int64{id})
		if err != nil || len(plan) != 1 {
			t.Fatalf("%s: %+v %v", pattern, plan, err)
		}
		if n, err := svc.ApplyRename(ctx, plan, 0, domain.System); err != nil || n != 1 {
			t.Fatalf("%s: %d %v", pattern, n, err)
		}
	}
	vs, _ := database.Select[mediafiles.Version](ctx, s.Read(), "versions", "title_id = ?", id)
	if len(vs) != 1 || vs[0].FolderName == duneDir {
		t.Fatalf("the folder was not renamed: %+v", vs)
	}
	got, want := oldFolders(t, s, domain.EventRenamed), filepath.Join(lf.Path, duneDir)
	if len(got) != 2 || got[0] != "" || got[1] != want {
		t.Fatalf("old folders %q, want none, then %q", got, want)
	}
}

// Tracks that go into another album folder name the one they left, so the old
// album does not stay beside the new one. A new track name names none.
func TestLeftAlbum(t *testing.T) {
	for _, c := range []struct{ from, to, want string }{
		{"Lab Band/Old Days/01.flac", "Lab Band/Old Days (2010)/01.flac", "Lab Band/Old Days"},
		{"Lab Band/Old Days/CD 1/01.flac", "Lab Band/Old Days (2010)/1-01.flac", "Lab Band/Old Days"},
		{"Lab Band/Old Days/CD 1/01.flac", "Lab Band/Old Days/1-01.flac", ""},
		{"Lab Band/Old Days/1.flac", "Lab Band/Old Days/01.flac", ""},
		{"Lab Band/01.flac", "Lab Band/Old Days/01.flac", "Lab Band"}, // a loose track
		{"Lab Band/01.flac", "Lab Band/02.flac", ""},
		{"01.flac", "Lab Band/Old Days/01.flac", ""},
		{"Lab Band/../01.flac", "Lab Band/Old Days/01.flac", ""},
		{"../Old Days/01.flac", "Lab Band/Old Days/01.flac", ""},
		{"Lab Band//01.flac", "Lab Band/Old Days/01.flac", ""},
		{"Lab Band/Old\\Days/01.flac", "Lab Band/Old Days/01.flac", ""},
	} {
		if got := leftAlbum(c.from, c.to); got != c.want {
			t.Errorf("%s to %s: %q, want %q", c.from, c.to, got, c.want)
		}
	}
}

func TestRenameNamesTheAlbumFolderItLeft(t *testing.T) {
	svc, s, _, lf := musicService(t)
	ctx := t.Context()
	id, vID := refreshedLabArtist(t, svc)
	sl := trackSlots(t, s, id)
	putTrack(t, s, lf.Path, vID, "Lab Band/old days/track1.flac", "imported", sl[rgOld+":1:1"])
	putTrack(t, s, lf.Path, vID, "Lab Band/Middle (2018)/wrong.mp3", "imported", sl[rgMid+":1:1"])
	plan, err := PlanRename(ctx, s.Read(), []int64{id})
	if err != nil {
		t.Fatal(err)
	}
	if n, err := svc.ApplyRename(ctx, plan, 0, domain.System); err != nil || n != 2 {
		t.Fatalf("renamed %d %v", n, err)
	}
	got := oldFolders(t, s, domain.EventRenamed)
	slices.Sort(got)
	if want := []string{"", filepath.Join(lf.Path, "Lab Band", "old days")}; !slices.Equal(got, want) {
		t.Fatalf("old folders %q, want %q", got, want)
	}
}

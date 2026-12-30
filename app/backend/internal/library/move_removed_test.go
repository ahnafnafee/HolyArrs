package library

import (
	"context"
	"os"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// A deleted title no longer holds its folder name, so another title can be
// moved there. One that is still in the Library, or was restored, does.
func TestMoveIntoTheFolderOfADeletedTitle(t *testing.T) {
	ctx := context.Background()
	const moving = duneDir + "/e1.mkv"
	for _, c := range []struct {
		name, kind, theirs            string
		remove, deleteFiles, takeBack bool
		refused                       bool // the plan says no
		stops                         bool // the file there is another one, so the move stops
	}{
		{name: "movie", kind: "movie", theirs: "old.mkv", remove: true, deleteFiles: true},
		{name: "show", kind: "show", theirs: "old.mkv", remove: true, deleteFiles: true},
		{name: "artist", kind: "artist", theirs: "old.mkv", remove: true, deleteFiles: true},
		{name: "files kept", kind: "movie", theirs: "old.mkv", remove: true},
		{name: "files kept, same name", kind: "movie", theirs: "e1.mkv", remove: true, stops: true},
		{name: "restored", kind: "movie", theirs: "old.mkv", remove: true, deleteFiles: true, takeBack: true, refused: true},
		{name: "not deleted", kind: "movie", theirs: "old.mkv", refused: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newMoveWorld(t, c.kind, moving)
			other, err := AddMovie(ctx, w.s, metadata.Movie{Name: "Bluey", Year: 2018, IDs: map[string]string{"tmdb": "77"}},
				AddOptions{LibraryFolderID: movieFolderFor(t, w)}, nil, now, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			w.write("UPDATE titles SET kind = ? WHERE id = ?", c.kind, other)
			w.write("UPDATE versions SET folder_name = ?, library_folder_id = ? WHERE title_id = ?", duneDir, w.to.ID, other)
			theirs := w.at(w.to, duneDir+"/"+c.theirs)
			f := putFile(t, w.s, w.to, other, duneDir+"/"+c.theirs, "theirs", "adopted")
			// As long as the file that moves, with other bytes.
			body := "other:" + moving
			writeFile(t, theirs, body)
			w.write("UPDATE files SET size = ? WHERE id = ?", len(body), f.ID)

			svc := &Service{Store: w.s, Now: now.UTC}
			if c.remove {
				if _, err := svc.Remove(ctx, other, RemoveChoice{DeleteFiles: c.deleteFiles}, true, domain.System); err != nil {
					t.Fatal(err)
				}
			}
			if c.takeBack {
				if res, _, err := svc.RestoreHeld(ctx, []int64{f.ID}, "", domain.System); err != nil || len(res) != 1 || res[0].Result != "restored" {
					t.Fatalf("restore %+v %v", res, err)
				}
			}
			plans, err := PlanMove(ctx, w.s.Read(), w.s.Read(), w.id, w.to.ID)
			if err != nil || len(plans) != 1 {
				t.Fatalf("%+v %v", plans, err)
			}
			if c.refused {
				if plans[0].Blocked != ErrVersionFolder.Error() {
					t.Fatalf("blocked %q, want %q", plans[0].Blocked, ErrVersionFolder)
				}
				return
			}
			if plans[0].Blocked != "" {
				t.Fatalf("blocked %q", plans[0].Blocked)
			}
			j := w.move(1)
			if !c.deleteFiles {
				if got, err := os.ReadFile(theirs); err != nil || string(got) != body {
					t.Fatalf("the deleted title's kept file is now %q (%v)", got, err)
				}
			}
			in := w.to
			if c.stops {
				in = w.from
				if j.State != "failed" || !strings.Contains(j.Error.Message, "never replaces it") {
					t.Fatalf("move %s: %+v", j.State, j.Error)
				}
			} else if j.State != "done" {
				t.Fatalf("move %s: %+v", j.State, j.Error)
			}
			if got, err := os.ReadFile(w.at(in, moving)); err != nil || string(got) != "video:"+moving {
				t.Fatalf("the moved title's file is %q (%v)", got, err)
			}
		})
	}
}

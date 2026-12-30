package library

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func (w *sharedWorld) service() *Service {
	return &Service{Store: w.s, Now: func() time.Time { return now }}
}

func (w *sharedWorld) rows(name string) (rels []string) {
	w.t.Helper()
	fs, err := database.Select[mediafiles.File](context.Background(), w.s.Read(), "files", "version_id = ? AND state = 'present' ORDER BY id", w.version(name))
	if err != nil {
		w.t.Fatal(err)
	}
	for _, f := range fs {
		rels = append(rels, f.RelativePath)
	}
	return rels
}

// A scan of one movie does not take the videos of the others in its folder for
// its own, although the folder was never marked as shared.
func TestScanOfOneMovieLeavesTheOthersInItsFolder(t *testing.T) {
	w := newShared(t, false)
	if _, err := w.service().RescanTitle(context.Background(), w.ids["Alien"], domain.System); err != nil {
		t.Fatal(err)
	}
	for _, rel := range w.rows("Alien") {
		if strings.HasSuffix(rel, "Aliens.mkv") || strings.HasSuffix(rel, "Alien.3.mkv") {
			t.Errorf("the scan gave Alien %s", rel)
		}
	}
	// A video that nobody has is still found.
	writeFile(t, w.at(w.from, coll+"/Alien Resurrection.mkv"), "new")
	if _, err := w.service().RescanTitle(context.Background(), w.ids["Alien"], domain.System); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(w.rows("Alien"), "|"), "Resurrection") {
		t.Error("the new video was not found")
	}
}

// A file that another title has too stays when this one is deleted, whether an
// older scan gave it to this title as a leftover or as its own.
func TestDeleteLeavesAFileOfAnotherTitle(t *testing.T) {
	ctx, all := context.Background(), RemoveChoice{DeleteFiles: true}
	w := newShared(t, false)
	note := w.file(w.ids["Alien"], coll+"/Aliens.mkv", "found")
	w.write("UPDATE files SET leftover_reason = 'movie_has_file' WHERE id = ?", note)
	if _, err := w.service().RemoveLeftover(ctx, w.ids["Alien"], note, domain.System); err == nil || !strings.Contains(err.Error(), "another title") {
		t.Errorf("deleting the leftover: %v", err)
	}
	w.only(w.from, of("Aliens")...)

	w.file(w.ids["Alien"], coll+"/Alien.3.mkv", "adopted")
	p, err := w.service().Remove(ctx, w.ids["Alien"], all, true, domain.System)
	if err != nil || !p.Applied {
		t.Fatalf("delete %+v %v", p, err)
	}
	w.only(w.from, append(append(of("Aliens"), of("Alien.3")...), "poster.jpg")...)
	if _, err := os.Stat(w.at(w.from, coll+"/Alien.mkv")); err == nil {
		t.Error("its own file stayed")
	}
	// Once the other title is gone, nothing holds the file back.
	w.write("UPDATE titles SET state = 'removed' WHERE id = ?", w.ids["Alien"])
	if _, err := w.service().Remove(ctx, w.ids["Alien.3"], all, true, domain.System); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(w.at(w.from, coll+"/Alien.3.mkv")); err == nil {
		t.Error("Alien.3 cannot be deleted any more")
	}
}

// The subtitles of two videos that differ only in the extension stay with the
// one that stays, and go when both do.
func TestDeleteLeavesSubtitlesOfTheSameName(t *testing.T) {
	ctx, all := context.Background(), RemoveChoice{DeleteFiles: true}
	w := newShared(t, true)
	if err := os.Rename(w.at(w.from, coll+"/Aliens.mkv"), w.at(w.from, coll+"/Alien.mp4")); err != nil {
		t.Fatal(err)
	}
	w.write("UPDATE files SET relative_path = ? WHERE version_id = ?", coll+"/Alien.mp4", w.version("Aliens"))
	for i, name := range []string{"Alien", "Aliens"} {
		if _, err := w.service().Remove(ctx, w.ids[name], all, true, domain.System); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(w.at(w.from, coll+"/Alien.en.srt")); (err == nil) != (i == 0) {
			t.Errorf("after deleting %s: subtitle %v", name, err)
		}
	}
}

// Into a flat Library folder: a file of the same name and content that another
// copy has there is not taken for the moved one.
func TestMoveIntoAFlatFolderLeavesAnotherCopysFile(t *testing.T) {
	w := newShared(t, true)
	w.write("UPDATE library_folders SET flat = 1 WHERE id = ?", w.to.ID)
	w.write("UPDATE versions SET library_folder_id = ?, folder_name = '' WHERE title_id = ?", w.to.ID, w.ids["Aliens"])
	w.write("UPDATE files SET relative_path = 'Alien.mkv' WHERE version_id = ?", w.version("Aliens"))
	writeFile(t, w.at(w.to, "Alien.mkv"), "video:"+coll+"/Alien.mkv")
	ps, err := PlanMove(context.Background(), w.s.Read(), w.s.Read(), w.ids["Alien"], w.to.ID)
	if err != nil || len(ps) != 1 || !strings.Contains(ps[0].Blocked, "another title") {
		t.Errorf("plan %+v %v", ps, err)
	}
}

// A file that another title has too keeps its name: the other one would lose it.
func TestRenameLeavesAFileOfAnotherTitle(t *testing.T) {
	w := newShared(t, true)
	w.write("UPDATE files SET relative_path = ? WHERE version_id = ?", coll+"/Aliens.mkv", w.version("Alien"))
	skip := func() string {
		plan, err := PlanRename(context.Background(), w.s.Read(), []int64{w.ids["Alien"]})
		if err != nil || len(plan) != 1 {
			t.Fatalf("plan %+v %v", plan, err)
		}
		return plan[0].Skip
	}
	if got := skip(); got != whyOwned {
		t.Errorf("skip %q", got)
	}
	// Another spelling is the same file only on a disk that ignores case.
	writeFile(t, w.at(w.from, coll+"/ALIENS.mkv"), "x")
	w.write("UPDATE files SET relative_path = ? WHERE version_id = ?", coll+"/ALIENS.mkv", w.version("Alien"))
	if got := skip(); (got == whyOwned) != FoldsCase(w.from.Path) {
		t.Errorf("in capitals: skip %q", got)
	}
	w.write("UPDATE titles SET state = 'removed' WHERE id = ?", w.ids["Aliens"])
	if got := skip(); got != "" {
		t.Errorf("nobody else has it: %q", got)
	}
}

// Movies that lie loose in a Library folder share no folder: one that moves is
// not marked as shared, so scans look in its new folder. A file that two of them
// have stays.
func TestMoveOutOfAFlatFolder(t *testing.T) {
	w := newShared(t, false)
	w.write("DELETE FROM files")
	w.write("UPDATE versions SET folder_name = ''")
	for name, id := range w.ids {
		w.file(id, name+".mkv", "adopted")
	}
	w.move("Alien")
	if w.shared("Alien") {
		t.Error("a movie alone in its new folder is marked as shared")
	}
	w.file(w.ids["Alien.3"], "Aliens.mkv", "adopted")
	if _, err := w.service().Move(context.Background(), w.ids["Aliens"], w.to.ID, true, domain.System); err == nil || !strings.Contains(err.Error(), "another title") {
		t.Errorf("err %v", err)
	}
	if _, err := os.Stat(w.at(w.from, "Aliens.mkv")); err != nil {
		t.Error("a file of another movie went along")
	}
}

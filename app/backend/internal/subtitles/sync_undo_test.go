package subtitles

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/subtitles/sites/fakesite"
	"github.com/HolyArrs/holyarrs/app/backend/internal/subtitles/subtext"
)

// presentRow is the one subtitle beside the movie now.
func presentRow(t *testing.T, f *fix) Subtitle {
	t.Helper()
	rows, err := database.Select[Subtitle](context.Background(), f.st.Read(), "subtitles", "file_id = ? AND place = 'beside' AND state = 'present'", f.movieFile)
	if err != nil || len(rows) != 1 {
		t.Fatalf("present rows %+v %v", rows, err)
	}
	return rows[0]
}

func readText(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A Sync fix notes where the text from before waits, and Undo puts that text
// back byte for byte, holding the synced text aside in its place. Two fixes
// are undone one at a time, back to the subtitle as it was saved.
func TestService_UndoSync(t *testing.T) {
	f := newFix(t)
	s, _ := svc(t, f, fakesite.Lab())
	ctx := context.Background()
	wishAll(t, f, Want{Language: "en"})
	res, _ := s.Search(ctx, f.movieFile, SearchOptions{}, domain.System)
	rel := res.Outcomes[0].Path
	saved := presentRow(t, f)
	text0 := readText(t, f.abs(rel))

	// Undo needs a Sync fix to undo.
	if _, err := s.UndoSync(ctx, saved.ID, domain.System); !errors.Is(err, ErrNoUndo) {
		t.Fatalf("never synced: %v", err)
	}

	s1, err := s.Sync(ctx, saved.ID, subtext.Fix{OffsetMS: 2000}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	text1 := readText(t, f.abs(rel))
	orig1, _ := s1.Sync["original"].(string)
	if !strings.HasPrefix(orig1, importer.HoldingDir+"/") || !relInLib(orig1) || readText(t, f.abs(orig1)) != text0 {
		t.Fatalf("original %q", orig1)
	}
	if es := eventsOf(t, f.st, EventSynced); len(es) != 1 || es[0].Data["original"] != orig1 {
		t.Fatalf("synced event %+v", es)
	}
	s2, err := s.Sync(ctx, s1.ID, subtext.Fix{OffsetMS: 500, Breaks: []subtext.Break{{FromMS: 3000, OffsetMS: 1500}}}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	text2 := readText(t, f.abs(rel))
	orig2, _ := s2.Sync["original"].(string)
	if orig2 == "" || orig2 == orig1 || readText(t, f.abs(orig2)) != text1 || text2 == text1 {
		t.Fatalf("second original %q", orig2)
	}

	// Undo the second fix: the text after the first comes back, with the
	// first fix's row, so it can be undone in turn.
	u1, err := s.UndoSync(ctx, s2.ID, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if got := readText(t, f.abs(rel)); got != text1 {
		t.Fatalf("undo 1 put back %q, want %q", got, text1)
	}
	if _, err := os.Lstat(f.abs(orig2)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the held copy stayed after it was put back: %v", err)
	}
	now1 := presentRow(t, f)
	if now1.ID != u1.ID || now1.Sync["original"] != orig1 || now1.Origin != saved.Origin || now1.Language != "en" || *now1.RelativePath != rel {
		t.Fatalf("row after undo %+v", now1)
	}
	es := eventsOf(t, f.st, EventSyncUndone)
	if len(es) != 1 || es[0].Summary != "Put back the timing of "+lastPart(rel)+" from before the Sync fix" {
		t.Fatalf("undo event %+v", es)
	}
	d := es[0].Data
	movedTo, _ := d["moved_to"].(string)
	if d["language"] != "en" || d["path"] != rel || d["offset_ms"] != float64(500) || d["breaks"] == nil || d["undone_subtitle_id"] != float64(s2.ID) ||
		!strings.HasPrefix(movedTo, importer.HoldingDir+"/") || readText(t, f.abs(movedTo)) != text2 {
		t.Fatalf("undo event data %+v", d)
	}
	if _, err := s.UndoSync(ctx, s2.ID, domain.System); !errors.Is(err, ErrNotBeside) {
		t.Fatalf("the replaced row: %v", err)
	}

	// Undo the first: the subtitle as saved, with no fix left to undo.
	if _, err := s.UndoSync(ctx, now1.ID, domain.System); err != nil {
		t.Fatal(err)
	}
	if got := readText(t, f.abs(rel)); got != text0 {
		t.Fatalf("undo 2 put back %q", got)
	}
	back := presentRow(t, f)
	if back.Sync["original"] != nil || back.Score == nil || *back.Score != *saved.Score {
		t.Fatalf("row as saved %+v", back)
	}
	if _, err := s.UndoSync(ctx, back.ID, domain.System); !errors.Is(err, ErrNoUndo) {
		t.Fatalf("nothing left: %v", err)
	}
}

// Undo refuses, and changes nothing, once the text from before was emptied
// from the holding folder, or when the noted place is outside it.
func TestService_UndoSyncRefuses(t *testing.T) {
	f := newFix(t)
	s, _ := svc(t, f, fakesite.Lab())
	ctx := context.Background()
	wishAll(t, f, Want{Language: "en"})
	res, _ := s.Search(ctx, f.movieFile, SearchOptions{}, domain.System)
	rel := res.Outcomes[0].Path
	s1, err := s.Sync(ctx, presentRow(t, f).ID, subtext.Fix{OffsetMS: 2000}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	synced := readText(t, f.abs(rel))
	orig := s1.Sync["original"].(string)
	if err := os.Remove(f.abs(orig)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UndoSync(ctx, s1.ID, domain.System); !errors.Is(err, ErrNoUndo) || !strings.Contains(err.Error(), "no longer in the holding folder") {
		t.Fatalf("emptied: %v", err)
	}
	if readText(t, f.abs(rel)) != synced || presentRow(t, f).ID != s1.ID || len(eventsOf(t, f.st, EventSyncUndone)) != 0 {
		t.Fatal("a refused undo changed something")
	}

	// A folder in the holding folder that links back into the Library is not
	// the holding folder: the file it points at is neither read nor removed.
	other := f.abs("The Lantern (2010)/other.en.srt")
	const otherText = "1\n00:00:01,000 --> 00:00:02,000\nother\n"
	if err := os.WriteFile(other, []byte(otherText), 0o644); err != nil {
		t.Fatal(err)
	}
	link := f.abs(importer.HoldingDir + "/link")
	if err := os.MkdirAll(f.abs(importer.HoldingDir), 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(f.abs("The Lantern (2010)"), link); err != nil {
		t.Fatal(err)
	}
	if err := f.st.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE subtitles SET sync = json_set(sync, '$.original', ?) WHERE id = ?`, importer.HoldingDir+"/link/other.en.srt", s1.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UndoSync(ctx, s1.ID, domain.System); !errors.Is(err, ErrNoUndo) {
		t.Fatalf("through a link: %v", err)
	}
	if readText(t, other) != otherText || readText(t, f.abs(rel)) != synced {
		t.Fatal("the linked file or the subtitle was touched")
	}

	// A noted place outside the holding folder is never read.
	for _, bad := range []string{"The Lantern (2010)/other.srt", "../outside.srt", importer.HoldingDir + "/../x.srt"} {
		if err := f.st.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `UPDATE subtitles SET sync = json_set(sync, '$.original', ?) WHERE id = ?`, bad, s1.ID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.UndoSync(ctx, s1.ID, domain.System); !errors.Is(err, ErrNoUndo) {
			t.Fatalf("%q: %v", bad, err)
		}
	}
}

func lastPart(rel string) string { return rel[strings.LastIndex(rel, "/")+1:] }

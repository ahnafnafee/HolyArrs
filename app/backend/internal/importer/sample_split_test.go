package importer

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Half a movie whose own name has the word "sample" waits like any other half.
func TestHalfOfAMovieNamedSampleWaits(t *testing.T) {
	const name = "Free.Sample.2024.1080p.WEB.H264-HOLYARRS"
	two := []string{name + ".cd1.mp4", name + ".cd2.mp4"}
	for _, c := range []struct {
		minutes int // 0: the movie's length is not known
		files   []string
	}{
		{98, two},
		{0, two},
		{98, []string{"CD1/" + name + ".mp4", "CD2/" + name + ".mp4", "CD2/" + name + "-sample.mp4"}},
	} {
		files := c.files
		w := splitWorld(t, c.minutes, files, []int{49 * 60, 49 * 60, 60}[:len(files)])
		if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE titles SET name = 'Free Sample', aliases = '[]', year = 2024")
			return err
		}); err != nil {
			t.Fatal(err)
		}
		imp, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System)
		if err != nil {
			t.Fatal(err)
		}
		slot := slotOf(t, w)
		if entries, _ := os.ReadDir(w.lib); slot.FileID != nil || len(entries) != 0 {
			t.Errorf("%s (%d min): half a movie went in, plan %+v", files[0], c.minutes, imp.Plan)
		}
		if slot.State != mediafiles.SlotNeedsADecision || slot.LastReason == nil || !strings.Contains(*slot.LastReason, cameInTwo) {
			t.Errorf("%s (%d min): slot is %s, plan %+v", files[0], c.minutes, slot.State, imp.Plan)
		}
	}
}

// The same by hand, also when another movie's file in the folder came first.
func TestNoteSplitOfAMovieNamedSample(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"Heat.1995.cd1.avi", "Heat.1995.cd2.avi", "Free.Sample.2010.cd1.avi", "Free.Sample.2010.cd2.avi"} {
		write(t, dir+"/"+n, 10)
	}
	near := map[string][]partFile{}
	for _, c := range []struct{ file, title string }{{"Heat.1995.cd1.avi", "Heat"}, {"Free.Sample.2010.cd1.avi", "Free Sample"}} {
		f := ByHandFile{Path: dir + "/" + c.file}
		noteSplit(&f, &byHandTitle{t: mediafiles.Title{Kind: "movie", Name: c.title}, names: []string{c.title}, near: near})
		if !strings.Contains(f.Note, "in 2 files") {
			t.Errorf("%s: note %q", c.file, f.Note)
		}
	}
}

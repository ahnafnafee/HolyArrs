package downloads

import (
	"context"
	"slices"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// A pack whose last file is a finale split in two (E04E05) while the show
// keeps it as one episode (E04): the file still counts as episode 4, so the
// window can fetch it (#1616).
func TestPackWindowTakesFinaleFileOnePastTheSeason(t *testing.T) {
	w, m, slots := packWindowWorld(t, true)
	files := packFiles()
	files[3]["name"] = "Lab.Show.S01.1080p/Lab.Show.S01E04E05.1080p.WEB.H264-GRP.mkv"
	w.fake.files[hash] = files
	id, err := m.Grab(context.Background(), w.slotID, w.relID, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	d := w.download(t, id)
	if len(d.PackFiles) != 4 {
		t.Fatalf("pack files %+v, want 4", d.PackFiles)
	}
	last := d.PackFiles[3]
	if last.I != 3 || !slices.Equal(last.Eps, []int{4}) || !slices.Equal(last.Slots, slots[3:4]) {
		t.Fatalf("finale file %+v", last)
	}
}

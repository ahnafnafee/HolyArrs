package importer

import (
	"context"
	"path/filepath"
	"testing"
)

// Import by hand guesses the episode of a finale split in two (E04E05) when
// the show keeps it as one episode (#1616).
func TestByHandGuessesFinaleFileOnePastTheSeason(t *testing.T) {
	w := showSetup(t, nil)
	loose := t.TempDir()
	write(t, filepath.Join(loose, "Copper.Valley.S01E04E05.1080p.WEB.H264-HOLYARRS.mkv"), 2048)
	im := &Importer{Store: w.s, SavePath: loose}
	sc, err := im.ScanByHand(context.Background(), loose)
	if err != nil || len(sc.Files) != 1 {
		t.Fatalf("scan %+v %v", sc, err)
	}
	g := sc.Files[0].Guess
	if g.Season == nil || *g.Season != 1 || g.Episode == nil || *g.Episode != 4 || g.SlotID != w.slots[4] {
		t.Fatalf("guess %+v", g)
	}
}

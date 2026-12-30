package importer

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Review offers the movie itself when its own name has the word "sample", not
// the other video beside it.
func TestReviewFileOfAMovieNamedSample(t *testing.T) {
	w := setup(t)
	ctx := context.Background()
	setAliases(t, w, `["Free Sample"]`)
	im := &Importer{Store: w.s}
	dir := "Free.Sample.2012.1080p.BluRay.x264-GRP/"
	setFilesSeen(t, w, dir+"Free.Sample.2012.1080p.BluRay.x264-GRP.mkv", dir+"free.sample.2012.1080p-sample.mkv")
	if f := im.ReviewFile(ctx, w.dlID); filepath.Base(f) != "Free.Sample.2012.1080p.BluRay.x264-GRP.mkv" {
		t.Fatalf("review file %q", f)
	}
	setFilesSeen(t, w, dir+"Free.Sample.2012.1080p.BluRay.x264-GRP.mkv", dir+"interview.mkv")
	if f := im.ReviewFile(ctx, w.dlID); f != "" {
		t.Fatalf("the interview was offered as the movie: %q", f)
	}
}

// A Usenet post with a scrambled file name takes the episode from the release
// name, and with it the word "sample" of the episode's own name.
func TestPlanScrambledEpisodeNamedSample(t *testing.T) {
	for release, want := range map[string]string{
		"Copper.Valley.S01E02.The.Free.Sample.1080p.WEB-DL.H264-GRP":        "hardlink",
		"Copper.Valley.S01E02.The.Free.Sample":                              "hardlink",
		"Copper.Valley.S01E02.The.Free.Sample.SAMPLE.1080p.WEB-DL.H264-GRP": "refuse",
		"Copper.Valley.S01E02.SAMPLE.1080p.WEB-DL.H264-GRP":                 "refuse",
	} {
		tg := ShowTarget{LibraryPath: t.TempDir(), FolderName: "Copper Valley", ReleaseName: release, Show: mediafiles.TitleRef{ID: 1, Name: "Copper Valley"},
			Episodes: []Episode{{Ref: mediafiles.EpisodeRef{ItemID: 2, Season: 1, Episode: 2, Name: "The Free Sample"}, Name: "The Free Sample", SlotID: 2, Wanted: true}}}
		s := PlanEpisodes([]Candidate{{Path: filepath.Join(t.TempDir(), "a8f3c1d29b.mkv"), Size: 2 << 30}}, tg)
		if s[0].Method != want {
			t.Errorf("%s: %s %v, want %s", release, s[0].Method, s[0].Why, want)
		}
	}
}

// Import files by hand notes the clip, not the movie or the episode.
func TestScanByHandNotesOnlyTheClip(t *testing.T) {
	w := setup(t)
	setAliases(t, w, `["Free Sample"]`)
	const pack = "Free.Sample.2024.1080p.WEB-GRP"
	setFilesSeen(t, w, pack+"/Free.Sample.2024.1080p.WEB.mkv", pack+"/Free.Sample.2024.1080p.WEB-sample.mkv")
	sc, err := (&Importer{Store: w.s, SavePath: w.dl}).ScanByHand(context.Background(), filepath.Join(w.dl, pack))
	if err != nil || len(sc.Files) != 2 {
		t.Fatalf("%+v %v", sc, err)
	}
	for _, f := range sc.Files {
		if clip := strings.Contains(f.Path, "-sample"); (f.Note == "a sample, not the full video") != clip || !clip && f.Guess.TitleID == 0 {
			t.Errorf("%s: note %q, guess %+v", filepath.Base(f.Path), f.Note, f.Guess)
		}
	}
}

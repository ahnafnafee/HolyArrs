package importer

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A movie whose own name has the word "sample" is not a sample clip; a clip
// of that movie still is.
func TestPlanMovieNamedSample(t *testing.T) {
	tg := Target{LibraryPath: t.TempDir(), FolderName: "Free Sample (2012)", TitleID: 1, TitleName: "Free Sample", Aliases: []string{"The Sample Truck"}, Year: 2012, SlotIDs: []int64{1}}
	for name, want := range map[string]string{
		"Free.Sample.2012.1080p.BluRay.x264-GRP.mkv":        "hardlink",
		"Free Sample (2012).mkv":                            "hardlink",
		"The.Sample.Truck.2012.1080p.WEB-DL.mkv":            "hardlink",
		"free.sample.2012.1080p.bluray.x264-grp-sample.mkv": "refuse",
		"sample-free.sample.2012.1080p.mkv":                 "refuse",
		"Free.Sample.2012.SAMPLE.1080p.BluRay.x264-GRP.mkv": "refuse",
		"Sample/Free.Sample.2012.1080p.BluRay.x264-GRP.mkv": "refuse",
		"Sample.2012.1080p.BluRay.x264-GRP.mkv":             "refuse",
	} {
		steps := Plan([]Candidate{{Path: filepath.Join(t.TempDir(), filepath.FromSlash(name)), Size: 2 << 30}}, tg)
		if steps[0].Method != want {
			t.Errorf("%s: %s %v, want %s", name, steps[0].Method, steps[0].Why, want)
		}
	}
}

// A name of the one word "Sample" counts only in front of a year or an episode
// number; anywhere else it reads the same as the mark.
func TestOneWordNameKeepsTheSampleMark(t *testing.T) {
	tg := Target{LibraryPath: t.TempDir(), FolderName: "Sample (2019)", TitleID: 1, TitleName: "Sample", Year: 2019, SlotIDs: []int64{1}}
	for name, want := range map[string]string{
		"Sample.2019.1080p.WEB-DL.x264-GRP.mkv":        "hardlink",
		"Sample (2019).mkv":                            "hardlink",
		"sample.2019.1080p.web-dl.x264-grp-sample.mkv": "refuse",
		"sample.mkv":             "refuse",
		"grp-sample.mkv":         "refuse",
		"Sample/Sample.2019.mkv": "refuse",
	} {
		if s := Plan([]Candidate{{Path: filepath.Join(t.TempDir(), filepath.FromSlash(name)), Size: 2 << 30}}, tg); s[0].Method != want {
			t.Errorf("%s: %s %v, want %s", name, s[0].Method, s[0].Why, want)
		}
	}
	show := ShowTarget{LibraryPath: t.TempDir(), FolderName: "Sample", Show: mediafiles.TitleRef{ID: 1, Name: "Sample"},
		Episodes: []Episode{{Ref: mediafiles.EpisodeRef{ItemID: 2, Season: 1, Episode: 2}, SlotID: 2, Wanted: true}}}
	if s := PlanEpisodes([]Candidate{{Path: filepath.Join(t.TempDir(), "Sample.S01E02.1080p.WEB-DL.mkv"), Size: 2 << 30}}, show); s[0].Method != "hardlink" {
		t.Errorf("a show named Sample: %s %v", s[0].Method, s[0].Why)
	}
}

func TestPlanEpisodesNamedSample(t *testing.T) {
	ep := func(id int64, n int, name string) Episode {
		return Episode{Ref: mediafiles.EpisodeRef{ItemID: id, Season: 1, Episode: n, Name: name}, Name: name, SlotID: id, Wanted: true}
	}
	for _, c := range []struct{ show, name, want string }{
		{"Copper Valley", "Copper.Valley.S01E02.The.Free.Sample.1080p.WEB-DL.mkv", "hardlink"},
		{"Copper Valley", "Copper.Valley.S01E02.The.Free.Sample.1080p.WEB-DL-sample.mkv", "refuse"},
		{"Copper Valley", "Copper.Valley.S01E01.Sample.1080p.WEB-DL.mkv", "refuse"},
		{"The Sample", "The.Sample.S01E01.1080p.WEB-DL.mkv", "hardlink"},
		{"The Sample", "The.Sample.S01E01.1080p.WEB-DL-sample.mkv", "refuse"},
		{"The Sample", "The.Sample.S01E02.The.Free.Sample.1080p.WEB-DL.mkv", "hardlink"},
		{"The Sample", "The.Sample.S01E02.The.Free.Sample.1080p.WEB-DL-sample.mkv", "refuse"},
	} {
		tg := ShowTarget{LibraryPath: t.TempDir(), FolderName: c.show, Show: mediafiles.TitleRef{ID: 1, Name: c.show},
			Episodes: []Episode{ep(1, 1, "Pilot"), ep(2, 2, "The Free Sample")}}
		s := PlanEpisodes([]Candidate{{Path: filepath.Join(t.TempDir(), c.name), Size: 2 << 30}}, tg)
		if s[0].Method != c.want {
			t.Errorf("%s: %s %v, want %s", c.name, s[0].Method, s[0].Why, c.want)
		}
	}
}

// The full video counts and its clip does not, so the download still holds one video.
func TestVideoFilesCountsAMovieNamedSample(t *testing.T) {
	cands := []Candidate{{Path: "Free.Sample.2012.1080p.mkv", Size: 2 << 30}, {Path: "free.sample.2012.1080p-sample.mkv", Size: 20 << 20}}
	if n := videoFiles(cands, "Free Sample"); n != 1 {
		t.Errorf("with the name: %d, want 1", n)
	}
	if n := videoFiles(cands); n != 0 {
		t.Errorf("without a name: %d, want 0", n)
	}
}

// The planned video is a real one whatever its name, so a subtitle that
// names no video still goes with it.
func TestSidesOfAMovieNamedSample(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"Free.Sample.2012.1080p.mkv", "free.sample.2012.1080p-sample.mkv", "2_English.srt"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	st := mediafiles.PlanStep{SourceFile: filepath.Join(dir, "Free.Sample.2012.1080p.mkv"), TargetPath: filepath.Join(t.TempDir(), "Free Sample (2012).mkv")}
	if got := sidesOf(dir, st, []mediafiles.PlanStep{st}, false, []string{"srt"}, nil); len(got) != 1 {
		t.Fatalf("side files %+v, want the subtitle", got)
	}
}

// Names are compared the way releases write them.
func TestSampleInNameSpelling(t *testing.T) {
	for _, c := range []struct {
		name, file  string
		named, more bool
	}{
		{"Grandma's Sample", "Grandmas.Sample.2012.1080p.mkv", true, false},
		{"Salt & Sample", "Salt.and.Sample.2012.mkv", true, false},
		{"\u00c9chantillon Sample", "Echantillon.Sample.2012.mkv", true, false},
		{"Free Sample", "free.sample.2012-sample.mkv", true, true},
		{"Free Sample", "Free.Sampler.2012.mkv", false, false},
		{"Sample (1)", "show.s01e01.sample.1.mkv", false, true},
		{"Heat", "heat.1995.sample.mkv", false, true},
	} {
		if named, more := sampleInName(c.file, []string{c.name}); named != c.named || more != c.more {
			t.Errorf("%s in %s: %v %v, want %v %v", c.name, c.file, named, more, c.named, c.more)
		}
	}
}

// Two episodes of a show named so are two real videos: a subtitle that names
// neither goes to neither.
func TestSidesOfTwoEpisodesNamedSample(t *testing.T) {
	dir := t.TempDir()
	var plan []mediafiles.PlanStep
	for _, f := range []string{"The.Sample.S01E01.mkv", "The.Sample.S01E02.mkv", "English.srt"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if filepath.Ext(f) == ".mkv" {
			plan = append(plan, mediafiles.PlanStep{SourceFile: filepath.Join(dir, f), TargetPath: filepath.Join(t.TempDir(), f)})
		}
	}
	for _, st := range plan {
		if got := sidesOf(dir, st, plan, true, []string{"srt"}, nil); len(got) != 0 {
			t.Errorf("%s takes %+v", filepath.Base(st.SourceFile), got)
		}
	}
	// The same when the download was not meant to fill the first one.
	plan[0].Method, plan[0].TargetPath = "skip", ""
	if got := sidesOf(dir, plan[1], plan, true, []string{"srt"}, nil); len(got) != 0 {
		t.Errorf("beside a skipped episode: %+v", got)
	}
	// And when it was refused for another reason than being a sample.
	plan[0].Method, plan[0].Why = "refuse", []string{"the copy in the Library is protected"}
	if got := sidesOf(dir, plan[1], plan, true, []string{"srt"}, nil); len(got) != 0 {
		t.Errorf("beside a refused episode: %+v", got)
	}
	plan[0].Why = []string{"a sample, not the full video"}
	if got := sidesOf(dir, plan[1], plan, true, []string{"srt"}, nil); len(got) != 1 {
		t.Errorf("beside a sample: %+v, want the subtitle", got)
	}
}

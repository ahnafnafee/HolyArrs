package importer

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// An import whose release name has no channel count reads them from the file,
// as Rename files does later, so a mono release is named [AAC 1.0] at once
// (#1455). A pattern that names no media word never reads the file.
func TestImportNamesMediaFromTheFile(t *testing.T) {
	ns := mediafiles.NamingDefaults()
	ns.FilePattern = "{Movie CleanTitle} {(Release Year)} - {[Quality Full]}{[Mediainfo AudioCodec}{ Mediainfo AudioChannels]}{[Mediainfo VideoCodec]}{-Release Group}"
	src := mkvFile(t, "Old.Film.1950.1080p.BluRay.AAC.x264-GROUP.mkv", "eng") // one track, no channel count: Matroska's mono default
	tg := Target{TitleName: "Old Film", Year: 1950, Naming: &ns}
	got := tg.fileName(releasename.Parse(filepath.Base(src), releasename.Hints{}), src)
	if want := "Old Film (1950) - [Bluray-1080p][AAC 1.0][x264]-GROUP.mkv"; got != want {
		t.Fatalf("movie:\n got  %q\n want %q", got, want)
	}

	// A release name that says another codec and other channels is still read,
	// and both come from the file.
	dd := mkvFile(t, "Old.Film.1950.1080p.WEB-DL.DD.5.1.H.264-GROUP.mkv", "eng")
	if got := tg.fileName(releasename.Parse(filepath.Base(dd), releasename.Hints{}), dd); !strings.Contains(got, "[AAC 1.0]") {
		t.Fatalf("mislabelled: %q", got)
	}

	sh := ns.For(mediafiles.PartShows)
	sh.EpisodePattern = "{Series Title} - {season:00}x{episode:00} {[Mediainfo AudioCodec}{ Mediainfo AudioChannels]}"
	ep := mkvFile(t, "Show.S01E02.1080p.WEB.AAC.x264-GRP.mkv", "eng")
	st := ShowTarget{Show: mediafiles.TitleRef{Name: "Show"}, Naming: &sh}
	eps := []Episode{{Ref: mediafiles.EpisodeRef{Season: 1, Episode: 2}}}
	if got := st.episodePath(releasename.Parse(filepath.Base(ep), releasename.Hints{Show: true}), ep, eps); !strings.Contains(got, "[AAC 1.0]") {
		t.Fatalf("episode: %q", got)
	}

	for _, p := range []string{mediafiles.DefaultFilePattern, mediafiles.DefaultEpisodePattern} {
		if (mediafiles.NameFacts{}).NeedsMedia(p) {
			t.Fatalf("the default pattern %q reads the file", p)
		}
	}
}

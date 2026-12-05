package importer

import (
	"path/filepath"
	"testing"
)

// #1175: a grabbed movie whose file keeps the grab's name still imports when
// the year is a little off, a subtitle follows the name, or the year comes
// after the language word; a file naming another movie never does.
func TestPlanGrabbedMovieSameNameAsGrab(t *testing.T) {
	dir := t.TempDir()
	const tail = ".German.DL.1080p.BluRay.x264-GRP"
	cases := []struct {
		name, title string
		aliases     []string
		year        int
		rel         string
		want        bool
	}{
		{"year after language word", "Buck - Der wahre Pferdeflüsterer", nil, 2011, "Buck.Der.wahre.Pferdefluesterer.German.2011.DL.1080p.BluRay.x264-GRP", true},
		{"umlaut alias", "Buck", []string{"Buck - Der wahre Pferdeflüsterer"}, 2011, "Buck.Der.wahre.Pferdefluesterer.German.2011.DL.1080p.BluRay.x264-GRP", true},
		{"german subtitle", "I Spit on Your Grave 3", nil, 2015, "I.Spit.on.Your.Grave.3.Mein.ist.die.Rache.2015" + tail, true},
		{"year two off", "Daddy's Little Girl", nil, 2014, "Daddys.Little.Girl.2012.1080p.WEB.H264-GRP", true},
		{"year three off", "Daddy's Little Girl", nil, 2015, "Daddys.Little.Girl.2012.1080p.WEB.H264-GRP", false},
		{"one-word name takes no subtitle", "Dune", nil, 1984, "Dune.Part.Two.2024.1080p.WEB.H264-GRP", false},
		{"sequel is no subtitle", "I Spit on Your Grave", nil, 2011, "I.Spit.on.Your.Grave.2.2013" + tail, false},
		{"german dl before year", "Buck - Der wahre Pferdeflüsterer", nil, 2011, "Buck.Der.wahre.Pferdefluesterer.German.DL.2011.1080p.BluRay.x264-GRP", true},
		{"another movie", "Arrival", nil, 2016, "Daddys.Little.Girl.2012.1080p.WEB.H264-GRP", false},
	}
	for _, c := range cases {
		tg := Target{LibraryPath: t.TempDir(), FolderName: FolderName(c.title, c.year), TitleID: 1, TitleName: c.title, Aliases: c.aliases, Year: c.year, SlotIDs: []int64{7}, ReleaseName: c.rel}
		s := Plan([]Candidate{{Path: filepath.Join(dir, c.rel+".mkv"), Size: 1000}}, tg)[0]
		if got := s.Method == "hardlink"; got != c.want {
			t.Errorf("%s: %s %v", c.name, s.Method, s.Why)
		}
		tg.ReleaseName = ""
		if s := Plan([]Candidate{{Path: filepath.Join(dir, c.rel+".mkv"), Size: 1000}}, tg)[0]; s.Method == "hardlink" && c.name != "year after language word" && c.name != "umlaut alias" && c.name != "german dl before year" {
			t.Errorf("%s without a grab: %v", c.name, s.Why)
		}
	}
}

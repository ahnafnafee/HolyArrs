package model

import "testing"

// A Downloader's folder as HolyArrs sees it, for Linux and Windows
// Downloaders, with HolyArrs on Linux (Docker) or on Windows.
func TestMapPath(t *testing.T) {
	for _, c := range []struct {
		name, p string
		maps    []PathMap
		want    string
		ok      bool
	}{
		{"linux to linux", "/data/downloads/holyarrs", []PathMap{{Theirs: "/data/downloads", Ours: "/srv/dl"}}, "/srv/dl/holyarrs", true},
		{"the folder itself", "/data/downloads", []PathMap{{Theirs: "/data/downloads/", Ours: "/srv/dl/"}}, "/srv/dl", true},
		{"whole parts only", "/data/downloads2/x", []PathMap{{Theirs: "/data/downloads", Ours: "/srv/dl"}}, "/data/downloads2/x", true},
		{"linux is case sensitive", "/Data/Downloads/x", []PathMap{{Theirs: "/data/downloads", Ours: "/srv/dl"}}, "/Data/Downloads/x", true},
		{"windows downloader, holyarrs in docker", `D:\Downloads\holyarrs\Dune`, []PathMap{{Theirs: `D:\Downloads`, Ours: "/downloads"}}, "/downloads/holyarrs/Dune", true},
		{"windows any case", `d:\downloads\holyarrs`, []PathMap{{Theirs: `D:\Downloads`, Ours: "/downloads"}}, "/downloads/holyarrs", true},
		{"windows forward slashes", "D:/Downloads/holyarrs", []PathMap{{Theirs: `D:\Downloads`, Ours: "/downloads"}}, "/downloads/holyarrs", true},
		{"windows to windows", `D:\Downloads\holyarrs`, []PathMap{{Theirs: `D:\Downloads`, Ours: `E:\Media\dl`}}, `E:\Media\dl\holyarrs`, true},
		{"spaces around the pair", "/data/downloads/x", []PathMap{{Theirs: " /data/downloads ", Ours: " /srv/dl "}}, "/srv/dl/x", true},
		{"no mapping", "/data/downloads/x", nil, "/data/downloads/x", true},
		{"dot dot refused", "/data/downloads/../../etc", []PathMap{{Theirs: "/data/downloads", Ours: "/srv/dl"}}, "/data/downloads/../../etc", false},
		{"windows dot dot refused", `D:\Downloads\..\Windows`, []PathMap{{Theirs: `D:\Downloads`, Ours: "/downloads"}}, `D:\Downloads\..\Windows`, false},
		{"dots in a name are fine", "/data/downloads/Dune..2024", []PathMap{{Theirs: "/data/downloads", Ours: "/srv/dl"}}, "/srv/dl/Dune..2024", true},
	} {
		got, ok := MapPath(c.p, c.maps)
		if got != c.want || ok != c.ok {
			t.Errorf("%s: %q %v, want %q %v", c.name, got, ok, c.want, c.ok)
		}
	}
}

// A network share pair matches whichever way the share is written.
func TestMapPathNetworkShare(t *testing.T) {
	got := `\\192.168.1.50\downloads\series\Show.S01E01\a.mkv`
	for _, theirs := range []string{`//192.168.1.50/downloads/`, `\\192.168.1.50\downloads\`, `\\192.168.1.50\Downloads`} {
		out, ok := MapPath(got, []PathMap{{Theirs: theirs, Ours: "/downloads/"}})
		if !ok || out != "/downloads/series/Show.S01E01/a.mkv" {
			t.Errorf("%s: got %q, %v", theirs, out, ok)
		}
	}
	// Another share never matches.
	if out, _ := MapPath(`\\192.168.1.51\downloads\a.mkv`, []PathMap{{Theirs: `//192.168.1.50/downloads`, Ours: "/downloads"}}); out != `\\192.168.1.51\downloads\a.mkv` {
		t.Errorf("other share mapped to %q", out)
	}
}

package model

import "testing"

func TestSameOrUnder(t *testing.T) {
	for _, c := range []struct {
		p, folder string
		want      bool
	}{
		{`C:\dl\Show`, `c:\DL\show\`, true},
		{`C:/dl/Show/ep.mkv`, `C:\dl\Show`, true},
		{`\\nas\dl\Show`, `//nas/dl/Show/`, true},
		{`C:\dl\Showtime`, `C:\dl\Show`, false},
		{"/dl/Show/", "/dl/Show", true},
		{"/dl/show", "/dl/Show", false},
		{"/dl/Show/a.mkv", "/dl/Show", true},
		{"/dl/Showtime", "/dl/Show", false},
		{"", "/dl", false},
	} {
		if got := SameOrUnder(c.p, c.folder); got != c.want {
			t.Errorf("SameOrUnder(%q, %q) = %v", c.p, c.folder, got)
		}
	}
}

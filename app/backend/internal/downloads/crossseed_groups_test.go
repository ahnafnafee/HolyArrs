package downloads

import "testing"

func TestMarkGroups(t *testing.T) {
	jobs := map[string]Job{
		"a": {ContentPath: `C:\dl\Dune\`},
		"b": {ContentPath: `c:/DL/dune`},
		"c": {ContentPath: "/x/Dune", Size: 10, Files: []File{{Name: "Dune/dune.mkv", Size: 10}, {Name: "Dune/a.nfo", Size: 1}}},
		"d": {ContentPath: "/y/Dune.Other", Size: 10, Files: []File{{Name: "Dune.Other/dune.mkv", Size: 10}, {Name: "Dune.Other/Sample/sample.mkv", Size: 2}}},
		"e": {ContentPath: "/z/Dune", Size: 10},
		"f": {ContentPath: "/q/Show"},
		"g": {ContentPath: "/q/show"},
	}
	rows := []*DownloadRow{}
	for _, h := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		rows = append(rows, &DownloadRow{Protocol: "torrent", DownloaderID: 1, Hash: h})
	}
	// Another Downloader with the same path stays apart; Usenet never joins.
	rows = append(rows, &DownloadRow{Protocol: "torrent", DownloaderID: 2, Hash: "a"}, &DownloadRow{Protocol: "usenet", DownloaderID: 1, Hash: "b"})
	markGroups(rows, func(id int64, h string) (Job, bool) {
		if id == 2 {
			return Job{ContentPath: "/other"}, true
		}
		j, ok := jobs[h]
		return j, ok
	})
	g := func(i int) string { return rows[i].Group }
	if g(0) == "" || g(0) != g(1) {
		t.Errorf("same windows path: %q %q", g(0), g(1))
	}
	if g(2) == "" || g(2) != g(3) {
		t.Errorf("same files: %q %q", g(2), g(3))
	}
	if g(4) != "" || g(5) != "" || g(6) != "" || g(7) != "" || g(8) != "" {
		t.Errorf("joined on name, size or linux case: %q %q %q %q %q", g(4), g(5), g(6), g(7), g(8))
	}
}

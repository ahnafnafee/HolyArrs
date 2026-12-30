package music

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

func TestSongAlbumEditionSubtitle(t *testing.T) {
	by := map[string]string{
		metadata.SongKey("The Great Divide"): "great-divide",
		metadata.SongKey("Born To Die"):      "born",
	}
	cases := []struct {
		album string
		want  string
		ok    bool
	}{
		{"The Great Divide", "great-divide", true},
		{"The Great Divide: The Last of the Bugs", "great-divide", true},
		{"The Great Divide : The Last of the Bugs", "great-divide", true},
		{"Born To Die – Paradise Edition", "born", true},
		{"Born To Die (Deluxe)", "born", true},
		{"Something Else: The Great Divide", "", false},
		{": The Great Divide", "", false},
		{"", "", false},
	}
	for _, c := range cases {
		got, ok := songAlbum(by, c.album)
		if got != c.want || ok != c.ok {
			t.Errorf("songAlbum(%q) = %q, %v; want %q, %v", c.album, got, ok, c.want, c.ok)
		}
	}
}

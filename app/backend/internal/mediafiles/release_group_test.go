package mediafiles

import "testing"

// #3290: the rest of an ID tag stored as the group gives way to the group of
// the release name; any other stored group stays.
func TestReleaseGroupOfAnIDTag(t *testing.T) {
	for _, c := range []struct{ stored, name, want string }{
		{"78}", "M (2010) [Bluray-1080p]-GRP {tmdb-78}", "GRP"},
		{"tmdbid-78", "M (2010) 1080p [tmdbid-78]", ""},
		{"tt0083658", "M (2010) [Bluray-1080p]-GRP {imdb-tt0083658}", "GRP"},
		{"NTb", "M (2010) [Bluray-1080p]-GRP {tmdb-78}", "NTb"},
		{"", "M (2010) [Bluray-1080p]-GRP", ""},
		{"Man", "Spider-Man 1080p BluRay", ""},
		{"Man", "Spider-Man", ""},
		{"Man", "Spider-Man 1080p BluRay-GRP", "GRP"},
		{"Man", "Some.Movie.2010.1080p.WEB.h264-Man", "Man"},
		{"GRP", "Spider-Man 1080p BluRay", "GRP"}, // an old app knew it
		{"GRP", "Heat [Bluray-1080p]-GRP", "GRP"},
		{"GRP", "Naruto - 123-GRP", "GRP"},
	} {
		f := File{Group: &c.stored, ReleaseName: &c.name}
		if got := f.ReleaseGroup(); got != c.want {
			t.Errorf("%q from %s: %q, want %q", c.stored, c.name, got, c.want)
		}
	}
	bad := "78}"
	if got := (File{Group: &bad}).ReleaseGroup() + (File{}).ReleaseGroup(); got != "" {
		t.Errorf("no release name: %q", got)
	}
}

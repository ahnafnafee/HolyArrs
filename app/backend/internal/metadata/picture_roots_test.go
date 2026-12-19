package metadata

import "testing"

// The server's own store is /metadata/v1/img/ and nothing older.
func TestOwnPictureRoot(t *testing.T) {
	s := &Service{base: "https://api.holyarrs.com"}
	for u, want := range map[string]bool{
		"https://api.holyarrs.com/v1/img/movie/12/500.webp":              false,
		"https://api.holyarrs.com/metadata/v1/img/movie/12/500.webp?v=3": true,
		"https://api.holyarrs.com/metadata/img/movie/12/500.webp":        false,
		"https://api.holyarrs.com/metadata/v1/img/movie/12/500.webp":     true,
		"https://api.holyarrs.com/metadata/other/movie/12/500.webp":      false,
		"https://elsewhere.example/metadata/img/movie/12/500.webp":       false,
	} {
		if got := s.ownPicture(u) != ""; got != want {
			t.Errorf("ownPicture(%s) = %v, want %v", u, got, want)
		}
	}
}

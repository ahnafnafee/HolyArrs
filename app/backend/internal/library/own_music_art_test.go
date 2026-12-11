package library

import "testing"

func TestOwnMusicArtworkHosts(t *testing.T) {
	own := true
	c := &ArtworkCache{OwnMusic: func() bool { return own }}
	for _, tc := range []struct {
		url  string
		want bool
	}{
		{"https://cdn-images.dzcdn.net/images/artist/cover.jpg", true},
		{"https://coverartarchive.org/release-group/id/front-500", true},
		{"https://archive.org/download/item/cover.jpg", true},
		{"https://ia800.us.archive.org/1/items/item/cover.jpg", true},
		{"https://dn710801.ca.archive.org/0/items/item/cover.jpg", true},
		{"https://dn710801.ca.archive.org.evil.test/0/items/item/cover.jpg", false},
		{"https://ia800.us.archive.org.evil.test/1/items/item/cover.jpg", false},
		{"https://other.archive.org/1/items/item/cover.jpg", false},
		{"https://ia.example.us.archive.org/1/items/item/cover.jpg", false},
		{"https://ia800.us.archive.org:444/1/items/item/cover.jpg", false},
		{"http://ia800.us.archive.org/1/items/item/cover.jpg", false},
		{"https://archive.org/details/item", false},
	} {
		if got := c.allowed(tc.url); got != tc.want {
			t.Errorf("allowed(%q) = %t, want %t", tc.url, got, tc.want)
		}
	}
	own = false
	if c.allowed("https://ia800.us.archive.org/1/items/item/cover.jpg") {
		t.Error("allowed an Archive image with own keys mode inactive")
	}
}

package mediafiles

import "testing"

// #3007: which edition a Library file has.
func TestEditionOf(t *testing.T) {
	info := func(edition, source string) map[string]any {
		return map[string]any{"edition": edition, "edition_source": source}
	}
	for _, c := range []struct {
		path string
		info map[string]any
		want string
	}{
		{"M (2010)/M (2010) {edition-Final Cut}.mkv", nil, "Final Cut"},
		{"M (2010)/M (2010) {edition-Final Cut}.mkv", info("", "unknown"), "Final Cut"},
		{"M (2010)/M (2010) {edition-Final Cut}.mkv", info("Workprint", "confirmed"), "Workprint"},
		{"M (2010)/M (2010) {edition-Final Cut}.mkv", info("", "confirmed"), ""},
		{"M (2010)/M (2010) {edition-A} {edition-B}.mkv", info("", "unknown"), ""},
		{"M (2010)/M (2010).mkv", info("Extended", "name"), "Extended"},
		{"M (2010)/M (2010) {edition-Ultimate Extended Edition}.mkv", info("Extended", "name"), "Ultimate Extended Edition"},
		{"M (2010)/M (2010) {edition-Remastered}.mkv", info("Extended", "name"), "Extended"},
		// A tag HolyArrs wrote is its pattern's, not the edition.
		{"M (2010)/M (2010) {edition-2160p}.mkv", info("", EditionRead), ""},
		{"M (2010)/M (2010) {edition-2160p} [Extended].mkv", info("Extended", "name"), "Extended"},
		{"M (2010)/M (2010) {edition-Extended Bluray-2160p}.mkv", info("Extended", "name"), "Extended"},
		// The tag on the movie folder alone, as Plex allows.
		{"M (2010) {edition-Final Cut}/M (2010).mkv", info("", "unknown"), "Final Cut"},
		{"M (2010) {edition-Final Cut}/M (2010).mkv", info("Extended", "name"), "Extended"},
		{"M (2010) {edition-Final Cut}/M (2010) Extended 1080p.mkv", nil, ""},
		{"M (2010) {edition-Final Cut}/M (2010) {edition-Workprint}.mkv", nil, "Workprint"},
		{"Show (2019) {edition-Remastered}/Show - S01E02.mkv", nil, ""},
		{"Naruto (2002) {edition-Uncut}/Naruto - 012.mkv", nil, ""},
		{"M (2010).mkv", nil, ""}, {"", nil, ""},
	} {
		if got := EditionOf(c.path, c.info); got != c.want {
			t.Errorf("%s %v: %q, want %q", c.path, c.info, got, c.want)
		}
	}
}

// #3007: what keeps another cut away is a known cut anywhere in the name, or
// the exact words a person confirmed, as before.
func TestCopyCut(t *testing.T) {
	for _, c := range []struct{ name, stored, source, want string }{
		{"M (2010) {edition-4K}", "", "unknown", ""},
		{"M (2010) {edition-The Final Cut}", "", "unknown", "Final Cut"},
		{"M (2010) {edition-Ultimate Extended Edition}", "", "unknown", "Extended"},
		{"M (2010) Extended {edition-4K HDR}", "4K HDR", "name", "Extended"},
		{"M (2010) {edition-4K}", "Black and White Remastered", "confirmed", "Black and White Remastered"},
		{"M (2010) 1080p", "Extended", "name", "Extended"},
		{"M (2010) Extended", "", "unknown", ""},
		{"M (2010) {edition-Unrated Extended Cut}", "Extended", "name", "Extended Unrated"},
		{"M (2010) {edition-Remastered Extended Edition}", "Extended", "name", "Extended Remastered"},
		{"M (2010) {edition-Theatrical Remastered}", "", "unknown", ""},
		{"M (2010) {edition-Extended, Remastered}", "", "unknown", "Extended Remastered"},
		{"M (2010) Extended {edition-4K Remastered}", "", "unknown", "Extended"},
		{"M (2010) Extended {edition-Final Cut}", "Extended", "name", "Final Cut"},
	} {
		if got := CopyCut("M (2010)/"+c.name+".mkv", map[string]any{"edition": c.stored, "edition_source": c.source}); got != c.want {
			t.Errorf("%s, stored %q (%s): %q, want %q", c.name, c.stored, c.source, got, c.want)
		}
	}
}

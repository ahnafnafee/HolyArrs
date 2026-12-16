package releasename

import "testing"

// Releases drop the article that starts a subtitle: the library name
// "Mononoke the Movie: The Phantom in the Rain" arrives as "Mononoke the
// Movie Phantom in the Rain". Both have to name the same Title, or the
// release cannot be picked or its file imported.
func TestSubtitleArticleDropped(t *testing.T) {
	lib := "Mononoke the Movie: The Phantom in the Rain"
	for _, rel := range []string{
		"Mononoke.the.Movie.Phantom.in.the.Rain.2024.1080p.Japanese.BluRay.HEVC.x265.5.1-GRP",
		"Mononoke the Movie The Phantom in the Rain 2024 1080p Japanese BluRay HEVC x265 5.1-GRP",
	} {
		want := CleanName(Parse(rel, Hints{}).Title.Value)
		if !SameName(lib, want) {
			t.Errorf("lib %q does not match release name %q (clean %q, forms %q)", lib, rel, want, NameForms(lib))
		}
	}
}

// A different story that keeps the subtitle apart must stay unmatched, and a
// name with no subtitle colon must gain no form.
func TestSubtitleArticleOnlyAfterColon(t *testing.T) {
	lib := "Mononoke the Movie: The Phantom in the Rain"
	for _, other := range []string{
		"Mononoke the Movie",
		"Mononoke the Movie Phantom in the Rain 2",
	} {
		if SameName(lib, CleanName(other)) {
			t.Errorf("lib %q matches the different name %q (forms %q)", lib, other, NameForms(lib))
		}
	}
	if forms := NameForms("The Phantom in the Rain"); len(forms) != 1 {
		t.Errorf("forms of a name with no subtitle colon changed: %q", forms)
	}
}

// The article is matched however the library name spells its case.
func TestSubtitleArticleCase(t *testing.T) {
	for _, lib := range []string{
		"Mononoke the Movie: a Phantom in the Rain",
		"Mononoke the Movie: An Phantom in the Rain",
	} {
		want := CleanName("Mononoke the Movie Phantom in the Rain")
		if !SameName(lib, want) {
			t.Errorf("lib %q does not match %q (forms %q)", lib, want, NameForms(lib))
		}
	}
}

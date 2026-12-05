package library

import "testing"

func TestFolderNameTrailingArticle(t *testing.T) {
	for in, want := range map[string]string{
		"Matrix, The (1999)":        "The Matrix",
		"Matrix, The":               "The Matrix",
		"Beautiful Mind, A (2001)":  "A Beautiful Mind",
		"Beautiful Mind, A":         "A Beautiful Mind",
		"Big Short, The 2015 1080p": "The Big Short",
		"Heat (1995)":               "Heat",
	} {
		if got, _ := FolderName(in); got != want {
			t.Errorf("FolderName(%q) = %q, want %q", in, got, want)
		}
	}
}

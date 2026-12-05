package shows

import "testing"

func TestShowFolderNameTrailingArticle(t *testing.T) {
	for in, want := range map[string]string{
		"Office, The":        "The Office",
		"Office, The (2005)": "The Office",
		"Wire, The":          "The Wire",
		"Breaking Bad":       "Breaking Bad",
	} {
		if got, _ := showFolderName(in); got != want {
			t.Errorf("showFolderName(%q) = %q, want %q", in, got, want)
		}
	}
}

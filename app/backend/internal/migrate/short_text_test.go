package migrate

import (
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// A folder named ":" under the root looks like a drive once its trailing
// slash is gone; it is not one.
func TestMapSideShortPaths(t *testing.T) {
	for in, want := range map[string]string{
		"/:": "/:", "/:/": "/:", `/:\`: "/:", "/": "/", "//": "/",
		`C:\`: `C:\`, "C:/": "C:/", `C:\\`: `C:\`, "C:": "", ":": "", "": "",
	} {
		if got := mapSide(in); got != want {
			t.Errorf("mapSide(%q) = %q, want %q", in, got, want)
		}
	}
}

func FuzzFolderMap(f *testing.F) {
	for _, s := range []string{"/:", "/:/", `C:\`, "/", `\\nas\tv`, "/data/tv/", ""} {
		f.Add(s, s)
	}
	f.Fuzz(func(t *testing.T, remote, local string) {
		m := domain.PathMap{Theirs: mapSide(remote), Ours: mapSide(local)}
		domain.MapPath(remote, []domain.PathMap{m})
		MapPath([]PathRule{{From: m.Theirs, To: m.Ours}}, m.Theirs)
		safeMaps([]domain.PathMap{m}, "/config")
	})
}

// A backup condition may hold a key with no name; it is left out.
func TestSpecItemEmptyKey(t *testing.T) {
	got := specItem(map[string]any{"type": "ReleaseTitleSpecification",
		"body": map[string]any{"": 1, "Name": "x265", "Value": "x265"}})
	if got["name"] != "x265" || got["value.value"] != "x265" || len(got) != 5 {
		t.Fatalf("specItem = %v", got)
	}
}

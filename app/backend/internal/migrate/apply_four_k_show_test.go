package migrate

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// A show in a 1080p and a 4K Sonarr comes over as one title with a 4K
// Version in the 4K app's folder, its episode files linked to that Version.
func TestMoveMergesFourKSonarrCopy(t *testing.T) {
	right := cunk(map[string]string{"tmdb": "211", "tvdb": "414217", "imdb": "tt16867040"})
	aired := time.Date(2022, 9, 1, 0, 0, 0, 0, time.UTC)
	right.Episodes = []metadata.Episode{{Season: 1, Number: 1, AirDate: &aired, AirDay: "2022-09-01"}, {Season: 1, Number: 2, AirDate: &aired, AirDay: "2022-09-01"}}
	l, _ := cunkSetup(t, cunkSonarr, []metadata.Show{right}, cunkFiles...)
	tv4k := filepath.Join(t.TempDir(), "tv4k")
	file := filepath.Join(tv4k, "Cunk on Earth", "Season 01", "Cunk.on.Earth.S01E01.2160p.WEB.mkv")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("the 4K copy, bigger"), 0o644); err != nil {
		t.Fatal(err)
	}
	uhd := &Snapshot{Kind: Sonarr, Via: ViaAPI, Folders: []Folder{{Path: "/tv4k"}},
		QualityProfiles: []Profile{{ID: 2, Name: "Ultra-HD", Cutoff: "Remux-2160p"}},
		Titles: []Title{{SourceID: 1, Kind: "show", Name: "Cunk on Earth", Year: 2022, IDs: cunkSonarr, Path: "/tv4k/Cunk on Earth",
			Monitored: true, ProfileID: 2, Seasons: cunkSeasons}}}
	uhd.finish()
	saved, err := Save(context.Background(), l.st, 1, uhd)
	if err != nil {
		t.Fatal(err)
	}
	l.snaps = append(l.snaps, saved.ID)
	l.rules = append(l.rules, PathRule{From: "/tv4k", To: filepath.ToSlash(tv4k)})

	got := lineOf(t, l.move(t, Choices{}).Report, cunkKey)
	if got.Result != ResAdopted || !strings.Contains(got.Detail, "its 4K copy came over as a 4K Version") || !strings.Contains(got.Detail, "with 1 episode files") {
		t.Fatalf("title line %+v", got)
	}
	if n := l.count(t, "SELECT count(*) FROM titles WHERE kind = 'show' AND state != 'removed'"); n != 1 {
		t.Fatalf("%d shows", n)
	}
	if n := l.count(t, `SELECT count(*) FROM slots s JOIN versions v ON v.id = s.version_id WHERE v.four_k = 1 AND s.file_id IS NOT NULL`); n != 1 {
		t.Fatalf("%d 4K episodes have a file", n)
	}
	if n := l.count(t, showFilled); n != 3 {
		t.Fatalf("%d episode copies have a file", n)
	}
}

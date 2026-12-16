package migrate

import (
	"context"
	"fmt"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// cunkFive is a show TMDB finds only by the old app's TMDB id, whose
// season 1 has five episodes aired a week apart.
func cunkFive() (metadata.Show, []string, []TitleFile) {
	sh := metadata.Show{Source: "tmdb", Name: "Cunk on...", Year: 2022, IDs: map[string]string{"tmdb": "79063"},
		OtherNames: []string{"Cunk on Earth"}, Seasons: []metadata.Season{{Number: 1}}}
	names := []string{"In the Beginnings", "Faith/Off", "Renaissance Woman", "Industrial Revolutions", "A Brave New World"}
	var files []string
	var old []TitleFile
	for i, n := range names {
		aired := time.Date(2022, 9, 20+i, 21, 0, 0, 0, time.UTC)
		day := aired.Format("2006-01-02")
		sh.Episodes = append(sh.Episodes, metadata.Episode{Season: 1, Number: i + 1, Name: n, AirDate: &aired, AirDay: day})
		name := fmt.Sprintf("Cunk on Earth - S01E%02d - x WEBDL-1080p.mkv", i+1)
		files = append(files, "Season 01/"+name)
		old = append(old, TitleFile{Name: name, Quality: "WEBDL-1080p", Episodes: []OldEpisode{{Season: 1, Number: i + 1, AirDate: day, Title: n}}})
	}
	return sh, files, old
}

// The old app's episodes air on the same days under the same names as
// TMDB's: every file is placed at import.
func TestSeasonsDifferPlacedWhenDateAndNameAgree(t *testing.T) {
	sh, files, old := cunkFive()
	// Names agree once case and punctuation are set aside.
	old[1].Episodes[0].Title = "faith off"
	l, _ := cunkSetupOld(t, cunkSonarr, []metadata.Show{sh}, old, files...)
	l.move(t, Choices{})
	if n := l.count(t, showFilled); n != 5 {
		t.Fatalf("%d placed", n)
	}
	if n := l.count(t, `SELECT count(*) FROM files WHERE leftover_reason = 'seasons_differ' AND slot_ids = '[]'`); n != 0 {
		t.Fatalf("%d wait", n)
	}
}

// A file whose old episode has the same day but another name, or the same
// name on another day, keeps waiting; the others are placed.
func TestSeasonsDifferWaitsUnlessBothAgree(t *testing.T) {
	sh, files, old := cunkFive()
	old[3].Episodes[0].Title = "Something Else"
	old[4].Episodes[0].AirDate = "2022-10-30"
	l, _ := cunkSetupOld(t, cunkSonarr, []metadata.Show{sh}, old, files...)
	l.move(t, Choices{})
	if n := l.count(t, showFilled); n != 3 {
		t.Fatalf("%d placed", n)
	}
	if n := l.count(t, `SELECT count(*) FROM files WHERE leftover_reason = 'seasons_differ' AND slot_ids = '[]'`); n != 2 {
		t.Fatalf("%d wait", n)
	}
}

// A show whose seasons match but whose details source numbers episodes
// otherwise than TheTVDB: each file lands on the episode the old app says it
// holds, not on the one its number gives, and one it cannot place waits.
func TestOtherNumberingFollowsOldAppEpisodes(t *testing.T) {
	sh, _, old := cunkFive()
	sh.IDs["tvdb"] = cunkSonarr["tvdb"]
	var files []string
	// The old app numbers the first two the other way round, and the last
	// as an episode TMDB does not list; its names are release names.
	for i, number := range []int{2, 1, 3, 4, 9} {
		old[i].Name = fmt.Sprintf("Cunk on Earth - S01E%02d - x WEBDL-1080p.mkv", number)
		files = append(files, "Season 01/"+old[i].Name)
	}
	old[3].Episodes[0] = OldEpisode{Season: 1, Number: 4, AirDate: "2021-01-01", Title: "Not On TMDB"}
	l, _ := cunkSetupOld(t, cunkSonarr, []metadata.Show{sh}, old, files...)
	l.move(t, Choices{})
	at := func(file, episode int) {
		t.Helper()
		if n := l.count(t, `SELECT count(*) FROM slots s JOIN items i ON i.id = s.item_id JOIN files f ON f.id = s.file_id
			WHERE json_extract(i.numbers, '$.episode') = ? AND f.relative_path LIKE ?`, episode, fmt.Sprintf("%%S01E%02d%%", file)); n != 1 {
			t.Errorf("the file numbered %d is not on episode %d", file, episode)
		}
	}
	at(2, 1)
	at(1, 2)
	at(3, 3)
	at(9, 5)
	if n := l.count(t, `SELECT count(*) FROM files WHERE relative_path LIKE '%S01E04%' AND slot_ids = '[]'`); n != 1 {
		t.Errorf("the file of another episode did not wait")
	}
}

// A file let go for another numbering stays so on later rescans, and
// importing again leaves a file a person unmatched alone.
func TestOtherNumberingSurvivesRescan(t *testing.T) {
	sh, _, old := cunkFive()
	sh.IDs["tvdb"] = cunkSonarr["tvdb"]
	var files []string
	for i, number := range []int{2, 1, 3, 4, 5} {
		old[i].Name = fmt.Sprintf("Cunk on Earth - S01E%02d - x WEBDL-1080p.mkv", number)
		files = append(files, "Season 01/"+old[i].Name)
	}
	old[3].Episodes[0] = OldEpisode{Season: 1, Number: 4, AirDate: "2021-01-01", Title: "Not On TMDB"}
	l, _ := cunkSetupOld(t, cunkSonarr, []metadata.Show{sh}, old, files...)
	l.move(t, Choices{})
	if _, err := l.mv.Library.Rescan(context.Background(), domain.System); err != nil {
		t.Fatal(err)
	}
	if n := l.count(t, `SELECT count(*) FROM files WHERE relative_path LIKE '%S01E04%' AND slot_ids = '[]'`); n != 1 {
		t.Errorf("a rescan linked the file of another episode by its number")
	}
}

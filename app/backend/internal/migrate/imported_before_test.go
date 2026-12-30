package migrate

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// A show imported before, with files an earlier import put on the wrong
// episodes by their numbers, is corrected when the old app's episode list is
// read and imported again: the first half of an episode the old app lists as
// two takes the one episode here, its aliases are written, and the second
// half waits. A second import changes nothing more.
func TestMoveAgainPlacesFilesAndWritesAliases(t *testing.T) {
	day := func(s string) *time.Time {
		d, err := time.Parse("2006-01-02", s)
		if err != nil {
			t.Fatal(err)
		}
		return &d
	}
	sh := cunk(cunkSonarr)
	sh.Episodes = []metadata.Episode{
		{Season: 1, Number: 1, Name: "Pilot", ID: "e1", AirDate: day("2022-01-01"), AirDay: "2022-01-01"},
		{Season: 1, Number: 2, Name: "Goodbye Toby", ID: "e2", AirDate: day("2022-01-08"), AirDay: "2022-01-08"},
		{Season: 1, Number: 3, Name: "Next", ID: "e3", AirDate: day("2022-01-15"), AirDay: "2022-01-15"},
	}
	names := []string{"Cunk S01E01 Pilot.mkv", "Cunk S01E02 Goodbye Toby 1.mkv", "Cunk S01E03 Goodbye Toby 2.mkv", "Cunk S01E04 Next.mkv"}
	var files []string
	for _, n := range names {
		files = append(files, "Season 01/"+n)
	}
	l, _ := cunkSetup(t, cunkSonarr, []metadata.Show{sh}, files...)
	first := lineOf(t, l.move(t, Choices{}).Report, cunkKey)
	if first.Result != ResAdopted {
		t.Fatalf("first %+v", first)
	}
	// By number, the second half sits on "Next" and "Next" has no file.
	onNext := `SELECT count(*) FROM slots s JOIN items i ON i.id = s.item_id JOIN files f ON f.id = s.file_id WHERE json_extract(i.numbers, '$.episode') = 3 AND f.relative_path LIKE '%Goodbye Toby 2%'`
	if l.count(t, onNext) != 1 {
		t.Fatal("adopting no longer puts the second half on the next episode: nothing to correct")
	}

	old := []OldEpisode{
		{Season: 1, Number: 1, AirDate: "2022-01-01", Title: "Pilot"},
		{Season: 1, Number: 2, AirDate: "2022-01-08", Title: "Goodbye, Toby (1)"},
		{Season: 1, Number: 3, AirDate: "2022-01-08", Title: "Goodbye, Toby (2)"},
		{Season: 1, Number: 4, AirDate: "2022-01-15", Title: "Next"},
	}
	var oldFiles []TitleFile
	for i, n := range names {
		oldFiles = append(oldFiles, TitleFile{Name: n, Quality: "WEBDL-1080p", Episodes: old[i : i+1]})
	}
	snap := &Snapshot{Kind: Sonarr, Via: ViaAPI, Folders: []Folder{{Path: "/tv"}},
		Titles: []Title{{SourceID: 1, Kind: "show", Name: "Cunk on Earth", Year: 2022, IDs: cunkSonarr, Path: "/tv/Cunk on Earth", Monitored: true,
			Seasons: cunkSeasons, Numbering: old, Files: oldFiles, Extra: cunkExtra}}}
	snap.finish()
	saved, err := Save(context.Background(), l.st, 1, snap)
	if err != nil {
		t.Fatal(err)
	}
	l.snaps = []int64{saved.ID}

	again := lineOf(t, l.move(t, Choices{}).Report, cunkKey)
	if again.Result != ResAlready || !strings.Contains(again.Detail, "placed by their air day and name") || !strings.Contains(again.Detail, "S01E04 on S01E03") {
		t.Fatalf("again %+v", again)
	}
	linked := func(name string) string {
		var n string
		err := l.st.Read().QueryRow(`SELECT COALESCE((SELECT json_extract(i.numbers, '$.episode') || ' ' || i.name FROM slots s JOIN items i ON i.id = s.item_id WHERE s.file_id = f.id), '') FROM files f WHERE f.relative_path LIKE ?`, "%"+name+"%").Scan(&n)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	for name, want := range map[string]string{"Pilot": "1 Pilot", "Goodbye Toby 1": "2 Goodbye Toby", "Goodbye Toby 2": "", "Next": "3 Next"} {
		if got := linked(name); got != want {
			t.Errorf("%s is on %q, want %q", name, got, want)
		}
	}
	// "Next" is the old app's S01E04; its own S01E03 here stays Next's, so
	// the second half's S01E03 is left out as a name for "Goodbye Toby".
	if n := l.count(t, `SELECT count(*) FROM items WHERE kind = 'episode' AND json_extract(numbers, '$.episode') = 3 AND json_extract(numbers, '$.alias.episode') = 4`); n != 1 {
		t.Errorf("S01E04 is not the alias of Next")
	}
	if n := l.count(t, `SELECT count(*) FROM items WHERE kind = 'episode' AND json_extract(numbers, '$.alias') IS NOT NULL`); n != 1 {
		t.Errorf("%d episodes have aliases, want 1", n)
	}
	if n := l.count(t, `SELECT count(*) FROM files WHERE relative_path LIKE '%Goodbye Toby 2%' AND leftover_reason IS NOT NULL`); n != 1 {
		t.Errorf("the second half does not wait in Leftovers")
	}
	// Once more: nothing is placed or freed, and the alias is still the
	// one alias (the report names the aliases that stand, so it still
	// mentions it; the database must not change).
	third := lineOf(t, l.move(t, Choices{}).Report, cunkKey)
	if strings.Contains(third.Detail, "placed") || strings.Contains(third.Detail, "wait in Leftovers") {
		t.Errorf("third %+v", third)
	}
	if n := l.count(t, `SELECT count(*) FROM items WHERE kind = 'episode' AND json_extract(numbers, '$.alias') IS NOT NULL`); n != 1 {
		t.Errorf("after a third move %d episodes have aliases, want 1", n)
	}
	for name, want := range map[string]string{"Pilot": "1 Pilot", "Goodbye Toby 1": "2 Goodbye Toby", "Goodbye Toby 2": "", "Next": "3 Next"} {
		if got := linked(name); got != want {
			t.Errorf("after a third move %s is on %q, want %q", name, got, want)
		}
	}
}

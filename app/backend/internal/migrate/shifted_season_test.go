package migrate

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
	"github.com/HolyArrs/holyarrs/app/backend/internal/shows"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

// The Office season 4: TheTVDB lists five double episodes as two each, so
// from its second episode on the two sources give one number to two episodes.
type officeEp struct {
	tmdb, tvdb, tvdbLast int
	day, name            string
}

var officeFour = []officeEp{
	{1, 1, 2, "2007-09-27", "Fun Run"}, {2, 3, 4, "2007-10-04", "Dunder Mifflin Infinity"}, {3, 5, 6, "2007-10-11", "Launch Party"},
	{4, 7, 8, "2007-10-18", "Money"}, {5, 9, 9, "2007-10-25", "Local Ad"}, {6, 10, 10, "2007-11-01", "Branch Wars"},
	{7, 11, 11, "2007-11-08", "Survivor Man"}, {8, 12, 12, "2007-11-15", "The Deposition"}, {9, 13, 13, "2008-04-10", "Dinner Party"},
	{10, 14, 14, "2008-04-17", "Chair Model"}, {11, 15, 15, "2008-04-24", "Night Out"}, {12, 16, 16, "2008-05-01", "Did I Stutter?"},
	{13, 17, 17, "2008-05-08", "Job Fair"}, {14, 18, 19, "2008-05-15", "Goodbye, Toby"},
}

var officeIDs = map[string]string{"tmdb": "211", "tvdb": "414217", "imdb": "tt16867040"}

// officeShow is the season as one source lists it.
func officeShow(source string) metadata.Show {
	sh := cunk(officeIDs)
	sh.Source, sh.Seasons = source, []metadata.Season{{Number: 4}}
	add := func(n int, day, name string) {
		sh.Episodes = append(sh.Episodes, metadata.Episode{Season: 4, Number: n, Name: name, ID: fmt.Sprintf("%s%d", source, n), AirDate: tmDay(day), AirDay: day})
	}
	for _, e := range officeFour {
		switch {
		case source == "tmdb":
			add(e.tmdb, e.day, e.name)
		case e.tvdbLast > e.tvdb:
			add(e.tvdb, e.day, e.name+" (1)")
			add(e.tvdbLast, e.day, e.name+" (2)")
		default:
			add(e.tvdb, e.day, e.name)
		}
	}
	return sh
}

// officeLab is a Sonarr holding the season, and these details sources here.
// files are the TheTVDB numbers that have a file.
func officeLab(t *testing.T, off []sources.EpisodeNumber, from []string, files ...int) *moveLab {
	t.Helper()
	num, seas, offs := cunkNumbering, cunkSeasons, cunkEpisodesOff
	t.Cleanup(func() { cunkNumbering, cunkSeasons, cunkEpisodesOff = num, seas, offs })
	cunkNumbering, cunkSeasons, cunkEpisodesOff = nil, []Season{{Number: 4, Monitored: true}}, off
	var have []TitleFile
	var paths []string
	for _, e := range officeShow("tvdb").Episodes {
		o := OldEpisode{Season: 4, Number: e.Number, AirDate: e.AirDay, Title: e.Name}
		cunkNumbering = append(cunkNumbering, o)
		for _, n := range files {
			if n == e.Number {
				name := fmt.Sprintf("Cunk.on.Earth.S04E%02d.1080p.WEB.mkv", n)
				have, paths = append(have, TitleFile{Name: name, Quality: "WEBDL-1080p", Episodes: []OldEpisode{o}}), append(paths, "Season 04/"+name)
			}
		}
	}
	l, _ := cunkSetupOld(t, cunkSonarr, []metadata.Show{officeShow("tmdb")}, have, paths...)
	src := metadata.ShowSources{}
	for _, s := range from {
		src[s] = &manyShows{list: []metadata.Show{officeShow(s)}}
	}
	l.mv.Library.Shows = src
	return l
}

func (l *moveLab) showID(t *testing.T) (id int64, source string) {
	t.Helper()
	if err := l.st.Read().QueryRow("SELECT id, metadata_source FROM titles WHERE kind = 'show'").Scan(&id, &source); err != nil {
		t.Fatal(err)
	}
	return id, source
}

// landsOn is the episode name a release is taken for.
func (l *moveLab) landsOn(t *testing.T, release string) string {
	t.Helper()
	id, _ := l.showID(t)
	eps, err := mediafiles.TitleEpisodes(context.Background(), l.st.Read(), id)
	if err != nil {
		t.Fatal(err)
	}
	var refs []mediafiles.EpisodeRef
	for _, e := range eps {
		refs = append(refs, mediafiles.RefOf(e))
	}
	found, why := mediafiles.MatchEpisodes(releasename.Parse(release, releasename.Hints{Show: true}), "aired", refs)
	if len(found) != 1 {
		return fmt.Sprintf("%d episodes (%s)", len(found), why)
	}
	return found[0].Name
}

// busyShows is a source that is not answering for the first calls.
type busyShows struct {
	*manyShows
	busy int
}

func (b *busyShows) Show(ctx context.Context, id string) (metadata.Show, error) {
	if b.busy != 0 {
		b.busy--
		return metadata.Show{}, metadata.ErrServicePending
	}
	return b.manyShows.Show(ctx, id)
}

// A show with files comes in on TheTVDB when its numbers name other episodes
// on TMDB, and stays on TMDB when they do not, or when TheTVDB's answer is not
// the list Sonarr had.
func TestMoveShowWithFilesPicksTheSourceOfSonarrsNumbers(t *testing.T) {
	const release = "Cunk.on.Earth.S04E12.1080p.WEB-DL-GRP"
	for _, c := range []struct {
		name, source, lands string
		change              func(l *moveLab)
	}{
		{"numbers differ", "tvdb", "The Deposition", nil},
		{"numbers agree", "tmdb", "The Deposition", func(l *moveLab) {
			sh := officeShow("tvdb")
			sh.Source = "tmdb"
			l.mv.Library.Shows["tmdb"] = &manyShows{list: []metadata.Show{sh}}
		}},
		{"names in another language", "tmdb", "Did I Stutter?", func(l *moveLab) {
			sh := officeShow("tvdb")
			for i := range sh.Episodes {
				sh.Episodes[i].Name = fmt.Sprintf("\u8a71 %d", i)
			}
			l.mv.Library.Shows["tvdb"] = &manyShows{list: []metadata.Show{sh}}
		}},
		{"TheTVDB not to be had", "tmdb", "Did I Stutter?", func(l *moveLab) { delete(l.mv.Library.Shows, "tvdb") }},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := officeLab(t, nil, []string{"tmdb", "tvdb"}, 12, 16)
			if c.change != nil {
				c.change(l)
			}
			l.move(t, Choices{})
			if _, src := l.showID(t); src != c.source {
				t.Errorf("the show follows %s, want %s", src, c.source)
			}
			if got := l.landsOn(t, release); got != c.lands {
				t.Errorf("S04E12 is taken for %q, want %q", got, c.lands)
			}
			want := map[string]string{"Cunk.on.Earth.S04E12.1080p.WEB.mkv": "The Deposition", "Cunk.on.Earth.S04E16.1080p.WEB.mkv": "Did I Stutter?"}
			if got := l.held(t); !maps.Equal(got, want) {
				t.Errorf("files on %v, want %v", got, want)
			}
		})
	}
}

// While titles can be tried again later, a busy TheTVDB is waited for a few
// times; then the show comes in on the default source.
func TestSourceWithFilesWaitsForTheTVDB(t *testing.T) {
	l := officeLab(t, nil, []string{"tmdb", "tvdb"}, 12)
	tvdb := &busyShows{&manyShows{list: []metadata.Show{officeShow("tvdb")}}, 0}
	l.mv.Library.Shows["tvdb"] = tvdb
	tp := &TitlePlan{Kind: "show", ID: "tvdb:414217", numbering: cunkNumbering}
	r := &run{m: l.mv, ctx: context.Background(), noWait: true}
	tvdb.busy = 4 // two asks: each lookup asks TheTVDB for the show's ids too
	if src, err := r.sourceWithFiles("tvdb:414217", tp); err == nil {
		t.Fatalf("not waited for: %q", src)
	}
	tvdb.busy = 0
	if src, err := r.sourceWithFiles("tvdb:414217", tp); err != nil || src != "tvdb" {
		t.Fatalf("after the wait: %q %v", src, err)
	}
	tvdb.busy = -1
	for i := 1; i < maxTVDBTries; i++ {
		if _, err := r.sourceWithFiles("tvdb:414217", tp); err == nil {
			t.Fatalf("gave up at try %d", i+1)
		}
	}
	if src, err := r.sourceWithFiles("tvdb:414217", tp); err != nil || src != "" {
		t.Fatalf("still waiting: %q %v", src, err)
	}
	// The waits of the move ended first: only that show gets its last try.
	r.tvdbTries = map[string]int{tp.ID: 1}
	left := r.giveUpTVDB([]later{{it: Item{Title: &TitlePlan{ID: "tvdb:1"}}}, {it: Item{Title: tp}}, {it: Item{}}})
	if len(left) != 1 || left[0].it.Title != tp {
		t.Fatalf("tried again: %+v", left)
	}
	if src, err := r.sourceWithFiles("tvdb:414217", tp); err != nil || src != "" {
		t.Fatalf("not let in at the end: %q %v", src, err)
	}
}

// Episodes switched off in Sonarr are the same episodes here, whatever their
// number: The Deposition (its E12), and both halves of Goodbye, Toby.
func TestMoveSwitchesOffTheSameEpisodes(t *testing.T) {
	off := []sources.EpisodeNumber{{Season: 4, Episode: 12}, {Season: 4, Episode: 18}, {Season: 4, Episode: 19}}
	for from, want := range map[string]string{
		"tmdb": `["The Deposition","Goodbye, Toby"]`,
		"tvdb": `["The Deposition","Goodbye, Toby (1)","Goodbye, Toby (2)"]`,
	} {
		t.Run(from, func(t *testing.T) {
			l := officeLab(t, off, []string{"tmdb", from})
			if from == "tmdb" {
				l = officeLab(t, off, []string{"tmdb"}, 9)
			}
			l.move(t, Choices{})
			if got := l.offNames(t, "i.keep_up_to_date = 0"); got != want {
				t.Errorf("switched off here: %s, want %s", got, want)
			}
		})
	}
}

func (l *moveLab) offNames(t *testing.T, where string) string {
	t.Helper()
	rows, err := l.st.Read().Query(`SELECT i.name FROM items i JOIN slots s ON s.item_id = i.id JOIN versions v ON v.id = s.version_id
		WHERE i.kind = 'episode' AND ` + where + ` GROUP BY i.id ORDER BY json_extract(i.numbers, '$.episode')`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	names := []string{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		names = append(names, n)
	}
	b, _ := json.Marshal(names)
	return string(b)
}

// The same for the 4K copy from a second Sonarr.
func TestFourKSwitchesOffTheSameEpisodes(t *testing.T) {
	l := officeLab(t, nil, []string{"tmdb"}, 9)
	uhd := &Snapshot{Kind: Sonarr, Via: ViaAPI, Folders: []Folder{{Path: "/tv4k"}}, QualityProfiles: []Profile{{ID: 2, Name: "Ultra-HD", Cutoff: "Remux-2160p"}},
		Titles: []Title{{SourceID: 1, Kind: "show", Name: "Cunk on Earth", Year: 2022, IDs: cunkSonarr, Path: "/tv4k/Cunk on Earth", Monitored: true, ProfileID: 2,
			Seasons: cunkSeasons, Numbering: cunkNumbering, EpisodesOff: []sources.EpisodeNumber{{Season: 4, Episode: 12}}}}}
	uhd.finish()
	saved, err := Save(context.Background(), l.st, 1, uhd)
	if err != nil {
		t.Fatal(err)
	}
	l.snaps = append(l.snaps, saved.ID)
	l.rules = append(l.rules, PathRule{From: "/tv4k", To: filepath.ToSlash(t.TempDir())})
	l.move(t, Choices{})
	if got, want := l.offNames(t, "v.four_k = 1 AND s.keep_up_to_date = 0"), `["The Deposition"]`; got != want {
		t.Errorf("switched off in 4K: %s, want %s", got, want)
	}
}

// A show already here keeps each file, and each choice, on its own episode
// when its details source changes, there and back: a double episode here is
// both of its parts there.
func TestSwitchSourceKeepsFilesOnTheirEpisodes(t *testing.T) {
	off := []sources.EpisodeNumber{{Season: 4, Episode: 10}, {Season: 4, Episode: 18}, {Season: 4, Episode: 19}}
	l := officeLab(t, off, []string{"tmdb"}, 7, 12, 16, 18)
	l.move(t, Choices{})
	id, _ := l.showID(t)
	onTMDB := map[string]string{"Cunk.on.Earth.S04E07.1080p.WEB.mkv": "Money", "Cunk.on.Earth.S04E12.1080p.WEB.mkv": "The Deposition",
		"Cunk.on.Earth.S04E16.1080p.WEB.mkv": "Did I Stutter?", "Cunk.on.Earth.S04E18.1080p.WEB.mkv": "Goodbye, Toby"}
	onTVDB := maps.Clone(onTMDB)
	onTVDB["Cunk.on.Earth.S04E07.1080p.WEB.mkv"] = "Money (1) + Money (2)"
	onTVDB["Cunk.on.Earth.S04E18.1080p.WEB.mkv"] = "Goodbye, Toby (1) + Goodbye, Toby (2)"
	l.mv.Library.Shows["tvdb"] = &manyShows{list: []metadata.Show{officeShow("tvdb")}}
	for i, c := range []struct {
		source, off string
		files       map[string]string
		episodes    int
	}{
		{"tmdb", `["Branch Wars","Goodbye, Toby"]`, onTMDB, 14},
		{"tvdb", `["Branch Wars","Goodbye, Toby (1)","Goodbye, Toby (2)"]`, onTVDB, 19},
		{"tmdb", `["Branch Wars","Goodbye, Toby"]`, onTMDB, 14},
		{"tvdb", `["Branch Wars","Goodbye, Toby (1)","Goodbye, Toby (2)"]`, onTVDB, 19},
	} {
		if i > 0 {
			if _, err := shows.New(l.mv.Library).SwitchSource(context.Background(), id, c.source, domain.System); err != nil {
				t.Fatal(err)
			}
		}
		if got := l.held(t); !maps.Equal(got, c.files) {
			t.Errorf("step %d on %s: files on %v, want %v", i, c.source, got, c.files)
		}
		if got := l.offNames(t, "i.keep_up_to_date = 0"); got != c.off {
			t.Errorf("step %d on %s: off %s, want %s", i, c.source, got, c.off)
		}
		if n := l.count(t, "SELECT count(*) FROM items WHERE kind = 'episode'"); n != c.episodes {
			t.Errorf("step %d on %s: %d episodes, want %d", i, c.source, n, c.episodes)
		}
	}
	if n := l.count(t, "SELECT count(*) FROM files WHERE leftover_reason IS NOT NULL"); n != 0 {
		t.Errorf("%d files wait in Leftovers", n)
	}
}

func (l *moveLab) follow(t *testing.T, source string) {
	t.Helper()
	id, _ := l.showID(t)
	if _, err := shows.New(l.mv.Library).SwitchSource(context.Background(), id, source, domain.System); err != nil {
		t.Fatal(err)
	}
}

func (l *moveLab) set(t *testing.T, q string) {
	t.Helper()
	if err := l.st.Write(context.Background(), func(tx *sql.Tx) error { _, err := tx.Exec(q); return err }); err != nil {
		t.Fatal(err)
	}
}

// slotOf is a column of the Slot of the episode of that name.
func (l *moveLab) slotOf(t *testing.T, episode, column string) (v string) {
	t.Helper()
	if err := l.st.Read().QueryRow("SELECT COALESCE(s."+column+", '-') FROM slots s JOIN items i ON i.id = s.item_id WHERE i.name = ?", episode).Scan(&v); err != nil {
		t.Fatal(episode, err)
	}
	return v
}

// Two files with a half each, and a file whose episode the other source does
// not list, are where they were when the show goes back.
func TestSwitchSourceThereAndBackLosesNoFile(t *testing.T) {
	l := officeLab(t, nil, []string{"tmdb", "tvdb"}, 7, 8, 14)
	short := officeShow("tmdb")
	short.Episodes = slices.DeleteFunc(short.Episodes, func(e metadata.Episode) bool { return e.Name == "Chair Model" })
	l.move(t, Choices{})
	l.mv.Library.Shows["tmdb"] = &manyShows{list: []metadata.Show{short}}
	want := l.held(t)
	if len(want) != 3 || want["Cunk.on.Earth.S04E08.1080p.WEB.mkv"] != "Money (2)" {
		t.Fatalf("at first: %v", want)
	}
	l.follow(t, "tmdb")
	if got := l.held(t); got["Cunk.on.Earth.S04E07.1080p.WEB.mkv"] != "Money" || len(got) != 3 {
		t.Errorf("on tmdb: %v", got)
	}
	l.follow(t, "tvdb")
	if got := l.held(t); !maps.Equal(got, want) {
		t.Errorf("back on tvdb: %v, want %v", got, want)
	}
	if n := l.count(t, "SELECT count(*) FROM items WHERE kind = 'episode' AND dropped_at IS NOT NULL"); n != 0 {
		t.Errorf("%d episodes still flagged as gone", n)
	}
}

// A double episode that becomes two: its further part gets the file and the
// Version's choice, not the running download. Two that become one keep a want.
func TestSwitchSourceSlotsOfADoubleEpisode(t *testing.T) {
	l := officeLab(t, nil, []string{"tmdb"}, 7)
	l.move(t, Choices{})
	l.mv.Library.Shows["tvdb"] = &manyShows{list: []metadata.Show{officeShow("tvdb")}}
	l.set(t, "UPDATE slots SET state = 'downloading', keep_up_to_date = 0 WHERE item_id = (SELECT id FROM items WHERE name = 'Money')")
	l.follow(t, "tvdb")
	if a, b := l.slotOf(t, "Money (1)", "state"), l.slotOf(t, "Money (2)", "state"); a != "downloading" || b != "in_library" {
		t.Errorf("states %s and %s", a, b)
	}
	if k := l.slotOf(t, "Money (2)", "keep_up_to_date"); k != "0" {
		t.Errorf("second part's choice %s", k)
	}
	if n := l.count(t, "SELECT count(*) FROM files WHERE relative_path LIKE '%S04E07%' AND json_array_length(slot_ids) = 2"); n != 1 {
		t.Errorf("%d files list both Slots", n)
	}
	l.set(t, "UPDATE slots SET state = 'in_library' WHERE state = 'downloading'")
	l.set(t, "UPDATE slots SET keep_up_to_date = 1 WHERE item_id = (SELECT id FROM items WHERE name = 'Money (2)')")
	l.follow(t, "tmdb")
	if k := l.slotOf(t, "Money", "keep_up_to_date"); k != "1" {
		t.Errorf("choice of the two together %s", k)
	}
	if n := l.count(t, "SELECT count(*) FROM files WHERE relative_path LIKE '%S04E07%' AND json_array_length(slot_ids) = 1"); n != 1 {
		t.Errorf("%d files list one Slot", n)
	}
}

// held is the episode each file is on; several are joined.
func (l *moveLab) held(t *testing.T) map[string]string {
	t.Helper()
	rows, err := l.st.Read().Query(`SELECT f.relative_path, i.name FROM files f JOIN slots s ON s.file_id = f.id JOIN items i ON i.id = s.item_id
		WHERE i.kind = 'episode' ORDER BY json_extract(i.numbers, '$.episode')`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var p, n string
		if err := rows.Scan(&p, &n); err != nil {
			t.Fatal(err)
		}
		if p = filepath.Base(p); out[p] != "" {
			n = out[p] + " + " + n
		}
		out[p] = n
	}
	return out
}

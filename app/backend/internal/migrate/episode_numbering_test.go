package migrate

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// Sonarr's whole episode list is read for its numbers, whether or not an
// episode has a file; one with no air day or number is left out.
func TestReadKeepsEpisodeNumbering(t *testing.T) {
	u, key := sonarrAPIWith(t, false, map[string]any{
		"/api/v3/episodefile": []any{},
		"/api/v3/episode": []any{
			map[string]any{"id": 1, "seasonNumber": 4, "episodeNumber": 14, "title": "Goodbye, Toby (1)", "airDate": "2008-05-08", "monitored": true},
			map[string]any{"id": 2, "seasonNumber": 4, "episodeNumber": 15, "title": "Goodbye, Toby (2)", "airDate": "2008-05-08", "monitored": true},
			map[string]any{"id": 3, "seasonNumber": 4, "episodeNumber": 16, "title": "No Day", "monitored": true},
		},
	})
	bb := findTitle(t, read(t, api(Sonarr, u, key)), "Breaking Bad")
	if len(bb.Numbering) != 2 || bb.Numbering[1] != (OldEpisode{Season: 4, Number: 15, AirDate: "2008-05-08", Title: "Goodbye, Toby (2)"}) {
		t.Fatalf("numbering %+v", bb.Numbering)
	}
}

// A backup's Episodes table gives the same list, by show.
func TestBackupKeepsEpisodeNumbering(t *testing.T) {
	db, err := sql.Open("sqlite", "file:"+t.TempDir()+"/b.db")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"CREATE TABLE Episodes (Id INTEGER, SeriesId INTEGER, SeasonNumber INTEGER, EpisodeNumber INTEGER, EpisodeFileId INTEGER, Monitored INTEGER, AirDate TEXT, Title TEXT)",
		"INSERT INTO Episodes VALUES (1, 4, 8, 21, 0, 1, '2009-09-27', 'Dark Side'), (2, 4, 8, 22, 0, 1, NULL, 'No Day')"} {
		if _, err := db.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	out := &arrRows{sets: map[string][]map[string]any{}}
	arrReader{kind: Sonarr}.fileQualitiesBackup(t.Context(), table{db: db, lim: Limits{MaxRows: 100}, notes: &out.notes}, out)
	db.Close()
	got := numberingByTitle(out.sets["episodenumbers"])
	if len(got) != 1 || len(got[4]) != 1 || got[4][0] != (OldEpisode{Season: 8, Number: 21, AirDate: "2009-09-27", Title: "Dark Side"}) {
		t.Fatalf("numbering %+v", got)
	}
}

// A very long list is dropped, with a note, rather than growing the snapshot.
func TestNumberingKeeperLimits(t *testing.T) {
	long := make([]map[string]any, maxNumberingPerShow+1)
	for i := range long {
		long[i] = map[string]any{"titleid": int64(1), "airdate": "2020-01-01"}
	}
	var k numberingKeeper
	k.add(long)
	k.add([]map[string]any{{"titleid": int64(2), "airdate": "2020-01-01"}})
	if len(k.rows) != 1 || !strings.Contains(k.note(), "1 shows") {
		t.Fatalf("kept %d rows, note %q", len(k.rows), k.note())
	}
}

// An old app lists a double-length episode as two; here it is one. The
// second half comes over as another number of that episode, and the report
// says so.
func tmDay(s string) *time.Time {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return &d
}

func TestMoveGivesEpisodesTheOldAppsNumbers(t *testing.T) {
	sh := cunk(cunkSonarr)
	sh.Episodes = []metadata.Episode{
		{Season: 1, Number: 1, Name: "Pilot", ID: "e1", AirDate: tmDay("2022-01-01"), AirDay: "2022-01-01"},
		{Season: 1, Number: 2, Name: "Goodbye Toby", ID: "e2", AirDate: tmDay("2022-01-08"), AirDay: "2022-01-08"},
	}
	saved := cunkNumbering
	cunkNumbering = []OldEpisode{
		{Season: 1, Number: 1, AirDate: "2022-01-01", Title: "Pilot"},
		{Season: 1, Number: 2, AirDate: "2022-01-08", Title: "Goodbye, Toby (1)"},
		{Season: 1, Number: 3, AirDate: "2022-01-08", Title: "Goodbye, Toby (2)"},
	}
	t.Cleanup(func() { cunkNumbering = saved })
	l, _ := cunkSetup(t, cunkSonarr, []metadata.Show{sh})
	m := l.move(t, Choices{})
	var aliases string
	if err := l.st.Read().QueryRow(`SELECT COALESCE(json_extract(numbers, '$.alias'), '') FROM items WHERE kind = 'episode' AND json_extract(numbers, '$.episode') = 2`).Scan(&aliases); err != nil {
		t.Fatal(err)
	}
	if aliases != `{"season":1,"episode":2,"through":3}` {
		t.Fatalf("aliases %q", aliases)
	}
	if n := l.count(t, `SELECT count(*) FROM items WHERE kind = 'episode' AND json_extract(numbers, '$.alias') IS NOT NULL`); n != 1 {
		t.Fatalf("%d episodes with aliases, want 1", n)
	}
	line := lineOf(t, m.Report, cunkKey)
	if !strings.Contains(line.Detail, "S01E03 on S01E02") {
		t.Fatalf("the report does not say it: %+v", line)
	}
}

// An episode list cut off mid-answer is not kept: it would clear the numbers
// an earlier move gave the episodes it no longer lists.
func TestReadDropsACutOffEpisodeList(t *testing.T) {
	u, key := sonarrAPIWith(t, false, map[string]any{"/api/v3/episodefile": []any{}})
	to, err := url.Parse(u)
	if err != nil {
		t.Fatal(err)
	}
	pass := httputil.NewSingleHostReverseProxy(to)
	cut := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v3/episode" {
			pass.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":1,"seasonNumber":4,"episodeNumber":14,"title":"Goodbye, Toby (1)","airDate":"2008-05-08","monitored":true},{"id":2,`))
	}))
	t.Cleanup(cut.Close)
	if bb := findTitle(t, read(t, api(Sonarr, cut.URL, key)), "Breaking Bad"); len(bb.Numbering) != 0 {
		t.Fatalf("kept half a list: %+v", bb.Numbering)
	}
}

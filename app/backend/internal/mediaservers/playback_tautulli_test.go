package mediaservers

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
)

func TestImportTautulliHistory(t *testing.T) {
	w := newWorld(t)
	movie, _ := watchTitles(t, w)
	var down atomic.Bool
	plex := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if down.Load() && r.URL.Path != "/accounts" {
			http.Error(rw, "busy", http.StatusServiceUnavailable)
			return
		}
		switch r.URL.Path {
		case "/accounts":
			fmt.Fprint(rw, `<MediaContainer><Account id="1" name="Alex"/></MediaContainer>`)
		case "/library/metadata/18":
			fmt.Fprint(rw, `<MediaContainer librarySectionTitle="Films"><Video><Guid id="tmdb://603"/></Video></MediaContainer>`)
		default:
			http.NotFound(rw, r) // an item that has left Plex
		}
	}))
	defer plex.Close()
	tautulli := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/tautulli/api/v2" || q.Get("apikey") != "k" || q.Get("cmd") != "get_history" || q.Get("grouping") != "0" {
			fmt.Fprint(rw, `{"response":{"result":"error","message":"Invalid apikey"}}`)
			return
		}
		fmt.Fprint(rw, `{"response":{"result":"success","data":{"recordsFiltered":5,"data":[
			{"row_id":1,"date":1700000000,"stopped":1700003600,"play_duration":3000,"user_id":999,"user":"alex","friendly_name":"Al","player":"TV",
			 "media_type":"movie","rating_key":18,"grandparent_rating_key":"","title":"The Matrix","transcode_decision":"direct play","live":0},
			{"row_id":2,"started":1700100000,"stopped":1700101800,"duration":1500,"user_id":42,"user":"sam","friendly_name":"Sam",
			 "media_type":"episode","rating_key":"19","grandparent_rating_key":20,"title":"The Signal","grandparent_title":"Deep Space","transcode_decision":"transcode"},
			{"row_id":4,"started":1700400000,"stopped":1700401000,"play_duration":900,"user_id":42,"media_type":"episode","rating_key":18,"grandparent_rating_key":null,"title":"Pilot","grandparent_title":"Old Show"},
			{"row_id":3,"date":1700200000,"stopped":1700200100,"user_id":42,"media_type":"track","rating_key":5,"title":"A song"},
			{"row_id":null,"date":1700300000,"stopped":0,"user_id":42,"media_type":"movie","rating_key":18,"title":"Still playing"}
		]}}}`)
	}))
	defer tautulli.Close()
	ctx := t.Context()
	m, err := Add(ctx, w.s, w.v, Input{Name: "Plex", Kind: "plex", URL: plex.URL, Token: tok}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	l := &Linker{Store: w.s, Vault: w.v}
	if _, err := l.importTautulli(ctx, m, tautulli.URL+"/tautulli/", "wrong", 0); err != errTautulli {
		t.Fatalf("a refused key: %v", err)
	}
	down.Store(true)
	if _, err := l.importTautulli(ctx, m, tautulli.URL+"/tautulli/", "k", 0); err == nil {
		t.Fatal("a silent Plex saved unlinked plays")
	}
	down.Store(false)
	outbound.Reset()
	out, err := l.importTautulli(ctx, m, tautulli.URL+"/tautulli/", "k", 0)
	if err != nil || out != (tautulliResult{Next: 5, Total: 5, Added: 3, Done: true}) {
		t.Fatalf("first import %+v, %v", out, err)
	}
	again, err := l.importTautulli(ctx, m, tautulli.URL+"/tautulli", "k", 0)
	if err != nil || again.Added != 0 {
		t.Fatalf("second import %+v, %v", again, err)
	}
	view := readPlaybackForTest(t, w, m, playbackFilter{}, time.Now())
	if view.Plays != 3 || view.WatchMS != 5_400_000 || view.Viewers != 2 || len(view.History) != 3 {
		t.Fatalf("imported view %+v", view)
	}
	orphan, episode, film := view.History[0], view.History[1], view.History[2]
	// No show key: the library comes from the episode, which must not link the movie it shares ids with.
	if orphan.Library != "Films" || orphan.TitleID != nil {
		t.Fatalf("episode without its show %+v", orphan)
	}
	if film.Account != "1" || film.Person != "Alex" || film.Library != "Films" || film.Method != "direct_play" || film.TitleID == nil || *film.TitleID != movie {
		t.Fatalf("imported movie %+v", film)
	}
	if episode.Title != "Deep Space · The Signal" || episode.Account != "42" || episode.TitleID != nil {
		t.Fatalf("imported episode %+v", episode)
	}
}

func TestImportTautulliKeepsRecordedPlay(t *testing.T) {
	w := newWorld(t)
	ctx := t.Context()
	m, err := Add(ctx, w.s, w.v, Input{Name: "Plex", Kind: "plex", URL: "http://127.0.0.1:32400", Token: tok}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Unix(1700000000, 0)
	own := importedPlay{session: "s1", account: "1", item: "18", title: "The Matrix", method: "direct_play", started: at, stopped: at.Add(time.Hour)}
	if n, err := saveImportedPlays(ctx, w.s, m.ID, []importedPlay{own}); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	same, later := own, own
	same.session, same.started = tautulliSession+"7", at.Add(time.Minute)
	later.session, later.started, later.stopped = tautulliSession+"8", at.Add(24*time.Hour), at.Add(25*time.Hour)
	if n, err := saveImportedPlays(ctx, w.s, m.ID, []importedPlay{same, later}); err != nil || n != 1 {
		t.Fatalf("added %d, %v", n, err)
	}
	// A play HolyArrs first saw half an hour in (it was restarted).
	late := own
	late.session, late.started, late.stopped = "s2", at.Add(48*time.Hour+30*time.Minute), at.Add(50*time.Hour)
	if n, err := saveImportedPlays(ctx, w.s, m.ID, []importedPlay{late}); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	whole := own
	whole.session, whole.started, whole.stopped = tautulliSession+"10", at.Add(48*time.Hour), at.Add(50*time.Hour)
	if n, err := saveImportedPlays(ctx, w.s, m.ID, []importedPlay{whole}); err != nil || n != 0 {
		t.Fatalf("a play first seen late was counted twice: %d, %v", n, err)
	}
	// A stop and resume HolyArrs kept as one play that began an hour earlier.
	resumed := own
	resumed.session, resumed.started, resumed.stopped = tautulliSession+"9", at.Add(50*time.Minute), at.Add(55*time.Minute)
	if n, err := saveImportedPlays(ctx, w.s, m.ID, []importedPlay{resumed}); err != nil || n != 0 {
		t.Fatalf("resumed part added %d, %v", n, err)
	}
}

// Each check reads the start-time index: a full read of every play would hold
// the write lock for seconds on a big history.
func TestImportTautulliCheckUsesIndex(t *testing.T) {
	w := newWorld(t)
	rows, err := w.s.Read().QueryContext(t.Context(), "EXPLAIN QUERY PLAN "+insertImported, make([]any, 22)...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plans []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plans = append(plans, detail)
	}
	for _, detail := range plans {
		if strings.Contains(detail, "plex_playbacks") && !strings.Contains(detail, "started_at>") {
			t.Fatalf("the duplicate check reads every play of the server: %q", plans)
		}
	}
}

func TestTautulliRowsKeptOut(t *testing.T) {
	now := time.Unix(1800000000, 0)
	accounts := map[string]playbackPerson{"alex": {Account: "1", Name: "Alex"}}
	rows := []tautulliRow{
		{Row: "1", Started: "1700000000", Stopped: "99999999999", UserID: "5", User: "sam", MediaType: "movie", Key: "1"},
		{Row: "2", Started: "1700000000", Stopped: "1700003000", UserID: "5", User: "sam", FriendlyName: "alex", MediaType: "movie", Key: "1"},
	}
	plays := tautulliPlays(rows, accounts, now)
	if len(plays) != 1 || plays[0].account != "5" {
		t.Fatalf("a future play was kept, or a display name took another account: %+v", plays)
	}
}

// A live play soon after an imported one starts its own row: the imported
// one keeps its Tautulli mark and its watch time.
func TestLivePlayLeavesImportedPlay(t *testing.T) {
	w := newWorld(t)
	ctx := t.Context()
	on := true
	m, err := Add(ctx, w.s, w.v, Input{Name: "Plex", Kind: "plex", URL: "http://127.0.0.1:32400", Token: tok, MonitorPlayback: &on}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	imported := importedPlay{session: tautulliSession + "1", account: "1", item: "18", title: "The Matrix", method: "direct_play",
		started: now.Add(-time.Hour), stopped: now.Add(-10 * time.Minute), watched: 3000}
	if n, err := saveImportedPlays(ctx, w.s, m.ID, []importedPlay{imported}); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	state, err := playbackStateFor(ctx, w.s.Read(), m.ID)
	if err != nil {
		t.Fatal(err)
	}
	sample, err := parsePlayback([]byte(`<MediaContainer size="1">` + demoMovieSession + `</MediaContainer>`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := savePlaybackSnapshot(ctx, w.s, m.ID, state.generation, sample, now, false); err != nil {
		t.Fatal(err)
	}
	var marked int
	if err := w.s.Read().QueryRowContext(ctx, "SELECT COUNT(*) FROM plex_playbacks WHERE session_key = ? AND ended_at IS NOT NULL", imported.session).Scan(&marked); err != nil || marked != 1 {
		t.Fatalf("the live play took over the imported one: %d, %v", marked, err)
	}
}

package mediaservers

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

const jellySessions = `[
 {"Id":"idle","UserId":"u1","UserName":"Alex","DeviceName":"Phone"},
 {"Id":"s1","UserId":"u1","UserName":"Alex","DeviceName":"TV",
  "NowPlayingItem":{"Id":"a1","Type":"Movie","Name":"The Matrix","RunTimeTicks":600000000,"ProviderIds":{"Tmdb":"603"},"ImageTags":{"Primary":"x"},
   "MediaStreams":[{"Type":"Video","Index":0,"Codec":"hevc","Height":2160},{"Type":"Audio","Index":1,"Codec":"truehd"},{"Type":"Audio","Index":2,"Codec":"ac3"}]},
  "PlayState":{"PositionTicks":60000000,"IsPaused":false,"PlayMethod":"DirectPlay","AudioStreamIndex":2}},
 {"Id":"s2","UserId":"u2","UserName":"Sam","DeviceName":"Tablet",
  "NowPlayingItem":{"Id":"e1","Type":"Episode","Name":"Good News","SeriesName":"Severance","SeriesId":"c0ffee","SeriesPrimaryImageTag":"y","RunTimeTicks":540000000},
  "PlayState":{"PositionTicks":0,"IsPaused":true,"PlayMethod":"Transcode"},
  "TranscodingInfo":{"IsVideoDirect":false,"IsAudioDirect":true,"VideoCodec":"h264","AudioCodec":"aac","Height":720,"Bitrate":4000000,"HardwareAccelerationType":"nvenc"}}
]`

func TestPlaybackFromJellyfinAndEmby(t *testing.T) {
	for _, kind := range []string{"jellyfin", "emby"} {
		t.Run(kind, func(t *testing.T) {
			w := newWorld(t)
			movie, show := watchTitles(t, w)
			var playing atomic.Bool
			var ancestors atomic.Int32
			playing.Store(true)
			srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
				switch {
				case r.URL.Path == "/Sessions" && playing.Load():
					_, _ = io.WriteString(rw, jellySessions)
				case r.URL.Path == "/Sessions":
					_, _ = io.WriteString(rw, "[]")
				case r.URL.Path == "/Items" && r.URL.Query().Get("Ids") == "c0ffee":
					_, _ = io.WriteString(rw, `{"Items":[{"ProviderIds":{"Tvdb":"100"}}]}`)
				case r.URL.Path == "/Items":
					_, _ = io.WriteString(rw, `{"Items":[{}]}`)
				case r.URL.Path == "/Items/a1/Ancestors":
					ancestors.Add(1)
					_, _ = io.WriteString(rw, `[{"Name":"The Matrix","Type":"Folder"},{"Name":"Films","Type":"CollectionFolder"},{"Name":"Media Folders","Type":"UserRootFolder"}]`)
				case r.URL.Path == "/Items/c0ffee/Ancestors": // an episode is placed by its series
					ancestors.Add(1)
					_, _ = io.WriteString(rw, `[{"Name":"Series","Type":"CollectionFolder"},{"Name":"root","Type":"AggregateFolder"}]`)
				case r.URL.Path == "/Items/a1/Images/Primary":
					_, _ = io.WriteString(rw, "\xff\xd8\xff\xe0 poster")
				default:
					http.NotFound(rw, r)
				}
			}))
			defer srv.Close()
			on := true
			ctx := t.Context()
			m, err := Add(ctx, w.s, w.v, Input{Name: kind, Kind: kind, URL: srv.URL, Token: tok, MonitorPlayback: &on}, domain.System)
			if err != nil || !m.MonitorPlayback {
				t.Fatalf("monitoring = %t, err %v", m.MonitorPlayback, err)
			}
			l := &Linker{Store: w.s, Vault: w.v}
			for range 2 {
				if err := l.PollPlayback(ctx); err != nil {
					t.Fatal(err)
				}
			}
			if ancestors.Load() != 2 {
				t.Fatalf("libraries read %d times, want once per item", ancestors.Load())
			}
			view := readPlaybackForTest(t, w, m, playbackFilter{}, time.Now())
			if len(view.Active) != 2 || view.Stale {
				t.Fatalf("wrong live view: %+v", view)
			}
			var moviePlay int64
			for _, p := range view.Active {
				switch p.Title {
				case "The Matrix":
					moviePlay = p.ID
					if p.Library != "Films" {
						t.Fatalf("movie library = %q", p.Library)
					}
					if p.TitleID == nil || *p.TitleID != movie || p.Method != "direct_play" || p.PositionMS != 6000 || p.DurationMS != 60000 ||
						p.State != "playing" || p.Person != "Alex" || p.Device != "TV" || p.Details.SourceVideo != "hevc" || p.Details.SourceAudio != "ac3" || p.Details.SourceResolution != "2160p" {
						t.Fatalf("movie: %+v %+v", p, p.Details)
					}
				case "Severance · Good News":
					if p.Library != "Series" {
						t.Fatalf("episode library = %q", p.Library)
					}
					if p.TitleID == nil || *p.TitleID != show || p.Method != "transcode" || p.State != "paused" ||
						p.Details.OutputHeight != 720 || p.Details.VideoDecision != "transcode" || p.Details.AudioDecision != "copy" || p.Details.BandwidthKbps != 4000 || p.Details.Hardware != "nvenc" {
						t.Fatalf("episode: %+v %+v", p, p.Details)
					}
				default:
					t.Fatalf("unexpected play: %+v", p)
				}
			}

			mux := http.NewServeMux()
			(&Handlers{Store: w.s, Vault: w.v, Linker: l}).Routes(mux)
			owner := webserver.ContextWith(ctx, webserver.Caller{Role: webserver.RoleOwner, Via: "session"})
			res := httptest.NewRecorder()
			mux.ServeHTTP(res, httptest.NewRequestWithContext(owner, "GET", fmt.Sprintf("/api/v1/media-servers/%d/playback/%d/poster", m.ID, moviePlay), nil))
			if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "poster") {
				t.Fatalf("poster = %d %s", res.Code, res.Body)
			}

			playing.Store(false)
			if err := l.PollPlayback(ctx); err != nil {
				t.Fatal(err)
			}
			view = readPlaybackForTest(t, w, m, playbackFilter{}, time.Now())
			if len(view.Active) != 0 || view.Plays != 2 {
				t.Fatalf("stopped plays: %+v", view)
			}
			if len(view.TopLibraries) != 2 || len(view.Libraries) != 2 || view.Libraries[0].Name != "Films" || view.Libraries[1].Name != "Series" {
				t.Fatalf("libraries: top %+v, filter %+v", view.TopLibraries, view.Libraries)
			}
		})
	}
}

func TestPlaybackRefusesAnAnswerThatIsNotASessionList(t *testing.T) {
	for _, body := range []string{``, `null`, `{}`, `<MediaContainer size="0"/>`} {
		if plays, err := parseJellyPlayback([]byte(body), nil); err == nil {
			t.Fatalf("%q was read as %v", body, plays)
		}
	}
}

// The session names the copy that plays; its file and tracks are looked up.
func TestPlaybackOfAnotherCopyReadsThatCopy(t *testing.T) {
	ask := ""
	copyOf := func(item, source string) (jellyCopy, bool) {
		ask = item + ">" + source
		if source != "mediasource_b2" && source != "b2" {
			return jellyCopy{}, false
		}
		c := jellyCopy{Path: "/m/b.mkv"}
		c.MediaStreams = append(c.MediaStreams, jellyStream{Type: "Video", Codec: "h264", Height: 480})
		return c, true
	}
	for source, want := range map[string][3]string{
		"a1": {"/m/a.mkv", "hevc", ""}, "mediasource_a1": {"/m/a.mkv", "hevc", ""}, "": {"/m/a.mkv", "hevc", ""},
		"b2": {"/m/b.mkv", "h264", "a1>b2"}, "mediasource_b2": {"/m/b.mkv", "h264", "a1>mediasource_b2"}, "gone": {"", "", "a1>gone"},
	} {
		ask = ""
		plays, err := parseJellyPlayback([]byte(`[{"Id":"s","UserId":"u","NowPlayingItem":{"Id":"a1","Type":"Movie","Name":"A","Path":"/m/a.mkv",
			"MediaStreams":[{"Type":"Video","Codec":"hevc","Height":2160}]},"PlayState":{"MediaSourceId":"`+source+`"}}]`), copyOf)
		got := plays[playbackKey{Session: "s", Account: "u", Item: "a1"}]
		if err != nil || got.file != want[0] || got.details.SourceVideo != want[1] || ask != want[2] {
			t.Fatalf("source %q: file %q, details %+v, asked %q, err %v", source, got.file, got.details, ask, err)
		}
	}
}

func TestPlaybackConnectionFromTheViewersAddress(t *testing.T) {
	for address, want := range map[string]string{
		"192.168.1.20": "lan", "172.18.0.1": "lan", "127.0.0.1": "lan", "::1": "lan", "fd00::5": "lan", "::ffff:10.0.0.4": "lan", "192.168.1.20:51234": "lan",
		"100.87.70.86": "wan", "203.0.113.9": "wan", "[2001:db8::1]:443": "wan", "": "", "nonsense": "",
	} {
		if got := viewerConnection(address); got != want {
			t.Errorf("%q = %q, want %q", address, got, want)
		}
	}
}

// Trimmed answers of a real Jellyfin 12.2 and a real Emby 4.10, both transcoding an episode.
func TestPlaybackReadsRealTranscodes(t *testing.T) {
	for file, hardware := range map[string]string{"jellyfin_sessions.json": "", "emby_sessions.json": "", "emby_hardware": "1"} {
		name := file
		if file == "emby_hardware" {
			name = "emby_sessions.json"
		}
		b, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		if hardware != "" {
			b = bytes.Replace(b, []byte(`"VideoEncoderIsHardware": false`), []byte(`"VideoEncoderIsHardware": true`), 1)
		}
		plays, err := parseJellyPlayback(b, nil)
		if err != nil || len(plays) != 1 {
			t.Fatalf("%s: %v %v", file, plays, err)
		}
		for _, p := range plays {
			d := p.details
			if p.method != "transcode" || (p.kind == "show") != (p.showKey != "") || p.file == "" || d.SourceAudio == "" || p.duration == 0 || d.VideoDecision != "transcode" || d.AudioDecision != "copy" ||
				d.OutputHeight == 0 || d.BandwidthKbps == 0 || d.Connection != "lan" || d.Hardware != hardware || !d.NoBuffering {
				t.Fatalf("%s: %+v", file, p)
			}
		}
	}
}

func TestPlaybackAcrossServers(t *testing.T) {
	w := newWorld(t)
	movie, _ := watchTitles(t, w)
	ctx, on := t.Context(), true
	at := time.Date(2026, 12, 1, 20, 0, 0, 0, time.UTC)
	var ids []int64
	var generation int64
	for _, kind := range []string{"plex", "jellyfin"} {
		m, err := Add(ctx, w.s, w.v, Input{Name: "My " + kind, Kind: kind, URL: "http://localhost:1", Token: tok, MonitorPlayback: &on}, domain.System)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, m.ID)
		state, err := playbackStateFor(ctx, w.s.Read(), m.ID)
		if err != nil {
			t.Fatal(err)
		}
		generation = state.generation
		// The same account number on two servers is not the same person; the same name is.
		play := func(person, title, item string, kind string, guids []string, start time.Time) {
			key := playbackKey{Session: item, Account: "1", Item: item}
			for n, samples := range []map[playbackKey]playbackSample{
				{key: {key: key, title: title, person: person, state: "playing", kind: kind, guids: guids, method: "direct_play"}},
				{key: {key: key, title: title, person: person, state: "playing", kind: kind, guids: guids, method: "direct_play"}}, {},
			} {
				if ok, err := savePlaybackSnapshot(ctx, w.s, m.ID, state.generation, samples, start.Add(time.Duration(n)*5*time.Second), true); err != nil || !ok {
					t.Fatalf("snapshot: %t %v", ok, err)
				}
			}
		}
		play("Alex", "The Matrix", "m", "movie", []string{"tmdb://603"}, at)
		play(map[string]string{"plex": "alex", "jellyfin": "Sam"}[kind], "Deep Space · One", "e1", "show", nil, at.AddDate(0, 0, 1))
		play("Sam", "Deep Space · Two", "e2", "show", nil, at.AddDate(0, 0, 1).Add(time.Hour))
	}
	if err := storePlaybackUnavailable(ctx, w.s, ids[1], generation); err != nil {
		t.Fatal(err)
	}
	all := readPlaybackForTest(t, w, domain.MediaServer{}, playbackFilter{}, at.AddDate(0, 0, 1).Add(time.Hour+12*time.Second))
	if !all.Stale || len(all.Unavailable) != 1 || all.Unavailable[0] != "My jellyfin" {
		t.Fatalf("the server that is down is not named: %+v", all.Unavailable)
	}
	if !all.Enabled || all.Plays != 6 || all.Viewers != 2 || all.WatchMS != 30000 || len(all.People) != 2 {
		t.Fatalf("totals across servers: %+v", all)
	}
	if len(all.TopTitles) != 2 || all.TopTitles[0].Name != "Deep Space" || all.TopTitles[0].Plays != 4 || all.TopTitles[1].Plays != 2 || all.TopTitles[1].Key != "#"+strconv.FormatInt(movie, 10) {
		t.Fatalf("titles across servers: %+v", all.TopTitles)
	}
	if len(all.Days) != 2 || all.Days[0] != (playbackDay{Day: "2026-12-01", Plays: 2, WatchMS: 10000}) || all.Days[1].Plays != 4 {
		t.Fatalf("plays per day: %+v", all.Days)
	}
	if all.History[0].Server != "My jellyfin" || all.History[0].ServerID != ids[1] {
		t.Fatalf("history row names no server: %+v", all.History[0])
	}
	if got := readPlaybackForTest(t, w, domain.MediaServer{}, playbackFilter{account: "alex"}, at); got.Plays != 3 {
		t.Fatalf("one person on two servers: %+v", got)
	}
	one := readPlaybackForTest(t, w, domain.MediaServer{ID: ids[0], MonitorPlayback: true}, playbackFilter{}, at)
	if one.Plays != 3 || one.History[0].Server != "" {
		t.Fatalf("one server: %+v", one)
	}

	mux := http.NewServeMux()
	(&Handlers{Store: w.s, Vault: w.v}).Routes(mux)
	for _, c := range []struct {
		method string
		caller webserver.Caller
		want   int
	}{
		{"GET", webserver.Caller{Role: webserver.RoleOwner, Via: "session"}, http.StatusOK},
		{"GET", webserver.Caller{Role: webserver.RoleAdmin, Via: "session"}, http.StatusOK},
		{"GET", webserver.Caller{Role: webserver.RoleMember, Via: "session"}, http.StatusForbidden},
		{"DELETE", webserver.Caller{Role: webserver.RoleAdmin, Via: "session"}, http.StatusForbidden},
		{"GET", webserver.Caller{Role: webserver.RoleOwner, Via: "api_key"}, http.StatusForbidden},
		{"DELETE", webserver.Caller{Role: webserver.RoleOwner, Via: "session"}, http.StatusNotFound},
	} {
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, httptest.NewRequestWithContext(webserver.ContextWith(ctx, c.caller), c.method, "/api/v1/media-servers/all/playback", nil))
		if res.Code != c.want {
			t.Fatalf("%s as %s via %s = %d %s", c.method, c.caller.Role, c.caller.Via, res.Code, res.Body)
		}
	}
}

// Two movies of one name stay apart on a server, and a name that is a number is not an id.
func TestPlaybackKeepsTitlesAndUnnamedPeopleApart(t *testing.T) {
	w := newWorld(t)
	movie, _ := watchTitles(t, w)
	ctx, on := t.Context(), true
	m, err := Add(ctx, w.s, w.v, Input{Name: "Jellyfin", Kind: "jellyfin", URL: "http://localhost:1", Token: tok, MonitorPlayback: &on}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	state, err := playbackStateFor(ctx, w.s.Read(), m.ID)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 1, 20, 0, 0, 0, time.UTC)
	samples := map[playbackKey]playbackSample{}
	for item, title := range map[string]string{"a": "Dune", "b": "Dune", "c": strconv.FormatInt(movie, 10), "d": "The Matrix"} {
		key := playbackKey{Session: item, Account: item, Item: item}
		s := playbackSample{key: key, title: title, state: "playing", kind: "movie", method: "direct_play"}
		if item == "d" {
			s.guids = []string{"tmdb://603"}
		}
		samples[key] = s
	}
	for n, now := range []map[playbackKey]playbackSample{samples, samples, {}} {
		if ok, err := savePlaybackSnapshot(ctx, w.s, m.ID, state.generation, now, at.Add(time.Duration(n)*5*time.Second), true); err != nil || !ok {
			t.Fatalf("snapshot: %t %v", ok, err)
		}
	}
	if one := readPlaybackForTest(t, w, m, playbackFilter{}, at); len(one.TopTitles) != 4 {
		t.Fatalf("titles on one server: %+v", one.TopTitles)
	}
	all := readPlaybackForTest(t, w, domain.MediaServer{}, playbackFilter{}, at)
	if len(all.TopTitles) != 3 || all.Viewers != 4 {
		t.Fatalf("all servers: %d viewers, titles %+v", all.Viewers, all.TopTitles)
	}
	if got := readPlaybackForTest(t, w, domain.MediaServer{}, playbackFilter{account: all.People[0].Account}, at); got.Plays != 1 {
		t.Fatalf("one unnamed person: %d plays", got.Plays)
	}
}

func TestPlaybackPollsServersTogether(t *testing.T) {
	w := newWorld(t)
	ctx, on := t.Context(), true
	asked := make(chan struct{})
	var once sync.Once
	slow := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		select { // answers only once the other server was asked
		case <-asked:
			fmt.Fprint(rw, "[]")
		case <-r.Context().Done():
		}
	}))
	defer slow.Close()
	quick := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		once.Do(func() { close(asked) })
		fmt.Fprint(rw, "[]")
	}))
	defer quick.Close()
	for n, address := range []string{slow.URL, quick.URL} {
		if _, err := Add(ctx, w.s, w.v, Input{Name: "Server " + strconv.Itoa(n), Kind: "jellyfin", URL: address, Token: tok, MonitorPlayback: &on}, domain.System); err != nil {
			t.Fatal(err)
		}
	}
	if err := (&Linker{Store: w.s, Vault: w.v}).PollPlayback(ctx); err != nil {
		t.Fatal(err)
	}
	if all := readPlaybackForTest(t, w, domain.MediaServer{}, playbackFilter{}, time.Now()); all.Stale {
		t.Fatalf("a server waited for another: %v", all.Unavailable)
	}
}

// A slow server can name a title's ids only after its play has started.
func TestPlaybackLinksATitleWhoseIDsComeLate(t *testing.T) {
	w := newWorld(t)
	movie, _ := watchTitles(t, w)
	ctx, on := t.Context(), true
	m, err := Add(ctx, w.s, w.v, Input{Name: "Jellyfin", Kind: "jellyfin", URL: "http://localhost:1", Token: tok, MonitorPlayback: &on}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	state, err := playbackStateFor(ctx, w.s.Read(), m.ID)
	if err != nil {
		t.Fatal(err)
	}
	at, key := time.Date(2026, 12, 1, 20, 0, 0, 0, time.UTC), playbackKey{Session: "s", Account: "1", Item: "m"}
	for n, guids := range [][]string{nil, {"tmdb://603"}, nil} {
		samples := map[playbackKey]playbackSample{key: {key: key, title: "The Matrix", state: "playing", kind: "movie", guids: guids, method: "direct_play"}}
		if ok, err := savePlaybackSnapshot(ctx, w.s, m.ID, state.generation, samples, at.Add(time.Duration(n)*5*time.Second), true); err != nil || !ok {
			t.Fatalf("snapshot: %t %v", ok, err)
		}
		active := readPlaybackForTest(t, w, m, playbackFilter{}, at).Active
		if len(active) != 1 || (n > 0) != (active[0].TitleID != nil && *active[0].TitleID == movie) {
			t.Fatalf("pass %d: %+v", n, active)
		}
	}
}

// A server that is down is asked again on the next pass; one that answers
// without a library is not asked about that item again.
func TestPlaybackLibraryLookupRetriesOnlyOnFailure(t *testing.T) {
	w := newWorld(t)
	var calls atomic.Int32
	var down atomic.Bool
	down.Store(true)
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		switch {
		case down.Load():
			http.Error(rw, "busy", http.StatusServiceUnavailable)
		case r.URL.Path == "/Items/a1/Ancestors":
			_, _ = io.WriteString(rw, `[{"Name":"root","Type":"AggregateFolder"}]`)
		default:
			http.NotFound(rw, r)
		}
	}))
	defer srv.Close()
	on := true
	m, err := Add(t.Context(), w.s, w.v, Input{Name: "Jellyfin", Kind: "jellyfin", URL: srv.URL, Token: tok, AllowLocal: &on}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	l := &Linker{Store: w.s, Vault: w.v}
	if got := l.jellyLibrary(t.Context(), m, "a1"); got != "" || calls.Load() != 1 {
		t.Fatalf("down: %q after %d calls", got, calls.Load())
	}
	down.Store(false)
	for range 2 {
		if got := l.jellyLibrary(t.Context(), m, "a1"); got != "" {
			t.Fatalf("library = %q", got)
		}
	}
	if calls.Load() != 2 {
		t.Fatalf("asked %d times, want 2 (once down, once answered)", calls.Load())
	}
}

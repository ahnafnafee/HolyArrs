package mediaservers

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// plexLabelServer plays a Plex server with one movie (tmdb 603, key 50) and
// one show (tvdb 100, key 7) whose labels can be read and set the way Plex
// does: a PUT with label[n].tag.tag sets the whole list.
type plexLabelServer struct {
	*httptest.Server
	mu     sync.Mutex
	labels map[string][]string // ratingKey -> labels
	hidden map[string]bool     // ratingKey not scanned yet
	fourK  bool                // a second movie section holds the movie too (key 51)
	puts   []url.Values
	lists  []string // "full" or "changed" for each read of the TV library
	// scanning, when set, gets a value as a scan reaches Plex, which then
	// answers only once release is closed, so a test can act mid-send.
	scanning chan struct{}
	release  chan struct{}
}

func newPlexLabelServer(t *testing.T) *plexLabelServer {
	p := &plexLabelServer{labels: map[string][]string{"50": {"Favs"}}, hidden: map[string]bool{}}
	p.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Plex-Token") != tok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if p.scanning != nil && strings.HasSuffix(r.URL.Path, "/refresh") {
			p.scanning <- struct{}{}
			<-p.release
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		item := func(tag, rk, guid string) string {
			if p.hidden[rk] {
				return ""
			}
			return `<` + tag + ` updatedAt="100" ratingKey="` + rk + `" guid="plex://x/` + rk + `"><Guid id="` + guid + `"/></` + tag + `>`
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/library/sections":
			extra := ""
			if p.fourK {
				extra = `<Directory key="3" type="movie" title="Movies 4K"/>`
			}
			_, _ = w.Write([]byte(`<MediaContainer><Directory key="1" type="movie" title="Movies"/><Directory key="2" type="show" title="TV"/>` + extra + `</MediaContainer>`))
		case r.Method == http.MethodGet && r.URL.Path == "/library/sections/3/all":
			_, _ = w.Write([]byte(`<MediaContainer>` + item("Video", "51", "tmdb://603") + `</MediaContainer>`))
		case r.Method == http.MethodGet && r.URL.Path == "/library/sections/1/all":
			_, _ = w.Write([]byte(`<MediaContainer>` + item("Video", "50", "tmdb://603") + `</MediaContainer>`))
		case r.Method == http.MethodGet && r.URL.Path == "/library/sections/2/all":
			// Another show is always there, so a later read can ask for changes.
			shows := `<Directory ratingKey="8" updatedAt="50"/>` + item("Directory", "7", "tvdb://100")
			if r.URL.Query().Get("X-Plex-Container-Size") != "0" {
				how := "full"
				if r.URL.Query().Has("updatedAt>") {
					how = "changed"
				}
				p.lists = append(p.lists, how)
			}
			_, _ = w.Write([]byte(`<MediaContainer totalSize="` + strconv.Itoa(strings.Count(shows, "ratingKey")) + `">` + shows + `</MediaContainer>`))
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/library/metadata/"):
			rk := strings.TrimPrefix(r.URL.Path, "/library/metadata/")
			tag := "Video"
			if rk == "7" {
				tag = "Directory"
			}
			var b strings.Builder
			b.WriteString(`<MediaContainer><` + tag + ` ratingKey="` + rk + `">`)
			for _, lb := range p.labels[rk] {
				b.WriteString(`<Label id="1" tag="` + lb + `"/>`)
			}
			b.WriteString(`</` + tag + `></MediaContainer>`)
			_, _ = w.Write([]byte(b.String()))
		case r.Method == http.MethodPut && (r.URL.Path == "/library/sections/1/all" || r.URL.Path == "/library/sections/2/all" || r.URL.Path == "/library/sections/3/all"):
			q := r.URL.Query()
			p.puts = append(p.puts, q)
			var set []string
			for i := 0; ; i++ {
				v, ok := q["label["+string(rune('0'+i))+"].tag.tag"]
				if !ok {
					break
				}
				set = append(set, v[0])
			}
			p.labels[q.Get("id")] = set
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/refresh"):
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(p.Close)
	return p
}

func (p *plexLabelServer) state() (map[string][]string, int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := map[string][]string{}
	for k, v := range p.labels {
		out[k] = slices.Clone(v)
	}
	return out, len(p.puts)
}

// labelWorld is a Library with the movie and show, a Plex server, and an
// asked list that records the since it was asked with.
func labelWorld(t *testing.T) (*world, *plexLabelServer, *Linker, *[]string) {
	t.Helper()
	w := newWorld(t)
	movie, show := watchTitles(t, w)
	p := newPlexLabelServer(t)
	if _, err := Add(context.Background(), w.s, w.v, Input{Name: "Plex", Kind: "plex", URL: p.URL, Token: tok}, domain.System); err != nil {
		t.Fatal(err)
	}
	var sinces []string
	l := &Linker{Store: w.s, Vault: w.v, Asked: func(_ context.Context, since string) ([]AskedTitle, error) {
		sinces = append(sinces, since)
		return []AskedTitle{{TitleID: movie, Askers: []string{"ana", "Ana", "bo"}}, {TitleID: show, Askers: []string{"ana"}}}, nil
	}}
	return w, p, l, &sinces
}

func labelsOn(t *testing.T, w *world, set LabelSettings) {
	t.Helper()
	if err := SaveLabelSettings(context.Background(), w.s, set, domain.System); err != nil {
		t.Fatal(err)
	}
}

func TestPlexLabelsOffCallsNothing(t *testing.T) {
	w, p, l, sinces := labelWorld(t)
	if got := ReadLabelSettings(context.Background(), w.s.Read()); got.Enabled || got.Label != "holyarrs" || got.Askers {
		t.Fatalf("defaults %+v", got)
	}
	if n, err := l.LabelPlex(context.Background(), true); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if _, puts := p.state(); puts != 0 || len(*sinces) != 0 {
		t.Fatalf("puts %d sinces %v", puts, *sinces)
	}
}

func TestPlexLabelsKeepOtherLabelsAndPutOnce(t *testing.T) {
	w, p, l, sinces := labelWorld(t)
	ctx := context.Background()
	labelsOn(t, w, LabelSettings{Enabled: true, Label: "holyarrs", Askers: true})
	n, err := l.LabelPlex(ctx, false)
	if err != nil || n != 2 {
		t.Fatal(n, err)
	}
	got, puts := p.state()
	if !slices.Equal(got["50"], []string{"Favs", "holyarrs", "ana", "bo"}) || !slices.Equal(got["7"], []string{"holyarrs", "ana"}) || puts != 2 {
		t.Fatalf("labels %v puts %d", got, puts)
	}
	q := p.puts[0]
	if q.Get("type") != "1" || q.Get("id") != "50" || q.Get("label.locked") != "0" {
		t.Fatalf("put %v", q)
	}
	if (*sinces)[0] == "" {
		t.Fatal("the scheduled pass asked for every title, not those since labels were turned on")
	}

	// Someone removes "holyarrs" in Plex: it is not put back.
	p.mu.Lock()
	p.labels["50"] = []string{"Favs"}
	p.mu.Unlock()
	if n, err := l.LabelPlex(ctx, true); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if got, puts := p.state(); puts != 2 || !slices.Equal(got["50"], []string{"Favs"}) {
		t.Fatalf("labels %v puts %d", got, puts)
	}
	if (*sinces)[1] != "" {
		t.Fatalf("label existing asked since %q", (*sinces)[1])
	}
}

// A title in two sections (Movies and Movies 4K) gets the label in both.
func TestPlexLabelsEveryCopyOfATitle(t *testing.T) {
	w, p, l, _ := labelWorld(t)
	p.fourK = true
	labelsOn(t, w, LabelSettings{Enabled: true, Label: "holyarrs"})
	if _, err := l.LabelPlex(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	got, _ := p.state()
	if !slices.Equal(got["50"], []string{"Favs", "holyarrs"}) || !slices.Equal(got["51"], []string{"holyarrs"}) {
		t.Fatalf("labels %v", got)
	}
}

func TestPlexLabelsRetryUntilPlexHasIt(t *testing.T) {
	w, p, l, _ := labelWorld(t)
	ctx := context.Background()
	labelsOn(t, w, LabelSettings{Enabled: true, Label: "  From   HolyArrs "})
	p.mu.Lock()
	p.hidden["7"] = true
	p.labels["50"] = []string{"from holyarrs"} // already there in another case
	p.mu.Unlock()
	if n, err := l.LabelPlex(ctx, false); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if _, puts := p.state(); puts != 0 {
		t.Fatalf("puts %d", puts)
	}
	p.mu.Lock()
	p.hidden["7"] = false
	p.mu.Unlock()
	if n, err := l.LabelPlex(ctx, false); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if got, _ := p.state(); !slices.Equal(got["7"], []string{"From HolyArrs"}) {
		t.Fatalf("labels %v", got)
	}
}

func TestPlexLabelsSkipOtherServers(t *testing.T) {
	w, p, l, _ := labelWorld(t)
	ctx := context.Background()
	jelly := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		t.Errorf("Jellyfin was called: %s", r.URL.Path)
	}))
	t.Cleanup(jelly.Close)
	if _, err := Add(ctx, w.s, w.v, Input{Name: "Jelly", Kind: "jellyfin", URL: jelly.URL, Token: tok}, domain.System); err != nil {
		t.Fatal(err)
	}
	labelsOn(t, w, LabelSettings{Enabled: true, Label: "holyarrs"})
	if n, err := l.LabelPlex(ctx, true); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	if _, puts := p.state(); puts != 2 {
		t.Fatalf("puts %d", puts)
	}
}

func TestPlexLabelSettingsSinceStartsWhenTurnedOn(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	labelsOn(t, w, LabelSettings{Enabled: true, Label: "a"})
	first := ReadLabelSettings(ctx, w.s.Read()).Since
	labelsOn(t, w, LabelSettings{Enabled: true, Label: "b", Askers: true})
	if got := ReadLabelSettings(ctx, w.s.Read()); got.Since != first || got.Label != "b" || !got.Askers || first == "" {
		t.Fatalf("since %q then %+v", first, got)
	}
}

func TestPlexLabelRoutes(t *testing.T) {
	w := newWorld(t)
	l := &Linker{Store: w.s, Vault: w.v}
	mux := http.NewServeMux()
	(&Handlers{Store: w.s, Vault: w.v, Linker: l}).Routes(mux)
	send := func(method, path, body string, want int) string {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		if rec.Code != want {
			t.Fatalf("%s %s %s: %d %s", method, path, body, rec.Code, rec.Body)
		}
		return rec.Body.String()
	}
	if b := send("GET", "/api/v1/settings/plex-labels", "", 200); b != `{"enabled":false,"label":"holyarrs","askers":false}`+"\n" {
		t.Fatalf("default %s", b)
	}
	send("POST", "/api/v1/settings/plex-labels/run", "", 409)
	send("PUT", "/api/v1/settings/plex-labels", `{"label":"   "}`, 400)
	send("PUT", "/api/v1/settings/plex-labels", `{"label":"`+strings.Repeat("x", 65)+`"}`, 400)
	send("PUT", "/api/v1/settings/plex-labels", `nope`, 400)
	if b := send("PUT", "/api/v1/settings/plex-labels", `{"enabled":true,"label":" Asked ","askers":true}`, 200); b != `{"enabled":true,"label":"Asked","askers":true}`+"\n" {
		t.Fatalf("saved %s", b)
	}
	send("POST", "/api/v1/settings/plex-labels/run", "", 202)
	l.Wait()
}

// shortTries makes the tries after a scan quick for a test.
func shortTries(t *testing.T, tries int) {
	f, e, n := labelFirst, labelEvery, labelTries
	labelFirst, labelEvery, labelTries = 10*time.Millisecond, 300*time.Millisecond, tries
	t.Cleanup(func() { labelFirst, labelEvery, labelTries = f, e, n })
}

// scanNew sends Plex a scan of one new folder.
func scanNew(t *testing.T, w *world, l *Linker) {
	t.Helper()
	ctx := context.Background()
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE media_servers SET on_import = 1")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	l.Delay = time.Millisecond
	l.Queue(ctx, "/media/TV/Show", Created)
	l.Flush(ctx)
}

// A new title is labelled by itself once Plex has it: the first try (whole
// library) finds the show not scanned yet, the next one (only what changed)
// labels it; no 15-minute wait.
func TestPlexLabelsAfterScanOfNewTitle(t *testing.T) {
	w, p, l, _ := labelWorld(t)
	labelsOn(t, w, LabelSettings{Enabled: true, Label: "holyarrs"})
	shortTries(t, 3)
	p.mu.Lock()
	p.hidden["7"] = true
	p.mu.Unlock()
	scanNew(t, w, l)
	time.Sleep(150 * time.Millisecond) // after try 1
	p.mu.Lock()
	p.hidden["7"] = false
	p.mu.Unlock()
	l.Wait()
	got, _ := p.state()
	if !slices.Equal(got["7"], []string{"holyarrs"}) || !slices.Equal(got["50"], []string{"Favs", "holyarrs"}) {
		t.Fatalf("labels %v", got)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !slices.Equal(p.lists, []string{"full", "changed"}) {
		t.Fatalf("TV library reads %v, want a whole read then one read of the changes and nothing after", p.lists)
	}
}

// A title Plex never shows: the first try reads the whole library, the rest
// only what changed, and then the tries stop.
func TestPlexLabelsAfterScanGiveUpToTheLoop(t *testing.T) {
	w, p, l, _ := labelWorld(t)
	labelsOn(t, w, LabelSettings{Enabled: true, Label: "holyarrs"})
	shortTries(t, 4)
	p.mu.Lock()
	p.hidden["7"] = true
	p.mu.Unlock()
	scanNew(t, w, l)
	l.Wait()
	p.mu.Lock()
	defer p.mu.Unlock()
	if !slices.Equal(p.lists, []string{"full", "changed", "changed", "changed"}) {
		t.Fatalf("TV library reads %v", p.lists)
	}
	if len(p.labels["7"]) != 0 {
		t.Fatalf("labels %v", p.labels["7"])
	}
}

// Labels off, or HolyArrs in safe mode: a scan starts no tries.
func TestPlexLabelsAfterScanOffOrPaused(t *testing.T) {
	for _, paused := range []bool{false, true} {
		w, p, l, _ := labelWorld(t)
		if paused {
			labelsOn(t, w, LabelSettings{Enabled: true, Label: "holyarrs"})
			l.Paused = true
		}
		shortTries(t, 2)
		scanNew(t, w, l)
		l.Wait()
		if _, puts := p.state(); puts != 0 || len(p.lists) != 0 {
			t.Fatalf("paused %v: puts %d reads %v", paused, puts, p.lists)
		}
	}
}

// Shutdown calls Stop and then Wait. A send that runs after Stop, because it
// was already under way or because Stop sent the gathered batch itself, must
// not start label tries that Wait would sit through for 15 minutes.
func TestStopKeepsASendFromStartingLabelTries(t *testing.T) {
	for _, running := range []bool{true, false} {
		w, p, l, _ := labelWorld(t)
		labelsOn(t, w, LabelSettings{Enabled: true, Label: "holyarrs"})
		ctx := context.Background()
		if err := w.s.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, "UPDATE media_servers SET on_import = 1")
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if running {
			p.scanning, p.release = make(chan struct{}, 1), make(chan struct{})
			l.Delay = time.Millisecond
			l.Queue(ctx, "/media/TV/Show", Created)
			<-p.scanning // the send is under way
			l.Stop()
			close(p.release)
		} else {
			l.Delay = time.Hour
			l.Queue(ctx, "/media/TV/Show", Created)
			l.Stop() // sends the gathered batch now
		}
		done := make(chan struct{})
		go func() { l.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatalf("running %v: Wait still waits after Stop", running)
		}
		var sent int
		_ = w.s.Read().QueryRow("SELECT COUNT(*) FROM media_servers WHERE last_ok_at IS NOT NULL").Scan(&sent)
		if sent != 1 {
			t.Fatalf("running %v: the batch was not sent to Plex", running)
		}
	}
}

// After Stop, a button press during shutdown (labels, default tracks, watch
// history, owned titles) starts no background work Wait would wait for.
func TestStopKeepsButtonsFromStartingWork(t *testing.T) {
	w, _, _, _ := labelWorld(t)
	l := &Linker{Store: w.s, Vault: w.v}
	l.Stop()
	l.LabelPlexSoon()
	l.SetDefaultTracksSoon()
	l.ReadWatchHistorySoon()
	l.ReadOwnedSoon()
	l.mu.Lock()
	started := l.stopLabel != nil || l.stopTracks != nil || l.stopRead != nil
	l.mu.Unlock()
	l.owned.mu.Lock()
	started = started || l.owned.stop != nil
	l.owned.mu.Unlock()
	if started {
		t.Fatal("work started after Stop")
	}
	l.Wait()
}

package requests

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// simklKinds plays Simkl for a person's plantowatch list: what each kind
// answers, when it last changed, and which kinds are down or not there.
type simklKinds struct {
	mu     sync.Mutex
	stamps map[string]string // by the names of Simkl's activities
	items  map[string]string // by kind
	down   map[string]bool
	gone   map[string]bool
	reads  []string // kind, and date_from when one was sent
}

func (f *simklKinds) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch r.URL.Path {
	case "/oauth2/device":
		_ = json.NewEncoder(w).Encode(map[string]any{"device_code": "dev", "user_code": "SIMCODE", "verification_uri": "https://simkl.com/pin", "expires_in": 900, "interval": 1})
	case "/oauth2/token":
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "sim-ok", "refresh_token": "sim-ref", "expires_in": 7 * 86400})
	case "/sync/activities":
		out := map[string]any{}
		for k, v := range f.stamps {
			out[k] = map[string]string{"all": v, "plantowatch": v}
		}
		_ = json.NewEncoder(w).Encode(out)
	default:
		kind := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/sync/all-items/"), "/plantowatch")
		read := kind
		if from := r.URL.Query().Get("date_from"); from != "" {
			read += " since " + from
		}
		f.reads = append(f.reads, read)
		if f.down[kind] {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		if f.gone[kind] {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(f.items[kind]))
	}
}

// took are the reads since the last call.
func (f *simklKinds) took() []string {
	out := f.reads
	f.reads = nil
	return out
}

// simklList signs Ana in with Simkl and saves her plantowatch list.
func simklList(t *testing.T, e *env, f *simklKinds, titleKind string) domain.OutsideList {
	t.Helper()
	ctx := context.Background()
	traktPeople(t, e)
	v, err := secrets.Open(ctx, e.s, make([]byte, secrets.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	if err := v.SetSetting(ctx, metadata.SimklKeyGroup, metadata.SimklKeyName, "sid", domain.System); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	auth := &metadata.SimklAuth{Secrets: v, Base: srv.URL}
	if _, err := auth.StartSignIn(ctx, 2, domain.System); err != nil {
		t.Fatal(err)
	}
	if state, err := auth.CheckSignIn(ctx, 2); err != nil || state != "signed_in" {
		t.Fatalf("sign-in: %q %v", state, err)
	}
	e.svc.SimklAuth = auth
	l, err := AddOutsideList(ctx, e.s, OutsideListInput{Name: "Ana's", Kind: ListSimkl, Ref: "plantowatch", TitleKind: titleKind}, domain.Actor{Kind: "user", ID: 2})
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// downAtFirst is a metadata server that does not answer while off is set.
// asked, when set, runs at each look-up.
type downAtFirst struct {
	metadata.Provider
	off   bool
	asked func()
}

func (d *downAtFirst) Movie(ctx context.Context, ref string) (metadata.Movie, error) {
	if d.asked != nil {
		d.asked()
	}
	if d.off {
		return metadata.Movie{}, errors.New("the metadata server did not answer")
	}
	return d.Provider.Movie(ctx, ref)
}

// simklKey is what one kind of l's read is kept under.
func simklKey(l domain.OutsideList, kind string) string {
	return "list:" + strconv.FormatInt(l.ID, 10) + ":" + l.Ref + ":" + kind
}

// kept are the failed titles waiting for another try on Ana's list.
func kept(e *env, l domain.OutsideList, kind string) []simklFailed {
	var out []simklFailed
	_ = json.Unmarshal([]byte(e.svc.SimklAuth.Seen(context.Background(), 2, simklRetry+simklKey(l, kind))), &out)
	return out
}

const harbour, meridian = `{"movie":{"title":"Paper Harbour","ids":{"tmdb":"900002"}}}`, `{"movie":{"title":"Glass Meridian","ids":{"tmdb":"900004"}}}`
const orchard, nobody = `{"movie":{"title":"Quiet Orchard","ids":{"tmdb":"900003"}}}`, `{"movie":{"title":"Nobody Knows","ids":{"tmdb":"999999"}}}`

// A title that failed to add is tried again at the next syncs until it is
// in; the list is then left alone.
func TestSimklListTriesAFailedTitleAgain(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	f := &simklKinds{stamps: map[string]string{"movies": "2026-12-01T00:00:00Z"}, items: map[string]string{"movies": `{"movies":[` + orchard + `]}`}}
	l := simklList(t, e, f, "movie")
	md := &downAtFirst{Provider: e.svc.Metadata, off: true}
	e.svc.Metadata = md

	for n := range 2 {
		res, err := e.svc.Sync(ctx, l.ID, domain.System)
		if got := f.took(); err != nil || res.Failed != 1 || !slices.Equal(got, []string{"movies"}) {
			t.Fatalf("sync %d while the metadata server is down: %+v %v %q", n, res, err, got)
		}
		if got, _ := GetOutsideList(ctx, e.s.Read(), l.ID); !strings.Contains(got.LastError, "did not answer") {
			t.Fatalf("sync %d hides the problem: %q", n, got.LastError)
		}
	}
	md.off = false
	if res, err := e.svc.Sync(ctx, l.ID, domain.System); err != nil || res.Added != 1 || !slices.Equal(f.took(), []string{"movies"}) {
		t.Fatalf("back up: %+v %v", res, err)
	}
	if _, ok := titles(t, e.s)["Quiet Orchard"]; !ok || len(kept(e, l, "movies")) != 0 {
		t.Fatalf("the title never came in, or is still tried: %+v", kept(e, l, "movies"))
	}
	if res, err := e.svc.Sync(ctx, l.ID, domain.System); err != nil || res.Found != 0 || len(f.took()) != 0 {
		t.Fatalf("nothing changed: %+v %v", res, err)
	}
}

// A title nothing knows never brings back one a person removed since, and
// is given up in the end. A change on Simkl reads only what changed.
func TestSimklListRetryLeavesRemovedTitlesOut(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	f := &simklKinds{stamps: map[string]string{"movies": "2026-12-01T00:00:00Z"}, items: map[string]string{"movies": `{"movies":[` + orchard + `,` + nobody + `]}`}}
	l := simklList(t, e, f, "movie")
	if res, err := e.svc.Sync(ctx, l.ID, domain.System); err != nil || res.Added != 1 || res.Failed != 1 {
		t.Fatalf("first read: %+v %v", res, err)
	}
	if _, err := e.svc.Library.Remove(ctx, titles(t, e.s)["Quiet Orchard"].ID, library.RemoveChoice{}, true, domain.System); err != nil {
		t.Fatal(err)
	}
	f.took()
	res, err := e.svc.Sync(ctx, l.ID, domain.System)
	if err != nil || res.Added != 0 || res.Already != 0 || res.Failed != 1 || res.Found != 1 || !slices.Equal(f.took(), []string{"movies"}) {
		t.Fatalf("after the person removed it: %+v %v", res, err)
	}
	// The failed title shows up again among what changed: it is tried once.
	f.stamps["movies"], f.items["movies"] = "2026-12-05T00:00:00Z", `{"movies":[`+nobody+`]}`
	res, err = e.svc.Sync(ctx, l.ID, domain.System)
	if got := f.took(); err != nil || res.Found != 1 || res.Failed != 1 || len(got) != 1 || !strings.HasPrefix(got[0], "movies since 2026-12-01") {
		t.Fatalf("changed: %+v %v %q", res, err, got)
	}
	for n := 1; n < simklMaxTries; n++ {
		if res, err = e.svc.Sync(ctx, l.ID, domain.System); err != nil || res.Failed != 1 {
			t.Fatalf("try %d: %+v %v", n+1, res, err)
		}
	}
	f.took()
	if res, err = e.svc.Sync(ctx, l.ID, domain.System); err != nil || res.Found != 0 || len(kept(e, l, "movies")) != 0 || len(f.took()) != 0 {
		t.Fatalf("never given up: %+v %v", res, err)
	}
	if id, err := library.TitleByTMDB(ctx, e.s.Read(), "900003"); err != nil || id != 0 {
		t.Fatalf("the removed movie came back: %d %v", id, err)
	}
}

// A failed title taken off the Simkl list since is not added later, whether
// or not Simkl says the list changed. While Simkl does not answer, nothing is
// tried and nothing is forgotten.
func TestSimklListForgetsATitleTakenOffIt(t *testing.T) {
	for _, stamp := range []string{"2026-12-01T00:00:00Z", "2026-12-05T00:00:00Z"} {
		t.Run(stamp, func(t *testing.T) {
			e := setup(t)
			ctx := context.Background()
			f := &simklKinds{stamps: map[string]string{"movies": "2026-12-01T00:00:00Z"}, items: map[string]string{"movies": `{"movies":[` + orchard + `]}`}}
			l := simklList(t, e, f, "movie")
			md := &downAtFirst{Provider: e.svc.Metadata, off: true}
			e.svc.Metadata = md
			if res, err := e.svc.Sync(ctx, l.ID, domain.System); err != nil || res.Failed != 1 {
				t.Fatalf("first read: %+v %v", res, err)
			}
			md.off = false
			f.stamps["movies"], f.down = stamp, map[string]bool{"movies": true}
			if res, err := e.svc.Sync(ctx, l.ID, domain.System); err == nil || res.Added != 0 {
				t.Fatalf("Simkl down: %+v %v", res, err)
			}
			if got := kept(e, l, "movies"); len(got) != 1 || got[0].Tries != 1 {
				t.Fatalf("Simkl down: kept %+v", got)
			}
			f.down, f.items["movies"] = nil, `{"movies":[]}`
			if res, err := e.svc.Sync(ctx, l.ID, domain.System); err != nil || res.Added != 0 || res.Found != 0 || len(kept(e, l, "movies")) != 0 {
				t.Fatalf("taken off: %+v %v", res, err)
			}
			if len(titles(t, e.s)) != 0 {
				t.Fatal("a title taken off the list was added")
			}
		})
	}
}

// Shows read before the anime read failed are not lost, and a failed anime
// title does not bring the shows along.
func TestSimklShowListKeepsEachKindApart(t *testing.T) {
	e, _ := showEnv(t)
	ctx := context.Background()
	f := &simklKinds{stamps: map[string]string{"tv_shows": "2026-12-01T00:00:00Z", "anime": "2026-12-02T00:00:00Z"},
		items: map[string]string{
			"shows": `{"shows":[{"show":{"title":"Ferry Lights","ids":{"tmdb":"700001"}}}]}`,
			"anime": `{"anime":[{"show":{"title":"Nobody Knows","ids":{"tmdb":"799999"}}}]}`,
		}, down: map[string]bool{"anime": true}}
	l := simklList(t, e, f, "show")

	if _, err := e.svc.Sync(ctx, l.ID, domain.System); err == nil || !slices.Equal(f.took(), []string{"shows", "anime"}) {
		t.Fatalf("anime down: %v", err)
	}
	f.down = nil
	res, err := e.svc.Sync(ctx, l.ID, domain.System)
	if err != nil || res.Added != 1 || res.Failed != 1 || !slices.Equal(f.took(), []string{"shows", "anime"}) {
		t.Fatalf("anime back: %+v %v", res, err)
	}
	if _, ok := titles(t, e.s)["Ferry Lights"]; !ok || len(kept(e, l, "shows")) != 0 || len(kept(e, l, "anime")) != 1 {
		t.Fatal("the show read before the failure never came in, or is tried again")
	}
	if res, err = e.svc.Sync(ctx, l.ID, domain.System); err != nil || res.Found != 1 || res.Failed != 1 || !slices.Equal(f.took(), []string{"anime"}) {
		t.Fatalf("a failed anime title: %+v %v", res, err)
	}
}

// A sync that stops while it adds titles leaves the rest for the next one.
// Stopped by HolyArrs, only the rest is added, so a title removed since stays
// out; cut off with no time to save anything, everything that sync read is read again.
func TestSimklListStoppedWhileAdding(t *testing.T) {
	for _, died := range []bool{false, true} {
		t.Run(fmt.Sprintf("died=%t", died), func(t *testing.T) {
			e := setup(t)
			f := &simklKinds{stamps: map[string]string{"movies": "2026-12-01T00:00:00Z"}, items: map[string]string{"movies": `{"movies":[` + harbour + `,` + orchard + `,` + meridian + `]}`}}
			l := simklList(t, e, f, "movie")
			ctx, stop := context.WithCancel(context.Background())
			defer stop()
			n := 0
			md := &downAtFirst{Provider: e.svc.Metadata, asked: func() {
				if n++; n == 2 && died {
					panic("cut off")
				} else if n == 2 {
					stop()
				}
			}}
			e.svc.Metadata = md
			func() {
				defer func() { _ = recover() }()
				_, _ = e.svc.Sync(ctx, l.ID, domain.System)
			}()
			first, ok := titles(t, e.s)["Paper Harbour"]
			if !ok || len(titles(t, e.s)) != 1 {
				t.Fatalf("added before the stop: %+v", titles(t, e.s))
			}
			ctx = context.Background()
			if !died {
				if got := kept(e, l, "movies"); len(got) != 2 || got[0].Tries != 0 || got[1].Tries != 0 {
					t.Fatalf("a stop counted as a try, or lost a title: %+v", got)
				}
				if _, err := e.svc.Library.Remove(ctx, first.ID, library.RemoveChoice{}, true, domain.System); err != nil {
					t.Fatal(err)
				}
			}
			if got, _ := GetOutsideList(ctx, e.s.Read(), l.ID); !due(got, now) {
				t.Fatal("the list is not read again after the restart")
			}
			md.asked = nil
			if res, err := e.svc.Sync(ctx, l.ID, domain.System); err != nil || res.Added != 2 || res.Failed != 0 {
				t.Fatalf("next sync: %+v %v", res, err)
			}
			if id, err := library.TitleByTMDB(ctx, e.s.Read(), "900002"); err != nil || (id != 0) != died {
				t.Fatalf("Paper Harbour after the next sync: %d %v", id, err)
			}
			f.took()
			if res, err := e.svc.Sync(ctx, l.ID, domain.System); err != nil || res.Found != 0 || len(f.took()) != 0 {
				t.Fatalf("read again with nothing left: %+v %v", res, err)
			}
		})
	}
}

// While Simkl says a kind is not there, its failed titles and its stamp stay
// as they are, and the other kind is still read.
func TestSimklListKeepsFailedTitlesWhileAKindIsNotThere(t *testing.T) {
	e, _ := showEnv(t)
	ctx := context.Background()
	f := &simklKinds{stamps: map[string]string{"tv_shows": "2026-12-01T00:00:00Z", "anime": "2026-12-01T00:00:00Z"},
		items: map[string]string{
			"shows": `{"shows":[{"show":{"title":"Nobody Knows","ids":{"tmdb":"799999"}}}]}`,
			"anime": `{"anime":[]}`,
		}}
	l := simklList(t, e, f, "show")
	if res, err := e.svc.Sync(ctx, l.ID, domain.System); err != nil || res.Failed != 1 {
		t.Fatalf("first read: %+v %v", res, err)
	}
	f.gone = map[string]bool{"shows": true}
	f.stamps["tv_shows"], f.stamps["anime"] = "2026-12-05T00:00:00Z", "2026-12-05T00:00:00Z"
	f.items["anime"] = `{"anime":[{"show":{"title":"Ferry Lights","ids":{"tmdb":"700001"}}}]}`
	if res, err := e.svc.Sync(ctx, l.ID, domain.System); err != nil || res.Added != 1 || res.Failed != 0 {
		t.Fatalf("shows not there: %+v %v", res, err)
	}
	if got := kept(e, l, "shows"); len(got) != 1 || got[0].Tries != 1 {
		t.Fatalf("shows not there: kept %+v", got)
	}
	if got := e.svc.SimklAuth.Seen(ctx, 2, simklKey(l, "shows")); got != "2026-12-01T00:00:00Z" {
		t.Fatalf("shows not there, but marked read: %q", got)
	}
}

// A list read by a version that kept no failed titles is not read whole
// again, so nothing people removed since comes back.
func TestSimklListReadBeforeFailedTitlesWereKept(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	f := &simklKinds{stamps: map[string]string{"movies": "2026-12-01T00:00:00Z"}, items: map[string]string{"movies": `{"movies":[` + orchard + `]}`}}
	l := simklList(t, e, f, "movie")
	if err := e.svc.SimklAuth.Mark(ctx, 2, map[string]any{simklKey(l, "movies"): "2026-12-01T00:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	if res, err := e.svc.Sync(ctx, l.ID, domain.System); err != nil || res.Found != 0 || len(f.took()) != 0 || len(titles(t, e.s)) != 0 {
		t.Fatalf("after the update: %+v %v", res, err)
	}
}

// Failed titles belong to the status they were read from: while the list
// reads another one they wait, and nothing of it is mixed in.
func TestSimklListFailedTitlesStayWithTheirStatus(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	f := &simklKinds{stamps: map[string]string{"movies": "2026-12-01T00:00:00Z"}, items: map[string]string{"movies": `{"movies":[` + nobody + `]}`}}
	l := simklList(t, e, f, "movie")
	if res, err := e.svc.Sync(ctx, l.ID, domain.System); err != nil || res.Failed != 1 {
		t.Fatalf("first read: %+v %v", res, err)
	}
	// Changed while a sync still adds: the old status keeps what is its own.
	moved, err := EditOutsideList(ctx, e.s, l.ID, OutsideListInput{Name: "Ana's", Kind: ListSimkl, Ref: "completed"}, domain.Actor{Kind: "user", ID: 2})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.svc.keepSimkl(ctx, l, map[string]string{simklKey(l, "movies"): "s"}, []entry{{tmdb: "1", name: "It's a \"quote\"", read: simklKey(l, "movies")}}); err != nil {
		t.Fatal(err)
	}
	if got := kept(e, l, "movies"); len(got) != 1 || got[0] != (simklFailed{TMDB: "1", Name: "It's a \"quote\"", Tries: 1}) {
		t.Fatalf("the old status: %+v", got)
	}
	if got := kept(e, moved, "movies"); len(got) != 0 {
		t.Fatalf("the new status took over %+v", got)
	}
}

// Someone who signed out of Simkl while their list was adding keeps no
// stamp: the account they sign in with next is read whole.
func TestSimklListSignedOutWhileAdding(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	f := &simklKinds{stamps: map[string]string{"movies": "2026-12-01T00:00:00Z"}, items: map[string]string{"movies": `{"movies":[` + orchard + `]}`}}
	l := simklList(t, e, f, "movie")
	e.svc.Metadata = &downAtFirst{Provider: e.svc.Metadata, asked: func() {
		if err := e.svc.SimklAuth.SignOut(ctx, 2); err != nil {
			t.Error(err)
		}
	}}
	if res, err := e.svc.Sync(ctx, l.ID, domain.System); err != nil || res.Added != 1 {
		t.Fatalf("sync: %+v %v", res, err)
	}
	if got := e.svc.SimklAuth.Seen(ctx, 2, simklKey(l, "movies")); got != "" {
		t.Fatalf("marked read after the sign-out: %q", got)
	}
}

// Two syncs of one list at once add each title once and leave none behind.
func TestSimklListTwoSyncsAtOnce(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	f := &simklKinds{stamps: map[string]string{"movies": "2026-12-01T00:00:00Z"}, items: map[string]string{"movies": `{"movies":[` + harbour + `,` + orchard + `,` + meridian + `]}`}}
	l := simklList(t, e, f, "movie")
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			if res, err := e.svc.Sync(ctx, l.ID, domain.System); err != nil || res.Failed != 0 {
				t.Errorf("sync: %+v %v", res, err)
			}
		})
	}
	wg.Wait()
	if len(titles(t, e.s)) != 3 || len(kept(e, l, "movies")) != 0 {
		t.Fatalf("in the Library %d, left %+v", len(titles(t, e.s)), kept(e, l, "movies"))
	}
	f.took()
	if res, err := e.svc.Sync(ctx, l.ID, domain.System); err != nil || res.Found != 0 || len(f.took()) != 0 {
		t.Fatalf("read again: %+v %v", res, err)
	}
}

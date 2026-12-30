package updates_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/updates"
	"github.com/HolyArrs/holyarrs/app/backend/internal/updates/signtest"
)

// nowWorld is an install whose signed list offers 1.3.0, with the extra fields
// given. Nothing is downloaded yet and the mode is Off, as on a new install.
type nowWorld struct {
	*world
	in       *updates.Installer
	rel      *release
	v        *volume
	k        signtest.Key
	srv      *listServer
	files    string
	restarts *atomic.Int32
	told     chan updates.Progress
}

func newNow(t *testing.T, extra string) nowWorld {
	t.Helper()
	w, k, srv, _ := listWorld(t)
	v := newVolume(t)
	rel := newRelease(t, k, strings.Repeat("program ", 40_000))
	n, told, unused := &atomic.Int32{}, make(chan updates.Progress, 4), 0
	in := v.installer(&unused)
	in.Restart = func() { n.Add(1) }
	in.Version, in.Keys = "v1.1.0", []updates.PublicKey{k.Pub}
	host, err := url.Parse(rel.srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	in.Client = &http.Client{Transport: releaseHost{host}}
	in.Announce = func(p updates.Progress) { told <- p }
	w.e.Installer = in
	if !w.e.CanInstall() {
		t.Skip("this system cannot install updates in the app")
	}
	file := rel.channel("").Files[updates.Platform()]
	files := fmt.Sprintf(`,"files":{%q:{"url":"https://github.com/HolyArrs/HolyArrs/releases/download/1.3.0/holyarrs","size":%d,"sha256":%q}}`, updates.Platform(), file.Size, file.SHA256)
	srv.set(k, 3, "v1.3.0", extra+files)
	return nowWorld{w, in, rel, v, k, srv, files, n, told}
}

func (w nowWorld) press(t *testing.T) (int, updates.InstallView) { t.Helper(); return w.send(t, "") }

func (w nowWorld) send(t *testing.T, body string) (int, updates.InstallView) {
	t.Helper()
	m := http.NewServeMux()
	(&updates.Handlers{Checker: w.e}).Routes(m)
	rec := httptest.NewRecorder()
	m.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/app/update/install", strings.NewReader(body)))
	var v updates.InstallView
	_ = json.Unmarshal(rec.Body.Bytes(), &v)
	return rec.Code, v
}

func (w nowWorld) settled() bool { return !w.in.Installing() || w.restarts.Load() > 0 }

// The answer to a press already says an update runs, so the page follows it;
// before, it could still say "ready" and the page showed nothing at all.
func TestUpdateNowAnswersWithARunningUpdate(t *testing.T) {
	w := newNow(t, "")
	ctx := context.Background()
	if err := w.e.SetMode(ctx, updates.ModeAsk); err != nil {
		t.Fatal(err)
	}
	w.e.CheckUpdate(ctx)
	waitFor(t, "1.3.0 ready", func() bool { _, ok := w.in.Staged(); return ok })
	busy := make(chan struct{})
	w.in.IdleWait = 20 * time.Millisecond
	w.in.Busy = func() string { <-busy; return "" }
	code, v := w.press(t)
	if code != http.StatusAccepted || !v.Installing || v.Progress.Phase != updates.PhaseStarting || v.Progress.Version != "v1.3.0" {
		t.Fatalf("answered %d %+v", code, v)
	}
	// A second person pressing it follows the same update.
	if code, v = w.press(t); code != http.StatusAccepted || !v.Installing {
		t.Fatalf("second press answered %d %+v", code, v)
	}
	close(busy)
	waitFor(t, "restarting", w.settled)
	if w.restarts.Load() != 1 || len(w.told) != 1 {
		t.Fatalf("restarts %d, told %d times", w.restarts.Load(), len(w.told))
	}
	if p := <-w.told; p.Version != "v1.3.0" || p.Phase != updates.PhaseRestarting {
		t.Fatalf("told %+v", p)
	}
}

// Nothing downloaded yet, and Install updates is Off: a press gets it, checks
// it and installs it, with the bytes counted.
func TestUpdateNowDownloadsFirst(t *testing.T) {
	w := newNow(t, "")
	w.e.CheckUpdate(context.Background())
	if _, ok := w.in.Staged(); ok {
		t.Fatal("Off got a version ready by itself")
	}
	began, goOn := make(chan struct{}, 8), make(chan struct{})
	slow := w.in.Client.Transport.(releaseHost)
	w.in.Client = &http.Client{Transport: slowHost{slow, began, goOn}}
	code, v := w.press(t)
	if code != http.StatusAccepted || !v.Installing || v.Progress.Phase != updates.PhaseDownloading {
		t.Fatalf("answered %d %+v", code, v)
	}
	<-began
	close(goOn)
	waitFor(t, "restarting", w.settled)
	if w.restarts.Load() != 1 {
		t.Fatalf("restarts %d: %+v", w.restarts.Load(), w.in.Progress())
	}
}

// The count of a download never passes its size.
func TestDownloadCountsItsBytes(t *testing.T) {
	w := newNow(t, "")
	var at updates.Progress
	w.in.Check = func(context.Context, string, string) error { return nil }
	size := w.rel.channel("").Files[updates.Platform()].Size
	done := make(chan struct{})
	go func() {
		defer close(done)
		for w.in.Progress().Phase != updates.PhaseReady {
			if p := w.in.Progress(); p.Got > 0 {
				at = p
			}
		}
	}()
	if err := w.in.Prepare(context.Background(), emptyList, nil, nil, w.rel.channel("1.3.0")); err != nil {
		t.Fatal(err)
	}
	<-done
	if at.Got > size || at.Got > 0 && at.Size != size {
		t.Fatalf("counted %+v of %d", at, size)
	}
}

// Pressed while Ask me still downloads it: it installs when that is done, and
// it is not downloaded twice.
func TestUpdateNowDuringADownload(t *testing.T) {
	w := newNow(t, "")
	ctx := context.Background()
	if err := w.e.SetMode(ctx, updates.ModeAsk); err != nil {
		t.Fatal(err)
	}
	began, goOn := make(chan struct{}, 8), make(chan struct{})
	w.in.Client = &http.Client{Transport: slowHost{w.in.Client.Transport.(releaseHost), began, goOn}}
	w.e.CheckUpdate(ctx)
	<-began
	if w.in.Installing() {
		t.Fatal("a download by itself is no update")
	}
	if code, v := w.press(t); code != http.StatusAccepted || !v.Installing {
		t.Fatalf("answered %d %+v", code, v)
	}
	close(goOn)
	waitFor(t, "restarting", w.settled)
	if w.restarts.Load() != 1 || w.rel.hits.Load() != 2 {
		t.Fatalf("restarts %d, %d requests: %+v", w.restarts.Load(), w.rel.hits.Load(), w.in.Progress())
	}
}

// Every reason not to update ends on "failed" with that reason, never on a
// step that goes on for ever, and a later press may try again.
func TestUpdateNowSaysWhyNot(t *testing.T) {
	for name, c := range map[string]struct {
		extra string
		spoil func(w nowWorld)
		says  string
	}{
		"bad signature": {spoil: func(w nowWorld) { w.rel.sig = []byte("no") }, says: "not signed"},
		"changed file":  {spoil: func(w nowWorld) { w.rel.body[0] ^= 1 }, says: "does not match"},
		"no network":    {spoil: func(w nowWorld) { w.rel.srv.Close() }, says: "did not answer"},
		"held back":     {extra: `,"hold":true`, says: "from the app yet"},
		"new image":     {extra: `,"image_required":true`, says: "new image"},
		"your data":     {spoil: func(w nowWorld) { w.in.Check = func(context.Context, string, string) error { return errors.New("no") } }, says: "could not open your data"},
		"still busy":    {spoil: func(w nowWorld) { w.in.IdleWait, w.in.Busy = time.Millisecond, func() string { return "2 imports" } }, says: "still busy with 2 imports"},
		"no copy":       {extra: `,"migrates":true`, spoil: func(w nowWorld) { w.in.Snapshot = func(string) error { return errors.New("disk full") } }, says: "nothing was changed"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newNow(t, c.extra)
			if c.spoil != nil {
				c.spoil(w)
			}
			if code, _ := w.press(t); code != http.StatusAccepted {
				t.Fatalf("answered %d", code)
			}
			waitFor(t, "an end", func() bool { return !w.in.Installing() })
			if p := w.in.Progress(); p.Phase != updates.PhaseFailed || !strings.Contains(p.Message, c.says) {
				t.Fatalf("ended on %+v", p)
			}
			if w.restarts.Load() != 0 || len(w.told) != 0 {
				t.Fatal("restarted anyway")
			}
			if code, v := w.press(t); code != http.StatusAccepted || !v.Installing && v.Progress.Phase != updates.PhaseFailed {
				t.Fatalf("second try answered %d %+v", code, v)
			}
			waitFor(t, "the second end", func() bool { return !w.in.Installing() })
		})
	}
}

// A release nobody can go back from is got ready, and waits for a yes to that.
func TestUpdateNowAsksBeforeOneWay(t *testing.T) {
	w := newNow(t, `,"one_way":true`)
	w.press(t)
	waitFor(t, "ready", func() bool { _, ok := w.in.Staged(); return ok && !w.in.Installing() })
	time.Sleep(50 * time.Millisecond)
	if w.restarts.Load() != 0 || w.in.Progress().Phase != updates.PhaseReady {
		t.Fatalf("restarts %d: %+v", w.restarts.Load(), w.in.Progress())
	}
	// The server itself wants the yes, whatever a page knew or forgot to ask.
	if code, v := w.press(t); code != http.StatusConflict || !v.OneWay || w.in.Installing() {
		t.Fatalf("without a yes: %d %+v", code, v)
	}
	if code, _ := w.send(t, `{"one_way":true}`); code != http.StatusAccepted {
		t.Fatalf("with a yes: %d", code)
	}
	waitFor(t, "restarting", w.settled)
	if w.restarts.Load() != 1 {
		t.Fatalf("restarts %d", w.restarts.Load())
	}
}

// Nothing is asked of any server while the check is off, offline or locked.
func TestUpdateNowStaysOff(t *testing.T) {
	for name, set := range map[string]func(t *testing.T, w nowWorld){
		"check off": func(t *testing.T, w nowWorld) {
			if err := w.e.SetCheckOn(context.Background(), false); err != nil {
				t.Fatal(err)
			}
		},
		"locked off": func(t *testing.T, _ nowWorld) { t.Setenv("HOLYARRS_UPDATES", "off") },
	} {
		t.Run(name, func(t *testing.T) {
			w := newNow(t, "")
			set(t, w)
			if code, _ := w.press(t); code != http.StatusConflict {
				t.Fatalf("answered %d", code)
			}
			if w.in.Installing() || w.rel.hits.Load() != 0 {
				t.Fatal("started anyway")
			}
		})
	}
}

// The person's own feed and the signed list must name the same version.
func TestUpdateNowFollowsTheOwnFeed(t *testing.T) {
	w := newNow(t, "")
	f := newFeed(t)
	f.body = "1.2.0\n"
	w.ownFeed(t, f)
	w.press(t)
	waitFor(t, "an end", func() bool { return !w.in.Installing() })
	if p := w.in.Progress(); p.Phase != updates.PhaseFailed || w.rel.hits.Load() != 0 {
		t.Fatalf("ended on %+v", p)
	}
	f.body = "1.3.0\n"
	w.press(t)
	waitFor(t, "restarting", w.settled)
	if w.restarts.Load() != 1 {
		t.Fatalf("restarts %d: %+v", w.restarts.Load(), w.in.Progress())
	}
}

// A version this install went back from: Automatic leaves it alone, a person
// who presses Update gets it, and the launcher then starts it.
func TestUpdateNowAfterGoingBack(t *testing.T) {
	for name, c := range map[string]struct {
		chosen bool
		says   string
	}{"chosen": {true, "chosen"}, "did not start": {false, "failed"}} {
		t.Run(name, func(t *testing.T) {
			w := newNow(t, `,"auto_update_safe":true`)
			ctx := context.Background()
			w.v.set("skip.json", []string{"v1.3.0"})
			w.v.set("status.json", updates.LaunchStatus{Rollback: "v1.3.0 -> v1.1.0", Chosen: c.chosen, Left: "v1.3.0", To: "v1.1.0"})
			if err := w.e.SetMode(ctx, updates.ModeAuto); err != nil {
				t.Fatal(err)
			}
			if i := w.e.CheckUpdate(ctx); !i.Newer {
				t.Fatalf("no longer said to be newer: %+v", i)
			}
			time.Sleep(100 * time.Millisecond)
			if w.rel.hits.Load() != 0 || w.restarts.Load() != 0 {
				t.Fatal("Automatic took a version that was left")
			}
			h := &updates.Handlers{Checker: w.e}
			if got := h.View(ctx).Skipped; got != c.says {
				t.Fatalf("says %q, want %q", got, c.says)
			}
			// It stops before the switch: Automatic still leaves it alone.
			w.in.IdleWait, w.in.Busy = time.Millisecond, func() string { return "2 imports" }
			w.press(t)
			waitFor(t, "an end", func() bool { return !w.in.Installing() })
			w.e.CheckUpdate(ctx)
			time.Sleep(100 * time.Millisecond)
			if h.View(ctx).Skipped != c.says || w.restarts.Load() != 0 {
				t.Fatal("a stopped update took it off the list")
			}
			w.in.Busy = nil
			w.press(t)
			waitFor(t, "restarting", w.settled)
			if w.restarts.Load() != 1 {
				t.Fatalf("restarts %d: %+v", w.restarts.Load(), w.in.Progress())
			}
			l := w.v.launcher()
			l.ImageVersion, l.Keys = "v1.1.0", w.in.Keys
			if cur, ok := l.Pick(); !ok || cur.Version != "v1.3.0" {
				t.Fatalf("launcher picked %+v %v", cur, ok)
			}
		})
	}
}

// A withdrawn version stays impossible, also for a person.
func TestUpdateNowNeverTakesAWithdrawnVersion(t *testing.T) {
	w := newNow(t, "")
	w.v.set("skip.json", []string{"v1.3.0"})
	n := 0
	in := w.v.installer(&n)
	if err := in.Prepare(context.Background(), &updates.List{Revoked: []string{"1.3.0"}}, nil, nil, w.rel.channel("1.3.0")); err == nil || !strings.Contains(err.Error(), "withdrawn") {
		t.Fatalf("withdrawn: %v", err)
	}
}

// Right after the restart a page from before 1.4.16 hears that it still goes
// on, so it looks again and reloads. A newer page hears the truth.
func TestOldPagesReloadAfterTheRestart(t *testing.T) {
	w := newNow(t, "")
	read := func(m *http.ServeMux, q string) updates.InstallView {
		rec := httptest.NewRecorder()
		m.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/app/update/install"+q, nil))
		var v updates.InstallView
		if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	m := http.NewServeMux()
	(&updates.Handlers{Checker: w.e, ImageVersion: "v1.0.0"}).Routes(m)
	if v := read(m, ""); v.Running != "v1.1.0" || v.Progress.Phase != updates.PhaseIdle {
		t.Fatalf("the image's own version: %+v", v)
	}
	t.Setenv("HOLYARRS_FROM_VOLUME", "1")
	if v := read(m, ""); v.Running != "v1.0.0" || v.Progress.Phase != updates.PhaseRestarting {
		t.Fatalf("old page: %+v", v)
	}
	if v := read(m, "?page=1"); v.Running != "v1.1.0" || v.Progress.Phase != updates.PhaseIdle {
		t.Fatalf("new page: %+v", v)
	}
}

// With Install updates on Off, a version left ready by an update that stopped
// is forgotten at the next check, and the next press reads the signed list
// again: the version may be withdrawn since.
func TestStoppedUpdateIsNotKeptPastTheNextCheck(t *testing.T) {
	for _, own := range []bool{false, true} {
		t.Run(fmt.Sprintf("own feed %v", own), func(t *testing.T) {
			w := newNow(t, "")
			ctx := context.Background()
			if own {
				f := newFeed(t)
				f.body = "1.3.0\n"
				w.ownFeed(t, f)
			}
			w.in.IdleWait, w.in.Busy = time.Millisecond, func() string { return "2 imports" }
			w.press(t)
			waitFor(t, "an end", func() bool { return !w.in.Installing() })
			if _, ok := w.in.Staged(); !ok {
				t.Fatalf("not got ready: %+v", w.in.Progress())
			}
			w.srv.set(w.k, 4, "v1.3.0", `,"hold":true`)
			w.e.CheckUpdate(ctx)
			if c, ok := w.in.Staged(); ok {
				t.Fatalf("still ready: %+v", c)
			}
			w.in.Busy = nil
			w.press(t)
			waitFor(t, "an end", func() bool { return !w.in.Installing() })
			if w.restarts.Load() != 0 || !strings.Contains(w.in.Progress().Message, "from the app yet") {
				t.Fatalf("restarts %d: %+v", w.restarts.Load(), w.in.Progress())
			}
		})
	}
}

// Withdrawn while a press still downloads it: it is not installed.
func TestWithdrawnDuringTheDownloadIsNotInstalled(t *testing.T) {
	w := newNow(t, "")
	began, goOn := make(chan struct{}, 8), make(chan struct{})
	w.in.Client = &http.Client{Transport: slowHost{w.in.Client.Transport.(releaseHost), began, goOn}}
	w.press(t)
	<-began
	w.srv.set(w.k, 4, "v1.3.0", `,"hold":true`)
	w.e.CheckUpdate(context.Background())
	close(goOn)
	waitFor(t, "an end", func() bool { return !w.in.Installing() })
	if p := w.in.Progress(); w.restarts.Load() != 0 || p.Phase != updates.PhaseFailed || !strings.Contains(p.Message, "no longer offered") {
		t.Fatalf("restarts %d: %+v", w.restarts.Load(), p)
	}
}

// Ask me with the person's own feed: a version the signed list takes back, or
// replaces, is no longer ready, although that feed still names it.
func TestOwnFeedKeepsNoWithdrawnVersionReady(t *testing.T) {
	for name, next := range map[string]struct{ version, extra string }{
		"held":     {"v1.3.0", `,"hold":true`},
		"replaced": {"v1.2.0", ""},
	} {
		t.Run(name, func(t *testing.T) {
			w := newNow(t, "")
			ctx := context.Background()
			f := newFeed(t)
			f.body = "1.3.0\n"
			w.ownFeed(t, f)
			if err := w.e.SetMode(ctx, updates.ModeAsk); err != nil {
				t.Fatal(err)
			}
			w.e.CheckUpdate(ctx)
			waitFor(t, "1.3.0 ready", func() bool { _, ok := w.in.Staged(); return ok })
			w.srv.set(w.k, 4, next.version, next.extra)
			w.e.CheckUpdate(ctx)
			if _, ok := w.in.Staged(); ok {
				t.Fatal("still ready")
			}
		})
	}
}

// The own feed moves on while a version still downloads, and the signed list
// goes on offering that one: it is not got ready.
func TestOwnFeedMovesOnDuringADownload(t *testing.T) {
	w := newNow(t, "")
	ctx := context.Background()
	f := newFeed(t)
	f.body = "1.3.0\n"
	w.ownFeed(t, f)
	if err := w.e.SetMode(ctx, updates.ModeAsk); err != nil {
		t.Fatal(err)
	}
	began, goOn := make(chan struct{}, 8), make(chan struct{})
	w.in.Client = &http.Client{Transport: slowHost{w.in.Client.Transport.(releaseHost), began, goOn}}
	w.e.CheckUpdate(ctx)
	<-began
	f.body = "1.2.0\n"
	w.e.CheckUpdate(ctx)
	close(goOn)
	waitFor(t, "the download dropped", func() bool { return w.in.Progress().Phase == updates.PhaseIdle })
	if _, ok := w.in.Staged(); ok {
		t.Fatal("got a version ready that the own feed left")
	}
}

// Automatic switched to Ask me while a version downloads: it is got ready, not
// installed.
func TestAutomaticSwitchedOffDuringTheDownload(t *testing.T) {
	for name, off := range map[string]func(w nowWorld, ctx context.Context) error{
		"to Ask me":         func(w nowWorld, ctx context.Context) error { return w.e.SetMode(ctx, updates.ModeAsk) },
		"no notices at all": func(w nowWorld, ctx context.Context) error { return w.e.SetCheckOn(ctx, false) },
	} {
		t.Run(name, func(t *testing.T) {
			w := newNow(t, `,"auto_update_safe":true`)
			ctx := context.Background()
			if err := w.e.SetMode(ctx, updates.ModeAuto); err != nil {
				t.Fatal(err)
			}
			began, goOn := make(chan struct{}, 8), make(chan struct{})
			w.in.Client = &http.Client{Transport: slowHost{w.in.Client.Transport.(releaseHost), began, goOn}}
			w.e.CheckUpdate(ctx)
			<-began
			if err := off(w, ctx); err != nil {
				t.Fatal(err)
			}
			close(goOn)
			waitFor(t, "ready", func() bool { _, ok := w.in.Staged(); return ok })
			time.Sleep(200 * time.Millisecond)
			if w.restarts.Load() != 0 || w.in.Installing() {
				t.Fatal("installed after Automatic was switched off")
			}
		})
	}
}

// The list names a newer version this install can't get: the one it replaces is
// no longer ready either, on Ask me and while it still downloads.
func TestReplacedVersionIsNoLongerReady(t *testing.T) {
	for _, during := range []bool{false, true} {
		t.Run(fmt.Sprintf("while downloading %v", during), func(t *testing.T) {
			w := newNow(t, "")
			ctx := context.Background()
			if err := w.e.SetMode(ctx, updates.ModeAsk); err != nil {
				t.Fatal(err)
			}
			began, goOn := make(chan struct{}, 8), make(chan struct{})
			w.in.Client = &http.Client{Transport: slowHost{w.in.Client.Transport.(releaseHost), began, goOn}}
			w.e.CheckUpdate(ctx)
			<-began
			if !during {
				close(goOn)
				waitFor(t, "1.3.0 ready", func() bool { _, ok := w.in.Staged(); return ok })
			}
			w.srv.set(w.k, 4, "v1.4.0", `,"image_required":true`)
			w.e.CheckUpdate(ctx)
			if during {
				close(goOn)
				waitFor(t, "the download dropped", func() bool { return w.in.Progress().Phase == updates.PhaseIdle })
			}
			if c, ok := w.in.Staged(); ok {
				t.Fatalf("still ready: %+v", c)
			}
		})
	}
}

// On Off with the person's own feed: withdrawn while their press downloads it.
func TestWithdrawnDuringAPressWithTheOwnFeed(t *testing.T) {
	w := newNow(t, "")
	f := newFeed(t)
	f.body = "1.3.0\n"
	w.ownFeed(t, f)
	began, goOn := make(chan struct{}, 8), make(chan struct{})
	w.in.Client = &http.Client{Transport: slowHost{w.in.Client.Transport.(releaseHost), began, goOn}}
	w.press(t)
	<-began
	w.srv.set(w.k, 4, "v1.3.0", `,"hold":true`)
	w.e.CheckUpdate(context.Background())
	close(goOn)
	waitFor(t, "an end", func() bool { return !w.in.Installing() })
	if p := w.in.Progress(); w.restarts.Load() != 0 || p.Phase != updates.PhaseFailed {
		t.Fatalf("restarts %d: %+v", w.restarts.Load(), p)
	}
}

// A new version that never answers the look at the data ends the update.
func TestHangingCheckOfTheNewVersionEnds(t *testing.T) {
	defer updates.SetDryRunTimeout(50 * time.Millisecond)()
	w := newNow(t, "")
	w.in.Check = func(ctx context.Context, _, _ string) error { <-ctx.Done(); return ctx.Err() }
	w.press(t)
	waitFor(t, "an end", func() bool { return !w.in.Installing() })
	if p := w.in.Progress(); p.Phase != updates.PhaseFailed || w.restarts.Load() != 0 {
		t.Fatalf("ended on %+v", p)
	}
}

// The same version, listed again as one nobody can go back from: a copy got
// ready before, or on its way, needs the yes too.
func TestOneWaySaidLater(t *testing.T) {
	for _, during := range []bool{false, true} {
		t.Run(fmt.Sprintf("while downloading %v", during), func(t *testing.T) {
			w := newNow(t, "")
			ctx := context.Background()
			if err := w.e.SetMode(ctx, updates.ModeAsk); err != nil {
				t.Fatal(err)
			}
			began, goOn := make(chan struct{}, 8), make(chan struct{})
			w.in.Client = &http.Client{Transport: slowHost{w.in.Client.Transport.(releaseHost), began, goOn}}
			w.e.CheckUpdate(ctx)
			<-began
			ready := func() bool { _, ok := w.in.Staged(); return ok }
			if !during {
				close(goOn)
				waitFor(t, "ready", ready)
			}
			w.srv.set(w.k, 4, "v1.3.0", w.files+`,"one_way":true`)
			w.e.CheckUpdate(ctx)
			if during {
				close(goOn)
				waitFor(t, "ready", ready)
			}
			if code, v := w.press(t); code != http.StatusConflict || !v.OneWay || w.in.Installing() {
				t.Fatalf("installed without a yes: %d %+v", code, v)
			}
		})
	}
}

// The same while a person's press downloads it on Off.
func TestOneWaySaidDuringAPressOnOff(t *testing.T) {
	w := newNow(t, "")
	began, goOn := make(chan struct{}, 8), make(chan struct{})
	w.in.Client = &http.Client{Transport: slowHost{w.in.Client.Transport.(releaseHost), began, goOn}}
	w.press(t)
	<-began
	w.srv.set(w.k, 4, "v1.3.0", w.files+`,"one_way":true`)
	w.e.CheckUpdate(context.Background())
	close(goOn)
	waitFor(t, "ready, not installed", func() bool { _, ok := w.in.Staged(); return ok && !w.in.Installing() })
	if w.restarts.Load() != 0 {
		t.Fatal("installed without a yes")
	}
}

// Withdrawn, or found to be one nobody can go back from, while the update waits
// for an import: it stops before it touches the copy going back needs, and Try
// again does not find it ready. Also when a person pressed Update on Off.
func TestTakenBackWhileWaitingForAnImport(t *testing.T) {
	for name, extra := range map[string]string{"withdrawn": `,"hold":true`, "one way": `,"one_way":true`} {
		for _, mode := range []string{updates.ModeOff, updates.ModeAsk, "ask, and the import never ends"} {
			t.Run(name+", "+mode, func(t *testing.T) {
				mode, endless := strings.CutSuffix(mode, ", and the import never ends")
				w := newNow(t, `,"migrates":true`)
				ctx := context.Background()
				if err := w.e.SetMode(ctx, mode); err != nil {
					t.Fatal(err)
				}
				copies := 0
				w.in.Snapshot = func(string) error { copies++; return nil }
				asked, imported := make(chan struct{}, 1), make(chan struct{})
				w.in.Busy = func() string {
					select {
					case asked <- struct{}{}:
					default:
					}
					<-imported
					if endless {
						return "2 imports"
					}
					return ""
				}
				w.in.IdleWait = time.Millisecond
				w.press(t)
				<-asked
				w.srv.set(w.k, 4, "v1.3.0", w.files+extra)
				w.e.CheckUpdate(ctx)
				close(imported)
				waitFor(t, "an end", func() bool { return !w.in.Installing() })
				if _, ok := w.in.Staged(); ok || copies != 0 || w.restarts.Load() != 0 || w.in.Progress().Phase != updates.PhaseFailed {
					t.Fatalf("ready %v, copies %d, restarts %d: %+v", ok, copies, w.restarts.Load(), w.in.Progress())
				}
			})
		}
	}
}

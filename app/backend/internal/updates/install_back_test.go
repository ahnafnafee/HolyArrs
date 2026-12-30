package updates_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/updates"
)

// wentBack is a 1.3.0 installed in the app over 1.2.0 on data that 1.2.0
// reads up to version 232, with one backup from before the update.
type wentBack struct {
	*volume
	in       *updates.Installer
	restarts chan struct{}
	backup   *updates.Backup

	mu     sync.Mutex
	asked  []string // "<version folder> <data folder>" per question
	put    []string // backups put in place
	reads  error    // what the older version says about the data now
	readsB error    // and about the backup
	putErr error
	late   error // putting it in place fails after the older version read it
}

var updatedAt = time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC)

func newWentBack(t *testing.T) *wentBack {
	t.Setenv("HOLYARRS_FROM_VOLUME", "1")
	t.Setenv("HOLYARRS_IMAGE_VERSION", "1.1.4")
	t.Setenv("HOLYARRS_IMAGE_BIN", "/image/holyarrs")
	w := &wentBack{volume: newVolume(t), restarts: make(chan struct{}, 4), backup: &updates.Backup{Name: "before.zip", To: "1.3.0", At: updatedAt},
		reads: &updates.DataTooNew{Main: 232}}
	w.set("previous.json", w.install("1.2.0", "previous"))
	w.set("current.json", w.install("1.3.0", "current"))
	n := 0
	in := w.installer(&n)
	in.Version = "1.3.0"
	in.Restart = func() { w.restarts <- struct{}{} }
	in.Check = func(ctx context.Context, bin, dir string) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		w.mu.Lock()
		defer w.mu.Unlock()
		w.asked = append(w.asked, filepath.Base(filepath.Dir(bin))+" "+filepath.Base(dir))
		if dir == w.cfg {
			return w.reads
		}
		return w.readsB
	}
	in.BackupFor = func(main, events int) (*updates.Backup, error) {
		if main != 232 || events != 0 {
			t.Errorf("looked for a backup up to %d and %d", main, events)
		}
		return w.backup, nil
	}
	in.PutBack = func(name string, reads func(string) error) error {
		if w.putErr != nil {
			return w.putErr
		}
		if err := reads(filepath.Join(w.cfg, "unpacked")); err != nil {
			return err
		}
		if w.late != nil {
			return w.late
		}
		w.mu.Lock()
		defer w.mu.Unlock()
		w.put = append(w.put, name)
		return nil
	}
	w.in = in
	return w
}

// untouched says nothing on the volume points to going back.
func (w *wentBack) untouched(t *testing.T) {
	t.Helper()
	if w.exists("skip.json") || w.exists("go-back.json") || len(w.restarts) != 0 || len(w.put) != 0 {
		t.Fatalf("changed something: skip %v, marker %v, restarts %d, put back %v", w.exists("skip.json"), w.exists("go-back.json"), len(w.restarts), w.put)
	}
}

func (w *wentBack) restarted(t *testing.T) {
	t.Helper()
	select {
	case <-w.restarts:
	case <-time.After(5 * time.Second):
		t.Fatalf("never restarted: %+v", w.in.Progress())
	}
}

// failed waits for going back to give up and says why.
func (w *wentBack) failed(t *testing.T) updates.Progress {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if p := w.in.Progress(); p.Phase == updates.PhaseFailed {
			return p
		}
	}
	t.Fatalf("never gave up: %+v", w.in.Progress())
	return updates.Progress{}
}

// A page that closed while the older version was asked is no yes from it.
func TestGoBackAsksOnWithoutThePage(t *testing.T) {
	w := newWentBack(t)
	ctx, gone := context.WithCancel(context.Background())
	gone()
	if old, err := w.in.BackNeeds(ctx); err != nil || old == nil {
		t.Fatalf("needs %+v, %v", old, err)
	}
}

// The older version is asked first; its data comes back before it starts.
func TestGoBackBringsTheOlderDataAlong(t *testing.T) {
	w := newWentBack(t)
	ctx := context.Background()
	old, err := w.in.BackNeeds(ctx)
	if err != nil || old == nil || !old.At.Equal(updatedAt) {
		t.Fatalf("needs %+v, %v", old, err)
	}
	w.untouched(t)
	if err := w.in.GoBack(ctx, old); err != nil {
		t.Fatal(err)
	}
	w.restarted(t)
	if len(w.put) != 1 || w.put[0] != "before.zip" {
		t.Fatalf("put back %v", w.put)
	}
	if got := strings.Join(w.asked, ", "); got != "1.2.0 "+filepath.Base(w.cfg)+", 1.2.0 unpacked" {
		t.Fatalf("asked %s", got)
	}
	if p := w.in.Progress(); p.Phase != updates.PhaseRestarting || !p.Back {
		t.Fatalf("progress %+v", p)
	}
	// A second click while it restarts changes nothing.
	if err := w.in.GoBack(ctx, old); err != nil {
		t.Fatal(err)
	}
	if len(w.put) != 1 || len(w.restarts) != 0 {
		t.Fatalf("went back twice: %v", w.put)
	}
	if cur, ok := w.launcher().Pick(); !ok || cur.Version != "1.2.0" {
		t.Fatalf("then runs %v %v", cur, ok)
	}
}

// Data the older version reads stays as it is, and so it does when that
// version cannot be asked: a version that misbehaves can always be left.
func TestGoBackLeavesReadableDataAlone(t *testing.T) {
	for name, says := range map[string]error{"reads it": nil, "cannot be asked": errors.New("permission denied")} {
		t.Run(name, func(t *testing.T) {
			w := newWentBack(t)
			w.reads = says
			old, err := w.in.BackNeeds(context.Background())
			if old != nil || err != nil {
				t.Fatalf("needs %+v, %v", old, err)
			}
			if err := w.in.GoBack(context.Background(), nil); err != nil {
				t.Fatal(err)
			}
			w.restarted(t)
			if len(w.put) != 0 {
				t.Fatalf("put back %v", w.put)
			}
		})
	}
}

// With no backup from before the update being left, the running version
// stays: one from before an earlier update is far too old.
func TestGoBackStaysWithoutABackup(t *testing.T) {
	for name, kept := range map[string]*updates.Backup{
		"none":                             nil,
		"the one of the update to 1.2.0":   {Name: "older.zip", To: "1.2.0", At: updatedAt},
		"the one of an update before that": {Name: "older.zip", To: "1.1.9", At: updatedAt},
		"the one of an update left before": {Name: "older.zip", To: "1.2.9", At: updatedAt},
		"one that does not say":            {Name: "older.zip", At: updatedAt},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWentBack(t)
			w.backup = kept
			if old, err := w.in.BackNeeds(context.Background()); err == nil || old != nil || !strings.Contains(err.Error(), "no copy from before it is kept") {
				t.Fatalf("needs %+v, %v", old, err)
			}
			w.untouched(t)
		})
	}
}

// Back past two updates to the image's version, as the download in between is
// damaged, takes the backup from before the first one.
func TestGoBackPastTwoUpdates(t *testing.T) {
	w := newWentBack(t)
	writeFile(t, w.app("1.2.0/holyarrs"), "something else")
	w.backup.To = "1.2.0"
	if old, err := w.in.BackNeeds(context.Background()); err != nil || old != w.backup {
		t.Fatalf("needs %+v, %v", old, err)
	}
}

// A write at the wrong moment keeps the older version from reading the data
// once; that is no word on whether it can.
func TestGoBackAsksAgainWhenTheDataIsBusy(t *testing.T) {
	w := newWentBack(t)
	n := 0
	w.in.Check = func(context.Context, string, string) error {
		if n++; n == 1 {
			return errors.New("exit status 1: holyarrs.db: database is locked")
		}
		return w.reads
	}
	if old, err := w.in.BackNeeds(context.Background()); err != nil || old == nil || n != 2 {
		t.Fatalf("asked %d times: needs %+v, %v", n, old, err)
	}
}

// When the launcher cannot be told to skip this version, it would start again:
// on older data if that were put in place. So nothing changes.
func TestGoBackStaysWhenItCannotBeNoted(t *testing.T) {
	for name, old := range map[string]bool{"with older data": true, "the data stays": false} {
		t.Run(name, func(t *testing.T) {
			w := newWentBack(t)
			if err := os.MkdirAll(w.app("skip.json/x"), 0o750); err != nil {
				t.Fatal(err)
			}
			if old {
				if err := w.in.GoBack(context.Background(), w.backup); err != nil {
					t.Fatal(err)
				}
			} else if err := w.in.GoBack(context.Background(), nil); err == nil {
				t.Fatal("went back")
			}
			w.failed(t)
			if len(w.put) != 0 || len(w.restarts) != 0 {
				t.Fatalf("put back %v, restarts %d", w.put, len(w.restarts))
			}
		})
	}
}

// A backup that cannot go back changes nothing, says why, and can be tried again.
func TestGoBackStaysWhenTheBackupFails(t *testing.T) {
	for name, spoil := range map[string]func(w *wentBack) string{
		"no space": func(w *wentBack) string {
			w.putErr = errors.New("Not enough free space")
			return "Not enough free space"
		},
		"at the last step": func(w *wentBack) string {
			w.late = errors.New("rename failed")
			return "rename failed"
		},
		"not readable": func(w *wentBack) string {
			w.readsB = errors.New("exit status 1")
			return "the older version cannot read"
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWentBack(t)
			want := spoil(w)
			if err := w.in.GoBack(context.Background(), w.backup); err != nil {
				t.Fatal(err)
			}
			if p := w.failed(t); !p.Back || !strings.Contains(p.Message, want) {
				t.Fatalf("progress %+v", p)
			}
			if cur, ok := w.launcher().Pick(); !ok || cur.Version != "1.3.0" {
				t.Fatalf("then runs %v %v", cur, ok)
			}
			if len(w.put) != 0 || len(w.restarts) != 0 {
				t.Fatalf("put back %v, restarts %d", w.put, len(w.restarts))
			}
			w.putErr, w.readsB, w.late = nil, nil, nil
			if err := w.in.GoBack(context.Background(), w.backup); err != nil {
				t.Fatal(err)
			}
			w.restarted(t)
		})
	}
}

// An update being installed and going back never cross.
func TestGoBackWaitsForAnInstall(t *testing.T) {
	w := newWentBack(t)
	w.reads = nil
	rel := newRelease(t, w.key, "program 1.4.0")
	if err := w.in.Prepare(context.Background(), emptyList, nil, nil, rel.channel("1.4.0")); err != nil {
		t.Fatal(err)
	}
	busy, asked := make(chan struct{}), make(chan struct{}, 1)
	w.in.Busy = func() string {
		select {
		case asked <- struct{}{}:
		default:
		}
		<-busy
		return ""
	}
	done := make(chan error, 1)
	go func() { done <- w.in.Install(context.Background()) }()
	<-asked
	if err := w.in.GoBack(context.Background(), nil); err == nil || !strings.Contains(err.Error(), "being installed") {
		t.Fatalf("went back in the middle of an install: %v", err)
	}
	w.untouched(t)
	close(busy)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// The program asked is the one the launcher starts next: never a download it
// would refuse, nor one the image has caught up with.
func TestGoBackAsksTheVersionThatRunsNext(t *testing.T) {
	for name, change := range map[string]func(t *testing.T, w *wentBack){
		"no previous download":  func(_ *testing.T, w *wentBack) { _ = os.Remove(w.app("previous.json")) },
		"changed program":       func(t *testing.T, w *wentBack) { writeFile(t, w.app("1.2.0/holyarrs"), "something else") },
		"image as new as it is": func(t *testing.T, _ *wentBack) { t.Setenv("HOLYARRS_IMAGE_VERSION", "1.2.0") },
	} {
		t.Run(name, func(t *testing.T) {
			w := newWentBack(t)
			change(t, w)
			if _, err := w.in.BackNeeds(context.Background()); err != nil {
				t.Fatal(err)
			}
			if len(w.asked) != 1 || !strings.HasPrefix(w.asked[0], "image ") {
				t.Fatalf("asked %v, want the image's program", w.asked)
			}
		})
	}
}

// A real older program answers with an exit code and one line.
func TestGoBackReadsTheOlderVersionsAnswer(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell script")
	}
	for line, want := range map[string][2]int{
		updates.TooNewLine(database.MainFile, 240, 232): {232, 0},
		updates.TooNewLine(database.EventsFile, 5, 4):   {0, 4},
		"something else": {0, 0},
	} {
		w := newWentBack(t)
		_ = os.Remove(w.app("previous.json"))
		bin := filepath.Join(t.TempDir(), "holyarrs")
		writeFile(t, bin, "#!/bin/sh\necho starting\necho '"+line+"' >&2\nexit 3\n")
		if err := os.Chmod(bin, 0o700); err != nil { //nolint:gosec // a program has to be runnable
			t.Fatal(err)
		}
		t.Setenv("HOLYARRS_IMAGE_BIN", bin)
		w.in.Check = nil
		var got [2]int
		w.in.BackupFor = func(main, events int) (*updates.Backup, error) { got = [2]int{main, events}; return w.backup, nil }
		if old, err := w.in.BackNeeds(context.Background()); err != nil || old == nil {
			t.Fatalf("%s: needs %+v, %v", line, old, err)
		}
		if got != want {
			t.Fatalf("%s: read as %v, want %v", line, got, want)
		}
	}
}

// Over HTTP the owner is asked first, told the time the data goes back to,
// and nobody else can put older data in place. That holds for the launcher's
// own copy too, which goes back whatever the older version reads.
func TestGoBackOverHTTP(t *testing.T) {
	for name, own := range map[string]bool{"a backup": false, "the launcher's own copy": true} {
		t.Run(name, func(t *testing.T) {
			w := newWentBack(t)
			puts := 1
			if own {
				puts, w.reads = 0, nil
				mark := w.app(filepath.Join("dbcopy", "for"))
				writeFile(t, w.app(filepath.Join("dbcopy", database.MainFile)), "before")
				writeFile(t, mark, "1.3.0")
				if err := os.Chtimes(mark, updatedAt, updatedAt); err != nil {
					t.Fatal(err)
				}
			}
			mux := http.NewServeMux()
			(&updates.Handlers{Checker: &updates.Checker{Store: newWorld(t).s, Version: "1.3.0", Installer: w.in}}).Routes(mux)
			owner := webserver.Caller{UserID: 1, Role: webserver.RoleOwner, Via: "session", LocalRecent: true}
			post := func(who webserver.Caller, body string) (int, map[string]any) {
				t.Helper()
				r := httptest.NewRequest("POST", "/api/v1/app/update/go-back", strings.NewReader(body))
				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, r.WithContext(webserver.ContextWith(r.Context(), who)))
				var got map[string]any
				if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
					t.Fatalf("%s: %v", rec.Body, err)
				}
				return rec.Code, got
			}
			if code, got := post(owner, ""); code != 409 || got["data_from"] != "2026-12-01T09:30:00Z" {
				t.Fatalf("not asked first: %d %v", code, got)
			}
			if code, _ := post(owner, `{"data": "yes"}`); code != 400 {
				t.Fatalf("bad input: %d", code)
			}
			admin, local := owner, owner
			admin.Role, local.Via = webserver.RoleAdmin, "local"
			for who, c := range map[string]webserver.Caller{"an admin": admin, "the local network": local} {
				for _, body := range []string{"", `{"data": true}`} {
					if code, got := post(c, body); code != 403 {
						t.Fatalf("%s may put older data back: %d %v", who, code, got)
					}
				}
			}
			stale := owner
			stale.LocalRecent = false
			if code, got := post(stale, `{"data": true}`); code != 403 || got["code"] != "reauth" {
				t.Fatalf("no password asked for: %d %v", code, got)
			}
			w.untouched(t)
			code, got := post(owner, `{"data": true}`)
			if p, _ := got["progress"].(map[string]any); code != 202 || p["back"] != true || (p["phase"] != updates.PhaseCopying && p["phase"] != updates.PhaseRestarting) {
				t.Fatalf("agreed: %d %v", code, got)
			}
			w.restarted(t)
			if len(w.put) != puts {
				t.Fatalf("put back %v", w.put)
			}
		})
	}
}

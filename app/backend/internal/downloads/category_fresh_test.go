package downloads

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// guardedClient is a stand-in for one Downloader kind that refuses removals
// by category.
type guardedClient struct {
	d    domain.Downloader
	pass string
	ids  int // how long its ids are, 40 when unset
	put  func(id, category string)
	has  func(id string) bool
}

func guardedClients(t *testing.T) map[string]func(t *testing.T) guardedClient {
	t.Helper()
	aria := func(adapter string) func(t *testing.T) guardedClient {
		return func(t *testing.T) guardedClient {
			a2Fast(t)
			f := &fakeAria2{}
			u := startAria2(t, f)
			find := func(id string) int {
				for i, j := range f.jobs {
					if (j.hash == id || j.gid == id) && j.status != "removed" {
						return i
					}
				}
				return -1
			}
			ids := 40
			if adapter != "aria2" {
				ids = 16
			}
			return guardedClient{d: domain.Downloader{Adapter: adapter, URL: u}, ids: ids, has: func(id string) bool { return find(id) >= 0 },
				put: func(id, category string) {
					if i := find(id); i >= 0 {
						f.jobs = append(f.jobs[:i], f.jobs[i+1:]...)
					}
					j := &a2Job{status: "active", dir: "/data/downloads/complete/" + category, name: "a.mkv", total: 10}
					if adapter == "aria2" {
						j.hash = id
					} else {
						j.gid = id
					}
					f.put(j)
				}}
		}
	}
	return map[string]func(t *testing.T) guardedClient{
		"aria2":           aria("aria2"),
		"holyarrs-direct": aria("holyarrs-direct"),
		"deluge": func(t *testing.T) guardedClient {
			f := &fakeDeluge{connected: true}
			u := startDeluge(t, f)
			return guardedClient{d: domain.Downloader{Adapter: "deluge", URL: u}, pass: f.password,
				has: func(id string) bool { return f.torrents[id] != nil },
				put: func(id, category string) {
					f.torrents[id] = fakeDelugeTorrent("Downloading", 25)
					f.torrents[id]["label"] = category
				}}
		},
		"rtorrent": func(t *testing.T) guardedClient {
			f := &fakeRTorrent{}
			u := startRTorrent(t, f)
			return guardedClient{d: domain.Downloader{Adapter: "rtorrent", URL: u + "/RPC2"},
				has: func(id string) bool { return f.items[strings.ToUpper(id)] != nil },
				put: func(id, category string) {
					f.items[strings.ToUpper(id)] = &rtItem{name: "a.mkv", label: category, size: 10}
				}}
		},
		"transmission": func(t *testing.T) guardedClient {
			f := &fakeTransmission{token: "x", items: map[string]map[string]any{}}
			s := httptest.NewServer(f)
			t.Cleanup(s.Close)
			return guardedClient{d: domain.Downloader{Adapter: "transmission", URL: s.URL, Username: "task"}, pass: "<transmission-test-password>",
				has: func(id string) bool { return f.items[id] != nil },
				put: func(id, category string) {
					f.items[id] = map[string]any{"hashString": id, "name": "a.mkv", "labels": []string{category}, "status": 4}
				}}
		},
	}
}

// categoryRig is one guarded client behind a Manager.
type categoryRig struct {
	t *testing.T
	w *world
	m *Manager
	c guardedClient
	d int64
}

func newCategoryRig(t *testing.T, start func(t *testing.T) guardedClient) *categoryRig {
	w, m := setup(t)
	r := &categoryRig{t: t, w: w, m: m, c: start(t)}
	m.FromVault = func(context.Context, int64) (string, error) { return r.c.pass, nil }
	d := r.c.d
	secret := int64(1)
	d.Name, d.Protocol, d.SecretRef, d.AllowLocal, d.Writable, d.Category = "Client", "torrent", &secret, true, true, "holyarrs"
	r.d = w.addDownloader(t, &d)
	return r
}

func (r *categoryRig) id(digit string) string { return strings.Repeat(digit, cmp.Or(r.c.ids, 40)) }

func (r *categoryRig) exec(q string, args ...any) {
	r.t.Helper()
	if err := r.w.s.Write(context.Background(), func(tx *sql.Tx) error { _, err := tx.Exec(q, args...); return err }); err != nil {
		r.t.Fatal(err)
	}
}

func (r *categoryRig) row() domain.Downloader {
	r.t.Helper()
	var d domain.Downloader
	if err := database.Get(context.Background(), r.w.s.Read(), "downloaders", r.d, &d); err != nil {
		r.t.Fatal(err)
	}
	return d
}

// removed asks for one removal and reports whether the client let it go.
func (r *categoryRig) removed(id string) bool {
	r.t.Helper()
	if !r.c.has(id) {
		r.t.Fatalf("%s is not in the client", id)
	}
	err := r.m.ControlEngine(context.Background(), r.row(), func(e Engine) error { return e.Remove(context.Background(), id, false) })
	if gone := !r.c.has(id); gone != (err == nil) {
		r.t.Fatalf("%s gone %v, but the answer was %v", id, gone, err)
	}
	if err != nil && !strings.Contains(err.Error(), "categor") {
		r.t.Fatalf("%s: %v", id, err)
	}
	return err == nil
}

// A Version's new category counts right away, a torrent we sent with the old
// one stays removable, and no other app's torrent ever is.
func TestVersionCategoryChangeKeepsOwnRemovalsOnly(t *testing.T) {
	for name, start := range guardedClients(t) {
		t.Run(name, func(t *testing.T) {
			r := newCategoryRig(t, start)
			ours, oursNew, theirs, theirsOld := r.id("a"), r.id("b"), r.id("c"), r.id("d")
			r.c.put(theirs, "another-app")
			r.c.put(theirsOld, "movies-4k")
			r.c.put(oursNew, "movies-uhd")
			r.exec("UPDATE versions SET category = 'movies-4k'")
			if r.removed(theirs) { // makes the client with the old name
				t.Fatal("removed another app's torrent")
			}
			r.exec(`INSERT INTO downloads (downloader_id, release_id, external_id, state, category, started_by, created_at, updated_at, created_by, updated_by)
				VALUES (?, ?, ?, 'downloading', 'movies-4k', '{}', '2026-10-12T10:00:00Z', '2026-10-12T10:00:00Z', '{}', '{}')`, r.d, r.w.relID, strings.ToUpper(ours))
			r.exec("UPDATE versions SET category = 'movies-uhd'")
			if !r.removed(oursNew) {
				t.Error("the new category does not count until a restart")
			}
			for _, c := range []struct {
				set  string
				want bool
			}{
				{"state = 'downloading', removal_pending = NULL", true},
				{"state = 'finished', removal_pending = NULL", true},
				{"state = 'failed', removal_pending = NULL", true},
				{"state = 'cleaned', removal_pending = 1", true},
				{"state = 'cleaned', removal_pending = NULL", false},
				{"state = 'vanished', removal_pending = NULL", false},
				{"state = 'failed', removal_pending = NULL, category = ''", false},
				{"state = 'failed', removal_pending = NULL, category = 'movies-hd'", false}, // relabelled since by someone else
			} {
				r.exec("UPDATE downloads SET category = 'movies-4k'")
				r.exec("UPDATE downloads SET " + c.set)
				for _, restart := range []bool{false, true} {
					if restart {
						r.m.Forget(r.d)
					}
					r.c.put(ours, "movies-4k")
					if got := r.removed(ours); got != c.want {
						t.Errorf("ours in the old category, %s, restart %v: removed %v", c.set, restart, got)
					}
				}
			}
			// Our failed torrent does not make the rest of its old category ours.
			r.exec("UPDATE downloads SET state = 'failed', category = 'movies-4k'")
			for _, id := range []string{theirs, theirsOld} {
				if r.removed(id) {
					t.Errorf("removed another app's torrent %s", id)
				}
			}
			// Another Downloader's record says nothing about this one.
			other := r.w.addDownloader(t, &domain.Downloader{Name: "Other", Adapter: "deluge", Protocol: "torrent", URL: "http://192.0.2.1", Category: "holyarrs"})
			r.exec("UPDATE downloads SET downloader_id = ?", other)
			r.c.put(ours, "movies-4k")
			if r.removed(ours) {
				t.Error("removed a torrent another Downloader was sent")
			}
			// A name typed by mistake and put back is not kept.
			r.exec("UPDATE versions SET category = 'another-app'")
			r.c.put(oursNew, "holyarrs")
			if !r.removed(oursNew) {
				t.Error("the Downloader's own category is refused")
			}
			r.exec("UPDATE versions SET category = 'movies-uhd'")
			if r.removed(theirs) {
				t.Error("removed another app's torrent after its category was typed by mistake")
			}
		})
	}
}

// A client first made by a send, which carries the Version's category in place
// of the Downloader's, still knows the Downloader's own.
func TestEngineMadeByASendKeepsTheMainCategory(t *testing.T) {
	for name, start := range guardedClients(t) {
		t.Run(name, func(t *testing.T) {
			r := newCategoryRig(t, start)
			ours := r.id("a")
			r.exec("UPDATE versions SET category = 'movies-4k'")
			d := r.row()
			d.Category = "movies-4k"
			if _, err := r.m.engine(context.Background(), d); err != nil {
				t.Fatal(err)
			}
			r.c.put(ours, "holyarrs")
			if !r.removed(ours) {
				t.Error("the Downloader's own category is refused")
			}
		})
	}
}

// The client is made again, which signs in again, only when a category is new
// or gone: never for a download that starts or ends, a send, or an older copy.
func TestEngineIsMadeAgainOnlyForACategoryChange(t *testing.T) {
	w, m := setup(t)
	id := w.downloader(t, 1).ID
	made := 0
	m.Engine = func(domain.Downloader) (Engine, error) { made++; return &Qbittorrent{}, nil }
	exec := func(q string, args ...any) {
		t.Helper()
		if err := w.s.Write(context.Background(), func(tx *sql.Tx) error { _, err := tx.Exec(q, args...); return err }); err != nil {
			t.Fatal(err)
		}
	}
	row := func() (d domain.Downloader) {
		t.Helper()
		if err := database.Get(context.Background(), w.s.Read(), "downloaders", id, &d); err != nil {
			t.Fatal(err)
		}
		return d
	}
	ask := func(d domain.Downloader, want int, when string) {
		t.Helper()
		if _, err := m.engine(context.Background(), d); err != nil {
			t.Fatal(err)
		}
		if made != want {
			t.Fatalf("%s: made %d times, want %d", when, made, want)
		}
	}
	old := row()
	ask(old, 1, "first use")
	exec(`INSERT INTO downloads (downloader_id, release_id, external_id, state, category, started_by, created_at, updated_at, created_by, updated_by)
		VALUES (?, ?, 'x', 'downloading', ?, '{}', '2026-10-12T10:00:00Z', '2026-10-12T10:00:00Z', '{}', '{}')`, id, w.relID, strings.ToUpper(old.Category))
	ask(row(), 1, "a download starts")
	exec("UPDATE downloads SET state = 'cleaned'")
	ask(row(), 1, "a download ends")
	exec("UPDATE versions SET category = 'movies-4k'")
	ask(row(), 2, "a new category")
	send := row()
	send.Category = "movies-4k"
	for range 3 {
		ask(send, 2, "a send")
		ask(old, 2, "an older copy")
		ask(row(), 2, "a sync")
	}
	exec("UPDATE versions SET category = ''")
	ask(old, 3, "the category is gone")
}

// Once the client let a failed torrent go, the same torrent added there later
// by another app is not ours, though our failed Download still stands.
func TestFailedTorrentLetGoIsNoLongerOurs(t *testing.T) {
	for name, start := range guardedClients(t) {
		t.Run(name, func(t *testing.T) {
			r := newCategoryRig(t, start)
			ours := r.id("a")
			r.exec(`INSERT INTO downloads (id, downloader_id, release_id, external_id, state, category, started_by, created_at, updated_at, created_by, updated_by)
				VALUES (77, ?, ?, ?, 'downloading', 'movies-4k', '{}', '2026-10-12T10:00:00Z', '2026-10-12T10:00:00Z', '{}', '{}')`, r.d, r.w.relID, ours)
			r.c.put(ours, "movies-4k")
			if err := r.m.MarkFailed(context.Background(), 77, domain.System, ""); err != nil {
				t.Fatal(err)
			}
			if r.c.has(ours) {
				// Direct only lets go of a finished file it can prove is ours, so
				// this one is still there and must stay removable.
				if name != "holyarrs-direct" {
					t.Fatal("the failed torrent was not removed")
				}
				if !r.removed(ours) {
					t.Error("ours is refused while it is still in the client")
				}
				return
			}
			r.c.put(ours, "movies-4k")
			if r.removed(ours) {
				t.Error("removed a torrent another app added after ours was gone")
			}
		})
	}
}

// A caller holding an older copy of the Downloader does not bring back a
// category the person has cleared since.
func TestOlderCopyDoesNotBringBackACategory(t *testing.T) {
	for name, start := range guardedClients(t) {
		t.Run(name, func(t *testing.T) {
			r := newCategoryRig(t, start)
			theirs := r.id("a")
			r.c.put(theirs, "radarr")
			r.exec("UPDATE downloaders SET category_movies = 'radarr', category_after_replace = 'radarr' WHERE id = ?", r.d)
			old := r.row()
			r.exec("UPDATE downloaders SET category_movies = '', category_after_replace = '' WHERE id = ?", r.d)
			err := r.m.ControlEngine(context.Background(), old, func(e Engine) error { return e.Remove(context.Background(), theirs, false) })
			if err == nil || !r.c.has(theirs) {
				t.Errorf("removed another app's torrent: %v", err)
			}
		})
	}
}

// The same goes for a failed torrent a person removes on the Downloader page
// after HolyArrs could not.
func TestFailedTorrentRemovedByHandIsNoLongerOurs(t *testing.T) {
	x := seed41(t, mediafiles.SlotWanted, "failed")
	pointQB(t, x, qbList(t, outsideTorrents(1, 0)).URL)
	feedStore(t, x.dl)
	hash := fmt.Sprintf("%040x", 1)
	exec41(t, x.s, "UPDATE downloads SET category = 'movies-4k', external_id = '"+strings.ToUpper(hash)+"'")
	var id int64
	_ = x.s.Read().QueryRow("SELECT id FROM downloaders LIMIT 1").Scan(&id)
	sent := x.dl.Manager().sentWith(id)
	if got := sent(context.Background(), hash); got != "movies-4k" {
		t.Fatalf("sent with %q before the removal", got)
	}
	do(t, "POST", fmt.Sprintf("%s/api/v1/downloaders/%d/items/%s/remove", x.srv.URL, id, hash), `{"delete_files":false}`, 200)
	if got := sent(context.Background(), hash); got != "" {
		t.Errorf("still ours after it was removed: %q", got)
	}
}

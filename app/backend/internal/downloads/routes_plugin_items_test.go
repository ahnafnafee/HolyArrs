package downloads

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// keyedPlugin is a plugin download client whose keys are not info hashes. It
// has only what a plugin engine has: no bulk calls.
type keyedPlugin struct {
	mu      sync.Mutex
	did     []string
	refuses string // the key whose remove fails
}

func (p *keyedPlugin) note(s string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.did = append(p.did, s)
	return nil
}
func (p *keyedPlugin) Health(context.Context) (Health, error)          { return Health{}, nil }
func (p *keyedPlugin) Add(context.Context, AddRequest) (string, error) { return "", nil }
func (p *keyedPlugin) List(context.Context, string) ([]Job, error)     { return nil, nil }
func (p *keyedPlugin) Get(context.Context, string) (Job, error)        { return Job{}, ErrNotFound }
func (p *keyedPlugin) Remove(_ context.Context, id string, _ bool) error {
	if id == p.refuses {
		return errors.New("slskd said no")
	}
	return p.note("remove " + id)
}

// A plugin download client's items are known by the plugin's own keys
// (slskd uses UUIDs), so removing one takes the key as written (#2203).
func TestPluginItemsActByTheirOwnKeys(t *testing.T) {
	const uuid, odd = "e1893a2a-4ccd-475f-8995-6b3bd37f825a", "Peer/Album 01:abc é"
	for _, c := range []struct{ name, adapter, protocol string }{
		{"plugin torrent", "plugin-torrent", "torrent"},
		{"plugin usenet", "plugin-usenet", "usenet"},
		{"plugin type", "plugin", "soulseek"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, m := setup(t)
			w.exec(t, "UPDATE downloaders SET writable = 1, adapter = '"+c.adapter+"', protocol = '"+c.protocol+"', url = 'plugin://slskd'")
			p := &keyedPlugin{}
			m.PluginEngine = func(string) Engine { return p }
			var did int64
			if err := w.s.Read().QueryRow("SELECT id FROM downloaders").Scan(&did); err != nil {
				t.Fatal(err)
			}
			a := &Web{Store: w.s, Downloads: m}
			mux := http.NewServeMux()
			mux.HandleFunc("POST /api/v1/downloaders/{id}/items/{hash}/remove", a.removeItem)
			remove := func(key string, code int, did2 ...string) string {
				t.Helper()
				r := httptest.NewRequest("POST", "/api/v1/downloaders/"+strconv.FormatInt(did, 10)+"/items/"+url.PathEscape(key)+"/remove", strings.NewReader(`{}`))
				r = r.WithContext(webserver.ContextWith(r.Context(), webserver.Caller{UserID: 1, Role: webserver.RoleOwner, Via: "session"}))
				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, r)
				if rec.Code != code || !slices.Equal(p.did, did2) {
					t.Fatalf("%q: %d %s, plugin did %q", key, rec.Code, rec.Body.String(), p.did)
				}
				p.did = nil
				return rec.Body.String()
			}
			remove(uuid, 200, "remove "+uuid)
			remove(odd, 200, "remove "+odd)
			remove("a\nb", 404)
			remove(strings.Repeat("x", 501), 404)
			p.refuses = uuid
			if body := remove(uuid, 502); !strings.Contains(body, "slskd said no") {
				t.Fatalf("the plugin's own reason is lost: %s", body)
			}
			p.refuses = ""
			var said int
			if err := w.s.ReadEvents().QueryRow("SELECT count(*) FROM events WHERE kind = 'download_removed'").Scan(&said); err != nil || said != 2 {
				t.Fatalf("History has %d lines for the 2 removed items (%v)", said, err)
			}
			w.exec(t, "UPDATE downloaders SET writable = 0")
			m.Forget(did)
			remove(uuid, 409)
		})
	}
}

// Keys that differ only in case are two items to a plugin, so only the one
// HolyArrs sent counts as its own.
func TestPluginKeyOwnershipIsCaseExact(t *testing.T) {
	w, m := setup(t)
	a := &Web{Store: w.s, Downloads: m}
	ctx := context.Background()
	var did int64
	if err := w.s.Read().QueryRow("SELECT id FROM downloaders").Scan(&did); err != nil {
		t.Fatal(err)
	}
	id, err := m.Grab(ctx, w.slotID, w.relID, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	w.exec(t, "UPDATE downloads SET external_id = 'AbC' WHERE id = ?", id)
	if a.outsideHash(ctx, did, "abc") {
		t.Fatal("an info hash matches in any case")
	}
	w.exec(t, "UPDATE downloaders SET adapter = 'plugin-torrent', url = 'plugin://slskd'")
	if a.outsideHash(ctx, did, "AbC") || !a.outsideHash(ctx, did, "abc") {
		t.Fatal("a plugin key matches only as written")
	}
}

// A download HolyArrs sent to a plugin is removed by the plugin's key too.
func TestRemoveOwnPluginDownload(t *testing.T) {
	const key = "e1893a2a-4ccd-475f-8995-6b3bd37f825a"
	w, m := setup(t)
	p := &keyedPlugin{}
	m.PluginEngine = func(string) Engine { return p }
	id, err := m.Grab(context.Background(), w.slotID, w.relID, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	w.exec(t, "UPDATE downloads SET external_id = '"+key+"' WHERE id = ?", id)
	d := w.download(t, id)
	w.exec(t, "UPDATE downloaders SET writable = 1, adapter = 'plugin-torrent', url = 'plugin://slskd'")
	m.Forget(d.DownloaderID)
	if rec := postRemove(t, w, m, id, `{}`); rec.Code != 200 || !slices.Contains(p.did, "remove "+key) {
		t.Fatalf("%d %s, plugin did %q", rec.Code, rec.Body.String(), p.did)
	}
}

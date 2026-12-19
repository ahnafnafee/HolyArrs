package requests

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// fakeListSource plays the plugins that serve lists.
type fakeListSource struct {
	lists     []PluginList
	entries   []PluginListEntry
	unchanged bool
	err       error
	asked     []string // plugin, ref and title kind of each read
	since     string   // what the last read was told
	during    func()   // runs while the plugin reads
}

func (f *fakeListSource) Lists(context.Context) ([]PluginList, error) { return f.lists, nil }

func (f *fakeListSource) Entries(_ context.Context, plugin, ref, titleKind, since string) ([]PluginListEntry, bool, error) {
	f.asked = append(f.asked, plugin+" "+ref+" "+titleKind)
	f.since = since
	if f.during != nil {
		f.during()
	}
	return f.entries, f.unchanged, f.err
}

func TestNormalPluginListRef(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"plugin://mdblist/ana/top", "plugin://mdblist/ana/top"},
		{"  plugin://trakt-lists/watchlist ", "plugin://trakt-lists/watchlist"},
	} {
		if got, err := NormalListRef(ListPlugin, c.in); err != nil || got != c.want {
			t.Errorf("%q: %q %v", c.in, got, err)
		}
	}
	for _, bad := range []string{"", "plugin://", "plugin://mdblist", "plugin://mdblist/", "plugin://MDB_list/x", "mdblist/ana/top",
		"plugin://mdblist/a\nb", "plugin://mdblist/" + strings.Repeat("x", 201)} {
		if _, err := NormalListRef(ListPlugin, bad); !errors.Is(err, ErrPluginRef) {
			t.Errorf("%q taken: %v", bad, err)
		}
	}
}

// A plugin list is read through the plugin that serves it and then added
// like any other list; an unchanged answer keeps the last result, and a
// stopped plugin or the switch off leave the list as it is with the reason.
func TestPluginListSync(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	src := &fakeListSource{entries: []PluginListEntry{
		{TMDB: "900002", Name: "Paper Harbour"},
		{Name: "No ids at all"},
	}}
	l, err := AddOutsideList(ctx, e.s, OutsideListInput{Name: "Ana top", Kind: ListPlugin, Ref: "plugin://mdblist/ana/top"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := e.svc.Sync(ctx, l.ID, domain.System); !errors.Is(err, ErrPluginListsOff) {
		t.Fatalf("switch off: %v", err)
	}
	if got, _ := GetOutsideList(ctx, e.s.Read(), l.ID); got.LastError != ErrPluginListsOff.Error() {
		t.Fatalf("reason not kept: %q", got.LastError)
	}

	e.svc.Plugins = src
	res, err := e.svc.Sync(ctx, l.ID, domain.System)
	if err != nil || res.Found != 2 || res.Added != 1 || res.Skipped != 1 {
		t.Fatalf("read: %+v %v", res, err)
	}
	if len(src.asked) != 1 || src.asked[0] != "mdblist ana/top movie" {
		t.Fatalf("asked %q", src.asked)
	}
	if _, ok := titles(t, e.s)["Paper Harbour"]; !ok {
		t.Fatal("entry not added")
	}

	before, _ := GetOutsideList(ctx, e.s.Read(), l.ID)
	src.unchanged = true
	if _, err := e.svc.Sync(ctx, l.ID, domain.System); err != nil {
		t.Fatal(err)
	}
	if after, _ := GetOutsideList(ctx, e.s.Read(), l.ID); after.LastResult != before.LastResult || after.LastResult == "" {
		t.Fatalf("unchanged read shows %q, was %q", after.LastResult, before.LastResult)
	}

	// The whole list is asked for after a failed read, and "unchanged" then
	// is refused: a list added again would otherwise stay empty.
	if src.since == "" {
		t.Fatal("a repeat read was not told when the last one was")
	}
	if err := RemoveOutsideList(ctx, e.s, l.ID); err != nil {
		t.Fatal(err)
	}
	if l, err = AddOutsideList(ctx, e.s, OutsideListInput{Name: "Ana again", Kind: ListPlugin, Ref: "plugin://mdblist/ana/top"}, domain.System); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := e.svc.Sync(ctx, l.ID, domain.System); err == nil || src.since != "" {
			t.Fatalf("unchanged taken for a whole read: %v since %q", err, src.since)
		}
	}

	src.unchanged, src.err = false, ErrPluginNotRunning
	if _, err := e.svc.Sync(ctx, l.ID, domain.System); !errors.Is(err, ErrPluginNotRunning) {
		t.Fatalf("stopped plugin: %v", err)
	}
	if got, _ := GetOutsideList(ctx, e.s.Read(), l.ID); got.LastError != "plugin not running" {
		t.Fatalf("stopped plugin reason %q", got.LastError)
	}
	if _, ok := titles(t, e.s)["Paper Harbour"]; !ok {
		t.Fatal("a stopped plugin removed what its list added")
	}
}

// While the switch is off a plugin list can't be saved and the picker
// route is not there; once on, the picker lists what running plugins offer.
func TestPluginListRoutes(t *testing.T) {
	e := setup(t)
	owner := webserver.Caller{UserID: 1, Role: "owner", Via: "session"}
	call := func(h *OutsideListHandlers, method, path, body string) (int, string) {
		m := http.NewServeMux()
		h.Routes(m)
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r = r.WithContext(webserver.ContextWith(r.Context(), owner))
		w := httptest.NewRecorder()
		m.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	h := &OutsideListHandlers{Store: e.s, Queue: e.q, Actor: func(r *http.Request) domain.Actor { return webserver.RequestActor(r) },
		LibraryError: func(w http.ResponseWriter, err error) { webserver.Fail(w, http.StatusInternalServerError, err.Error()) }}
	add := `{"name":"Ana top","kind":"plugin_list","ref":"plugin://mdblist/ana/top"}`
	if code, body := call(h, "POST", "/api/v1/outside-lists", add); code != http.StatusBadRequest || !strings.Contains(body, "not turned on") {
		t.Fatalf("saved with the switch off: %d %s", code, body)
	}
	if code, _ := call(h, "GET", "/api/v1/outside-lists/plugin-lists", ""); code != http.StatusNotFound {
		t.Fatalf("picker with the switch off: %d", code)
	}

	h.Plugins = &fakeListSource{lists: []PluginList{{Plugin: "mdblist", PluginName: "MDBList", Ref: "ana/top", Name: "Ana's top", TitleKind: "movie"}}}
	code, body := call(h, "GET", "/api/v1/outside-lists/plugin-lists", "")
	if code != http.StatusOK || !strings.Contains(body, `"ref":"plugin://mdblist/ana/top"`) || !strings.Contains(body, `"plugin_name":"MDBList"`) {
		t.Fatalf("picker: %d %s", code, body)
	}
	if code, body := call(h, "POST", "/api/v1/outside-lists", add); code != http.StatusCreated {
		t.Fatalf("saved with the switch on: %d %s", code, body)
	}
}

// A read is stamped with when it started, so a list that changed while its
// titles were added is newer than the stamp; and any edit of a plugin list
// makes its next read ask for the whole list again.
func TestPluginListStampAndEdit(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	src := &fakeListSource{entries: []PluginListEntry{{TMDB: "900002", Name: "Paper Harbour"}}}
	e.svc.Plugins = src
	clock := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	e.svc.Now = func() time.Time { clock = clock.Add(time.Minute); return clock }
	l, err := AddOutsideList(ctx, e.s, OutsideListInput{Name: "Ana top", Kind: ListPlugin, Ref: "plugin://mdblist/ana/top"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	started := clock.Add(time.Minute) // the first now() of the sync
	if _, err := e.svc.Sync(ctx, l.ID, domain.System); err != nil {
		t.Fatal(err)
	}
	got, _ := GetOutsideList(ctx, e.s.Read(), l.ID)
	if got.LastSyncedAt == nil || !got.LastSyncedAt.Equal(started) {
		t.Fatalf("stamped %v, the read started %v", got.LastSyncedAt, started)
	}
	if _, err := e.svc.Sync(ctx, l.ID, domain.System); err != nil || src.since != database.FormatTime(started) {
		t.Fatalf("repeat read told %q, want %q (%v)", src.since, database.FormatTime(started), err)
	}
	in := OutsideListInput{Name: "Ana top", Kind: ListPlugin, Ref: "plugin://mdblist/ana/top", SyncEveryHours: 12}
	if _, err := EditOutsideList(ctx, e.s, l.ID, in, domain.System); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Sync(ctx, l.ID, domain.System); err != nil || src.since != "" {
		t.Fatalf("read after an edit told %q (%v)", src.since, err)
	}
	if _, err := NormalListRef(ListPlugin, "nope"); err == nil || strings.Contains(err.Error(), "TMDB") {
		t.Fatalf("a bad plugin ref says %v", err)
	}
}

// A list pointed elsewhere while it was being read keeps the edit's cleared
// stamp: the old read must not tell the next one "since".
func TestPluginListEditDuringRead(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	src := &fakeListSource{entries: []PluginListEntry{{TMDB: "900002", Name: "Paper Harbour"}}}
	e.svc.Plugins = src
	l, err := AddOutsideList(ctx, e.s, OutsideListInput{Name: "Ana top", Kind: ListPlugin, Ref: "plugin://mdblist/ana/top"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	src.during = func() {
		n++
		in := OutsideListInput{Name: "Ana top", Kind: ListPlugin, Ref: fmt.Sprintf("plugin://mdblist/ana/other%d", n), SyncEveryHours: 12}
		if _, err := EditOutsideList(ctx, e.s, l.ID, in, domain.System); err != nil {
			t.Error(err)
		}
	}
	for _, unchanged := range []bool{false, true} {
		src.unchanged = unchanged
		_, _ = e.svc.Sync(ctx, l.ID, domain.System)
		if got, _ := GetOutsideList(ctx, e.s.Read(), l.ID); got.LastSyncedAt != nil {
			t.Fatalf("unchanged=%v: the old read stamped the edited list %v", unchanged, got.LastSyncedAt)
		}
	}
}

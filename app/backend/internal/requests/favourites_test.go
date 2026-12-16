package requests

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediaservers"
)

// fakeJellyfin holds one movie once it was scanned, and each user's
// favourites.
type fakeJellyfin struct {
	mu      sync.Mutex
	scanned bool
	fav     map[string]bool // user id
	calls   []string
	// stranger knows none of the accounts: another server of the same kind.
	stranger bool
}

func (f *fakeJellyfin) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.stranger && strings.HasPrefix(r.URL.Path, "/Users/") {
		http.NotFound(w, r)
		return
	}
	var items []map[string]any
	user, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/Users/"), "/")
	switch {
	case r.URL.Path == "/System/Info":
		_ = json.NewEncoder(w).Encode(map[string]any{"Id": "srv"})
		return
	case r.URL.Path == "/Items":
		if f.scanned {
			items = append(items, map[string]any{"Id": "dune", "ProviderIds": map[string]string{"Tmdb": "693134"}})
		}
	case rest == "Items":
		items = append(items, map[string]any{"Id": "dune", "UserData": map[string]any{"IsFavorite": f.fav[user]}})
	case rest == "FavoriteItems/dune":
		f.calls = append(f.calls, r.Method+" "+user)
		f.fav[user] = r.Method == http.MethodPost
		return
	default:
		http.NotFound(w, r)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"Items": items})
}

func (f *fakeJellyfin) made() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.calls, ", ")
}

func TestFavouriteOnArrivalAndTakenBack(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	f := &fakeJellyfin{fav: map[string]bool{"jf-bo": true}} // bo had it already
	srv := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(srv.Close)
	vault, err := secrets.Open(ctx, r.st, make([]byte, secrets.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	on := true
	if _, err := mediaservers.Add(ctx, r.st, vault, mediaservers.Input{Name: "Jelly", Kind: "jellyfin", URL: srv.URL, Token: "k", AllowLocal: &on}, domain.System); err != nil {
		t.Fatal(err)
	}
	other := &fakeJellyfin{scanned: true, stranger: true, fav: map[string]bool{}}
	second := httptest.NewServer(http.HandlerFunc(other.serve))
	t.Cleanup(second.Close)
	if _, err := mediaservers.Add(ctx, r.st, vault, mediaservers.Input{Name: "Jelly two", Kind: "jellyfin", URL: second.URL, Token: "k", AllowLocal: &on}, domain.System); err != nil {
		t.Fatal(err)
	}
	if err := r.st.Write(ctx, func(tx *sql.Tx) error {
		for user, ext := range map[int64]string{r.ana.UserID: "jf-ana", r.bo.UserID: "jf-bo"} {
			if _, err := tx.Exec("INSERT INTO user_links(user_id, provider, external_id, external_name, created_at) VALUES (?, 'jellyfin', ?, ?, '')", user, ext, ext); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	media := &mediaservers.Linker{Store: r.st, Vault: vault, Favs: FavouriteList(r.st)}
	r.svc.Unfavourite = media.Unfavourite
	r.clock = time.Now().UTC()
	for _, p := range []Person{r.ana, r.bo} {
		if err := saveFavouritesOn(ctx, r.st, p.UserID, true, r.clock.Add(-time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	res, err := r.svc.Ask(ctx, r.ana, "693134")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = r.svc.Ask(ctx, r.bo, "693134")
	a, err := r.svc.Approve(ctx, res.Ask.ID, r.luis, ApproveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.st.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE slots SET state = 'in_library' WHERE item_id IN (SELECT id FROM items WHERE title_id = ?)", *a.TitleID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.CheckReady(ctx); err != nil {
		t.Fatal(err)
	}
	pass := func() {
		t.Helper()
		if err := media.FavouritePass(ctx); err != nil {
			t.Fatal(err)
		}
	}

	pass() // the owner has not allowed it
	set, _ := ReadSettings(ctx, r.st.Read())
	set.MediaFavourites = true
	if err := SaveSettings(ctx, r.st, set, domain.System); err != nil {
		t.Fatal(err)
	}
	pass() // the server has not scanned it yet
	if got := f.made(); got != "" {
		t.Fatalf("too soon: %q", got)
	}
	f.mu.Lock()
	f.scanned = true
	f.mu.Unlock()
	// A fresh Linker: the list read a moment ago is not read again yet.
	media = &mediaservers.Linker{Store: r.st, Vault: vault, Favs: FavouriteList(r.st)}
	r.svc.Unfavourite = media.Unfavourite
	pass()
	if got := f.made(); got != "POST jf-ana" {
		t.Fatalf("after the scan: %q", got)
	}
	// ana takes it off by hand: it stays off.
	f.mu.Lock()
	f.fav["jf-ana"] = false
	f.mu.Unlock()
	pass()
	if got := f.made(); got != "POST jf-ana" {
		t.Fatalf("marked again: %q", got)
	}
	// The request is removed: only what HolyArrs marked comes off.
	if err := r.svc.Remove(ctx, a.ID, r.luis); err != nil {
		t.Fatal(err)
	}
	r.svc.sending.Wait()
	if got := f.made(); got != "POST jf-ana, DELETE jf-ana" {
		t.Fatalf("after removal: %q", got)
	}
}

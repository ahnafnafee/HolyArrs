package mediaservers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// fakeUserServer is a Jellyfin or Emby server's user admin API: it lists one
// account ("Mum"), makes accounts, takes passwords and policies, and can be
// told to refuse the policy.
type fakeUserServer struct {
	mu         sync.Mutex
	calls      []string
	created    map[string]any
	password   map[string]any
	policy     map[string]any
	deleted    []string
	failPolicy bool
}

func (f *fakeUserServer) serve(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.calls = append(f.calls, r.Method+" "+r.URL.Path)
		var body map[string]any
		if b, _ := io.ReadAll(r.Body); len(b) > 0 {
			_ = json.Unmarshal(b, &body)
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /Users":
			_, _ = w.Write([]byte(`[{"Id":"mum1","Name":"Mum"}]`))
		case "GET /Library/MediaFolders":
			_, _ = w.Write([]byte(`{"Items":[{"Id":"f1","Guid":"g-1","Name":"Movies"},{"Id":"f2","Name":"Shows"}]}`))
		case "POST /Users/New":
			f.created = body
			_, _ = w.Write([]byte(`{"Id":"new1","Name":"x"}`))
		case "POST /Users/new1/Password":
			f.password = body
			w.WriteHeader(http.StatusNoContent)
		case "GET /Users/new1":
			_, _ = w.Write([]byte(`{"Id":"new1","Policy":{"IsAdministrator":false,"EnableAllFolders":true,"EnabledFolders":[],"EnableRemoteAccess":true}}`))
		case "POST /Users/new1/Policy":
			if f.failPolicy {
				http.Error(w, "no", http.StatusInternalServerError)
				return
			}
			f.policy = body
			w.WriteHeader(http.StatusNoContent)
		case "DELETE /Users/new1":
			f.deleted = append(f.deleted, "new1")
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func userServerOf(t *testing.T, kind string, f *fakeUserServer) (*Linker, domain.MediaServer) {
	t.Helper()
	w := newWorld(t)
	local := true
	m, err := Add(context.Background(), w.s, w.v, Input{Name: "Den", Kind: kind, URL: f.serve(t).URL, Token: "x", AllowLocal: &local}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	return &Linker{Store: w.s, Vault: w.v}, m
}

// Jellyfin takes the password with the new account; the policy is read,
// changed to the picked libraries and sent back whole.
func TestMakeAccountJellyfin(t *testing.T) {
	f := &fakeUserServer{}
	l, m := userServerOf(t, "jellyfin", f)
	ctx := context.Background()
	libs, err := l.AccountLibraries(ctx, m.ID)
	if err != nil || len(libs) != 2 || libs[0].ID != "f1" {
		t.Fatalf("libraries %+v %v", libs, err)
	}
	id, err := l.MakeAccount(ctx, m.ID, "ana", "a long passphrase", []string{"f1"}, "")
	if err != nil || id != "new1" {
		t.Fatalf("make %q %v", id, err)
	}
	if f.created["Name"] != "ana" || f.created["Password"] != "a long passphrase" || f.password != nil {
		t.Fatalf("created %v password %v", f.created, f.password)
	}
	if f.policy["EnableAllFolders"] != false || !slices.Equal(anyStrings(f.policy["EnabledFolders"]), []string{"f1"}) || f.policy["EnableRemoteAccess"] != true {
		t.Fatalf("policy %v", f.policy)
	}
}

// Emby makes the account without a password, then sets it; its libraries
// are named by Guid when they have one. Nil libraries means every one.
func TestMakeAccountEmby(t *testing.T) {
	f := &fakeUserServer{}
	l, m := userServerOf(t, "emby", f)
	ctx := context.Background()
	libs, _ := l.AccountLibraries(ctx, m.ID)
	if len(libs) != 2 || libs[0].ID != "g-1" || libs[1].ID != "f2" {
		t.Fatalf("libraries %+v", libs)
	}
	if _, err := l.MakeAccount(ctx, m.ID, "ana", "a long passphrase", nil, ""); err != nil {
		t.Fatal(err)
	}
	if _, has := f.created["Password"]; has {
		t.Fatalf("password sent with the new Emby account: %v", f.created)
	}
	if f.password["NewPw"] != "a long passphrase" {
		t.Fatalf("password %v", f.password)
	}
	if f.policy["EnableAllFolders"] != true || len(anyStrings(f.policy["EnabledFolders"])) != 0 {
		t.Fatalf("policy %v", f.policy)
	}
}

// A name the server has already (in any case) makes nothing; a policy the
// server refuses deletes the account it just made.
func TestMakeAccountRefusals(t *testing.T) {
	f := &fakeUserServer{}
	l, m := userServerOf(t, "jellyfin", f)
	ctx := context.Background()
	if _, err := l.MakeAccount(ctx, m.ID, "MUM", "a long passphrase", nil, ""); !errors.Is(err, accounts.ErrMediaNameTaken) {
		t.Fatalf("taken name: %v", err)
	}
	if slices.Contains(f.calls, "POST /Users/New") {
		t.Fatal("an account was made for a taken name")
	}
	f.failPolicy = true
	if _, err := l.MakeAccount(ctx, m.ID, "ana", "a long passphrase", nil, ""); err == nil {
		t.Fatal("a refused policy was not an error")
	}
	if !slices.Equal(f.deleted, []string{"new1"}) {
		t.Fatalf("half-made account not removed: %v", f.calls)
	}
}

func anyStrings(v any) []string {
	out := []string{}
	list, _ := v.([]any)
	for _, x := range list {
		s, _ := x.(string)
		out = append(out, strings.TrimSpace(s))
	}
	return out
}

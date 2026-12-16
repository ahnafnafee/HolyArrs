package mediaservers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// templateServer lists a member (the template), an admin, and takes a new
// account's policy.
func templateServer(t *testing.T, posted map[string]map[string]any) (*Linker, domain.MediaServer) {
	policies := map[string]string{
		"tmpl": `{"IsAdministrator":false,"EnableAllFolders":false,"EnabledFolders":["f2"],"MaxParentalRating":10,"EnableContentDeletion":true,"EnableRemoteControlOfOtherUsers":true,"EnableLiveTvManagement":true,"EnableSomethingNew":true}`,
		"boss": `{"IsAdministrator":true}`,
		"new1": `{"IsAdministrator":false,"IsDisabled":false,"EnableAllFolders":true,"EnabledFolders":[],"EnableContentDeletion":false}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if b, _ := io.ReadAll(r.Body); len(b) > 0 {
			_ = json.Unmarshal(b, &body)
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /Users":
			_, _ = w.Write([]byte(`[{"Id":"tmpl","Name":"Kids"},{"Id":"boss","Name":"Boss"},{"Id":"new1","Name":"ana"}]`))
		case "POST /Users/New":
			_, _ = w.Write([]byte(`{"Id":"new1"}`))
		case "GET /Users/tmpl", "GET /Users/boss", "GET /Users/new1":
			_, _ = w.Write([]byte(`{"Policy":` + policies[r.URL.Path[len("/Users/"):]] + `}`))
		case "POST /Users/new1/Policy":
			posted["new1"] = body
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	w := newWorld(t)
	local := true
	m, err := Add(context.Background(), w.s, w.v, Input{Name: "Den", Kind: "jellyfin", URL: srv.URL, Token: "x", AllowLocal: &local}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	return &Linker{Store: w.s, Vault: w.v}, m
}

// Copying an account takes what it may watch, never a right to manage the
// server, delete files or control others; an administrator or an unknown id
// is not copied.
func TestMakeAccountCopiesOnlyWatchSettings(t *testing.T) {
	posted := map[string]map[string]any{}
	l, m := templateServer(t, posted)
	ctx := context.Background()
	for _, id := range []string{"boss", "nobody", "../tmpl"} {
		if err := l.TemplateAccount(ctx, m.ID, id); !errors.Is(err, accounts.ErrMediaTemplate) {
			t.Errorf("%s: %v", id, err)
		}
	}
	if err := l.TemplateAccount(ctx, m.ID, "tmpl"); err != nil {
		t.Fatal(err)
	}
	if _, err := l.MakeAccount(ctx, m.ID, "bo", "a long passphrase", nil, "tmpl"); err != nil {
		t.Fatal(err)
	}
	p := posted["new1"]
	if p["EnableAllFolders"] != false || p["MaxParentalRating"] != 10.0 {
		t.Fatalf("not copied: %v", p)
	}
	if p["EnableContentDeletion"] != false || p["EnableRemoteControlOfOtherUsers"] != nil || p["EnableLiveTvManagement"] != nil || p["EnableSomethingNew"] != nil {
		t.Fatalf("rights came along: %v", p)
	}
}

// Turning an account off disables it and keeps it; a gone one is done
// already and an administrator is left on.
func TestTurnOffAccount(t *testing.T) {
	posted := map[string]map[string]any{}
	l, m := templateServer(t, posted)
	ctx := context.Background()
	if err := l.TurnOffAccount(ctx, m.ID, "new1"); err != nil || posted["new1"]["IsDisabled"] != true {
		t.Fatalf("off: %v %v", err, posted)
	}
	if err := l.TurnOffAccount(ctx, m.ID, "gone"); err != nil {
		t.Fatalf("gone: %v", err)
	}
	if err := l.TurnOffAccount(ctx, m.ID, "boss"); err == nil {
		t.Fatal("an administrator was turned off")
	}
}

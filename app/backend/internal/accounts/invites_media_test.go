package accounts

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
)

// fakeMaker stands in for the media servers: one Jellyfin server (id 7)
// with two libraries, which knows the name "Mum" already.
type fakeMaker struct {
	mu      sync.Mutex
	made    []string // name|password|libraries
	removed []string
	fail    error
}

func (m *fakeMaker) wire(f *fixture) {
	f.a.SetMediaLinks(MediaLinks{
		Servers: func(context.Context) ([]LinkServer, error) {
			return []LinkServer{{ID: 7, Name: "Den", Kind: "jellyfin", URL: "http://den.invalid", WebURL: "https://watch.example"}}, nil
		},
		Libraries: func(context.Context, int64) ([]AccountLibrary, error) {
			return []AccountLibrary{{ID: "f1", Name: "Movies"}, {ID: "f2", Name: "Shows"}}, nil
		},
		Make: func(_ context.Context, server int64, name, password string, libs []string, _ string) (string, error) {
			m.mu.Lock()
			defer m.mu.Unlock()
			if m.fail != nil {
				return "", m.fail
			}
			if strings.EqualFold(name, "mum") {
				return "", ErrMediaNameTaken
			}
			lib := "all"
			if libs != nil {
				lib = strings.Join(libs, ",")
			}
			m.made = append(m.made, name+"|"+password+"|"+lib)
			return "ext-" + name, nil
		},
		Unmake: func(_ context.Context, _ int64, id string) error {
			m.mu.Lock()
			defer m.mu.Unlock()
			m.removed = append(m.removed, id)
			return nil
		},
	})
}

// route: GET /api/v1/users/invite-media
// The owner sees the servers an invite can make accounts on; a link that
// names a server or libraries it does not have is refused, and only the
// owner may make such a link.
func TestInviteMediaChoices(t *testing.T) {
	f := gated(t, Options{})
	(&fakeMaker{}).wire(f)
	own := ownerOf(t, f)
	resp, out := own.do(t, f, "GET", "/api/v1/users/invite-media", "")
	if resp.StatusCode != 200 || !strings.Contains(out, `"name":"Den"`) || !strings.Contains(out, `"id":"f2"`) || strings.Contains(out, "den.invalid") {
		t.Fatalf("choices: %d %s", resp.StatusCode, out)
	}
	for name, body := range map[string]string{
		"unknown server":  `{"media_server":9}`,
		"unknown library": `{"media_server":7,"media_libraries":["nope"]}`,
		"no library":      `{"media_server":7,"media_libraries":[]}`,
	} {
		if resp, out := own.do(t, f, "POST", "/api/v1/users/invites", body); resp.StatusCode != 400 {
			t.Errorf("%s: %d %s", name, resp.StatusCode, out)
		}
	}
	boss := join(t, f, invite(t, f, own, `{"role":"admin"}`), "boss")
	if resp, _ := boss.do(t, f, "GET", "/api/v1/users/invite-media", ""); resp.StatusCode != 403 {
		t.Fatalf("admin sees choices: %d", resp.StatusCode)
	}
	if resp, _ := boss.do(t, f, "POST", "/api/v1/users/invites", `{"media_server":7}`); resp.StatusCode != 403 {
		t.Fatalf("admin made a media invite: %d", resp.StatusCode)
	}
}

// Joining through a media invite makes the server account with the same
// name and password and the picked libraries, and links it; the join page
// says so beforehand, and the invite list names the server.
func TestInviteMakesMediaAccount(t *testing.T) {
	f := gated(t, Options{})
	mk := &fakeMaker{}
	mk.wire(f)
	own := ownerOf(t, f)
	tok := invite(t, f, own, `{"media_server":7,"media_libraries":["f2","f2"]}`)
	if _, out := call(t, client(t), "GET", f.srv.URL+"/api/v1/auth/invites/"+tok, "", nil); !strings.Contains(out, `"media":{"kind":"jellyfin","name":"Den","web_url":"https://watch.example"}`) {
		t.Fatalf("look: %s", out)
	}
	join(t, f, tok, "ana")
	if !slices.Equal(mk.made, []string{"ana|" + pw + "|f2"}) {
		t.Fatalf("made %v", mk.made)
	}
	links, _ := LinksOfPerson(context.Background(), f.s.Read(), userID(t, f, "ana"))
	if len(links) != 1 || links[0].ExtID != "ext-ana" || links[0].Provider != "jellyfin" {
		t.Fatalf("links %+v", links)
	}
	if _, out := own.do(t, f, "GET", "/api/v1/users/invites", ""); !strings.Contains(out, `"media_server":7,"media_server_name":"Den"`) {
		t.Fatalf("list: %s", out)
	}
	// Every library when the link picks none.
	join(t, f, invite(t, f, own, `{"media_server":7}`), "bo")
	if mk.made[1] != "bo|"+pw+"|all" {
		t.Fatalf("made %v", mk.made)
	}
}

// A name the server has, or a server that fails, stops the join with no
// HolyArrs account and the invite still open; a name taken here makes no
// server account at all.
func TestInviteMediaRefusals(t *testing.T) {
	f := gated(t, Options{})
	mk := &fakeMaker{}
	mk.wire(f)
	own := ownerOf(t, f)
	tok := invite(t, f, own, `{"media_server":7}`)
	try := func(name string) int {
		resp, _ := call(t, client(t), "POST", f.srv.URL+"/api/v1/auth/invites/"+tok, `{"name":"`+name+`","password":"`+pw+`"}`, nil)
		return resp.StatusCode
	}
	if code := try("Mum"); code != 409 {
		t.Fatalf("server name taken: %d", code)
	}
	mk.fail = errors.New("down")
	if code := try("ana"); code != 502 {
		t.Fatalf("server down: %d", code)
	}
	mk.fail = nil
	if code := try("luis"); code != 409 || len(mk.made) != 0 {
		t.Fatalf("local name taken: %d made %v", code, mk.made)
	}
	if code := try("ana"); code != 201 {
		t.Fatalf("the invite did not stay open: %d", code)
	}
}

// A media invite whose server is gone refuses the join instead of making a
// HolyArrs account alone.
func TestInviteMediaServerGone(t *testing.T) {
	f := gated(t, Options{})
	(&fakeMaker{}).wire(f)
	own := ownerOf(t, f)
	tok := invite(t, f, own, `{"media_server":7}`)
	f.a.media.Servers = func(context.Context) ([]LinkServer, error) { return nil, nil }
	resp, out := call(t, client(t), "POST", f.srv.URL+"/api/v1/auth/invites/"+tok, `{"name":"ana","password":"`+pw+`"}`, nil)
	if resp.StatusCode != 503 {
		t.Fatalf("gone: %d %s", resp.StatusCode, out)
	}
}

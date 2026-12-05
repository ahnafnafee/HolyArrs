package accounts

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// A link from a plugin opens My account with the code; the person first sees
// which plugin and outside account it is, and only Link uses the code.
func TestPluginLinkPeek(t *testing.T) {
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	a := New(s, Options{fastHash: true})
	t.Cleanup(a.Close)
	t.Cleanup(func() { linkMu.Lock(); linkFails = map[int64][]time.Time{}; linkMu.Unlock() })
	m := http.NewServeMux()
	a.Routes(m)
	srv := httptest.NewServer(a.Middleware(webserver.RecordRouteHits(Gate(m))))
	t.Cleanup(srv.Close)
	c := client(t)
	csrf := setupOwner(t, &fixture{srv: srv, a: a, s: s}, c)
	tok := IssuePluginToken("peekbot", []string{"requests.users.read"})
	t.Cleanup(func() { RevokePluginToken("peekbot") })
	asPlugin := map[string]string{"Authorization": "Bearer " + tok}

	resp, body := call(t, http.DefaultClient, "POST", srv.URL+"/api/v1/plugin-hooks/link", `{"external":"@luis"}`, asPlugin)
	var got struct {
		Code     string `json:"code"`
		LinkPath string `json:"link_path"`
	}
	_ = json.Unmarshal([]byte(body), &got)
	if resp.StatusCode != 200 || got.LinkPath != "/settings/account?link="+got.Code {
		t.Fatalf("link code: %d %s", resp.StatusCode, body)
	}
	bare := strings.ReplaceAll(got.Code, "-", "")
	for _, cse := range []struct {
		name, code string
		h          map[string]string
		cl         *http.Client
		want       int
		has        string
	}{
		{"signed-in person sees who", got.Code, nil, c, 200, `"external":"@luis"`},
		{"code without the dash", bare, nil, c, 200, `"plugin":"peekbot"`},
		{"peeking twice still works", got.Code, nil, c, 200, `"plugin":"peekbot"`},
		{"plugin cannot peek", got.Code, asPlugin, http.DefaultClient, 403, ""},
		{"signed out cannot peek", got.Code, nil, http.DefaultClient, 401, ""},
		{"wrong code", "0000-0000", nil, c, 404, ""},
		{"odd input", "%3Cscript%3E", nil, c, 404, ""},
	} {
		resp, body := call(t, cse.cl, "GET", srv.URL+"/api/v1/my/plugin-links/code/"+cse.code, "", cse.h)
		if resp.StatusCode != cse.want || !strings.Contains(body, cse.has) {
			t.Errorf("%s: %d %s", cse.name, resp.StatusCode, body)
		}
	}
	// Peeking did not use the code: Link still works, once.
	if resp, body := call(t, c, "POST", srv.URL+"/api/v1/my/plugin-links", `{"code":"`+got.Code+`"}`, map[string]string{CSRFHeader: csrf}); resp.StatusCode != 200 {
		t.Fatalf("link after peek: %d %s", resp.StatusCode, body)
	}
	if resp, _ := call(t, c, "GET", srv.URL+"/api/v1/my/plugin-links/code/"+got.Code, "", nil); resp.StatusCode != 404 {
		t.Errorf("used code still peeks: %d", resp.StatusCode)
	}
	// An expired code does not peek.
	old := newLinkCode("peekbot", "@old", time.Now().Add(-time.Hour))
	if resp, _ := call(t, c, "GET", srv.URL+"/api/v1/my/plugin-links/code/"+old, "", nil); resp.StatusCode != 404 {
		t.Errorf("expired code peeks: %d", resp.StatusCode)
	}
	// Wrong peeks share the typed-code limit, so guessing stops.
	for i := 0; i < linkFailMax; i++ {
		call(t, c, "GET", srv.URL+"/api/v1/my/plugin-links/code/1111-111"+string(rune('0'+i%10)), "", nil)
	}
	fresh := newLinkCode("peekbot", "@x", time.Now())
	if resp, _ := call(t, c, "GET", srv.URL+"/api/v1/my/plugin-links/code/"+fresh, "", nil); resp.StatusCode != 429 {
		t.Errorf("guessing not limited: %d", resp.StatusCode)
	}
}

// Members and Kids open a plugin's link too; linking keeps their own limits
// (pluginForUser), so a Kid may link like anyone else.
func TestPluginLinkPeekMemberAndKid(t *testing.T) {
	f := gated(t, Options{})
	t.Cleanup(func() { linkMu.Lock(); linkFails = map[int64][]time.Time{}; linkMu.Unlock() })
	own := ownerOf(t, f)
	tok := IssuePluginToken("peekbot2", []string{"requests.users.read"})
	t.Cleanup(func() { RevokePluginToken("peekbot2") })
	for _, who := range []struct{ name, invite string }{
		{"sam", `{"role":"member"}`},
		{"kiddo", `{"role":"member","max_rating":"PG"}`},
	} {
		p := join(t, f, invite(t, f, own, who.invite), who.name)
		_, body := call(t, http.DefaultClient, "POST", f.srv.URL+"/api/v1/plugin-hooks/link", `{"external":"@`+who.name+`"}`, map[string]string{"Authorization": "Bearer " + tok})
		var got struct{ Code string }
		_ = json.Unmarshal([]byte(body), &got)
		if resp, body := p.do(t, f, "GET", "/api/v1/my/plugin-links/code/"+got.Code, ""); resp.StatusCode != 200 || !strings.Contains(body, `"external":"@`+who.name+`"`) {
			t.Fatalf("%s peek: %d %s", who.name, resp.StatusCode, body)
		}
		if resp, body := p.do(t, f, "POST", "/api/v1/my/plugin-links", `{"code":"`+got.Code+`"}`); resp.StatusCode != 200 || !strings.Contains(body, `"plugin":"peekbot2"`) {
			t.Fatalf("%s link: %d %s", who.name, resp.StatusCode, body)
		}
	}
}

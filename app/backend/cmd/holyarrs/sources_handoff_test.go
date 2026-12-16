package main

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

// Through the real sign-in gate: only a settings person makes a code, and the
// add-on, signed in to nothing, saves the cookie with it once.
func TestSourceHandoffThroughTheGate(t *testing.T) {
	r := newAskRig(t)
	var src struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(r.owner.call("POST", "/api/v1/sources", `{"name":"TD","format":"site","site":"torrentday","api_key":"uid=1; pass=x"}`, 201), &src)
	id := strconv.FormatInt(src.ID, 10)
	r.ana.call("POST", "/api/v1/sources/"+id+"/handoff", "", http.StatusForbidden)
	var made struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(r.owner.call("POST", "/api/v1/sources/"+id+"/handoff", "", 200), &made)
	if len(made.Code) != 16 {
		t.Fatalf("code %q", made.Code)
	}
	send := func(body string) int {
		resp, err := http.Post(r.srv.URL+"/api/v1/sources/handoff", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if st := send(`{"code":"WRONGWRONGWRONG1","cookie":"uid=1; pass=y"}`); st != http.StatusForbidden {
		t.Fatalf("wrong code: %d", st)
	}
	// The site is not reachable from the test, so the check after the save fails; the save stands.
	if st := send(`{"code":"` + made.Code + `","cookie":"uid=1; pass=y","site":"https://www.torrentday.com/browse.php"}`); st != http.StatusOK {
		t.Fatalf("hand-off: %d", st)
	}
	if st := send(`{"code":"` + made.Code + `","cookie":"uid=1; pass=z"}`); st != http.StatusForbidden {
		t.Fatalf("second use: %d", st)
	}
	// A browser still signed in to HolyArrs sends its session along with no
	// CSRF header; the code alone decides.
	_ = json.Unmarshal(r.owner.call("POST", "/api/v1/sources/"+id+"/handoff", "", 200), &made)
	resp, err := r.owner.c.Post(r.srv.URL+"/api/v1/sources/handoff", "application/json", strings.NewReader(`{"code":"`+made.Code+`","cookie":"uid=1; pass=w"}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("signed-in browser: %d", resp.StatusCode)
	}
	// A browser add-on is another origin: Chrome marks it cross-site, Firefox
	// sends only its own Origin. Both reach the code check.
	for _, h := range []map[string]string{{"Origin": "chrome-extension://abc", "Sec-Fetch-Site": "cross-site"}, {"Origin": "moz-extension://abc"}} {
		var fresh struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal(r.owner.call("POST", "/api/v1/sources/"+id+"/handoff", "", 200), &fresh)
		req, _ := http.NewRequest("POST", r.srv.URL+"/api/v1/sources/handoff", strings.NewReader(`{"code":"`+fresh.Code+`","cookie":"a=b"}`))
		req.Header.Set("Content-Type", "application/json")
		for k, v := range h {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%v: %d", h, resp.StatusCode)
		}
	}
}

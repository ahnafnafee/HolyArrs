package hooks

import (
	"net/http"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// A page is the owner's alone until they open it to admins or everyone, and
// someone with an age limit gets in only when kids are let in too.
func TestPageAccess(t *testing.T) {
	g, _ := playRig(t)
	var allow string
	var kids bool
	g.h.Access = func(string, string) (string, bool) { return allow, kids }
	people := map[string]*webserver.Caller{
		"admin":  {Via: "session", UserID: 2, Role: webserver.RoleAdmin},
		"member": {Via: "session", UserID: 3, Role: webserver.RoleMember},
		"kid":    {Via: "session", UserID: 4, Role: webserver.RoleMember, MaxRating: "PG"},
		"nobody": nil,
	}
	for _, c := range []struct {
		allow string
		kids  bool
		may   string
	}{
		{"", false, ""},
		{"", true, ""},
		{"admins", false, "admin"},
		{"admins", true, "admin"},
		{"everyone", false, "admin member"},
		{"everyone", true, "admin member kid"},
	} {
		allow, kids = c.allow, c.kids
		for name, who := range people {
			may := strings.Contains(c.may, name)
			want := http.StatusNotFound
			if may {
				want = http.StatusOK
			}
			if w := g.do(who, "POST", "/api/v1/plugin-pages/player/p/open", ""); w.Code != want {
				t.Errorf("open for %q kids=%v by %s: %d", c.allow, c.kids, name, w.Code)
			}
			list := g.do(who, "GET", "/api/v1/plugin-pages", "").Body.String()
			if strings.Contains(list, `"id":"p"`) != may || strings.Contains(list, `"for"`) {
				t.Errorf("list for %q kids=%v by %s: %s", c.allow, c.kids, name, list)
			}
			if who == nil || may {
				continue
			}
			if w := g.do(who, "POST", "/api/v1/plugin-pages/player/call", `{"method":"GET","path":"/api/v1/titles"}`); w.Code != http.StatusNotFound {
				t.Errorf("call for %q kids=%v by %s: %d %s", c.allow, c.kids, name, w.Code, w.Body)
			}
		}
	}
	allow = "everyone"
	if list := g.do(owner, "GET", "/api/v1/plugin-pages", "").Body.String(); !strings.Contains(list, `"for":"everyone"`) {
		t.Errorf("the owner is told the choice: %s", list)
	}
	pinned := false
	g.h.Pinned = func() map[string]map[string]Place {
		if pinned {
			return map[string]map[string]Place{"player": {"p": {Section: "activity"}, "gone": {}}}
		}
		return nil
	}
	for _, on := range []bool{false, true} {
		pinned = on
		for _, who := range []*webserver.Caller{owner, people["member"]} {
			if list := g.do(who, "GET", "/api/v1/plugin-pages", "").Body.String(); strings.Contains(list, `"pinned":true,"place":{"section":"activity"}`) != on {
				t.Errorf("pinned %v: %s", on, list)
			}
		}
	}
}

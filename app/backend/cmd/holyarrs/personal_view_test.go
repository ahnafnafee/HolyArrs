package main

import (
	"fmt"
	"strings"
	"testing"
)

// Only someone who manages people switches a member's personal view; a save
// that leaves it out keeps it.
func TestPersonalViewSwitch(t *testing.T) {
	t.Parallel()
	k := newKidRig(t)
	path := fmt.Sprintf("/api/v1/users/%d", k.ana.id)
	if code, _ := k.ana.send("PUT", path, `{"personal_view": true}`); code != 403 {
		t.Fatalf("a member set it: %d", code)
	}
	on := func() bool {
		t.Helper()
		_, body := k.ana.send("GET", "/api/v1/calendar", "")
		return strings.Contains(body, `"personal":true`)
	}
	for _, c := range []struct {
		body string
		want bool
	}{{`{"hidden_parts": []}`, false}, {`{"personal_view": true}`, true}, {`{"hidden_parts": []}`, true}, {`{"personal_view": false}`, false}} {
		if code, body := k.owner.send("PUT", path, c.body); code != 200 {
			t.Fatalf("%s: %d %s", c.body, code, body)
		}
		if got := on(); got != c.want {
			t.Errorf("after %s: personal %v, want %v", c.body, got, c.want)
		}
	}
	if _, body := k.owner.send("GET", "/api/v1/calendar", ""); strings.Contains(body, `"personal"`) {
		t.Error("the owner got a personal Calendar")
	}
}

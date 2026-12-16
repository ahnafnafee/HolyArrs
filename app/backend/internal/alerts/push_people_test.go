package alerts

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func pushedUsers(t *testing.T, calls []appCall) []string {
	var users []string
	for _, c := range calls {
		f, _ := url.ParseQuery(c.body)
		users = append(users, f.Get("user"))
	}
	return users
}

// Same key twice (one with spaces) gets one message; a malformed key is skipped.
func TestPushoverSharedKeyOnce(t *testing.T) {
	s, v := open(t)
	ctx := context.Background()
	good := strings.Repeat("g", 30)
	base, got := fakeApp(t, func(int) (int, string) { return 200, `{"status":1}` })
	t.Setenv("HOLYARRS_PUSHOVER_URL", base)
	a, err := Add(ctx, s, v, Input{Name: "Push", Kind: "pushover", UserKey: pushUser, AppToken: pushToken, AllowLocal: &yes}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	snd := &Sender{Store: s, Vault: v, Backoff: []time.Duration{time.Millisecond}}
	m := Message{Moment: MomentReady, Subject: "Ready: Dune", People: []Person{{Name: "Ann", PushoverKey: good}, {Name: "Ann2", PushoverKey: " " + good + " "}, {Name: "Bo", PushoverKey: "short"}}}
	if err := snd.SendOne(ctx, a, m); err != nil {
		t.Fatal(err)
	}
	if u := pushedUsers(t, got()); len(u) != 1 || u[0] != good {
		t.Fatalf("sent to %v", u)
	}
}

// Pushover refuses one person's key: the other still gets it once, the error
// names who, and nobody is sent it twice.
func TestPushoverOneKeyRefused(t *testing.T) {
	s, v := open(t)
	ctx := context.Background()
	ann, bo := strings.Repeat("a", 30), strings.Repeat("b", 30)
	base, got := fakeApp(t, func(n int) (int, string) {
		if n == 2 {
			return 400, `{"status":0,"errors":["user identifier is not a valid user"]}`
		}
		return 200, `{"status":1}`
	})
	t.Setenv("HOLYARRS_PUSHOVER_URL", base)
	a, err := Add(ctx, s, v, Input{Name: "Push", Kind: "pushover", UserKey: pushUser, AppToken: pushToken, AllowLocal: &yes}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	snd := &Sender{Store: s, Vault: v, Backoff: []time.Duration{time.Millisecond, time.Millisecond}}
	err = snd.SendOne(ctx, a, Message{Moment: MomentReady, Subject: "Ready: Dune", People: []Person{{Name: "Ann", PushoverKey: ann}, {Name: "Bo", PushoverKey: bo}}})
	if err == nil || !strings.Contains(err.Error(), "Bo") {
		t.Fatalf("err %v", err)
	}
	if u := pushedUsers(t, got()); len(u) != 2 || u[0] != ann || u[1] != bo {
		t.Fatalf("sent to %v", u)
	}
}

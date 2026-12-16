package metadata

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// fakeSimkl plays Simkl's device sign-in, token refresh and activities.
type fakeSimkl struct {
	mu       sync.Mutex
	polls    int // device token asks
	approved bool
	n        int // tokens handed out
	busy     int // 429 answers still to give
	fail     int // a status the token check answers with, when set
	calls    map[string]int
}

func (f *fakeSimkl) serve(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.calls[r.URL.Path]++
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch r.URL.Path {
		case "/oauth2/device":
			_ = json.NewEncoder(w).Encode(map[string]any{"device_code": "dev", "user_code": "SIM123", "verification_uri": "https://simkl.com/pin", "expires_in": 3600, "interval": 5})
		case "/oauth2/token":
			if r.Header.Get("simkl-api-key") != "sid" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if body["grant_type"] == "refresh_token" {
				if !strings.HasPrefix(body["refresh_token"], "ref-") {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
			} else {
				f.polls++
				if f.fail != 0 {
					w.WriteHeader(f.fail)
					return
				}
				switch {
				case f.polls == 1:
					w.WriteHeader(http.StatusBadRequest)
					_, _ = w.Write([]byte(`{"error":"slow_down"}`))
					return
				case !f.approved:
					w.WriteHeader(http.StatusBadRequest)
					_, _ = w.Write([]byte(`{"error":"authorization_pending"}`))
					return
				}
			}
			f.n++
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "acc-" + string(rune('0'+f.n)), "refresh_token": "ref-" + string(rune('0'+f.n)), "expires_in": 7 * 86400})
		case "/sync/activities":
			if f.busy > 0 {
				f.busy--
				w.Header().Set("Retry-After", "2")
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer acc-") || r.Header.Get("simkl-api-key") != "sid" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"all":"2026-12-01T00:00:00Z","movies":{"all":"2026-12-01T00:00:00Z","plantowatch":"2026-11-30T00:00:00Z"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func simklRig(t *testing.T, f *fakeSimkl, now *time.Time) (*SimklAuth, *[]time.Duration) {
	ta := traktAuthRig(t, newFakeTrakt(t), now)
	var slept []time.Duration
	a := &SimklAuth{Secrets: ta.Secrets, Base: f.serve(t).URL, Now: func() time.Time { return *now },
		Sleep: func(_ context.Context, d time.Duration) error { slept = append(slept, d); return nil }}
	return a, &slept
}

// TestSimklDeviceSignIn: the sign-in needs the owner's client id,
// waits while Simkl says pending, waits 5 s longer after slow_down, ends on
// its own after 15 minutes (Simkl never says no), and keeps the tokens for
// that person only.
func TestSimklDeviceSignIn(t *testing.T) {
	ctx := context.Background()
	f := &fakeSimkl{calls: map[string]int{}}
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	a, _ := simklRig(t, f, &now)
	ana := database.Actor{Kind: "user", ID: 2}
	if _, err := a.StartSignIn(ctx, 2, ana); !errors.Is(err, ErrSimklNoApp) {
		t.Fatalf("no app: %v", err)
	}
	if err := a.Secrets.SetSetting(ctx, SimklKeyGroup, SimklKeyName, "sid", database.System); err != nil {
		t.Fatal(err)
	}
	code, err := a.StartSignIn(ctx, 2, ana)
	if err != nil || code.UserCode != "SIM123" || code.VerificationURL != "https://simkl.com/pin" || code.ExpiresIn != 900 {
		t.Fatalf("start %+v %v", code, err)
	}
	if s, _ := a.CheckSignIn(ctx, 2); s != TraktWaiting {
		t.Fatalf("slow_down: %q", s)
	}
	now = now.Add(6 * time.Second) // within interval + 5 s: Simkl is not asked
	if s, _ := a.CheckSignIn(ctx, 2); s != TraktWaiting || f.polls != 1 {
		t.Fatalf("asked too soon: %q, %d asks", s, f.polls)
	}
	now = now.Add(5 * time.Second)
	if s, _ := a.CheckSignIn(ctx, 2); s != TraktWaiting || f.polls != 2 {
		t.Fatalf("pending: %q, %d asks", s, f.polls)
	}
	f.approved = true
	now = now.Add(11 * time.Second)
	if s, err := a.CheckSignIn(ctx, 2); s != TraktSignedIn || err != nil {
		t.Fatalf("approved %q %v", s, err)
	}
	if !a.SignedIn(ctx, 2) || a.SignedIn(ctx, 1) {
		t.Fatal("signed in the wrong person")
	}
	if st := a.Status(ctx, 2); !st.SignedIn || st.On {
		t.Fatalf("status %+v (the switch starts off)", st)
	}
	// Never approved: the wait ends after 15 minutes.
	f.approved = false
	if _, err := a.StartSignIn(ctx, 1, database.Actor{Kind: "user", ID: 1}); err != nil {
		t.Fatal(err)
	}
	now = now.Add(15*time.Minute + time.Second)
	if s, _ := a.CheckSignIn(ctx, 1); s != TraktExpired {
		t.Fatalf("after 15 minutes %q", s)
	}
}

// TestSimklRefreshAndBusy: an access token that ends within a day
// is refreshed first; a 429 is waited out as long as Retry-After says, once;
// a refused token ends only that person's sign-in.
func TestSimklRefreshAndBusy(t *testing.T) {
	ctx := context.Background()
	f := &fakeSimkl{calls: map[string]int{}, approved: true, polls: 1}
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	a, slept := simklRig(t, f, &now)
	if err := a.Secrets.SetSetting(ctx, SimklKeyGroup, SimklKeyName, "sid", database.System); err != nil {
		t.Fatal(err)
	}
	for _, p := range []int64{1, 2} {
		if _, err := a.StartSignIn(ctx, p, database.Actor{Kind: "user", ID: p}); err != nil {
			t.Fatal(err)
		}
		if s, err := a.CheckSignIn(ctx, p); s != TraktSignedIn || err != nil {
			t.Fatalf("sign-in %d: %q %v", p, s, err)
		}
	}
	f.busy = 1
	act, err := a.Activities(ctx, 2)
	if err != nil || act.Stamp("movies", "plantowatch") != "2026-11-30T00:00:00Z" || act.Stamp("shows", "") != "2026-12-01T00:00:00Z" {
		t.Fatalf("activities %+v %v", act, err)
	}
	if len(*slept) != 1 || (*slept)[0] != 2*time.Second {
		t.Fatalf("waited %v, want 2s from Retry-After", *slept)
	}
	now = now.Add(6*24*time.Hour + time.Hour)
	if _, tok, err := a.Access(ctx, 2); err != nil || tok != "acc-3" {
		t.Fatalf("refreshed %q %v", tok, err)
	}
	a.Refused(ctx, 2, "acc-3")
	if a.SignedIn(ctx, 2) || !a.SignedIn(ctx, 1) {
		t.Fatal("a refusal ended the wrong sign-in")
	}
	if err := a.Read(ctx, 2, "/sync/activities", &map[string]any{}); !errors.Is(err, ErrSimklSignedOut) {
		t.Fatalf("signed out read: %v", err)
	}
}

// TestSimklCheckSaysWhatWentWrong: only authorization_pending and
// slow_down mean "still waiting". Simkl turning down the client id, or not
// answering, is said plainly instead of waiting out the 15 minutes.
func TestSimklCheckSaysWhatWentWrong(t *testing.T) {
	ctx := context.Background()
	f := &fakeSimkl{calls: map[string]int{}, polls: 1}
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	a, _ := simklRig(t, f, &now)
	if err := a.Secrets.SetSetting(ctx, SimklKeyGroup, SimklKeyName, "sid", database.System); err != nil {
		t.Fatal(err)
	}
	if _, err := a.StartSignIn(ctx, 2, database.Actor{Kind: "user", ID: 2}); err != nil {
		t.Fatal(err)
	}
	if s, err := a.CheckSignIn(ctx, 2); s != TraktWaiting || err != nil {
		t.Fatalf("pending: %q %v", s, err)
	}
	for _, c := range []struct {
		status int
		want   error
	}{{http.StatusUnauthorized, ErrSimklRefusedApp}, {http.StatusForbidden, ErrSimklRefusedApp}, {http.StatusBadGateway, ErrSimklDown}} {
		f.fail = c.status
		now = now.Add(time.Minute)
		if s, err := a.CheckSignIn(ctx, 2); !errors.Is(err, c.want) {
			t.Errorf("HTTP %d: %q %v, want %v", c.status, s, err, c.want)
		}
	}
}

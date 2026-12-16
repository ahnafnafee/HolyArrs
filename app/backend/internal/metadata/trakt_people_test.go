package metadata

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// TestTraktEachPersonOwnSignIn: two people sign in on their own,
// each with their own device code and tokens; a token Trakt refuses ends
// only that person's sign-in, and a sign-out of one leaves the other.
func TestTraktEachPersonOwnSignIn(t *testing.T) {
	ctx := context.Background()
	f := newFakeTrakt(t)
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	a := traktAuthRig(t, f, &now)
	owner, ana := database.Actor{Kind: "user", ID: 1}, database.Actor{Kind: "user", ID: 2}
	if err := a.Secrets.SetSetting(ctx, TraktKeyGroup, TraktKeyName, "cid", owner); err != nil {
		t.Fatal(err)
	}
	f.approved = true
	for _, p := range []database.Actor{owner, ana} {
		if _, err := a.StartSignIn(ctx, p.ID, p); err != nil {
			t.Fatal(err)
		}
	}
	// Ana's code does not sign the owner in.
	if s, err := a.CheckSignIn(ctx, 2, false); s != TraktSignedIn || err != nil {
		t.Fatalf("Ana's sign-in %q %v", s, err)
	}
	if a.SignedIn(ctx, 1) || !a.Status(ctx, 1).Waiting {
		t.Fatal("Ana's sign-in signed the owner in")
	}
	if s, err := a.CheckSignIn(ctx, 1, true); s != TraktSignedIn || err != nil {
		t.Fatalf("owner's sign-in %q %v", s, err)
	}
	_, ownerTok, _ := a.Access(ctx, 1)
	_, anaTok, _ := a.Access(ctx, 2)
	if ownerTok == "" || anaTok == "" || ownerTok == anaTok {
		t.Fatalf("tokens owner %q Ana %q", ownerTok, anaTok)
	}
	if st := a.Status(ctx, 2); !st.SignedIn || st.On || st.PersonID != 2 {
		t.Fatalf("Ana's status %+v (her switch starts off)", st)
	}
	if st := a.Status(ctx, 1); !st.On {
		t.Fatalf("owner's status %+v", st)
	}
	if got, _ := a.Readers(ctx); len(got) != 1 || got[0] != 1 {
		t.Fatalf("readers %v, want only the owner", got)
	}
	if err := a.SetOn(ctx, 2, true); err != nil {
		t.Fatal(err)
	}
	if got, _ := a.Readers(ctx); len(got) != 2 {
		t.Fatalf("readers %v after Ana turned it on", got)
	}
	// Trakt refuses Ana's token: only Ana is signed out.
	a.Refused(ctx, 2, ownerTok) // not her token: nothing happens
	if !a.SignedIn(ctx, 2) {
		t.Fatal("another person's token ended Ana's sign-in")
	}
	a.Refused(ctx, 2, anaTok)
	if a.SignedIn(ctx, 2) || !a.SignedIn(ctx, 1) {
		t.Fatalf("after Ana's refusal: Ana %v, owner %v", a.SignedIn(ctx, 2), a.SignedIn(ctx, 1))
	}
	if st := a.Status(ctx, 2); st.Problem == "" || st.Username != "" {
		t.Fatalf("Ana's status after refusal %+v", st)
	}
	if err := a.Read(ctx, 2, "/sync/watched/movies", &[]any{}); !errors.Is(err, ErrTraktSignedOut) {
		t.Fatalf("Ana reads signed out: %v", err)
	}
	if err := a.SignOut(ctx, 1, owner); err != nil {
		t.Fatal(err)
	}
	if a.SignedIn(ctx, 1) {
		t.Fatal("owner still signed in")
	}
	// The tokens' secrets are gone with the sign-ins.
	var n int
	if err := a.Secrets.Store().Read().QueryRow("SELECT count(*) FROM secrets WHERE kind = 'trakt_tokens'").Scan(&n); err != nil || n != 0 {
		t.Fatalf("token secrets left: %d %v", n, err)
	}
}

// TestTraktOldSignInMoves: the one sign-in kept before goes to the
// owner, even when an admin made it (trakt_oauth_person names them), so the
// owner's Trakt tab and reviews keep working. With no owner yet the old
// sign-in is kept, not wiped, and moves once there is one.
func TestTraktOldSignInMoves(t *testing.T) {
	ctx := context.Background()
	f := newFakeTrakt(t)
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	a := traktAuthRig(t, f, &now)
	owner := int64(0)
	a.OwnerID = func(context.Context) int64 { return owner }
	f.valid = "access-old"
	for k, v := range map[string]string{TraktKeyName: "cid", traktAccessName: "access-old", traktRefreshName: "rfrsh-old",
		traktExpiresName: now.Add(48 * time.Hour).Format(time.RFC3339), traktUserName: "pawel", traktPersonName: "2"} {
		if err := a.Secrets.SetSetting(ctx, TraktKeyGroup, k, v, database.System); err != nil {
			t.Fatal(err)
		}
	}
	if a.SignedIn(ctx, 1) || a.SignedIn(ctx, 2) {
		t.Fatal("moved with no owner")
	}
	if v := a.setting(ctx, traktAccessName); v != "access-old" {
		t.Fatalf("no owner wiped the old sign-in: %q", v)
	}
	owner = 1
	st := a.Status(ctx, 1)
	if !st.SignedIn || st.Username != "pawel" || !st.On || st.ExpiresAt == nil {
		t.Fatalf("moved sign-in %+v", st)
	}
	if a.SignedIn(ctx, 2) {
		t.Fatal("the sign-in moved to the admin who made it, not the owner")
	}
	if _, tok, err := a.Access(ctx, 1); tok != "access-old" || err != nil {
		t.Fatalf("moved token %q %v", tok, err)
	}
	for _, k := range []string{traktAccessName, traktRefreshName, traktUserName, traktPersonName} {
		if v := a.setting(ctx, k); v != "" {
			t.Fatalf("old setting %s kept %q", k, v)
		}
	}
	if got, _ := a.Readers(ctx); len(got) != 1 || got[0] != 1 {
		t.Fatalf("readers %v", got)
	}
}

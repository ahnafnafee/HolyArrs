package alerts

import (
	"context"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// A webhook secret typed with whitespace around it is stored without it; the
// mail password is a password and is kept as typed.
func TestWebhookSecretTrimmed(t *testing.T) {
	s, v := open(t)
	ctx := context.Background()
	a, err := Add(ctx, s, v, Input{Name: "H", Kind: "webhook", URL: "https://x.example.com/h", Secret: " hk-1 \n", Moments: []string{MomentReady}}, domain.System)
	if err != nil || a.PasswordSecretID == nil {
		t.Fatalf("add %+v %v", a, err)
	}
	if got, err := v.Get(ctx, *a.PasswordSecretID); err != nil || got != "hk-1" {
		t.Fatalf("stored %q, %v", got, err)
	}
	if got, _ := secretFor("email", Input{Password: " p "}); got != " p " {
		t.Fatalf("mail password %q", got)
	}
}

// A blank-only secret counts as no secret: the stored one never follows the
// webhook to another host.
func TestWebhookBlankSecretStaysOnHost(t *testing.T) {
	s, v := open(t)
	ctx := context.Background()
	a, err := Add(ctx, s, v, Input{Name: "H", Kind: "webhook", URL: "https://x.example.com/h", Secret: "hk-1", Moments: []string{MomentReady}}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Change(ctx, s, v, a.ID, Input{Name: "H", URL: "https://elsewhere.example.com/hook", Secret: "   ", Moments: a.Moments}, domain.System); err != ErrSecretAgain {
		t.Fatalf("blank secret moved to another host: %v", err)
	}
}

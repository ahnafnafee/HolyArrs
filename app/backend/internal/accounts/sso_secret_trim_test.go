package accounts

import (
	"context"
	"testing"
)

// A client secret typed with whitespace around it is stored without it, and a
// padded one already stored is trimmed when single sign-on starts.
func TestSSOClientSecretTrimmed(t *testing.T) {
	f, own, idp := ssoFixture(t)
	save := map[string]any{"on": true, "issuer": idp.srv.URL, "client_id": "holyarrs", "client_secret": " s3cret\n"}
	if resp, out := own.do(t, f, "PUT", "/api/v1/auth/sso", ssoBody(t, save)); resp.StatusCode != 200 {
		t.Fatalf("save: %d %s", resp.StatusCode, out)
	}
	ctx := context.Background()
	id := f.a.savedOIDCNow(ctx).SecretID
	if got, err := f.a.vault.Get(ctx, id); err != nil || got != "s3cret" {
		t.Fatalf("stored %q, %v", got, err)
	}
	if err := f.a.vault.Set(ctx, id, " s3cret "); err != nil {
		t.Fatal(err)
	}
	again := New(f.s, Options{Vault: f.a.vault, fastHash: true, SSO: SSOOptions{SavedLimits: OIDCLimits{AllowLoopbackHTTP: true}}})
	t.Cleanup(again.Close)
	if o := again.ssoNow().oidc; o == nil || o.opt.ClientSecret != "s3cret" {
		t.Fatalf("running secret not trimmed: %+v", o)
	}
}

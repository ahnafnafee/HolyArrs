package accounts

import (
	"context"
	"strings"
	"testing"
)

// The old apps' names (SONARR__AUTH__APIKEY shape) set the owner and the key
// from the value itself, in any case of the name.
func TestEnvSetupArrNames(t *testing.T) {
	cases := []struct {
		name, user, pw, wantOwner string
	}{
		{"user and password", "river", "a long enough phrase", "river"},
		{"password only is admin, as in Sonarr", "", "a long enough phrase", "admin"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			clearEnvSetup(t)
			f := setup(t, Options{})
			if c.user != "" {
				t.Setenv(EnvOwnerName, c.user) // what startup.ApplyArrNames sets from INITIALUSERNAME
			}
			t.Setenv("holyarrs__auth__initialpassword", c.pw+"\n")
			k := envKeyValue()
			t.Setenv("HOLYARRS__AUTH__APIKEY", " "+k+" ")
			if err := applyEnv(t, f.a); err != nil {
				t.Fatal(err)
			}
			name, hash := ownerRow(t, f)
			if name != c.wantOwner || !CheckPassword(hash, c.pw) {
				t.Fatalf("owner %q, password matches %v", name, CheckPassword(hash, c.pw))
			}
			if who, ok := f.a.checkKey(context.Background(), k); !ok || who.KeyLabel != envKeyLabel {
				t.Fatalf("key: %v %+v", ok, who)
			}
			// Next start with the same values: one key, the owner untouched.
			if err := applyEnv(t, f.a); err != nil || envKeyCount(t, f) != 1 {
				t.Fatalf("restart: %v, %d keys", err, envKeyCount(t, f))
			}
		})
	}
}

func TestEnvSetupArrNamesRefused(t *testing.T) {
	k := envKeyValue()
	cases := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"key in both shapes", map[string]string{"HOLYARRS__AUTH__APIKEY": k, EnvAPIKey: "x"}, "both set"},
		{"password in both shapes", map[string]string{"HOLYARRS__AUTH__INITIALPASSWORD": "a long enough phrase", EnvOwnerPassword: "x", EnvOwnerName: "river"}, "both set"},
		{"a Sonarr-style hex key", map[string]string{"HOLYARRS__AUTH__APIKEY": "0123456789abcdef0123456789abcdef"}, "HOLYARRS__AUTH__APIKEY: the key needs hak_"},
		{"user without password", map[string]string{EnvOwnerName: "river"}, "set both"},
		{"scopes without a key", map[string]string{EnvAPIKeyScopes: "read"}, "without"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			clearEnvSetup(t)
			for k, v := range c.env {
				t.Setenv(k, v)
			}
			_, err := ReadEnvSetup()
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want %q", err, c.want)
			}
			if strings.Contains(err.Error(), k) || strings.Contains(err.Error(), "phrase") {
				t.Fatalf("error shows a secret: %v", err)
			}
		})
	}
}

// A short password from the variable names the variable, never the value.
func TestEnvSetupArrPasswordProblemNamesTheVariable(t *testing.T) {
	clearEnvSetup(t)
	f := setup(t, Options{})
	t.Setenv("HOLYARRS__AUTH__INITIALPASSWORD", "short")
	err := applyEnv(t, f.a)
	if err == nil || !strings.Contains(err.Error(), "HOLYARRS__AUTH__INITIALPASSWORD") || strings.Contains(err.Error(), "short\"") {
		t.Fatalf("got %v", err)
	}
}

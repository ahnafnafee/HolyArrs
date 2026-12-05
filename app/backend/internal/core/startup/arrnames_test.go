package startup

import (
	"strings"
	"testing"
)

func TestApplyArrNames(t *testing.T) {
	cases := []struct {
		name    string
		environ []string
		before  map[string]string
		want    map[string]string
		err     string
		notes   int
	}{
		{name: "port and url base", environ: []string{"HOLYARRS__SERVER__PORT=8080", "HOLYARRS__SERVER__URLBASE=/holyarrs"},
			want: map[string]string{"HOLYARRS_PORT": "8080", "HOLYARRS_URL_BASE": "/holyarrs"}},
		{name: "any case, as in the old apps", environ: []string{"holyarrs__server__port=8080", "HolyArrs__Auth__InitialUsername=river"},
			want: map[string]string{"HOLYARRS_PORT": "8080", "HOLYARRS_OWNER_NAME": "river"}},
		{name: "bind address with port", environ: []string{"HOLYARRS__SERVER__BINDADDRESS=10.0.0.5", "HOLYARRS__SERVER__PORT=8080"},
			want: map[string]string{"HOLYARRS_ADDR": "10.0.0.5:8080"}},
		{name: "bind star is every address, default port", environ: []string{"HOLYARRS__SERVER__BINDADDRESS=*"},
			want: map[string]string{"HOLYARRS_ADDR": ":6262"}},
		{name: "ipv6 bind", environ: []string{"HOLYARRS__SERVER__BINDADDRESS=::1"},
			want: map[string]string{"HOLYARRS_ADDR": "[::1]:6262"}},
		{name: "same value in both shapes is fine", environ: []string{"HOLYARRS__SERVER__PORT=8080"},
			before: map[string]string{"HOLYARRS_PORT": "8080"}, want: map[string]string{"HOLYARRS_PORT": "8080"}},
		{name: "different values are refused", environ: []string{"HOLYARRS__SERVER__PORT=8080"},
			before: map[string]string{"HOLYARRS_PORT": "9090"}, err: "HOLYARRS__SERVER__PORT and HOLYARRS_PORT"},
		{name: "empty value is skipped", environ: []string{"HOLYARRS__SERVER__PORT="}, want: map[string]string{"HOLYARRS_PORT": ""}},
		{name: "unknown names are a note, not an error", environ: []string{"HOLYARRS__LOG__LEVEL=debug", "HOLYARRS__=x"}, notes: 1},
		{name: "secrets are left for their reader", environ: []string{"HOLYARRS__AUTH__APIKEY=hak_x", "HOLYARRS__AUTH__INITIALPASSWORD=p"},
			want: map[string]string{"HOLYARRS_API_KEY_FILE": "", "HOLYARRS_OWNER_PASSWORD_FILE": ""}},
		{name: "our own names are not touched", environ: []string{"HOLYARRS_PORT=1", "HOLYARRS_X__Y=2"}, want: map[string]string{"HOLYARRS_PORT": ""}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			env := map[string]string{}
			for k, v := range c.before {
				env[k] = v
			}
			notes, err := ApplyArrNames(c.environ, func(k string) string { return env[k] }, func(k, v string) error { env[k] = v; return nil })
			if c.err != "" {
				if err == nil || !strings.Contains(err.Error(), c.err) {
					t.Fatalf("err %v, want %q", err, c.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			for k, v := range c.want {
				if env[k] != v {
					t.Errorf("%s = %q, want %q", k, env[k], v)
				}
			}
			if len(notes) != c.notes {
				t.Errorf("notes %q, want %d", notes, c.notes)
			}
		})
	}
}

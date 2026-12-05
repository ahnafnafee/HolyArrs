package outbound

import "testing"

// A stored proxy username with whitespace around it is trimmed when parsed;
// the password is kept as typed.
func TestParseProxyTrimsUsernameNotPassword(t *testing.T) {
	p, err := ParseProxy(ProxySettings{Type: "http", Host: "proxy.lan", Port: "3128", Username: " u ", Password: " p "})
	if err != nil || p == nil {
		t.Fatal(p, err)
	}
	if p.user != "u" || p.pass != " p " {
		t.Fatalf("user %q pass %q", p.user, p.pass)
	}
}

package health

import (
	"context"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// A proxy username typed with whitespace around it is stored without it; the
// password keeps its spaces.
func TestProxyUsernameTrimmedPasswordKept(t *testing.T) {
	srv, s, v := proxyServer(t, "owner")
	proxyCall(t, srv, "PUT", `{"type":"socks5","host":"proxy.lan","port":1080,"username":" me ","password":" pw ","bypass_local":true}`, 200)
	raw, _ := database.Setting(context.Background(), s.Read(), "this_app", "proxy")
	if !strings.Contains(raw, `"username":"me"`) {
		t.Fatalf("settings row: %s", raw)
	}
	if pw, _ := v.Setting(context.Background(), "this_app", "proxy_password"); pw != " pw " {
		t.Fatalf("vault = %q", pw)
	}
}

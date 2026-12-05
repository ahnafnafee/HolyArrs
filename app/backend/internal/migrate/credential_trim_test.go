package migrate

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

// A key and a user name typed to read another app lose the whitespace around
// them; a password is kept byte for byte.
func TestSourceFromTrimsKeyAndUser(t *testing.T) {
	const pass = "  pa ss\t"
	pw, _ := json.Marshal(pass)
	body := `{"kind":"radarr","url":"http://radarr.example","key":" \tabc123\n","username":"  lab\n","password":` + string(pw) + `}`
	r := httptest.NewRequest("POST", "/api/v1/migrate/read", strings.NewReader(body))
	var in MigrateSourceInput
	h := &Handlers{}
	rec := httptest.NewRecorder()
	src, _, ok := h.sourceFrom(rec, r, &in)
	if !ok {
		t.Fatalf("source refused: %s", rec.Body)
	}
	if src.Key != "abc123" || src.Username != "lab" {
		t.Errorf("key %q user %q, want trimmed", src.Key, src.Username)
	}
	if src.Password != pass {
		t.Errorf("password %q, want %q", src.Password, pass)
	}
}

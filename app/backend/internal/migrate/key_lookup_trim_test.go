package migrate

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The user name typed for a key lookup is trimmed before the app is signed in
// to; the password goes as typed.
func TestKeyLookupTrimsUserNotPassword(t *testing.T) {
	var gotUser, gotPass string
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/initialize.json" {
			http.NotFound(w, r)
			return
		}
		u, p, has := r.BasicAuth()
		if !has {
			w.Header().Set("WWW-Authenticate", `Basic realm="Radarr"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		gotUser, gotPass = u, p
		_, _ = w.Write([]byte(`{"apiKey":"` + lookupKey + `"}`))
	}))
	t.Cleanup(app.Close)
	h := &Handlers{}
	body := `{"kind":"radarr","url":"` + app.URL + `","allow_local_network":true,"username":"  ` + testUser + `\n","password":" ` + testPass + ` "}`
	h.keyLookup(httptest.NewRecorder(), httptest.NewRequest("POST", "/api/v1/migrate/key-lookup", strings.NewReader(body)))
	if gotUser != testUser {
		t.Errorf("user %q, want %q", gotUser, testUser)
	}
	if gotPass != " "+testPass+" " {
		t.Errorf("password %q, want it as typed", gotPass)
	}
}

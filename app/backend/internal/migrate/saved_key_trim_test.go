package migrate

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/migrate/secretsfile"
)

// A key saved with whitespace around it (by an older build) is trimmed when
// it is used for a read again, so the app accepts it.
func TestSavedKeyPaddedIsTrimmed(t *testing.T) {
	ctx := context.Background()
	st, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	v, err := secrets.Open(ctx, st, make([]byte, secrets.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	appURL, key := radarrAPIKeyed(t, "S3CR3T_KEY_PAD", nil)
	c := secretsfile.MoveCredential{Address: appURL, APIKey: " \t" + key + "\n", AllowLocalNetwork: true}
	if err := secretsfile.SaveMoveCredential(ctx, st, v, "radarr", c, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	r := webserver.NewRouter()
	h := &Handlers{Store: st, Secrets: v, Mover: func() *Mover { return nil }, SafeMode: func() bool { return false }}
	h.Routes(r)
	owner := webserver.ContextWith(ctx, webserver.Caller{UserID: 1, Name: "owner", Role: webserver.RoleOwner, Via: "session"})
	body := `{"kind":"radarr","url":"` + appURL + `","use_saved_key":true}`
	req := httptest.NewRequest("POST", "/api/v1/migrate/read", strings.NewReader(body)).WithContext(owner)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("read: %d %s", rec.Code, rec.Body)
	}
}

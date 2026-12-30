package migrate

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// An API key makes an admin through an import only with the control scope,
// like on the People page.
func TestImportAdminChoiceNeedsControlScope(t *testing.T) {
	t.Parallel()
	read := func(scopes []string) bool {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/migrate/moves", strings.NewReader(`{"snapshots":[1],"people":{"a":"admin"}}`))
		r.Header.Set("Content-Type", "application/json")
		r = r.WithContext(webserver.ContextWith(r.Context(), webserver.Caller{UserID: 1, Role: webserver.RoleOwner, Via: "api_key", Scopes: scopes}))
		_, ok := moveInput(httptest.NewRecorder(), r)
		return ok
	}
	if read([]string{webserver.ScopeAdmin}) {
		t.Fatal("a key without control made an admin")
	}
	if !read([]string{webserver.ScopeControl}) {
		t.Fatal("a key with control was refused")
	}
}

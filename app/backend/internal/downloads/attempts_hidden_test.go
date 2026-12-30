package downloads

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// Someone with a hidden Library part or an age-rating limit still sees the send
// record, to give it up, but not the Release name.
func TestAttemptNamesKeptFromLimitedCallers(t *testing.T) {
	w, m, d := journalWorld(t)
	ctx := context.Background()
	e := &attemptEngine{add: func(AddRequest) (string, error) { return "", errors.Join(ErrUncertain, errors.New("timed out")) }}
	m.Engine = func(domain.Downloader) (Engine, error) { return e, nil }
	if _, err := m.Grab(ctx, w.slotID, w.relID, domain.System); !errors.Is(err, ErrUncertain) {
		t.Fatal(err)
	}
	var name string
	if err := w.s.Read().QueryRowContext(ctx, "SELECT name FROM releases WHERE id = ?", w.relID).Scan(&name); err != nil || name == "" {
		t.Fatal(name, err)
	}
	mux := http.NewServeMux()
	(&Web{Store: w.s, Downloads: m}).Routes(mux)
	settings := webserver.Caller{UserID: 2, Role: webserver.RoleAdmin, Perms: []webserver.Perm{webserver.PermSettings}, Via: "session"}
	hidden, rated := settings, settings
	hidden.HiddenParts = []string{"music"}
	rated.MaxRating = "PG"
	for _, c := range []struct {
		who  string
		as   webserver.Caller
		want string
	}{
		{"owner", webserver.Caller{UserID: 1, Role: webserver.RoleOwner, Via: "session"}, name},
		{"settings, no limits", settings, name},
		{"hidden part", hidden, ""},
		{"age-rating limit", rated, ""},
	} {
		t.Run(c.who, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/api/v1/downloaders/"+strconv.FormatInt(d.ID, 10)+"/attempts", nil)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, r.WithContext(webserver.ContextWith(r.Context(), c.as)))
			var out struct {
				Attempts []DownloaderAttemptView `json:"attempts"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusOK || len(out.Attempts) != 1 {
				t.Fatal(rec.Code, rec.Body.String(), err)
			}
			if got := out.Attempts[0]; got.ReleaseName != c.want || got.State != "pending" || got.ReleaseID != w.relID {
				t.Fatalf("got %+v, want name %q", got, c.want)
			}
		})
	}
}

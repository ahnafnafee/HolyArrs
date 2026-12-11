package downloads

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// An automatic grab names the person who asked only when the request is for
// the copy and the parts the download brings: 4K, a quality line kept apart,
// future episodes and albums included. Anything else keeps the title's adder.
func TestRequestedByFollowsTheRequestedCopy(t *testing.T) {
	t.Parallel()
	x := seed41(t, mediafiles.SlotDownloading, "downloading")
	exec41(t, x.s, `INSERT INTO users(id, created_at, created_by, updated_at, updated_by, name, role, password_hash) VALUES
		(1, 't', '{}', 't', '{}', 'owner', 'owner', 'x'), (2, 't', '{}', 't', '{}', 'ana', 'member', 'x')`)
	exec41(t, x.s, `UPDATE titles SET created_by = '{"id":1,"kind":"user"}'`)
	exec41(t, x.s, `UPDATE downloads SET started_by = '{"id":9,"kind":"job"}', created_at = '2026-01-02T00:00:00.5Z'`)
	exec41(t, x.s, `INSERT INTO asks (id, created_at, created_by, updated_at, updated_by, kind, tmdb_id, name, state, title_id, asked_by, asked_at, decided_by, decided_at)
		SELECT 1, 't', '{}', 't', '{}', 'movie', '1', name, 'approved', id, 2, '2026-01-01T00:00:00Z', 1, '2026-01-02T00:00:00.1Z' FROM titles`)
	owner := webserver.Caller{UserID: 1, Role: webserver.RoleOwner, Perms: []webserver.Perm{webserver.PermManageLibrary}, Via: "session"}
	for _, c := range []struct{ name, sql, want string }{
		{"plain movie, decided a split second before", ``, "ana"},
		{"4K request, 4K copy", `UPDATE asks SET four_k = 1, quality = '4k', quality_extra = 1; UPDATE versions SET four_k = 1`, "ana"},
		{"4K request, plain copy", `UPDATE versions SET four_k = 0`, "owner"},
		{"line kept apart, its own copy", `UPDATE asks SET four_k = 0, quality = 'own-remux'; UPDATE versions SET ask_line = 'own-remux', is_main = 0`, "ana"},
		{"line kept apart, another copy", `UPDATE versions SET ask_line = 'own-hdr'`, "owner"},
		{"line shared with the plain copy", `UPDATE asks SET quality = 'hd'; UPDATE versions SET ask_line = '', is_main = 1`, "ana"},
		{"plain request, plain main copy", `UPDATE asks SET quality = '', quality_extra = 0; UPDATE versions SET ask_line = '', is_main = 1`, "ana"},
		{"whole show", `UPDATE titles SET kind = 'show'; UPDATE items SET kind = 'episode', numbers = '{"season":3,"episode":1}', air_date = '2025-06-01'; UPDATE asks SET kind = 'show'`, "ana"},
		{"one episode asked for", `UPDATE asks SET episodes = '[{"season":3,"episodes":[1]}]'`, "ana"},
		{"another episode asked for", `UPDATE asks SET episodes = '[{"season":3,"episodes":[2]}]'`, "owner"},
		{"future only, aired before the request", `UPDATE asks SET episodes = '[]', future_only = 1`, "owner"},
		{"future only, airs after the request", `UPDATE items SET air_date = '2026-01-01T12:00:00Z'`, "ana"},
		{"future only, no air date", `UPDATE items SET air_date = NULL`, "owner"},
		{"artist, every album", `UPDATE asks SET future_only = 0, kind = 'artist'; UPDATE titles SET kind = 'artist'; UPDATE items SET kind = 'track', numbers = '{}'`, "ana"},
		{"artist, another album", `UPDATE asks SET albums = '[{"mbid":"other","name":"o"}]'`, "owner"},
	} {
		if c.sql != "" {
			exec41(t, x.s, c.sql)
		}
		rows := viewAs(t, x, owner)
		if len(rows) != 1 || rows[0].RequestedBy != c.want {
			t.Fatalf("%s: %+v, want %s", c.name, rows, c.want)
		}
	}
}

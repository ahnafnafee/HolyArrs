package discover

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

type fakeShows struct{ calls int }

func (f *fakeShows) SearchShows(context.Context, string) ([]metadata.Show, error) { return nil, nil }
func (f *fakeShows) Show(_ context.Context, id string) (metadata.Show, error) {
	f.calls++
	in := time.Date(2031, 1, 10, 0, 0, 0, 0, time.UTC)
	if id == "tmdb:888" {
		return metadata.Show{Name: "Night Ward", Rating: "TV-MA", Episodes: []metadata.Episode{{Season: 2, Number: 3, AirDay: "2031-01-12"}}}, nil
	}
	return metadata.Show{Name: "Lantern", Year: 2030, Network: "Net", Rating: "TV-Y", Episodes: []metadata.Episode{
		{Season: 1, Number: 1, Name: "Pilot", AirDay: "2031-01-10", AirDate: &in},
		{Season: 1, Number: 2, Name: "Later", AirDay: "2031-06-10"},
	}}, nil
}

// Shows followed before they are in the Library list their episodes in the
// range, each saying who follows it (so My follows and Everyone both work),
// the source is asked once per show, a Kid's limit hides a show above it, and
// the rows leave once the show is in the Library (its own rows take over).
func TestCalendarListsFollowedShowNotInLibrary(t *testing.T) {
	t.Parallel()
	st, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ex := func(q string, args ...any) {
		t.Helper()
		if err := st.Write(context.Background(), func(tx *sql.Tx) error { _, err := tx.Exec(q, args...); return err }); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Write(context.Background(), func(tx *sql.Tx) error {
		for _, p := range [][2]string{{"luis", "owner"}, {"ana", "member"}} {
			n, role := p[0], p[1]
			if _, err := database.Insert(tx, "users", &domain.User{Name: n, Role: role, State: "active"}, domain.System); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	ex(`INSERT INTO tmdb_follows (user_id, kind, tmdb_id, created_at) VALUES (1, 'show', '777', '2026-01-01T00:00:00Z')`)
	ex(`INSERT INTO tmdb_follows (user_id, kind, tmdb_id, created_at) VALUES (2, 'show', '888', '2026-01-02T00:00:00Z')`)
	f := &fakeShows{}
	h := &Handlers{Deps: Deps{Store: st, ShowSource: func(string) (metadata.ShowProvider, error) { return f, nil }}}
	from, to := time.Date(2031, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2031, 2, 1, 0, 0, 0, 0, time.UTC)
	by := func(rows []calendarRow) map[string]calendarRow {
		m := map[string]calendarRow{}
		for _, r := range rows {
			m[r.TMDB] = r
		}
		return m
	}
	for i := 0; i < 2; i++ {
		got := h.waitingEpisodes(context.Background(), from, to, metadata.View{})
		if len(got) != 2 {
			t.Fatalf("round %d: want 2 rows, got %+v", i, got)
		}
		m := by(got)
		l, n := m["777"], m["888"]
		if l.Name != "Lantern" || !l.Following || *l.Episode != 1 || l.AirDay != "2031-01-10" || len(l.Followers) != 1 || !l.Followers[0].Me {
			t.Fatalf("round %d: own follow %+v", i, l)
		}
		if n.Following || len(n.Followers) != 1 || n.Followers[0].Name != "ana" {
			t.Fatalf("round %d: other person's follow %+v", i, n)
		}
	}
	if _, mine, _, err := h.calendarFollows(context.Background(), nil); err != nil || mine != 1 {
		t.Fatalf("my follows should count the waiting show: %d %v", mine, err)
	}
	if f.calls != 2 {
		t.Fatalf("source asked %d times for 2 shows", f.calls)
	}
	if got := by(h.waitingEpisodes(context.Background(), from, to, metadata.View{Max: "TV-PG"})); len(got) != 1 || got["777"].Name == "" {
		t.Fatalf("kid limit TV-PG: %+v", got)
	}
	ex(`INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, source_ids, metadata_source, why_added, state)
		VALUES ('2026-01-03T00:00:00Z', 1, '2026-01-03T00:00:00Z', 1, 'show', 'Lantern', 'Lantern', '{"tmdb":"777"}', 'tmdb', 'by_hand', 'active')`)
	if got := by(h.waitingEpisodes(context.Background(), from, to, metadata.View{})); len(got) != 1 || got["888"].Name == "" {
		t.Fatalf("after Lantern is in the Library: %+v", got)
	}
}

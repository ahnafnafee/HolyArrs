package discover

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediaservers"
)

// With the personal view on, a member's Explore input counts what they
// watched as a seed and lists the Library titles they have not watched for
// Ready to watch. Off, or with watch history off, neither shows. A Kid's
// limit still applies to what is ready.
func TestExploreInputWatchHistory(t *testing.T) {
	t.Parallel()
	s := homeStore(t)
	ctx := context.Background()
	now := time.Now().UTC()
	exec := func(q string, args ...any) {
		t.Helper()
		if err := s.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec(q, args...); return err }); err != nil {
			t.Fatal(err)
		}
	}
	err := s.Write(ctx, func(tx *sql.Tx) error {
		for i, name := range []string{"Seen", "Unseen", "Grown up"} {
			title := mediafiles.Title{Kind: "movie", Name: name, SortName: name, MetadataSource: "tmdb", WhyAdded: "by_hand", State: "active", NewPartsPolicy: "all", ReleaseGate: "released", GateDriver: "none", Status: "released"}
			id, err := database.Insert(tx, "titles", &title, domain.System)
			if err != nil {
				return err
			}
			rating := []string{"PG", "PG", "R"}[i]
			if _, err := tx.Exec(`UPDATE titles SET source_ids = json_object('tmdb', ?), genres = '["Drama"]', rating = ? WHERE id = ?`, 100+i, rating, id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO users (id, name, role, state, created_at, updated_at, created_by, updated_by, password_hash) VALUES (7, 'member', 'member', 'active', 't', 't', '"system"', '"system"', '')`)
	if err := mediaservers.SetWatchHistory(ctx, s, true, domain.System); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO trakt_watch_state(user_id, account_name, title_id, kind, season, episode, plays, last_watched_at, read_at) SELECT 7, 'm', id, 'movie', 0, 0, 1, ?, 't' FROM titles WHERE name = 'Seen'`, now.AddDate(0, 0, -10).Format(time.RFC3339))
	e := &Explore{Store: func() *database.Store { return s }}

	read := func() (seen float64, ready []string, watching bool) {
		t.Helper()
		m, err := e.LoadMember(ctx, 7)
		if err != nil {
			t.Fatal(err)
		}
		in, err := e.Input(ctx, m, "all", now)
		if err != nil {
			t.Fatal(err)
		}
		for _, sd := range in.Seeds {
			if sd.Name == "Seen" {
				seen = sd.Weight
			}
		}
		for _, it := range in.Ready {
			ready = append(ready, it.Name)
		}
		return seen, ready, in.Watching
	}

	// Off: the Library counts as before (1.0, added today), nothing is ready.
	if seen, ready, w := read(); seen > 1.01 || len(ready) != 0 || w {
		t.Fatalf("off: seen %v ready %v watching %v", seen, ready, w)
	}
	exec(`UPDATE users SET personal_view = 1`)
	seen, ready, w := read()
	if !w || seen < 2.3 || len(ready) != 2 || ready[0] == "Seen" || ready[1] == "Seen" {
		t.Fatalf("on: seen %v ready %v watching %v", seen, ready, w)
	}
	// A Kid limited to PG: the R title is not ready.
	exec(`UPDATE users SET max_rating = 'PG'`)
	if _, ready, _ := read(); len(ready) != 1 || ready[0] != "Unseen" {
		t.Fatalf("kid: ready %v", ready)
	}
	exec(`UPDATE users SET max_rating = ''`)
	// Watch history off: no signal and no row.
	exec(`DELETE FROM settings WHERE key = 'watch_history'`)
	if seen, ready, w := read(); seen > 1.01 || len(ready) != 0 || w {
		t.Fatalf("history off: seen %v ready %v watching %v", seen, ready, w)
	}
}

package accounts

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
)

// route: DELETE /api/v1/users/{id}
// Deleting a person drops their Trakt and Simkl sign-ins, their tokens and
// their watched marks from both; someone else's stay.
func TestDeletePersonDropsTheirTrakt(t *testing.T) {
	f := gated(t, Options{})
	own := ownerOf(t, f)
	join(t, f, invite(t, f, own, `{}`), "pat")
	pat, owner := userID(t, f, "pat"), userID(t, f, "luis")
	ts := "2026-12-09T00:00:00Z"
	if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		res, err := tx.Exec(`INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, year, source_ids, metadata_source, why_added, state, keep_up_to_date)
			VALUES (?, '{}', ?, '{}', 'movie', 'A Movie', 'a movie', 2020, '{}', 'tmdb', 'import', 'active', 1)`, ts, ts)
		if err != nil {
			return err
		}
		title, _ := res.LastInsertId()
		for i, who := range []int64{pat, owner} {
			sid := int64(900 + i)
			if _, err := tx.Exec(`INSERT INTO secrets(id, created_at, created_by, updated_at, updated_by, kind, value) VALUES (?, ?, '{}', ?, '{}', 'trakt_tokens', 'sealed')`, sid, ts, ts); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO trakt_people(user_id, tokens_secret, username, history_on, updated_at) VALUES (?, ?, 'x', 1, ?)`, who, sid, ts); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO trakt_watch_state(user_id, title_id, kind, read_at) VALUES (?, ?, 'movie', ?)`, who, title, ts); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO secrets(id, created_at, created_by, updated_at, updated_by, kind, value) VALUES (?, ?, '{}', ?, '{}', 'simkl_tokens', 'sealed')`, sid+10, ts, ts); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO simkl_people(user_id, tokens_secret, history_on, updated_at) VALUES (?, ?, 1, ?)`, who, sid+10, ts); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO simkl_watch_state(user_id, title_id, kind, read_at) VALUES (?, ?, 'movie', ?)`, who, title, ts); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if resp, out := own.do(t, f, "DELETE", fmt.Sprintf("/api/v1/users/%d", pat), ""); resp.StatusCode != 204 {
		t.Fatalf("delete: %d %s", resp.StatusCode, out)
	}
	count := func(q string, args ...any) int {
		var n int
		if err := f.s.Read().QueryRow(q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	for _, c := range []struct {
		what string
		q    string
		arg  any
		want int
	}{
		{"pat's sign-in", "SELECT count(*) FROM trakt_people WHERE user_id = ?", pat, 0},
		{"pat's tokens", "SELECT count(*) FROM secrets WHERE id = ?", 900, 0},
		{"pat's marks", "SELECT count(*) FROM trakt_watch_state WHERE user_id = ?", pat, 0},
		{"pat's Simkl sign-in", "SELECT count(*) FROM simkl_people WHERE user_id = ?", pat, 0},
		{"pat's Simkl tokens", "SELECT count(*) FROM secrets WHERE id = ?", 910, 0},
		{"pat's Simkl marks", "SELECT count(*) FROM simkl_watch_state WHERE user_id = ?", pat, 0},
		{"owner's Simkl sign-in", "SELECT count(*) FROM simkl_people WHERE user_id = ?", owner, 1},
		{"owner's Simkl tokens", "SELECT count(*) FROM secrets WHERE id = ?", 911, 1},
		{"owner's sign-in", "SELECT count(*) FROM trakt_people WHERE user_id = ?", owner, 1},
		{"owner's tokens", "SELECT count(*) FROM secrets WHERE id = ?", 901, 1},
		{"owner's marks", "SELECT count(*) FROM trakt_watch_state WHERE user_id = ?", owner, 1},
	} {
		if got := count(c.q, c.arg); got != c.want {
			t.Errorf("%s: %d rows, want %d", c.what, got, c.want)
		}
	}
}

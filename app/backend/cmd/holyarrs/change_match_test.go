package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// route: POST /api/v1/titles/{id}/match
func TestChangeMatchAPI(t *testing.T) {
	t.Parallel()
	srv, _, _ := libSetup(t)
	do(t, "POST", srv.URL+"/api/v1/library-folders", fmt.Sprintf(`{"path":%q,"kind":"movie"}`, t.TempDir()), 201)
	var added struct {
		Title TitleView `json:"title"`
	}
	_ = json.Unmarshal(do(t, "POST", srv.URL+"/api/v1/titles", `{"id":"tmdb:900001"}`, 201), &added)
	u := srv.URL + "/api/v1/titles/" + itoa(added.Title.ID) + "/match"
	do(t, "POST", u, `{}`, 400)
	do(t, "POST", u, `{"id":"tmdb:404404"}`, 404)
	do(t, "POST", u, `{"id":"tmdb:900001"}`, 409)
	do(t, "POST", srv.URL+"/api/v1/titles/999/match", `{"id":"tmdb:693134"}`, 404)
	b := string(do(t, "POST", u, `{"id":"tmdb:693134"}`, 200))
	if !strings.Contains(b, `"name":"Dune: Part Two"`) || !strings.Contains(b, `"state":"wanted"`) {
		t.Fatalf("changed %s", b)
	}
}

// Everything the other parts keep about the old match goes, and only for
// the title that changed.
func TestForgetMatchClearsWhatOtherPartsKeep(t *testing.T) {
	t.Parallel()
	srv, s, _ := libSetup(t)
	searchSource(t, s)
	do(t, "POST", srv.URL+"/api/v1/library-folders", fmt.Sprintf(`{"path":%q,"kind":"movie"}`, t.TempDir()), 201)
	add := func(id string) TitleView {
		var a struct {
			Title TitleView `json:"title"`
		}
		_ = json.Unmarshal(do(t, "POST", srv.URL+"/api/v1/titles", `{"id":"`+id+`"}`, 201), &a)
		return a.Title
	}
	one, two := add("tmdb:900001"), add("tmdb:693134")
	a, b := one.Slots[0].ID, two.Slots[0].ID
	rel := func(id int, state, slots, verdict string) string {
		return fmt.Sprintf(`INSERT INTO releases (id, created_at, created_by, updated_at, updated_by, source_id, name, link_ref, protocol, found_by, state, matched_slot_ids, verdict)
			VALUES (%d, 't', '{}', 't', '{}', 1, 'r%d', 'x', 'torrent', 'feed', '%s', '%s', '%s')`, id, id, state, slots, verdict)
	}
	who := "INSERT INTO users (id, created_at, created_by, updated_at, updated_by, name, role, password_hash) VALUES (77, 't', '{}', 't', '{}', 'ann', 'member', 'x')"
	err := s.Write(context.Background(), func(tx *sql.Tx) error {
		for _, q := range []string{who,
			"INSERT INTO users (id, created_at, created_by, updated_at, updated_by, name, role, password_hash, max_rating) VALUES (78, 't', '{}', 't', '{}', 'kid', 'member', 'x', 'PG')",
			rel(1, "turned_down", fmt.Sprintf("[%d]", a), "{}"), rel(2, "held", fmt.Sprintf("[%d]", a), "{}"),
			rel(3, "judged", fmt.Sprintf("[%d,%d]", a, b), fmt.Sprintf(`{"turned_down_slot_ids":[%d,%d]}`, a, b)),
			rel(4, "turned_down", fmt.Sprintf("[%d]", b), "{}"),
			rel(5, "judged", fmt.Sprintf("[%d]", a), fmt.Sprintf(`{"turned_down_slot_ids":[%d]}`, a)),
			fmt.Sprintf(`INSERT INTO asks (id, created_at, created_by, updated_at, updated_by, kind, tmdb_id, name, state, title_id, asked_by, asked_at)
				VALUES (1, 't', '{}', 't', '{}', 'movie', '900001', 'x', 'available', %d, 77, 't'), (2, 't', '{}', 't', '{}', 'movie', '693134', 'y', 'available', %d, 77, 't')`, one.ID, two.ID),
			fmt.Sprintf("INSERT INTO follows (user_id, title_id, created_at) VALUES (77, %d, 't'), (78, %d, 't'), (78, %d, 't')", one.ID, one.ID, two.ID),
			fmt.Sprintf("INSERT INTO watched_local (title_id, watched, last_watched_at, updated_at, updated_by) VALUES (%d, 1, 't', 't', '{}'), (%d, 1, 't', 't', '{}')", one.ID, two.ID),
		} {
			if _, err := tx.Exec(q); err != nil {
				return fmt.Errorf("%s: %w", q, err)
			}
		}
		return forgetMatch(context.Background(), tx, one.ID)
	})
	if err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string]string{
		"SELECT group_concat(state || matched_slot_ids || verdict, ' ') FROM releases":                       fmt.Sprintf(`passed_over[]{} passed_over[]{} judged[%d]{"turned_down_slot_ids":[%d]} turned_down[%d]{} judged[]{}`, b, b, b),
		"SELECT group_concat(id || ':' || COALESCE(title_id, 'none'), ' ') FROM asks":                        fmt.Sprintf("1:none 2:%d", two.ID),
		"SELECT group_concat(user_id || ':' || title_id, ' ') FROM (SELECT * FROM follows ORDER BY user_id)": fmt.Sprintf("77:%d 78:%d", one.ID, two.ID),
		"SELECT group_concat(title_id) FROM watched_local":                                                   itoa(two.ID),
	} {
		var got string
		if err := s.Read().QueryRow(q).Scan(&got); err != nil || got != want {
			t.Errorf("%s:\n got %s %v\nwant %s", q, got, err, want)
		}
	}
}

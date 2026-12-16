package library

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A folder saved on a Pick rules is used by an add with none picked, is
// refused for the wrong kind, and goes when the rules stop covering the kind.
func TestPickRulesFolders(t *testing.T) {
	ctx := context.Background()
	st, err := database.Open(filepath.Join(t.TempDir(), "h.db"), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	var first, second, rules int64
	err = st.Write(ctx, func(tx *sql.Tx) error {
		for _, f := range []struct {
			id   *int64
			path string
		}{{&first, t.TempDir()}, {&second, t.TempDir()}} {
			lf := mediafiles.LibraryFolder{Path: f.path, Kind: "movie", Label: "m", Health: "unknown"}
			id, err := database.Insert(tx, "library_folders", &lf, database.Actor{Kind: "system"})
			if err != nil {
				return err
			}
			*f.id = id
		}
		return tx.QueryRow("SELECT id FROM pick_rules WHERE name = ?", mediafiles.GoodEverydayName).Scan(&rules)
	})
	if err != nil {
		t.Fatal(err)
	}
	set := func(kinds []string, movie, show *int64) error {
		return st.Write(ctx, func(tx *sql.Tx) error { return setRulesFolders(tx, rules, kinds, movie, show) })
	}
	both := []string{"movie", "show"}
	if err := set(both, &second, nil); err != nil {
		t.Fatal(err)
	}
	lf, _, turn, err := TitleFolder(ctx, st, 0, "movie", rules, nil, true, database.Actor{Kind: "system"})
	DropTurn(turn)
	if err != nil || lf.ID != second {
		t.Fatalf("add landed in folder %d (%v), want the rules' folder %d", lf.ID, err, second)
	}
	if lf, _, turn, err = TitleFolder(ctx, st, first, "movie", rules, nil, true, database.Actor{Kind: "system"}); err != nil || lf.ID != first {
		t.Fatalf("a folder picked by hand gave %d (%v), want %d", lf.ID, err, first)
	}
	DropTurn(turn)
	if err := set(both, nil, &second); !errors.Is(err, ErrBadFolder) {
		t.Fatalf("a movie folder for shows: %v, want ErrBadFolder", err)
	}
	if err := set([]string{"show"}, nil, nil); err != nil {
		t.Fatal(err)
	}
	if id := RulesFolder(ctx, st.Read(), rules, "movie"); id != 0 {
		t.Fatalf("movie folder %d left after the rules stopped covering movies", id)
	}
}

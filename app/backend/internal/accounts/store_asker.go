package accounts

import (
	"context"
	"database/sql"
	"errors"
)

// Asker is what a background sync needs to know to ask for titles as a
// person.
type Asker struct {
	Name, Role, Perms, State, MaxRating, HiddenParts string
}

const askerSQL = "SELECT name, role, perms, state, max_rating, hidden_parts FROM users WHERE id = ?"

// ReadAsker reads one person; false when there is none.
func ReadAsker(ctx context.Context, db *sql.DB, id int64) (Asker, bool, error) {
	var a Asker
	err := db.QueryRowContext(ctx, askerSQL, id).Scan(&a.Name, &a.Role, &a.Perms, &a.State, &a.MaxRating, &a.HiddenParts)
	if errors.Is(err, sql.ErrNoRows) {
		return a, false, nil
	}
	return a, err == nil, err
}

package accounts

import (
	"context"
	"database/sql"
)

// appScopeJSON is how an app sign-in's scope list is stored.
const appScopeJSON = `["app"]`

// countAppTokens counts a person's app sign-ins.
func countAppTokens(ctx context.Context, q conn, userID int64) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM api_keys WHERE owner_user_id = ? AND scope = ?", userID, appScopeJSON).Scan(&n)
	return n, err
}

// appTokenRows lists a person's app sign-ins, newest first.
func appTokenRows(ctx context.Context, q conn, userID int64) (*sql.Rows, error) {
	return q.QueryContext(ctx, "SELECT id, label, hint, created_at, last_used_at FROM api_keys WHERE owner_user_id = ? AND scope = ? ORDER BY id DESC", userID, appScopeJSON)
}

// deleteAppToken removes one app sign-in of a person and returns its device name.
func deleteAppToken(ctx context.Context, q conn, userID, id int64) (string, int64, error) {
	var device string
	_ = q.QueryRowContext(ctx, "SELECT label FROM api_keys WHERE id = ? AND owner_user_id = ? AND scope = ?", id, userID, appScopeJSON).Scan(&device)
	res, err := q.ExecContext(ctx, "DELETE FROM api_keys WHERE id = ? AND owner_user_id = ? AND scope = ?", id, userID, appScopeJSON)
	if err != nil {
		return "", 0, err
	}
	n, err := res.RowsAffected()
	return device, n, err
}

// deleteAppTokensOf ends every app sign-in of a person ("sign out everywhere").
func deleteAppTokensOf(ctx context.Context, q conn, userID int64) (int64, error) {
	res, err := q.ExecContext(ctx, "DELETE FROM api_keys WHERE owner_user_id = ? AND scope = ?", userID, appScopeJSON)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// deleteKeyByID removes one key (an app sign-in found expired).
func deleteKeyByID(ctx context.Context, q conn, id int64) error {
	_, err := q.ExecContext(ctx, "DELETE FROM api_keys WHERE id = ?", id)
	return err
}

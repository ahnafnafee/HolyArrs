package accounts

import (
	"context"
	"database/sql"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// ownTheme is one theme a person made or imported.
type ownTheme struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Theme     ThemeFile `json:"theme"`
	UpdatedAt string    `json:"updated_at"`
	raw       string
}

// themePickJSON is a person's saved pick as stored, "" when they follow the server default.
func themePickJSON(ctx context.Context, q conn, userID int64) (string, error) {
	var s string
	err := q.QueryRowContext(ctx, "SELECT theme FROM user_profiles WHERE user_id = ?", userID).Scan(&s)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return s, err
}

// putThemePick saves a person's pick and keeps the rest of their profile.
func putThemePick(ctx context.Context, q conn, userID int64, pick string) error {
	_, err := q.ExecContext(ctx, `INSERT INTO user_profiles (user_id, display_name, theme) VALUES (?, '', ?)
			ON CONFLICT (user_id) DO UPDATE SET theme = excluded.theme`, userID, pick)
	return err
}

// ownThemes lists a person's own themes, newest change first.
func ownThemes(ctx context.Context, q conn, userID int64) ([]ownTheme, error) {
	rows, err := q.QueryContext(ctx, "SELECT id, name, json, updated_at FROM user_themes WHERE user_id = ? ORDER BY updated_at DESC, id DESC", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ownTheme{}
	for rows.Next() {
		var t ownTheme
		if err := rows.Scan(&t.ID, &t.Name, &t.raw, &t.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ownThemeJSON is one of a person's themes as kept; sql.ErrNoRows when it is not theirs.
func ownThemeJSON(ctx context.Context, q conn, userID, id int64) (string, error) {
	var s string
	err := q.QueryRowContext(ctx, "SELECT json FROM user_themes WHERE id = ? AND user_id = ?", id, userID).Scan(&s)
	return s, err
}

func countOwnThemes(ctx context.Context, q conn, userID int64) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM user_themes WHERE user_id = ?", userID).Scan(&n)
	return n, err
}

func addOwnTheme(ctx context.Context, q conn, userID int64, name, js string, now time.Time) (int64, error) {
	res, err := q.ExecContext(ctx, "INSERT INTO user_themes (user_id, name, json, updated_at) VALUES (?, ?, ?, ?)", userID, name, js, database.FormatTime(now))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// changeOwnTheme replaces one of a person's themes; false when it is not theirs.
func changeOwnTheme(ctx context.Context, q conn, userID, id int64, name, js string, now time.Time) (bool, error) {
	res, err := q.ExecContext(ctx, "UPDATE user_themes SET name = ?, json = ?, updated_at = ? WHERE id = ? AND user_id = ?", name, js, database.FormatTime(now), id, userID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// removeOwnTheme deletes one of a person's themes; false when it is not theirs.
func removeOwnTheme(ctx context.Context, q conn, userID, id int64) (bool, error) {
	res, err := q.ExecContext(ctx, "DELETE FROM user_themes WHERE id = ? AND user_id = ?", id, userID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

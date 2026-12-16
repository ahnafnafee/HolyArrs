package accounts

import (
	"context"
	"database/sql"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// listInviteViews lists the newest 200 invites with who made and used them.
func listInviteViews(ctx context.Context, q conn) ([]InviteView, error) {
	rows, err := q.QueryContext(ctx, `SELECT i.hash, i.role, i.perms, i.note, c.name, i.created_at, i.expires_at, i.used_at, u.name,
		i.max_rating, i.rating_country, i.hidden_parts, i.max_uses, i.uses, i.media_server_id
		FROM invites i JOIN users c ON c.id = i.created_by LEFT JOIN users u ON u.id = i.used_by ORDER BY i.created_at DESC LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []InviteView{}
	for rows.Next() {
		var v InviteView
		var perms string
		var usedAt, usedBy sql.NullString
		if err := rows.Scan(&v.ID, &v.Role, &perms, &v.Note, &v.CreatedBy, &v.CreatedAt, &v.ExpiresAt, &usedAt, &usedBy, &v.MaxRating, &v.RatingCountry, hiddenParts{&v.HiddenParts}, &v.MaxUses, &v.Uses, &v.MediaServer); err != nil {
			return nil, err
		}
		v.Perms = parsePerms(perms)
		v.RatingCountry = countryOr(v.RatingCountry)
		if usedAt.Valid {
			v.UsedAt = &usedAt.String
		}
		if usedBy.Valid {
			v.UsedBy = &usedBy.String
		}
		v.NeverExpires = v.ExpiresAt == noEnd
		v.Joined = []string{}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Who joined through each link, oldest first.
	at := map[string]int{}
	for i := range out {
		at[out[i].ID] = i
	}
	joined, err := q.QueryContext(ctx, `SELECT x.hash, u.name FROM invite_uses x JOIN users u ON u.id = x.user_id ORDER BY x.used_at, x.user_id`)
	if err != nil {
		return nil, err
	}
	defer joined.Close()
	for joined.Next() {
		var hash, name string
		if err := joined.Scan(&hash, &name); err != nil {
			return nil, err
		}
		if i, ok := at[hash]; ok {
			out[i].Joined = append(out[i].Joined, name)
		}
	}
	return out, joined.Err()
}

// insertInvite stores a new invite under the hash of its token.
// mediaServer and mediaLibraries are the account it makes: 0 and nil
// for none; nil libraries with a server for every library.
func insertInvite(ctx context.Context, q conn, hash, now string, createdBy int64, role, perms, note, expires, maxRating, country string, maxUses int, mediaServer int64, mediaLibraries any, copyFrom string) error {
	_, err := q.ExecContext(ctx, `INSERT INTO invites(hash, created_at, created_by, role, perms, note, expires_at, max_rating, rating_country, max_uses, media_server_id, media_libraries, media_copy_from)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		hash, now, createdBy, role, perms, note, expires, maxRating, country, maxUses, mediaServer, mediaLibraries, copyFrom)
	return err
}

// inviteMediaRow reads the media server account an invite makes: server 0
// for none, libraries not Valid for every library.
func inviteMediaRow(ctx context.Context, q database.Querier, hash string) (server int64, libraries sql.NullString, copyFrom string, err error) {
	err = q.QueryRowContext(ctx, "SELECT media_server_id, media_libraries, media_copy_from FROM invites WHERE hash = ?", hash).Scan(&server, &libraries, &copyFrom)
	return server, libraries, copyFrom, err
}

// deleteOpenInvites removes every unused invite. It returns how many went.
func deleteOpenInvites(ctx context.Context, q conn) (int64, error) {
	res, err := q.ExecContext(ctx, "DELETE FROM invites WHERE used_at IS NULL")
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// deleteInvite takes back an invite: any for the owner, else the person's
// own. An open link people already joined through is ended, so the list
// still names them; a link nobody used, or one already used or expired, is
// removed. It returns how many invites it took back.
func deleteInvite(ctx context.Context, q conn, hash, now string, all bool, userID int64) (int64, error) {
	res, err := q.ExecContext(ctx, "UPDATE invites SET used_at = ? WHERE hash = ? AND used_at IS NULL AND uses > 0 AND expires_at > ? AND (? OR created_by = ?)",
		now, hash, now, all, userID)
	if err != nil {
		return 0, err
	}
	if n, err := res.RowsAffected(); err != nil || n > 0 {
		return n, err
	}
	res, err = q.ExecContext(ctx, "DELETE FROM invites WHERE hash = ? AND (? OR created_by = ?)",
		hash, all, userID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// openInviteRow reads an unused invite whose maker is still an active owner
// or admin.
func openInviteRow(ctx context.Context, q database.Querier, hash string) (role, perms, note, expires, maxRating, country string, err error) {
	err = q.QueryRowContext(ctx, `SELECT i.role, i.perms, i.note, i.expires_at, i.max_rating, i.rating_country FROM invites i
		JOIN users c ON c.id = i.created_by
		WHERE i.hash = ? AND i.used_at IS NULL AND c.state = 'active' AND c.role IN ('owner', 'admin')`, hash).
		Scan(&role, &perms, &note, &expires, &maxRating, &country)
	return role, perms, note, expires, maxRating, country, err
}

// inviteMakerRow reads an unused invite with its maker's role and
// permissions, inside a write.
func inviteMakerRow(ctx context.Context, q conn, hash string) (role, perms, expires, maxRating, country, byRole, byPerms string, err error) {
	err = q.QueryRowContext(ctx, `SELECT i.role, i.perms, i.expires_at, i.max_rating, i.rating_country, c.role, c.perms FROM invites i JOIN users c ON c.id = i.created_by
		WHERE i.hash = ? AND i.used_at IS NULL AND c.state = 'active' AND c.role IN ('owner', 'admin')`, hash).
		Scan(&role, &perms, &expires, &maxRating, &country, &byRole, &byPerms)
	return role, perms, expires, maxRating, country, byRole, byPerms, err
}

// markInviteUsed counts a new person against an open invite and notes who
// they are. The use that fills the link also closes it (used_at), so a link
// for one person ends exactly as it always did. It returns how many invites
// it changed: 0 means the link was no longer open.
func markInviteUsed(ctx context.Context, q conn, now string, userID int64, hash string) (int64, error) {
	res, err := q.ExecContext(ctx, `UPDATE invites SET uses = uses + 1, used_by = ?,
		used_at = CASE WHEN max_uses > 0 AND uses + 1 >= max_uses THEN ? ELSE NULL END
		WHERE hash = ? AND used_at IS NULL AND (max_uses = 0 OR uses < max_uses)`, userID, now, hash)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil || n != 1 {
		return n, err
	}
	_, err = q.ExecContext(ctx, "INSERT INTO invite_uses(hash, user_id, used_at) VALUES (?, ?, ?)", hash, userID, now)
	return n, err
}

// setInviteHidden saves the Library parts the invite's new people never see.
func setInviteHidden(ctx context.Context, q conn, hidden, hash string) error {
	_, err := q.ExecContext(ctx, "UPDATE invites SET hidden_parts = ? WHERE hash = ?", hidden, hash)
	return err
}

// copyInviteHidden gives the new person id the invite's Library access.
func copyInviteHidden(ctx context.Context, q conn, hash string, id int64) error {
	_, err := q.ExecContext(ctx, "UPDATE users SET hidden_parts = (SELECT hidden_parts FROM invites WHERE hash = ?) WHERE id = ?", hash, id)
	return err
}

// inviteStays says whether taking the invite back keeps it in the list.
func inviteStays(ctx context.Context, q conn, hash, now string) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx, "SELECT count(*) FROM invites WHERE hash = ? AND used_at IS NULL AND uses > 0 AND expires_at > ?", hash, now).Scan(&n)
	return n > 0, err
}

// madeAccount is one media server account or Plex share an invite made.
type madeAccount struct {
	UserID int64
	Server int64
	ExtID  string
}

func insertMadeAccount(ctx context.Context, q conn, userID, server int64, extID, hash string) error {
	_, err := q.ExecContext(ctx, `INSERT INTO invite_accounts(user_id, server_id, external_id, invite_hash) VALUES (?, ?, ?, ?)
		ON CONFLICT(user_id, server_id) DO UPDATE SET external_id = excluded.external_id, invite_hash = excluded.invite_hash, off_at = ''`,
		userID, server, extID, hash)
	return err
}

// madeAccounts are the accounts not yet turned off: of one person (userID
// over 0) or of everyone who joined through one invite (hash).
func madeAccounts(ctx context.Context, q conn, userID int64, hash string) ([]madeAccount, error) {
	rows, err := q.QueryContext(ctx, `SELECT user_id, server_id, external_id FROM invite_accounts
		WHERE off_at = '' AND ((? > 0 AND user_id = ?) OR (? <> '' AND invite_hash = ?)) ORDER BY user_id, server_id`,
		userID, userID, hash, hash)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []madeAccount{}
	for rows.Next() {
		var m madeAccount
		if err := rows.Scan(&m.UserID, &m.Server, &m.ExtID); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// madeAccountCounts counts the accounts still on, per invite.
func madeAccountCounts(ctx context.Context, q conn) (map[string]int, error) {
	rows, err := q.QueryContext(ctx, "SELECT invite_hash, count(*) FROM invite_accounts WHERE off_at = '' GROUP BY invite_hash")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var hash string
		var n int
		if err := rows.Scan(&hash, &n); err != nil {
			return nil, err
		}
		out[hash] = n
	}
	return out, rows.Err()
}

func markAccountOff(ctx context.Context, q conn, userID, server int64, at string) error {
	_, err := q.ExecContext(ctx, "UPDATE invite_accounts SET off_at = ? WHERE user_id = ? AND server_id = ?", at, userID, server)
	return err
}

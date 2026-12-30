package requests

import (
	"context"
	"database/sql"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
)

// ForgetMatchTx lets a title's requests go when it becomes another movie,
// show or artist: what they asked for is not in the Library any more, as
// after a delete. Notices not sent yet are about the old one's episodes; an
// artist's albums are all replaced, so every notice of them goes. Follows stay with the title, but
// not those of people with an age limit: it was checked for the old one.
func ForgetMatchTx(ctx context.Context, tx *sql.Tx, titleID int64) error {
	for _, q := range []string{
		"UPDATE asks SET title_id = NULL WHERE title_id = ?",
		"DELETE FROM new_episode_notices WHERE title_id = ? AND sent_at IS NULL",
		"DELETE FROM new_album_notices WHERE title_id = ?",
	} {
		if _, err := tx.ExecContext(ctx, q, titleID); err != nil {
			return err
		}
	}
	limited, err := accounts.AgeLimited(ctx, tx)
	if err != nil {
		return err
	}
	for _, id := range limited {
		if _, err := tx.ExecContext(ctx, "DELETE FROM follows WHERE title_id = ? AND user_id = ?", titleID, id); err != nil {
			return err
		}
	}
	return nil
}

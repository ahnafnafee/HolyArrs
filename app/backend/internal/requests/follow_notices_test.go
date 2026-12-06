package requests

import (
	"context"
	"database/sql"
	"sync"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

// The ready check and the follow_notices loop may tell followed movies at the
// same moment (as Requests is switched on): each follower still hears it once.
func TestFollowNoticesOneSenderAtATime(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	tid, _, err := r.svc.Library.Add(ctx, movie("Glass Orchard", 2024, "900077"), library.AddOptions{}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.svc.FollowTitle(ctx, r.ana, tid); err != nil {
		t.Fatal(err)
	}
	if err := r.st.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE slots SET state = 'in_library' WHERE item_id IN (SELECT id FROM items WHERE title_id = ?)", tid)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() { defer wg.Done(); _, _ = r.svc.TellMovieFollows(ctx) }()
	}
	wg.Wait()
	r.svc.Wait()
	var n int
	if err := r.st.Read().QueryRow("SELECT count(*) FROM messages WHERE user_id = ? AND kind = 'ready' AND title_id = ?", r.ana.UserID, tid).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("%d ready messages, want 1", n)
	}
}

package migrate

import (
	"context"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

// A movie the move brings in from its folder keeps what the move sets, even
// with the Movies Keep up to date default saved off.
func TestMoveLeavesTheSavedMovieKeepDefaultOut(t *testing.T) {
	l := newMoveLabWith(t, func(radarr, _, _ *Snapshot) { radarr.Titles[0].Monitored = true })
	err := library.SetTitleDefaults(context.Background(), l.st, library.TitleDefaults{}, []string{"movie_keep_up_to_date"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	l.move(t, Choices{})
	const q = `SELECT count(*) FROM versions v JOIN titles t ON t.id = v.title_id
		WHERE json_extract(t.source_ids, '$.tmdb') = '603' AND v.is_main = 1 AND v.keep_up_to_date = 1`
	if n := l.count(t, q); n != 1 {
		t.Fatalf("the saved default reached the moved movie's Version: %d", n)
	}
}

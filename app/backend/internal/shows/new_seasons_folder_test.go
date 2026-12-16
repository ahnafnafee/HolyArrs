package shows

import (
	"context"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// Get new seasons into another folder (#1620): seasons 1 and 2 sit in a
// Look-only folder; a new Version in a normal folder wants only season 3
// and what comes later, never the episodes already there, and the show is
// kept up to date so its search runs.
func TestNewVersionSkipsEpisodesAnotherVersionHolds(t *testing.T) {
	svc, s, tmdb, _ := addShowService(t)
	ctx := context.Background()
	old := addShowFolder(t, s)
	id := adoptCopper(t, svc, tmdb, old)
	if err := s.Write(ctx, execTx("UPDATE library_folders SET look_only = 1 WHERE id = ?", old.ID)); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(ctx, execTx("UPDATE titles SET keep_up_to_date = 0 WHERE id = ?", id)); err != nil {
		t.Fatal(err)
	}
	tmdb.set(copperShow(3, 12), "tmdb:700", "tvdb:701")
	if _, err := svc.RefreshShow(ctx, id, domain.System, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(ctx, execTx("UPDATE parts SET keep_up_to_date = 0 WHERE title_id = ?", id)); err != nil {
		t.Fatal(err)
	}
	fresh := addShowFolder(t, s)
	on := true
	v, err := library.AddVersion(ctx, s, id, library.VersionInput{Label: "New seasons", LibraryFolderID: fresh.ID, KeepUpToDate: &on, NewEpisodes: library.NewEpisodesWant, SkipOwned: true}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := s.Read().Query(`SELECT json_extract(i.numbers, '$.season'), s.keep_up_to_date FROM slots s JOIN items i ON i.id = s.item_id WHERE s.version_id = ? AND i.kind = 'episode'`, v.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	wanted := map[int]int{}
	for rows.Next() {
		var se int
		var keep *bool
		if err := rows.Scan(&se, &keep); err != nil {
			t.Fatal(err)
		}
		if keep == nil {
			t.Fatalf("season %d: no own choice", se)
		}
		if *keep {
			wanted[se]++
		}
	}
	if wanted[1] != 0 || wanted[2] != 0 || wanted[3] != 12 {
		t.Fatalf("wanted per season %v", wanted)
	}
	var keep bool
	_ = s.Read().QueryRow("SELECT keep_up_to_date FROM titles WHERE id = ?", id).Scan(&keep)
	if !keep {
		t.Fatal("the show is not kept up to date")
	}
	// The search of missing episodes picks the same twelve.
	var n int
	_ = s.Read().QueryRow(`SELECT count(*) FROM slots s JOIN items i ON i.id = s.item_id JOIN versions v ON v.id = s.version_id
		WHERE s.version_id = ? AND s.state IN ('wanted') AND `+mediafiles.SlotKeptSQL("i.keep_up_to_date = 1")+`
		AND EXISTS (SELECT 1 FROM parts p WHERE p.id = i.part_id AND (p.keep_up_to_date = 1 OR s.keep_up_to_date = 1))`, v.ID).Scan(&n)
	if n != 12 {
		t.Fatalf("missing search would pick %d episodes", n)
	}
}

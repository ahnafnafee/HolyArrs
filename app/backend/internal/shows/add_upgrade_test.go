package shows

import (
	"context"
	"database/sql"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func TestAddShowUpgradeOverServerKeepsOnlyWeakCopies(t *testing.T) {
	svc, s, _, _ := addShowService(t)
	ctx := context.Background()
	addShowFolder(t, s)
	err := s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO media_servers(created_at, created_by, updated_at, updated_by, name, kind, url, enabled)
			VALUES ('2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}', 'Debrid Plex', 'plex', 'http://plex', 1)`); err != nil {
			return err
		}
		cp := func(e int, name, res string) mediafiles.ServerCopyRow {
			return mediafiles.ServerCopyRow{Kind: "show", Ref: "tvdb:200", Copy: mediafiles.ServerCopy{Season: 1, Episode: e, Name: name,
				MediaInfo: map[string]any{"resolution": res}}}
		}
		return mediafiles.ReplaceServerCopies(tx, 1, []mediafiles.ServerCopyRow{
			cp(1, "Lab.Show.S01E01.HDTV", "720p"), cp(2, "Lab.Show.S01E02.1080p.WEB-DL", "1080p")})
	})
	if err != nil {
		t.Fatal(err)
	}
	id, _, err := svc.AddShow(ctx, "tmdb:100", ShowAddOptions{UpgradeOverServer: true}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if !mediafiles.UpgradesOverServer(ctx, s.Read(), id) {
		t.Fatal("the show is not marked")
	}
	rows, err := s.Read().QueryContext(ctx, `SELECT json_extract(numbers, '$.season'), json_extract(numbers, '$.episode') FROM items
		WHERE title_id = ? AND keep_up_to_date = 1`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var kept [][2]int
	for rows.Next() {
		var k [2]int
		if err := rows.Scan(&k[0], &k[1]); err != nil {
			t.Fatal(err)
		}
		kept = append(kept, k)
	}
	if len(kept) != 1 || kept[0] != [2]int{1, 1} {
		t.Fatalf("kept %v, want only S01E01", kept)
	}
}

package shows

import (
	"context"
	"database/sql"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A refresh that changes a show's original language picks the main audio
// track of its files again.
func TestShowRefreshRepicksMainAudio(t *testing.T) {
	svc, s, src, _ := addShowService(t)
	ctx := context.Background()
	addShowFolder(t, s)
	sh := labShow("tmdb", "100")
	sh.OriginalLanguage = "hu"
	src.set(sh, "tmdb:100")
	id, _, err := svc.AddShow(ctx, "tmdb:100", ShowAddOptions{}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	vs, err := database.Select[mediafiles.Version](ctx, s.Read(), "versions", "title_id = ?", id)
	if err != nil || len(vs) == 0 {
		t.Fatalf("versions %v %v", vs, err)
	}
	info := map[string]any{"audio_track_list": []map[string]any{
		{"codec": "aac", "channels": "2.0", "language": "hu", "extra": false},
		{"codec": "truehd", "channels": "7.1", "language": "en", "extra": false},
	}}
	mediafiles.SetMainAudio(info, "hu")
	if info["audio_codec"] != "aac" {
		t.Fatalf("before: %v", info)
	}
	f := mediafiles.File{SlotIDs: []int64{}, VersionID: vs[0].ID, RelativePath: "Lab Show/e1.mkv", Size: 1, AddedAt: now, Languages: []string{},
		MediaInfo: info, Origin: "imported", PlacedBy: "hardlink", Role: "main", State: "present"}
	if err := s.Write(ctx, func(tx *sql.Tx) error { _, err := database.Insert(tx, "files", &f, domain.System); return err }); err != nil {
		t.Fatal(err)
	}
	sh.OriginalLanguage = "en"
	src.set(sh, "tmdb:100")
	if _, err := svc.RefreshShow(ctx, id, domain.System, nil); err != nil {
		t.Fatal(err)
	}
	if got := fileRow(t, s, f.ID).MediaInfo; got["audio_codec"] != "truehd" || got["audio_channels"] != "7.1" {
		t.Errorf("after the refresh: %v %v", got["audio_codec"], got["audio_channels"])
	}

	// Change match to a show in another language does the same.
	other := remake()
	other.OriginalLanguage = "hu"
	src.set(other, "tmdb:500")
	if err := svc.Service.ChangeMatch(ctx, id, "tmdb:500", domain.System); err != nil {
		t.Fatal(err)
	}
	if got := fileRow(t, s, f.ID).MediaInfo; got["audio_codec"] != "aac" || got["audio_channels"] != "2.0" {
		t.Errorf("after Change match: %v %v", got["audio_codec"], got["audio_channels"])
	}
}

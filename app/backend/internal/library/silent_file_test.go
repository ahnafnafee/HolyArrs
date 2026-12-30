package library

import (
	"context"
	"database/sql"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func silence(t *testing.T, s *database.Store, status string) {
	t.Helper()
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE files SET media_info = json_object('inspection_status', ?, 'container', 'mp4', 'audio_languages', json('[]'), 'audio_tracks', 0, 'audio_unknown', json('true'))`, status)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	asBefore(t, s)
}

// #3089: an install that did the first recheck does it once more, so a file
// without sound that was taken for good enough is wanted again.
func TestFilesWithoutSoundAreRecheckedAfterTheUpdate(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	id := frenchDune(t, s, addFolder(t, s), languageRules(t, s, "French", []string{"fr"}))
	silence(t, s, "complete")
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		return database.PutSetting(tx, "this_app", "wanted_language_rechecked", "2026-12-20T00:00:00Z", domain.System, now)
	}); err != nil {
		t.Fatal(err)
	}
	svc, _, _ := runQueue(t, s, nil)
	if err := svc.QueueRecheckWantedLanguage(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE jobs SET run_after = '2020-01-01T00:00:00Z'")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if js := waitJobs(t, s, 1); js[0].State != "done" {
		t.Fatalf("job %+v", js[0])
	}
	wantSlot(t, s, id, false)
}

// A read that could not see the whole file judges nothing; the full read that
// finds no sound does.
func TestFileReadInFullWithoutSoundIsJudged(t *testing.T) {
	s := open(t)
	id := frenchDune(t, s, addFolder(t, s), languageRules(t, s, "French", []string{"fr"}))
	silence(t, s, "partial")
	svc := &Service{Store: s}
	for _, status := range []string{"partial", "complete"} {
		info := map[string]any{"inspection_status": status, "container": "mp4", "audio_languages": []string{}, "audio_tracks": 0, "audio_unknown": true}
		if err := svc.updateFileInspection(context.Background(), *slotsOf(t, s, id)[0].FileID, info, domain.System); err != nil {
			t.Fatal(err)
		}
		wantSlot(t, s, id, status == "partial")
	}
}

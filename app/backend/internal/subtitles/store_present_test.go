package subtitles

import (
	"context"
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Only present subtitle files count, each language once, and the facts read
// from the video are left as they were (batched views share them).
func TestAddPresent(t *testing.T) {
	f := newFix(t)
	for _, r := range []struct {
		lang, place, state string
		forced             int
	}{
		{"en", "built_in", "present", 0},
		{"de", "beside", "present", 0},
		{"de", "beside", "present", 1},
		{"en", "beside", "present", 0},
		{"fr", "beside", "gone", 0},
		{"es", "wish", "wanted", 0},
	} {
		subPinExec(t, f.st, `INSERT INTO subtitles (created_at, created_by, updated_at, updated_by, file_id, language, forced, place, origin, state)
			VALUES ('2020-01-01T00:00:00.000Z', '{}', '2020-01-01T00:00:00.000Z', '{}', ?, ?, ?, ?, 'found', ?)`, f.movieFile, r.lang, r.forced, r.place, r.state)
	}
	stored := map[string]any{"subtitle_languages": []any{"en"}}
	with := &mediafiles.File{MediaInfo: stored}
	with.ID = f.movieFile
	without := &mediafiles.File{}
	without.ID = f.ep1File
	if err := AddPresent(context.Background(), f.st.Read(), with, without); err != nil {
		t.Fatal(err)
	}
	if got := with.MediaInfo["subtitle_languages"].([]string); !slices.Equal(got, []string{"en", "de"}) {
		t.Fatalf("languages: %v", got)
	}
	src, _ := with.MediaInfo["subtitle_sources"].([]Source)
	if len(src) != 4 || src[0].Place != "built_in" || src[1].Language != "de" || !src[2].Forced {
		t.Fatalf("sources: %+v", src)
	}
	if len(stored["subtitle_languages"].([]any)) != 1 || without.MediaInfo != nil {
		t.Fatalf("stored facts changed: %v %v", stored, without.MediaInfo)
	}
}

// Older facts keep their languages under "subtitles" ("en/fr"); case differs;
// a member is not told which site a file came from (the subtitle panel is
// for people who manage the Library).
func TestAddPresentOldFactsAndMembers(t *testing.T) {
	f := newFix(t)
	subPinExec(t, f.st, `INSERT INTO subtitles (created_at, created_by, updated_at, updated_by, file_id, language, place, origin, state, site_name)
		VALUES ('2020-01-01T00:00:00.000Z', '{}', '2020-01-01T00:00:00.000Z', '{}', ?, 'de', 'beside', 'fetched', 'present', 'OpenSubtitles')`, f.movieFile)
	old := &mediafiles.File{MediaInfo: map[string]any{"subtitles": "EN/fr"}}
	old.ID = f.movieFile
	member := webserver.ContextWith(context.Background(), webserver.Caller{UserID: 2, Role: "member", Perms: []webserver.Perm{webserver.PermAsk}})
	if err := AddPresent(member, f.st.Read(), old); err != nil {
		t.Fatal(err)
	}
	if got := old.MediaInfo["subtitle_languages"].([]string); !slices.Equal(got, []string{"en", "fr", "de"}) {
		t.Fatalf("languages: %v", got)
	}
	if src := old.MediaInfo["subtitle_sources"].([]Source); src[0].Site != "" {
		t.Fatalf("member sees the site: %+v", src)
	}
	owner := &mediafiles.File{}
	owner.ID = f.movieFile
	if err := AddPresent(context.Background(), f.st.Read(), owner); err != nil {
		t.Fatal(err)
	}
	if src := owner.MediaInfo["subtitle_sources"].([]Source); src[0].Site != "OpenSubtitles" {
		t.Fatalf("manager loses the site: %+v", src)
	}
}

package migrate

import (
	"context"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/subtitles"
)

// Bazarr's separate series default profile becomes the shows' own default
// languages, and undo puts shows back to following.
func TestBazarrSeriesProfileBecomesShowDefaults(t *testing.T) {
	l := newMoveLabWith(t, func(_, bazarr, _ *Snapshot) {
		bazarr.Subtitles.Profiles = []SubtitleProfile{
			{ID: 1, Name: "Films", Languages: []SubtitleLanguage{{Language: "en"}, {Language: "hr"}}},
			{ID: 2, Name: "Series", Languages: []SubtitleLanguage{{Language: "en"}}},
		}
		bazarr.Subtitles.Defaults = map[string]any{"movie_default_profile": int64(1), "serie_default_profile": int64(2)}
	})
	ctx := context.Background()
	mv := l.move(t, Choices{})
	got := subtitles.ReadSettings(ctx, l.st.Read())
	if len(got.Languages) != 2 || len(got.ShowLanguages) != 1 || got.ShowLanguages[0].Language != "en" {
		t.Fatalf("moved: %+v / %+v", got.Languages, got.ShowLanguages)
	}
	l.undo(t, mv.ID)
	if got = subtitles.ReadSettings(ctx, l.st.Read()); got.ShowLanguages != nil || len(got.Languages) != 0 {
		t.Fatalf("undone: %+v / %+v", got.Languages, got.ShowLanguages)
	}
}

// One list stays one list: the same profile for both, or only a series default.
func TestBazarrOneListStaysOne(t *testing.T) {
	prof := []SubtitleProfile{{ID: 1, Name: "Main", Languages: []SubtitleLanguage{{Language: "en"}}}, {ID: 2, Name: "Other", Languages: []SubtitleLanguage{{Language: "fr"}}}}
	for name, defs := range map[string]map[string]any{
		"same profile": {"movie_default_profile": int64(1), "serie_default_profile": int64(1)},
		"series only":  {"serie_default_profile": int64(2)},
	} {
		t.Run(name, func(t *testing.T) {
			l := newMoveLabWith(t, func(_, bazarr, _ *Snapshot) {
				bazarr.Subtitles.Profiles, bazarr.Subtitles.Defaults = prof, defs
			})
			l.move(t, Choices{})
			if got := subtitles.ReadSettings(context.Background(), l.st.Read()); got.ShowLanguages != nil || len(got.Languages) != 1 {
				t.Fatalf("%+v / %+v", got.Languages, got.ShowLanguages)
			}
		})
	}
}

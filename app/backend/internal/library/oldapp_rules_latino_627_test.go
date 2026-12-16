package library

import (
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// TestOldProfileLatino: a Radarr profile set to Spanish (Latino)
// wants Spanish in its Latin American version, not any language.
func TestOldProfileLatino(t *testing.T) {
	body, notes := OldProfileRules(OldProfile{Qualities: []string{"Bluray-1080p"}, CutoffQualities: []string{"Bluray-1080p"}, Language: "Spanish (Latino)"})
	l := body.Language
	if !slices.Equal(l.Wanted, []string{"es"}) || !slices.Equal(l.SpanishVersions, []string{releasename.SpanishLatin}) {
		t.Fatalf("language %+v, notes %v", l, notes)
	}
}

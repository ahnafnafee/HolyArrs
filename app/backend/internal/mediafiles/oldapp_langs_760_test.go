package mediafiles_test

import (
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/subtitles"
)

// Every Sonarr and Radarr language imports as a language Pick rules accept
// so none falls back to "any language" and the arr API can name it.
func TestOldAppLanguagesAllWantable760(t *testing.T) {
	for side, names := range subtitles.OldAppLanguages {
		for id, n := range names {
			if id <= 0 {
				continue
			}
			code, _, _ := strings.Cut(subtitles.OldAppLanguageCode(n), "-") // as oldapp_rules.go
			if !mediafiles.CanWantLanguage(code) {
				t.Errorf("%s %d %q -> %q cannot be wanted", side, id, n, code)
			}
		}
	}
}

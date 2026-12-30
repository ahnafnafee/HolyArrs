package importer

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A size read from a joined list ("[H.265/2160p]") is a claim like any other:
// a 1080p file under it is refused before it can replace a copy.
func TestIssue3184AJoinedSizeIsCheckedAgainstTheFile(t *testing.T) {
	facts := map[string]any{"width": 1920, "height": 1080}
	for name, refused := range map[string]bool{
		"Nocturne (2026) WEB-DL [H.265/2160p]":     true,
		"Nocturne (2026) WEB-DL [4K, SDR, 10-bit]": true,
		"Nocturne (2026) WEB-DL [H.264/1080p]":     false,
		"Nocturne (2026) WEB-DL [1080p/2160p]":     false, // read as 1080p, which it is
	} {
		if why := lieOf("Nocturne.mkv", name, false, "", mediafiles.PickRulesBody{}, facts); (why != "") != refused {
			t.Errorf("%q: %q", name, why)
		}
	}
}

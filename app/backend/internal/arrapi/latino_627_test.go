package arrapi

import "testing"

// TestFormatLanguageLatino: a format pushed through the arr API
// keeps Latin American Spanish apart.
func TestFormatLanguageLatino(t *testing.T) {
	if formatLanguageCode("Spanish (Latino)") != "es-419" || formatLanguageCode("French") != "fr" {
		t.Fatal(formatLanguageCode("Spanish (Latino)"), formatLanguageCode("French"))
	}
}

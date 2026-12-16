package migrate

import "testing"

// TestLatinoFormatKeptApart: an imported "Spanish (Latino)" language
// test stays Latin American Spanish, not every Spanish release.
func TestLatinoFormatKeptApart(t *testing.T) {
	if got := formatLanguage("Spanish (Latino)"); got != "es-419" {
		t.Fatalf("got %q, want es-419", got)
	}
	if got := formatLanguage("Spanish"); got != "es" {
		t.Fatalf("got %q, want es", got)
	}
}

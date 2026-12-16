package metadata

import "testing"

// Texts kept before es-419 existed have only es, which still beats English.
func TestKeptTextEs419FallsBackToSpanish(t *testing.T) {
	old := map[string]TitleText{"es": {Name: "Origen"}}
	if got := textIn(old, "es-419").Name; got != "Origen" {
		t.Errorf("old texts: %q", got)
	}
	both := map[string]TitleText{"es": {Name: "Origen"}, "es-419": {Name: "El origen"}}
	if got := textIn(both, "es-419").Name; got != "El origen" {
		t.Errorf("own text: %q", got)
	}
	if got := textIn(old, "eu").Name; got != "" {
		t.Errorf("eu borrows Spanish: %q", got)
	}
}

package plugins

import "testing"

// The pins are the main key and the offline backup key. A merge must never
// bring back an older or throwaway pin.
func TestPinnedMainKey(t *testing.T) {
	want := []string{
		"n5a8nBqYlumtATVUUeOUYSWgbWI/yi62H1xDhXx6jjY=", // main
		"dmodZ/Y7L1QCT4EqPgZCxDhe1ZpWz1xhCgnl6PJ/uNQ=", // backup
	}
	got := PinnedKeyStrings()
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("pinned keys %v, want %v", got, want)
	}
	if len(PinnedKeys()) != len(want) {
		t.Fatal("a pinned key is not a valid ed25519 public key")
	}
}

// The theme list has its own pins, never the plugin keys.
func TestPinnedThemeKeys(t *testing.T) {
	want := []string{
		"NNsvYjaclA8kyFKoHzQxKWOJ31YenQR5x4HoVv3GQeo=", // main
		"TBO0bXDNgPyCFfDV7e3NJ6v571qBuLdTKBisJVjqIqk=", // backup
	}
	got := PinnedThemeKeyStrings()
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("pinned theme keys %v, want %v", got, want)
	}
	if len(PinnedThemeKeys()) != len(want) {
		t.Fatal("a pinned theme key is not a valid ed25519 public key")
	}
	for _, k := range PinnedKeyStrings() {
		for _, tk := range got {
			if k == tk {
				t.Fatalf("theme key %s is also a plugin key", k)
			}
		}
	}
}

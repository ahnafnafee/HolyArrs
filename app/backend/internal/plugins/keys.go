package plugins

import (
	"crypto/ed25519"
	"encoding/base64"
	"log"
)

// pinnedKeys are the ed25519 public keys (base64) the plugin lists must be
// signed with. The main key lives in the plugins repo's signing environment,
// with an offline copy the maintainer keeps. The backup key is kept offline only and
// signs if the main key is ever lost (docs/plugin-signing-key.md). The app and
// the signing tool both read them from here, so they never drift apart.
var pinnedKeys = []string{
	"n5a8nBqYlumtATVUUeOUYSWgbWI/yi62H1xDhXx6jjY=", // main
	"dmodZ/Y7L1QCT4EqPgZCxDhe1ZpWz1xhCgnl6PJ/uNQ=", // backup
}

// pinnedThemeKeys are the ed25519 public keys (base64) the theme list must be
// signed with, kept apart from the plugin keys so neither can sign for the
// other. The main key lives only in the themes repo's signing environment; the
// backup key is an offline copy the maintainer holds (docs/theme-signing-key.md).
var pinnedThemeKeys = []string{
	"NNsvYjaclA8kyFKoHzQxKWOJ31YenQR5x4HoVv3GQeo=", // main
	"TBO0bXDNgPyCFfDV7e3NJ6v571qBuLdTKBisJVjqIqk=", // backup
}

// PinnedThemeKeyStrings returns the pinned theme keys as written (base64).
func PinnedThemeKeyStrings() []string { return append([]string(nil), pinnedThemeKeys...) }

// PinnedThemeKeys returns the pinned theme list keys, skipping any that is malformed.
func PinnedThemeKeys() []ed25519.PublicKey { return parseKeys(pinnedThemeKeys) }

// pinnedLanguageKeys are the ed25519 public keys (base64) the language list
// may also be signed with. The key lives only in the HolyArrs-Languages
// repo's language-signing environment; if it is lost, a release pins a new
// one. The list stays signed with a plugin key until apps from before 1.4.0
// are gone, so those keep their packs. The first key is the current one; the
// lost one stays so lists it signed still check.
var pinnedLanguageKeys = []string{
	"VsSUsSXygHQOxmSEOvYKOwe/lxa/UTS6M5NfNoPEpKg=",
	"VqYFAXmgKlC8GJ2sWkMiqagZdR5o7UxwfgwsjYpZoVw=", // lost; kept for lists it signed
}

// LanguageKeys returns the keys the language list may be signed with: the
// language keys first, then the given plugin keys.
func LanguageKeys(plugin []ed25519.PublicKey) []ed25519.PublicKey {
	return append(parseKeys(pinnedLanguageKeys), plugin...)
}

// PinnedKeyStrings returns the pinned keys as written (base64).
func PinnedKeyStrings() []string { return append([]string(nil), pinnedKeys...) }

// PinnedKeys returns the pinned public keys, skipping any that is malformed.
func PinnedKeys() []ed25519.PublicKey { return parseKeys(pinnedKeys) }

func parseKeys(list []string) []ed25519.PublicKey {
	var keys []ed25519.PublicKey
	for _, k := range list {
		b, err := base64.StdEncoding.DecodeString(k)
		if err != nil || len(b) != ed25519.PublicKeySize {
			log.Printf("plugins: pinned key %q is not an ed25519 public key; skipped", k)
			continue
		}
		keys = append(keys, ed25519.PublicKey(b))
	}
	return keys
}

package plugins

import (
	"crypto/ed25519"
	"encoding/base64"
	"testing"
)

func TestLanguageKeysPutLanguageKeyFirstAndKeepPluginKeys(t *testing.T) {
	if n := len(parseKeys(pinnedLanguageKeys)); n != len(pinnedLanguageKeys) || n == 0 {
		t.Fatalf("pinned language keys: %d of %d decode", n, len(pinnedLanguageKeys))
	}
	lang, _, _ := ed25519.GenerateKey(nil)
	plug, _, _ := ed25519.GenerateKey(nil)
	old := pinnedLanguageKeys
	t.Cleanup(func() { pinnedLanguageKeys = old })
	pinnedLanguageKeys = []string{base64.StdEncoding.EncodeToString(lang), "not-a-key"}
	got := LanguageKeys([]ed25519.PublicKey{plug})
	if len(got) != 2 || !got[0].Equal(lang) || !got[1].Equal(plug) {
		t.Fatalf("keys = %v", got)
	}
}

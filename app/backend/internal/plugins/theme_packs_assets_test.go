package plugins

import "testing"

// A pack may bring the files the theme engine names (pictures, videos, a
// font, a sound), each only with the first bytes its name promises.
func TestThemePackAssetKinds(t *testing.T) {
	for name, ok := range map[string]bool{
		"assets/dark.webp": true, "assets/fish/a.webp": true, "assets/fonts/vt.woff2": true, "assets/rain.ogg": true,
		"assets/bg.avif": true, "assets/bg.png": true, "assets/loop.webm": true,
		"assets/a/b/c.webp": false, "assets/../x.webp": false, "assets/x.svg": false, "assets/x.js": false,
	} {
		if themeAssetRe.MatchString(name) != ok {
			t.Errorf("%s: want %v", name, ok)
		}
	}
	good := map[string][]byte{
		"a.woff2": []byte("wOF2xxxx"), "a.ogg": []byte("OggSxxxx"), "a.png": []byte("\x89PNG\r\n\x1a\nxxxx"),
		"a.webm": []byte("\x1a\x45\xdf\xa3xxxx"), "a.avif": []byte("\x00\x00\x00\x1cftypavif"),
	}
	for name, b := range good {
		if !magicOK(name, b) {
			t.Errorf("%s refused", name)
		}
		if magicOK(name, []byte("<svg onload=x>")) {
			t.Errorf("%s accepted a disguised file", name)
		}
	}
	if !themeAssetDirRe.MatchString("assets/fonts/") || themeAssetDirRe.MatchString("assets/a/b/") {
		t.Error("folder entries")
	}
}

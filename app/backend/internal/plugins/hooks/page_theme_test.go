package hooks

import (
	"strings"
	"testing"
)

func TestThemeKitGoesIntoThePage(t *testing.T) {
	for _, c := range []struct{ page, before string }{
		{"<!doctype html><html lang=\"en\"><head><title>x</title></head></html>", "<!doctype html><html lang=\"en\"><head>"},
		{"<!DOCTYPE html><HTML><body><header>h</header></body></HTML>", "<!DOCTYPE html><HTML>"},
		{"<!doctype html><p>hi</p>", "<!doctype html>"},
		{"<p>hi</p>", ""},
		{"\ufeff<!-- <head> --><!doctype html>\n<html><head lang=en></head></html>", "\ufeff<!-- <head> --><!doctype html>\n<html><head lang=en>"},
		{"<p>hi</p><script>f('<head>')</script>", ""},
	} {
		got := string(withThemeKit([]byte(c.page)))
		if got != c.before+pageThemeKit+strings.TrimPrefix(c.page, c.before) {
			t.Errorf("%q: kit not after %q", c.page, c.before)
		}
	}
}

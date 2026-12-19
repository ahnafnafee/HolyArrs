package plugins_test

import (
	"context"
	"testing"
)

// PackExt picks the pack file below the list address; nothing else is tried.
func TestThemePackHolytheme(t *testing.T) {
	ts := newThemeServer(t)
	pack := oceanPack(t)
	ts.publish(t, 1, map[string][]byte{"ocean@1.0.0": pack})
	ts.set("themes/ocean-1.0.0.theme", []byte("other ending must not be used"))
	ts.set("themes/ocean-1.0.0.holytheme", pack)
	p := ts.packs(t)
	p.PackExt = ".holytheme"
	if err := p.Install(context.Background(), "ocean"); err != nil {
		t.Fatal(err)
	}
}

func TestThemePackHolythemeMissingHasNoFallback(t *testing.T) {
	ts := newThemeServer(t)
	ts.publish(t, 1, map[string][]byte{"ocean@1.0.0": oceanPack(t)})
	p := ts.packs(t)
	p.PackExt = ".holytheme"
	if err := p.Install(context.Background(), "ocean"); err == nil {
		t.Fatal("installed from the .theme file")
	}
}

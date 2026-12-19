package plugins_test

import (
	"context"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/plugins"
)

// Language files come only from the language address; the plugin list
// address is never asked for them.

func TestLanguageHostServes(t *testing.T) {
	old, lang := newPackServer(t), newPackServer(t)
	lang.priv, lang.pub = old.priv, old.pub
	en := old.publish(t, "de", "1.2.1")
	old.lists(2, []plugins.Entry{en})
	lang.publish(t, "de", "1.2.1")
	lang.files["languages.json"] = old.files["languages.json"]
	l := newLanguages(t, old, "1.2.1")
	l.ListURL = lang.srv.URL + "/"
	if err := l.Install(context.Background(), "de"); err != nil {
		t.Fatal(err)
	}
	if lang.hits["/languages.json"] != 1 || lang.hits["/languages/de/1.2.1.json.bz2"] != 1 {
		t.Fatalf("language host hits %v", lang.hits)
	}
	if old.hits["/languages.json"] != 0 || old.hits["/languages/de/1.2.1.json.bz2"] != 0 {
		t.Fatalf("plugin host asked for language files: %v", old.hits)
	}
}

func TestLanguageHostDownHasNoFallback(t *testing.T) {
	old, lang := newPackServer(t), newPackServer(t)
	old.lists(2, []plugins.Entry{old.publish(t, "de", "1.2.1")})
	l := newLanguages(t, old, "1.2.1")
	l.ListURL = lang.srv.URL + "/"
	lang.srv.Close()
	if err := l.Install(context.Background(), "de"); err == nil {
		t.Fatal("install worked with the language host down")
	}
	if old.hits["/languages.json"] != 0 || old.hits["/languages/de/1.2.1.json.bz2"] != 0 {
		t.Fatalf("plugin host used as a fallback: %v", old.hits)
	}
}

func TestLanguageHostBadPackHasNoFallback(t *testing.T) {
	old, lang := newPackServer(t), newPackServer(t)
	en := old.publish(t, "de", "1.2.1")
	old.lists(2, []plugins.Entry{en})
	lang.set("languages.json", old.files["languages.json"])
	lang.set("languages/de/1.2.1.json.bz2", []byte("not the pack"))
	l := newLanguages(t, old, "1.2.1")
	l.ListURL = lang.srv.URL + "/"
	if err := l.Install(context.Background(), "de"); err == nil {
		t.Fatal("bad pack installed")
	}
	if old.hits["/languages/de/1.2.1.json.bz2"] != 0 {
		t.Fatalf("plugin host used as a fallback: %v", old.hits)
	}
}

package mediafiles

import "testing"

// Every language the reader names can be wanted, so a Romanian or Romansh
// Pick rule saves, and "any language" fits the limit.
func TestPickRulesWantAnyReadLanguage760(t *testing.T) {
	for _, l := range []string{"ro", "bg", "fa", "ta", "id", "rm", "mn", "ka", "en"} {
		if !pickLangs[l] {
			t.Errorf("%s cannot be wanted", l)
		}
	}
	if pickLangs["xx"] {
		t.Error("xx can be wanted")
	}
	if len(PickLanguages()) != len(langNames) {
		t.Errorf("PickLanguages %d, names %d", len(PickLanguages()), len(langNames))
	}
}

// The save check itself: a Romanian rule saves, "any language" (every
// code, as an old-app import builds it) saves, and an unknown code does not.
func TestCheckPickRulesLanguages760(t *testing.T) {
	for _, c := range []struct {
		want []string
		ok   bool
	}{
		{[]string{"ro"}, true}, {[]string{"rm", "mn", "ka"}, true}, {PickLanguages(), true},
		{[]string{"xx"}, false}, {[]string{"ro", "ro"}, false},
	} {
		b := GoodEveryday()
		b.Language.Wanted = c.want
		if err := CheckPickRules("x", []string{"movie", "show"}, b); (err == nil) != c.ok {
			t.Errorf("%v: err %v, want ok %v", c.want, err, c.ok)
		}
	}
}

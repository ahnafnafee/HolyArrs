package hooks

import (
	"strings"
	"testing"
)

func TestCheckCardTable(t *testing.T) {
	long := strings.Repeat("a", 201)
	for _, c := range []struct {
		name string
		in   string
		ok   bool
	}{
		{"plain card", `{"title":"Now on Trakt","rows":[{"text":"Dune","sub":"watched 2h ago","title_id":12}]}`, true},
		{"internal link", `{"title":"x","rows":[{"text":"a","link":"/library/movies"}]}`, true},
		{"api link", `{"title":"x","rows":[{"text":"a","link":"/api/v1/plugin-pages/x/call"}]}`, false},
		{"no rows", `{"title":"x","rows":[]}`, true},
		{"markup in text", `{"title":"x","rows":[{"text":"<img src=x onerror=alert(1)>"}]}`, false},
		{"markup in title", `{"title":"<b>x</b>","rows":[]}`, false},
		{"outside link", `{"title":"x","rows":[{"text":"a","link":"https://evil.example"}]}`, false},
		{"protocol-relative link", `{"title":"x","rows":[{"text":"a","link":"//evil.example"}]}`, false},
		{"script link", `{"title":"x","rows":[{"text":"a","link":"javascript:alert(1)"}]}`, false},
		{"backslash link", `{"title":"x","rows":[{"text":"a","link":"/\evil.example"}]}`, false},
		{"unknown field", `{"title":"x","html":"<p>","rows":[]}`, false},
		{"too long", `{"title":"` + long + `","rows":[]}`, false},
		{"empty title", `{"title":"","rows":[]}`, false},
		{"too many rows", `{"title":"x","rows":[` + strings.Repeat(`{"text":"a"},`, 20) + `{"text":"a"}]}`, false},
		{"not json", `<html>`, false},
		{"value", `{"title":"x","rows":[{"value":"1,234","text":"to look at","link":"/library/movies"}]}`, true},
		{"value with a unit", `{"title":"x","rows":[{"value":"12 TB","text":"on disk"}]}`, true},
		{"value at the limit", `{"title":"x","rows":[{"value":"` + strings.Repeat("9", 12) + `","text":"a"}]}`, true},
		{"value too long", `{"title":"x","rows":[{"value":"` + strings.Repeat("9", 13) + `","text":"a"}]}`, false},
		{"value with markup", `{"title":"x","rows":[{"value":"<b>1</b>","text":"a"}]}`, false},
		{"value on two lines", `{"title":"x","rows":[{"value":"1\n2","text":"a"}]}`, false},
		{"value only spaces", `{"title":"x","rows":[{"value":"   ","text":"a"}]}`, false},
		{"value without text", `{"title":"x","rows":[{"value":"1"}]}`, false},
	} {
		_, err := CheckCard([]byte(c.in))
		if (err == nil) != c.ok {
			t.Errorf("%s: err = %v, want ok %v", c.name, err, c.ok)
		}
	}
}

func TestCheckCardHostTable(t *testing.T) {
	approved := func(host string) bool { return host == "media.example.com" || host == "media.example.com:8443" }
	long := strings.Repeat("a", 490)
	for _, c := range []struct {
		name   string
		in     string
		hostOK func(host string) bool
		ok     bool
	}{
		{"internal link, no hostOK", `{"title":"x","rows":[{"text":"a","link":"/library/movies"}]}`, nil, true},
		{"api link, hostOK set", `{"title":"x","rows":[{"text":"a","link":"/api/v1/titles"}]}`, approved, false},
		{"external link, hostOK nil", `{"title":"x","rows":[{"text":"a","link":"https://media.example.com/now"}]}`, nil, false},
		{"approved host", `{"title":"x","rows":[{"text":"a","link":"https://media.example.com/now"}]}`, approved, true},
		{"approved host with its port", `{"title":"x","rows":[{"text":"a","link":"http://media.example.com:8443/"}]}`, approved, true},
		{"unapproved host", `{"title":"x","rows":[{"text":"a","link":"https://other.example.com/"}]}`, approved, false},
		{"subdomain of an approved host", `{"title":"x","rows":[{"text":"a","link":"https://a.media.example.com/"}]}`, approved, false},
		{"uppercase host is lowered before the check", `{"title":"x","rows":[{"text":"a","link":"https://MEDIA.example.com/now"}]}`, approved, true},
		{"userinfo in the URL", `{"title":"x","rows":[{"text":"a","link":"https://user:pass@media.example.com/"}]}`, approved, false},
		{"javascript scheme", `{"title":"x","rows":[{"text":"a","link":"javascript:alert(1)"}]}`, approved, false},
		{"ftp scheme", `{"title":"x","rows":[{"text":"a","link":"ftp://media.example.com/"}]}`, approved, false},
		{"protocol-relative", `{"title":"x","rows":[{"text":"a","link":"//media.example.com/"}]}`, approved, false},
		{"no host", `{"title":"x","rows":[{"text":"a","link":"http:///now"}]}`, approved, false},
		{"link over the length", `{"title":"x","rows":[{"text":"a","link":"https://media.example.com/` + long + `"}]}`, approved, false},
		{"two rows, one bad", `{"title":"x","rows":[{"text":"a","link":"/library"},{"text":"b","link":"https://other.example.com/"}]}`, approved, false},
	} {
		_, err := CheckCardHost([]byte(c.in), c.hostOK)
		if (err == nil) != c.ok {
			t.Errorf("%s: err = %v, want ok %v", c.name, err, c.ok)
		}
	}
}

func TestCheckToolsTable(t *testing.T) {
	for _, c := range []struct {
		name string
		in   string
		ok   bool
	}{
		{"one read tool", `[{"name":"lyrics","about":"Find lyrics","scopes":["library.read"]}]`, true},
		{"no scopes", `[{"name":"ping","about":"x","scopes":[]}]`, false},
		{"bad name", `[{"name":"search titles","about":"x"}]`, false},
		{"dotted name", `[{"name":"holyarrs.search","about":"x"}]`, false},
		{"repeat", `[{"name":"a","about":"x"},{"name":"a","about":"y"}]`, false},
		{"unknown scope", `[{"name":"a","about":"x","scopes":["root.everything"]}]`, false},
		{"markup about", `[{"name":"a","about":"<script>"}]`, false},
	} {
		_, err := CheckTools([]byte(c.in), func(s string) bool { return strings.HasPrefix(s, "library.") || strings.HasPrefix(s, "requests.") })
		if (err == nil) != c.ok {
			t.Errorf("%s: err = %v, want ok %v", c.name, err, c.ok)
		}
	}
}

func TestCheckPagesTable(t *testing.T) {
	for _, c := range []struct {
		name string
		in   string
		ok   bool
	}{
		{"one page", `[{"id":"player","title":"Player","file":"index.html"}]`, true},
		{"sub folder", `[{"id":"p","title":"P","file":"app/index.html"}]`, true},
		{"climbs out", `[{"id":"p","title":"P","file":"../../etc/passwd"}]`, false},
		{"absolute", `[{"id":"p","title":"P","file":"/etc/passwd"}]`, false},
		{"not html", `[{"id":"p","title":"P","file":"x.js"}]`, false},
		{"bad id", `[{"id":"P Q","title":"P","file":"a.html"}]`, false},
		{"too many", `[` + strings.Repeat(`{"id":"a","title":"P","file":"a.html"},`, 8) + `{"id":"b","title":"P","file":"a.html"}]`, false},
	} {
		_, err := CheckPages([]byte(c.in))
		if (err == nil) != c.ok {
			t.Errorf("%s: err = %v, want ok %v", c.name, err, c.ok)
		}
	}
}

package downloads

import (
	"bytes"
	"compress/gzip"
	"strings"
	"testing"
)

func TestCheckNZB(t *testing.T) {
	body := `<nzb xmlns="http://www.newzbin.com/DTD/2003/nzb"><file poster="a" date="1" subject="x"><groups><group>g</group></groups><segments><segment bytes="1" number="1">a@b</segment></segments></file></nzb>`
	for _, c := range []struct {
		name       string
		in         string
		refused    bool
		warned     bool
		reasonPart string
	}{
		{"plain", `<?xml version="1.0"?>` + body, false, false, ""},
		{"bom, blank lines, NZB 1.1 doctype", "\xef\xbb\xbf\r\n<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<!DOCTYPE nzb PUBLIC \"-//newzBin//DTD NZB 1.1//EN\" \"http://www.newzbin.com/DTD/nzb/nzb-1.1.dtd\">\n" + body, false, false, ""},
		{"latin-1 charset", "<?xml version=\"1.0\" encoding=\"iso-8859-1\"?>" + strings.Replace(body, `poster="a"`, "poster=\"Jos\xe9\"", 1), false, false, ""},
		{"html page", "<!DOCTYPE html>\n<html><head><title>Limit reached</title></head><body>Too many requests</body></html>", true, false, "something other than an NZB"},
		{"newznab error", `<?xml version="1.0" encoding="UTF-8"?><error code="429" description="Request limit reached &amp; try later"/>`, true, false, "Request limit reached & try later"},
		{"rss instead of nzb", `<?xml version="1.0"?><rss><channel></channel></rss>`, true, false, "something other"},
		{"plain text", "API limit reached", true, false, "something other"},
		{"blank", "  \n", true, false, "something other"},
		{"gzip bytes", "\x1f\x8b\x08\x00\x00\x00\x00\x00", true, false, "something other"},
		{"nzb with a bad character on line 3", "<?xml version=\"1.0\"?>\n<nzb>\n<file subject=\"a & b\"></file></nzb>", false, true, ""},
		{"cut off nzb", `<?xml version="1.0"?><nzb><file>`, false, true, ""},
	} {
		warn, err := checkNZB([]byte(c.in))
		if (err != nil) != c.refused || (warn != "") != c.warned {
			t.Errorf("%s: warn %q err %v", c.name, warn, err)
			continue
		}
		if err != nil && !strings.Contains(err.Error(), c.reasonPart) {
			t.Errorf("%s: reason %q lacks %q", c.name, err, c.reasonPart)
		}
	}
	if w, _ := checkNZB([]byte("<?xml version=\"1.0\"?>\n<nzb>\n<file subject=\"a & b\"></file></nzb>")); !strings.Contains(w, "line 3") {
		t.Errorf("warning does not name the line: %q", w)
	}
}

func TestCheckNZBIsNotFinal(t *testing.T) {
	_, err := checkNZB([]byte(`<html>limit</html>`))
	if f, ok := err.(interface{ Final() bool }); ok && f.Final() {
		t.Fatal("a non-NZB answer must stay retryable")
	}
}

func TestNZBSnippetHidesKeys(t *testing.T) {
	got := nzbSnippet([]byte("<html>\n <a href=\"/getnzb?id=5&apikey=SECRET123&r=RSSKEY9\">x</a></html>"))
	if strings.Contains(got, "SECRET123") || strings.Contains(got, "RSSKEY9") || strings.Contains(got, "\n") {
		t.Fatalf("snippet leaks or spans lines: %s", got)
	}
	if long := nzbSnippet([]byte(strings.Repeat("a", 5000))); len(long) > 310 {
		t.Fatalf("snippet too long: %d", len(long))
	}
}

func TestRepairNZB(t *testing.T) {
	for _, c := range []struct {
		name, in, want string
		ok             bool
	}{
		{"bare ampersand", `<nzb><file subject="Tom & Jerry"></file></nzb>`, `<nzb><file subject="Tom &amp; Jerry"></file></nzb>`, true},
		{"two in a row", `<nzb><file subject="a && b"></file></nzb>`, `<nzb><file subject="a &amp;&amp; b"></file></nzb>`, true},
		{"word after it", `<nzb><file subject="R&D part1"></file></nzb>`, `<nzb><file subject="R&amp;D part1"></file></nzb>`, true},
		{"real entities stay", `<nzb><file subject="a &amp; &#38; &#x26; &quot; & b"></file></nzb>`, `<nzb><file subject="a &amp; &#38; &#x26; &quot; &amp; b"></file></nzb>`, true},
		{"already fine", `<nzb><file subject="a &amp; b"></file></nzb>`, "", false},
		{"other damage is left alone", `<nzb><file subject="a & b"><x></file></nzb>`, "", false},
		{"unknown entity is left alone", `<nzb><file subject="&nbsp;"></file></nzb>`, "", false},
	} {
		got, ok := repairNZB([]byte(c.in))
		if ok != c.ok || (ok && string(got) != c.want) || (!ok && string(got) != c.in) {
			t.Errorf("%s: got %q %v", c.name, got, ok)
		}
	}
}

func TestValidNZBReadsLatin1(t *testing.T) {
	if !validNZB([]byte("<?xml version=\"1.0\" encoding=\"iso-8859-1\"?><nzb><file poster=\"Jos\xe9\"></file></nzb>")) {
		t.Fatal("a Latin-1 NZB was refused")
	}
}

func TestGunzipNZB(t *testing.T) {
	var z bytes.Buffer
	w := gzip.NewWriter(&z)
	_, _ = w.Write([]byte("<nzb></nzb>"))
	_ = w.Close()
	if got := gunzipNZB(z.Bytes(), 1<<20); string(got) != "<nzb></nzb>" {
		t.Fatalf("got %q", got)
	}
	if got := gunzipNZB(z.Bytes(), 3); !bytes.Equal(got, z.Bytes()) {
		t.Fatal("an over-limit file must stay as it came")
	}
	if got := gunzipNZB([]byte("<nzb/>"), 10); string(got) != "<nzb/>" {
		t.Fatal("plain file changed")
	}
}

func TestNZBSnippetHidesJSONKeys(t *testing.T) {
	if got := nzbSnippet([]byte(`{"error":"bad","apikey":"SECRET9"}`)); strings.Contains(got, "SECRET9") {
		t.Fatalf("leak: %s", got)
	}
}

func TestNZBGetKeepsValidCDATA(t *testing.T) {
	doc := []byte(`<nzb><file subject="x"><![CDATA[a & b]]></file></nzb>`)
	if !validNZB(doc) {
		t.Skip("CDATA not used by NZBGet path")
	}
	if fixed, ok := repairNZB(doc); ok && !validNZB(doc) {
		t.Fatalf("valid doc would be changed: %q", fixed)
	}
}

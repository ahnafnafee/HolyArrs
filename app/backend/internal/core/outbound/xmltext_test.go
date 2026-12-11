package outbound

import (
	"bytes"
	"testing"
)

var oddTexts = []string{"\x00", "\x0b", "\x1f", "\uFFFE", "\uFFFF", "\xff", "\xed\xa0\x80", "&#0;", "&#x1F;", "&#65535;", "&#x0FFFE;", "&#xD800;", "&#99999999999999999999;"}

func TestCleanXML(t *testing.T) {
	plain := []byte("<a b=\"x &amp; &#65; &#x1F600; &#xFFFD;\">tab\t é \U0001F600 \uFFFD &amp;#1;</a>")
	for _, with := range []string{"\uFFFD", ""} {
		if got := CleanXML(plain, with); !bytes.Equal(got, plain) {
			t.Fatalf("changed good text: %q", got)
		}
	}
	for _, odd := range oddTexts {
		var a struct {
			Attr string `xml:"b,attr"`
			Text string `xml:",chardata"`
		}
		in := []byte(`<a b="` + odd + `">x` + odd + `y</a>`)
		if err := UnmarshalXML(in, &a); err != nil || a.Text != "x\uFFFDy" || a.Attr != "\uFFFD" {
			t.Errorf("%q: %+q %v", odd, a, err)
		}
	}
}

func TestCleanXMLDropKeepsNamesReadable(t *testing.T) {
	for _, odd := range oddTexts {
		var s string
		if err := UnmarshalNamesXML([]byte("<a>Movie.2020.2160p"+odd+".BluRay</a>"), &s); err != nil || s != "Movie.2020.2160p.BluRay" {
			t.Errorf("%q: %q %v", odd, s, err)
		}
	}
}

func BenchmarkCleanXMLPlain(b *testing.B) {
	page := bytes.Repeat([]byte("<item><title>The.Show.S01E02.1080p.WEB-DL &amp; more é</title></item>"), 20000)
	b.SetBytes(int64(len(page)))
	for b.Loop() {
		CleanXML(page, "\uFFFD")
	}
}

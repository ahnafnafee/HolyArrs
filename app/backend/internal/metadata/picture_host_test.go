package metadata

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type fixedAnswer struct{ ctype, body string }

func (f fixedAnswer) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, ContentLength: -1, Header: http.Header{"Content-Type": {f.ctype}}, Body: io.NopCloser(strings.NewReader(f.body))}, nil
}

// Picture addresses on any other host come back on the install's own;
// other addresses and answers that are not JSON are left alone.
func TestPictureHostSwapsOtherAddress(t *testing.T) {
	old, own := "https://old.example/metadata/v1/img/", DefaultServiceURL+"/metadata/v1/img/"
	read := func(ctype, body string) string {
		resp, err := pictureHost{next: fixedAnswer{ctype, body}, own: own}.RoundTrip(&http.Request{})
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		if resp.ContentLength >= 0 && int(resp.ContentLength) != len(b) {
			t.Fatalf("length says %d, body is %d", resp.ContentLength, len(b))
		}
		return string(b)
	}
	in := `{"logo":"` + old + `logo/603/500.png","p":"https://a-2.old.example:8443/metadata/v1/img/person/1/500.webp","own":"` + own + `x.png","site":"https://old.example/metadata/v1/other","tmdb":"https://image.tmdb.org/t/p/w342/x.jpg"}`
	want := `{"logo":"` + own + `logo/603/500.png","p":"` + own + `person/1/500.webp","own":"` + own + `x.png","site":"https://old.example/metadata/v1/other","tmdb":"https://image.tmdb.org/t/p/w342/x.jpg"}`
	if got := read("application/json; charset=utf-8", in); got != want {
		t.Fatalf("got %s", got)
	}
	if got := read("image/webp", in); got != in {
		t.Fatalf("a picture was changed: %s", got)
	}
}

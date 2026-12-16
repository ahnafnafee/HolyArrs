package logs

import (
	"strings"
	"testing"
)

// Titles may hold the word Basic; a sign-in after it still goes.
func TestRedactKeysBasic(t *testing.T) {
	for _, in := range []string{
		"sent Basic dXNlcjpodW50ZXIy",
		"sent basic dXNlcjpodW50ZXIyMQ==",
		"Authorization: Basic dXNlcjpodW50ZXIy",
		"Authorization:\t  Basic dXNlcjpodW50ZXIy",
		"Authorization=Basic dXNlcjpodW50ZXIy",
		`{"Proxy-Authorization": "Basic dXNlcjpodW50ZXIy"}`,
		"Authorization: Basic dXNlcjpodW50Z",
	} {
		if got := RedactKeys(in); strings.Contains(got, "dXNlcjpodW50Z") {
			t.Errorf("%q left a sign-in: %q", in, got)
		}
	}
	for _, in := range []string{"Basic Instinct.1992.1080p.BluRay.x264-GRP", "Basic Instinct 1992", "Basic Training.S01E01"} {
		if got := RedactKeys(in); got != in {
			t.Errorf("%q became %q", in, got)
		}
	}
}

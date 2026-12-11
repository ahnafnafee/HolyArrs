package mediaservers

import "testing"

func TestPlexPartsOddText(t *testing.T) {
	ps, err := parsePlexParts(testLangs, []byte("<MediaContainer><Video><Media><Part id=\"1\"><Stream id=\"2\" streamType=\"2\" title=\"a\x01\uFFFE\"/></Part></Media></Video></MediaContainer>"))
	if err != nil || len(ps) != 1 || len(ps[0].Audio) != 1 {
		t.Fatalf("%+v %v", ps, err)
	}
}

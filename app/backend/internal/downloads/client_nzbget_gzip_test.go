package downloads

import (
	"bytes"
	"compress/gzip"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// A .nzb.gz a Source sends as it is gets unpacked, as on the SABnzbd path.
func TestNZBGetTakesAGzippedNZB(t *testing.T) {
	f, base := startNZBGet(t)
	var z bytes.Buffer
	w := gzip.NewWriter(&z)
	_, _ = w.Write([]byte("\xef\xbb\xbf<nzb></nzb>"))
	_ = w.Close()
	s := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { _, _ = rw.Write(z.Bytes()) }))
	defer s.Close()
	id, err := NewNZBGet(base, f.user, f.pass, nil).Add(context.Background(), ownSource(AddRequest{URL: s.URL, Name: "gz", Category: "tv",
		OperationKey: "gz", AllowLocal: true}))
	if err != nil || id == "" || f.adds != 1 {
		t.Fatalf("id=%q adds=%d err=%v", id, f.adds, err)
	}
}

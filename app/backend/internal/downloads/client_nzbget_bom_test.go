package downloads

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// An NZB that starts with a UTF-8 byte-order mark is sent like any other.
func TestNZBGetTakesAByteOrderMark(t *testing.T) {
	f, base := startNZBGet(t)
	const doc = "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\r\n<nzb></nzb>"
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("\xef\xbb\xbf" + doc)) }))
	defer s.Close()
	id, err := NewNZBGet(base, f.user, f.pass, nil).Add(context.Background(), ownSource(AddRequest{URL: s.URL, Name: "bom", Category: "tv",
		OperationKey: "bom", AllowLocal: true}))
	if err != nil || id == "" || f.adds != 1 {
		t.Fatalf("id=%q adds=%d err=%v", id, f.adds, err)
	}
}

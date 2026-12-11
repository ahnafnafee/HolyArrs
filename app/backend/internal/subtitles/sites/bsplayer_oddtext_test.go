package sites

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestBSPlayerOddNameKeepsResults(t *testing.T) {
	old := bspSearchWait
	bspSearchWait = 0
	t.Cleanup(func() { bspSearchWait = old })
	f := bspFake()
	s := fakeSite(t, "bsplayer", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &bufferedAnswer{ResponseWriter: w}
		f.ServeHTTP(rec, r)
		_, _ = io.WriteString(w, strings.ReplaceAll(rec.body.String(), "<subName>", "<subName>\uFFFE\x01"))
	}))
	got, err := s.Search(context.Background(), bspQuery)
	if err != nil || len(got) != 2 {
		t.Fatalf("%+v %v", got, err)
	}
}

type bufferedAnswer struct {
	http.ResponseWriter
	body strings.Builder
}

func (b *bufferedAnswer) Write(p []byte) (int, error) { return b.body.Write(p) }

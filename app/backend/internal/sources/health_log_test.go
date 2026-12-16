package sources

import (
	"bytes"
	"context"
	"log"
	"os"
	"strings"
	"testing"
	"time"
)

func TestRecord_FailedCallIsLogged(t *testing.T) {
	f := seed(t, "http://example.invalid")
	var out bytes.Buffer
	log.SetOutput(&out)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	Record(context.Background(), f.s, f.srcID, "search", time.Millisecond, nil)
	if out.Len() != 0 {
		t.Fatalf("a working call logged %q", out.String())
	}
	Record(context.Background(), f.s, f.srcID, "search", time.Millisecond,
		&Error{Kind: KindDown, Msg: "dial tcp 10.0.0.2:9696: connect: connection refused"})
	// The same failure again is not logged twice; after a success it is.
	n := out.Len()
	Record(context.Background(), f.s, f.srcID, "search", time.Millisecond,
		&Error{Kind: KindDown, Msg: "dial tcp 10.0.0.2:9696: connect: connection refused"})
	if out.Len() != n {
		t.Fatalf("a repeated failure was logged again: %q", out.String())
	}
	Record(context.Background(), f.s, f.srcID, "search", time.Millisecond, nil)
	Record(context.Background(), f.s, f.srcID, "search", time.Millisecond,
		&Error{Kind: KindDown, Msg: "dial tcp 10.0.0.2:9696: connect: connection refused"})
	if out.Len() == n {
		t.Fatal("a failure after a success was not logged")
	}
	for _, want := range []string{"search failed (down)", "connection refused"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("log %q lacks %q", out.String(), want)
		}
	}
}

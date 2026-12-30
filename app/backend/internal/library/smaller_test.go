package library

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// TestSmallerMakesASmallCopy: 250 is made here from the stored 500 (once),
// keeps the shape, counts toward the cap, and a picture already that small
// is used as it is.
func TestSmallerMakesASmallCopy(t *testing.T) {
	dir := t.TempDir()
	c := &ArtworkCache{Dir: dir}
	big := ArtworkName("https://api.example.test/metadata/v1/img/album/x/500.webp?v=1")
	if err := os.WriteFile(filepath.Join(dir, big), jpegBytes(t, 500, 400), 0o640); err != nil {
		t.Fatal(err)
	}
	name, p, err := c.Smaller(big, 250)
	if err != nil || name == big || !strings.HasSuffix(name, ".jpg") {
		t.Fatalf("%q %v", name, err)
	}
	f, _ := os.Open(p)
	cfg, err := jpeg.DecodeConfig(f)
	_ = f.Close()
	if err != nil || cfg.Width != 250 || cfg.Height != 200 {
		t.Fatalf("made %dx%d (%v)", cfg.Width, cfg.Height, err)
	}
	st, _ := os.Stat(p)
	again, _, err := c.Smaller(big, 250)
	if st2, _ := os.Stat(p); err != nil || again != name || st2.Size() != st.Size() {
		t.Fatalf("not reused: %q %v", again, err)
	}
	if c.size < st.Size() {
		t.Fatal("the copy was not counted toward the cap")
	}
	// A small PNG stays as it is.
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 200, 200)))
	tiny := ArtworkName("https://api.example.test/metadata/v1/img/album/y/500.webp")
	_ = os.WriteFile(filepath.Join(dir, tiny), b.Bytes(), 0o640)
	if n, _, err := c.Smaller(tiny, 250); err != nil || n != tiny {
		t.Fatalf("small picture copied: %q %v", n, err)
	}
	if _, _, err := c.Smaller("0123456789abcdef0123456789abcdef.webp", 250); !errors.Is(err, ErrArtworkNotStored) {
		t.Fatalf("missing picture: %v", err)
	}
}

func TestSmallerAskedManyTimesAtOnce(t *testing.T) {
	dir := t.TempDir()
	c := &ArtworkCache{Dir: dir}
	big := ArtworkName("https://api.example.test/metadata/v1/img/album/sf/500.webp?v=1")
	if err := os.WriteFile(filepath.Join(dir, big), jpegBytes(t, 500, 400), 0o640); err != nil {
		t.Fatal(err)
	}
	const n = 10
	names := make([]string, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			names[i], _, errs[i] = c.Smaller(big, 250)
		}(i)
	}
	close(start)
	wg.Wait()
	for i := range n {
		if errs[i] != nil {
			t.Fatalf("goroutine %d err: %v", i, errs[i])
		}
		if names[i] != names[0] {
			t.Fatalf("goroutine %d got %q, want %q", i, names[i], names[0])
		}
	}
	st, err := os.Stat(filepath.Join(dir, names[0]))
	if err != nil {
		t.Fatal(err)
	}
	bigSt, err := os.Stat(filepath.Join(dir, big))
	if err != nil {
		t.Fatal(err)
	}
	// Two may be made at the same moment (smallerSlots), the rest use what is there.
	if c.size > bigSt.Size()+2*st.Size() {
		t.Fatalf("counted %d bytes for a copy of %d: it was made again and again", c.size, st.Size())
	}
}

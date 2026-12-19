package downloads

import (
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func BenchmarkOutsidePatch1000(b *testing.B) {
	d := domain.Downloader{ID: 1, Protocol: "torrent", Name: "q"}
	p := Job{ID: "abcdef0123456789abcdef0123456789abcdef01", Name: "Some.Show.S01E01.1080p.WEB-DL.x264-GRP", Progress: 1, Ratio: 1.5, SeedingTime: 1000}
	c := p
	c.SeedingTime = 1002
	b.ReportAllocs()
	for b.Loop() {
		for range 1000 {
			outsideChanged(d, p, c)
		}
	}
}

func TestOutsideRowUnchangedIsCheap(t *testing.T) {
	d := domain.Downloader{ID: 1, Protocol: "torrent", Name: "q"}
	p := Job{ID: "abc", Name: "Some.Show.S01E01", Progress: 1, SeedingTime: 1000}
	c := p
	c.SeedingTime = 1002
	if f := outsideChanged(d, p, c); len(f) != 0 {
		t.Fatalf("unchanged row: %v", f)
	}
	if n := testing.AllocsPerRun(10, func() { outsideChanged(d, p, c) }); n > 20 {
		t.Fatalf("an unchanged row made %.0f allocations", n)
	}
	c.UpSpeed = 5
	if f := outsideChanged(d, p, c); f["up_speed"] == nil {
		t.Fatalf("changed row: %v", f)
	}
}

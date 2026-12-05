package sources

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net"
	"sync"
	"testing"
	"time"
)

func localDial(ctx context.Context, network, addr string) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, network, addr)
}

// fakeTracker answers BEP 15 on 127.0.0.1. Seeders for a hash are given by seeds (default 7).
type fakeTracker struct {
	addr  string
	mu    sync.Mutex
	sizes []int // hashes in each scrape packet
}

func startTracker(t *testing.T, seeds map[string]int, answer bool) *fakeTracker {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pc.Close() })
	ft := &fakeTracker{addr: pc.LocalAddr().String()}
	go func() {
		buf := make([]byte, 4096)
		for {
			n, from, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			if !answer || n < 16 {
				continue
			}
			switch binary.BigEndian.Uint32(buf[8:]) {
			case 0:
				if binary.BigEndian.Uint64(buf) != 0x41727101980 {
					continue
				}
				out := make([]byte, 16)
				copy(out[4:8], buf[12:16])
				binary.BigEndian.PutUint64(out[8:], 0xC0FFEE)
				_, _ = pc.WriteTo(out, from)
			case 2:
				if binary.BigEndian.Uint64(buf) != 0xC0FFEE {
					continue
				}
				k := (n - 16) / 20
				ft.mu.Lock()
				ft.sizes = append(ft.sizes, k)
				ft.mu.Unlock()
				out := make([]byte, 8+12*k)
				binary.BigEndian.PutUint32(out, 2)
				copy(out[4:8], buf[12:16])
				for i := 0; i < k; i++ {
					h := hex.EncodeToString(buf[16+20*i : 36+20*i])
					s, ok := seeds[h]
					if !ok {
						s = 7
					}
					binary.BigEndian.PutUint32(out[8+12*i:], uint32(s))
					binary.BigEndian.PutUint32(out[12+12*i:], uint32(s+1))
					binary.BigEndian.PutUint32(out[16+12*i:], uint32(s+2))
				}
				_, _ = pc.WriteTo(out, from)
			}
		}
	}()
	return ft
}

func hashN(i int) string { return fmt.Sprintf("%040x", i+1) }

func TestScrapeTracker_ReadsCounts(t *testing.T) {
	h := hashN(0)
	ft := startTracker(t, map[string]int{h: 42}, true)
	got, err := scrapeTracker(context.Background(), localDial, ft.addr, []string{h})
	if err != nil {
		t.Fatal(err)
	}
	if c := got[h]; c.Seeders != 42 || c.Completed != 43 || c.Leechers != 44 {
		t.Fatalf("got %+v", c)
	}
}

func TestScrapeTracker_SplitsAt70(t *testing.T) {
	var hs []string
	for i := 0; i < 100; i++ {
		hs = append(hs, hashN(i))
	}
	ft := startTracker(t, nil, true)
	got, err := scrapeTracker(context.Background(), localDial, ft.addr, hs)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 100 {
		t.Fatalf("answers for %d hashes, want 100", len(got))
	}
	ft.mu.Lock()
	defer ft.mu.Unlock()
	if len(ft.sizes) != 2 || ft.sizes[0] != 70 || ft.sizes[1] != 30 {
		t.Fatalf("packets %v, want [70 30]", ft.sizes)
	}
}

func TestScrapeAll_SilentTrackerDoesNotBlockOthers(t *testing.T) {
	h := hashN(0)
	good := startTracker(t, map[string]int{h: 5}, true)
	dead := startTracker(t, nil, false)
	ctx, cancel := context.WithTimeout(context.Background(), 600*time.Millisecond)
	defer cancel()
	start := time.Now()
	got := scrapeAll(ctx, localDial, []string{dead.addr, good.addr}, []string{h})
	if took := time.Since(start); took > 3*time.Second {
		t.Fatalf("waited %s", took)
	}
	if len(got) != 1 || got[0][h].Seeders != 5 {
		t.Fatalf("got %+v", got)
	}
}

func TestScrapeTracker_SilentTrackerTimesOut(t *testing.T) {
	dead := startTracker(t, nil, false)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if _, err := scrapeTracker(ctx, localDial, dead.addr, []string{hashN(0)}); err == nil {
		t.Fatal("a silent tracker should be an error")
	}
}

func TestTrackersFor_DefaultsPlusMagnetUDPOnly(t *testing.T) {
	links := []string{
		"magnet:?xt=urn:btih:" + hashN(0) + "&tr=udp%3A%2F%2Ftracker.example.org%3A6969%2Fannounce&tr=http%3A%2F%2Fweb.example.org%2Fannounce&tr=udp%3A%2F%2Ftracker.opentrackr.org%3A1337",
		"http://src/a.torrent",
	}
	got := trackersFor(links)
	want := append(append([]string{}, defaultTrackers...), "tracker.example.org:6969")
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	var many []string
	for i := 0; i < 20; i++ {
		many = append(many, fmt.Sprintf("magnet:?xt=urn:btih:%s&tr=udp%%3A%%2F%%2Ft%d.example.org%%3A80", hashN(i), i))
	}
	if n := len(trackersFor(many)); n != maxScrapeTrackers {
		t.Fatalf("%d trackers, want cap %d", n, maxScrapeTrackers)
	}
}

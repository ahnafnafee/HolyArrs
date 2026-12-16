package downloads

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// orderQB is a qBittorrent that keeps one torrent's piece order and flips it
// on each toggle, as the real client does.
type orderQB struct {
	mu                    sync.Mutex
	firstLast, sequential bool
	flFlips, seqFlips     int
	gone                  bool
	undone                bool // someone flips each switch straight back (qBittorrent's own page)
}

func (f *orderQB) start(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		f.mu.Lock()
		defer f.mu.Unlock()
		switch r.URL.Path {
		case "/api/v2/torrents/info":
			if f.gone || r.Form.Get("hashes") == "" {
				_, _ = w.Write([]byte(`[]`))
				return
			}
			_, _ = w.Write([]byte(`[{"hash":"` + r.Form.Get("hashes") + `","state":"downloading","f_l_piece_prio":` +
				strconv.FormatBool(f.firstLast) + `,"seq_dl":` + strconv.FormatBool(f.sequential) + `}]`))
		case "/api/v2/torrents/toggleFirstLastPiecePrio", "/api/v2/torrents/toggleSequentialDownload":
			// Like the real client: toggles need POST and hashes, and an unknown torrent is ignored.
			if r.Method != http.MethodPost || r.Form.Get("hashes") == "" {
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}
			if f.gone || f.undone {
				return
			}
			if r.URL.Path == "/api/v2/torrents/toggleFirstLastPiecePrio" {
				f.firstLast = !f.firstLast
				f.flFlips++
			} else {
				f.sequential = !f.sequential
				f.seqFlips++
			}
		case "/api/v2/sync/maindata":
			_, _ = w.Write([]byte(`{"torrents":{}}`))
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func (f *orderQB) flips() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.flFlips, f.seqFlips
}

func setTo(b bool) *bool { return &b }

func TestPieceOrderSetsNotToggles(t *testing.T) {
	f := &orderQB{}
	q := NewQbittorrent(f.start(t), nil)
	ctx := context.Background()
	h := "abcdabcdabcdabcdabcdabcdabcdabcdabcdabcd"
	got, err := q.SetPieceOrder(ctx, h, setTo(true), nil)
	if err != nil || got != (PieceOrder{FirstLast: true}) {
		t.Fatalf("first and last on: %+v %v", got, err)
	}
	// Asking again for what is already set sends no toggle.
	for range 2 {
		if got, err = q.SetPieceOrder(ctx, h, setTo(true), setTo(false)); err != nil || got != (PieceOrder{FirstLast: true}) {
			t.Fatalf("again: %+v %v", got, err)
		}
	}
	if fl, seq := f.flips(); fl != 1 || seq != 0 {
		t.Fatalf("flips %d %d, want 1 0", fl, seq)
	}
	if got, err = q.SetPieceOrder(ctx, h, setTo(false), setTo(true)); err != nil || got != (PieceOrder{Sequential: true}) {
		t.Fatalf("swap: %+v %v", got, err)
	}
	if read, err := q.PieceOrder(ctx, h); err != nil || read != got {
		t.Fatalf("read %+v %v, want %+v", read, err, got)
	}
	if fl, seq := f.flips(); fl != 2 || seq != 1 {
		t.Fatalf("flips %d %d, want 2 1", fl, seq)
	}
	f.gone = true
	if _, err := q.SetPieceOrder(ctx, h, setTo(true), nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("gone torrent: %v", err)
	}
	if _, err := q.SetPieceOrder(ctx, "all", setTo(true), nil); err == nil {
		t.Fatal("a non-hash id passed")
	}
}

func TestPieceOrderOnlyWhereSupported(t *testing.T) {
	if err := asPieceOrderer(&Transmission{}, func(PieceOrderer) error { return nil }); !errors.Is(err, ErrNotSupported) {
		t.Fatalf("Transmission: %v", err)
	}
	f := &orderQB{}
	ro := readOnly(NewQbittorrent(f.start(t), nil))
	err := asPieceOrderer(ro, func(p PieceOrderer) error {
		_, err := p.SetPieceOrder(context.Background(), "abcdabcdabcdabcdabcdabcdabcdabcdabcdabcd", setTo(true), nil)
		return err
	})
	if !errors.Is(err, ErrReadOnly) {
		t.Fatalf("read-only Downloader: %v", err)
	}
	if fl, _ := f.flips(); fl != 0 {
		t.Fatal("a read-only Downloader was changed")
	}
}

// route: GET /api/v1/downloads/{id}/piece-order
// route: PUT /api/v1/downloads/{id}/piece-order
func TestDownloadPieceOrderRoute(t *testing.T) {
	t.Parallel()
	x := seed41(t, mediafiles.SlotDownloading, "downloading")
	f := &orderQB{}
	exec41(t, x.s, "UPDATE downloaders SET url = ?", f.start(t))
	base := x.srv.URL + "/api/v1/downloads/" + itoa(x.dlID) + "/piece-order"
	var got PieceOrder
	_ = json.Unmarshal(do(t, "GET", base, "", 200), &got)
	if got != (PieceOrder{}) {
		t.Fatalf("start %+v", got)
	}
	do(t, "PUT", base, `{}`, 400)
	do(t, "PUT", base, `{"first_last":"yes"}`, 400)
	for range 2 {
		got = PieceOrder{}
		_ = json.Unmarshal(do(t, "PUT", base, `{"first_last":true,"sequential":true}`, 200), &got)
		if got != (PieceOrder{FirstLast: true, Sequential: true}) {
			t.Fatalf("on %+v", got)
		}
	}
	if fl, seq := f.flips(); fl != 1 || seq != 1 {
		t.Fatalf("flips %d %d after the same body twice, want 1 1", fl, seq)
	}
	got = PieceOrder{}
	_ = json.Unmarshal(do(t, "PUT", base, `{"sequential":false}`, 200), &got)
	if got != (PieceOrder{FirstLast: true}) {
		t.Fatalf("sequential off %+v", got)
	}
	do(t, "PUT", x.srv.URL+"/api/v1/downloads/999/piece-order", `{"first_last":true}`, 404)
	exec41(t, x.s, "UPDATE downloads SET state = 'cleaned'")
	do(t, "PUT", base, `{"first_last":false}`, 409)
}

// Two identical requests at once must not both toggle and undo each other.
func TestPieceOrderConcurrentRequestsAgree(t *testing.T) {
	f := &orderQB{}
	q := NewQbittorrent(f.start(t), nil)
	h := "abcdabcdabcdabcdabcdabcdabcdabcdabcdabcd"
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func() { defer wg.Done(); _, errs[i] = q.SetPieceOrder(context.Background(), h, nil, setTo(true)) }()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("request %d: %v", i, err)
		}
	}
	if _, seq := f.flips(); seq != 1 || !f.sequential {
		t.Fatalf("want one toggle ending on, got %d toggles, sequential=%v", seq, f.sequential)
	}
}

// The answer comes from qBittorrent after the change, so a switch flipped
// back elsewhere at the same moment is reported, not claimed as done.
func TestPieceOrderAnswerIsReadBack(t *testing.T) {
	f := &orderQB{undone: true}
	q := NewQbittorrent(f.start(t), nil)
	got, err := q.SetPieceOrder(context.Background(), "abcdabcdabcdabcdabcdabcdabcdabcdabcdabcd", setTo(true), nil)
	if err == nil || got.FirstLast {
		t.Fatalf("want an error and first-last still off, got %+v %v", got, err)
	}
}

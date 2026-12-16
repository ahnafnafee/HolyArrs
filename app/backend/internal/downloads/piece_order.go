package downloads

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sync"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// PieceOrder is the order a torrent fetches its pieces in. FirstLast fetches
// each file's first and last pieces before the rest, so a player or a file
// reader can open a file that is still downloading. Sequential fetches the
// pieces from start to end.
type PieceOrder struct {
	FirstLast  bool `json:"first_last"`
	Sequential bool `json:"sequential"`
}

// PieceOrderer is the optional part of an engine that reads and sets a
// torrent's piece order.
type PieceOrderer interface {
	PieceOrder(ctx context.Context, id string) (PieceOrder, error)
	// SetPieceOrder turns each given switch on or off; a nil one is left as
	// it is. It answers the order after the change.
	SetPieceOrder(ctx context.Context, id string, firstLast, sequential *bool) (PieceOrder, error)
}

// PieceOrder reads a torrent's piece order.
func (q *Qbittorrent) PieceOrder(ctx context.Context, id string) (PieceOrder, error) {
	h, err := qbitHash(id)
	if err != nil {
		return PieceOrder{}, err
	}
	b, err := q.call(ctx, http.MethodGet, "torrents/info", url.Values{"hashes": {h}})
	if err != nil {
		return PieceOrder{}, err
	}
	var rows []struct {
		FirstLast  bool `json:"f_l_piece_prio"`
		Sequential bool `json:"seq_dl"`
	}
	if err := json.Unmarshal(b, &rows); err != nil {
		return PieceOrder{}, fmt.Errorf("qbittorrent torrents/info: %w", err)
	}
	if len(rows) == 0 {
		return PieceOrder{}, ErrNotFound
	}
	return PieceOrder{FirstLast: rows[0].FirstLast, Sequential: rows[0].Sequential}, nil
}

// pieceOrderLocks keeps two SetPieceOrder calls for the same torrent from
// both reading the old state and both toggling, which would undo each other.
var pieceOrderLocks sync.Map // torrent hash -> *sync.Mutex

// SetPieceOrder sets a torrent's piece order. qBittorrent only offers
// toggles, so the order is read first and a switch is flipped only when it
// differs; asking twice for the same order changes nothing. The answer is
// read back from qBittorrent, so a change made elsewhere at the same moment
// (its own web page) shows as an error instead of a wrong answer.
func (q *Qbittorrent) SetPieceOrder(ctx context.Context, id string, firstLast, sequential *bool) (PieceOrder, error) {
	h, err := qbitHash(id)
	if err != nil {
		return PieceOrder{}, err
	}
	mu, _ := pieceOrderLocks.LoadOrStore(h, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	defer mu.(*sync.Mutex).Unlock()
	now, err := q.PieceOrder(ctx, h)
	if err != nil {
		return PieceOrder{}, err
	}
	if firstLast != nil && *firstLast != now.FirstLast {
		if _, err := q.call(ctx, http.MethodPost, "torrents/toggleFirstLastPiecePrio", url.Values{"hashes": {h}}); err != nil {
			return now, err
		}
	}
	if sequential != nil && *sequential != now.Sequential {
		if _, err := q.call(ctx, http.MethodPost, "torrents/toggleSequentialDownload", url.Values{"hashes": {h}}); err != nil {
			return now, fmt.Errorf("first and last pieces may already have changed: %w", err)
		}
	}
	got, err := q.PieceOrder(ctx, h)
	if err != nil {
		return now, err
	}
	if (firstLast != nil && got.FirstLast != *firstLast) || (sequential != nil && got.Sequential != *sequential) {
		return got, fmt.Errorf("qbittorrent: the piece order changed elsewhere at the same time; ask again")
	}
	return got, nil
}

func asPieceOrderer(e Engine, f func(PieceOrderer) error) error {
	p, ok := e.(PieceOrderer)
	if !ok {
		return ErrNotSupported
	}
	return f(p)
}

// downloadPieceOrder reads whether a torrent fetches its first and last
// pieces first and whether it downloads in order.
func (a *Web) downloadPieceOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := idIn(w, r, "download")
	if !ok {
		return
	}
	var out PieceOrder
	err := a.Manager().Inspect(r.Context(), id, func(e Engine, ext string) error {
		return asPieceOrderer(e, func(p PieceOrderer) error {
			var err error
			out, err = p.PieceOrder(r.Context(), ext)
			return err
		})
	})
	if err != nil {
		clientControlError(w, err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, out)
}

const pieceOrderBody = `body is {"first_last": true or false, "sequential": true or false}; give one or both`

// setDownloadPieceOrder switches first and last pieces first and in-order
// download on or off for one torrent. It sets, never toggles, so sending the
// same body again changes nothing.
func (a *Web) setDownloadPieceOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := idIn(w, r, "download")
	if !ok {
		return
	}
	var in struct {
		FirstLast  *bool `json:"first_last"`
		Sequential *bool `json:"sequential"`
	}
	if !webserver.Decode(w, r, &in, pieceOrderBody) {
		return
	}
	if in.FirstLast == nil && in.Sequential == nil {
		webserver.Fail(w, http.StatusBadRequest, pieceOrderBody)
		return
	}
	var out PieceOrder
	err := a.Manager().Control(r.Context(), id, func(e Engine, ext string) error {
		return asPieceOrderer(e, func(p PieceOrderer) error {
			var err error
			out, err = p.SetPieceOrder(r.Context(), ext, in.FirstLast, in.Sequential)
			return err
		})
	})
	if err != nil {
		clientControlError(w, err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, out)
}

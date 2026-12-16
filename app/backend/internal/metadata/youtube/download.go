package youtube

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

// Saving a trailer: the picture and the sound come as two files, each read
// in pieces (YouTube slows one long request down), then joined (join.go).

const (
	pieceSize    = 8 << 20
	pieceTimeout = 2 * time.Minute
	// MaxFile caps one downloaded file; a trailer is far smaller.
	MaxFile = 1 << 30
)

// Fetch writes the file at address to w, piece by piece. client follows the
// caller's redirect rules; size is the length YouTube named, 0 when unknown.
func Fetch(ctx context.Context, client *http.Client, address string, size int64, w io.Writer) error {
	if size > MaxFile {
		return errors.New("trailer file too large")
	}
	var got int64
	for {
		n, total, err := fetchPiece(ctx, client, address, got, w)
		if err != nil {
			return err
		}
		got += n
		if total > 0 {
			size = total
		}
		if got > MaxFile || size > MaxFile {
			return errors.New("trailer file too large")
		}
		switch {
		case size > 0 && got >= size:
			return nil
		case n == 0 || (size <= 0 && n < pieceSize):
			if size > 0 {
				return errors.New("trailer file ended early")
			}
			return nil
		}
	}
}

// fetchPiece reads one piece from offset and answers its length and the
// file's total length (0 when the answer does not say).
func fetchPiece(ctx context.Context, client *http.Client, address string, offset int64, w io.Writer) (int64, int64, error) {
	ctx, cancel := context.WithTimeout(ctx, pieceTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return 0, 0, errors.New("bad trailer address")
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", offset, offset+pieceSize-1))
	res, err := client.Do(req)
	if err != nil {
		// The error holds the signed address: it is not passed on.
		return 0, 0, errors.New("trailer download failed")
	}
	defer res.Body.Close()
	var total int64
	switch {
	case res.StatusCode == http.StatusPartialContent:
		var from, to int64
		if _, err := fmt.Sscanf(res.Header.Get("Content-Range"), "bytes %d-%d/%d", &from, &to, &total); err != nil || from != offset {
			return 0, 0, errors.New("trailer download answered another part")
		}
	case res.StatusCode == http.StatusOK && offset == 0:
		total = res.ContentLength
	default:
		return 0, 0, fmt.Errorf("trailer download answered %d", res.StatusCode)
	}
	limit := int64(pieceSize)
	if res.StatusCode == http.StatusOK {
		limit = MaxFile
	}
	n, err := io.Copy(w, io.LimitReader(res.Body, limit))
	if err != nil {
		if _, disk := errors.AsType[*os.PathError](err); disk {
			return 0, 0, err
		}
		return 0, 0, errors.New("trailer download broke off")
	}
	return n, total, nil
}

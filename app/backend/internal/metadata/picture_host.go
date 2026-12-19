package metadata

import (
	"bytes"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// pictureHost makes the server's answers name pictures on the address this
// install talks to. The server may write them with another of its
// addresses; the rest of the app only takes pictures under its own.
type pictureHost struct {
	next http.RoundTripper
	own  string // the install's picture store, "https://host/metadata/v1/img/"
}

// pictureLink is a picture store address on any host.
var pictureLink = regexp.MustCompile(`https://[A-Za-z0-9.-]+(?::[0-9]+)?/metadata/v1/img/`)

func (p pictureHost) RoundTrip(req *http.Request) (*http.Response, error) {
	next := p.next
	if next == nil {
		next = http.DefaultTransport
	}
	resp, err := next.RoundTrip(req)
	if err != nil || !strings.Contains(resp.Header.Get("Content-Type"), "json") {
		return resp, err
	}
	// Answers are small; one too big to hold is passed on as it came.
	const most = 32 << 20
	head, rerr := io.ReadAll(io.LimitReader(resp.Body, most+1))
	if rerr != nil || len(head) > most {
		resp.Body = struct {
			io.Reader
			io.Closer
		}{io.MultiReader(bytes.NewReader(head), resp.Body), resp.Body}
		if rerr != nil {
			_ = resp.Body.Close()
			return nil, rerr
		}
		return resp, nil
	}
	_ = resp.Body.Close()
	own := []byte(p.own)
	body := pictureLink.ReplaceAllFunc(head, func([]byte) []byte { return own })
	resp.Body = io.NopCloser(bytes.NewReader(body))
	resp.ContentLength = int64(len(body))
	resp.Header.Set("Content-Length", strconv.Itoa(len(body)))
	return resp, nil
}

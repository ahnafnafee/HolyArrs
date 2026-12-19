package mediaservers

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/doctor"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
)

// Keep the status separate from the doctor's advice so History can tell
// a reply from a connection failure without parsing the advice.
type serverReply struct {
	error
	status int
	code   string
}

func (e *serverReply) Unwrap() error { return e.error }

// doStream is do for an answer read as it arrives: read gets at most limit
// bytes of a good answer, plus one so it can tell a cut answer.
func (l *Linker) doStream(ctx context.Context, m domain.MediaServer, method, path string, body []byte, limit int64, read func(io.Reader) error) error {
	tok, err := l.token(ctx, m)
	if err != nil {
		return err
	}
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	done, err := l.wait(ctx, m)
	if err != nil {
		return err
	}
	defer done()
	op, err := outbound.Begin(ctx, outbound.Target{Kind: "media_server", Identity: []string{strconv.FormatInt(m.ID, 10), m.Kind, m.URL, tok}})
	if err != nil {
		if errors.Is(err, outbound.ErrSuppressed) {
			return noAnswer{err}
		}
		return err
	}
	outcome := outbound.Canceled
	defer func() { op.Finish(outcome) }()
	rctx, cancel := op.AttemptContext(ctx, 20*time.Second)
	defer cancel()
	form := false
	if m.Kind == "subsonic" {
		q := url.Values{"v": {"1.16.1"}, "c": {"HolyArrs"}, "f": {"json"}}
		if ctx.Value(noAuth{}) == nil {
			if m.PlainPassword && !plainSafe(m.URL) {
				outcome = outbound.TerminalFailure
				return ErrPlainHTTP
			}
			q = subsonicParams(tok, m.PlainPassword)
		}
		if ctx.Value(asForm{}) != nil {
			// The sign-in goes in the body, never the address.
			method, form, rd = http.MethodPost, true, strings.NewReader(q.Encode())
		} else {
			path += "?" + q.Encode()
		}
	}
	req, err := http.NewRequestWithContext(rctx, method, m.URL+path, rd)
	if err != nil {
		outcome = outbound.TerminalFailure
		return ErrURL
	}
	req.Header.Set("Accept", "application/json")
	if m.Kind == "plex" {
		req.Header.Set("X-Plex-Token", tok)
		req.Header.Set("X-Plex-Client-Identifier", "holyarrs")
		req.Header.Set("Accept", "application/xml")
	} else if m.Kind == "jellyfin" {
		req.Header.Set("Authorization", fmt.Sprintf(`MediaBrowser Client="HolyArrs", Device="HolyArrs", DeviceId="holyarrs", Version="1", Token=%q`, tok))
	} else if m.Kind == "silo" {
		// Silo's own API reads only a bearer key.
		req.Header.Set("Authorization", "Bearer "+tok)
	} else if m.Kind == "kodi" {
		user, pw, _ := strings.Cut(tok, "\n")
		req.SetBasicAuth(user, pw)
	} else if m.Kind != "subsonic" {
		req.Header.Set("X-MediaBrowser-Token", tok)
		req.Header.Set("X-Emby-Token", tok)
	}
	if form {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else if body != nil {
		ct := "application/json"
		if m.Kind == "plex" { // Plex's only bodies are pictures
			ct = http.DetectContentType(body)
		}
		req.Header.Set("Content-Type", ct)
	}
	resp, err := client(m).Do(req)
	if err != nil {
		outcome = outbound.HTTPOutcome(0, err, ctx)
		// The address may carry the sign-in (Subsonic): keep only the
		// cause, never the address.
		err = withoutAddress(err)
		cut := outcome == outbound.TransientFailure
		if errors.Is(err, outbound.ErrMetadataRefused) {
			return errors.New("the address is a cloud metadata address, which HolyArrs never connects to")
		}
		// The line never holds the address or the token.
		if c := doctor.At(doctor.Of(err), err.Error(), m.URL, dialer(m)); c != doctor.Unknown {
			return retryable(cut, doctor.Mark(c, nil))
		}
		return retryable(cut, errors.New("the server did not answer"))
	}
	// What is left is read so the connection can be used again.
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		_ = resp.Body.Close()
	}()
	if resp.StatusCode/100 != 2 {
		status := resp.StatusCode
		outcome = outbound.HTTPOutcome(status, nil, ctx)
		reply := &serverReply{error: fmt.Errorf("the server answered %d", status), status: status}
		if status >= 400 {
			eb, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
			if doctor.Other(resp.Header, eb, m.Kind, ownAlso[m.Kind]) != nil {
				reply.error = doctor.Mark(doctor.WrongApp, nil)
				return reply
			}
			if a := doctor.Answer(status, eb); a != nil {
				reply.error = a
			} else if m.Kind == "silo" && path == "/api/v2/scan" {
				reply.code = siloScanCode(eb)
			}
		}
		return retryable(outcome == outbound.TransientFailure, reply)
	}
	lr := &io.LimitedReader{R: resp.Body, N: limit + 1}
	if readErr := read(lr); readErr != nil || lr.N == 0 {
		if lr.N == 0 {
			// A cut answer would read as a short list.
			outcome = outbound.TerminalFailure
			return errors.New("the server's answer was too big to read")
		}
		outcome = outbound.HTTPOutcome(resp.StatusCode, readErr, ctx)
		return retryable(outcome == outbound.TransientFailure, errors.New("reading the server answer failed"))
	}
	outcome = outbound.HTTPOutcome(resp.StatusCode, nil, ctx)
	return nil
}

// retryable marks err as worth another try when again is set.
func retryable(again bool, err error) error {
	if again {
		return noAnswer{err}
	}
	return err
}

// withoutAddress drops the address (and so any sign-in in its query) from
// a request error, keeping only the cause.
func withoutAddress(err error) error {
	var ue *url.Error
	for errors.As(err, &ue) {
		err = ue.Err
	}
	return err
}

func (l *Linker) token(ctx context.Context, m domain.MediaServer) (string, error) {
	if m.TokenSecretID == nil || l.Vault == nil {
		return "", ErrNoKey
	}
	t, err := l.Vault.Get(ctx, *m.TokenSecretID)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", errors.New("the token could not be read")
	}
	return t, nil
}

// dialer connects under m's network rule: the local network only when
// allowed, and never link-local or cloud metadata.
func dialer(m domain.MediaServer) doctor.Dial {
	if m.AllowLocal {
		return outbound.PolicyDialer(outbound.NotMetadata).DialContext
	}
	return outbound.PolicyDialer(outbound.PublicOnly).DialContext
}

// maxAnswer is the most bytes of one media server answer read.
const maxAnswer = 4 << 20

// ownAlso is the app that may answer for a kind as well: Jellyfin grew out
// of Emby and still names it.
var ownAlso = map[string]string{"jellyfin": "emby", "emby": "jellyfin"}

// do sends one request with the server's token and returns the body. The
// error never holds the address or the token.
func (l *Linker) do(ctx context.Context, m domain.MediaServer, method, path string, body []byte) ([]byte, error) {
	for try := 0; ; try++ {
		var b []byte
		err := l.doStream(ctx, m, method, path, body, maxAnswer, func(r io.Reader) error {
			var err error
			b, err = io.ReadAll(r)
			return err
		})
		if err == nil {
			return b, nil
		}
		if !sleepToRetry(ctx, method, try, err) {
			return nil, err
		}
	}
}

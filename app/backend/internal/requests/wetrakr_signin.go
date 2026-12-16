package requests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
)

// WeTrakr sign-in with the owner's own WeTrakr app key, by WeTrakr's device
// flow: HolyArrs asks for a code, the person types it at
// wetrakr.com/activate, and HolyArrs asks WeTrakr until it is approved.
// Tokens are kept encrypted per person. The app's client secret is optional
// and sent only when saved.

// DefaultWetrakrAPI is WeTrakr's API.
const DefaultWetrakrAPI = "https://api.wetrakr.com"

// Where the owner's WeTrakr app is kept (vault settings).
const (
	wetrakrGroup      = "links"
	wetrakrIDName     = "wetrakr_client_id"
	wetrakrSecretName = "wetrakr_client_secret"
)

// The answers of a sign-in check.
const (
	WetrakrWaiting  = "waiting"
	WetrakrSignedIn = "signed_in"
	WetrakrDenied   = "denied"
	WetrakrExpired  = "expired"
)

// Errors of the WeTrakr sign-in; their words reach the person.
var (
	ErrWetrakrNoApp     = errors.New("the owner has not added a WeTrakr app key under Request rules")
	ErrWetrakrNoSignIn  = errors.New("start the WeTrakr sign-in first")
	ErrWetrakrSignedOut = errors.New("WeTrakr ended the sign-in; sign in with WeTrakr again")
)

// Wetrakr signs people in to WeTrakr and keeps their watchlists and their
// requests in step (wetrakr.go).
type Wetrakr struct {
	Asks  *Service
	Vault *secrets.Vault
	Base  string // DefaultWetrakrAPI when empty
	// Agent is the User-Agent; WeTrakr refuses HTTP libraries' own.
	Agent string
	HTTP  *http.Client
	Now   func() time.Time

	mu      sync.Mutex
	pending map[int64]*wetrakrDevice // device sign-ins waiting, per person
	locks   map[int64]*sync.Mutex    // one refresh per person at a time
	turns   map[int64]*sync.Mutex    // one read entry or write per person at a time
}

type wetrakrDevice struct {
	code     string
	until    time.Time
	interval time.Duration
	asked    time.Time
	by       database.Actor
}

// WetrakrCode is what the person types at WeTrakr to approve the sign-in.
type WetrakrCode struct {
	UserCode        string `json:"user_code"`
	VerificationURL string `json:"verification_url"`
	ExpiresIn       int    `json:"expires_in"`
	Interval        int    `json:"interval"`
}

func (w *Wetrakr) now() time.Time {
	if w.Now != nil {
		return w.Now().UTC()
	}
	return time.Now().UTC()
}

func (w *Wetrakr) setting(ctx context.Context, name string) string {
	if w == nil || w.Vault == nil {
		return ""
	}
	v, err := w.Vault.Setting(ctx, wetrakrGroup, name)
	if err != nil {
		log.Printf("wetrakr: reading a setting: %v", err)
		return ""
	}
	return v
}

// ClientID is the owner's WeTrakr app key; "" when none is saved.
func (w *Wetrakr) ClientID(ctx context.Context) string { return w.setting(ctx, wetrakrIDName) }

// HasSecret says whether a client secret is saved.
func (w *Wetrakr) HasSecret(ctx context.Context) bool {
	return w.setting(ctx, wetrakrSecretName) != ""
}

// SetApp saves the owner's app key and secret; nil leaves one as it is.
// Sign-ins made with another key stop working at WeTrakr and end at their
// next refresh.
func (w *Wetrakr) SetApp(ctx context.Context, id, secret *string, by database.Actor) error {
	for name, v := range map[string]*string{wetrakrIDName: id, wetrakrSecretName: secret} {
		if v == nil {
			continue
		}
		if err := w.Vault.SetSetting(ctx, wetrakrGroup, name, strings.TrimSpace(*v), by); err != nil {
			return err
		}
	}
	return nil
}

// lock guards the person's tokens.
func (w *Wetrakr) lock(userID int64) *sync.Mutex { return w.mutex(&w.locks, userID) }

// turn guards what is done with the person's lists; it is taken before lock.
func (w *Wetrakr) turn(userID int64) *sync.Mutex { return w.mutex(&w.turns, userID) }

func (w *Wetrakr) mutex(m *map[int64]*sync.Mutex, userID int64) *sync.Mutex {
	w.mu.Lock()
	defer w.mu.Unlock()
	if *m == nil {
		*m = map[int64]*sync.Mutex{}
	}
	if (*m)[userID] == nil {
		(*m)[userID] = &sync.Mutex{}
	}
	return (*m)[userID]
}

// Waiting says whether a sign-in code of the person is still good.
func (w *Wetrakr) Waiting(userID int64) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	d := w.pending[userID]
	return d != nil && w.now().Before(d.until)
}

// StartSignIn asks WeTrakr for a device code for the person.
func (w *Wetrakr) StartSignIn(ctx context.Context, userID int64, by database.Actor) (WetrakrCode, error) {
	id := w.ClientID(ctx)
	if id == "" {
		return WetrakrCode{}, ErrWetrakrNoApp
	}
	var out struct {
		DeviceCode string `json:"device_code"`
		WetrakrCode
	}
	res, err := w.call(ctx, http.MethodPost, "/oauth/device/code", "", map[string]any{"client_id": id}, &out)
	if err != nil {
		return WetrakrCode{}, err
	}
	switch {
	case res.status == http.StatusUnauthorized || res.status == http.StatusForbidden || res.status == http.StatusLocked:
		return WetrakrCode{}, errors.New("WeTrakr refused the app key; check it under Request rules")
	case res.status != http.StatusOK || out.DeviceCode == "" || out.UserCode == "":
		return WetrakrCode{}, fmt.Errorf("WeTrakr answered %d", res.status)
	}
	if out.Interval < 1 {
		out.Interval = 5
	}
	if out.ExpiresIn < 1 {
		out.ExpiresIn = 600
	}
	w.mu.Lock()
	if w.pending == nil {
		w.pending = map[int64]*wetrakrDevice{}
	}
	w.pending[userID] = &wetrakrDevice{code: out.DeviceCode, until: w.now().Add(time.Duration(out.ExpiresIn) * time.Second),
		interval: time.Duration(out.Interval) * time.Second, by: by}
	w.mu.Unlock()
	return out.WetrakrCode, nil
}

type wetrakrTokenAnswer struct {
	wetrakrTokens
	ExpiresIn int64  `json:"expires_in"`
	Error     string `json:"error"`
}

func (w *Wetrakr) expiry(seconds int64) string {
	if seconds <= 0 {
		seconds = 24 * 3600
	}
	return w.now().Add(time.Duration(seconds) * time.Second).Format(time.RFC3339)
}

// CheckSignIn asks WeTrakr once whether the person approved their code,
// no more often than WeTrakr's interval.
func (w *Wetrakr) CheckSignIn(ctx context.Context, userID int64) (string, error) {
	w.mu.Lock()
	d := w.pending[userID]
	now := w.now()
	switch {
	case d == nil:
		w.mu.Unlock()
		return "", ErrWetrakrNoSignIn
	case !now.Before(d.until):
		delete(w.pending, userID)
		w.mu.Unlock()
		return WetrakrExpired, nil
	case now.Sub(d.asked) < d.interval:
		w.mu.Unlock()
		return WetrakrWaiting, nil
	}
	d.asked = now
	w.mu.Unlock()
	id := w.ClientID(ctx)
	if id == "" {
		return "", ErrWetrakrNoApp
	}
	body := map[string]any{"code": d.code, "client_id": id}
	if s := w.setting(ctx, wetrakrSecretName); s != "" {
		body["client_secret"] = s
	}
	var tok wetrakrTokenAnswer
	res, err := w.call(ctx, http.MethodPost, "/oauth/device/token", "", body, &tok)
	if err != nil {
		return "", err
	}
	end := func(state string, err error) (string, error) {
		w.mu.Lock()
		if w.pending[userID] == d {
			delete(w.pending, userID)
		}
		w.mu.Unlock()
		return state, err
	}
	switch res.status {
	case http.StatusOK:
	case http.StatusBadRequest: // not approved yet, unless it says otherwise
		if res.code != "" && !strings.EqualFold(res.code, "authorization_pending") {
			return end("", fmt.Errorf("WeTrakr answered %d", res.status))
		}
		return WetrakrWaiting, nil
	case http.StatusTooManyRequests:
		w.mu.Lock()
		d.interval += time.Second
		w.mu.Unlock()
		return WetrakrWaiting, nil
	case http.StatusTeapot:
		return end(WetrakrDenied, nil)
	case http.StatusNotFound, http.StatusConflict, http.StatusGone:
		return end(WetrakrExpired, nil)
	case http.StatusUnauthorized, http.StatusForbidden:
		return end("", errors.New("WeTrakr refused the app key or client secret; check them under Request rules"))
	default:
		return "", fmt.Errorf("WeTrakr answered %d", res.status)
	}
	// The code is used up whatever happens next.
	_, _ = end("", nil)
	if tok.Access == "" || tok.Refresh == "" {
		return "", errors.New("WeTrakr sent a sign-in without tokens")
	}
	l := w.lock(userID)
	l.Lock()
	defer l.Unlock()
	if err := saveWetrakrTokens(ctx, w.Vault, userID, tok.wetrakrTokens, w.expiry(tok.ExpiresIn), d.by); err != nil {
		return "", err
	}
	var me struct {
		User struct {
			Username string `json:"username"`
		} `json:"user"`
	}
	if res, err := w.call(ctx, http.MethodGet, "/account/settings", tok.Access, nil, &me); err == nil && res.status == http.StatusOK {
		if err := wtExec(ctx, w.Vault.Store(), wtSetNameSQL, me.User.Username, userID); err != nil {
			log.Printf("wetrakr: keeping a username: %v", err)
		}
	}
	return WetrakrSignedIn, nil
}

func (w *Wetrakr) tokens(ctx context.Context, secret int64) (wetrakrTokens, error) {
	var t wetrakrTokens
	if secret <= 0 {
		return t, nil
	}
	raw, err := w.Vault.Get(ctx, secret)
	if errors.Is(err, secrets.ErrNotFound) {
		return t, nil
	}
	if err != nil {
		return t, err
	}
	_ = json.Unmarshal([]byte(raw), &t)
	return t, nil
}

// access returns a good access token of the person, refreshing it when it
// ends within the hour; "" when they are not signed in. A refused refresh
// ends their sign-in.
func (w *Wetrakr) access(ctx context.Context, userID int64) (string, error) {
	l := w.lock(userID)
	l.Lock()
	defer l.Unlock()
	p, err := readWetrakrPerson(ctx, w.Vault.Store().Read(), userID)
	if err != nil {
		return "", err
	}
	tok, err := w.tokens(ctx, p.secret)
	if err != nil || tok.Access == "" {
		return "", err
	}
	if exp, err := time.Parse(time.RFC3339, p.expires); err == nil && w.now().Add(time.Hour).Before(exp) {
		return tok.Access, nil
	}
	return w.refresh(ctx, userID, tok)
}

// refresh trades the refresh token for a new pair; the caller holds the
// person's lock.
func (w *Wetrakr) refresh(ctx context.Context, userID int64, tok wetrakrTokens) (string, error) {
	var out wetrakrTokenAnswer
	res, err := w.call(ctx, http.MethodPost, "/oauth/token/refresh", "", map[string]any{"refresh_token": tok.Refresh}, &out)
	switch {
	case err != nil:
		return "", err
	case res.status == http.StatusUnauthorized || res.status == http.StatusBadRequest && res.code == "invalid_grant":
		if err := endWetrakrSignIn(ctx, w.Vault.Store(), userID, ErrWetrakrSignedOut.Error()); err != nil {
			return "", err
		}
		return "", ErrWetrakrSignedOut
	case res.status != http.StatusOK || out.Access == "":
		return "", fmt.Errorf("WeTrakr answered %d", res.status)
	}
	if out.Refresh == "" {
		out.Refresh = tok.Refresh
	}
	if err := saveWetrakrTokens(ctx, w.Vault, userID, out.wetrakrTokens, w.expiry(out.ExpiresIn), database.System); err != nil {
		return "", err
	}
	return out.Access, nil
}

// SignOut asks WeTrakr to revoke the person's sign-in and forgets it here.
func (w *Wetrakr) SignOut(ctx context.Context, userID int64) error {
	l := w.lock(userID)
	l.Lock()
	defer l.Unlock()
	w.mu.Lock()
	delete(w.pending, userID)
	w.mu.Unlock()
	p, err := readWetrakrPerson(ctx, w.Vault.Store().Read(), userID)
	if err != nil {
		return err
	}
	if tok, err := w.tokens(ctx, p.secret); err == nil && tok.Access != "" {
		if _, err := w.call(ctx, http.MethodPost, "/oauth/logout", tok.Access, map[string]any{"refresh_token": tok.Refresh}, nil); err != nil {
			log.Printf("wetrakr: sign-out: %v", err) // the tokens go here all the same
		}
	}
	return endWetrakrSignIn(ctx, w.Vault.Store(), userID, "")
}

// wetrakrAnswer is what came back from one call.
type wetrakrAnswer struct {
	status int
	code   string // WeTrakr's "error" on a refusal
	header http.Header
}

// call sends one request and decodes a 200 answer into into; err is only
// for no answer or one that cannot be read.
func (w *Wetrakr) call(ctx context.Context, method, path, token string, body, into any) (wetrakrAnswer, error) {
	var res wetrakrAnswer
	base := strings.TrimRight(w.Base, "/")
	if base == "" {
		base = DefaultWetrakrAPI
	}
	name, _, _ := strings.Cut(path, "?")
	op, err := outbound.Begin(ctx, outbound.Target{Kind: "wetrakr", Identity: []string{base, name}})
	if err != nil {
		return res, err
	}
	outcome := outbound.Canceled
	defer func() { op.Finish(outcome) }()
	actx, cancel := op.AttemptContext(ctx, 20*time.Second)
	defer cancel()
	var send io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return res, err
		}
		send = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(actx, method, base+path, send)
	if err != nil {
		outcome = outbound.TerminalFailure
		return res, err
	}
	agent := w.Agent
	if agent == "" {
		agent = "HolyArrs (+https://holyarrs.com)"
	}
	req.Header.Set("User-Agent", agent)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("wetrakr-api-version", "1")
	req.Header.Set("wetrakr-api-key", w.ClientID(ctx))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	cl := w.HTTP
	if cl == nil {
		cl = &http.Client{Timeout: 20 * time.Second}
	}
	resp, err := cl.Do(req)
	if err != nil {
		outcome = outbound.HTTPOutcome(0, err, ctx)
		return res, errors.New("WeTrakr did not answer")
	}
	defer resp.Body.Close()
	res.status, res.header = resp.StatusCode, resp.Header
	outcome = outbound.Success // a refusal is an answer, not an outage
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		outcome = outbound.TransientFailure
	}
	limited := io.LimitReader(resp.Body, 8<<20)
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		if into != nil {
			if err := json.NewDecoder(limited).Decode(into); err != nil {
				return res, errors.New("WeTrakr sent an answer that could not be read")
			}
		}
	default:
		var e struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(limited).Decode(&e)
		res.code = e.Error
	}
	return res, nil
}

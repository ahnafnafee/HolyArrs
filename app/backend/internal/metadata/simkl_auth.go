package metadata

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
)

// Simkl sign-in for each person, with the owner's own Simkl app:
// HolyArrs asks Simkl for a code, the person types it at Simkl, and
// HolyArrs asks Simkl until it is approved. A Simkl app has a client id
// only. Simkl never says no to a code, so a wait ends after 15 minutes.
// The tokens are kept encrypted for the person alone.
const (
	SimklKeyGroup = "links"
	SimklKeyName  = "simkl_client_id"
)

// simklWait is how long a device code is waited on: Simkl never says it
// was turned down.
const simklWait = 15 * time.Minute

// Errors of the Simkl sign-in.
var (
	ErrSimklNoApp     = errors.New("add your Simkl app's client id first")
	ErrSimklNoSignIn  = errors.New("start the Simkl sign-in first")
	ErrSimklSignedOut = errors.New("Simkl ended the sign-in; sign in with Simkl again under My account")
)

// SimklAuth keeps each person's Simkl sign-in. One refresh runs at a time
// per person.
type SimklAuth struct {
	Secrets *secrets.Vault
	Base    string // default https://api.simkl.com
	HTTP    *http.Client
	Now     func() time.Time
	// Sleep waits out a 429 (tests make it instant).
	Sleep func(context.Context, time.Duration) error

	mu      sync.Mutex
	pending map[int64]*simklDevice
	locks   map[int64]*sync.Mutex
}

type simklDevice struct {
	code     string
	until    time.Time
	interval time.Duration
	asked    time.Time
	by       database.Actor
}

// SimklDeviceCode is what the person types at Simkl.
type SimklDeviceCode struct {
	UserCode        string `json:"user_code"`
	VerificationURL string `json:"verification_url"`
	ExpiresIn       int    `json:"expires_in"`
	Interval        int    `json:"interval"`
}

// SimklStatus is one person's Simkl sign-in as My account shows it. It
// never holds a secret.
type SimklStatus struct {
	ClientID bool   `json:"client_id"`
	SignedIn bool   `json:"signed_in"`
	Waiting  bool   `json:"waiting"`
	Problem  string `json:"problem,omitempty"`
	On       bool   `json:"on"`
}

func (a *SimklAuth) now() time.Time {
	if a.Now != nil {
		return a.Now().UTC()
	}
	return time.Now().UTC()
}

func (a *SimklAuth) base() string {
	if b := strings.TrimRight(a.Base, "/"); b != "" {
		return b
	}
	return "https://api.simkl.com"
}

// ClientID is the owner's Simkl app client id; "" when none is saved.
func (a *SimklAuth) ClientID(ctx context.Context) string {
	if a == nil || a.Secrets == nil {
		return ""
	}
	v, err := a.Secrets.Setting(ctx, SimklKeyGroup, SimklKeyName)
	if err != nil {
		log.Printf("simkl: reading the client id: %v", err)
	}
	return v
}

func (a *SimklAuth) person(ctx context.Context, person int64) simklPerson {
	p, err := readSimklPerson(ctx, a.Secrets, person)
	if err != nil {
		log.Printf("simkl: reading a sign-in: %v", err)
	}
	return p
}

func (a *SimklAuth) lock(person int64) *sync.Mutex {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.locks == nil {
		a.locks = map[int64]*sync.Mutex{}
	}
	if a.locks[person] == nil {
		a.locks[person] = &sync.Mutex{}
	}
	return a.locks[person]
}

// Status says whether the app is set up and whether person is signed in.
func (a *SimklAuth) Status(ctx context.Context, person int64) SimklStatus {
	st := SimklStatus{ClientID: a.ClientID(ctx) != ""}
	if a == nil || a.Secrets == nil || person == 0 {
		return st
	}
	p := a.person(ctx, person)
	st.SignedIn, st.Problem, st.On = p.access != "" || p.refresh != "", p.problem, p.on
	a.mu.Lock()
	d := a.pending[person]
	st.Waiting = d != nil && a.now().Before(d.until)
	a.mu.Unlock()
	return st
}

// SignedIn says whether person has a Simkl sign-in here.
func (a *SimklAuth) SignedIn(ctx context.Context, person int64) bool {
	if a == nil || a.Secrets == nil || person == 0 {
		return false
	}
	p := a.person(ctx, person)
	return p.access != "" || p.refresh != ""
}

// Readers lists the people whose Simkl watched marks are read: signed in,
// with "Bring in what I watch elsewhere" on.
func (a *SimklAuth) Readers(ctx context.Context) ([]int64, error) {
	if a == nil || a.Secrets == nil {
		return nil, nil
	}
	return simklReaders(ctx, a.Secrets.Store().Read())
}

// SetOn saves person's "Bring in what I watch elsewhere" switch for Simkl.
func (a *SimklAuth) SetOn(ctx context.Context, person int64, on bool) error {
	return setSimklOn(ctx, a.Secrets.Store(), person, on)
}

// StartSignIn asks Simkl for a device code for person.
func (a *SimklAuth) StartSignIn(ctx context.Context, person int64, by database.Actor) (SimklDeviceCode, error) {
	id := a.ClientID(ctx)
	if id == "" {
		return SimklDeviceCode{}, ErrSimklNoApp
	}
	var out struct {
		DeviceCode      string `json:"device_code"`
		UserCode        string `json:"user_code"`
		VerificationURI string `json:"verification_uri"`
		VerificationURL string `json:"verification_url"`
		ExpiresIn       int    `json:"expires_in"`
		Interval        int    `json:"interval"`
	}
	status, err := a.post(ctx, "/oauth2/device", map[string]string{"client_id": id}, &out)
	if err != nil {
		return SimklDeviceCode{}, err
	}
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return SimklDeviceCode{}, errors.New("Simkl refused the client id; check it in Settings")
	case status != http.StatusOK || out.DeviceCode == "" || out.UserCode == "":
		return SimklDeviceCode{}, fmt.Errorf("Simkl answered %d", status)
	}
	if out.Interval < 1 {
		out.Interval = 5
	}
	wait := time.Duration(out.ExpiresIn) * time.Second
	if wait <= 0 || wait > simklWait {
		wait = simklWait
	}
	code := SimklDeviceCode{UserCode: out.UserCode, VerificationURL: out.VerificationURI, ExpiresIn: int(wait / time.Second), Interval: out.Interval}
	if code.VerificationURL == "" {
		code.VerificationURL = out.VerificationURL
	}
	a.mu.Lock()
	if a.pending == nil {
		a.pending = map[int64]*simklDevice{}
	}
	a.pending[person] = &simklDevice{code: out.DeviceCode, until: a.now().Add(wait), interval: time.Duration(out.Interval) * time.Second, by: by}
	a.mu.Unlock()
	return code, nil
}

// CheckSignIn asks Simkl once whether person approved their code: waiting,
// signed_in or expired (Simkl has no "turned down").
func (a *SimklAuth) CheckSignIn(ctx context.Context, person int64) (string, error) {
	a.mu.Lock()
	d := a.pending[person]
	now := a.now()
	switch {
	case d == nil:
		a.mu.Unlock()
		return "", ErrSimklNoSignIn
	case !now.Before(d.until):
		delete(a.pending, person)
		a.mu.Unlock()
		return TraktExpired, nil
	case now.Sub(d.asked) < d.interval:
		a.mu.Unlock()
		return TraktWaiting, nil
	}
	d.asked = now
	a.mu.Unlock()
	id := a.ClientID(ctx)
	if id == "" {
		return "", ErrSimklNoApp
	}
	var tok simklTokens
	status, err := a.post(ctx, "/oauth2/token", map[string]string{"grant_type": "urn:ietf:params:oauth:grant-type:device_code",
		"device_code": d.code, "client_id": id}, &tok)
	if err != nil {
		return "", err
	}
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return "", ErrSimklRefusedApp
	case status >= 500:
		log.Printf("simkl: sign-in check: HTTP %d", status)
		return "", ErrSimklDown
	}
	if status != http.StatusOK {
		if tok.Error == "slow_down" {
			a.mu.Lock()
			d.interval += 5 * time.Second
			a.mu.Unlock()
		}
		if tok.Error == "expired_token" {
			a.mu.Lock()
			delete(a.pending, person)
			a.mu.Unlock()
			return TraktExpired, nil
		}
		return TraktWaiting, nil // not approved yet: Simkl never says no
	}
	a.mu.Lock()
	if a.pending[person] == d {
		delete(a.pending, person)
	}
	a.mu.Unlock()
	if tok.AccessToken == "" {
		return "", errors.New("Simkl sent a sign-in without a token")
	}
	if err := saveSimklTokens(ctx, a.Secrets, person, tok.pair(), a.expiry(tok), d.by); err != nil {
		return "", err
	}
	return TraktSignedIn, nil
}

// ErrSimklRefusedApp: Simkl turned down the owner's client id.
var ErrSimklRefusedApp = errors.New("Simkl turned down the Simkl app's client id; check it under Settings › Lists & Tracking")

// ErrSimklDown: Simkl did not answer the sign-in check properly.
var ErrSimklDown = errors.New("Simkl is not answering right now; try again in a moment")

// simklTokens is Simkl's token answer, or its error.
type simklTokens struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	Error        string `json:"error"`
}

func (t simklTokens) pair() traktPair {
	return traktPair{Access: t.AccessToken, Refresh: t.RefreshToken}
}

// expiry is when tok ends; Simkl's access tokens last 7 days.
func (a *SimklAuth) expiry(tok simklTokens) string {
	exp := tok.ExpiresIn
	if exp <= 0 {
		exp = 7 * 24 * 3600
	}
	return a.now().Add(time.Duration(exp) * time.Second).Format(time.RFC3339)
}

// SignOut ends person's sign-in here.
func (a *SimklAuth) SignOut(ctx context.Context, person int64) error {
	l := a.lock(person)
	l.Lock()
	defer l.Unlock()
	a.mu.Lock()
	delete(a.pending, person)
	a.mu.Unlock()
	return endSimklPerson(ctx, a.Secrets, person, "")
}

// Access returns the client id and a fresh access token of person,
// refreshing it first when it ends within a day. The token is "" when they
// are not signed in. A refresh Simkl refuses ends only their sign-in.
func (a *SimklAuth) Access(ctx context.Context, person int64) (string, string, error) {
	id := a.ClientID(ctx)
	if a == nil || a.Secrets == nil || person == 0 {
		return id, "", nil
	}
	l := a.lock(person)
	l.Lock()
	defer l.Unlock()
	p := a.person(ctx, person)
	if p.access == "" && p.refresh == "" {
		return id, "", nil
	}
	exp, err := time.Parse(time.RFC3339, p.expires)
	if p.access != "" && (err != nil || a.now().Add(24*time.Hour).Before(exp) || p.refresh == "" || id == "") {
		return id, p.access, nil
	}
	var tok simklTokens
	status, err := a.post(ctx, "/oauth2/token", map[string]string{"grant_type": "refresh_token", "refresh_token": p.refresh, "client_id": id}, &tok)
	switch {
	case err != nil:
		return id, "", err
	case status == http.StatusBadRequest || status == http.StatusUnauthorized || status == http.StatusForbidden:
		if err := endSimklPerson(ctx, a.Secrets, person, ErrSimklSignedOut.Error()); err != nil {
			return id, "", err
		}
		return id, "", ErrSimklSignedOut
	case status != http.StatusOK || tok.AccessToken == "":
		return id, "", fmt.Errorf("Simkl answered %d", status)
	}
	if tok.RefreshToken == "" {
		tok.RefreshToken = p.refresh
	}
	if err := saveSimklTokens(ctx, a.Secrets, person, tok.pair(), a.expiry(tok), database.System); err != nil {
		return id, "", err
	}
	return id, tok.AccessToken, nil
}

// Refused ends person's sign-in when Simkl refused token.
func (a *SimklAuth) Refused(ctx context.Context, person int64, token string) {
	if a == nil || token == "" || person == 0 {
		return
	}
	l := a.lock(person)
	l.Lock()
	defer l.Unlock()
	if a.person(ctx, person).access != token {
		return
	}
	if err := endSimklPerson(ctx, a.Secrets, person, ErrSimklSignedOut.Error()); err != nil {
		log.Printf("simkl: ending a refused sign-in: %v", err)
	}
}

// Read GETs path from Simkl as person. A 429 is waited out once, as long
// as Simkl's Retry-After says (at most a minute). Not signed in, or a
// token Simkl refuses (their sign-in then ends), is ErrSimklSignedOut.
func (a *SimklAuth) Read(ctx context.Context, person int64, path string, into any) error {
	id, token, err := a.Access(ctx, person)
	if err != nil {
		return err
	}
	if token == "" {
		return ErrSimklSignedOut
	}
	for try := 0; ; try++ {
		status, wait, err := a.get(ctx, id, token, path, into)
		switch {
		case err != nil:
			return err
		case status == http.StatusTooManyRequests && try == 0:
			if err := a.sleep(ctx, wait); err != nil {
				return err
			}
			continue
		case status == http.StatusUnauthorized:
			a.Refused(ctx, person, token)
			return ErrSimklSignedOut
		case status == http.StatusNotFound:
			return ErrNotFound
		case status != http.StatusOK:
			return fmt.Errorf("Simkl answered %d", status)
		}
		return nil
	}
}

func (a *SimklAuth) sleep(ctx context.Context, d time.Duration) error {
	if a.Sleep != nil {
		return a.Sleep(ctx, d)
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// Activities reads person's Simkl activities: when each kind of their
// lists last changed. Simkl wants this read before any list.
func (a *SimklAuth) Activities(ctx context.Context, person int64) (SimklActivities, error) {
	var raw map[string]json.RawMessage
	if err := a.Read(ctx, person, "/sync/activities", &raw); err != nil {
		return nil, err
	}
	out := SimklActivities{}
	for kind, v := range raw {
		var m map[string]any
		if json.Unmarshal(v, &m) != nil {
			var s string
			if json.Unmarshal(v, &s) == nil {
				out[kind] = map[string]string{"all": s}
			}
			continue
		}
		out[kind] = map[string]string{}
		for k, x := range m {
			if s, ok := x.(string); ok {
				out[kind][k] = s
			}
		}
	}
	return out, nil
}

// SimklActivities is Simkl's activities: per kind (movies, tv_shows,
// anime), when each status last changed, and "all".
type SimklActivities map[string]map[string]string

// Stamp is when kind's status (or the whole kind, for "") last changed.
func (s SimklActivities) Stamp(kind, status string) string {
	k := map[string]string{"movies": "movies", "shows": "tv_shows", "anime": "anime"}[kind]
	if k == "" {
		k = kind
	}
	m := s[k]
	if status != "" && m[status] != "" {
		return m[status]
	}
	if m["all"] != "" {
		return m["all"]
	}
	return s["all"]["all"]
}

// Seen is the stamp kept for key the last time person's Simkl data under it
// was read whole; Mark keeps a new one.
func (a *SimklAuth) Seen(ctx context.Context, person int64, key string) string {
	return a.person(ctx, person).seen[key]
}

// Mark keeps the text of each key in seen, all at once; nil drops the key.
func (a *SimklAuth) Mark(ctx context.Context, person int64, seen map[string]any) error {
	return markSimklSeen(ctx, a.Secrets.Store(), person, seen)
}

func (a *SimklAuth) client() *http.Client {
	if a.HTTP != nil {
		return a.HTTP
	}
	return &http.Client{Timeout: 30 * time.Second}
}

func (a *SimklAuth) get(ctx context.Context, id, token, path string, into any) (int, time.Duration, error) {
	op, err := outbound.Begin(ctx, outbound.Target{Kind: "simkl", Identity: []string{a.base(), path}})
	if err != nil {
		return 0, 0, err
	}
	outcome := outbound.Canceled
	defer func() { op.Finish(outcome) }()
	actx, cancel := op.AttemptContext(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(actx, http.MethodGet, a.base()+path, nil)
	if err != nil {
		outcome = outbound.TerminalFailure
		return 0, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("simkl-api-key", id)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := a.client().Do(req)
	if err != nil {
		outcome = outbound.HTTPOutcome(0, err, ctx)
		return 0, 0, errors.New("Simkl did not answer")
	}
	defer resp.Body.Close()
	outcome = outbound.HTTPOutcome(resp.StatusCode, nil, ctx)
	if resp.StatusCode == http.StatusTooManyRequests {
		wait := 10 * time.Second
		if n, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && n >= 0 {
			wait = time.Duration(min(n, 60)) * time.Second
		}
		return resp.StatusCode, wait, nil
	}
	if resp.StatusCode == http.StatusOK && into != nil {
		if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(into); err != nil {
			outcome = outbound.TerminalFailure
			return 0, 0, errors.New("Simkl sent an answer that could not be read")
		}
	}
	return resp.StatusCode, 0, nil
}

// post sends one JSON body to Simkl and decodes the answer into into (a
// 400's error too). It returns Simkl's status; err is only for no answer.
func (a *SimklAuth) post(ctx context.Context, path string, body map[string]string, into any) (int, error) {
	op, err := outbound.Begin(ctx, outbound.Target{Kind: "simkl_auth", Identity: []string{a.base(), path}})
	if err != nil {
		return 0, err
	}
	outcome := outbound.Canceled
	defer func() { op.Finish(outcome) }()
	actx, cancel := op.AttemptContext(ctx, 15*time.Second)
	defer cancel()
	raw, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(actx, http.MethodPost, a.base()+path, bytes.NewReader(raw))
	if err != nil {
		outcome = outbound.TerminalFailure
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	if id := body["client_id"]; id != "" {
		req.Header.Set("simkl-api-key", id)
	}
	resp, err := a.client().Do(req)
	if err != nil {
		outcome = outbound.HTTPOutcome(0, err, ctx)
		return 0, errors.New("Simkl did not answer")
	}
	defer resp.Body.Close()
	outcome = outbound.Success
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		outcome = outbound.TransientFailure
	}
	if into != nil && (resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusBadRequest) {
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(into)
	}
	return resp.StatusCode, nil
}

// SimklQuery adds date_from to a list read when since is set.
func SimklQuery(path, since string) string {
	if since == "" {
		return path
	}
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	return path + sep + "date_from=" + url.QueryEscape(since)
}

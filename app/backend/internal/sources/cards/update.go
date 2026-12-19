package cards

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"
)

// The card list can also come from the indexers site, signed, so a fixed or
// new card reaches installs without a new release. The built-in list stays
// the floor: a downloaded list is used only when it is newer than it, and a
// site the list names but cannot use here keeps its built-in one.

const (
	// DefaultListURL serves the signed card list.
	DefaultListURL = "https://api.holyarrs.com/addons/indexers/indexers.json"
	// CheckEvery is how often the list is fetched again.
	CheckEvery  = 24 * time.Hour
	maxListSize = 4 << 20
	savedName   = "indexers.json"
)

// pinnedKeys are the ed25519 public keys (base64) a downloaded card list must
// be signed with. The private key is the INDEXER_SIGNING_KEY secret of the
// HolyArrs-Indexers repo; with no keys here no list is accepted.
var pinnedKeys = []string{
	"7cnIhtBbgmQ+VR1UFoP9k1dmFyrN28d9ckPuVBCz4CQ=", // main
}

// signed is the hosted file: the card list's bytes and their signature.
type signed struct {
	Payload   []byte `json:"payload"`
	Signature []byte `json:"signature"`
}

var current atomic.Pointer[map[string]*Card]

// Current gives the cards in use: the newest verified downloaded list over
// the built-in one.
func Current() map[string]*Card {
	if m := current.Load(); m != nil {
		return *m
	}
	return Builtin()
}

// Updater fetches the signed card list and swaps it in when it checks out.
type Updater struct {
	URL  string
	Dir  string // where the last good list is kept
	HTTP *http.Client
	Keys []ed25519.PublicKey // nil means the pinned keys
	// On, when set, says whether Run may fetch ("Add-on updates"); off,
	// the saved list stays in use and nothing is fetched.
	On func() bool
}

// firstCheckAfter is how long after start Run first fetches.
var firstCheckAfter = time.Minute

// Run loads the saved list, then checks the site now and every CheckEvery
// until ctx ends. Failures only log; the cards in use stay.
func (u *Updater) Run(ctx context.Context) {
	if len(u.keys()) == 0 {
		return
	}
	if raw, err := os.ReadFile(filepath.Join(u.Dir, savedName)); err == nil {
		if err := u.apply(raw); err != nil {
			log.Printf("site cards: saved list: %v", err)
		}
	}
	t := time.NewTimer(firstCheckAfter)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if u.On != nil && !u.On() {
			t.Reset(CheckEvery)
			continue
		}
		if err := u.Check(ctx); err != nil {
			log.Printf("site cards: %v", err)
		}
		t.Reset(CheckEvery)
	}
}

// Check fetches the list once, and uses and saves it when it is good and
// newer than the cards in use.
func (u *Updater) Check(ctx context.Context) error {
	raw, err := u.fetch(ctx)
	if err != nil {
		return err
	}
	if err := u.apply(raw); errors.Is(err, errNotNewer) {
		return nil
	} else if err != nil {
		return err
	}
	if err := os.MkdirAll(u.Dir, 0o750); err != nil {
		return err
	}
	tmp := filepath.Join(u.Dir, savedName+".new")
	if err := os.WriteFile(tmp, raw, 0o640); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(u.Dir, savedName))
}

// errNotNewer marks a good list that brings nothing new.
var errNotNewer = errors.New("the list is not newer than the one in use")

func (u *Updater) apply(raw []byte) error {
	payload, err := verify(raw, u.keys())
	if err != nil {
		return err
	}
	if counterOf(payload) <= inUse() {
		return errNotNewer
	}
	sum := sha256.Sum256(payload)
	got, err := open(payload, hex.EncodeToString(sum[:]))
	if err != nil {
		return err
	}
	if len(got) == 0 {
		return errors.New("the list has no cards this version can use")
	}
	// A site the list names but whose card is unusable here keeps its
	// built-in card; a site the list leaves out is turned off.
	builtin := Builtin()
	for _, id := range listedIDs(payload) {
		if got[id] == nil && builtin[id] != nil {
			got[id] = builtin[id]
		}
	}
	current.Store(&got)
	currentCounter.Store(counterOf(payload))
	return nil
}

// listedIDs is every site id the list names, usable here or not.
func listedIDs(list []byte) []string {
	var x struct {
		Cards []struct {
			ID string `json:"id"`
		} `json:"cards"`
	}
	_ = json.Unmarshal(list, &x)
	ids := make([]string, 0, len(x.Cards))
	for _, c := range x.Cards {
		ids = append(ids, c.ID)
	}
	return ids
}

var currentCounter atomic.Uint64

// inUse is the counter of the list in use; the built-in one when none was
// downloaded.
func inUse() uint64 {
	if c := currentCounter.Load(); c > 0 {
		return c
	}
	return counterOf(bundle)
}

func counterOf(list []byte) uint64 {
	var x struct {
		Counter uint64 `json:"counter"`
	}
	_ = json.Unmarshal(list, &x)
	return x.Counter
}

func verify(raw []byte, keys []ed25519.PublicKey) ([]byte, error) {
	var s signed
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil || len(s.Payload) == 0 || len(s.Signature) != ed25519.SignatureSize {
		return nil, errors.New("the signed list is malformed")
	}
	for _, k := range keys {
		if ed25519.Verify(k, s.Payload, s.Signature) {
			return s.Payload, nil
		}
	}
	return nil, errors.New("the list's signature does not match")
}

func (u *Updater) keys() []ed25519.PublicKey {
	if u.Keys != nil {
		return u.Keys
	}
	var out []ed25519.PublicKey
	for _, k := range pinnedKeys {
		b, err := base64.StdEncoding.DecodeString(k)
		if err == nil && len(b) == ed25519.PublicKeySize {
			out = append(out, b)
		}
	}
	return out
}

// fetch GETs the list over https, refusing redirects that leave its host.
func (u *Updater) fetch(ctx context.Context) ([]byte, error) {
	addr, err := url.Parse(u.URL)
	if err != nil || addr.Scheme != "https" || addr.Host == "" {
		return nil, fmt.Errorf("list address %q is not https", u.URL)
	}
	c := http.Client{Timeout: time.Minute}
	if u.HTTP != nil {
		c = *u.HTTP
	}
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || req.URL.Host != addr.Host || len(via) >= 5 {
			return fmt.Errorf("redirect to %s refused", req.URL.Redacted())
		}
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.URL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the list answered %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxListSize+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxListSize {
		return nil, errors.New("the list is too large")
	}
	return raw, nil
}

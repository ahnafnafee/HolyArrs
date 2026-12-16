package cards

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
)

// cards.json and its sum are copied from dist/ of the HolyArrs-Indexers
// repo, which writes them; change a card there, not here.
var (
	//go:embed cards.json
	bundle []byte
	//go:embed cards.json.sha256
	bundleSum string
)

// Builtin gives the cards that ship with HolyArrs, by id. A damaged list
// gives none, and a card this version cannot use is left out.
var Builtin = sync.OnceValue(func() map[string]*Card {
	got, err := open(bundle, bundleSum)
	if err != nil {
		log.Printf("site cards: %v", err)
	}
	return got
})

// open checks the list against its SHA-256 and loads each card it can.
// A card of a newer format is skipped, so one list serves older installs.
func open(raw []byte, sum string) (map[string]*Card, error) {
	want, _, _ := strings.Cut(strings.TrimSpace(sum), " ")
	got := sha256.Sum256(raw)
	if hex.EncodeToString(got[:]) != want {
		return nil, errors.New("the list does not match its SHA-256")
	}
	var x struct {
		Cards []json.RawMessage `json:"cards"`
	}
	if err := json.Unmarshal(raw, &x); err != nil {
		return nil, fmt.Errorf("the list: %w", err)
	}
	out := map[string]*Card{}
	for _, one := range x.Cards {
		var head struct {
			ID     string `json:"id"`
			Format int    `json:"format"`
		}
		if json.Unmarshal(one, &head) == nil && head.Format > Version {
			continue
		}
		c, err := Parse(one)
		if err != nil {
			log.Printf("site cards: %s: %v", head.ID, err)
			continue
		}
		out[c.ID] = c
	}
	return out, nil
}

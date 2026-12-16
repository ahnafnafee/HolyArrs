package cards

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

// Every card in the list that ships loads.
func TestBuiltinCards(t *testing.T) {
	got := Builtin()
	for _, id := range []string{"knaben", "torrentscsv", "subsplease", "nyaa", "yts", "acgrip", "eztv", "internetarchive", "mikan"} {
		if got[id] == nil {
			t.Errorf("no card for %s", id)
		}
	}
}

func TestListChecks(t *testing.T) {
	raw := []byte(`{"format":1,"cards":[{"format":99,"id":"newer","later":true},{"format":1,"id":"broken"},` + good + `]}`)
	sum := sha256.Sum256(raw)
	got, err := open(raw, hex.EncodeToString(sum[:])+"  cards.json\n")
	if err != nil || len(got) != 1 || got["demo"] == nil {
		t.Fatalf("got %v, %v", got, err)
	}
	if got, err := open(raw, "00  cards.json"); err == nil || got != nil {
		t.Fatal("a list that does not match its sum was read")
	}
}

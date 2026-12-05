package outbound

import (
	"errors"
	"strings"
	"testing"
)

func TestOriginASCIIOnly(t *testing.T) {
	if Origin("HTTP://QBit:8080/x") != "http://qbit:8080" {
		t.Fatal(Origin("HTTP://QBit:8080/x"))
	}
	// İ folds to i under a Unicode lower-case, but the client dials xn--qbit-swc.
	if Origin("http://qbİt:8080") == Origin("http://qbit:8080") {
		t.Fatal("a non-ASCII host matched an ASCII one")
	}
	if Origin("http://Kodi") == Origin("http://kodi") {
		t.Fatal("Kelvin sign matched k")
	}
	if !ASCIIHost("qbit:8080") || ASCIIHost("qbİt:8080") {
		t.Fatal("ASCIIHost")
	}
}

func TestHostErr(t *testing.T) {
	base := errors.New("bad address")
	if HostErr("qbit:8080", base) != nil {
		t.Fatal("plain host refused")
	}
	err := HostErr("qbİt:8080", base)
	if !errors.Is(err, base) || !strings.Contains(err.Error(), "xn--") {
		t.Fatalf("got %v", err)
	}
}

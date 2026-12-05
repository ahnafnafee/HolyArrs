package translate

import (
	"strings"
	"testing"
)

func TestCheckAddressNonASCIIHost(t *testing.T) {
	if err := CheckAddress("http://deeplİ:8080"); err == nil || !strings.Contains(err.Error(), "xn--") {
		t.Fatalf("got %v", err)
	}
	if CheckAddress("http://deepl:8080") != nil {
		t.Fatal("plain address refused")
	}
}

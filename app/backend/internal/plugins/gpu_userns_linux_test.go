//go:build linux

package plugins

import "testing"

func TestUIDMapMapsRoot(t *testing.T) {
	for _, c := range []struct {
		name, m string
		want    bool
	}{
		{"host root", "         0          0 4294967295\n", false},
		{"rootless", "         0       1000          1\n         1     100000      65536\n", true},
		{"rootless wide", "         0       1000      65536\n", true},
		{"root not mapped", "         1     100000      65536\n", false},
		{"root mapped to host root in a namespace", "         0          0          1\n         1     100000      65536\n", false},
		{"empty", "", false},
		{"junk", "a b c\n0 1\n", false},
		{"zero count", "0 1000 0\n", false},
	} {
		if got := uidMapMapsRoot(c.m); got != c.want {
			t.Errorf("%s: got %t, want %t", c.name, got, c.want)
		}
	}
}

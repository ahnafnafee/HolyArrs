package downloads

import "testing"

// A pair may name a network share the way Windows writes it.
func TestAbsPathNetworkShare(t *testing.T) {
	for _, p := range []string{`\\192.168.1.50\downloads\`, `//192.168.1.50/downloads/`, "/downloads", `V:\`} {
		if !absPath(p) {
			t.Errorf("%s: rejected", p)
		}
	}
	for _, p := range []string{`downloads`, `\downloads`, ""} {
		if absPath(p) {
			t.Errorf("%q: accepted", p)
		}
	}
}

package plugins

import "testing"

// Versions in rising order, as SemVer 2.0.0 section 11 orders them.
func TestNewerVersion(t *testing.T) {
	order := []string{
		"0.9.0",
		"1.0.0-1", "1.0.0-2", "1.0.0-10", "1.0.0-99999999999999999999", "1.0.0-100000000000000000000",
		"1.0.0-alpha", "1.0.0-alpha.1", "1.0.0-alpha.beta", "1.0.0-beta", "1.0.0-beta.2", "1.0.0-beta.11",
		"1.0.0-rc.1", "1.0.0-rc.9", "1.0.0-rc.10",
		"1.0.0",
		"1.1.0-test.1", "1.1.0-test.2", "1.1.0-test.9", "1.1.0-test.10", "1.1.0-test.100",
		"1.1.0", "1.2.0", "1.10.0", "2.0.0",
	}
	for i, a := range order {
		for j, b := range order {
			if got := newerVersion(a, b); got != (i > j) {
				t.Errorf("newerVersion(%q, %q) = %v", a, b, got)
			}
		}
	}
}

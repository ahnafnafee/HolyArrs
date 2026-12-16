package migrate

import "testing"

// A Bazarr import brings sous-titres.eu over as a working site, not only
// into the plan.
func TestMoveBringsSousTitresEU(t *testing.T) {
	l := newMoveLabWith(t, func(_, bazarr, _ *Snapshot) {
		bazarr.Subtitles.Providers = append(bazarr.Subtitles.Providers, Provider{Name: "soustitreseu", Kind: "soustitreseu"})
	})
	l.move(t, Choices{})
	if n := l.count(t, "SELECT count(*) FROM subtitle_sites WHERE kind = 'soustitreseu' AND state = 'enabled'"); n != 1 {
		t.Fatalf("sous-titres.eu sites after the import: %d", n)
	}
}

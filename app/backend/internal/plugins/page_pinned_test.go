package plugins

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Pinning a page leaves who may open it alone, and the other way round.
func TestSetPagePinned(t *testing.T) {
	s := &Store{dir: t.TempDir()}
	sum := strings.Repeat("a", 64)
	p := &Installed{ID: "p", Version: "1.0.0", SHA256: sum, Dir: versionDir("1.0.0", sum)}
	if err := s.save(&State{Plugins: map[string]*Installed{"p": p}}); err != nil {
		t.Fatal(err)
	}
	for _, step := range []func() error{
		func() error { return s.SetPageAccess("p", "a", PageAccess{For: "everyone"}) },
		func() error { return s.SetPagePinned("p", "a", true, Place{}) },
		func() error { return s.SetPagePinned("p", "a", true, Place{Section: "activity", After: "/downloads"}) },
		func() error { return s.SetPageAccess("p", "a", PageAccess{For: "owner"}) },
		func() error { return s.SetPagePinned("p", "b", true, Place{}) },
		func() error { return s.SetPagePinned("p", "b", false, Place{}) },
	} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
	st, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if p, pins := st.Plugins["p"], mustPins(t, s)["p"]; len(pins) != 1 || pins["a"] != (Place{Section: "activity", After: "/downloads"}) || len(p.Pages) != 0 {
		t.Errorf("pinned %v, access %v", pins, p.Pages)
	}
	// An older HolyArrs refuses unknown fields, so pins stay out of the state file.
	if raw, err := os.ReadFile(filepath.Join(s.dir, stateName)); err != nil || strings.Contains(string(raw), "pinned") {
		t.Errorf("state file: %v %s", err, raw)
	}
	// A hand-edited file holding null pins nothing and can be written again.
	if err := os.WriteFile(filepath.Join(s.dir, pinsName), []byte(`{"p":null}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPagePinned("p", "a", true, Place{}); err != nil {
		t.Fatal(err)
	}
	// Removing the plugin forgets its pins.
	if err := s.Remove("p", RemoveDelete); err != nil || len(mustPins(t, s)) != 0 {
		t.Errorf("after remove: %v %v", err, mustPins(t, s))
	}
}

func mustPins(t *testing.T, s *Store) PinnedPages {
	t.Helper()
	m, err := s.pins()
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// Pins that can't be read are not written over, and a plugin's files still go.
func TestPinsUnreadable(t *testing.T) {
	s := &Store{dir: t.TempDir()}
	sum := strings.Repeat("a", 64)
	p := &Installed{ID: "p", Version: "1.0.0", SHA256: sum, Dir: versionDir("1.0.0", sum)}
	if err := s.save(&State{Plugins: map[string]*Installed{"p": p}}); err != nil {
		t.Fatal(err)
	}
	// A folder in its place can be neither read nor replaced as a file.
	if err := os.MkdirAll(filepath.Join(s.dir, pinsName, "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(s.dir, "p"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPagePinned("p", "a", true, Place{}); err == nil {
		t.Error("pinned over a file that could not be read")
	}
	if err := s.Remove("p", RemoveDelete); err == nil {
		t.Error("remove hid the error")
	}
	if left, _ := filepath.Glob(filepath.Join(s.dir, ".trash-*")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

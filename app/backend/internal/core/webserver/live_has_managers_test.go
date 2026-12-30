package webserver

import (
	"testing"
)

func TestLiveHubHasManagers(t *testing.T) {
	h := NewLiveHub(LiveOptions{})
	if h.HasManagers() {
		t.Fatal("expected HasManagers() false with no clients")
	}
	member, _ := h.subscribe(LiveViewer{UserID: 2, All: false}, "")
	defer h.unsubscribe(member)
	if h.HasManagers() {
		t.Fatal("expected HasManagers() false with only a member stream")
	}
	mgr, _ := h.subscribe(LiveViewer{UserID: 1, All: true}, "")
	defer h.unsubscribe(mgr)
	if !h.HasManagers() {
		t.Fatal("expected HasManagers() true with a manager stream")
	}
}

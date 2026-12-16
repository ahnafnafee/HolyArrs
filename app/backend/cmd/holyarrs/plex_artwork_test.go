package main

import "testing"

// The Plex artwork choice is the owner's and starts off.
// route: GET /api/v1/settings/plex-artwork
// route: PUT /api/v1/settings/plex-artwork
func TestPlexArtworkOverHTTP(t *testing.T) {
	t.Parallel()
	r := newAskRig(t)
	r.ana.call("GET", "/api/v1/settings/plex-artwork", "", 403)
	r.ana.call("PUT", "/api/v1/settings/plex-artwork", `{"mode":"from_plex"}`, 403)
	if b := r.owner.call("GET", "/api/v1/settings/plex-artwork", "", 200); string(b) != `{"mode":"off"}`+"\n" {
		t.Fatalf("default %s", b)
	}
	r.owner.call("PUT", "/api/v1/settings/plex-artwork", `{"mode":"both"}`, 400)
	r.owner.call("PUT", "/api/v1/settings/plex-artwork", `{"mode":"to_plex"}`, 200)
	r.owner.call("PUT", "/api/v1/settings/plex-artwork", `{"mode":"off"}`, 200)
}

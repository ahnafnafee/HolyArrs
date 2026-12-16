package arrapi

import (
	"encoding/json"
	"strings"
	"testing"
)

type shownClient struct {
	ID             int64  `json:"id"`
	Enable         bool   `json:"enable"`
	Implementation string `json:"implementation"`
	Fields         []struct {
		Name  string `json:"name"`
		Value any    `json:"value"`
	} `json:"fields"`
}

func (c shownClient) field(name string) any {
	for _, f := range c.Fields {
		if f.Name == name {
			return f.Value
		}
	}
	return nil
}

// The Downloaders are listed as download clients on both sides, with no
// stored password or key and no removed or plugin ones.
func TestDownloadClients(t *testing.T) {
	r := newPinRig(t)
	add := `INSERT INTO downloaders (created_at, created_by, updated_at, updated_by, name, adapter, protocol, url, username, secret_ref, category, category_shows, state, removed) VALUES (?, '{}', ?, '{}', ?, ?, ?, ?, ?, ?, 'holy', 'holy-tv', ?, ?)`
	r.exec(`INSERT INTO secrets (id, created_at, created_by, updated_at, updated_by, kind, value) VALUES (1, ?, '{}', ?, '{}', 'downloader', 'sealed')`, pinStamp, pinStamp)
	sab := r.exec(add, pinStamp, pinStamp, "sab", "sabnzbd", "usenet", "http://sab:8080/sabnzbd", "", 1, "ok", 0)
	r.exec(add, pinStamp, pinStamp, "qb", "qbittorrent", "torrent", "https://qb.example", "admin", 1, "disabled", 0)
	gone := r.exec(add, pinStamp, pinStamp, "old", "sabnzbd", "usenet", "http://old", "", nil, "ok", 1)
	r.exec(add, pinStamp, pinStamp, "plug", "plugin-torrent", "torrent", "plugin://x", "", nil, "ok", 0)

	for side, b := range r.both("downloadclient") {
		var got []shownClient
		if err := json.Unmarshal(b, &got); err != nil || len(got) != 2 {
			t.Fatalf("%s: %v %s", side, err, b)
		}
		q, s := got[0], got[1]
		if q.Implementation == "Sabnzbd" {
			q, s = s, q
		}
		want := map[string]string{"sonarr": "tvCategory holy-tv", "radarr": "movieCategory holy"}[side]
		name, cat, _ := strings.Cut(want, " ")
		if s.ID != sab || !s.Enable || s.field("host") != "sab" || s.field("port") != 8080.0 || s.field("urlBase") != "sabnzbd" ||
			s.field("apiKey") != maskedKey || s.field("password") != "" || s.field(name) != cat {
			t.Fatalf("%s sabnzbd: %s", side, b)
		}
		if !strings.Contains(string(b), `"implementationName":"SABnzbd"`) || !strings.Contains(string(b), `"implementationName":"qBittorrent"`) ||
			!strings.Contains(string(b), `"privacy":"apiKey"`) || strings.Contains(string(b), "sealed") {
			t.Fatalf("%s names or privacy: %s", side, b)
		}
		if q.Enable || q.field("port") != 443.0 || q.field("useSsl") != true || q.field("username") != "admin" ||
			q.field("password") != maskedKey || q.field("apiKey") != "" {
			t.Fatalf("%s qbittorrent: %s", side, b)
		}
	}
	if code, b := r.get("downloadclient/" + itoa(sab)); code != 200 || !strings.Contains(string(b), `"name":"sab"`) {
		t.Fatalf("one: %d %s", code, b)
	}
	if code, b := r.get("downloadclient/" + itoa(gone)); code != 404 {
		t.Fatalf("removed: %d %s", code, b)
	}
}

// A sign-in or key written into the address never shows, and an address
// saved without a scheme still lists.
func TestDownloadClientsHideAddressSecrets(t *testing.T) {
	r := newPinRig(t)
	add := `INSERT INTO downloaders (created_at, created_by, updated_at, updated_by, name, adapter, protocol, url, username, state, removed) VALUES (?, '{}', ?, '{}', ?, ?, ?, ?, '', 'ok', 0)`
	r.exec(add, pinStamp, pinStamp, "nzb", "nzbget", "usenet", "http://u:topsecret@nzb:6789/web?apikey=zzkey#frag")
	r.exec(add, pinStamp, pinStamp, "del", "deluge", "torrent", "deluge:8112")
	for side, b := range r.both("downloadclient") {
		var got []shownClient
		if err := json.Unmarshal(b, &got); err != nil || len(got) != 2 {
			t.Fatalf("%s: %v %s", side, err, b)
		}
		for _, leak := range []string{"topsecret", "zzkey", "frag", "u:"} {
			if strings.Contains(string(b), leak) {
				t.Fatalf("%s leaks %q: %s", side, leak, b)
			}
		}
		d, n := got[0], got[1]
		if d.Implementation != "Deluge" {
			d, n = n, d
		}
		if d.field("host") != "deluge" || d.field("port") != 8112.0 || n.field("host") != "nzb" || n.field("urlBase") != "web" {
			t.Fatalf("%s: %s", side, b)
		}
	}
}

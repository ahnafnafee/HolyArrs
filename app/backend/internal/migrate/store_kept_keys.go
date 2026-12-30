package migrate

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/migrate/secretsfile"
)

// The password or key typed to read qBittorrent or SABnzbd goes with the
// Downloader an import brings, so all that is left is its Resume.

const addedPaused = "; added paused: check it and resume it yourself"

// downloaderKey is the kept read credential of the SABnzbd or qBittorrent
// at d's address (same scheme, host and port) and its secret: the API key,
// or qBittorrent's password when it was read without a key. "" when none
// matches.
func (r *run) downloaderKey(d *DownloaderPlan) (secretsfile.MoveCredential, string) {
	kind := map[string]Kind{"sabnzbd": SABnzbd, "qbittorrent": QBittorrent}[d.Adapter]
	if r.m.Secrets == nil || kind == "" || originOf(d.URL) == "" {
		return secretsfile.MoveCredential{}, ""
	}
	c, _, ok, err := secretsfile.ReadMoveCredentialAt(r.ctx, r.m.Store, r.m.Secrets, string(kind), d.URL)
	if err != nil || !ok {
		if c, ok, err = secretsfile.ReadMoveCredential(r.ctx, r.m.Store, r.m.Secrets, string(kind)); err != nil || !ok {
			return secretsfile.MoveCredential{}, ""
		}
	}
	if originOf(c.Address) != originOf(d.URL) {
		return secretsfile.MoveCredential{}, ""
	}
	if key := strings.TrimSpace(c.APIKey); key != "" {
		// Reading used the key alone, so a password typed beside it was never tried.
		c.Username, c.Password = "", ""
		return c, key
	}
	if kind == QBittorrent {
		return c, c.Password
	}
	return c, ""
}

// keptSecretWord names the kept secret as its app does.
func keptSecretWord(c secretsfile.MoveCredential) string {
	if c.Password != "" {
		return "password"
	}
	return "key"
}

// keptUser is the user name that goes with the kept secret. A qBittorrent key
// takes none: with a user name it would be sent as a password.
func keptUser(adapter, have string, c secretsfile.MoveCredential) string {
	if c.Username != "" {
		return clip(c.Username, 100)
	}
	if adapter == "qbittorrent" && c.Password == "" {
		return ""
	}
	return have
}

// needsOf is what a new row still waits for: nothing when the key is kept.
func (r *run) needsOf(it Item) string {
	if it.Needs != "" && it.Downloader != nil {
		if _, secret := r.downloaderKey(it.Downloader); secret != "" {
			return ""
		}
	}
	return it.Needs
}

// needsAfter is what an item's line still asks for once it had its turn: what
// a new row waits for, or the key a Downloader brought earlier never got.
func (r *run) needsAfter(it Item, res string) string {
	switch {
	case res == ResCreated || res == ResCreate:
		return r.needsOf(it)
	case res == ResAlready && it.Downloader != nil:
		h := r.sameDownloaderRow(it.Downloader)
		if h == nil || h.SecretRef != nil || h.State != "disabled" {
			return ""
		}
		if r.dry { // the import fills it by the row's own address
			it.Downloader = &DownloaderPlan{Adapter: h.Adapter, URL: h.URL}
			return r.needsOf(it)
		}
		return it.Needs
	}
	return ""
}

// markKeptKeys leaves a Downloader whose key is kept out of what the plan
// asks for. Run after PlanHash, which stays what the import computes.
func (m *Mover) markKeptKeys(ctx context.Context, p *Plan) {
	r := &run{m: m, ctx: ctx, dry: true}
	for _, g := range p.Groups {
		if g.Name != GroupDownloaders {
			continue
		}
		for i := range g.Items {
			it := &g.Items[i]
			needs := it.Needs
			if needs != "" && r.sameDownloaderRow(it.Downloader) != nil {
				needs = r.needsAfter(*it, ResAlready) // one that is here is asked by its own row
			} else if needs != "" {
				needs = r.needsOf(*it)
			}
			if it.Needs != "" && needs == "" {
				it.Needs = ""
				it.Detail = it.Downloader.Adapter + " at " + it.Downloader.URL + addedPaused
			}
		}
	}
}

// filledKey is what fillKey changed beside the key, for Undo.
type filledKey struct {
	WasUser  string `json:"was_user"`
	User     string `json:"user"`
	WasLocal bool   `json:"was_local"`
	Local    bool   `json:"local"`
}

// fillKey gives a still paused Downloader with no key the one typed since: an
// app that uses the client was read first, the client itself later. It says
// what it did, or "". The change is marked so Undo takes the key out again.
func (r *run) fillKey(key string, id int64) string {
	var have domain.Downloader
	if err := database.Get(r.ctx, r.m.Store.Read(), "downloaders", id, &have); err != nil || have.Removed || have.SecretRef != nil || have.State != "disabled" {
		return ""
	}
	// By the row's own address: the owner may have pointed it at another host,
	// which must never be sent this key.
	c, secret := r.downloaderKey(&DownloaderPlan{Adapter: have.Adapter, URL: have.URL})
	if secret == "" {
		return ""
	}
	if r.dry {
		return "it will keep the " + keptSecretWord(c) + " you typed to read it"
	}
	read := have
	if err := r.m.Store.Write(r.ctx, func(tx *sql.Tx) error {
		if err := database.Get(r.ctx, tx, "downloaders", id, &have); err != nil {
			return err
		}
		if have.Removed || have.SecretRef != nil || have.State != "disabled" || have.URL != read.URL || have.Adapter != read.Adapter {
			return errors.New("changed meanwhile")
		}
		was := filledKey{WasUser: have.Username, WasLocal: have.AllowLocal}
		have.Username = keptUser(have.Adapter, have.Username, c)
		have.AllowLocal = have.AllowLocal || c.AllowLocalNetwork
		was.User, was.Local = have.Username, have.AllowLocal
		before, err := json.Marshal(was)
		if err != nil {
			return err
		}
		ref, err := r.m.Secrets.PutTx(tx, "downloader_secret", secret, r.by)
		if err != nil {
			return err
		}
		have.SecretRef = &ref
		if err := database.Update(tx, "downloaders", &have, r.by); err != nil {
			return err
		}
		var sealed string
		if err := tx.QueryRow("SELECT value FROM secrets WHERE id = ?", ref).Scan(&sealed); err != nil {
			return err
		}
		return r.markTx(tx, key+"#key", "downloader_key", id, string(before), carriedKeyMark(ref, sealed))
	}); err != nil {
		return ""
	}
	words := "it now keeps the " + keptSecretWord(c) + " you typed to read it"
	if have.AllowLocal && !read.AllowLocal {
		words += " and may reach the local network"
	}
	return words
}

// undoDownloaderKey takes out the key an import filled in, unless the
// Downloader has another key or user name, or was resumed, since.
func (m *Mover) undoDownloaderKey(ctx context.Context, x madeRow, by domain.Actor) (string, string) {
	var was filledKey
	if json.Unmarshal([]byte(x.before), &was) != nil {
		return ResKept, keptUnknown
	}
	// Checked in the same write, so a Resume or an edit meanwhile is never undone.
	err := m.Store.Write(ctx, func(tx *sql.Tx) error {
		var have domain.Downloader
		if err := database.Get(ctx, tx, "downloaders", x.row, &have); err != nil || have.Removed {
			return errUndoGone
		}
		if have.SecretRef == nil || have.State != "disabled" || have.Username != was.User || have.AllowLocal != was.Local {
			return errUndoChanged
		}
		ref := *have.SecretRef
		var sealed string
		if tx.QueryRow("SELECT value FROM secrets WHERE id = ?", ref).Scan(&sealed) != nil || carriedKeyMark(ref, sealed) != x.after {
			return errUndoChanged
		}
		have.SecretRef, have.Username, have.AllowLocal = nil, was.WasUser, was.WasLocal
		if err := database.Update(tx, "downloaders", &have, by); err != nil {
			return err
		}
		_, err := tx.Exec("DELETE FROM secrets WHERE id = ? AND NOT EXISTS (SELECT 1 FROM downloaders WHERE secret_ref = ?)", ref, ref)
		return err
	})
	switch {
	case errors.Is(err, errUndoGone):
		return ResKept, "already gone"
	case errors.Is(err, errUndoChanged):
		return ResKept, keptChanged
	case err != nil:
		return ResFailed, err.Error()
	}
	return ResRemoved, "the key the import filled in is gone"
}

package mediaservers

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
)

// LinkServers lists the switched-on Jellyfin, Emby and Silo servers with a
// kept key, and the plugin servers whose plugin is running: the ones a
// person may be linked on.
func (l *Linker) LinkServers(ctx context.Context) ([]accounts.LinkServer, error) {
	ms, err := enabledServers(ctx, l.Store.Read())
	if err != nil {
		return nil, err
	}
	out := []accounts.LinkServer{}
	for _, m := range ms {
		if (m.Kind == "jellyfin" || m.Kind == "emby" || m.Kind == "silo") && m.TokenSecretID != nil {
			out = append(out, accounts.LinkServer{ID: m.ID, Name: m.Name, Kind: m.Kind, URL: m.URL, WebURL: m.WebURL})
		}
	}
	// Every plugin is checked at once, so one that hangs costs one wait.
	var plugins []domain.MediaServer
	for _, m := range ms {
		if isPlugin(m) {
			plugins = append(plugins, m)
		}
	}
	up := make([]bool, len(plugins))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for i, m := range plugins {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			up[i] = l.pluginRunning(ctx, m)
		}()
	}
	wg.Wait()
	for i, m := range plugins {
		if up[i] {
			out = append(out, accounts.LinkServer{ID: m.ID, Name: m.Name, Kind: linkKind(m), URL: m.URL, WebURL: m.WebURL})
		}
	}
	return out, nil
}

// ownerProfileWait is how long the picker waits for one Kodi's profile name.
const ownerProfileWait = 3 * time.Second

// OwnerServers lists the switched-on Kodi servers with a kept sign-in and
// the name of the profile in use: Kodi has that one account, and what it
// plays counts for the owner (see WatchedBy). A Kodi that does not answer
// comes with its error, so the picker shows why. Each is asked at once.
func (l *Linker) OwnerServers(ctx context.Context) ([]accounts.OwnerServer, error) {
	ms, err := enabledServers(ctx, l.Store.Read())
	if err != nil {
		return nil, err
	}
	out := []accounts.OwnerServer{}
	var kodis []domain.MediaServer
	for _, m := range ms {
		if m.Kind == "kodi" && m.TokenSecretID != nil {
			out = append(out, accounts.OwnerServer{ID: m.ID, Name: m.Name, Kind: m.Kind})
			kodis = append(kodis, m)
		}
	}
	var wg sync.WaitGroup
	for i := range out {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// A Kodi box that is switched off must not hold the picker up.
			ctx, cancel := context.WithTimeout(ctx, ownerProfileWait)
			defer cancel()
			name, err := l.kodiProfile(ctx, kodis[i])
			if err != nil {
				log.Printf("mediaservers: profile of %s: %v", out[i].Name, err)
				out[i].Error = "the kodi server did not answer"
				return
			}
			out[i].Account = name
		}()
	}
	wg.Wait()
	return out, nil
}

// ServerAccounts reads the accounts of one Jellyfin, Emby or Silo server.
func (l *Linker) ServerAccounts(ctx context.Context, id int64) ([]accounts.ServerAccount, error) {
	m, err := getServer(ctx, l.Store.Read(), id)
	if err != nil {
		return nil, err
	}
	if isPlugin(m) {
		ps, err := l.pluginPeople(ctx, m)
		if err != nil {
			return nil, err
		}
		out := make([]accounts.ServerAccount, 0, len(ps))
		for _, p := range ps {
			out = append(out, accounts.ServerAccount{ID: p.ID, Name: p.Name})
		}
		return out, nil
	}
	if m.Kind == "silo" {
		as, err := l.siloAccounts(ctx, m)
		if err != nil {
			return nil, err
		}
		out := make([]accounts.ServerAccount, 0, len(as))
		for _, a := range as {
			out = append(out, accounts.ServerAccount{ID: a.ID, Name: a.Username})
		}
		return out, nil
	}
	b, err := l.do(ctx, m, http.MethodGet, "/Users", nil)
	if err != nil {
		return nil, err
	}
	var us []struct {
		ID   string `json:"Id"`
		Name string `json:"Name"`
	}
	if err := json.Unmarshal(b, &us); err != nil {
		return nil, err
	}
	out := []accounts.ServerAccount{}
	for _, u := range us {
		if u.ID != "" {
			out = append(out, accounts.ServerAccount{ID: u.ID, Name: u.Name})
		}
	}
	return out, nil
}

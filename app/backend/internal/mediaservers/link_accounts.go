package mediaservers

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"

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

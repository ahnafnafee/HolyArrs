package mediaservers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// Making a Jellyfin or Emby account for someone who joins through an invite.
// The owner picks the server and the libraries on the invite; the
// person's HolyArrs name and password become the server account's. Every
// call uses the server's kept API key.
//
// The calls follow the servers' own admin API:
// POST /Users/New, then (Emby) POST /Users/{id}/Password, then the policy
// read from GET /Users/{id}, changed and sent back to POST /Users/{id}/Policy.
// A step that fails deletes the half-made account, so a failed join never
// leaves an account behind on the server.

// ErrAccountNameTaken: the server already has an account with that name.
// It is accounts' error, so an invite join can tell it apart.
var ErrAccountNameTaken = accounts.ErrMediaNameTaken

// AccountLibraries lists every library of a Jellyfin or Emby server as its
// user policy names them: Jellyfin by folder Id, Emby by Guid (its policy
// takes Guids since 4.8) or Id when it has no Guid.
func (l *Linker) AccountLibraries(ctx context.Context, serverID int64) ([]accounts.AccountLibrary, error) {
	m, err := getServer(ctx, l.Store.Read(), serverID)
	if err != nil {
		return nil, err
	}
	if m.Kind != "jellyfin" && m.Kind != "emby" {
		return nil, errors.New("only Jellyfin and Emby servers can make accounts")
	}
	b, err := l.do(ctx, m, http.MethodGet, "/Library/MediaFolders", nil)
	if err != nil {
		return nil, err
	}
	var got struct {
		Items []struct {
			ID   string `json:"Id"`
			Guid string `json:"Guid"`
			Name string `json:"Name"`
		} `json:"Items"`
	}
	if err := json.Unmarshal(b, &got); err != nil {
		return nil, errors.New("the server did not list its libraries")
	}
	out := []accounts.AccountLibrary{}
	for _, it := range got.Items {
		id := it.ID
		if m.Kind == "emby" && it.Guid != "" {
			id = it.Guid
		}
		if id != "" {
			out = append(out, accounts.AccountLibrary{ID: id, Name: it.Name})
		}
	}
	return out, nil
}

// MakeAccount makes an account named name with password on a Jellyfin or
// Emby server. libraries are the ids from AccountLibraries the account may
// see; nil means every library. It returns the account's id there.
func (l *Linker) MakeAccount(ctx context.Context, serverID int64, name, password string, libraries []string, copyFrom string) (string, error) {
	m, err := getServer(ctx, l.Store.Read(), serverID)
	if err != nil {
		return "", err
	}
	if m.Kind != "jellyfin" && m.Kind != "emby" {
		return "", errors.New("only Jellyfin and Emby servers can make accounts")
	}
	// The servers refuse a taken name with a 400 whose wording differs by
	// version, so the name is checked first against their own list.
	have, err := l.ServerAccounts(ctx, serverID)
	if err != nil {
		return "", err
	}
	if slices.ContainsFunc(have, func(a accounts.ServerAccount) bool { return strings.EqualFold(a.Name, name) }) {
		return "", ErrAccountNameTaken
	}
	create := map[string]string{"Name": name}
	if m.Kind == "jellyfin" {
		create["Password"] = password // Emby ignores it here; its password is set below
	}
	// The settings to copy are read first, so a template that may not be
	// copied makes no account.
	var template map[string]any
	if copyFrom != "" {
		if template, err = l.templatePolicy(ctx, m, copyFrom); err != nil {
			return "", err
		}
	}
	body, _ := json.Marshal(create)
	b, err := l.do(ctx, m, http.MethodPost, "/Users/New", body)
	if err != nil {
		return "", err
	}
	var made struct {
		ID string `json:"Id"`
	}
	if json.Unmarshal(b, &made) != nil || made.ID == "" {
		return "", errors.New("the server did not say which account it made")
	}
	if err := l.finishAccount(ctx, m, made.ID, password, libraries, template); err != nil {
		if rmErr := l.RemoveAccount(context.WithoutCancel(ctx), serverID, made.ID); rmErr != nil {
			log.Printf("media servers: removing the half-made account on %s: %v", m.Name, rmErr)
		}
		return "", err
	}
	return made.ID, nil
}

// finishAccount sets the password (Emby) and the libraries of a new account.
func (l *Linker) finishAccount(ctx context.Context, m domain.MediaServer, id, password string, libraries []string, template map[string]any) error {
	path := "/Users/" + url.PathEscape(id)
	if m.Kind == "emby" {
		pw, _ := json.Marshal(map[string]any{"NewPw": password, "CurrentPw": "", "ResetPassword": false})
		if _, err := l.do(ctx, m, http.MethodPost, path+"/Password", pw); err != nil {
			return fmt.Errorf("setting the password: %w", err)
		}
	}
	// The policy is read and sent back whole: the servers replace it, so a
	// partial one would reset every other setting to its zero value.
	got, err := l.accountPolicy(ctx, m, id)
	if err != nil {
		return fmt.Errorf("reading the new account: %w", err)
	}
	if template != nil {
		for _, key := range copiedPolicy {
			if v, ok := template[key]; ok {
				got[key] = v
			}
		}
	} else {
		got["EnableAllFolders"] = libraries == nil
		if libraries == nil {
			libraries = []string{}
		}
		got["EnabledFolders"] = libraries
	}
	policy, _ := json.Marshal(got)
	if _, err := l.do(ctx, m, http.MethodPost, path+"/Policy", policy); err != nil {
		return fmt.Errorf("setting the libraries: %w", err)
	}
	return nil
}

// RemoveAccount deletes an account from a Jellyfin or Emby server.
func (l *Linker) RemoveAccount(ctx context.Context, serverID int64, id string) error {
	m, err := getServer(ctx, l.Store.Read(), serverID)
	if err != nil {
		return err
	}
	_, err = l.do(ctx, m, http.MethodDelete, "/Users/"+url.PathEscape(id), nil)
	return err
}

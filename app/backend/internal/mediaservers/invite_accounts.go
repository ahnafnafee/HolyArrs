package mediaservers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// copiedPolicy are the settings a new account takes from the account the
// owner picked: what it may watch and how it plays. The list is what is
// copied, not what is left out, so a right to manage the server, delete
// files or control others never comes along, today's or a later version's.
var copiedPolicy = []string{
	"EnableAllFolders", "EnabledFolders", "BlockedMediaFolders", "ExcludedSubFolders",
	"EnableAllChannels", "EnabledChannels", "BlockedChannels",
	"MaxParentalRating", "MaxParentalSubRating", "BlockUnratedItems", "BlockedTags", "AllowedTags", "IncludeTags", "IsTagBlockingModeInclusive", "AccessSchedules",
	"EnableMediaPlayback", "EnableAudioPlaybackTranscoding", "EnableVideoPlaybackTranscoding", "EnablePlaybackRemuxing", "ForceRemoteSourceTranscoding",
	"EnableContentDownloading", "EnableSyncTranscoding", "EnableMediaConversion", "RemoteClientBitrateLimit", "MaxActiveSessions", "SimultaneousStreamLimit",
	"EnableLiveTvAccess", "EnableRemoteAccess", "SyncPlayAccess", "LoginAttemptsBeforeLockout",
}

// accountPolicy reads one Jellyfin or Emby account's settings.
func (l *Linker) accountPolicy(ctx context.Context, m domain.MediaServer, id string) (map[string]any, error) {
	b, err := l.do(ctx, m, http.MethodGet, "/Users/"+url.PathEscape(id), nil)
	if err != nil {
		return nil, err
	}
	var user struct {
		Policy map[string]any `json:"Policy"`
	}
	if json.Unmarshal(b, &user) != nil || user.Policy == nil {
		return nil, errors.New("the server did not send the account's settings")
	}
	return user.Policy, nil
}

// templatePolicy is the settings of an account that may be copied: one the
// server lists that is not an administrator.
func (l *Linker) templatePolicy(ctx context.Context, m domain.MediaServer, id string) (map[string]any, error) {
	have, err := l.ServerAccounts(ctx, m.ID)
	if err != nil {
		return nil, err
	}
	// The id is checked against the list, so it can never reach another path.
	if !slices.ContainsFunc(have, func(a accounts.ServerAccount) bool { return a.ID == id }) {
		return nil, accounts.ErrMediaTemplate
	}
	policy, err := l.accountPolicy(ctx, m, id)
	if err != nil {
		return nil, err
	}
	if admin, _ := policy["IsAdministrator"].(bool); admin {
		return nil, accounts.ErrMediaTemplate
	}
	return policy, nil
}

func (l *Linker) accountServer(ctx context.Context, serverID int64) (domain.MediaServer, error) {
	m, err := getServer(ctx, l.Store.Read(), serverID)
	if err != nil {
		return m, err
	}
	if m.Kind != "jellyfin" && m.Kind != "emby" {
		return m, errors.New("only Jellyfin and Emby servers have accounts to change")
	}
	return m, nil
}

// TemplateAccount says whether the account id may have its settings copied.
func (l *Linker) TemplateAccount(ctx context.Context, serverID int64, id string) error {
	m, err := l.accountServer(ctx, serverID)
	if err != nil {
		return err
	}
	_, err = l.templatePolicy(ctx, m, id)
	return err
}

// TurnOffAccount disables an account, keeping it and its watch history. An
// account that is gone already counts as off; an administrator is left on.
func (l *Linker) TurnOffAccount(ctx context.Context, serverID int64, id string) error {
	m, err := l.accountServer(ctx, serverID)
	if err != nil {
		return err
	}
	have, err := l.userIDs(ctx, m)
	if err != nil {
		return err
	}
	if !have[id] {
		return nil
	}
	policy, err := l.accountPolicy(ctx, m, id)
	if err != nil {
		return err
	}
	if admin, _ := policy["IsAdministrator"].(bool); admin {
		return errors.New("the account is an administrator there now")
	}
	policy["IsDisabled"] = true
	body, _ := json.Marshal(policy)
	_, err = l.do(ctx, m, http.MethodPost, "/Users/"+url.PathEscape(id)+"/Policy", body)
	return err
}

// PlexServers lists the switched-on Plex servers, for invites.
func (l *Linker) PlexServers(ctx context.Context) ([]accounts.LinkServer, error) {
	ms, err := enabledServers(ctx, l.Store.Read())
	if err != nil {
		return nil, err
	}
	out := []accounts.LinkServer{}
	for _, m := range ms {
		if m.Kind == "plex" {
			out = append(out, accounts.LinkServer{ID: m.ID, Name: m.Name, Kind: m.Kind, URL: m.URL, WebURL: m.WebURL})
		}
	}
	return out, nil
}

// PlexMachine is one Plex server's machine identifier.
func (l *Linker) PlexMachine(ctx context.Context, serverID int64) (string, error) {
	m, err := getServer(ctx, l.Store.Read(), serverID)
	if err != nil {
		return "", err
	}
	if m.Kind != "plex" {
		return "", errors.New("not a Plex server")
	}
	return l.plexMachineID(ctx, m)
}

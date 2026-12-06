package accounts

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"slices"
)

// Invites that make the new person's Jellyfin or Emby account. The
// owner picks a connected server on the invite, and which of its libraries
// the account may see. Whoever joins through the link with a name and a
// password gets an account with that same name and password on the server,
// linked to their HolyArrs account, so their watched marks show and, when
// the server is the one people sign in with, "Sign in with Jellyfin" (or
// Emby) works too. Joining with an outside account instead makes nothing:
// those people have an account already.

// ErrMediaNameTaken: the media server already has an account with that name.
var ErrMediaNameTaken = errors.New("the media server already has an account with that name")

// AccountLibrary is one library a new media server account can be given.
type AccountLibrary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// inviteMediaServers answers GET /api/v1/users/invite-media: the servers an
// invite can make accounts on, each with its libraries.
func (a *Auth) inviteMediaServers(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	out := []inviteMediaView{}
	if a.media.Make == nil {
		writeJSON(w, http.StatusOK, map[string]any{"servers": out})
		return
	}
	ms, err := a.inviteServers(r.Context())
	if err != nil {
		serverError(w, "invite media", err)
		return
	}
	for _, m := range ms {
		v := inviteMediaView{mediaServerView: mediaServerView{m.ID, m.Name, m.Kind}, Libraries: []AccountLibrary{}}
		if libs, err := a.media.Libraries(r.Context(), m.ID); err != nil {
			log.Printf("auth: libraries of %s: %v", m.Name, err)
			v.Error = "the " + m.Kind + " server did not answer"
		} else {
			v.Libraries = libs
		}
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, map[string]any{"servers": out})
}

type inviteMediaView struct {
	mediaServerView
	Libraries []AccountLibrary `json:"libraries"`
	Error     string           `json:"error,omitempty"`
}

// readInviteMedia checks the media server account an invite asks to make:
// only the owner picks one, on a connected Jellyfin or Emby server, with
// libraries that server lists (nil: every library, but never none). It
// returns the libraries as they are stored.
func (a *Auth) readInviteMedia(ctx context.Context, isOwner bool, server int64, libraries *[]string) (any, int, error) {
	if !isOwner {
		return nil, http.StatusForbidden, errors.New("only the owner can make an invite that makes a media server account")
	}
	if a.media.Make == nil {
		return nil, http.StatusBadRequest, errors.New("no media server can make accounts here")
	}
	ms, err := a.inviteServers(ctx)
	if err != nil {
		return nil, http.StatusInternalServerError, err
	}
	i := slices.IndexFunc(ms, func(m LinkServer) bool { return m.ID == server })
	if i < 0 {
		return nil, http.StatusBadRequest, errors.New("pick a connected Jellyfin or Emby server that is switched on and has an API key")
	}
	if libraries == nil {
		return nil, 0, nil
	}
	if len(*libraries) == 0 {
		return nil, http.StatusBadRequest, errors.New("give the account at least one library, or leave media_libraries out for every library")
	}
	have, err := a.media.Libraries(ctx, server)
	if err != nil {
		log.Printf("auth: libraries of %s: %v", ms[i].Name, err)
		return nil, http.StatusBadGateway, errors.New("the " + ms[i].Kind + " server did not list its libraries; try again")
	}
	picked := []string{}
	for _, id := range *libraries {
		if !slices.ContainsFunc(have, func(l AccountLibrary) bool { return l.ID == id }) {
			return nil, http.StatusBadRequest, errors.New("that server has no library " + truncate(id, 60))
		}
		if !slices.Contains(picked, id) {
			picked = append(picked, id)
		}
	}
	b, _ := json.Marshal(picked)
	return string(b), 0, nil
}

// inviteMedia is the account an open invite makes: found false for none.
// A server that is gone or switched off is an error, so nobody joins
// believing an account was made for them.
func (a *Auth) inviteMedia(ctx context.Context, tok string) (m LinkServer, libraries []string, found bool, err error) {
	server, libs, err := inviteMediaRow(ctx, a.s.Read(), sum(tok))
	if err != nil || server == 0 {
		return LinkServer{}, nil, false, err
	}
	if libs.Valid {
		if err := json.Unmarshal([]byte(libs.String), &libraries); err != nil {
			return LinkServer{}, nil, true, err
		}
	}
	if a.media.Make == nil {
		return LinkServer{}, nil, true, errMediaGone
	}
	ms, err := a.inviteServers(ctx)
	if err != nil {
		return LinkServer{}, nil, true, err
	}
	for _, s := range ms {
		if s.ID == server {
			return s, libraries, true, nil
		}
	}
	return LinkServer{}, nil, true, errMediaGone
}

var errMediaGone = errors.New("the invite's media server is not connected")

// mediaServerNames names the servers invites point at, for the invite list.
func (a *Auth) mediaServerNames(ctx context.Context) map[int64]string {
	out := map[int64]string{}
	ms, err := a.inviteServers(ctx)
	if err != nil {
		log.Printf("auth: media servers for invites: %v", err)
	}
	for _, m := range ms {
		out[m.ID] = m.Name
	}
	return out
}

// makeMediaAccount makes the invite's account before the HolyArrs user is
// written, so a name the server refuses stops the join with nothing kept.
// It has answered when ok is false.
func (a *Auth) makeMediaAccount(ctx context.Context, w http.ResponseWriter, m LinkServer, name, password string, libraries []string) (string, bool) {
	id, err := a.media.Make(ctx, m.ID, name, password, libraries)
	switch {
	case errors.Is(err, ErrMediaNameTaken):
		fail(w, http.StatusConflict, "that name is taken on "+m.Name+"; pick another")
		return "", false
	case err != nil:
		log.Printf("auth: making a %s account on %s: %v", m.Kind, m.Name, err)
		fail(w, http.StatusBadGateway, m.Name+" did not make your account; try again in a moment, or ask whoever sent the link")
		return "", false
	}
	return id, true
}

// unmakeMediaAccount deletes an account made for a join that then failed.
func (a *Auth) unmakeMediaAccount(ctx context.Context, m LinkServer, id string) {
	if err := a.media.Unmake(context.WithoutCancel(ctx), m.ID, id); err != nil {
		log.Printf("auth: removing the %s account made for a failed join on %s: %v", m.Kind, m.Name, err)
	}
}

// inviteServers are the servers an invite can make accounts on: Jellyfin
// and Emby. Silo is left out: people join it on Silo itself.
func (a *Auth) inviteServers(ctx context.Context) ([]LinkServer, error) {
	ms, err := a.linkServers(ctx)
	out := ms[:0:0]
	for _, m := range ms {
		if m.Kind != ProviderSilo {
			out = append(out, m)
		}
	}
	return out, err
}

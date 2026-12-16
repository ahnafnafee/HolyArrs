package accounts

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strconv"
)

// Invites that share a Plex server's libraries. Plex has no local accounts
// to make: the person joins with their own Plex account, and HolyArrs shares
// the invite's libraries with it through plex.tv, using the owner's linked
// Plex account, then accepts the share with the sign-in the person just
// made. plex.tv only answers for servers the owner's account owns. Neither
// token is logged or sent anywhere but plex.tv.

var errNoPlexOwner = errors.New("no Plex account is linked")

// plexShare is a share just made, so a join that then fails takes it back.
type plexShare struct {
	Server int64
	UserID string
}

type plexResource struct {
	ClientIdentifier string `json:"clientIdentifier"`
}

func (a *Auth) invitePlexServers(ctx context.Context) ([]LinkServer, error) {
	if a.media.Plex == nil || a.media.PlexMachine == nil {
		return nil, nil
	}
	return a.media.Plex(ctx)
}

// plexTV calls plex.tv's XML API with token and decodes a good answer.
func (a *Auth) plexTV(ctx context.Context, method, path, token string, body, out any) error {
	hdr := a.plexHeaders(ctx)
	hdr["X-Plex-Token"] = token
	hdr["Accept"] = "application/xml"
	var raw []byte
	code, err := a.fetch(ctx, method, a.plexURL+path, hdr, body, &raw)
	if err != nil {
		return err
	}
	if code/100 != 2 {
		return fmt.Errorf("plex.tv answered %d", code)
	}
	if out == nil {
		return nil
	}
	if err := xml.Unmarshal(raw, out); err != nil {
		return errors.New("plex.tv sent an unreadable answer")
	}
	return nil
}

// plexOwnerServer is the owner's token and the server's machine identifier.
func (a *Auth) plexOwnerServer(ctx context.Context, server int64) (token, machine string, err error) {
	if a.vault != nil {
		token, _ = a.vault.Setting(ctx, settingsGroup, signInPrefix+keyPlexOwner)
	}
	if token == "" {
		return "", "", errNoPlexOwner
	}
	machine, err = a.media.PlexMachine(ctx, server)
	return token, machine, err
}

// plexSections are the server's libraries as plex.tv numbers them, which is
// what a share names.
func (a *Auth) plexSections(ctx context.Context, server int64) ([]AccountLibrary, error) {
	token, machine, err := a.plexOwnerServer(ctx, server)
	if err != nil {
		return nil, err
	}
	var got struct {
		Sections []struct {
			ID    string `xml:"id,attr"`
			Title string `xml:"title,attr"`
		} `xml:"Server>Section"`
	}
	if err := a.plexTV(ctx, http.MethodGet, "/api/servers/"+url.PathEscape(machine), token, nil, &got); err != nil {
		return nil, err
	}
	out := []AccountLibrary{}
	for _, s := range got.Sections {
		if _, err := strconv.ParseInt(s.ID, 10, 64); err == nil {
			out = append(out, AccountLibrary{ID: s.ID, Name: s.Title})
		}
	}
	if len(out) == 0 {
		return nil, errors.New("plex.tv listed no libraries")
	}
	return out, nil
}

// plexInviteShare shares the invite's Plex libraries with the person who
// just signed in. share is nil when the invite shares nothing or the person
// has the server already (their own, or shared before: left as it is). It
// has answered when ok is false, with the invite unused.
func (a *Auth) plexInviteShare(w http.ResponseWriter, r *http.Request, tok string, user plexMe, userToken string) (share *plexShare, ok bool) {
	ctx := r.Context()
	m, libraries, _, found, err := a.inviteMedia(ctx, tok)
	if errors.Is(err, errMediaGone) {
		fail(w, http.StatusServiceUnavailable, "the media server this invite shares is not connected any more; ask whoever sent the link")
		return nil, false
	}
	if err != nil {
		serverError(w, "invite", err)
		return nil, false
	}
	if !found || m.Kind != ProviderPlex {
		return nil, true
	}
	// Nothing is shared for a join that would be refused anyway.
	n, err := countLinksOf(ctx, a.s.Read(), ProviderPlex, strconv.FormatInt(user.ID, 10))
	if err != nil {
		serverError(w, "invite", err)
		return nil, false
	}
	if n > 0 {
		return nil, true
	}
	if share, err = a.shareWith(ctx, m, libraries, user, userToken); err != nil {
		log.Printf("auth: sharing %s through an invite: %v", m.Name, err)
		fail(w, http.StatusBadGateway, "Plex did not share "+m.Name+" with you; try again in a moment, or ask whoever sent the link")
		return nil, false
	}
	return share, true
}

func (a *Auth) shareWith(ctx context.Context, m LinkServer, libraries []string, user plexMe, userToken string) (*plexShare, error) {
	owner, machine, err := a.plexOwnerServer(ctx, m.ID)
	if err != nil {
		return nil, err
	}
	hdr := a.plexHeaders(ctx)
	hdr["X-Plex-Token"] = userToken
	var have []plexResource
	code, err := a.fetch(ctx, http.MethodGet, a.plexURL+"/api/v2/resources", hdr, nil, &have)
	if err != nil || code/100 != 2 {
		return nil, fmt.Errorf("reading their servers: status %d: %w", code, err)
	}
	if slices.ContainsFunc(have, func(x plexResource) bool { return x.ClientIdentifier == machine }) {
		return nil, nil
	}
	// An invitation still waiting is not among their servers yet. One the
	// owner sent by hand is theirs: nothing is shared or recorded.
	if id, err := a.plexShareID(ctx, owner, machine, strconv.FormatInt(user.ID, 10)); err != nil || id != "" {
		return nil, err
	}
	if libraries == nil {
		all, err := a.plexSections(ctx, m.ID)
		if err != nil {
			return nil, err
		}
		for _, l := range all {
			libraries = append(libraries, l.ID)
		}
	}
	ids := []int64{}
	for _, l := range libraries {
		id, err := strconv.ParseInt(l, 10, 64)
		if err != nil {
			return nil, errors.New("bad library id")
		}
		ids = append(ids, id)
	}
	body := map[string]any{"server_id": machine, "sharing_settings": map[string]any{},
		"shared_server": map[string]any{"library_section_ids": ids, "invited_id": user.ID}}
	if err := a.plexTV(ctx, http.MethodPost, "/api/servers/"+url.PathEscape(machine)+"/shared_servers", owner, body, nil); err != nil {
		return nil, err
	}
	// Accepting spares them a trip to Plex. If it fails, the invitation
	// waits in their Plex account.
	if err := a.plexAccept(ctx, owner, userToken); err != nil {
		log.Printf("auth: accepting the share of %s: %v", m.Name, err)
	}
	return &plexShare{Server: m.ID, UserID: strconv.FormatInt(user.ID, 10)}, nil
}

// plexAccept accepts the owner's waiting invitation as the invited person.
func (a *Auth) plexAccept(ctx context.Context, owner, userToken string) error {
	hdr := a.plexHeaders(ctx)
	hdr["X-Plex-Token"] = owner
	var me plexMe
	code, err := a.fetch(ctx, http.MethodGet, a.plexURL+"/api/v2/user", hdr, nil, &me)
	if err != nil || code/100 != 2 || me.ID == 0 {
		return fmt.Errorf("reading the owner's account: status %d: %w", code, err)
	}
	return a.plexTV(ctx, http.MethodPut, "/api/invites/requests/"+strconv.FormatInt(me.ID, 10)+"?friend=1&server=1&home=0", userToken, nil, nil)
}

func plexSharesPath(machine string) string {
	return "/api/servers/" + url.PathEscape(machine) + "/shared_servers"
}

// plexShareID is the id of a person's share of a server, "" for none.
func (a *Auth) plexShareID(ctx context.Context, owner, machine, userID string) (string, error) {
	var got struct {
		Shares []struct {
			ID     string `xml:"id,attr"`
			UserID string `xml:"userID,attr"`
		} `xml:"SharedServer"`
	}
	if err := a.plexTV(ctx, http.MethodGet, plexSharesPath(machine), owner, nil, &got); err != nil {
		return "", err
	}
	for _, s := range got.Shares {
		if s.UserID == userID {
			return s.ID, nil
		}
	}
	return "", nil
}

// plexUnshare ends a person's share of a server. One that is gone already
// counts as done.
func (a *Auth) plexUnshare(ctx context.Context, server int64, userID string) error {
	owner, machine, err := a.plexOwnerServer(ctx, server)
	if err != nil {
		return err
	}
	id, err := a.plexShareID(ctx, owner, machine, userID)
	if err != nil || id == "" {
		return err
	}
	return a.plexTV(ctx, http.MethodDelete, plexSharesPath(machine)+"/"+url.PathEscape(id), owner, nil, nil)
}

// plexInviteUndo takes a share back after the join failed.
func (a *Auth) plexInviteUndo(ctx context.Context, share *plexShare) {
	if share == nil {
		return
	}
	if err := a.plexUnshare(context.WithoutCancel(ctx), share.Server, share.UserID); err != nil {
		log.Printf("auth: taking back the Plex share made for a failed join: %v", err)
	}
}

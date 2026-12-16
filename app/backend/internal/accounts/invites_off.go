package accounts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// Turning off the media server accounts invites made: Jellyfin and Emby
// accounts are disabled (kept, with their history), Plex shares are ended.
// Only accounts in invite_accounts are touched, so an account that existed
// before never is.

// userInviteAccounts answers GET /api/v1/users/{id}/invite-accounts: the
// servers where an invite made this person's account, for the delete ask.
func (a *Auth) userInviteAccounts(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		fail(w, http.StatusNotFound, "no such user")
		return
	}
	made, err := madeAccounts(r.Context(), a.s.Read(), id, "")
	if err != nil {
		serverError(w, "invite accounts", err)
		return
	}
	names := []string{}
	if len(made) > 0 {
		known := a.mediaServerNames(r.Context())
		for _, m := range made {
			if n := known[m.Server]; n != "" {
				names = append(names, n)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"servers": names})
}

// turnOffMade turns off the accounts of one person (userID) or of one invite
// (hash). It returns how many went off and the servers where that did not
// work; those stay recorded as on.
func (a *Auth) turnOffMade(ctx context.Context, userID int64, hash string) (done int, failed []string, err error) {
	failed = []string{}
	made, err := madeAccounts(ctx, a.s.Read(), userID, hash)
	if err != nil {
		return 0, failed, err
	}
	names := a.mediaServerNames(ctx)
	plex, err := a.invitePlexServers(ctx)
	if err != nil {
		return 0, failed, err
	}
	for _, m := range made {
		var err error
		switch {
		case names[m.Server] == "":
			err = errors.New("the server is not connected")
		case slices.ContainsFunc(plex, func(p LinkServer) bool { return p.ID == m.Server }):
			err = a.plexUnshare(ctx, m.Server, m.ExtID)
		case a.media.TurnOff == nil:
			err = errors.New("accounts can't be turned off here")
		default:
			err = a.media.TurnOff(ctx, m.Server, m.ExtID)
		}
		if err == nil {
			err = a.s.WriteCore(ctx, func(tx *sql.Tx) error {
				return markAccountOff(ctx, tx, m.UserID, m.Server, database.FormatTime(a.now()))
			})
		}
		if err != nil {
			name := names[m.Server]
			if name == "" {
				name = "#" + strconv.FormatInt(m.Server, 10)
			}
			log.Printf("auth: turning off the media account of user %d on %s: %v", m.UserID, name, err)
			if !slices.Contains(failed, name) {
				failed = append(failed, name)
			}
			continue
		}
		done++
	}
	if done > 0 {
		log.Printf("auth: turned off %d media server accounts made by invites", done)
	}
	return done, failed, nil
}

// turnOffBeforeRemoving turns the accounts off while the person or link that
// remembers them is still there, so a failure leaves something to try again
// from. It has answered when ok is false.
func (a *Auth) turnOffBeforeRemoving(w http.ResponseWriter, r *http.Request, userID int64, hash string) (done int, ok bool) {
	done, failed, err := a.turnOffMade(r.Context(), userID, hash)
	if err != nil {
		serverError(w, "invite accounts", err)
		return done, false
	}
	if len(failed) > 0 {
		fail(w, http.StatusBadGateway, fmt.Sprintf("the account on %s could not be turned off; try again, or remove without turning it off", strings.Join(failed, ", ")))
		return done, false
	}
	return done, true
}

package accounts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"unicode"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

var errIdentityLinked = errors.New("this identity is already linked to another account")

type ssoProofKey struct{}

// mediaIDKey carries the Jellyfin user id a trusted proxy vouched for, so
// the same write that finds or makes the person can tie it to them.
type mediaIDKey struct{}

// mediaNoteKey carries a *mediaNote the sign-in fills when it ties a proxy
// name to a Jellyfin id, so the caller can put it on the audit trail.
type mediaNoteKey struct{}

// mediaNote says which person a sign-in tied a Jellyfin id or a proxy name to.
type mediaNote struct {
	userID  int64
	summary string
	action  string
}

type ssoLinkProof struct {
	hash, family string
	userID       int64
}

func (a *Auth) ssoLinkIdentity(r *http.Request, kind, issuer, subject, display string, userID int64, family string) (int64, string, error) {
	cookie, err := sessionCookie(r)
	if err != nil || cookie.Value == "" || family == "" {
		return 0, "", errNotAllowed
	}
	proof := ssoLinkProof{hash: sum(cookie.Value), family: family, userID: userID}
	ctx := context.WithValue(r.Context(), ssoProofKey{}, proof)
	id, name, err := a.ssoIdentity(ctx, kind, issuer, subject, display, false, userID)
	if err == nil {
		// A linked identity signs in without the password, so the link is on the audit trail.
		a.accountEvent(r, userID, "sign_in_linked", byName(r)+" linked a "+kind+" sign-in ("+outsideName(display)+") to "+a.userName(ctx, userID),
			map[string]any{"provider": kind})
	}
	return id, name, err
}

// ssoIdentity makes the identity check and link/create one writer transaction.
func (a *Auth) ssoIdentity(ctx context.Context, kind, issuer, subject, display string, join bool, linkID int64) (int64, string, error) {
	return a.ssoIdentityWith(ctx, kind, issuer, subject, display, join, linkID, "")
}

// ssoIdentityRole is a sign-in that also sets the role from the person's
// groups; groupRole "" leaves it alone (see sso_groups.go).
func (a *Auth) ssoIdentityRole(ctx context.Context, kind, issuer, subject, display string, join bool, groupRole string) (int64, string, error) {
	return a.ssoIdentityWith(ctx, kind, issuer, subject, display, join, 0, groupRole)
}

func (a *Auth) ssoIdentityWith(ctx context.Context, kind, issuer, subject, display string, join bool, linkID int64, groupRole string) (int64, string, error) {
	if (kind != "oidc" && kind != "forward_auth") || issuer == "" || len(issuer) > 1000 || !ssoText(subject, 255) {
		return 0, "", errNotAllowed
	}
	var id int64
	var name string
	startPerms := a.newPeoplePerms(ctx) // read before the write, not inside it
	err := a.s.WriteCore(ctx, func(tx *sql.Tx) error {
		if linkID != 0 {
			proof, ok := ctx.Value(ssoProofKey{}).(ssoLinkProof)
			if !ok || proof.userID != linkID {
				return errNotAllowed
			}
			if err := a.linkSessionFreshTx(tx, proof); err != nil {
				return err
			}
		}
		owner, err := countActiveOwners(ctx, tx)
		if err != nil {
			return err
		}
		if owner != 1 {
			return errNotAllowed
		}
		var state string
		mediaID, _ := ctx.Value(mediaIDKey{}).(string)
		id, name, state, err = ssoLinkedUser(ctx, tx, kind, issuer, subject)
		if err == nil {
			if linkID != 0 && linkID != id {
				return errIdentityLinked
			}
			if state != "active" {
				return errDisabled
			}
			if mediaID != "" {
				// The name is known, but the Jellyfin id must fit it too: a
				// different Jellyfin user who now carries this name (after a
				// rename freed it) must not get the person's account.
				if ok, err := mediaIDFitsTx(ctx, tx, id, mediaID); err != nil {
					return err
				} else if !ok {
					log.Printf("auth: proxy sign-in for user %d sent a jellyfin id that belongs to someone else; refused", id)
					return errNotAllowed
				}
				linked, err := a.backfillMediaLinkTx(ctx, tx, id, mediaID, display)
				if err != nil {
					return err
				}
				if note, ok := ctx.Value(mediaNoteKey{}).(*mediaNote); ok && linked {
					*note = mediaNote{id, "Jellyfin id added to " + name + " from the proxy sign-in", "jellyfin_id_added"}
				}
			}
			if groupRole != "" {
				return a.applyGroupRoleTx(ctx, tx, id, groupRole)
			}
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if linkID != 0 {
			id = linkID
			if name, state, err = nameAndState(ctx, tx, id); err != nil {
				return err
			}
			if state != "active" {
				return errDisabled
			}
		} else if mid, ok := a.mediaLinkedTx(ctx, tx, mediaID); ok && join && mid.state == "active" {
			// The proxy name is new (a rename, or a first visit by the proxy)
			// but this Jellyfin account already belongs to a person: same
			// person, so they get no second account. Only when joining is on,
			// and only for a person with no proxy link yet: one who already
			// has a proxy link keeps it, so a proxy name that presents their
			// id cannot take the account over or lock them out.
			have, err := countSSOLinks(ctx, tx, mid.id, kind, issuer)
			if err != nil {
				return err
			}
			if have > 0 {
				log.Printf("auth: a new proxy name presented the jellyfin id of user %d, who already has a proxy link; refused", mid.id)
				return errNotAllowed
			}
			id, name, state = mid.id, mid.name, mid.state
			if note, ok := ctx.Value(mediaNoteKey{}).(*mediaNote); ok {
				*note = mediaNote{id, "proxy name " + outsideName(display) + " attached to " + name + " by their Jellyfin id", "sign_in_linked"}
			}
			log.Printf("auth: a new proxy name was attached to user %d by their jellyfin id", id)
		} else {
			if !join {
				return errNotAllowed
			}
			base := NewPersonName(display, kind+"-user", 50)
			for n := 1; ; n++ {
				name = base
				if n > 1 {
					name = fmt.Sprintf("%s-%d", base, n)
				}
				count, err := countUsersNamed(ctx, tx, name)
				if err != nil {
					return err
				}
				if count == 0 {
					break
				}
			}
			role := webserver.RoleMember
			if groupRole == webserver.RoleAdmin {
				role = webserver.RoleAdmin
			}
			perms := webserver.DefaultPerms(role)
			if role == webserver.RoleMember {
				perms = startPerms
			}
			id, err = insertUserTx(tx, &domain.User{Name: name, Role: role, State: "active", Perms: permsJSON(perms)}, domain.System)
			if err != nil {
				return err
			}
			// An id that belongs to a person who is not signed in yet (an
			// import still waiting) is not used: the proxy name gets its own
			// account, as it would without the header.
			if _, _, _, err := linkedUserRow(ctx, tx, ProviderJellyfin, mediaID); mediaID != "" && errors.Is(err, sql.ErrNoRows) {
				if err := insertUserLink(ctx, tx, id, ProviderJellyfin, mediaID, truncate(display, 200), database.FormatTime(a.now())); err != nil {
					return err
				}
			}
		}
		return insertSSOLink(ctx, tx, kind, issuer, subject, id, truncate(display, 200), database.FormatTime(a.now()))
	})
	return id, name, err
}

// applyGroupRoleTx changes the role only when the groups ask for another
// one, logs the change, and ends the person's sessions when it goes down.
func (a *Auth) applyGroupRoleTx(ctx context.Context, tx *sql.Tx, id int64, role string) error {
	if role != webserver.RoleAdmin && role != webserver.RoleMember {
		return nil
	}
	changed, err := setGroupRole(ctx, tx, id, role, permsJSON(webserver.DefaultPerms(role)), database.FormatTime(a.now()))
	if err != nil || !changed {
		return err
	}
	log.Printf("auth: user %d role set to %s by sign-in groups", id, role)
	if role == webserver.RoleMember {
		// Lowered: other devices keep no admin session. The session for
		// this sign-in is made after this write.
		return deleteSessionsOf(ctx, tx, id)
	}
	return nil
}

func ssoText(s string, limit int) bool {
	if s == "" || len(s) > limit || strings.TrimSpace(s) != s {
		return false
	}
	for _, c := range s {
		if unicode.IsControl(c) {
			return false
		}
	}
	return true
}

// linkSessionFreshTx re-reads, inside the write that makes a link, the session
// that asked for it: still there (a password change or reset deletes it), the
// person active, signed in with the local password under 10 minutes ago (or,
// for a person with no password, with Plex, Jellyfin or Emby under 10 minutes
// ago, as RecentLocal allows), and within the idle and absolute limits.
// Otherwise errNotAllowed.
func (a *Auth) linkSessionFreshTx(tx *sql.Tx, proof ssoLinkProof) error {
	return a.linkSessionCheckTx(tx, proof, false)
}

// mediaLinkSessionFreshTx is linkSessionFreshTx for linking a Plex, Jellyfin
// or Emby account: during first-run setup the setup session counts as checked.
func (a *Auth) mediaLinkSessionFreshTx(tx *sql.Tx, proof ssoLinkProof) error {
	return a.linkSessionCheckTx(tx, proof, true)
}

func (a *Auth) linkSessionCheckTx(tx *sql.Tx, proof ssoLinkProof, setupCounts bool) error {
	ctx := context.Background()
	local, method, created, seen, expires, err := sessionProof(ctx, tx, proof.hash, proof.family, proof.userID)
	if err != nil {
		return errNotAllowed
	}
	now, authenticated := a.now(), parseTime(local)
	switch method {
	case AuthMethodLocalPassword, AuthMethodLocalSetup:
	case ProviderPlex, ProviderJellyfin, ProviderEmby, ProviderSilo:
		if has, err := hasPassword(ctx, tx, proof.userID); err != nil || has {
			return errNotAllowed
		}
		authenticated = parseTime(created)
	default:
		return errNotAllowed
	}
	// During first-run setup the setup session counts as checked (no re-check
	// during setup), capped like SetupRecent: same rule as the setup routes.
	setupWindow := setupCounts && strings.HasPrefix(proof.family, setupFamily) && database.SettingOr(ctx, tx, settingsGroup, settingFirstRunDone, "") != "1" &&
		!parseTime(created).IsZero() && now.Sub(parseTime(created)) < setupRecentFor
	if !setupWindow && (authenticated.IsZero() || authenticated.After(now) || now.Sub(authenticated) >= localRecentFor) ||
		!now.Before(parseTime(expires)) || now.Sub(parseTime(seen)) >= IdleTimeout || now.Sub(parseTime(created)) >= AbsoluteTimeout {
		return errNotAllowed
	}
	return nil
}

type mediaPerson struct {
	id          int64
	name, state string
}

// mediaLinkedTx is the person already linked to this Jellyfin user id.
func (a *Auth) mediaLinkedTx(ctx context.Context, tx *sql.Tx, mediaID string) (mediaPerson, bool) {
	if mediaID == "" {
		return mediaPerson{}, false
	}
	id, name, state, err := linkedUserRow(ctx, tx, ProviderJellyfin, mediaID)
	return mediaPerson{id, name, state}, err == nil
}

// backfillMediaLinkTx ties a Jellyfin user id to a person who came in through
// the proxy before the id was sent, unless they already have a Jellyfin link
// or the id belongs to someone else; then both are left alone and it is logged.
// It says whether a link was made.
func (a *Auth) backfillMediaLinkTx(ctx context.Context, tx *sql.Tx, userID int64, mediaID, display string) (bool, error) {
	if owner, _, _, err := linkedUserRow(ctx, tx, ProviderJellyfin, mediaID); err == nil {
		if owner != userID {
			log.Printf("auth: jellyfin id of proxy sign-in for user %d is already linked to user %d; left alone", userID, owner)
		}
		return false, nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	if has, err := countUserLinksOf(ctx, tx, userID, ProviderJellyfin); err != nil || has > 0 {
		return false, err
	}
	if err := insertUserLink(ctx, tx, userID, ProviderJellyfin, mediaID, truncate(display, 200), database.FormatTime(a.now())); err != nil {
		return false, err
	}
	log.Printf("auth: jellyfin id added to user %d from the proxy sign-in", userID)
	return true, nil
}

// mediaIDFitsTx says whether a Jellyfin id can belong to this person: it is
// not linked to anyone else, and the person has no Jellyfin link with a
// different id.
func mediaIDFitsTx(ctx context.Context, tx *sql.Tx, userID int64, mediaID string) (bool, error) {
	owner, err := userOfNormalLink(ctx, tx, ProviderJellyfin, mediaID)
	if err == nil {
		return owner == userID, nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	other, err := countOtherNormalLinks(ctx, tx, userID, ProviderJellyfin, mediaID)
	return other == 0, err
}

// normalJellyfinID is a Jellyfin user id as Jellyfin stores it: 32 lowercase
// hex characters, no dashes. ok is false for anything that cannot be one.
func normalJellyfinID(s string) (string, bool) {
	s = strings.ToLower(s)
	// Dashes only where a UUID has them: 8-4-4-4-12.
	if len(s) == 36 {
		for i, c := range s {
			if (i == 8 || i == 13 || i == 18 || i == 23) != (c == '-') {
				return "", false
			}
		}
		s = strings.ReplaceAll(s, "-", "")
	}
	if len(s) != 32 {
		return "", false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return "", false
		}
	}
	return s, true
}

package accounts

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/startup"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

func (a *Auth) login(w http.ResponseWriter, r *http.Request) {
	c, ok := readCreds(w, r)
	if !ok {
		return
	}
	if len(c.Name) > 64 { // no account has a longer name; keeps the back-off map small
		fail(w, http.StatusUnauthorized, "wrong name or password")
		return
	}
	ipKey, altKey, sure := a.signInKeys(r)
	userKey := "name:" + strings.ToLower(c.Name)
	// Check and reserve in one locked step: the attempt counts as failed up
	// front and is cleared on success, so parallel attempts cannot slip past.
	var marks []failMark
	a.mu.Lock()
	wait := max(a.signInWait(ipKey, userKey, sure), a.altWait(altKey))
	if wait == 0 {
		marks = a.markFails(ipKey, altKey)
		a.noteFail(ipKey, altKey, userKey)
	}
	a.mu.Unlock()
	if wait > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		fail(w, http.StatusTooManyRequests, "too many failed sign-ins; wait a little and try again")
		return
	}
	select {
	case a.checks <- struct{}{}:
		defer func() { <-a.checks }()
	case <-r.Context().Done():
		return
	}
	// One lookup in every case (no extra query on a failure path), so the
	// time taken does not tell an unknown name from a turned-off member.
	id, name, hash, state, err := loginRow(r.Context(), a.s.Read(), c.Name)
	known := err == nil // a typed name that is no user may be a password typed in the wrong box
	turnedOff := known && state != "active"
	if turnedOff {
		err = errDisabled
	}
	if err != nil || hash == "" {
		// Same work whether the name is unknown or has no password (people
		// who sign in only through Plex, Jellyfin or Emby).
		hash = a.dummy
		err = errors.Join(err, errNoLocalSignIn)
	}
	good := CheckPassword(hash, c.Password) && err == nil
	if !good {
		log.Printf("auth: failed sign-in from %s", r.RemoteAddr)
		// A turned-off member keeps their name; a name that is no member stays
		// "unknown name" (it may be a password typed in the wrong box).
		who, how := unknownName, "password"
		if known {
			who = name
		}
		if turnedOff {
			how = "turned off"
		}
		a.failedEvent(r, who, how)
		fail(w, http.StatusUnauthorized, "wrong name or password")
		return
	}
	a.mu.Lock()
	a.undoFailLocked(marks) // only this attempt's address count; others' failures there stay
	delete(a.fails, userKey)
	a.mu.Unlock()
	a.passedPlace(w, r, id, name, AuthMethodLocalPassword, place{ipKey, userKey, sure})
}

func (a *Auth) setCookie(w http.ResponseWriter, r *http.Request, value string, maxAge int) {
	name := cookieNameFor(r)
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode,
		Secure: a.behindHTTPS(r), MaxAge: maxAge})
	// A session from before the per-port name is cleared when this one is set or ended.
	if name != CookieName {
		if _, err := r.Cookie(CookieName); err == nil {
			http.SetCookie(w, &http.Cookie{Name: CookieName, Value: "", Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode,
				Secure: a.behindHTTPS(r), MaxAge: -1})
		}
	}
}

// cookieNameFor is the session cookie's name for this address. Browsers keep
// cookies per host, not per port, so two HolyArrs on one machine (a test copy
// beside the real one) would overwrite each other's sign-in; an address with a
// port gets its own name. Behind a proxy with no port the plain name stays.
func cookieNameFor(r *http.Request) string {
	if _, p, err := net.SplitHostPort(r.Host); err == nil && p != "" {
		return CookieName + "_" + p
	}
	return CookieName
}

// sessionCookie is the session cookie this request signed in with: the one
// the auth middleware matched to a live session, else the first candidate.
func sessionCookie(r *http.Request) (*http.Cookie, error) {
	if v, ok := r.Context().Value(pickedCookieKey{}).(string); ok {
		return &http.Cookie{Name: cookieNameFor(r), Value: v}, nil
	}
	if cs := sessionCookies(r); len(cs) > 0 {
		return cs[0], nil
	}
	return nil, http.ErrNoCookie
}

type pickedCookieKey struct{}

// maxSessionCookies bounds how many same-named cookies one request may make
// us look up.
const maxSessionCookies = 4

// sessionCookies lists the request's session cookies, best first: this
// address's name, the plain name a sign-in from before the per-port name
// left, then any of ours from another address. A browser can hold several of
// one name (an old one for the parent domain, or on a longer path) and sends
// them all; only one may still be live (#1350).
func sessionCookies(r *http.Request) []*http.Cookie {
	var first, plain, other []*http.Cookie
	own := cookieNameFor(r)
	for _, ck := range r.Cookies() {
		switch {
		case ck.Value == "":
		case ck.Name == own:
			first = append(first, ck)
		case ck.Name == CookieName:
			plain = append(plain, ck)
		case strings.HasPrefix(ck.Name, CookieName+"_"):
			other = append(other, ck)
		}
	}
	out := append(append(first, plain...), other...)
	if len(out) > maxSessionCookies {
		out = out[:maxSessionCookies]
	}
	return out
}

// withPickedCookie keeps the matched session cookie for the rest of the request.
func withPickedCookie(r *http.Request, v string) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), pickedCookieKey{}, v))
}

// startSession drops the session the request came with (so a planted id
// never survives a sign-in) and starts a fresh one.
func (a *Auth) startSession(w http.ResponseWriter, r *http.Request, userID int64, name string, code int) {
	a.startSessionAs(w, r, userID, name, code, AuthMethodLocalSetup)
}

// startSessionAs starts a fresh session with its authentication method. If
// the request presents an existing session, its complete rotation family is
// deleted before the replacement is made.
func (a *Auth) startSessionAs(w http.ResponseWriter, r *http.Request, userID int64, name string, code int, method string) {
	family := newFamily()
	// While first-run setup is open, the owner who has no password and signs in
	// again through Plex, Jellyfin or Emby stays in the setup session's standing,
	// so a long Import review is not refused after ten minutes.
	if a.setupOwnerOutside(r.Context(), userID, method) {
		family = setupFamily + family
	}
	a.startSessionIn(w, r, userID, name, code, method, family)
}

// setupOwnerOutside says whether this sign-in is the first-run owner, with no
// password, coming back through a media server before the wizard is finished.
func (a *Auth) setupOwnerOutside(ctx context.Context, userID int64, method string) bool {
	switch method {
	case ProviderPlex, ProviderJellyfin, ProviderEmby, ProviderSilo:
	default:
		return false
	}
	if role, err := roleOfUser(ctx, a.s.Read(), userID); err != nil || role != webserver.RoleOwner {
		return false
	}
	if has, err := hasPassword(ctx, a.s.Read(), userID); err != nil || has {
		return false
	}
	return database.SettingOr(ctx, a.s.Read(), settingsGroup, settingFirstRunDone, "") != "1"
}

// startSetupSession starts the session first-run owner setup hands out; its
// family marks it for SetupRecent (see setupRecentFor).
func (a *Auth) startSetupSession(w http.ResponseWriter, r *http.Request, userID int64, name string, code int, method string) {
	a.startSessionIn(w, r, userID, name, code, method, setupFamily+newFamily())
}

func (a *Auth) startSessionIn(w http.ResponseWriter, r *http.Request, userID int64, name string, code int, method, family string) {
	now := a.now()
	tok, csrf := token(32), token(32)
	err := a.s.WriteCore(r.Context(), func(tx *sql.Tx) error {
		for _, ck := range sessionCookies(r) {
			if err := deletePresentedFamily(tx, ck.Value); err != nil {
				return err
			}
		}
		t := database.FormatTime(now)
		localAt := ""
		if method == AuthMethodLocalPassword || method == AuthMethodLocalSetup {
			localAt = t
		}
		// An OIDC sign-in the provider really re-checked keeps its sign-in time.
		if at, ok := outsideProofFrom(r.Context()); ok && method == "oidc" {
			localAt = database.FormatTime(at)
		}
		return insertSession(r.Context(), tx, sum(tok), userID, csrf, t, database.FormatTime(now.Add(AbsoluteTimeout)),
			truncate(r.UserAgent(), 200), family, method, localAt)
	})
	if err != nil {
		log.Printf("auth: session: %v", err)
		fail(w, http.StatusInternalServerError, "something went wrong; see the log")
		return
	}
	a.setCookie(w, r, tok, int(AbsoluteTimeout.Seconds()))
	a.event(r, domain.Actor{Kind: "user", ID: userID}, "signed_in", name+" signed in", map[string]any{"name": name, "method": method})
	writeJSON(w, code, map[string]string{"name": name, "csrf": csrf})
}

// session checks the cookie, ends idle or old sessions, and rotates the id
// once an hour while the session is used.
func (a *Auth) session(w http.ResponseWriter, r *http.Request) (webserver.Caller, bool) {
	who, _, ok := a.sessionPick(w, r)
	return who, ok
}

// sessionPick is session that also gives the cookie value it matched, so the
// rest of the request reads that same cookie (withPickedCookie).
func (a *Auth) sessionPick(w http.ResponseWriter, r *http.Request) (webserver.Caller, string, bool) {
	var (
		ck  *http.Cookie
		who webserver.Caller
		row sessionRow
		err error = http.ErrNoCookie
	)
	now := a.now()
	ended := false
	// The first cookie with a live session wins; a dead one sent ahead of it
	// no longer bounces every sign-in (#1350). Ended sessions found on the
	// way are removed, and the cookie is cleared only when none is live.
	for _, c := range sessionCookies(r) {
		who = webserver.Caller{}
		if row, err = sessionBy(r.Context(), a.s.Read(), sum(c.Value), &who); err != nil {
			continue
		}
		if !now.Before(parseTime(row.expires)) || now.Sub(parseTime(row.seen)) > IdleTimeout {
			_ = a.s.WriteCore(r.Context(), func(tx *sql.Tx) error {
				return deleteSession(r.Context(), tx, sum(c.Value))
			})
			ended, err = true, http.ErrNoCookie
			continue
		}
		ck = c
		break
	}
	if err != nil {
		if ended {
			a.setCookie(w, r, "", -1)
		}
		return webserver.Caller{}, "", false
	}
	h := sum(ck.Value)
	created, rotated, seen, localAuthAt, family := row.created, row.rotated, row.seen, row.localAuthAt, row.family
	a.fill(&who, row.perms)
	localAt := parseTime(localAuthAt)
	localMethod := who.AuthMethod == AuthMethodLocalPassword || who.AuthMethod == AuthMethodLocalSetup
	who.LocalRecent = localMethod && !localAt.IsZero() && !localAt.After(now) && now.Sub(localAt) < localRecentFor
	switch who.AuthMethod {
	case ProviderPlex, ProviderJellyfin, ProviderEmby, ProviderSilo:
		at := parseTime(created)
		who.OutsideRecent = !at.IsZero() && !at.After(now) && now.Sub(at) < localRecentFor
	case "oidc":
		// Only a sign-in the provider really re-checked has a time on record.
		who.OutsideRecent = oidcFreshEnough(localAt, now)
	}
	if strings.HasPrefix(family, setupFamily) {
		at := parseTime(created)
		who.SetupRecent = !at.IsZero() && !at.After(now) && now.Sub(at) < setupRecentFor
	}
	who.Via = "session"
	t := database.FormatTime(now)
	switch {
	case now.Sub(parseTime(rotated)) > RotateEvery:
		tok := token(32)
		abs := parseTime(created).Add(AbsoluteTimeout)
		err := a.s.WriteCore(r.Context(), func(tx *sql.Tx) error {
			if err := copySessionRotated(r.Context(), tx, sum(tok), t, database.FormatTime(abs), h); err != nil {
				return err
			}
			// The old id lives on briefly for requests already in flight.
			grace := now.Add(rotateGrace)
			if grace.After(abs) {
				grace = abs
			}
			return retireSession(r.Context(), tx, database.FormatTime(grace), t, h)
		})
		if err == nil {
			a.setCookie(w, r, tok, int(abs.Sub(now).Seconds()))
		}
	case now.Sub(parseTime(seen)) > touchEvery:
		_ = a.s.WriteCore(r.Context(), func(tx *sql.Tx) error {
			return touchSession(r.Context(), tx, t, h)
		})
	}
	return who, ck.Value, true
}

func (a *Auth) logout(w http.ResponseWriter, r *http.Request) {
	if who, ok := webserver.From(r.Context()); ok && who.UserID != 0 {
		a.event(r, webserver.Actor(r.Context()), "signed_out", who.Name+" signed out", map[string]any{"name": who.Name})
	}
	if ck, err := sessionCookie(r); err == nil {
		_ = a.s.WriteCore(r.Context(), func(tx *sql.Tx) error {
			return deletePresentedFamily(tx, ck.Value)
		})
	}
	a.setCookie(w, r, "", -1)
	// The browser drops what it kept for this person, such as Explore rows.
	w.Header().Set("Clear-Site-Data", `"cache"`)
	w.WriteHeader(http.StatusNoContent)
}

func (a *Auth) me(w http.ResponseWriter, r *http.Request) {
	who, _ := webserver.From(r.Context())
	// People who joined through a media server have no password until they set one.
	hasPw := true
	if has, err := hasPassword(r.Context(), a.s.Read(), who.UserID); err == nil {
		hasPw = has
	}
	// The owner stays in the first-run wizard until it is finished.
	setupOpen, setupSkipped := false, false
	if who.Role == webserver.RoleOwner {
		setupOpen = database.SettingOr(r.Context(), a.s.Read(), settingsGroup, settingFirstRunDone, "") != "1"
		setupSkipped = !setupOpen && database.SettingOr(r.Context(), a.s.Read(), settingsGroup, settingFirstRunSkipped, "") == "1" && !a.setupCardHidden.Load()
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": who.UserID, "name": who.Name, "via": who.Via, "csrf": who.CSRF, "role": who.Role,
		"perms": who.Effective(), "two_factor": who.TwoFactor, "must_two_factor": who.MustTwoFactor, "auth_method": who.AuthMethod,
		"local_recent": who.LocalRecent, "outside_recent": who.OutsideRecent, "setup_recent": who.SetupRecent, "recent_proof": RecentLocal(r), "setup_open": setupOpen, "setup_skipped": setupSkipped, "has_password": hasPw,
		"avatar": a.avatarOf(r.Context(), who.UserID), "safe_mode": a.safeMode, "held": startup.FeaturesOff(), "max_rating": who.MaxRating, "rating_country": countryOr(who.RatingCountry),
		"views": a.viewsOf(r.Context(), who.UserID), "opens_on": a.opensOnOf(r.Context(), who.UserID), "hands_off": parts.HandsOff(r.Context(), a.s.Read()),
		"custom_css": a.customCSS(r.Context()) != ""})
}

type outsideProofKey struct{}

// withOutsideProof carries the provider's checked sign-in time to the session
// an OIDC sign-in starts.
func withOutsideProof(ctx context.Context, at time.Time) context.Context {
	return context.WithValue(ctx, outsideProofKey{}, at)
}

func outsideProofFrom(ctx context.Context) (time.Time, bool) {
	at, ok := ctx.Value(outsideProofKey{}).(time.Time)
	return at, ok && !at.IsZero()
}

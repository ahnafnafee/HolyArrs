package accounts

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
)

// mediaMe is the Jellyfin, Emby or Silo account a name and password belong to.
type mediaMe struct {
	ID, Name string
	// Limited is set when the server limits what this person may watch.
	Limited bool
}

func (a *Auth) mediaServerLogin(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	v, ok := a.mediaWay(w, r, kind)
	if !ok {
		return
	}
	got, pl, ok := a.checkMediaServer(w, r, kind, v)
	if !ok {
		return
	}
	id, name, err := a.linkedUser(r.Context(), kind, got.ID, got.Name, allowed(v, got.Name), got.Limited, nil)
	a.outsideDone(w, r, kind, id, name, err, pl)
}

// mediaWay is the Jellyfin or Emby sign-in way, or false after answering
// 404 when there is no such way or it is off.
func (a *Auth) mediaWay(w http.ResponseWriter, r *http.Request, kind string) (WayView, bool) {
	if !serverWay(kind) {
		fail(w, http.StatusNotFound, "no such sign-in way")
		return WayView{}, false
	}
	v := a.way(r.Context(), kind)
	if !v.On || v.URL == "" {
		fail(w, http.StatusNotFound, "sign-in with "+kind+" is off")
		return v, false
	}
	return v, true
}

// checkMediaServer checks the name and password in the request against the
// owner's Jellyfin or Emby server, with the sign-in limits. It returns the
// account and the place to record, or false after answering.
func (a *Auth) checkMediaServer(w http.ResponseWriter, r *http.Request, kind string, v WayView) (mediaMe, place, bool) {
	ctx := r.Context()
	c, ok := readCreds(w, r)
	if !ok {
		return mediaMe{}, place{}, false
	}
	if c.Name == "" || len(c.Name) > 128 || len(c.Password) > MaxPassword {
		fail(w, http.StatusBadRequest, "give your "+kind+" name and password")
		return mediaMe{}, place{}, false
	}
	ipKey, altKey, sure := a.signInKeys(r)
	userKey := "name:" + kind + ":" + strings.ToLower(c.Name)
	var marks []failMark
	a.mu.Lock()
	wait := max(a.signInWait(ipKey, userKey, sure), a.altWait(altKey))
	if wait == 0 {
		marks = a.markFails(ipKey, altKey, userKey)
		a.noteFail(ipKey, altKey, userKey)
	}
	a.mu.Unlock()
	// Only an attempt the server could not check is taken back: no answer
	// at all, or a proxy saying the server behind it is down (502, 503,
	// 504). Any other answer counts, so a server that turns down wrong
	// passwords with an odd status is still limited. A client that hung up
	// mid-check keeps its count, so hanging up skips no wait.
	undo := func(code int) {
		down := code == 0 || code == http.StatusBadGateway || code == http.StatusServiceUnavailable || code == http.StatusGatewayTimeout
		if down && ctx.Err() == nil {
			a.undoFail(marks)
		}
	}
	if wait > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		fail(w, http.StatusTooManyRequests, "too many failed sign-ins; wait a little and try again")
		return mediaMe{}, place{}, false
	}
	ans, err := a.askServer(ctx, kind, v.URL, c.Name, c.Password)
	code, refusal := ans.code, ans.refusal
	if err != nil {
		undo(code)
		log.Printf("auth: %s sign-in: %v", kind, err)
		fail(w, http.StatusBadGateway, "the "+kind+" server did not answer; ask the owner")
		return mediaMe{}, place{}, false
	}
	// A turned-off account is not a wrong password, so the try is taken back
	// from the name; it still counts at the address, so guessing stays limited.
	byName := []failMark{marks[len(marks)-1]}
	if serverOff(kind, code, refusal) {
		a.undoFail(byName)
		a.failedEvent(r, a.linkedName(ctx, kind, "", c.Name), kind+" turned off")
		fail(w, http.StatusForbidden, mediaOffLine(kind))
		return mediaMe{}, place{}, false
	}
	if serverRefused(kind, code, refusal) {
		// The server refused without saying why (Jellyfin's remote access,
		// a turned-off account, a time limit): not a wrong password either.
		a.undoFail(byName)
		a.failedEvent(r, a.linkedName(ctx, kind, "", c.Name), kind+" refused")
		fail(w, http.StatusForbidden, mediaRefusedLine(kind))
		return mediaMe{}, place{}, false
	}
	if code == http.StatusForbidden {
		// A 403 page from a proxy or firewall in front of the server: the
		// try still counts, but it is not a wrong password.
		log.Printf("auth: %s sign-in from %s: 403 from something in front of the server", kind, r.RemoteAddr)
		a.failedEvent(r, a.linkedName(ctx, kind, "", c.Name), kind)
		fail(w, http.StatusForbidden, mediaRefusedLine(kind))
		return mediaMe{}, place{}, false
	}
	if code/100 == 4 {
		log.Printf("auth: failed %s sign-in from %s", kind, r.RemoteAddr)
		a.failedEvent(r, a.linkedName(ctx, kind, "", c.Name), kind)
		fail(w, http.StatusUnauthorized, "wrong name or password")
		return mediaMe{}, place{}, false
	}
	if code/100 != 2 || ans.id == "" {
		undo(code)
		log.Printf("auth: %s sign-in: status %d", kind, code)
		fail(w, http.StatusBadGateway, "the "+kind+" server gave an odd answer; ask the owner")
		return mediaMe{}, place{}, false
	}
	if ans.end != nil {
		// HolyArrs does not keep the server's token: end that session now.
		ans.end(context.WithoutCancel(ctx))
	}
	if ans.disabled {
		a.undoFail(byName)
		a.failedEvent(r, a.linkedName(ctx, kind, ans.id, ans.name), kind+" turned off")
		fail(w, http.StatusForbidden, mediaOffLine(kind))
		return mediaMe{}, place{}, false
	}
	a.mu.Lock()
	a.undoFailLocked(marks[:2]) // this attempt's address counts only (ipKey, altKey)
	delete(a.fails, userKey)
	a.mu.Unlock()
	extID := ans.id
	if n, ok := normalJellyfinID(extID); ok && kind == ProviderJellyfin {
		extID = n // the same form the trusted proxy's id is compared in
	}
	return mediaMe{ID: extID, Name: ans.name, Limited: ans.limited}, place{ipKey, userKey, sure}, true
}

// serverAnswer is a media server's answer to a name and password: who it
// is, or the status and body of a refusal. end, when set, ends the session
// the sign-in opened on the server.
type serverAnswer struct {
	code              int
	refusal           []byte
	id, name          string
	disabled, limited bool
	end               func(context.Context)
}

// askServer checks a name and password on the server at base.
func (a *Auth) askServer(ctx context.Context, kind, base, name, password string) (serverAnswer, error) {
	if kind == ProviderSilo {
		return a.askSilo(ctx, base, name, password)
	}
	authz := fmt.Sprintf(`MediaBrowser Client="%s", Device="%s", DeviceId="%s", Version="1"`, product, product, a.clientID(ctx))
	hdr := map[string]string{"Authorization": authz, "X-Emby-Authorization": authz}
	var got struct {
		User struct {
			ID     string `json:"Id"`
			Name   string `json:"Name"`
			Policy struct {
				IsDisabled bool `json:"IsDisabled"`
				// Set when the server limits what this person may watch.
				MaxParentalRating *int `json:"MaxParentalRating"`
			} `json:"Policy"`
		} `json:"User"`
		AccessToken string `json:"AccessToken"`
	}
	var ans serverAnswer
	code, err := a.serverFetch(ctx, http.MethodPost, base+"/Users/AuthenticateByName", hdr, map[string]string{"Username": name, "Pw": password}, keepRefusal{&got, &ans.refusal})
	ans.code = code
	if err != nil {
		return ans, err
	}
	ans.id, ans.name = got.User.ID, got.User.Name
	ans.disabled, ans.limited = got.User.Policy.IsDisabled, got.User.Policy.MaxParentalRating != nil
	if tok := got.AccessToken; tok != "" {
		ans.end = func(ctx context.Context) {
			lh := map[string]string{"Authorization": fmt.Sprintf("%s, Token=%q", authz, tok), "X-Emby-Token": tok}
			_, _ = a.serverFetch(ctx, http.MethodPost, base+"/Sessions/Logout", lh, nil, nil)
		}
	}
	return ans, nil
}

// serverOff says a refusal says in words that the account is turned off.
func serverOff(kind string, code int, body []byte) bool {
	if kind == ProviderSilo {
		return siloOff(code, body)
	}
	return mediaOff(code, body)
}

// serverRefused says a 403 is the server's own refusal, not a proxy's.
func serverRefused(kind string, code int, body []byte) bool {
	if kind == ProviderSilo {
		return siloRefused(code, body)
	}
	return mediaRefused(code, body)
}

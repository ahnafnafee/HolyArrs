package accounts

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strings"
)

// Silo checks names and passwords on its own API, at the address its web
// app answers on. The sign-in opens a session there that HolyArrs ends
// right away, the same as for Jellyfin and Emby.

// siloProblems starts the type of every refusal Silo itself sends.
const siloProblems = "https://siloserver.org/docs/api/v2/problems/"

// askSilo checks a name and password on the Silo at base.
func (a *Auth) askSilo(ctx context.Context, base, name, password string) (serverAnswer, error) {
	var got struct {
		AccessToken string `json:"access_token"`
		User        struct {
			ID       string `json:"id"`
			Username string `json:"username"`
		} `json:"user"`
	}
	var ans serverAnswer
	code, err := a.serverFetch(ctx, http.MethodPost, base+"/api/v2/auth/login", nil, map[string]string{"username": name, "password": password}, keepRefusal{&got, &ans.refusal})
	ans.code = code
	if err != nil {
		return ans, err
	}
	ans.id, ans.name = got.User.ID, got.User.Username
	if tok := got.AccessToken; tok != "" {
		ans.end = func(ctx context.Context) {
			_, _ = a.serverFetch(ctx, http.MethodPost, base+"/api/v2/auth/logout", map[string]string{"Authorization": "Bearer " + tok}, nil, nil)
		}
	}
	return ans, nil
}

// siloProblem is the type and detail of a refusal Silo sent itself; ok is
// false for anything else, such as a proxy's page.
func siloProblem(body []byte) (kind, detail string, ok bool) {
	var p struct {
		Type   string `json:"type"`
		Detail string `json:"detail"`
	}
	if json.Unmarshal(body, &p) != nil || !strings.HasPrefix(p.Type, siloProblems) {
		return "", "", false
	}
	return strings.TrimPrefix(p.Type, siloProblems), p.Detail, true
}

// siloOff says Silo refused because the account is turned off.
func siloOff(code int, body []byte) bool {
	if code != http.StatusForbidden {
		return false
	}
	kind, detail, ok := siloProblem(body)
	return ok && (kind == "account_disabled" || strings.Contains(strings.ToLower(detail), "account is disabled"))
}

// siloRefused says a 403 is Silo's own refusal (turned off, password
// sign-in off, a directory refusing the person), so it is not a wrong
// password. Any other 403 still counts against the name.
func siloRefused(code int, body []byte) bool {
	if code != http.StatusForbidden {
		return false
	}
	_, _, ok := siloProblem(body)
	return ok
}

// setupSiloSignIn checks the owner's Silo admin name and password during
// first-run setup ("Link your media servers"). An admin's sign-in makes
// HolyArrs a full-access key on Silo for the Connect step, as it does on
// Jellyfin and Emby; the sign-in session itself is ended right away.
func (a *Auth) setupSiloSignIn(w http.ResponseWriter, r *http.Request, addr, name, password string) (serverUser, bool) {
	ctx := r.Context()
	word := kindWord[ProviderSilo]
	var got struct {
		AccessToken string `json:"access_token"`
		User        struct {
			ID       string `json:"id"`
			Username string `json:"username"`
			Role     string `json:"role"`
		} `json:"user"`
	}
	// The address is typed by hand, so the call goes through the
	// address-test client, which refuses link-local and metadata addresses.
	var refusal []byte
	code, err := a.call(ctx, a.tester, http.MethodPost, addr+"/api/v2/auth/login", nil, map[string]string{"username": name, "password": password}, keepRefusal{&got, &refusal})
	notServer := "that address did not answer like " + word + "; check it and try again"
	switch {
	case err != nil && code == 0:
		log.Printf("auth: setup %s at %s: %v", ProviderSilo, addr, err)
		fail(w, http.StatusBadGateway, "could not reach "+addr+"; check the address and that the server is on")
		return serverUser{}, false
	case siloOff(code, refusal):
		fail(w, http.StatusForbidden, mediaOffLine(ProviderSilo))
		return serverUser{}, false
	case siloRefused(code, refusal):
		fail(w, http.StatusForbidden, mediaRefusedLine(ProviderSilo))
		return serverUser{}, false
	case code == http.StatusNotFound || code == http.StatusMethodNotAllowed || code == http.StatusForbidden || code/100 == 3:
		fail(w, http.StatusBadGateway, notServer)
		return serverUser{}, false
	case code/100 == 4 && !a.siloAt(ctx, addr, refusal):
		fail(w, http.StatusBadGateway, notServer)
		return serverUser{}, false
	case code/100 == 4:
		log.Printf("auth: failed %s first-run sign-in from %s", ProviderSilo, r.RemoteAddr)
		fail(w, http.StatusUnauthorized, "wrong name or password")
		return serverUser{}, false
	case err != nil || code/100 != 2 || got.User.ID == "":
		log.Printf("auth: setup %s at %s: status %d: %v", ProviderSilo, addr, code, err)
		fail(w, http.StatusBadGateway, notServer)
		return serverUser{}, false
	}
	admin := got.User.Role == "admin"
	if got.AccessToken != "" {
		bearer := map[string]string{"Authorization": "Bearer " + got.AccessToken}
		if admin {
			a.makeSiloSetupKey(context.WithoutCancel(ctx), addr, bearer)
		}
		_, _ = a.call(context.WithoutCancel(ctx), a.tester, http.MethodPost, addr+"/api/v2/auth/logout", bearer, nil, nil)
	}
	if !admin {
		fail(w, http.StatusForbidden, "Use an admin account on that server.")
		return serverUser{}, false
	}
	return serverUser{got.User.ID, got.User.Username}, true
}

// makeSiloSetupKey asks Silo for a key named after HolyArrs with the admin's
// fresh sign-in and keeps it. With no scopes the key has full access, which
// starting scans needs. Silo shows a key only in this answer. Any failure,
// such as a PIN-protected profile, just leaves no key, and the Connect step
// asks for one.
func (a *Auth) makeSiloSetupKey(ctx context.Context, addr string, bearer map[string]string) {
	var made struct {
		Key string `json:"key"`
	}
	if code, err := a.call(ctx, a.tester, http.MethodPost, addr+"/api/v2/api-keys", bearer, map[string]string{"label": product}, &made); err != nil || code/100 != 2 {
		log.Printf("auth: setup %s at %s: no key made: status %d: %v", ProviderSilo, addr, code, err)
		return
	}
	a.holdSetupKey(ProviderSilo, addr, made.Key)
}

// siloAt says the address is a Silo: its refusal is Silo's own, or its
// public info says so. Another app's 401 on the wrong port is not read as
// a wrong password.
func (a *Auth) siloAt(ctx context.Context, addr string, refusal []byte) bool {
	if _, _, ok := siloProblem(refusal); ok {
		return true
	}
	var si struct {
		APIMajor int `json:"api_major"`
	}
	code, err := a.call(ctx, a.tester, http.MethodGet, addr+"/api/v2/system/info", nil, nil, &si)
	return err == nil && code/100 == 2 && si.APIMajor == 2
}

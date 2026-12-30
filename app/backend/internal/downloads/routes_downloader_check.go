package downloads

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/doctor"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// DownloaderAttemptView is the deliberately small public form of an attempt.
// The opaque marker and diagnostic detail stay inside the Downloader manager.
type DownloaderAttemptView struct {
	ID           int64  `json:"id"`
	DownloaderID int64  `json:"downloader_id"`
	ReleaseID    int64  `json:"release_id"`
	SlotID       int64  `json:"slot_id"`
	State        string `json:"state"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
	ReleaseName  string `json:"release_name"`
}

func downloaderAttemptView(attempt Attempt) DownloaderAttemptView {
	return DownloaderAttemptView{
		ID: attempt.ID, DownloaderID: attempt.DownloaderID, ReleaseID: attempt.ReleaseID, SlotID: attempt.SlotID,
		State: string(attempt.State), CreatedAt: attempt.CreatedAt, UpdatedAt: attempt.UpdatedAt, ReleaseName: attempt.ReleaseName,
	}
}

// listDownloaderAttempts shows the durable send journal without its opaque
// reconciliation marker, Downloader address or internal error details.
func (a *Web) listDownloaderAttempts(w http.ResponseWriter, r *http.Request) {
	id, ok := idIn(w, r, "Downloader")
	if !ok {
		return
	}
	attempts, err := a.Manager().Attempts(r.Context(), id)
	if err != nil {
		downloaderError(w, err)
		return
	}
	// A Release name can give away a title the caller may not see, so anyone with
	// a hidden Library part or an age-rating limit gets none.
	who, _ := webserver.From(r.Context())
	limited := len(who.HiddenParts) > 0 || who.MaxRating != ""
	out := make([]DownloaderAttemptView, 0, len(attempts))
	for _, attempt := range attempts {
		if limited {
			attempt.ReleaseName = ""
		}
		out = append(out, downloaderAttemptView(attempt))
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"attempts": out})
}

// abandonDownloaderAttempt makes one uncertain send terminal. It never asks
// the Downloader to remove or cancel anything.
func (a *Web) abandonDownloaderAttempt(w http.ResponseWriter, r *http.Request) {
	downloaderID, ok := idIn(w, r, "Downloader")
	if !ok {
		return
	}
	attemptID, err := strconv.ParseInt(r.PathValue("attemptID"), 10, 64)
	if err != nil || attemptID < 1 {
		webserver.Fail(w, http.StatusNotFound, "no such send attempt")
		return
	}
	if err := a.Manager().AbandonAttempt(r.Context(), downloaderID, attemptID, actor(r)); err != nil {
		if errors.Is(err, database.ErrNotFound) || errors.Is(err, sql.ErrNoRows) {
			webserver.Fail(w, http.StatusNotFound, "no such send attempt")
			return
		}
		downloaderError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// explainDownloader says a failed test in plain words. The error never
// holds a key: adapters strip addresses from network errors.
// A known cause gets the doctor's line, the same for every kind of app; the
// two qBittorrent sign-in refusals keep their own, which say more.
func explainDownloader(err error, rawURL string, allowLocal bool) (doctor.Cause, string) {
	switch {
	case errors.Is(err, ErrQbitBanned):
		return doctor.Auth, "qBittorrent has banned this address after too many wrong passwords. Wait for the ban to end (an hour by default), check the password, then test again."
	case errors.Is(err, ErrQbitKeyRefused):
		return doctor.Auth, "qBittorrent turned down the API key. Check the key; the API key needs qBittorrent 5.2 or newer, so on an older qBittorrent sign in with user name and password instead."
	case errors.Is(err, ErrQbitSignInNeeded):
		return doctor.Auth, "qBittorrent asks for a sign-in. Add its API key or user name and password, or let HolyArrs' address in under Options > Web UI > Bypass authentication."
	case errors.Is(err, ErrAuth):
		return doctor.Auth, doctor.Line(doctor.Auth)
	case errors.Is(err, ErrNoCategory):
		return doctor.Category, doctor.CategoryLine(categoryInError(err))
	case errors.Is(err, outbound.ErrMetadataRefused):
		return doctor.Blocked, "That address is a cloud metadata address, which HolyArrs never connects to."
	case errors.Is(err, outbound.ErrAddressRefused):
		return doctor.Blocked, doctor.Line(doctor.Blocked)
	}
	if c := secondLook(err, rawURL, allowLocal); c != doctor.Unknown {
		if line := doctor.NameLine(c, rawURL, probeDial(allowLocal)); line != "" {
			return c, line
		}
		return c, doctor.Line(c)
	}
	// The raw error (addresses, Go words) stays in the log.
	return doctor.Unknown, "It did not answer the last check. The log has the details."
}

// categoryInError is the category named at the end of a missing-category
// error, "(name)", or "".
func categoryInError(err error) string {
	if msg := err.Error(); strings.HasSuffix(msg, ")") {
		if i := strings.LastIndex(msg, " ("); i >= 0 {
			return msg[i+2 : len(msg)-1]
		}
	}
	return ""
}

// mayKeepSaveRoot says whether a test may store the save root. Like an edit,
// that takes a browser session or an API key (no sign-in is for tests).
func mayKeepSaveRoot(r *http.Request) bool {
	_, signedIn := webserver.From(r.Context())
	return !signedIn || webserver.Strong(r.Context())
}

// TestDownloader asks a saved Downloader for its version and says the
// result in plain words. A working answer ends a rest. With a body, it tests
// those values instead and saves nothing.
func (a *Web) TestDownloader(w http.ResponseWriter, r *http.Request) {
	id, ok := idIn(w, r, "Downloader")
	if !ok {
		return
	}
	var d domain.Downloader
	if err := database.Get(r.Context(), a.Store.Read(), "downloaders", id, &d); err != nil || d.Removed {
		downloaderError(w, database.ErrNotFound)
		return
	}
	raw, ok := readTestBody(w, r)
	if !ok {
		return
	}
	if raw != nil {
		if !webserver.RequireStrong(w, r) { // sends a saved key, as an edit does
			return
		}
		a.testTyped(w, r, d, raw) // the Change form's values, not saved
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	m := a.Manager()
	m.Forget(id)
	start := time.Now()
	h, err := m.CheckNow(ctx, d)
	out := map[string]any{"ok": err == nil, "ms": time.Since(start).Milliseconds()}
	if err != nil {
		cause, text := explainDownloader(err, d.URL, d.AllowLocal)
		out["text"], out["cause"] = text, cause
		missingCategory(out, err, d)
		if cause != doctor.Unknown {
			m.noteCause(ctx, id, text) // Health then says what Test found.
		}
	} else {
		out["text"] = "It answered: " + d.Adapter + " " + h.Version + "."
		out["version"] = h.Version
		if h.Note != "" {
			out["text"] = out["text"].(string) + " " + h.Note
		}
		// A Downloader saved before it had a save root gets it on this test.
		if len(d.PathMap) == 0 && mayKeepSaveRoot(r) {
			if _, kept := m.LearnSaveRoot(ctx, d, actor(r)); len(kept) > 0 {
				out["text"] = out["text"].(string) + " HolyArrs reads its finished downloads from " + strings.Join(kept, ", ") + "."
				m.importUnreadAgain(ctx, id, actor(r))
			}
		}
	}
	_ = database.Get(r.Context(), a.Store.Read(), "downloaders", id, &d)
	out["health"] = HealthOf(d, time.Now())
	a.publishDownloader(d)
	webserver.WriteJSON(w, http.StatusOK, out)
}

// secondLook is the cause of err, with a second look at the address for one
// that has none or only timed out: a plain port that sits silent on a TLS
// hello times out, yet answers plain http.
func secondLook(err error, rawURL string, allowLocal bool) doctor.Cause {
	c := doctor.Of(err)
	if c == doctor.Timeout {
		if p := doctor.At(doctor.Unknown, err.Error(), rawURL, probeDial(allowLocal)); p != doctor.Unknown {
			return p
		}
		return c
	}
	return doctor.At(c, err.Error(), rawURL, probeDial(allowLocal))
}

// probeDial is the Downloader's own way out, for a second look at its address.
func probeDial(allowLocal bool) doctor.Dial {
	if allowLocal {
		return policyDial(outbound.NotMetadata)
	}
	return policyDial(outbound.PublicOnly)
}

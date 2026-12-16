package downloads

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

// PickRulesDetail is one Pick rule with its body and what uses it.
type PickRulesDetail struct {
	ID       int64                    `json:"id"`
	Name     string                   `json:"name"`
	Kinds    []string                 `json:"kinds"`
	Preset   bool                     `json:"preset"`
	Revision int                      `json:"revision"`
	Body     mediafiles.PickRulesBody `json:"body"`
	InUse    library.Use              `json:"in_use"`
	library.PickRulesFolders
}

func detailOfPickRules(p mediafiles.PickRules, u library.Use) PickRulesDetail {
	k := p.Kinds
	if k == nil {
		k = []string{}
	}
	return PickRulesDetail{ID: p.ID, Name: p.Name, Kinds: k, Preset: p.Preset, Revision: p.Revision, Body: p.Body, InUse: u}
}

// useWords says what uses a Pick rule, for a 409.
func useWords(u library.Use) string {
	var parts []string
	add := func(n int, one, many string) {
		switch {
		case n == 1:
			parts = append(parts, "1 "+one)
		case n > 1:
			parts = append(parts, fmt.Sprintf("%d %s", n, many))
		}
	}
	add(u.Versions, "Version", "Versions")
	add(u.LibraryFolders, "Library folder", "Library folders")
	add(u.OutsideLists, "Outside list", "Outside lists")
	add(u.Wishlist, "Request setting", "Request settings")
	add(u.TitleDefaults, "Movies and TV default", "Movies and TV defaults")
	switch len(parts) {
	case 0:
		return "nothing"
	case 1:
		return parts[0]
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}

func (h *Handlers) pickRulesID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		webserver.Fail(w, http.StatusBadRequest, "the Pick rules id must be a number")
		return 0, false
	}
	return id, true
}

// pickRulesError answers a refusal from the Pick rules editing calls.
func (h *Handlers) pickRulesError(w http.ResponseWriter, r *http.Request, id int64, err error) {
	var fe *mediafiles.FieldError
	switch {
	case errors.As(err, &fe):
		webserver.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": fe.Text, "field": fe.Field})
	case errors.Is(err, errReleasePolicyOwner):
		webserver.Fail(w, http.StatusForbidden, errReleasePolicyOwner.Error())
	case errors.Is(err, library.ErrBadFolder):
		webserver.Fail(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, database.ErrNotFound):
		webserver.Fail(w, http.StatusNotFound, "no such Pick rules")
	case errors.Is(err, library.ErrPickRulesName):
		webserver.WriteJSON(w, http.StatusConflict, map[string]string{"error": "Other Pick rules already have this name.", "field": "name"})
	case errors.Is(err, library.ErrPresetLocked):
		webserver.Fail(w, http.StatusConflict, "These are ready-made Pick rules: they keep their name and kinds and cannot be removed. Their rules may be changed, or make a copy.")
	case errors.Is(err, library.ErrPickRulesInUse):
		u, uerr := library.PickRulesUse(r.Context(), h.Store, id)
		if uerr != nil {
			webserver.Internal(w, "downloads", uerr)
			return
		}
		webserver.WriteJSON(w, http.StatusConflict, map[string]any{
			"error":  "These Pick rules are used by " + useWords(u) + ", so they cannot be removed, lose a kind in use, or switch between video and music.",
			"in_use": u})
	default:
		webserver.Internal(w, "downloads", err)
	}
}

func (h *Handlers) getPickRules(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pickRulesID(w, r)
	if !ok {
		return
	}
	var p mediafiles.PickRules
	if err := database.Get(r.Context(), h.Store.Read(), "pick_rules", id, &p); err != nil {
		h.pickRulesError(w, r, id, err)
		return
	}
	u, err := library.PickRulesUse(r.Context(), h.Store, id)
	if err != nil {
		webserver.Internal(w, "downloads", err)
		return
	}
	h.writePickRules(w, r, p, u)
}

// writePickRules answers one Pick rules with its folders.
func (h *Handlers) writePickRules(w http.ResponseWriter, r *http.Request, p mediafiles.PickRules, u library.Use) {
	folders, err := library.ReadPickRulesFolders(r.Context(), h.Store.Read())
	if err != nil {
		webserver.Internal(w, "downloads", err)
		return
	}
	d := detailOfPickRules(p, u)
	d.PickRulesFolders = folders[p.ID]
	webserver.WriteJSON(w, http.StatusOK, d)
}

var errReleasePolicyOwner = errors.New("only the owner, signed in with a session or an admin API key, can choose or change the release policy provider")

// mayChooseReleasePolicy says whether the request may set, change or clear
// the release policy provider: the owner by session or API key holding the
// admin scope. A plugin, the local-network skip and a request with no
// sign-in never may, whatever their scopes.
func mayChooseReleasePolicy(r *http.Request) bool {
	c, ok := webserver.From(r.Context())
	return ok && c.Role == webserver.RoleOwner && webserver.Strong(r.Context()) && c.HasScope(webserver.ScopeAdmin)
}

// decodePickRules reads a Pick rules body. It leaves in.ReleasePolicy nil
// (keep the stored provider) unless body.release_policy is named with a
// string; a JSON null counts as left out. The caller that checked the owner
// sets it.
func decodePickRules(w http.ResponseWriter, r *http.Request, in *library.PickRulesInput) (named *string, ok bool) {
	keys, ok := webserver.DecodeKeys(w, r, in, pickRulesHelp)
	if !ok {
		return nil, false
	}
	var body map[string]json.RawMessage
	if json.Unmarshal(keys["body"], &body) == nil {
		if v, has := body["release_policy"]; has && string(v) != "null" {
			s := in.Body.ReleasePolicy
			named = &s
		}
	}
	return named, true
}

const pickRulesHelp = `send {"name": "...", "kinds": ["movie"], "body": {...}}`

func (h *Handlers) addPickRules(w http.ResponseWriter, r *http.Request) {
	var in library.PickRulesInput
	named, ok := decodePickRules(w, r, &in)
	if !ok {
		return
	}
	if named != nil && *named != "" {
		if !mayChooseReleasePolicy(r) {
			h.pickRulesError(w, r, 0, errReleasePolicyOwner)
			return
		}
		in.ReleasePolicy = named
	}
	p, err := library.CreatePickRules(r.Context(), h.Store, in, webserver.ActorOr(r, database.Actor{Kind: "user", ID: 1}))
	if err != nil {
		h.pickRulesError(w, r, 0, err)
		return
	}
	d := detailOfPickRules(p, library.Use{})
	folders, err := library.ReadPickRulesFolders(r.Context(), h.Store.Read())
	if err != nil {
		webserver.Internal(w, "downloads", err)
		return
	}
	d.PickRulesFolders = folders[p.ID]
	webserver.WriteJSON(w, http.StatusCreated, d)
}

func (h *Handlers) editPickRules(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pickRulesID(w, r)
	if !ok {
		return
	}
	var in library.PickRulesInput
	named, ok := decodePickRules(w, r, &in)
	if !ok {
		return
	}
	if named != nil {
		var old mediafiles.PickRules
		if err := database.Get(r.Context(), h.Store.Read(), "pick_rules", id, &old); err != nil {
			h.pickRulesError(w, r, id, err)
			return
		}
		// Only a change needs the owner. The library keeps the stored
		// provider inside its write unless in.ReleasePolicy is set, so a
		// racing save cannot be overridden by this early read.
		if *named != old.Body.ReleasePolicy {
			if !mayChooseReleasePolicy(r) {
				h.pickRulesError(w, r, id, errReleasePolicyOwner)
				return
			}
			in.ReleasePolicy = named
		}
	}
	p, err := library.UpdatePickRules(r.Context(), h.Store, id, in, webserver.ActorOr(r, database.Actor{Kind: "user", ID: 1}))
	if err != nil {
		h.pickRulesError(w, r, id, err)
		return
	}
	h.recheckGoodEnough(r, p)
	u, err := library.PickRulesUse(r.Context(), h.Store, id)
	if err != nil {
		webserver.Internal(w, "downloads", err)
		return
	}
	h.writePickRules(w, r, p, u)
}

// recheckGoodEnough queues the good enough re-check of the titles that use
// the saved set. The save already stands, so a failure is only logged.
func (h *Handlers) recheckGoodEnough(r *http.Request, p mediafiles.PickRules) {
	if err := h.Library.QueueRecheckPickRules(r.Context(), p, webserver.ActorOr(r, database.Actor{Kind: "user", ID: 1})); err != nil {
		log.Printf("downloads: queue the good enough re-check of pick rules %d: %v", p.ID, err)
	}
}

func (h *Handlers) deletePickRules(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pickRulesID(w, r)
	if !ok {
		return
	}
	if err := library.DeletePickRules(r.Context(), h.Store, id, webserver.ActorOr(r, database.Actor{Kind: "user", ID: 1})); err != nil {
		h.pickRulesError(w, r, id, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// PickRulesView is a Pick rules set as choosers show it.
type PickRulesView struct {
	ID     int64    `json:"id"`
	Name   string   `json:"name"`
	Kinds  []string `json:"kinds"`
	Preset bool     `json:"preset"`
	// InUse counts every use (Versions, Library folders, Outside lists, ask
	// settings and Movies and TV defaults).
	InUse int `json:"in_use"`
	// Allowed lists the steps the set may pick, lowest first, and StopsAt is the
	// lowest one it stops looking for better at (steps ranked equal count).
	Allowed []string `json:"allowed"`
	StopsAt string   `json:"stops_at"`
	// StepsEdited says a ready-made set no longer picks the steps it shipped
	// with, so a chooser words it by Allowed instead of by its name.
	StepsEdited bool `json:"steps_edited"`
	library.PickRulesFolders
}

func (h *Handlers) listPickRules(w http.ResponseWriter, r *http.Request) {
	ps, err := database.Select[mediafiles.PickRules](r.Context(), h.Store.Read(), "pick_rules", "1=1 ORDER BY id")
	if err != nil {
		webserver.Internal(w, "downloads", err)
		return
	}
	uses, err := library.PickRulesUses(r.Context(), h.Store)
	if err != nil {
		webserver.Internal(w, "downloads", err)
		return
	}
	folders, err := library.ReadPickRulesFolders(r.Context(), h.Store.Read())
	if err != nil {
		webserver.Internal(w, "downloads", err)
		return
	}
	out := []PickRulesView{}
	for _, p := range ps {
		k := p.Kinds
		if k == nil {
			k = []string{}
		}
		out = append(out, PickRulesView{ID: p.ID, Name: p.Name, Kinds: k, Preset: p.Preset, InUse: uses[p.ID].Total(), Allowed: mediafiles.AllowedSteps(p.Body), StopsAt: mediafiles.StopsAt(p.Body), StepsEdited: mediafiles.StepsEdited(p), PickRulesFolders: folders[p.ID]})
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"pick_rules": out})
}

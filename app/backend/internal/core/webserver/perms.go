package webserver

import (
	"net/http"
	"slices"
)

// Roles a person can hold.
const (
	RoleOwner  = "owner"
	RoleAdmin  = "admin"
	RoleMember = "member"
)

// Perm is one thing a person may do. The owner may do everything.
type Perm string

// Permissions a person can be given.
const (
	PermAsk Perm = "ask" // ask for titles
	// PermAskFourK: they may ask for 4K copies. New members start without
	// it; the owner grants it per person, on an invite or in the New people
	// defaults.
	PermAskFourK    Perm = "ask_four_k"
	PermAutoApprove Perm = "auto_approve" // their movie and music asks are approved without waiting
	// PermAutoApproveShows: their show asks are approved without waiting.
	PermAutoApproveShows Perm = "auto_approve_shows"
	// PermAutoApproveFourK: their 4K asks are approved without waiting too
	// (with PermAutoApprove or PermAutoApproveShows, for that kind).
	PermAutoApproveFourK Perm = "auto_approve_four_k"
	PermApprove          Perm = "approve"        // approve or turn down other people's asks
	PermManageLibrary    Perm = "manage_library" // add, edit, search and download titles
	PermSettings         Perm = "settings"       // change settings
	// PermSaveFiles: save a Library file to their own device. Nobody but the
	// owner has it until the owner gives it, and a Kid never does.
	PermSaveFiles Perm = "save_files"
)

// Needs a route can declare besides the permissions above.
const (
	NeedSignedIn Perm = "signed_in" // anyone signed in
	// NeedPublic marks a route that needs no sign-in because it checks a key
	// of its own, so the sign-in middleware lets it through.
	NeedPublic Perm = "public"
	// NeedSelf is for My account: open even to someone who must still turn on
	// the two-factor sign-in the owner requires.
	NeedSelf  Perm = "self"
	NeedUsers Perm = "users" // the owner or an admin
	NeedOwner Perm = "owner" // the owner only
)

// AllPerms lists the permissions in the order screens show them.
var AllPerms = []Perm{PermAsk, PermAskFourK, PermAutoApprove, PermAutoApproveShows, PermAutoApproveFourK, PermApprove, PermManageLibrary, PermSettings, PermSaveFiles}

// Authenticator turns a request into its Caller. Accounts implements it, so
// no module has to import accounts to ask who is calling.
type Authenticator interface {
	Session(r *http.Request) (Caller, error)
}

// DefaultPerms are what a new person of a role starts with.
func DefaultPerms(role string) []Perm {
	switch role {
	case RoleAdmin:
		return []Perm{PermAsk, PermAskFourK, PermAutoApprove, PermAutoApproveShows, PermApprove, PermManageLibrary}
	case RoleMember:
		return []Perm{PermAsk}
	}
	return slices.Clone(AllPerms)
}

// Has reports whether the caller may do p.
func (c Caller) Has(p Perm) bool {
	switch {
	case c.Role == RoleOwner:
		return true
	case p == NeedSignedIn || p == NeedSelf || p == NeedPublic:
		return true
	case p == NeedUsers:
		return c.Role == RoleAdmin
	case p == NeedOwner:
		return false
	case p == PermSaveFiles && c.MaxRating != "":
		return false // a Kid never takes files out
	}
	return slices.Contains(c.Perms, p)
}

// Effective is the full list of permissions the caller holds.
func (c Caller) Effective() []Perm {
	out := []Perm{}
	for _, p := range AllPerms {
		if c.Has(p) {
			out = append(out, p)
		}
	}
	return out
}

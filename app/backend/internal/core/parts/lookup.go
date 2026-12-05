package parts

import (
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/startup"
)

// All lists the parts in the order screens show them.
func All() []Part { return startup.Parts() }

// Routes, Screens, Loops and JobKinds are copies of the registry's owners.
func Routes() map[string]Owner   { return startup.OwnersOf(startup.RouteOwners) }
func Screens() map[string]Owner  { return startup.OwnersOf(startup.ScreenOwners) }
func Loops() map[string]Owner    { return startup.OwnersOf(startup.LoopOwners) }
func JobKinds() map[string]Owner { return startup.OwnersOf(startup.JobOwners) }

// RouteOwner is the owner of one route pattern; ok is false when no part
// names it.
func RouteOwner(pattern string) (Owner, bool) { return startup.OwnerOf(startup.RouteOwners, pattern) }

// LoopOwner is the owner of one loop, "" when no part names it.
func LoopOwner(name string) Owner { o, _ := startup.OwnerOf(startup.LoopOwners, name); return o }

// JobOwner is the owner of one Job kind, "" when no part names it.
func JobOwner(kind string) Owner { o, _ := startup.OwnerOf(startup.JobOwners, kind); return o }

// Valid reports whether p is a registered part.
func Valid(p Part) bool { return startup.PartKnown(p) }

// Of is the Owner for one part.
func Of(p Part) Owner { return Owner(p) }

// ForTitleKind maps a title kind (movie, show, artist) or a Library
// folder kind (music) to its part.
func ForTitleKind(kind string) (Part, bool) {
	switch kind {
	case "movie":
		return Movies, true
	case "show", "episode", "season":
		return Shows, true
	case "artist", "music", "album", "track":
		return Music, true
	}
	return "", false
}

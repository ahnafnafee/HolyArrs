package updates

import (
	"context"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
)

// OutsideCalls is the read-only Status summary of what calls HolyArrs's own
// servers. Each is "on", "off" or "offline" (off because HOLYARRS_OFFLINE
// is on).
type OutsideCalls struct {
	Offline      bool   `json:"offline"`
	Metadata     string `json:"metadata"`
	AddonUpdates string `json:"addon_updates"`
	UpdateCheck  string `json:"update_check"`
}

// OutsideState gives on, off or offline for one feature.
func OutsideState(on bool) string {
	switch {
	case outbound.Offline():
		return "offline"
	case on:
		return "on"
	}
	return "off"
}

// outside fills the summary; Metadata and AddonUpdates come from main
// (MetadataOn, AddonUpdatesOn), which know those parts.
func (e *Checker) outside(ctx context.Context) *OutsideCalls {
	// With the person's own release feed, HolyArrs is only asked for what
	// installs in the app.
	asked := e.updateOn(ctx) && (e.ownFeed(ctx) == "" || e.installsOn(ctx))
	o := &OutsideCalls{Offline: outbound.Offline(), UpdateCheck: OutsideState(asked)}
	o.Metadata, o.AddonUpdates = OutsideState(e.MetadataOn == nil || e.MetadataOn()), OutsideState(e.AddonUpdatesOn == nil || e.AddonUpdatesOn())
	return o
}

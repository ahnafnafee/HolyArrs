package plugins

import (
	"os"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
)

// AutoUpdatesOn says whether add-on updates are fetched on their own: the
// plugin list every few hours, language packs once a day and the site-card
// list once a day. HOLYARRS_ADDON_UPDATES=off (or false, 0, no) or
// HOLYARRS_OFFLINE=on turns it off; Refresh by click still fetches unless
// offline mode is on. The blocklist is checked regardless, except offline.
// The metadata setting has no say here.
func (e *Engine) AutoUpdatesOn() bool {
	return AutoUpdatesEnv() && !outbound.Offline()
}

// AutoUpdatesEnv is HOLYARRS_ADDON_UPDATES: on unless it says off.
func AutoUpdatesEnv() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("HOLYARRS_ADDON_UPDATES"))) {
	case "off", "false", "0", "no":
		return false
	}
	return true
}

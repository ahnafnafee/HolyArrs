package startup

import (
	"fmt"
	"net"
	"strings"
)

// Sonarr, Radarr, Lidarr and Prowlarr read settings from variables shaped
// APPNAME__SECTION__KEY (SONARR__SERVER__PORT), in any case. HolyArrs reads
// the same shape with its own name, so a compose file or Kubernetes setup
// copied from those apps works by swapping the app name.

// ArrPrefix starts every variable in the shape of the old apps.
const ArrPrefix = "HOLYARRS__"

// The old-app names that have their own reader: the secrets, read where the
// owner and API key are made, so they are never copied into another variable.
const (
	ArrAPIKey          = "AUTH__APIKEY"
	ArrInitialUser     = "AUTH__INITIALUSERNAME"
	ArrInitialPassword = "AUTH__INITIALPASSWORD"
)

// arrNames maps the other old-app names to the HolyArrs variable that does
// the same. BindAddress is not here: it joins the port into HOLYARRS_ADDR.
var arrNames = map[string]string{
	"SERVER__PORT":    "HOLYARRS_PORT",
	"SERVER__URLBASE": "HOLYARRS_URL_BASE",
	ArrInitialUser:    "HOLYARRS_OWNER_NAME",
}

const arrBind = "SERVER__BINDADDRESS"

// ArrValue finds an old-app variable by its part after ArrPrefix, in any case,
// and returns its name as written and its value.
func ArrValue(environ []string, key string) (name, value string, ok bool) {
	for _, kv := range environ {
		k, v, found := strings.Cut(kv, "=")
		if found && strings.EqualFold(k, ArrPrefix+key) {
			return k, v, true
		}
	}
	return "", "", false
}

// ApplyArrNames sets the HolyArrs variables from their old-app names. A
// HolyArrs variable set too must hold the same value; a different one is an
// error that names both, as a silent winner would hide a typo. Notes lists
// old-app names HolyArrs does not know, for the log.
func ApplyArrNames(environ []string, getenv func(string) string, setenv func(string, string) error) (notes []string, err error) {
	set := func(ours, from, v string) error {
		if cur := getenv(ours); cur != "" && cur != v {
			return fmt.Errorf("%s and %s are both set, to different values; keep one", from, ours)
		}
		return setenv(ours, v)
	}
	for _, kv := range environ {
		k, _, _ := strings.Cut(kv, "=")
		if len(k) <= len(ArrPrefix) || !strings.EqualFold(k[:len(ArrPrefix)], ArrPrefix) {
			continue
		}
		key := strings.ToUpper(k[len(ArrPrefix):])
		if _, known := arrNames[key]; !known && key != arrBind && key != ArrAPIKey && key != ArrInitialPassword {
			notes = append(notes, k+" is not a setting HolyArrs reads; it is ignored")
		}
	}
	for key, ours := range arrNames {
		if name, v, ok := ArrValue(environ, key); ok && strings.TrimSpace(v) != "" {
			if err := set(ours, name, strings.TrimSpace(v)); err != nil {
				return notes, err
			}
		}
	}
	name, bind, ok := ArrValue(environ, arrBind)
	if bind = strings.TrimSpace(bind); !ok || bind == "" {
		return notes, nil
	}
	if bind == "*" {
		bind = "" // every address, as in the old apps
	}
	port := getenv("HOLYARRS_PORT")
	if port == "" {
		port = "6262"
	}
	return notes, set("HOLYARRS_ADDR", name, net.JoinHostPort(bind, port))
}

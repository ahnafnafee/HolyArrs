package arrapi

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

// The download handling switches follow the owner's own settings: a client
// must not wait for a retry or an import that never comes.
func TestConfig_DownloadClientFollowsSettings(t *testing.T) {
	h := newHookRig(t)
	ctx, sourcesOn := context.Background(), true
	d := Deps{Store: h.st, Secrets: h.vault, Search: &sources.Searcher{Store: h.st, SourcesOn: func() bool { return sourcesOn }}}
	h.son, h.rad = Sonarr(d), Radarr(d)
	auto := func(v string) {
		if err := h.st.Write(ctx, func(tx *sql.Tx) error {
			return database.PutSetting(tx, "what_to_pick", sources.SettingAutoDownloads, v, domain.System, time.Now())
		}); err != nil {
			t.Fatal(err)
		}
	}
	handsOff := func(on bool) {
		if err := parts.SetHandsOff(ctx, h.st, nil, on, domain.System); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		name           string
		set            func()
		again, imports bool
	}{
		{"defaults", func() {}, true, true},
		{"automatic downloads off", func() { auto("false") }, false, true},
		{"on again", func() { auto("true") }, true, true},
		{"Sources off", func() { sourcesOn = false }, false, true},
		{"hands-off", func() { sourcesOn = true; handsOff(true) }, true, false},
		{"all back", func() { handsOff(false) }, true, true},
	} {
		c.set()
		for _, side := range []string{"sonarr", "radarr"} {
			st, out := h.do(side, "GET", "config/downloadclient", "")
			m := decodeObj(t, st, out, 200)
			if m["autoRedownloadFailed"] != c.again || m["autoRedownloadFailedFromInteractiveSearch"] != c.again || m["enableCompletedDownloadHandling"] != c.imports {
				t.Errorf("%s, %s: %v", c.name, side, m)
			}
			// Only Radarr has the interval.
			if v, has := m["checkForFinishedDownloadInterval"]; has != (side == "radarr") || has && v != 1.0 {
				t.Errorf("%s, %s: interval %v", c.name, side, v)
			}
		}
	}
}

// Unknown is 0 and Original is below zero on both sides.
func TestLanguages_OneOddIDs(t *testing.T) {
	h := newHookRig(t)
	for _, side := range []string{"sonarr", "radarr"} {
		for id, name := range map[string]string{"0": "Unknown", "-2": "Original"} {
			st, out := h.do(side, "GET", "language/"+id, "")
			if m := decodeObj(t, st, out, 200); m["name"] != name {
				t.Errorf("%s %s: %v", side, id, m)
			}
		}
		for _, id := range []string{"99999999999999999999", "1.5", "%20", "1/2"} {
			if st, out := h.do(side, "GET", "language/"+id, ""); st != 404 {
				t.Errorf("%s %s: %d %s", side, id, st, out)
			}
		}
	}
}

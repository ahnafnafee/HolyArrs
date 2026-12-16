package metadata

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// StoredMode reads the mode picked in Settings; ok is false when none was
// picked (or the row holds something unknown), which means the metadata
// server.
func StoredMode(ctx context.Context, q database.Querier) (Mode, bool) {
	v, found, err := database.SettingFound(ctx, q, ModeGroup, ModeKey)
	if err != nil || !found {
		return ModeServer, false
	}
	return ParseMode(v)
}

// SaveMode stores the mode picked in Settings.
func SaveMode(ctx context.Context, st *database.Store, m Mode, by database.Actor) error {
	return st.Write(ctx, func(tx *sql.Tx) error {
		return database.PutSetting(tx, ModeGroup, ModeKey, string(m), by, time.Now())
	})
}

// SaveExtras stores the extras ticked, as a comma list ("off" for none).
func SaveExtras(ctx context.Context, st *database.Store, ids []string, by database.Actor) error {
	clean, _ := ParseExtras(strings.Join(ids, ","))
	v := strings.Join(clean, ",")
	if v == "" {
		v = "off"
	}
	return st.Write(ctx, func(tx *sql.Tx) error {
		return database.PutSetting(tx, ModeGroup, ExtrasKey, v, by, time.Now())
	})
}

// LoadMode applies the stored mode at start; the Docker setting, when there
// is one, wins.
func (m *Modes) LoadMode(ctx context.Context, q database.Querier) {
	if m.Locked() {
		return
	}
	if v, ok := StoredMode(ctx, q); ok {
		_ = m.Set(v)
	}
	if v, found, err := database.SettingFound(ctx, q, ModeGroup, ExtrasKey); err == nil && found {
		ids, _ := ParseExtras(v) // "on" from older versions: all of them
		_ = m.SetExtras(ids)
	}
}

package accounts

import (
	"context"
	"database/sql"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// Refused makes err a start refusal a person fixes, shown on the start page
// with paths left out, as for the owner variables.
func Refused(err error, paths ...string) error { return refused(err, paths...) }

// FinishSetup marks the first-run wizard done, for a setup made from a file.
func (a *Auth) FinishSetup(ctx context.Context, owner int64) error {
	if FirstRunDone(ctx, a.s.Read()) {
		return nil
	}
	return a.s.WriteCore(ctx, func(tx *sql.Tx) error {
		return database.PutSetting(tx, settingsGroup, settingFirstRunDone, "1", domain.Actor{Kind: "user", ID: owner}, a.now())
	})
}

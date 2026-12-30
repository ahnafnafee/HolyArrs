package main

import (
	"context"
	"database/sql"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediaservers"
	"github.com/HolyArrs/holyarrs/app/backend/internal/requests"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
	"github.com/HolyArrs/holyarrs/app/backend/internal/subtitles"
)

// forgetMatch clears what every part keeps about the movie, show or artist
// a title was matched to (library.Service.ForgetMatch).
func forgetMatch(ctx context.Context, tx *sql.Tx, titleID int64) error {
	slots, err := mediafiles.TitleSlotIDs(ctx, tx, titleID)
	if err != nil {
		return err
	}
	if err := sources.ForgetSlotsTx(ctx, tx, slots); err != nil {
		return err
	}
	files, err := mediafiles.TitleFileIDs(ctx, tx, titleID)
	if err != nil {
		return err
	}
	if err := subtitles.SearchAgainTx(ctx, tx, files); err != nil {
		return err
	}
	if err := requests.ForgetMatchTx(ctx, tx, titleID); err != nil {
		return err
	}
	return mediaservers.ForgetMatchTx(ctx, tx, titleID)
}

package main

import (
	"path/filepath"

	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
)

// cardUpdates fetches fixed and new site cards between releases, signed.
func cardUpdates(c config) *cards.Updater {
	return &cards.Updater{URL: c.CardListURL, Dir: filepath.Join(c.ConfigDir, "cards")}
}

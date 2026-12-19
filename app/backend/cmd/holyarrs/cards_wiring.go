package main

import (
	"path/filepath"

	"github.com/HolyArrs/holyarrs/app/backend/internal/plugins"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
)

// cardUpdates fetches fixed and new site cards between releases, signed.
// It fetches only while "Add-on updates" is on.
func cardUpdates(c config, pe *plugins.Engine) *cards.Updater {
	return &cards.Updater{URL: c.CardListURL, Dir: filepath.Join(c.ConfigDir, "cards"), On: pe.AutoUpdatesOn}
}

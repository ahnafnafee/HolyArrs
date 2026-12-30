package updates

import (
	"context"
	"errors"
	"log"
	"os"
	"slices"
	"strings"
)

// Update modes. Off is the default everywhere: only a notice is shown.
const (
	ModeOff  = "off"
	ModeAsk  = "ask"
	ModeAuto = "auto"
)

// Modes are the allowed update modes.
var Modes = []string{ModeOff, ModeAsk, ModeAuto}

// settingUpdateMode is the in-app update mode in the this_app group.
const settingUpdateMode = "update_mode"

// ErrModeLocked says HOLYARRS_UPDATES sets the mode, so Settings cannot.
var ErrModeLocked = errors.New("HOLYARRS_UPDATES sets the update mode, so it cannot be changed here")

// Mode is the update mode and whether HOLYARRS_UPDATES fixes it.
func (e *Checker) Mode(ctx context.Context) (mode string, locked bool) {
	if NoUpdater {
		return ModeOff, true
	}
	if v := strings.ToLower(strings.TrimSpace(os.Getenv(EnvMode))); slices.Contains(Modes, v) {
		return v, true
	}
	if v := e.setting(ctx, settingUpdateMode); slices.Contains(Modes, v) {
		return v, false
	}
	return ModeOff, false
}

// SetMode keeps the update mode chosen in Settings.
func (e *Checker) SetMode(ctx context.Context, mode string) error {
	if !slices.Contains(Modes, mode) {
		return errors.New("the update mode is off, ask or auto")
	}
	if _, locked := e.Mode(ctx); locked {
		return ErrModeLocked
	}
	return e.saveSetting(ctx, settingUpdateMode, mode)
}

// CanInstall says in-app installs can work in this build at all: keys are
// pinned, the build allows it and the system can start another program.
func (e *Checker) CanInstall() bool {
	return e.Installer != nil && !NoUpdater && e.listMode() && execSupported
}

// installsOn says updates install in the app: this build can, and the mode
// is not Off.
func (e *Checker) installsOn(ctx context.Context) bool {
	mode, _ := e.Mode(ctx)
	return mode != ModeOff && e.CanInstall()
}

// safeAlone says the ready release may install without a person.
func (in *Installer) safeAlone() bool {
	c, ok := in.Staged()
	return ok && c.AutoUpdateSafe && !c.OneWay
}

// offered gets a release ready when the mode allows it: Ask me downloads
// and checks it so "Update now" is quick; Automatic also installs it, but
// only when the release is marked safe for that and is not one way. An
// unwanted one is left alone; the list is still kept, so a version withdrawn
// later is known at the next start.
func (e *Checker) offered(ctx context.Context, l *List, data, sig []byte, c Channel, wanted bool) {
	if !e.CanInstall() {
		return
	}
	mode, _ := e.Mode(ctx)
	if mode == ModeOff || !e.updateOn(ctx) {
		return
	}
	in := e.Installer
	if !wanted {
		if err := in.keepList(data, sig); err != nil {
			log.Printf("updates: the update list could not be kept: %v", err)
		}
		return
	}
	get, err := in.reserve(l, data, sig, c)
	go func() {
		ctx := context.WithoutCancel(ctx)
		if get {
			err = in.fetch(ctx, c)
		}
		if err != nil {
			log.Printf("updates: %s is not installed: %v", c.Version, err)
			return
		}
		if st := in.takeWanted(); st != nil {
			logged("update now", func() error { return in.finish(ctx, *st) })
			return
		}
		// Read again: it may have been switched off during the download.
		if mode, _ := e.Mode(ctx); mode == ModeAuto && e.updateOn(ctx) && in.safeAlone() {
			if err := in.Install(ctx); err != nil {
				log.Printf("updates: automatic update to %s waits: %v", c.Version, err)
			}
		}
	}()
}

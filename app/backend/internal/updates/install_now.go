package updates

import (
	"context"
	"errors"
	"log"
	"slices"
)

// errPreparing says another download is under way.
var errPreparing = errors.New("a download is already running")

// errNotOffered is for a newer version the signed list does not offer this
// install (yet): held back, or still going out in steps.
var errNotOffered = errors.New("this version can't be installed from the app yet; try again later")

// errOneWay asks for a yes to a release nobody can go back from.
var errOneWay = errors.New(`you can't go back to an older version after this update; send {"one_way": true} to agree`)

// UpdateNow is a person's "Update": it installs the release got ready before,
// or gets it first (looked up, downloaded and checked) and then installs it.
// The first step is set before it returns, so whoever asks next sees an update
// that runs; the rest goes on in the background and Progress follows it. A
// release nobody can go back from needs their yes to that (agreed).
func (e *Checker) UpdateNow(ctx context.Context, agreed bool) error {
	in := e.Installer
	if !e.CanInstall() {
		return errors.New("In-app updates are not available in this build.")
	}
	ctx = context.WithoutCancel(ctx)
	st, get, err := in.want(agreed)
	switch {
	case err != nil:
		return err
	case st != nil:
		go logged("update now", func() error { return in.finish(ctx, *st) })
	case get:
		if mode, locked := e.Mode(ctx); locked && mode == ModeOff {
			in.unwant()
			return ErrModeLocked
		}
		if !e.updateOn(ctx) {
			in.unwant()
			return ErrNotReady
		}
		in.progress(PhaseDownloading, e.Update(ctx).Latest, "")
		go logged("update now", func() error { return e.getNow(ctx) })
	}
	return nil
}

func logged(what string, f func() error) {
	if err := f(); err != nil {
		log.Printf("updates: %s: %v", what, err)
	}
}

// getNow looks up the newest release, gets it ready and installs it. A
// release nobody can go back from is only got ready: the person is asked
// about that first.
func (e *Checker) getNow(ctx context.Context) error {
	in := e.Installer
	c, get, err := e.lookUp(ctx)
	if err == nil && get {
		err = in.fetch(ctx, c)
	}
	switch {
	case errors.Is(err, errPreparing):
		return nil // that download installs when it is done
	case err != nil:
		in.unwant()
		in.progress(PhaseFailed, c.Version, err.Error())
		return err
	}
	if st := in.takeWanted(); st != nil {
		return in.finish(ctx, *st)
	}
	return nil
}

// lookUp reads the release to install from the signed list and reserves it; get
// says it still has to be downloaded. With the person's own release feed both
// must name the same version.
func (e *Checker) lookUp(ctx context.Context) (c Channel, get bool, err error) {
	e.checkMu.Lock()
	defer e.checkMu.Unlock()
	own := e.ownFeed(ctx)
	var named string
	if own != "" {
		if named, _, _, err = e.readLatest(ctx, own); err != nil {
			return c, false, err
		}
	}
	l, data, sig, c, ok, err := e.readBest(ctx)
	switch {
	case err != nil:
		return c, false, err
	case !ok:
		return c, false, errNotOffered
	case own != "" && !sameVersion(named, c.Version):
		return c, false, errNotFed
	}
	get, err = e.Installer.reserve(l, data, sig, c)
	return c, get, err
}

// want claims the switch when a release is ready (st), or notes that the one
// being got ready installs at once. get says nothing is on its way yet. Both
// are empty when an update runs already: a second press changes nothing.
func (in *Installer) want(agreed bool) (st *Installed, get bool, err error) {
	in.mu.Lock()
	defer in.mu.Unlock()
	switch {
	case in.installing || in.wanted:
		return nil, false, nil
	case in.preparing != "" && !in.unwanted:
		in.wanted = true
		return nil, false, nil
	case in.staged != nil && in.offer.OneWay && !agreed:
		return nil, false, errOneWay
	case in.staged != nil:
		return in.claim(), false, nil
	}
	in.wanted = true
	return nil, true, nil
}

func (in *Installer) unwant() {
	in.mu.Lock()
	defer in.mu.Unlock()
	in.wanted = false
}

// takeWanted claims the release just got ready when a person asked for it. One
// nobody can go back from waits for their answer about that.
func (in *Installer) takeWanted() *Installed {
	in.mu.Lock()
	defer in.mu.Unlock()
	was := in.wanted
	in.wanted = false
	if !was || in.offer.OneWay || in.staged == nil || in.installing {
		return nil
	}
	return in.claim()
}

// Installing says a switch to another version runs, or starts as soon as its
// download is done.
func (in *Installer) Installing() bool {
	in.mu.Lock()
	defer in.mu.Unlock()
	return in.installing || in.wanted
}

// skipped says why Automatic leaves version alone: "" when it doesn't.
func (in *Installer) skipped(version string) string {
	f := in.folder()
	if version == "" || !slices.ContainsFunc(f.skip(), func(s string) bool { return sameVersion(s, version) }) {
		return ""
	}
	if s := f.status(); !s.Chosen && sameVersion(s.Left, version) {
		return "failed"
	}
	return "chosen"
}

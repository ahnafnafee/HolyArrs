package health

import (
	"context"
	"errors"
	"slices"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// ErrNoGroup is a re-run asked for a group of checks that does not exist.
var ErrNoGroup = errors.New("no such group of checks: send backups, library_folder, source or downloader")

// group is the checks one fix can change, and the kinds they store.
type group struct {
	run   func(*Engine) []func(context.Context) ([]Result, error)
	kinds []string
}

var groups = map[string]group{
	"backups": {func(e *Engine) []func(context.Context) ([]Result, error) {
		return []func(context.Context) ([]Result, error){e.backups}
	}, []string{"backups"}},
	"library_folder": {func(e *Engine) []func(context.Context) ([]Result, error) {
		return []func(context.Context) ([]Result, error){e.folders}
	}, []string{"library_folder", "disk_space"}},
	"source": {func(e *Engine) []func(context.Context) ([]Result, error) {
		return []func(context.Context) ([]Result, error){e.sources}
	}, []string{"source"}},
	"downloader": {func(e *Engine) []func(context.Context) ([]Result, error) {
		return []func(context.Context) ([]Result, error){e.downloaders, e.downloaderKinds, e.sameDownloaders, e.unconfirmedSends, e.saveFolders}
	}, []string{"downloader", "no_downloader", "same_downloader", "unconfirmed_send", "save_folder"}},
}

// Recovered turns the rows of a Source or Downloader that answers again to OK
// at once. Only OK results are stored, so one still failing gets no closer to
// an Alert. It runs beside the caller, as the callers hold up real work.
func (e *Engine) Recovered(ctx context.Context, name string) {
	check := e.sources
	if name == "downloader" {
		check = e.downloaders
	} else {
		// Source events can trigger a read as soon as the live state changes.
		e.Status.Forget()
	}
	// Twenty Sources answering at once after a VPN comes up need one check,
	// not twenty: a call while one is waiting to start joins it.
	e.mu.Lock()
	if e.pending == nil {
		e.pending = map[string]bool{}
	}
	if e.pending[name] {
		e.mu.Unlock()
		return
	}
	e.pending[name] = true
	e.mu.Unlock()
	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		// An error here waits for the next scheduled run.
		jobs.Guard("health", func() {
			ctx := context.WithoutCancel(ctx)
			e.run.Lock()
			defer e.run.Unlock()
			e.mu.Lock()
			delete(e.pending, name) // a recovery from here on runs again
			e.mu.Unlock()
			rs, err := check(ctx)
			if err != nil {
				return
			}
			rs = slices.DeleteFunc(rs, func(r Result) bool { return r.State != OK })
			_, _ = e.keep(ctx, rs, map[string]bool{}) // no kinds: nothing is dropped
			// Downloader status still reads the saved check until keep completes.
			if name == "downloader" {
				e.Status.Forget()
			}
		})
	}()
}

// RunOnly runs one group of checks right after the fix for it, so its
// warning goes out now instead of at the next timed run. Rows of other
// groups stay as the last full run left them.
func (e *Engine) RunOnly(ctx context.Context, name string) ([]domain.HealthCheck, error) {
	g, ok := groups[name]
	if !ok {
		return nil, ErrNoGroup
	}
	e.run.Lock()
	defer e.run.Unlock()
	var rs []Result
	for _, f := range g.run(e) {
		got, err := f(ctx)
		if err != nil {
			return nil, err
		}
		rs = append(rs, got...)
	}
	kinds := map[string]bool{}
	for _, k := range g.kinds {
		kinds[k] = true
	}
	return e.keep(ctx, rs, kinds)
}

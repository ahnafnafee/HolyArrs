package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/plugins"
	"github.com/HolyArrs/holyarrs/app/backend/internal/plugins/hooks"
	"github.com/HolyArrs/holyarrs/app/backend/internal/subtitles"
)

// newProcessor makes the Job that has a plugin change new files after
// import, and the subtitle listener that waits for it: an import's subtitle
// search starts once its files are changed, or after the hold ends.
func newProcessor(s *database.Store, q *jobs.Queue, hub *webserver.LiveHub, safe bool, pc *parts.Control, subs *subtitles.Service) *library.Processor {
	proc := &library.Processor{Store: s, Live: hub}
	proc.Register(q)
	proc.AfterProcess = func(ctx context.Context, fileID int64) {
		if pc.On(parts.Subtitles) {
			_ = subs.Queue(ctx, fileID, nil)
		}
	}
	if !safe {
		s.OnEvent(proc.OnEvent)
		s.OnEvent(func(e domain.Event) {
			if pc.On(parts.Subtitles) && !proc.Hold(e, subs.OnEvent) {
				subs.OnEvent(e)
			}
		})
	}
	return proc
}

// wireProcessPlugins lets a plugin with files.process change new files after
// import. With several, the first by id serves. It is told where the video
// and the work folder are only inside folders the owner gave it, and must be
// allowed to write where the work folder is.
func wireProcessPlugins(p *library.Processor, b *hooks.Broker, engine func() *plugins.Engine) {
	// No import waits, and no Job is queued, without such a plugin. While the
	// plugins are still starting, a recipe folder's imports wait as before.
	p.Installed = func() bool {
		e := engine()
		return e == nil || e.AnyTurnedOnWith(hooks.Scopes[hooks.Process], accounts.PluginScopesCover)
	}
	p.Call = func(ctx context.Context, ask library.ProcessAsk) (library.ProcessMade, error) {
		ids := b.Providers(hooks.Process)
		if len(ids) == 0 {
			return library.ProcessMade{}, library.ErrProcessorGone
		}
		slices.Sort(ids)
		made := library.ProcessMade{Plugin: ids[0]}
		e := engine()
		if e == nil {
			return made, fmt.Errorf("%w (the plugins are still starting)", library.ErrProcessorGone)
		}
		in := hooks.ProcessAsk{FileID: ask.FileID, Audio: hooks.ProcessAudio{Keep: ask.Audio.Keep, Default: ask.Audio.Default, Languages: ask.Languages}}
		file, err := filepath.EvalSymlinks(ask.File)
		if err != nil {
			return made, err
		}
		var ok bool
		if in.File.Folder, in.File.Path, ok = e.FolderOf(made.Plugin, file); !ok {
			return made, errors.New("the plugin was not given the folder that holds this video")
		}
		work, err := filepath.EvalSymlinks(ask.Work)
		if err != nil {
			return made, err
		}
		if in.Work.Folder, in.Work.Path, ok = e.WritableFolderOf(made.Plugin, work); !ok {
			return made, errors.New("the plugin may not write in this Library folder; give it write access on the Plugins page")
		}
		name, err := hooks.ProcessFile(ctx, b, made.Plugin, in)
		if errors.Is(err, hooks.ErrNoProvider) || errors.Is(err, hooks.ErrDropped) || errors.Is(err, hooks.ErrBusy) {
			return made, fmt.Errorf("%w (%v)", library.ErrProcessorGone, err)
		}
		made.Name = name
		return made, err
	}
}

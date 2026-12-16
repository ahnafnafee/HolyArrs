package mediaservers

import (
	"context"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Watch listens to stored Events and gathers the folders to tell about.
func (l *Linker) Watch(ctx context.Context) {
	l.Store.OnEvent(func(e domain.Event) {
		if l.Hold != nil && l.Hold(e, func(e domain.Event) { l.see(ctx, e) }) {
			return
		}
		l.see(ctx, e)
	})
}

// see gathers the folders one Event changed.
func (l *Linker) see(ctx context.Context, e domain.Event) {
	if old, _ := e.Data["old_folder"].(string); e.Kind == domain.EventTitleMoved && old != "" && e.TitleID != nil {
		// A show folder a rename moved: the old one is gone, the new one is new.
		kind := mediafiles.TitleKind(ctx, l.Store.Read(), *e.TitleID)
		l.queue(ctx, old, Deleted, kind)
		for _, f := range l.Folders(ctx, *e.TitleID) {
			l.queue(ctx, f, Modified, kind)
		}
		return
	}
	ch := ChangeOf(e)
	if ch == "" || e.TitleID == nil {
		return
	}
	kind := mediafiles.TitleKind(ctx, l.Store.Read(), *e.TitleID)
	for _, f := range l.FoldersOf(ctx, e) {
		l.queue(ctx, f, ch, kind)
	}
}

package mediaservers

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// leavingLabelText is the label as Plex shows it.
const leavingLabelText = "Leaving soon"

// LeavingSoonLabels shows exactly the titles in want as leaving soon, on
// every switched-on media server that can: a label in Plex, a collection in
// Jellyfin and Emby. Only what HolyArrs put on is ever taken off.
func (l *Linker) LeavingSoonLabels(ctx context.Context, want map[int64]bool) error {
	l.labelling.Lock()
	defer l.labelling.Unlock()
	ms, err := enabledServers(ctx, l.Store.Read())
	if err != nil {
		return err
	}
	var errs []error
	for _, m := range ms {
		var show func(context.Context, domain.MediaServer, map[int64]bool) error
		switch m.Kind {
		case "plex":
			show = l.leavingServer
		case "jellyfin", "emby":
			show = l.leavingCollection
		}
		if show == nil || m.TokenSecretID == nil {
			continue
		}
		if err := show(ctx, m, want); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			errs = append(errs, fmt.Errorf("%s: %w", m.Name, err))
		}
	}
	return errors.Join(errs...)
}

func (l *Linker) leavingServer(ctx context.Context, m domain.MediaServer, want map[int64]bool) error {
	have, err := leavingLabelled(ctx, l.Store.Read(), m.ID)
	if err != nil {
		return err
	}
	change := map[int64]bool{} // true: put on, false: take off
	for id := range want {
		if !have[id] {
			change[id] = true
		}
	}
	for id := range have {
		if !want[id] {
			change[id] = false
		}
	}
	if len(change) == 0 {
		return nil
	}
	keys, err := mediafiles.TitlesBySourceID(ctx, l.Store.Read())
	if err != nil {
		return err
	}
	items := map[int64][]plexItem{}
	if err := l.plexItems(ctx, m, keys, func(_ string, it plexItem, title int64) {
		if _, ok := change[title]; ok {
			items[title] = append(items[title], it)
		}
	}); err != nil {
		return err
	}
	for id, on := range change {
		for _, it := range items[id] {
			labels, err := l.plexLabels(ctx, m, it.ratingKey)
			if err != nil {
				return err
			}
			has := false
			var rest []string
			for _, lb := range labels {
				if strings.EqualFold(lb, leavingLabelText) {
					has = true
				} else {
					rest = append(rest, lb)
				}
			}
			switch {
			case on && !has:
				err = l.putPlexLabels(ctx, m, it, labels, []string{leavingLabelText})
			case !on && has:
				err = l.dropPlexLabel(ctx, m, it, rest)
			}
			if err != nil {
				return err
			}
		}
		if on {
			if len(items[id]) > 0 {
				err = markLabels(ctx, l.Store, m.ID, id, []string{leavingLabel}, time.Now().UTC())
			}
		} else {
			err = unmarkLabel(ctx, l.Store, m.ID, id, leavingLabel)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// dropPlexLabel takes the Leaving soon label off one item and sets the
// rest again, so the other labels stay.
func (l *Linker) dropPlexLabel(ctx context.Context, m domain.MediaServer, it plexItem, rest []string) error {
	if unreadableLabel(rest) {
		log.Printf("media servers: Plex item %s has a label with characters that cannot be read; its labels are left as they are", it.ratingKey)
		return nil
	}
	q := url.Values{}
	q.Set("type", it.typ)
	q.Set("id", it.ratingKey)
	q.Set("label.locked", "0")
	q.Set("label[].tag.tag-", leavingLabelText)
	for i, lb := range rest {
		q.Set(fmt.Sprintf("label[%d].tag.tag", i), lb)
	}
	_, err := l.do(ctx, m, http.MethodPut, "/library/sections/"+url.PathEscape(it.section)+"/all?"+q.Encode(), nil)
	return err
}

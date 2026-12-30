package downloads

import (
	"context"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func (m *Manager) balanceSpace(ctx context.Context, observed map[int64]Job) {
	if !spaceFeature() && !m.hasSpacePauses(ctx) {
		return
	}
	c, err := spaceSettings(ctx, m.Store.Read())
	if err != nil {
		return
	}
	c.Enabled = c.Enabled && spaceFeature()
	m.diskSpace.mu.Lock()
	m.diskSpace.observed = observed
	var waits map[int64]*spaceNotice
	var rows []spaceRow
	if c.Enabled {
		waits, _, rows = m.budget(ctx, c)
	} else {
		if m.hasSpacePauses(ctx) {
			rows, _ = spaceRows(ctx, m.Store.Read())
		}
	}
	m.diskSpace.mu.Unlock()
	var notices []spaceNotice
	for _, r := range rows {
		if r.id == 0 {
			continue
		}
		wait := waits[r.id]
		if wait != nil {
			wait.DownloadID = r.id
		}
		j, seen := observed[r.id]
		if r.complete() || !seen {
			if wait != nil && (wait.Unknown || r.owned) {
				notices = append(notices, *wait)
			}
			continue
		}
		if wait != nil && wait.Unknown && !r.owned {
			notices = append(notices, *wait)
			continue
		}
		if r.owned || wait != nil {
			err := m.spaceControl(ctx, r, j, wait != nil)
			if err != nil {
				if wait == nil {
					wait = &spaceNotice{Name: r.name, DownloadID: r.id}
				}
				wait.Unsupported = true
			}
			if wait != nil {
				notices = append(notices, *wait)
			}
		}
	}
	m.diskSpace.mu.Lock()
	m.diskSpace.notices = notices
	m.diskSpace.mu.Unlock()
}

func (m *Manager) spaceControl(ctx context.Context, r spaceRow, j Job, hold bool) error {
	m.diskSpace.controls.Lock()
	defer m.diskSpace.controls.Unlock()
	if r.owned && !m.stillOwned(ctx, r) {
		return nil
	}
	if j.State == StatePaused && hold == r.owned {
		return nil
	}
	if !r.owned && j.State != StateDownloading && j.State != StateQueued {
		return nil
	}
	var d domain.Downloader
	if err := database.Get(ctx, m.Store.Read(), "downloaders", r.client, &d); err != nil {
		return err
	}
	if ReadOnlyFor(d) || d.Removed || d.State == "disabled" {
		return ErrReadOnly
	}
	return m.ControlEngine(ctx, d, func(e Engine) error {
		return asController(e, func(c Controller) error {
			// A cached snapshot may predate a manual pause or an import.
			current, err := e.Get(ctx, r.external)
			if err != nil {
				return err
			}
			if current.ID != r.external || current.Progress >= 1 || clientHint(current.Detail) == "unpacking" {
				return nil
			}
			if r.owned {
				if current.State != StatePaused {
					return m.markSpacePause(ctx, r, false)
				}
				if hold {
					return nil
				}
				if err := c.ResumeItem(ctx, r.external); err != nil {
					return err
				}
				return m.markSpacePause(ctx, r, false)
			}
			if current.State != StateDownloading && current.State != StateQueued {
				return nil
			}
			if err := c.PauseItem(ctx, r.external); err != nil {
				return err
			}
			return m.markSpacePause(ctx, r, true)
		})
	})
}

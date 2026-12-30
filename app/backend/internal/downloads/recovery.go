package downloads

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

// recoveryWindow is how long a Downloader waits after one re-send pass before
// another may start. A Downloader that keeps dropping out and coming back
// still gets one pass per window, never a pass per return.
const recoveryWindow = 30 * time.Minute

// recoveryBatch is how many Slots one pass handles each minute. The grab Jobs it
// starts are spaced by the usual send spacing, so a long list is not sent at once.
const recoveryBatch = 20

// recoveryRepeat is how long a Release that was sent again counts as tried: if
// it failed to send again within this time, the Slot picks again instead.
const recoveryRepeat = 24 * time.Hour

// recoveryMaxAge is how old a lost send may be and still be sent again. An
// older one is left to the usual searches, as the old apps drop a Release held
// for an unavailable Downloader after 14 days.
const recoveryMaxAge = 14 * 24 * time.Hour

// recoveryMark is where a Downloader stands: a pass is wanted, one is partway
// through its Slots, and when the last one ended.
type recoveryMark struct {
	want, running bool
	handled       map[int64]bool // Slots this pass is done with
	doneAt        time.Time
}

// wantResend notes that a Downloader answers again, so the next pass looks for
// Slots whose send failed on it.
func (m *Manager) wantResend(id int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mark(id).want = true
}

// mark gives the Downloader's recovery mark; the caller holds mu.
func (m *Manager) mark(id int64) *recoveryMark {
	if m.recovery == nil {
		m.recovery = map[int64]*recoveryMark{}
	}
	if m.recovery[id] == nil {
		m.recovery[id] = &recoveryMark{}
	}
	return m.recovery[id]
}

// resendAfterRecovery runs, once a minute, the passes Downloaders that answer
// again are waiting for. A pass runs only while its Downloader is healthy and
// not within the window of the last pass. The first look after a start counts
// as a recovery for every Downloader, since the restart may have come after the
// failures. This call only reads and queues Jobs, it never waits for a send.
func (m *Manager) resendAfterRecovery(ctx context.Context) {
	dls, err := database.Select[domain.Downloader](ctx, m.Store.Read(), "downloaders", "removed = 0")
	if err != nil {
		return
	}
	now := m.now()
	for _, d := range dls {
		m.mu.Lock()
		mk := m.mark(d.ID)
		if m.recoverySeen == nil {
			m.recoverySeen = map[int64]bool{}
		}
		if !m.recoverySeen[d.ID] {
			m.recoverySeen[d.ID] = true
			mk.want = true
		}
		due := mk.want && (mk.running || now.Sub(mk.doneAt) >= recoveryWindow)
		m.mu.Unlock()
		if !due || d.State != "ok" || d.FailCount > 0 || d.BackoffUntil != nil && d.BackoffUntil.After(now) {
			continue
		}
		m.mu.Lock()
		if !mk.running {
			mk.running, mk.handled = true, map[int64]bool{}
		}
		handled := mk.handled
		m.mu.Unlock()
		more := m.resendPass(ctx, d, handled)
		if !more {
			m.mu.Lock()
			mk.want, mk.running, mk.handled, mk.doneAt = false, false, nil, now
			m.mu.Unlock()
		}
	}
}

// resendPass handles up to recoveryBatch Slots whose send failed on d's side and
// says whether more are left. First it unties each such Slot from a Download that
// was never taken or has ended, which kept the Slot out of every search. Then a
// Slot whose Release still looks alive is sent that Release again, and any other
// is searched again with the usual Pick rules. A choice that may have been
// accepted (an uncertain send) never reaches here: its Slot stays chosen.
func (m *Manager) resendPass(ctx context.Context, d domain.Downloader, handled map[int64]bool) bool {
	m.untieEnded(ctx)
	cands, err := m.failedSends(ctx, d, handled)
	if err != nil {
		log.Printf("downloads: could not read Slots to send again: %v", err)
		return false
	}
	done := 0
	for _, c := range cands {
		if handled[c.slotID] {
			continue
		}
		if done == recoveryBatch {
			return true
		}
		done++
		handled[c.slotID] = true
		m.resendOne(ctx, d, c)
	}
	return false
}

// failedSend is a Slot whose last grab ended on a Downloader's side, with the
// Release it had been sent.
type failedSend struct{ slotID, releaseID int64 }

// untieEnded frees each not-sent Slot from a Download that was never taken or
// has ended, since such a Slot is kept out of every search while it holds one.
func (m *Manager) untieEnded(ctx context.Context) {
	slots, err := mediafiles.NotSentSlots(ctx, m.Store.Read())
	if err != nil {
		log.Printf("downloads: could not read not-sent Slots: %v", err)
		return
	}
	var ids []int64
	for _, s := range slots {
		if s.DownloadID.Valid {
			ids = append(ids, s.DownloadID.Int64)
		}
	}
	ended, err := endedDownloads(ctx, m.Store.Read(), ids)
	if err != nil {
		log.Printf("downloads: could not read Downloads of not-sent Slots: %v", err)
		return
	}
	for _, s := range slots {
		if !s.DownloadID.Valid || !ended[s.DownloadID.Int64] {
			continue
		}
		if err := m.Store.Write(ctx, func(tx *sql.Tx) error { return mediafiles.ClearSlotDownloadTx(tx, s.ID) }); err != nil {
			log.Printf("downloads: could not untie Slot %d from Download %d: %v", s.ID, s.DownloadID.Int64, err)
		}
	}
}

// failedSends lists the wanted Slots whose send was lost in the last 14 days and
// whose reason names d: the Slots a send to d lost. A Slot with a send still
// open at a Downloader is left alone.
func (m *Manager) failedSends(ctx context.Context, d domain.Downloader, handled map[int64]bool) ([]failedSend, error) {
	slots, err := mediafiles.NotSentSlots(ctx, m.Store.Read())
	if err != nil {
		return nil, err
	}
	var out []failedSend
	for _, s := range slots {
		if handled[s.ID] || !namesDownloader(s.Reason, d.Name) {
			continue
		}
		if len(out) > recoveryBatch {
			break // enough for this minute and to know more are left
		}
		rel, ok, err := m.lostRelease(ctx, s.ID)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		if open, err := sendPending(ctx, m.Store.Read(), s.ID, rel); err != nil {
			return nil, err
		} else if open {
			continue
		}
		out = append(out, failedSend{s.ID, rel})
	}
	return out, nil
}

// lostRelease is the Release a Slot's last lost send was for, read from the
// Slot's newest "not sent" History line, which every Slot of a season pack
// gets. ok is false when that line is older than recoveryMaxAge or missing.
func (m *Manager) lostRelease(ctx context.Context, slotID int64) (int64, bool, error) {
	evs, _, err := m.Store.Events(ctx, database.EventFilter{SlotIDs: []int64{slotID}, Kinds: []string{"download_failed"}, Limit: 1})
	if err != nil || len(evs) == 0 {
		return 0, false, err
	}
	id, _ := evs[0].Data["release_id"].(float64)
	if id <= 0 || m.now().Sub(evs[0].At) > recoveryMaxAge {
		return 0, false, nil
	}
	return int64(id), true, nil
}

// resendOne sends a Slot's earlier Release again when it looks alive, else
// searches the Slot again, and says which in History.
func (m *Manager) resendOne(ctx context.Context, d domain.Downloader, c failedSend) {
	// An earlier Slot of this pass may have taken this one along (a season pack
	// sent again), or a person moved it: then there is nothing left to do.
	if !mediafiles.SlotNotSent(ctx, m.Store.Read(), c.slotID) {
		return
	}
	var rel domain.Release
	alive := database.Get(ctx, m.Store.Read(), "releases", c.releaseID, &rel) == nil && m.looksAlive(ctx, rel, c.slotID)
	by := domain.System
	if alive && m.Resend != nil {
		if err := m.Resend(ctx, c.slotID, c.releaseID); err != nil {
			// The Slot moved on (or was chosen again with its season pack), or the
			// Release was turned down meanwhile, or it waits for its Source's picks limit.
			if !errors.Is(err, sources.ErrBusy) && !errors.Is(err, sources.ErrHeldForRoom) {
				log.Printf("downloads: not sending Release %d again for Slot %d: %v", c.releaseID, c.slotID, err)
			}
			return
		}
		m.recoveryEvent(ctx, c.slotID, rel, "resent", fmt.Sprintf("Sent %s again after %s recovered", rel.Name, d.Name), d, by)
		return
	}
	if m.OnFailed == nil {
		return
	}
	m.OnFailed(ctx, c.slotID)
	m.recoveryEvent(ctx, c.slotID, rel, "picked_again", fmt.Sprintf("Picked again after %s recovered", d.Name), d, by)
}

// looksAlive says a Release may still be sent: it was not turned down, a torrent
// still lists a seeder (or none was counted), and it was not already sent again
// for this Slot within a day, which failed once more.
func (m *Manager) looksAlive(ctx context.Context, rel domain.Release, slotID int64) bool {
	if rel.State == "turned_down" || rel.Protocol == "torrent" && rel.Seeders != nil && *rel.Seeders == 0 {
		return false
	}
	// Any Slot of a season pack counts: the pack was sent again for all of them.
	evs, _, err := m.Store.Events(ctx, database.EventFilter{SlotIDs: append([]int64{slotID}, sources.PickSlots(rel)...), Kinds: []string{recoveryEventKind}, From: m.now().Add(-recoveryRepeat), Limit: 500})
	if err != nil {
		return true
	}
	for _, e := range evs {
		if e.Data["action"] == "resent" && e.Data["release_id"] == float64(rel.ID) {
			return false
		}
	}
	return true
}

// namesDownloader says the reason names the Downloader as a whole name, so
// "qBit" never matches a reason about "qBit 2". Reasons write a Downloader
// as "<name>: <error>" or "<name> is resting ...".
func namesDownloader(reason, name string) bool {
	for i := 0; name != ""; {
		j := strings.Index(reason[i:], name)
		if j < 0 {
			return false
		}
		end := i + j + len(name)
		if rest := reason[end:]; rest == "" || strings.HasPrefix(rest, ":") || strings.HasPrefix(rest, " is ") || strings.HasPrefix(rest, ";") {
			return true
		}
		i = i + j + 1
	}
	return false
}

// recoveryEventKind is the History kind of a re-send or a new pick after a
// Downloader recovered. It is a plain change line: its Summary says what happened.
const recoveryEventKind = "download_changed"

func (m *Manager) recoveryEvent(ctx context.Context, slotID int64, rel domain.Release, action, summary string, d domain.Downloader, by domain.Actor) {
	db := m.Store.Read()
	data := map[string]any{"action": action, "release_id": rel.ID, "release": rel.Name, "downloader": d.Name, "downloader_id": d.ID}
	e := &domain.Event{Actor: by, Kind: recoveryEventKind, SlotID: &slotID, GroupKey: fmt.Sprintf("slot:%d", slotID), Summary: summary, Data: data, At: m.now()}
	if id, err := mediafiles.SlotTitleID(ctx, db, slotID); err == nil {
		e.TitleID = &id
	}
	if m.Store.AddEvent(ctx, e) == nil {
		m.publish("event", e)
	}
}

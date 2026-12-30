package downloads

import (
	"context"
	"errors"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// errSending is a wait, not a failure: another episode's torrent is being added
// to another Downloader right now, and that add may still fail.
var errSending = errors.New("the same torrent is being sent for another episode")

// sending is a torrent a Slot's send is adding now.
type sending struct {
	downloader int64
	hash       string
}

// shareTorrent lets only one Downloader take a torrent for the episodes of a
// Version, so one season pack is not downloaded twice. The first send to know
// the hash goes on until its Download is written or it ends. It is kept in
// memory only: a send that ended without an answer must not hold the other
// episodes back while its Downloader is silent. Another Version keeps a copy of
// its own, and other kinds of titles are not looked at.
func (m *Manager) shareTorrent(ctx context.Context, downloaderID, slotID int64, hash string) error {
	db := m.Store.Read()
	if kind, err := mediafiles.SlotKind(ctx, db, slotID); err != nil || kind != "show" {
		return err
	}
	episodes, err := mediafiles.OtherVersionSlots(ctx, db, slotID)
	if err != nil || len(episodes) == 0 {
		return err
	}
	if !m.beginSending(downloaderID, slotID, episodes, hash) {
		return errSending
	}
	// Read after the mark is set: a send that is no longer marked has its row by now.
	live, err := liveElsewhere(ctx, db, downloaderID, slotID, episodes, hash)
	if err == nil && live {
		return torrentTaken{hash}
	}
	return err
}

func (m *Manager) beginSending(downloaderID, slotID int64, episodes []int64, hash string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, id := range episodes {
		if s, ok := m.sending[id]; ok && s.hash == hash && s.downloader != downloaderID {
			return false
		}
	}
	if m.sending == nil {
		m.sending = map[int64]sending{}
	}
	m.sending[slotID] = sending{downloaderID, hash}
	return true
}

func (m *Manager) endSending(slotID int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sending, slotID)
}

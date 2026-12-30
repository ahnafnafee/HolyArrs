package library

import (
	"cmp"
	"context"
	"database/sql"
	"slices"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// trackMatch is which row becomes which of a Pressing's tracks.
type trackMatch struct {
	items   []mediafiles.Item
	tracks  []domain.PressingTrack
	match   []*mediafiles.Item // by track; nil is a new row
	claimed map[int64]bool     // the rows matched, by id
}

// newTrackMatch matches rows by track id, then by recording id.
func newTrackMatch(items []mediafiles.Item, tracks []domain.PressingTrack) *trackMatch {
	m := &trackMatch{items, tracks, make([]*mediafiles.Item, len(tracks)), map[int64]bool{}}
	m.find(func(it mediafiles.Item, tr domain.PressingTrack) bool {
		return tr.ID != "" && it.SourceIDs["musicbrainz"] == tr.ID
	})
	m.find(func(it mediafiles.Item, tr domain.PressingTrack) bool {
		return tr.RecordingID != "" && it.RecordingID != nil && *it.RecordingID == tr.RecordingID
	})
	return m
}

// matchTracks gives each track the row that becomes it: by track id, by
// recording id, by title (at its number first), and last by number alone, but
// not when the lengths say it is another song.
func matchTracks(items []mediafiles.Item, tracks []domain.PressingTrack) *trackMatch {
	m := newTrackMatch(items, tracks)
	if !slices.Contains(m.match, nil) {
		return m
	}
	m.find(func(it mediafiles.Item, tr domain.PressingTrack) bool {
		return sameNumber(it, tr) && importer.SameSong(itemName(it), tr.Name)
	})
	m.findTitles()
	m.find(func(it mediafiles.Item, tr domain.PressingTrack) bool {
		return sameNumber(it, tr) && lengthsApart(it, tr) <= otherSongMS
	})
	return m
}

// matchTracksByNumber is matchTracks without the titles. A row can hold the
// file of another song than its title says, so the titles alone never decide
// that a file goes: see dropLeftTracks.
func matchTracksByNumber(ctx context.Context, tx *sql.Tx, partID int64, tracks []domain.PressingTrack) (*trackMatch, error) {
	items, err := albumTrackRows(ctx, tx, partID)
	if err != nil {
		return nil, err
	}
	m := newTrackMatch(items, tracks)
	m.find(sameNumber)
	// A row an earlier change left out stays too while the Pressing has its number.
	for _, it := range items {
		if it.DroppedAt != nil && slices.ContainsFunc(tracks, func(tr domain.PressingTrack) bool { return sameNumber(it, tr) }) {
			m.claimed[it.ID] = true
		}
	}
	return m, nil
}

func albumTrackRows(ctx context.Context, tx *sql.Tx, partID int64) ([]mediafiles.Item, error) {
	return database.Select[mediafiles.Item](ctx, tx, "items", "part_id = ? AND kind = 'track' ORDER BY id", partID)
}

// find gives each track without a row the first free one that is ok.
func (m *trackMatch) find(ok func(it mediafiles.Item, tr domain.PressingTrack) bool) {
	for i, tr := range m.tracks {
		for j := range m.items {
			if m.match[i] == nil && !m.claimed[m.items[j].ID] && ok(m.items[j], tr) {
				m.match[i], m.claimed[m.items[j].ID] = &m.items[j], true
			}
		}
	}
}

// otherSongMS is how far apart the lengths of one song's recordings may be
// when only the number says they are the same.
const otherSongMS = 10000

// lengthsApart is how many milliseconds the lengths differ. An unknown length
// counts as otherSongMS: it rules nothing out, and a close one goes first.
func lengthsApart(it mediafiles.Item, tr domain.PressingTrack) int {
	if number(it.LengthMS) <= 0 || tr.LengthMS <= 0 {
		return otherSongMS
	}
	return max(*it.LengthMS-tr.LengthMS, tr.LengthMS-*it.LengthMS)
}

// findTitles matches by title at any number. When a title is there more than
// once, as in stereo and in mono, the closest lengths go together first, then
// it goes in album order.
func (m *trackMatch) findTitles() {
	rows := map[string][]*mediafiles.Item{}
	for j := range m.items {
		if k := importer.SongKey(itemName(m.items[j])); k != "" && !m.claimed[m.items[j].ID] {
			rows[k] = append(rows[k], &m.items[j])
		}
	}
	type pair struct {
		it           *mediafiles.Item
		track, apart int
	}
	var pairs []pair
	for i, tr := range m.tracks {
		if m.match[i] == nil {
			for _, it := range rows[importer.SongKey(tr.Name)] {
				pairs = append(pairs, pair{it, i, lengthsApart(*it, tr)})
			}
		}
	}
	slices.SortStableFunc(pairs, func(a, b pair) int {
		return cmp.Or(cmp.Compare(a.apart, b.apart), cmp.Compare(number(a.it.Numbers.Disc), number(b.it.Numbers.Disc)),
			cmp.Compare(number(a.it.Numbers.Track), number(b.it.Numbers.Track)))
	})
	for _, p := range pairs {
		if m.match[p.track] == nil && !m.claimed[p.it.ID] {
			m.match[p.track], m.claimed[p.it.ID] = p.it, true
		}
	}
}

func sameNumber(it mediafiles.Item, tr domain.PressingTrack) bool {
	return it.Numbers.Disc != nil && it.Numbers.Track != nil && *it.Numbers.Disc == tr.Disc && *it.Numbers.Track == tr.Number
}

func number(n *int) int {
	if n == nil {
		return 0
	}
	return *n
}

func itemName(it mediafiles.Item) string {
	if it.Name == nil {
		return ""
	}
	return *it.Name
}

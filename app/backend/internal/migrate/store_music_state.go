package migrate

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

type musicPartState struct {
	PartID            int64            `json:"part_id"`
	PartFingerprint   string           `json:"part_fingerprint"`
	Keep              bool             `json:"keep"`
	Chosen            string           `json:"chosen,omitempty"`
	ChosenBy          string           `json:"chosen_by,omitempty"`
	Tracks            map[int64]bool   `json:"tracks,omitempty"`
	TrackFingerprints map[int64]string `json:"track_fingerprints"`
}
type musicState struct {
	KeepUpToDate                          bool
	NewAlbums, Types, Secondary, Statuses string
	Parts                                 []musicPartState `json:"parts,omitempty"`
}

func captureMusicState(q interface {
	QueryRow(string, ...any) *sql.Row
	Query(string, ...any) (*sql.Rows, error)
}, titleID int64, p *MusicPolicyPlan) (musicState, error) {
	var s musicState
	if err := q.QueryRow("SELECT keep_up_to_date, new_parts_policy, music_types, music_secondary, music_statuses FROM titles WHERE id = ?", titleID).Scan(&s.KeepUpToDate, &s.NewAlbums, &s.Types, &s.Secondary, &s.Statuses); err != nil {
		return s, err
	}
	for _, a := range p.Albums {
		var x musicPartState
		if err := q.QueryRow(`SELECT id, keep_up_to_date, created_at || char(31) || title_id || char(31) || kind || char(31) || source_ids FROM parts WHERE title_id = ? AND kind = 'album' AND json_extract(source_ids, '$.musicbrainz') = ? AND dropped_at IS NULL`, titleID, a.MBID).Scan(&x.PartID, &x.Keep, &x.PartFingerprint); errors.Is(err, sql.ErrNoRows) {
			continue
		} else if err != nil {
			return s, err
		}
		if err := q.QueryRow("SELECT mbid, chosen_by FROM pressings WHERE part_id = ? AND chosen = 1 AND dropped_at IS NULL", x.PartID).Scan(&x.Chosen, &x.ChosenBy); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return s, err
		}
		x.Tracks = map[int64]bool{}
		x.TrackFingerprints = map[int64]string{}
		rows, err := q.Query("SELECT id, keep_up_to_date, created_at || char(31) || title_id || char(31) || part_id || char(31) || kind || char(31) || COALESCE(recording_id, '') || char(31) || numbers FROM items WHERE part_id = ?", x.PartID)
		if err != nil {
			return s, err
		}
		for rows.Next() {
			var id int64
			var keep bool
			var fp string
			if err := rows.Scan(&id, &keep, &fp); err != nil {
				rows.Close()
				return s, err
			}
			x.Tracks[id] = keep
			x.TrackFingerprints[id] = fp
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return s, err
		}
		rows.Close()
		s.Parts = append(s.Parts, x)
	}
	return s, nil
}

func restoreMusicState(tx *sql.Tx, titleID int64, s musicState, by domain.Actor, now string) error {
	who, _ := json.Marshal(by)
	// Validate every old selected pressing before changing any row. If one was
	// dropped after the move, undo must leave the current selection untouched.
	for _, p := range s.Parts {
		if p.PartFingerprint == "" || len(p.TrackFingerprints) != len(p.Tracks) {
			return errUndoChanged
		}
		if p.Chosen == "" {
			continue
		}
		var id int64
		if err := tx.QueryRow("SELECT id FROM pressings WHERE part_id=? AND mbid=? AND dropped_at IS NULL", p.PartID, p.Chosen).Scan(&id); err != nil {
			return fmt.Errorf("the prior pressing is no longer active: %w", err)
		}
	}
	res, err := tx.Exec("UPDATE titles SET keep_up_to_date=?, new_parts_policy=?, music_types=?, music_secondary=?, music_statuses=?, updated_at=?, updated_by=? WHERE id=?", s.KeepUpToDate, s.NewAlbums, s.Types, s.Secondary, s.Statuses, now, string(who), titleID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return errUndoChanged
	}
	for _, p := range s.Parts {
		res, err := tx.Exec("UPDATE parts SET keep_up_to_date=?, updated_at=?, updated_by=? WHERE id=? AND title_id=? AND created_at || char(31) || title_id || char(31) || kind || char(31) || source_ids = ?", p.Keep, now, string(who), p.PartID, titleID, p.PartFingerprint)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return errUndoChanged
		}
		for id, keep := range p.Tracks {
			res, err := tx.Exec("UPDATE items SET keep_up_to_date=?, updated_at=?, updated_by=? WHERE id=? AND part_id=? AND title_id=? AND created_at || char(31) || title_id || char(31) || part_id || char(31) || kind || char(31) || COALESCE(recording_id, '') || char(31) || numbers = ?", keep, now, string(who), id, p.PartID, titleID, p.TrackFingerprints[id])
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n != 1 {
				return errUndoChanged
			}
		}
		if _, err := tx.Exec("UPDATE pressings SET chosen=0, updated_at=?, updated_by=? WHERE part_id=?", now, string(who), p.PartID); err != nil {
			return err
		}
		if p.Chosen != "" {
			res, err := tx.Exec("UPDATE pressings SET chosen=1, chosen_by=?, updated_at=?, updated_by=? WHERE part_id=? AND mbid=? AND dropped_at IS NULL", p.ChosenBy, now, string(who), p.PartID, p.Chosen)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n != 1 {
				return errors.New("the prior pressing is no longer active")
			}
		}
	}
	return nil
}

func currentMusicState(ctx context.Context, tx *sql.Tx, titleID int64, moved musicState) (musicState, error) {
	var cur musicState
	if err := tx.QueryRowContext(ctx, "SELECT keep_up_to_date, new_parts_policy, music_types, music_secondary, music_statuses FROM titles WHERE id = ?", titleID).Scan(&cur.KeepUpToDate, &cur.NewAlbums, &cur.Types, &cur.Secondary, &cur.Statuses); errors.Is(err, sql.ErrNoRows) {
		return cur, errUndoGone
	} else if err != nil {
		return cur, err
	}
	for _, p := range moved.Parts {
		c := musicPartState{PartID: p.PartID, Tracks: map[int64]bool{}, TrackFingerprints: map[int64]string{}}
		if err := tx.QueryRowContext(ctx, "SELECT keep_up_to_date, created_at || char(31) || title_id || char(31) || kind || char(31) || source_ids FROM parts WHERE id=? AND title_id=?", p.PartID, titleID).Scan(&c.Keep, &c.PartFingerprint); errors.Is(err, sql.ErrNoRows) {
			return cur, errUndoChanged
		} else if err != nil {
			return cur, err
		}
		if err := tx.QueryRowContext(ctx, "SELECT mbid, chosen_by FROM pressings WHERE part_id=? AND chosen=1 AND dropped_at IS NULL", p.PartID).Scan(&c.Chosen, &c.ChosenBy); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return cur, err
		}
		rows, err := tx.QueryContext(ctx, "SELECT id, keep_up_to_date, created_at || char(31) || title_id || char(31) || part_id || char(31) || kind || char(31) || COALESCE(recording_id, '') || char(31) || numbers FROM items WHERE part_id=? AND title_id=?", p.PartID, titleID)
		if err != nil {
			return cur, err
		}
		for rows.Next() {
			var id int64
			var keep bool
			var fp string
			if err = rows.Scan(&id, &keep, &fp); err != nil {
				rows.Close()
				return cur, err
			}
			c.Tracks[id] = keep
			c.TrackFingerprints[id] = fp
		}
		if err = rows.Err(); err != nil {
			rows.Close()
			return cur, err
		}
		rows.Close()
		cur.Parts = append(cur.Parts, c)
	}
	return cur, nil
}

func undoMusicPolicyTx(ctx context.Context, tx *sql.Tx, x madeRow, old, moved musicState, by domain.Actor, now string) error {
	fp, err := readFingerprint(ctx, tx, "title", x.row)
	if errors.Is(err, sql.ErrNoRows) {
		return errUndoGone
	}
	if err != nil {
		return err
	}
	if fp != x.fp {
		return errUndoReplaced
	}
	cur, err := currentMusicState(ctx, tx, x.row, moved)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(cur, moved) {
		return errUndoChanged
	}
	return restoreMusicState(tx, x.row, old, by, now)
}

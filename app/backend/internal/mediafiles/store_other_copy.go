package mediafiles

import (
	"context"
	"database/sql"
	"fmt"
	"slices"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// coveredItemsSQL lists the Items a Version holds a file of or, having none,
// still wants. A file gone from disk is neither: nothing looks for it again.
var coveredItemsSQL = `SELECT s.item_id FROM versions v JOIN slots s ON s.version_id = v.id
	JOIN items i ON i.id = s.item_id JOIN titles t ON t.id = v.title_id LEFT JOIN parts p ON p.id = i.part_id
	WHERE v.id = ? AND (EXISTS (SELECT 1 FROM files f WHERE f.id = s.file_id AND f.state = 'present')
		OR s.file_id IS NULL AND (t.kind = 'movie' OR t.keep_up_to_date = 1) AND i.dropped_at IS NULL AND p.dropped_at IS NULL
		AND ` + SlotKeptSQL("i.keep_up_to_date = 1 AND (p.id IS NULL OR p.keep_up_to_date = 1)") + `)`

// OtherCopies says, for v the 4K copy of its title, the highest resolution
// the title's other copies take for each Item they hold or still want. Any
// other Version gets nil.
func OtherCopies(ctx context.Context, q interface {
	database.Lister
	database.Querier
}, v Version) (map[int64]int, error) {
	if !v.FourK {
		return nil, nil
	}
	vs, err := database.Select[Version](ctx, q, "versions", "title_id = ? AND id <> ? AND four_k = 0", v.TitleID, v.ID)
	if err != nil {
		return nil, err
	}
	out := map[int64]int{}
	for _, o := range vs {
		if o.Edition != v.Edition || otherDub(v, o) || otherDub(o, v) {
			continue
		}
		var pr PickRules
		if err := LoadPickRules(ctx, q, o.PickRulesID, &pr); err != nil {
			return nil, err
		}
		top := 0
		for _, s := range AllowedSteps(pr.Body) {
			top = max(top, stepResolution(s))
		}
		if err := coveredItems(ctx, q, o.ID, func(item int64) { out[item] = max(out[item], top) }); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// otherDub says added was added for audio languages of its own. A main copy's
// are only its Library folder's default, so they do not tell copies apart.
func otherDub(added, from Version) bool {
	if added.IsMain || len(added.AudioLanguages) == 0 {
		return false
	}
	a, b := slices.Clone(added.AudioLanguages), slices.Clone(from.AudioLanguages)
	slices.Sort(a)
	slices.Sort(b)
	return !slices.Equal(a, b)
}

func coveredItems(ctx context.Context, q database.Lister, versionID int64, each func(int64)) error {
	rows, err := q.QueryContext(ctx, coveredItemsSQL, versionID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return err
		}
		each(id)
	}
	return rows.Err()
}

// WaitersTx splits the Slots waiting on the Release by what a verdict for
// slotID speaks for: with lists those of its Version and, for music, its
// album, since each album is judged alone. elsewhere says another one waits too.
func WaitersTx(tx *sql.Tx, releaseID, slotID int64) (with []int64, elsewhere bool, err error) {
	rows, err := tx.Query(`SELECT w.id, w.version_id = s.version_id AND (i.kind <> 'track' OR wi.part_id IS i.part_id)
		FROM slots w JOIN items wi ON wi.id = w.item_id JOIN slots s ON s.id = ? JOIN items i ON i.id = s.item_id
		WHERE w.held_release_id = ? AND w.state = 'held'`, slotID, releaseID)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var same bool
		if err := rows.Scan(&id, &same); err != nil {
			return nil, false, err
		}
		if same {
			with = append(with, id)
		} else {
			elsewhere = true
		}
	}
	return with, elsewhere, rows.Err()
}

func (v *Verdict) leaveToOtherCopy(rel ReleaseFacts, rules PickRulesBody, other int) {
	if why := LeftToOtherCopy(rel, rules, other); why != "" {
		v.add("step", "other_copy", "fail", why, 0)
	}
}

// LeftToOtherCopy says why a 4K copy does not take a Release another copy of
// the Item covers: that copy takes up to other (0: none does), and a Release
// no better would be fetched twice. "" when it may take it, as when the rules
// take no 2160p at all.
func LeftToOtherCopy(rel ReleaseFacts, rules PickRulesBody, other int) string {
	step := StepFor(rel.Parse)
	res := stepResolution(step)
	if i := stepIndex(rules, step); i < 0 || !rules.Steps[i].Allowed || res == 0 || res == 2160 || res > other {
		return ""
	}
	if !slices.ContainsFunc(AllowedSteps(rules), func(s string) bool { return stepResolution(s) == 2160 }) {
		return ""
	}
	return fmt.Sprintf("%s is left to the other copy; this 4K copy waits for 2160p", StepWord(step))
}

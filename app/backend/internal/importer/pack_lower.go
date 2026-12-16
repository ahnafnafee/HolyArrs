package importer

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A long pack is named for its best episodes; the oldest may only exist in a
// lower size. Such a file is honest enough when its real quality is a step the
// Pick rules allow: it is imported as what it is (#1180), as Sonarr reads a
// file's real size over its name. It replaces a copy in place only when it
// is better than that copy, and single releases keep the refusal.

// packLower returns the size a pack's file really is when it is below the size
// its names claim and the Pick rules allow it, else 0, and the step it is. p
// is the file's parse with the release's quality filled in.
func packLower(p releasename.Result, rules mediafiles.PickRulesBody, facts map[string]any) (int, string) {
	shown := mediafiles.Info{Width: factInt(facts, "width"), Height: factInt(facts, "height"), DisplayWidth: factInt(facts, "display_width")}
	real := shown.Resolution()
	if real <= 0 || p.Resolution.Value <= real {
		return 0, ""
	}
	p.Resolution = releasename.Field[int]{Value: real, Conf: releasename.Sure}
	step := mediafiles.StepFor(p)
	if !slices.ContainsFunc(rules.Steps, func(s mediafiles.Step) bool { return s.Allowed && s.Quality == step }) {
		return 0, ""
	}
	return real, step
}

// beatsCopies reports whether step ranks above every copy in place, as
// Sonarr replaces a file only with a better one. A copy of unknown quality
// is never replaced this way.
func beatsCopies(rules mediafiles.PickRulesBody, step string, olds []mediafiles.File) bool {
	idx := slices.IndexFunc(rules.Steps, func(s mediafiles.Step) bool { return s.Quality == step })
	for _, o := range olds {
		_, oIdx := mediafiles.StepOf(mediafiles.JudgeName(fileName(o), o.MediaInfo), rules)
		if idx < 0 || oIdx < 0 || mediafiles.RankStep(rules, idx) <= mediafiles.RankStep(rules, oIdx) {
			return false
		}
	}
	return true
}

var sizeWords = regexp.MustCompile(`(?i)(^|[^a-z0-9])(?:(?:2160|1440|1080|720)[pi]|4k|uhd|(?:3840|1920|1280)x(?:2160|1080|720))($|[^a-z0-9])`)

// sizedName is name with the sizes it claims replaced by the real one, so a
// later rescan or upgrade check does not take the claim for the truth.
func sizedName(name string, real int) string {
	to := fmt.Sprintf("${1}%dp${2}", real)
	// Twice: two sizes side by side share the character between them.
	name = sizeWords.ReplaceAllString(sizeWords.ReplaceAllString(name, to), to)
	// "2160p.UHD" says one thing twice; keep one.
	size := fmt.Sprintf("%dp", real)
	for _, sep := range []string{".", " ", "_", "-"} {
		name = strings.ReplaceAll(name, size+sep+size, size)
	}
	return name
}

func sizedPath(target string, real int) string {
	return filepath.Join(filepath.Dir(target), sizedName(filepath.Base(target), real))
}

// notAgainForTx keeps the same pack from being grabbed again as the better
// copy of the episodes it just filled with less than its name said.
func notAgainForTx(tx *sql.Tx, releaseID int64, slotIDs []int64) error {
	_, err := tx.Exec(`UPDATE releases SET verdict = json_set(COALESCE(verdict, '{}'), '$.turned_down_reason',
		COALESCE(json_extract(verdict, '$.turned_down_reason'), 'these episodes are smaller in it than its name says'), '$.turned_down_slot_ids',
		(SELECT json_group_array(value) FROM (SELECT value FROM json_each(COALESCE(json_extract(verdict, '$.turned_down_slot_ids'), '[]'))
		UNION SELECT value FROM json_each(?)))), updated_at = ? WHERE id = ?`, jsonIDs(slotIDs), database.FormatTime(time.Now()), releaseID)
	return err
}

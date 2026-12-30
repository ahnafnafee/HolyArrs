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

// packActual returns the class a pack's file is judged by when it is below the
// size p claims, else 0, and the step that class is. p is the file's parse
// with the release's quality filled in; a file named 1440p keeps that size, so
// the claim is compared with the class (1080p), as it always was.
func packActual(p releasename.Result, facts map[string]any) (int, string) {
	real := pictureOf(facts).class()
	if real <= 0 || p.Resolution.Value <= real {
		return 0, ""
	}
	p.Resolution = releasename.Field[int]{Value: real, Conf: releasename.Sure}
	return real, mediafiles.StepFor(p)
}

// packSmaller settles a pack file lieWhy refused for why. Only a file whose
// picture measured smaller than its name (smaller) is taken as its class: when
// the Pick rules allow that step and it beats the copies in place. When the
// rules leave the step out, the reason names it; anything else keeps why.
func packSmaller(why string, smaller bool, p releasename.Result, pr mediafiles.PickRules, facts map[string]any, olds []mediafiles.File) (int, string) {
	if !smaller {
		return 0, why
	}
	real, step := packActual(p, facts)
	switch allowed := stepAllowed(pr.Body, step); {
	case real > 0 && allowed && beatsCopies(pr.Body, step, olds):
		return real, ""
	case real > 0 && !allowed && step != "":
		return 0, notAllowedAs(why, step, pr.Name)
	}
	return 0, why
}

func stepAllowed(rules mediafiles.PickRulesBody, step string) bool {
	return slices.ContainsFunc(rules.Steps, func(s mediafiles.Step) bool { return s.Allowed && s.Quality == step })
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

// lessThanAsked says why a file just placed is less than its release was
// taken for: smaller than its name says (packActual), or without the audio
// asked for. "" when it is neither.
func lessThanAsked(lower int, holdsAudio bool) string {
	switch {
	case lower > 0:
		return "these episodes are smaller in it than its name says"
	case !holdsAudio:
		return "its file does not have the audio language asked for"
	}
	return ""
}

// notAgainForTx keeps the same release from being grabbed again as the better
// copy of the Slots it just filled with less than was asked for. One already turned
// down whole stays so.
func notAgainForTx(tx *sql.Tx, releaseID int64, slotIDs []int64, why string) error {
	_, err := tx.Exec(`UPDATE releases SET verdict = json_set(COALESCE(verdict, '{}'), '$.turned_down_reason',
		COALESCE(json_extract(verdict, '$.turned_down_reason'), ?), '$.turned_down_slot_ids',
		(SELECT json_group_array(value) FROM (SELECT value FROM json_each(COALESCE(json_extract(verdict, '$.turned_down_slot_ids'), '[]'))
		UNION SELECT value FROM json_each(?)))), updated_at = ?
		WHERE id = ? AND (state != 'turned_down' OR json_extract(verdict, '$.turned_down_slot_ids') IS NOT NULL)`, why, jsonIDs(slotIDs), database.FormatTime(time.Now()), releaseID)
	return err
}

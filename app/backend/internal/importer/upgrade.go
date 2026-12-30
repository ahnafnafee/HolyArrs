package importer

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// HoldingDir is the folder name where replaced files wait before removal.
const HoldingDir = ".holyarrs-replaced"

// ProcessingDir is the hidden folder at the root of a Library folder where
// plugins write changed files. It sits on the same disk as the videos, so
// swapping a changed file in is a rename, never a copy of a whole film.
const ProcessingDir = ".holyarrs-processing"

type upgrade struct {
	rules   mediafiles.PickRulesBody
	old     *mediafiles.File
	oldName string
	relName string
	lie     string
	facts   map[string]map[string]any
	copyWhy string
}

func checkUpgrade(ctx context.Context, db *sql.DB, sl mediafiles.Slot, ver mediafiles.Version, d domain.Download, dr domain.Downloader, root string, plan []mediafiles.PlanStep, cands []Candidate, fakes fakeRules, minutes int, original string, names ...string) (upgrade, error) {
	u := upgrade{facts: map[string]map[string]any{}}
	var pr mediafiles.PickRules
	if err := database.Get(ctx, db, "pick_rules", ver.PickRulesID, &pr); err != nil {
		return u, err
	}
	u.rules = pr.Body
	if d.ReleaseID != nil {
		_ = db.QueryRowContext(ctx, "SELECT name FROM releases WHERE id = ?", *d.ReleaseID).Scan(&u.relName)
	}
	if sl.FileID != nil {
		var f mediafiles.File
		if err := database.Get(ctx, db, "files", *sl.FileID, &f); err == nil && f.State == "present" {
			u.old = &f
			u.oldName = strings.TrimSuffix(filepath.Base(f.RelativePath), filepath.Ext(f.RelativePath))
			if f.ReleaseName != nil && *f.ReleaseName != "" {
				u.oldName = *f.ReleaseName
			}
		}
	}
	var claimed int64
	if d.ReleaseID != nil {
		_ = db.QueryRowContext(ctx, "SELECT COALESCE(size, 0) FROM releases WHERE id = ?", *d.ReleaseID).Scan(&claimed)
	}
	mismatch := fakes.claimMismatch(claimed, cands)
	for i := range plan {
		if plan[i].Method != "hardlink" {
			continue
		}
		if u.old != nil && u.old.Protected {
			u.copyWhy = "the copy in place is protected; choose another Version for an upgrade"
			plan[i].Method, plan[i].TargetPath = "refuse", ""
			plan[i].Why = append(plan[i].Why, u.copyWhy)
			continue
		}
		if sourceNotPresent(root, cands, plan[i].SourceFile) || switchedOffAt(d, dr, root, plan[i].SourceFile) {
			plan[i].Method, plan[i].TargetPath = "refuse", ""
			plan[i].Why = append(plan[i].Why, NotPresentYetWhy)
			continue
		}
		if copyInProgress(cands, plan[i].SourceFile) {
			plan[i].Method, plan[i].TargetPath = "refuse", ""
			plan[i].Why = append(plan[i].Why, CopyingWhy)
			continue
		}
		facts := InspectFacts(plan[i].SourceFile, original)
		u.facts[plan[i].SourceFile] = facts
		if sampleByLength(facts, fakes.lengthMinutes(minutes)) {
			plan[i].Method, plan[i].TargetPath = "refuse", ""
			plan[i].Why = append(plan[i].Why, "a sample, not the full video (it plays "+lengthWords(factInt(facts, "runtime_seconds"))+")")
			continue
		}
		why := copyRefusal(ver, filepath.Base(plan[i].SourceFile), u.relName, d.ConfirmedEdition, facts)
		if unread := unreadOr(why, facts, plan[i].SourceFile); unread != why {
			// A refused file that cannot be opened says that, not what its unread audio or edition lacks.
			plan[i].Method, plan[i].TargetPath = "refuse", ""
			plan[i].Why = append(plan[i].Why, unread)
			continue
		}
		if why == "" && u.old != nil {
			newer := releasename.Parse(u.relName, releasename.Hints{}).Edition
			if edition, _ := facts["edition"].(string); edition != "" {
				newer = []string{edition}
			}
			if old := mediafiles.CopyCut(u.old.RelativePath, u.old.MediaInfo); CutKey(old) != "" && !releasename.SameCut(newer, old) {
				why = "the new edition differs from the copy in place; choose another Version"
			}
		}
		if why != "" {
			if w := fakes.wrongAudioWhy(why, plan[i].SourceFile, facts, ver.AudioLanguages); w != "" {
				why, u.lie = w, w
			} else {
				u.copyWhy = why
			}
			plan[i].Method, plan[i].TargetPath = "refuse", ""
			plan[i].Why = append(plan[i].Why, why)
			continue
		}
		why, err := fakes.fakeFileOf(plan[i].SourceFile, false, minutes, u.relName)
		if err != nil {
			plan[i].Method, plan[i].TargetPath = "refuse", ""
			plan[i].Why = append(plan[i].Why, unreadable(plan[i].SourceFile, err))
			continue
		}
		if why == "" {
			why = mismatch
		}
		if why != "" {
			u.lie = why
			plan[i].Method, plan[i].TargetPath = "refuse", ""
			plan[i].Why = append(plan[i].Why, why)
			continue
		}
		name := strings.TrimSuffix(filepath.Base(plan[i].SourceFile), filepath.Ext(plan[i].SourceFile))
		why = lieOf(name, u.relName, u.old != nil, u.oldName, u.rules, facts)
		if why != "" {
			u.lie = why
			plan[i].Method, plan[i].TargetPath = "refuse", ""
			plan[i].Why = append(plan[i].Why, why)
			continue
		}
		// Not a fake check, so it also counts with those turned off.
		if why := splitMovieWhy(plan[i].SourceFile, cands, factInt(facts, "runtime_seconds"), minutes, names...); why != "" {
			u.copyWhy = why
			plan[i].Method, plan[i].TargetPath = "refuse", ""
			plan[i].Why = append(plan[i].Why, why)
			continue
		}
		if fakes.on {
			langs := append(slices.Concat(u.rules.Language.Wanted, ver.AudioLanguages), nameExcuses(plan[i].SourceFile, u.relName, facts)...)
			if why := heldWhy(facts, minutes, original, langs); why != "" {
				u.copyWhy = why
				plan[i].Method, plan[i].TargetPath = "refuse", ""
				plan[i].Why = append(plan[i].Why, why)
				continue
			}
		}
		if u.old != nil {
			id := u.old.ID
			plan[i].ReplacesFileID = &id
		}
	}
	return u, nil
}

// CutKey is the EditionKey an upgrade compares with the copy in place, here and when a Release is chosen. A remaster is the same cut restored, a Criterion release names who put the disc out, and a release that names no cut is most likely the theatrical one, so none of them names a cut there.
func CutKey(edition string) string {
	switch k := releasename.EditionKey(edition); k {
	case "remastered", "theatrical", "criterion":
		return ""
	default:
		return k
	}
}

func lieOf(name, relName string, hasOld bool, oldName string, rules mediafiles.PickRulesBody, facts map[string]any) string {
	why, _ := lieWhy(name, relName, hasOld, oldName, rules, facts)
	return why
}

// lieWhy is lieOf, and whether the file was refused because its header shows
// a smaller picture than its name claims, so a pack can say more without
// reading the reason back.
func lieWhy(name, relName string, hasOld bool, oldName string, rules mediafiles.PickRulesBody, facts map[string]any) (string, bool) {
	name = mediafiles.RemuxName(name, relName)
	fStep, fIdx := mediafiles.StepOf(name, rules)
	fp := releasename.Parse(name, releasename.Hints{}).Resolution
	pic := pictureOf(facts)
	if size := pic.size(); size > 0 {
		// A sure size in the Release name wins over the file name's.
		claim, byRelease := fp, false
		if relName != "" {
			if rp := releasename.Parse(relName, releasename.Hints{}).Resolution; rp.Conf == releasename.Sure && rp.Value > 0 {
				claim, byRelease = rp, true
			}
		}
		if claim.Conf == releasename.Sure && claim.Value > size {
			return smallerWhy(pic, claim.Value, byRelease), true
		}
	} else if relName != "" {
		rp := releasename.Parse(relName, releasename.Hints{}).Resolution
		fr, rr := fp.Value, rp.Value
		if fp.Conf == releasename.Sure && rp.Conf == releasename.Sure && fr > 0 && rr > fr {
			return fmt.Sprintf("file is %dp, name said %dp", fr, rr), false
		}
	}
	sure := releasename.Parse(name, releasename.Hints{}).Source.Conf == releasename.Sure
	if fIdx >= 0 && sure && hasOld {
		if oStep, oIdx := mediafiles.StepOf(oldName, rules); mediafiles.RankStep(rules, oIdx) > mediafiles.RankStep(rules, fIdx) {
			return fmt.Sprintf("file is %s, lower than the copy in place (%s)", mediafiles.StepWord(fStep), mediafiles.StepWord(oStep)), false
		}
	}
	if hasOld {
		if step := belowRules(rules, oldName, name, relName); step != "" {
			return fmt.Sprintf("file is %s, which this Version's Pick rules don't allow, so it can't replace the copy in place; choose another Version", mediafiles.StepWord(step)), false
		}
	}
	return "", false
}

// smallerWhy says the picture the header shows is smaller than the size a
// name claimed, with the frame as read, so a 2560x1440 file is not called 1080p.
func smallerWhy(pic picture, claim int, byRelease bool) string {
	size := pic.size()
	switch {
	case pic.squeezed() && byRelease:
		return fmt.Sprintf("file is %dp (%dx%d, shown as %dx%d), the Release name said %dp", size, pic.w, pic.h, pic.shown, pic.h, claim)
	case pic.squeezed():
		return fmt.Sprintf("file is %dp (%dx%d, shown as %dx%d), its file name said %dp", size, pic.w, pic.h, pic.shown, pic.h, claim)
	case byRelease:
		return fmt.Sprintf("file is %dp (%dx%d), the Release name said %dp", size, pic.w, pic.h, claim)
	default:
		return fmt.Sprintf("file is %dp (%dx%d), its file name said %dp", size, pic.w, pic.h, claim)
	}
}

// rulesNamed leads the Pick rules name notAllowedAs ends a reason with.
const rulesNamed = " it is not allowed by the Pick rules \""

// notAllowedAs adds to a pack file's smaller picture the step it really is,
// which these Pick rules leave out, so the person sees why it was not taken
// as what it is.
func notAllowedAs(why, step, rules string) string {
	return why + "; as " + mediafiles.StepWord(step) + rulesNamed + rules + "\""
}

// WithoutRulesName is reason without the Pick rules name notAllowedAs put at
// its end: the name is a person's own words ("copy in place", "Import 4K")
// and must not be read as part of why a file waits.
func WithoutRulesName(reason string) string {
	if i := strings.Index(reason, rulesNamed); i >= 0 {
		return reason[:i+len(rulesNamed)] + "\""
	}
	return reason
}

// belowRules returns the step the names parse to when it sits below every step the rules allow, so a file meant for a lower Version can't replace this Version's copy.
// Unknown steps pass, and so does a file that is still better than a copy in place of known quality.
func belowRules(rules mediafiles.PickRulesBody, oldName string, names ...string) string {
	lowest := -1
	for i, s := range rules.Steps {
		if s.Allowed {
			lowest = i
			break
		}
	}
	if lowest < 0 {
		return ""
	}
	bad, top := "", -1
	for _, n := range names {
		if n == "" {
			continue
		}
		step, idx := mediafiles.StepOf(n, rules)
		if step == "" {
			continue
		}
		if idx < 0 || idx >= lowest {
			return ""
		}
		if idx > top {
			bad, top = step, idx
		}
	}
	if bad == "" {
		return ""
	}
	if _, oIdx := mediafiles.StepOf(oldName, rules); oIdx >= 0 && oIdx < top {
		return ""
	}
	return bad
}

func lossyOverLossless(newPath, relName string, old mediafiles.File, oldPath string, rules mediafiles.PickRulesBody) string {
	ext := strings.ToLower(filepath.Ext(newPath))
	newKind := audioKind(ext, newPath)
	if newKind == "lossless" {
		return ""
	}
	oldKind := audioKind(strings.ToLower(path.Ext(old.RelativePath)), oldPath)
	switch oldKind {
	case "unknown":
		oldKind = "lossless"
	case "":
		if step, _ := mediafiles.StepOf(fileName(old), rules); step == "lossless" || step == "lossless_hires" {
			oldKind = "lossless"
		}
	}
	if oldKind != "lossless" {
		return ""
	}
	if newKind == "unknown" {
		return fmt.Sprintf("the format of the file (%s) could not be read, so it may not replace the lossless copy in place", strings.TrimPrefix(ext, "."))
	}
	if newKind == "" {
		if step, _ := mediafiles.StepOf(relName, rules); !strings.HasPrefix(step, "lossy_") {
			return ""
		}
	}
	return fmt.Sprintf("file is lossy (%s), lower than the lossless copy in place", strings.TrimPrefix(ext, "."))
}

func audioKind(ext, p string) string {
	switch {
	case losslessExts[ext]:
		return "lossless"
	case lossyExts[ext]:
		return "lossy"
	case ext == ".m4a" || ext == ".mka" || ext == ".mp4":
		if p == "" {
			return "unknown"
		}
		if l, known := fileLossless(p); known {
			if l {
				return "lossless"
			}
			return "lossy"
		}
		return "unknown"
	}
	return ""
}

func fileLossless(p string) (lossless, known bool) {
	info, err := mediafiles.Inspect(p)
	if err != nil {
		return false, false
	}
	return info.Lossless()
}

var (
	lossyExts    = map[string]bool{".mp3": true, ".mp2": true, ".aac": true, ".ogg": true, ".oga": true, ".opus": true, ".wma": true, ".mpc": true}
	losslessExts = map[string]bool{".flac": true, ".wav": true, ".aiff": true, ".aif": true, ".ape": true, ".wv": true, ".dsf": true, ".dff": true, ".alac": true, ".tak": true}
)

// renameFile never replaces a file at the target. A plain rename does on
// Linux, so putting an old copy back over a spot a new copy already took
// would destroy the new one.
var renameFile = renameNoReplace

var crashAt func(stage string) error

func holdPath(libPath, rel string, now time.Time) (string, error) {
	from := filepath.Join(libPath, filepath.FromSlash(rel))
	to := filepath.Join(libPath, HoldingDir, now.UTC().Format("2006-01-02"), filepath.FromSlash(rel))
	if !under(libPath, from) || !under(filepath.Join(libPath, HoldingDir), to) ||
		!insideReal(libPath, filepath.Dir(from)) || !insideReal(libPath, filepath.Dir(to)) {
		return "", fmt.Errorf("%q is outside the Library folder", rel)
	}
	base := to
	for n := 1; ; n++ {
		if _, err := os.Lstat(to); errors.Is(err, os.ErrNotExist) {
			return to, nil
		} else if err != nil {
			return "", err
		}
		to = fmt.Sprintf("%s.%d", base, n)
	}
}

// HoldPath returns where a replaced file is held.
func HoldPath(libPath, rel string, now time.Time) (string, error) { return holdPath(libPath, rel, now) }

// moveFile moves from to to and never replaces a file already at to.
func moveFile(from, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o777); err != nil {
		return err
	}
	err := renameFile(from, to)
	if err == nil || errors.Is(err, os.ErrNotExist) {
		return err
	}
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("%s is taken; HolyArrs never replaces a file: %w", to, err)
	}
	if cerr := copyFile(from, to); cerr != nil {
		return fmt.Errorf("rename failed (%v), copy failed (%v)", err, cerr)
	}
	return os.Remove(from)
}

func holdAside(libPath, rel string, now time.Time) (string, error) {
	to, err := holdPath(libPath, rel, now)
	if err != nil {
		return "", err
	}
	if err := moveFile(filepath.Join(libPath, filepath.FromSlash(rel)), to); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	return to, nil
}

func (im *Importer) reject(ctx context.Context, imp *mediafiles.Import, sl mediafiles.Slot, d domain.Download, why string, by domain.Actor,
	hasFile, keepLooking bool) (mediafiles.SlotState, error) {
	to := mediafiles.SlotRejected
	if d.ReleaseID == nil {
		to = mediafiles.SlotWanted // added outside: nothing would take it out of Rejected
	}
	if hasFile {
		to = mediafiles.SlotInLibrary
	}
	imp.State, imp.Mode = "rejected", "auto"
	err := im.Store.Write(ctx, func(tx *sql.Tx) error {
		if _, err := database.Insert(tx, "imports", imp, by); err != nil {
			return err
		}
		if d.ReleaseID != nil {
			// A wrong language is wrong for this Version only: another one may want the Release.
			if strings.HasPrefix(why, wrongAudioLead) {
				if err := turnDownForTx(tx, *d.ReleaseID, []int64{sl.ID}, why, by); err != nil {
					return err
				}
			} else if _, err := tx.Exec(`UPDATE releases SET state = 'turned_down',
				verdict = json_remove(json_set(COALESCE(verdict, '{}'), '$.turned_down_reason', ?), '$.turned_down_slot_ids'),
				updated_at = ?, updated_by = ? WHERE id = ?`, why, database.FormatTime(time.Now()), actorText(by), *d.ReleaseID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec("UPDATE slots SET active_download_id = NULL WHERE id = ?", sl.ID); err != nil {
			return err
		}
		if sl.State == mediafiles.SlotDownloading {
			if err := mediafiles.MoveSlotTx(tx, sl.ID, mediafiles.SlotImporting, "importing", by); err != nil {
				return err
			}
		}
		if err := mediafiles.MoveSlotTx(tx, sl.ID, to, why, by); err != nil {
			return err
		}
		if hasFile && keepLooking && !sl.GoodEnough {
			to = mediafiles.SlotBetterWanted
			return mediafiles.MoveSlotTx(tx, sl.ID, to, why+"; the copy in place stays and a better one is sought", by)
		}
		return nil
	})
	return to, err
}

func actorText(a domain.Actor) string {
	b, _ := json.Marshal(a)
	return string(b)
}

// InsideReal reports whether p is inside root after links are resolved.
func InsideReal(root, p string) bool { return insideReal(root, p) }

// originalsMatch says the download's own files are about the size its Release
// claimed. When they are not, the originals are imported so they are refused.
func (im *Importer) originalsMatch(ctx context.Context, db *sql.DB, d domain.Download) bool {
	if d.ReleaseID == nil {
		return true
	}
	var claimed int64
	_ = db.QueryRowContext(ctx, "SELECT COALESCE(size, 0) FROM releases WHERE id = ?", *d.ReleaseID).Scan(&claimed)
	var cands []Candidate
	for _, f := range d.FilesSeen {
		cands = append(cands, Candidate{Path: f.Name, Size: f.Size})
	}
	return im.refuseFakes(ctx, db).claimMismatch(claimed, cands) == ""
}

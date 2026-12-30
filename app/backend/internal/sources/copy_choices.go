package sources

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// protectedChoiceErr is the error for choosing a Release into a Slot whose copy is protected. It wraps ErrBusy so callers treat it as a lost race.
// lookOnlyChoiceErr refuses a choice for a Slot whose Library folder is look-only: nothing is ever downloaded into it.
func lookOnlyChoiceErr() error {
	return fmt.Errorf("%w: %w", ErrBusy, mediafiles.ErrLookOnly)
}

func protectedChoiceErr() error {
	return fmt.Errorf("%w: the copy in this Slot is protected", ErrBusy)
}

// choiceStateTx reads a Slot's state inside the write that chooses for it, and refuses when its Title is not active or its copy is protected. Checking in the same transaction keeps a protection set meanwhile from being overwritten.
func choiceStateTx(tx *sql.Tx, slotID int64) (mediafiles.SlotState, error) {
	slotState, titleState, protected, err := mediafiles.SlotChoiceFacts(tx, slotID)
	if err != nil {
		return "", err
	}
	if titleState != "active" {
		return mediafiles.SlotState(slotState), fmt.Errorf("%w: the Title is %s", ErrBusy, strings.ReplaceAll(titleState, "_", " "))
	}
	if protected {
		return mediafiles.SlotState(slotState), protectedChoiceErr()
	}
	// A look-only Library folder never takes a download, so nothing is ever chosen for it.
	if mediafiles.SlotLookOnly(context.Background(), tx, slotID) {
		return mediafiles.SlotState(slotState), lookOnlyChoiceErr()
	}
	return mediafiles.SlotState(slotState), nil
}

// slotHasProtectedCopy reports whether the Slot's current file is protected.
func slotHasProtectedCopy(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, slotID int64) bool {
	protected, err := mediafiles.SlotCopyProtected(ctx, db, slotID)
	return err == nil && protected
}

// refuseCopyChoice turns a verdict into a refusal with one copy-step reason and clears everything that would let it win.
func refuseCopyChoice(v mediafiles.Verdict, rule, detail string) mediafiles.Verdict {
	v.Reasons = append(v.Reasons, mediafiles.Reason{Step: "copy", Rule: rule, Effect: "fail", Detail: detail})
	v.Passed, v.Outcome, v.HoldUntil, v.Rank = false, "refused", nil, 0
	return v
}

// copyChoiceVerdict adds the checks that depend on the Version a movie or show is chosen for, and on the edition of the copy in place. A wrong or unclear edition refuses a movie Release. A name that clearly lacks an audio language the Version needs is refused; an unclear one only warns, because the media inspected at import decides. A Version with no languages of its own follows those its Quality Rules want.
func copyChoiceVerdict(ti mediafiles.Title, ver mediafiles.Version, rules mediafiles.LanguageRule, copyEdition string, rel mediafiles.ReleaseFacts, v mediafiles.Verdict, strict bool) mediafiles.Verdict {
	movie := ti.Kind == "" || ti.Kind == "movie"
	if !movie && ti.Kind != "show" {
		return v
	}
	if movie {
		// The importer refuses an upgrade whose edition differs from the copy in
		// place even when it fits the Version, so both are checked here first. A
		// copy that names no cut (Remastered, Theatrical, Criterion) stops neither.
		if importer.CutKey(copyEdition) == "" {
			copyEdition = ""
		}
		for _, w := range []struct{ edition, this, sel string }{
			{strings.TrimSpace(ver.Edition), "this Version", "the selected Version"},
			{strings.TrimSpace(copyEdition), "the copy in place", "the copy in place"},
		} {
			if w.edition == "" {
				continue
			}
			editions := rel.Parse.Edition
			switch {
			case w.this == "the copy in place" && releasename.SameCut(editions, w.edition):
				v.Reasons = append(v.Reasons, mediafiles.Reason{Step: "copy", Rule: "edition", Effect: "pass", Detail: "edition matches " + w.this})
			case len(editions) == 0:
				return refuseCopyChoice(v, "edition_unknown", "edition is unknown; choose a Release that states the edition for "+w.this)
			case len(editions) > 1:
				return refuseCopyChoice(v, "edition_ambiguous", "edition is ambiguous for "+w.sel)
			case w.this == "this Version" && releasename.IsEdition(editions[0], w.edition):
				v.Reasons = append(v.Reasons, mediafiles.Reason{Step: "copy", Rule: "edition", Effect: "pass", Detail: "edition matches " + w.this})
			default:
				return refuseCopyChoice(v, "edition_wrong", "edition does not match "+w.sel)
			}
		}
	}
	original := ""
	if ti.OriginalLanguage != nil {
		original = *ti.OriginalLanguage
	}
	if len(ver.AudioLanguages) == 0 {
		return rulesAudioVerdict(rules, original, rel.Parse, v, strict)
	}
	return audioChoiceVerdict(ver.AudioLanguages, original, rel.Parse, v, strict)
}

// rulesAudioVerdict is audioChoiceVerdict for a Version that follows its Quality Rules: any one language they want is enough. Judge already refused names clearly in another language, so what is left to doubt is DUAL, MULTI or no language word. When the original language is fine too, those names hold it: they are never refused, and rank last only while the rules wait for a wanted language.
func rulesAudioVerdict(r mediafiles.LanguageRule, original string, p releasename.Result, v mediafiles.Verdict, strict bool) mediafiles.Verdict {
	if !v.Passed || !r.AsksLanguage() || r.NameShows(p, original) {
		return v
	}
	if r.OriginalOK {
		v.AudioUnsure = r.WaitDays > 0
		return v
	}
	v.AudioUnsure = true
	names := make([]string, len(r.Wanted))
	for i, l := range r.Wanted {
		if !releasename.ReadsLanguage(l) {
			return v // no name can show this one
		}
		names[i] = mediafiles.LanguageName(l)
	}
	if strict {
		return refuseCopyChoice(v, "audio_language_unclear", "the name does not show "+strings.Join(names, " or ")+" audio, and Search settings ask for names that show it")
	}
	return v
}

// audioChoiceVerdict checks the audio languages a Version needs against the languages a Release name claims. A name with no language is read as the original language. MULTI, or a DUAL name that names no language, may hold any language, so a gap there only warns; a MULTI whose Source says what MULTi means there holds those languages only.
func audioChoiceVerdict(need []string, original string, p releasename.Result, v mediafiles.Verdict, strict bool) mediafiles.Verdict {
	if len(need) == 0 {
		return v
	}
	// A "Dubbed" name is not in the original language, though the rest of this assumes it.
	if len(p.Languages) == 0 && mediafiles.DubbedAway(p, original) && slices.Contains(need, original) {
		return refuseCopyChoice(v, "audio_language_missing", "the name has no "+mediafiles.LanguageName(original)+" audio, which this Version needs")
	}
	have := slices.Clone(p.Languages)
	unclear := p.Has("multi") && !p.Has("multi_known") || p.Has("dual") && len(have) == 0
	// A MULTi the Source describes still carries the original audio next to its listed languages.
	if (len(have) == 0 || p.Has("dual") || p.Has("multi_known")) && original != "" {
		have = append(have, original)
	}
	// A language names never show (the reader does not know it) cannot be clearly missing.
	missing, unread := "", ""
	for _, l := range need {
		if slices.Contains(have, l) {
			continue
		}
		if releasename.ReadsLanguage(l) {
			missing = l
			break
		}
		if unread == "" {
			unread = l
		}
	}
	switch {
	case missing == "" && unread == "":
		return v
	case missing == "":
		// Only a name that shows no readable language is unsure here: one that
		// shows the readable ones already beats MULTI or DUAL.
		v.AudioUnsure = unclear || len(p.Languages) == 0
		v.Reasons = append(v.Reasons, mediafiles.Reason{Step: "copy", Rule: "audio_language_hint", Effect: "warn",
			Detail: "Release names do not show " + mediafiles.LanguageName(unread) + " audio; inspected media decides at import"})
		return v
	case (unclear || len(have) == 0) && strict && missing != original:
		return refuseCopyChoice(v, "audio_language_unclear", "the name does not show "+mediafiles.LanguageName(missing)+" audio, and Search settings ask for names that show it")
	case len(have) == 0:
		v.AudioUnsure = true
		v.Reasons = append(v.Reasons, mediafiles.Reason{Step: "copy", Rule: "audio_language_hint", Effect: "warn",
			Detail: "no language in the name and the original language is unknown; inspected media decides at import"})
		return v
	case unclear:
		v.AudioUnsure = true
		v.Reasons = append(v.Reasons, mediafiles.Reason{Step: "copy", Rule: "audio_language_hint", Effect: "warn",
			Detail: "MULTI or DUAL may hold " + mediafiles.LanguageName(missing) + " audio; inspected media decides at import"})
		return v
	}
	return refuseCopyChoice(v, "audio_language_missing", "the name has no "+mediafiles.LanguageName(missing)+" audio, which this Version needs")
}

// withVersionAudio returns the rules body with the Version's audio languages added to the wanted languages, so a French Version of an English title passes French names. The list is copied: the shared body is never written.
func withVersionAudio(body mediafiles.PickRulesBody, audio []string) mediafiles.PickRulesBody {
	if len(audio) == 0 {
		return body
	}
	wanted := slices.Clip(slices.Clone(body.Language.Wanted))
	for _, l := range audio {
		if !slices.Contains(wanted, l) {
			wanted = append(wanted, l)
		}
	}
	body.Language.Wanted = wanted
	return body
}

// copyEditionOf is the cut of a Slot's copy in place (mediafiles.CopyCut). A copy whose
// name gives no step has no Current, so its file is read for the edition the
// importer checks at an upgrade.
func copyEditionOf(ctx context.Context, db *sql.DB, cur *mediafiles.Current, hasFile bool, sl mediafiles.Slot) string {
	if cur != nil {
		return cur.Edition
	}
	if !hasFile || sl.FileID == nil {
		return ""
	}
	var f mediafiles.File
	if mediafiles.LoadFile(ctx, db, *sl.FileID, &f) != nil {
		return ""
	}
	return mediafiles.CopyCut(f.RelativePath, f.MediaInfo)
}

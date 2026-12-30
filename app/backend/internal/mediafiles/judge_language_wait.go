package mediafiles

import (
	"fmt"
	"slices"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// languageWait holds a Release that passed only on the original language
// while the rules want other languages and set a language wait: it
// waits WaitDays from when the Title came out (else from when the Release
// was posted). A person's own search skips the wait. It reports whether
// the Release is held.
func (v *Verdict) languageWait(rel ReleaseFacts, rules PickRulesBody, set SlotSet) bool {
	days := rules.Language.WaitDays
	if days <= 0 || !v.originalOnly {
		return false
	}
	if set.HandSearch {
		v.add("wait", "language_skipped", "pass", "language wait skipped: a person searched for this", 0)
		return false
	}
	from := rel.PublishedAt
	if set.OutSince != nil && !set.OutSince.IsZero() {
		from = *set.OutSince
	}
	until := from.Add(time.Duration(days) * 24 * time.Hour)
	if time.Now().Before(until) {
		v.HoldUntil = &until
		v.Passed, v.Outcome = true, "held"
		v.add("wait", "language_hold", "hold", fmt.Sprintf("only the original language; held until %s (%d day wait for a wanted language)", until.UTC().Format(time.RFC3339), days), 0)
		return true
	}
	v.add("wait", "language_over", "pass", "language wait is over; the original language is taken", 0)
	return false
}

// AsksLanguage says whether the rules want certain languages. Sonarr profiles
// and Radarr's "Any" come over as the list of every language a name can show,
// 26 at first and 57 now: such a list asks for none.
func (r LanguageRule) AsksLanguage() bool {
	return len(r.Wanted) > 0 && len(r.Wanted) < 26
}

// meetsLanguage says whether a file holds the audio it is wanted for: every
// language its Version asks for, else one of the rules' (or the original one,
// when that is fine). Only the file's own tracks can say it does not, so a
// track that names no language, or a name alone, leaves the file as it is. A
// file with no audio track at all holds none of them.
func meetsLanguage(p releasename.Result, rules PickRulesBody) bool {
	r := rules.Language
	if p.NoAudio {
		return len(p.VersionLanguages) == 0 && !r.AsksLanguage()
	}
	if p.Music != nil || len(p.AudioLanguages) == 0 || p.AudioUnlabelled {
		return true
	}
	if len(p.VersionLanguages) == 0 && (!r.AsksLanguage() || r.OriginalOK && p.OriginalLanguage == "") {
		return true
	}
	return holdsLanguage(p, p.VersionLanguages, r)
}

// holdsLanguage says whether a file's tracks, or what a Release's name says
// (no word means the original language), are the audio wanted.
func holdsLanguage(p releasename.Result, version []string, r LanguageRule) bool {
	langs := languagesOf(p)
	if len(p.AudioLanguages) == 0 && p.OriginalLanguage != "" && p.MoreAudio() {
		langs = append(slices.Clip(langs), p.OriginalLanguage)
	}
	if len(version) > 0 {
		return !slices.ContainsFunc(version, func(l string) bool { return !containsLanguage(langs, l) })
	}
	return slices.ContainsFunc(langs, func(l string) bool {
		return containsLanguage(r.Wanted, l) || r.OriginalOK && SameLanguage(l, p.OriginalLanguage)
	})
}

// languageUpgrade says whether a Release replaces a current file for its
// audio: the file lacks what is wanted and the Release's name shows it, or the
// rules set a language wait and the Release is in a wanted language that the
// original-language file is not in.
func languageUpgrade(rel releasename.Result, rules PickRulesBody, cur *Current) bool {
	if cur == nil || cur.parse == nil {
		return false
	}
	// Judge knows the title from the Release, a pack's comparison from the file.
	p := *cur.parse
	if p.OriginalLanguage == "" {
		p.OriginalLanguage = rel.OriginalLanguage
	}
	rel.OriginalLanguage = p.OriginalLanguage
	if !meetsLanguage(p, rules) {
		// A file without sound proves nothing about names like its own.
		if p.NoAudio {
			cur = &Current{}
		}
		return showsLanguage(rel, cur.Download, p.VersionLanguages, rules.Language)
	}
	want := rules.Language.Wanted
	if rules.Language.WaitDays <= 0 || !rules.Language.OriginalOK || len(want) == 0 {
		return false
	}
	hasWanted := func(langs []string) bool {
		return slices.ContainsFunc(langs, func(l string) bool { return containsLanguage(want, l) })
	}
	langs := languagesOf(p)
	return hasWanted(rel.Languages) && len(langs) > 0 && !hasWanted(langs)
}

// showsLanguage says whether a Release's name shows the audio that a file
// lacks. With no language word it is taken for the original one, and DUAL of a
// foreign title for the original and English. Both are guesses: they count for
// nothing when download, the Release the file came from, said just the same and
// was wrong. MULTi may be any mix, and so may DUAL of an English title.
func showsLanguage(rel releasename.Result, download string, version []string, r LanguageRule) bool {
	if len(rel.Languages) == 0 {
		dual, more := rel.Has("dual"), rel.MoreAudio()
		was := releasename.Parse(download, releasename.Hints{})
		switch {
		case DubbedAway(rel, rel.OriginalLanguage):
			return false
		case download != "" && len(was.Languages) == 0 && was.Has("dual") == dual && was.MoreAudio() == more:
			return false
		case dual && rel.OriginalLanguage != "" && rel.OriginalLanguage != "en":
			rel.Languages = []string{rel.OriginalLanguage, "en"}
		case dual || more && !rel.Has("original"):
			return false
		}
	}
	return holdsLanguage(rel, version, r)
}

// losesLanguage says whether a DUAL or MULTi name that shows no wanted language
// would replace a file whose tracks hold one. A Version's own languages are
// checked at import, before the file is replaced.
func losesLanguage(rel releasename.Result, rules PickRulesBody, cur *Current) bool {
	r := rules.Language
	if cur.parse == nil || len(cur.parse.VersionLanguages) > 0 || !r.AsksLanguage() || r.OriginalOK || !rel.MoreAudio() || r.NameShows(rel, cur.parse.OriginalLanguage) {
		return false
	}
	return slices.ContainsFunc(cur.parse.AudioLanguages, func(l string) bool {
		return slices.ContainsFunc(r.Wanted, func(w string) bool { return SameLanguage(l, w) && releasename.ReadsLanguage(w) })
	})
}

// NameShows says whether a Release's name shows one of the languages the rules
// want. A name with more audio tracks (DUAL, MULTi) holds the original one too.
func (r LanguageRule) NameShows(p releasename.Result, original string) bool {
	if p.OriginalLanguage == "" {
		p.OriginalLanguage = original
	}
	r.OriginalOK = false
	return showsLanguage(p, "", nil, r) || p.MoreAudio() && containsLanguage(r.Wanted, p.OriginalLanguage)
}

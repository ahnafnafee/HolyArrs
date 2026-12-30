package mediafiles

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// FieldError is a check failure on one field of a request. Field is a dotted
// path such as "name" or "body.protocol.prefer"; Text says what is wrong in
// plain words.
type FieldError struct {
	Field string
	Text  string
}

func (e *FieldError) Error() string { return e.Text }

func fieldErr(field, format string, args ...any) error {
	return &FieldError{Field: field, Text: fmt.Sprintf(format, args...)}
}

// MaxTraits bounds the traits a Pick rules list holds: the points list, must-have
// and never. Pushed and synced profiles carry hundreds of formats.
const MaxTraits = 256

// MaxPoints bounds every points value in Pick rules, both ways: a 32-bit
// number, as Sonarr and Radarr keep format scores.
const MaxPoints = math.MaxInt32

const (
	pickMaxText    = 200
	pickMaxNested  = 64
	pickMaxWait    = 10080
	pickMaxDubWait = 90
	pickMaxAge     = 36500
)

// policyIDRe is the form of a plugin ID.
var policyIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

var (
	videoTraits = traitSet("hevc", "ddp_audio", "web_dl", "upscaled", "dubbed_only", "audio_description", "hardcoded_subs", "3d", "cam", "telesync", "remux", "av1", "dv", "hdr10", "hdr10plus", "atmos",
		"h264", "dts_audio", "truehd_audio", "dv_no_fallback", "sdr_4k", "h264_4k")
	musicTraits       = traitSet("cd_source", "web_source", "vinyl_source", "log_cue", "hires", "mp3", "aac", "opus", "vorbis", "flac", "alac", "single_image", "lossy_transcode", "deluxe")
	checkSafetyTraits = traitSet("sample", "executable", "password_protected", "disc_image", "packed")
	pickLangs         = langSet() // every language the reader names
)

// PickLanguages lists every language Pick rules can want, sorted: wanting
// them all takes a Release in any language.
func PickLanguages() []string {
	out := make([]string, 0, len(pickLangs))
	for l := range pickLangs {
		out = append(out, l)
	}
	slices.Sort(out)
	return out
}

func langSet() map[string]bool {
	m := make(map[string]bool, len(langNames))
	for c := range langNames {
		m[c] = true
	}
	return m
}

func traitSet(values ...string) map[string]bool {
	m := make(map[string]bool, len(values))
	for _, v := range values {
		m[v] = true
	}
	return m
}

func inPickPoints(n int) bool { return n >= -MaxPoints && n <= MaxPoints }

// CheckPickRules checks a Pick rules name, kinds and body: the rules a data
// pack and the editing API share. It answers a *FieldError.
func CheckPickRules(name string, kinds []string, b PickRulesBody) error {
	if strings.TrimSpace(name) == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > pickMaxText {
		return fieldErr("name", "The name must hold 1 to 200 characters.")
	}
	if len(kinds) == 0 || len(kinds) > 3 {
		return fieldErr("kinds", "Pick one to three kinds: movie, show or music.")
	}
	music := false
	seenKinds := map[string]bool{}
	for _, kind := range kinds {
		if seenKinds[kind] || (kind != "movie" && kind != "show" && kind != "music") {
			return fieldErr("kinds", "Unknown or repeated kind %q; kinds are movie, show and music.", kind)
		}
		seenKinds[kind] = true
		music = music || kind == "music"
	}
	if music && len(kinds) != 1 {
		return fieldErr("kinds", "Music Pick rules cannot also be for movies or shows.")
	}
	ladder, traits := Ladder, videoTraits
	if music {
		ladder, traits = MusicLadder, musicTraits
	}
	if len(b.Steps) == 0 || len(b.Steps) > pickMaxNested {
		return fieldErr("body.steps", "List 1 to 64 quality steps.")
	}
	steps := map[string]bool{}
	allowed, goodEnoughAllowed := false, false
	for _, s := range b.Steps {
		if !slices.Contains(ladder, s.Quality) || steps[s.Quality] {
			return fieldErr("body.steps", "Unknown or repeated quality step %q.", s.Quality)
		}
		steps[s.Quality] = true
		allowed = allowed || s.Allowed
		goodEnoughAllowed = goodEnoughAllowed || (s.Quality == b.GoodEnoughAt && s.Allowed)
	}
	if !allowed {
		return fieldErr("body.steps", "Allow at least one quality step.")
	}
	if !steps[b.GoodEnoughAt] || !goodEnoughAllowed {
		return fieldErr("body.good_enough_at", "Good enough must be one of the allowed quality steps.")
	}
	if len(b.Traits) > MaxTraits {
		return fieldErr("body.traits", "List at most 256 traits.")
	}
	seen := map[string]bool{}
	// An own trait is checked by its key's form; one deleted later
	// simply never matches.
	known := func(t string) bool { _, own := OwnTraitID(t); return traits[t] || own }
	for _, tp := range b.Traits {
		if !known(tp.Trait) || seen[tp.Trait] {
			return fieldErr("body.traits", "Unknown or repeated trait %q.", tp.Trait)
		}
		if !inPickPoints(tp.Points) {
			return fieldErr("body.traits", "Points for %q must be from %d to %d.", tp.Trait, -MaxPoints, MaxPoints)
		}
		seen[tp.Trait] = true
	}
	for _, l := range []struct {
		field  string
		values []string
		safety bool
	}{{"body.must_have", b.MustHave, false}, {"body.never", b.Never, true}, {"body.keep", b.Keep, false}} {
		if len(l.values) > MaxTraits {
			return fieldErr(l.field, "List at most 256 traits.")
		}
		seen := map[string]bool{}
		for _, trait := range l.values {
			ok := known(trait) || (l.safety && checkSafetyTraits[trait])
			if !ok || seen[trait] {
				return fieldErr(l.field, "Unknown or repeated trait %q.", trait)
			}
			seen[trait] = true
		}
	}
	// A trait both kept and refused would let no Release replace the file.
	for _, trait := range b.Keep {
		if slices.Contains(b.Never, trait) {
			return fieldErr("body.keep", "Trait %q cannot be in both Never and Keep.", trait)
		}
	}
	if b.ReleasePolicy != "" && !policyIDRe.MatchString(b.ReleasePolicy) {
		return fieldErr("body.release_policy", "The release policy must be a plugin ID: lower-case letters, digits and dashes, up to 64 characters.")
	}
	if err := checkBlockedGroups(b.BlockedGroups); err != nil {
		return err
	}
	for _, d := range b.Devices {
		if !slices.Contains(Devices, d) {
			return fieldErr("body.devices", "Pick devices from the list.")
		}
	}
	if len(b.Tags) > pickMaxNested {
		return fieldErr("body.tags", "List at most 64 tags.")
	}
	for _, t := range b.Tags {
		if strings.TrimSpace(t) == "" || utf8.RuneCountInString(t) > pickMaxText {
			return fieldErr("body.tags", "Each tag holds 1 to 200 characters.")
		}
	}
	if !inPickPoints(b.MinPoints) {
		return fieldErr("body.min_points", "Minimum points must be from %d to %d.", -MaxPoints, MaxPoints)
	}
	if !inPickPoints(b.UpgradeMinPoints) {
		return fieldErr("body.upgrade_min_points", "Upgrade points must be from %d to %d.", -MaxPoints, MaxPoints)
	}
	if b.GoodEnoughPoints != nil && !inPickPoints(*b.GoodEnoughPoints) {
		return fieldErr("body.good_enough_points", "Good enough points must be from %d to %d.", -MaxPoints, MaxPoints)
	}
	if len(b.SizeLimits) > pickMaxNested {
		return fieldErr("body.size_limits", "List at most 64 size limits.")
	}
	for step, limit := range b.SizeLimits {
		if step != "*" && !steps[step] {
			return fieldErr("body.size_limits", "A size limit names %q, which is not a listed quality step.", step)
		}
		if limit.Min < 0 || limit.Max < limit.Min || limit.Max > 1<<50 {
			return fieldErr("body.size_limits", "The size limit for %q needs 0 <= smallest <= largest <= 1 PiB.", step)
		}
		if limit.Preferred < 0 || (limit.Preferred > 0 && (limit.Preferred < limit.Min || (limit.Max > 0 && limit.Preferred > limit.Max))) {
			return fieldErr("body.size_limits", "The preferred size for %q must sit between its smallest and largest.", step)
		}
	}
	if b.Protocol.Prefer != "torrent" && b.Protocol.Prefer != "usenet" && b.Protocol.Prefer != "either" {
		return fieldErr("body.protocol.prefer", "Prefer must be torrent, usenet or either.")
	}
	if b.Protocol.WaitMinutesTorrent < 0 || b.Protocol.WaitMinutesTorrent > pickMaxWait {
		return fieldErr("body.protocol.wait_minutes_torrent", "The torrent wait must be from 0 to 10080 minutes.")
	}
	if b.Protocol.WaitMinutesUsenet < 0 || b.Protocol.WaitMinutesUsenet > pickMaxWait {
		return fieldErr("body.protocol.wait_minutes_usenet", "The Usenet wait must be from 0 to 10080 minutes.")
	}
	if b.Language.WaitDays < 0 || b.Language.WaitDays > pickMaxDubWait {
		return fieldErr("body.language.wait_days", "The language wait must be from 0 to 90 days.")
	}
	if len(b.Language.Wanted) > len(pickLangs) {
		return fieldErr("body.language.wanted", "List at most %d languages.", len(pickLangs))
	}
	seenLang := map[string]bool{}
	for _, lang := range b.Language.Wanted {
		if !pickLangs[lang] || seenLang[lang] {
			return fieldErr("body.language.wanted", "Unknown or repeated language %q.", lang)
		}
		seenLang[lang] = true
	}
	seenFV := map[string]bool{}
	for _, v := range b.Language.FrenchVersions {
		if !slices.Contains(frenchVersionChoices, v) || seenFV[v] {
			return fieldErr("body.language.french_versions", "Unknown or repeated French version %q.", v)
		}
		seenFV[v] = true
	}
	seenSV := map[string]bool{}
	for _, v := range b.Language.SpanishVersions {
		if !slices.Contains(spanishVersionChoices, v) || seenSV[v] {
			return fieldErr("body.language.spanish_versions", "Unknown or repeated Spanish version %q.", v)
		}
		seenSV[v] = true
	}
	if b.Order != "quality_then_points" && b.Order != "points_then_quality" {
		return fieldErr("body.order", "Order must be quality_then_points or points_then_quality.")
	}
	if !slices.Contains([]string{"take_any", "same_group_only", "prefer_only", "ignore"}, b.ProperPolicy.Mode) {
		return fieldErr("body.proper_policy.mode", "The fixed re-release mode must be take_any, same_group_only, prefer_only or ignore.")
	}
	if b.ProperPolicy.MaxAgeDays < 0 || b.ProperPolicy.MaxAgeDays > pickMaxAge {
		return fieldErr("body.proper_policy.max_age_days", "The fixed re-release age must be from 0 to 36500 days.")
	}
	return nil
}

// CanWantLanguage says Pick rules accept the language code.
func CanWantLanguage(code string) bool { return pickLangs[code] }

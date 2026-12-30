package releasename

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// reEditionTag is the Plex edition tag HolyArrs and the old apps write,
// "{edition-Final Cut}".
var reEditionTag = regexp.MustCompile(`(?i) *\{edition-([^{}]*)\}`)

// CutEditionTags takes the "{edition-…}" tags out of a name and returns the
// text inside them, exactly as written.
func CutEditionTags(name string) (string, []string) {
	if !strings.Contains(name, "{") {
		return name, nil
	}
	var editions []string
	for _, m := range reEditionTag.FindAllStringSubmatch(name, -1) {
		if e := strings.TrimSpace(m[1]); e != "" && !slices.Contains(editions, e) {
			editions = append(editions, e)
		}
	}
	return cutTags(reEditionTag, name), editions
}

// EditionKey returns a comparable key for an edition's name.
func EditionKey(name string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, name)
}

// KnownEditions are the editions of the list release names are read by that a
// text holds, in the list's order, as Parse gives them.
func KnownEditions(text string) []string {
	line := " " + strings.Join(strings.FieldsFunc(strings.NewReplacer("'", "", "’", "").Replace(strings.ToLower(text)), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}), " ") + " "
	var out []string
	for _, e := range editions {
		if strings.Contains(line, " "+e.words+" ") {
			out = append(out, e.name)
		}
	}
	return out
}

// KnownEdition is the one that says most about a tag's text: "Extended" for
// "Ultimate Extended Edition" or "Extended Remastered", "" for "Workprint".
func KnownEdition(text string) string {
	known := KnownEditions(text)
	if i := slices.IndexFunc(known, NamesCut); i > 0 {
		return known[i]
	}
	if len(known) > 0 {
		return known[0]
	}
	return ""
}

// NamesCut says a known edition is another cut than the usual one, which
// Remastered, Theatrical and Criterion are not.
func NamesCut(known string) bool {
	return known != "" && known != "Remastered" && known != "Theatrical" && known != "Criterion"
}

// IsEdition says a file's or Release's edition is the asked one: the same
// words, or a tag's longer wording of it ("The Final Cut").
func IsEdition(edition, asked string) bool {
	known := KnownEdition(edition)
	return EditionKey(edition) == EditionKey(asked) || known != "" && EditionKey(known) == EditionKey(asked)
}

// SameCut says a Release that names these editions is the cut of a copy: it
// names the same ones, or the one that says most of a copy that has several.
func SameCut(release []string, owned string) bool {
	known := KnownEditions(strings.Join(release, " "))
	switch EditionKey(owned) {
	case EditionKey(strings.Join(release, " ")), EditionKey(strings.Join(known, " ")):
		return len(release) > 0
	case EditionKey(strings.Join(KnownEditions(owned), " ")):
		return len(known) == 1 && known[0] == KnownEdition(owned)
	}
	return false
}

// reIDTag is a media ID tag as Plex, Jellyfin and the old apps write it:
// "{tmdb-78}", "[imdbid-tt0083658]", "[tvdbid=12345]", "[tt0083658]".
var reIDTag = regexp.MustCompile(`(?i)\s*[\[{(]\s*(?:(?:tmdb|tvdb|imdb|tvmaze)(?:id)?[-_=: ]?[a-z]*\d+|tt\d{7,8})\s*[\]})]`)

// reIDTagGroup is what HolyArrs before 1.4.18 ("78}", "tmdbid-78") and Sonarr
// ("tt0083658") read as the group of a name ending in an ID tag.
var reIDTagGroup = regexp.MustCompile(`(?i)^(?:(?:tmdb|tvdb|imdb|tvmaze)(?:id)?[-_=:]?[a-z]*\d+|tt\d{7,8}|(?:tt)?\d+\})$`)

// CutIDTags takes the media ID tags out of a name.
func CutIDTags(name string) string {
	if !strings.ContainsAny(name, "{[(") || !reIDTag.MatchString(name) {
		return name // nearly every name
	}
	return cutTags(reIDTag, name)
}

// cutTags takes what re matches out of name, and leaves a space where the next
// part had none: "(1982) {tmdb-78}[Bluray-1080p]" is "(1982) [Bluray-1080p]".
func cutTags(re *regexp.Regexp, name string) string {
	var b strings.Builder
	at := 0
	for _, m := range re.FindAllStringIndex(name, -1) {
		b.WriteString(name[at:m[0]])
		at = m[1]
		if at < len(name) && !strings.ContainsRune(" -", rune(name[at])) {
			b.WriteByte(' ')
		}
	}
	return b.String() + name[at:]
}

// IsIDTagGroup says g is the rest of an ID tag, not a group.
func IsIDTagGroup(g string) bool { return reIDTagGroup.MatchString(g) }

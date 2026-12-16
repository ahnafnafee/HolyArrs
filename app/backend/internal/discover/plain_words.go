package discover

import (
	"strconv"
	"strings"
	"unicode"
)

// Limits that keep a long or odd input cheap to read. The year range is
// the span a real title can have.
const (
	maxRunes  = 300
	maxTokens = 40
	minYear   = 1870
	maxYear   = 2100
)

// genres maps plain words to TMDB genre names.
var genres = map[string]string{
	"action": "Action", "adventure": "Adventure", "adventures": "Adventure",
	"animation": "Animation", "animated": "Animation", "cartoon": "Animation", "cartoons": "Animation", "anime": "Animation",
	"comedy": "Comedy", "comedies": "Comedy", "funny": "Comedy", "hilarious": "Comedy",
	"crime": "Crime", "heist": "Crime", "gangster": "Crime",
	"documentary": "Documentary", "documentaries": "Documentary", "doc": "Documentary", "docs": "Documentary",
	"drama": "Drama", "dramas": "Drama",
	"family": "Family", "kids": "Family",
	"fantasy": "Fantasy", "magic": "Fantasy",
	"history": "History", "historical": "History",
	"horror": "Horror", "scary": "Horror", "spooky": "Horror", "creepy": "Horror",
	"mystery": "Mystery", "detective": "Mystery", "whodunit": "Mystery",
	"romance": "Romance", "romantic": "Romance", "romcom": "Romance",
	"space": "Science Fiction", "sci-fi": "Science Fiction", "scifi": "Science Fiction", "futuristic": "Science Fiction",
	"thriller": "Thriller", "thrillers": "Thriller", "suspense": "Thriller",
	"war": "War", "western": "Western", "westerns": "Western", "cowboy": "Western",
}

// kinds maps plain words to a kind of title.
var kinds = map[string]string{
	"movie": "movie", "movies": "movie", "film": "movie", "films": "movie",
	"show": "show", "shows": "show", "series": "show", "tv": "show", "sitcom": "show",
	"music": "music", "album": "music", "albums": "music", "band": "music", "artist": "music", "song": "music", "songs": "music",
}

// keywords are things a title is about. They never count as a name.
var keywords = map[string]bool{
	"robot": true, "robots": true, "alien": true, "aliens": true, "dinosaur": true, "dinosaurs": true,
	"zombie": true, "zombies": true, "vampire": true, "vampires": true, "shark": true, "sharks": true,
	"dog": true, "dogs": true, "cat": true, "cats": true, "dragon": true, "dragons": true,
	"ghost": true, "ghosts": true, "pirate": true, "pirates": true, "superhero": true, "superheroes": true,
	"astronaut": true, "astronauts": true, "spaceship": true, "planet": true, "time": true, "travel": true,
	"heist": true, "witch": true, "witches": true, "monster": true, "monsters": true, "ai": true,
}

// filler holds words that add no meaning to a described search.
var filler = map[string]bool{
	"a": true, "an": true, "the": true, "that": true, "this": true, "some": true, "one": true, "any": true,
	"i": true, "me": true, "my": true, "want": true, "find": true, "looking": true, "look": true, "for": true,
	"of": true, "and": true, "or": true, "is": true, "was": true, "it": true, "its": true, "where": true,
	"there": true, "which": true, "who": true, "set": true, "kind": true, "sort": true, "like": true,
	"good": true, "great": true, "best": true, "old": true, "new": true, "something": true, "watch": true,
	"to": true, "from": true, "in": true, "on": true, "at": true, "around": true, "please": true, "thing": true, "has": true, "had": true, "called": true, "named": true,
}

// decadeWords maps spelled-out decades to their first year.
var decadeWords = map[string]int{
	"twenties": 1920, "thirties": 1930, "forties": 1940, "fifties": 1950, "sixties": 1960,
	"seventies": 1970, "eighties": 1980, "nineties": 1990,
}

// PlainQuery is what a plain-words search was understood as.
type PlainQuery struct {
	// Text is the search as typed, trimmed and cut to a safe length.
	Text string `json:"text"`
	// Plain is true when nothing was understood and the whole text is a name.
	Plain bool `json:"plain"`
	// Name is what is left to match by title. It is empty when only filters remain.
	Name string `json:"name"`
	// Kind is movie, show or music. Empty means any.
	Kind     string   `json:"kind,omitempty"`
	YearFrom int      `json:"year_from,omitempty"`
	YearTo   int      `json:"year_to,omitempty"`
	Genres   []string `json:"genres"`
	People   []string `json:"people"`
	// MinRating is the lowest score out of 10 ("rated 7+"); 0 means any.
	MinRating float64 `json:"min_rating,omitempty"`
	// MaxRating is the highest score out of 10; 0 means any.
	MaxRating float64 `json:"max_rating,omitempty"`
	// Without are kinds of titles left out: animation, anime or kids.
	Without []string `json:"without"`
	// Series asks for the whole film series of the named movie ("harry potter collection").
	Series bool `json:"series,omitempty"`
	// Words are things the title is about, like "robot", matched in the overview.
	Words []string `json:"words"`
}

// ParsePlainWords reads text into a PlainQuery. It never fails and never panics.
func ParsePlainWords(text string) PlainQuery {
	text = strings.TrimSpace(text)
	if r := []rune(text); len(r) > maxRunes {
		text = strings.TrimSpace(string(r[:maxRunes]))
	}
	q := PlainQuery{Text: text, Plain: true, Name: text, Genres: []string{}, People: []string{}, Words: []string{}, Without: []string{}}
	raw := tokens(text)
	if len(raw) > maxTokens {
		raw = raw[:maxTokens]
	}
	// A single word like "2012" or "Alien" is a title, not a description;
	// a lone decade like "80s" is a description.
	if len(raw) < 2 && !allGenres(raw) && (len(raw) == 0 || decade(strings.ToLower(raw[0])) == 0) {
		return q
	}
	low := make([]string, len(raw))
	for i, t := range raw {
		low[i] = strings.ToLower(t)
	}
	if !described(low) {
		return q
	}
	q.Plain = false
	var name []string
	used := make([]bool, len(low))
	for i := 0; i < len(low); i++ {
		if used[i] {
			continue
		}
		w := low[i]
		next := ""
		if i+1 < len(low) {
			next = low[i+1]
		}
		switch {
		case without[w] && leftOut[next] != "":
			// "no kids or anime": every left-out word in the run.
			for j := i + 1; j < len(low) && (leftOut[low[j]] != "" || ((low[j] == "or" || low[j] == "and" || low[j] == "nor") && j+1 < len(low) && leftOut[low[j+1]] != "")); j++ {
				used[j] = true
				if x := leftOut[low[j]]; x != "" {
					q.addWithout(x)
				}
			}
		case ratingLead[w]:
			if n, j := ratingAfter(low, i+1); n > 0 {
				q.MinRating = n
				for k := i + 1; k < j; k++ {
					used[k] = true
				}
			} else {
				name = append(name, raw[i])
			}
		case seriesWords[w]:
			q.Series = true
		case w == "show" && next == "me":
			used[i+1] = true
		case w == "science" && next == "fiction":
			used[i+1] = true
			q.addGenre("Science Fiction")
		case kinds[w] != "" && !(w == "music" && q.Kind != ""):
			if q.Kind == "" {
				q.Kind = kinds[w]
			}
		case genres[w] != "":
			q.addGenre(genres[w])
		case decade(w) > 0:
			q.YearFrom, q.YearTo = decade(w), decade(w)+9
		case yearSpan(w) != [2]int{}:
			q.YearFrom, q.YearTo = yearSpan(w)[0], yearSpan(w)[1]
		case spanAt(low, i) > 0:
			// "from 1972 to 1982", "between 1972 and 1982", "1972 to 1982"
			j := spanAt(low, i)
			a, b := year(low[j-3]), year(low[j-1])
			q.YearFrom, q.YearTo = min(a, b), max(a, b)
			for k := i + 1; k < j; k++ {
				used[k] = true
			}
		case (w == "from" || w == "in" || w == "of" || w == "around") && year(next) > 0:
			used[i+1] = true
			q.YearFrom, q.YearTo = year(next), year(next)
		case (w == "after" || w == "since") && year(next) > 0:
			used[i+1] = true
			q.YearFrom, q.YearTo = year(next), 0
			if w == "after" {
				q.YearFrom++
			}
		case w == "before" && year(next) > 0:
			used[i+1] = true
			q.YearFrom, q.YearTo = 0, year(next)-1
		case year(w) > 0 && q.YearFrom == 0 && q.YearTo == 0:
			q.YearFrom, q.YearTo = year(w), year(w)
		case w == "with" || w == "starring" || w == "featuring" || w == "about":
			j := i + 1
			var got, gotLow []string
			for ; j < len(low) && len(got) < 4; j++ {
				x := low[j]
				if stop(x) || (len(got) > 0 && filler[x]) {
					break
				}
				used[j] = true
				if filler[x] {
					gotLow = append(gotLow, x)
					continue
				}
				got = append(got, raw[j])
				gotLow = append(gotLow, x)
			}
			q.with(w, got, gotLow)
		case keywords[w]:
			q.addWord(w)
		case filler[w]:
		default:
			name = append(name, raw[i])
		}
	}
	q.Name = strings.Join(name, " ")
	return q
}

// with files the words that follow "with", "starring", "featuring" or "about"
// as a person, a genre or an overview word.
func (q *PlainQuery) with(lead string, got, gotLow []string) {
	if len(got) == 0 {
		return
	}
	article := len(gotLow) > 0 && filler[gotLow[0]]
	capital := true
	for _, g := range got {
		if r := []rune(g); !unicode.IsUpper(r[0]) {
			capital = false
		}
	}
	person := lead == "starring" || lead == "featuring" ||
		(lead == "with" && !article && (capital || len(got) >= 2) && !keywords[strings.ToLower(got[0])])
	if person {
		q.People = append(q.People, strings.Join(got, " "))
		return
	}
	for _, g := range got {
		g = strings.ToLower(g)
		if gn := genres[g]; gn != "" {
			q.addGenre(gn)
		} else {
			q.addWord(g)
		}
	}
}

// addGenre adds g once.
func (q *PlainQuery) addGenre(g string) {
	for _, x := range q.Genres {
		if x == g {
			return
		}
	}
	q.Genres = append(q.Genres, g)
}

// addWord adds w once.
func (q *PlainQuery) addWord(w string) {
	for _, x := range q.Words {
		if x == w {
			return
		}
	}
	q.Words = append(q.Words, w)
}

// without holds the words that leave something out ("no anime").
var without = map[string]bool{"no": true, "not": true, "without": true, "exclude": true, "excluding": true, "except": true, "minus": true, "skip": true}

// leftOut maps the words after "no" to what is left out.
var leftOut = map[string]string{
	"anime": "anime", "animation": "animation", "animated": "animation", "cartoon": "animation", "cartoons": "animation",
	"kids": "kids", "kid": "kids", "children": "kids", "childrens": "kids", "family": "kids",
}

// ratingLead holds the words a minimum score follows ("rated 7", "rating over 6").
var ratingLead = map[string]bool{"rated": true, "rating": true, "score": true, "scored": true}

// seriesWords ask for a whole film series.
var seriesWords = map[string]bool{"collection": true, "franchise": true, "saga": true}

// ratingAfter reads a score 1-10 from low[i:], skipping words like "at
// least" or "above", and returns it with the index after it (0 when none).
func ratingAfter(low []string, i int) (float64, int) {
	for ; i < len(low) && i < 8; i++ {
		switch low[i] {
		case "at", "least", "above", "over", "of", "min", "minimum", "imdb", "tmdb", "a", "is", "than", "more":
			continue
		}
		n, err := strconv.Atoi(strings.TrimSuffix(low[i], "+"))
		if err != nil || n < 1 || n > 10 {
			return 0, 0
		}
		j := i + 1
		if j < len(low) && (low[j] == "stars" || low[j] == "star" || low[j] == "plus" || low[j] == "and") {
			if low[j] == "and" && j+1 < len(low) && (low[j+1] == "up" || low[j+1] == "above") {
				j++
			}
			j++
		}
		return float64(n), j
	}
	return 0, 0
}

// spanAt reads a year range starting at low[i] ("from 1972 to 1982",
// "between 1972 and 1982" or "1972 to 1982") and returns the index after
// it, or 0.
func spanAt(low []string, i int) int {
	j := i
	if low[i] == "from" || low[i] == "between" {
		j++
	}
	if j+2 >= len(low) || year(low[j]) == 0 || year(low[j+2]) == 0 {
		return 0
	}
	switch low[j+1] {
	case "to", "and", "through", "till", "until", "thru":
		return j + 3
	}
	return 0
}

// yearSpan reads "1972-1982" as a range, or the zero pair.
func yearSpan(w string) [2]int {
	a, b, ok := strings.Cut(w, "-")
	if !ok || year(a) == 0 || year(b) == 0 {
		return [2]int{}
	}
	return [2]int{min(year(a), year(b)), max(year(a), year(b))}
}

// ratingOK reports whether a score follows at low[i:].
func ratingOK(low []string, i int) bool { n, _ := ratingAfter(low, i); return n > 0 }

// addWithout adds w once.
func (q *PlainQuery) addWithout(w string) {
	for _, x := range q.Without {
		if x == w {
			return
		}
	}
	q.Without = append(q.Without, w)
}

// described reports whether the text describes a title instead of naming it.
// Only some cues count, so a plain title that holds a common word stays a name.
func described(low []string) bool {
	if allGenres(low) {
		return true
	}
	for i, w := range low {
		next := ""
		if i+1 < len(low) {
			next = low[i+1]
		}
		switch {
		case kinds[w] != "" && !(w == "show" && next == "me"):
			return true
		case decade(w) > 0:
			return true
		case (w == "from" || w == "in" || w == "after" || w == "before" || w == "since" || w == "around" || w == "between") && year(next) > 0:
			return true
		case yearSpan(w) != [2]int{} || spanAt(low, i) > 0:
			return true
		case w == "starring" || w == "featuring" || w == "about":
			return true
		case without[w] && leftOut[next] != "", ratingLead[w] && ratingOK(low, i+1), seriesWords[w]:
			return true
		}
	}
	return false
}

// allGenres reports whether every word is a genre word, like "scary comedy".
func allGenres(low []string) bool {
	if len(low) == 0 {
		return false
	}
	for _, w := range low {
		if genres[strings.ToLower(w)] == "" {
			return false
		}
	}
	return true
}

// stop reports whether w ends the run of words after "with".
func stop(w string) bool {
	return kinds[w] != "" || decade(w) > 0 || year(w) > 0 || w == "with" || w == "from" || w == "in" ||
		w == "after" || w == "before" || w == "since" || w == "and" || w == "on" || w == "at" || w == "starring" || w == "about" || w == "where" || w == "who"
}

// year reads a four-digit year in range, or 0.
func year(w string) int {
	if len(w) != 4 {
		return 0
	}
	n, err := strconv.Atoi(w)
	if err != nil || n < minYear || n > maxYear {
		return 0
	}
	return n
}

// decade reads "90s", "1990s", "90's" or "nineties" as its first year, or 0.
// Two-digit decades from 30 up are 1900s, the rest 2000s.
func decade(w string) int {
	if y, ok := decadeWords[w]; ok {
		return y
	}
	w = strings.TrimPrefix(w, "'")
	w = strings.ReplaceAll(w, "'", "")
	if !strings.HasSuffix(w, "s") {
		return 0
	}
	d := strings.TrimSuffix(w, "s")
	n, err := strconv.Atoi(d)
	if err != nil {
		return 0
	}
	switch {
	case len(d) == 2 && n%10 == 0:
		if n >= 30 {
			return 1900 + n
		}
		return 2000 + n
	case len(d) == 4 && n%10 == 0 && n >= minYear && n <= maxYear:
		return n
	}
	return 0
}

// tokens splits s into words. Letters, digits, marks, "-" and "'" stay inside
// a word.
func tokens(s string) []string {
	return strings.FieldsFunc(s, func(c rune) bool {
		return !unicode.IsLetter(c) && !unicode.IsNumber(c) && !unicode.IsMark(c) && c != '-' && c != '\''
	})
}

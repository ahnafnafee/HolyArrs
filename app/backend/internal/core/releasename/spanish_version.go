package releasename

import "strings"

// Spanish versions of a dub, as release names tag them.
const (
	SpanishSpain = "CAST"     // Spain's dub (CASTELLANO, ES-ES)
	SpanishLatin = "LAT"      // Latin American dub (LATINO, LATAM, ES-LAT, ES-419)
	SpanishBoth  = "CAST+LAT" // both dubs
)

// SpanishVersion is the Spanish version a release name tags, or "" when it
// names none (plain SPANISH, ESP and MULTI say no version). LAT, LA and 419
// count only right after ES, SPANISH, MULTI or DUAL, since alone they are
// often other words.
func SpanishVersion(name string) string {
	es, lat := false, false
	prev := ""
	for _, w := range reFrenchWords.FindAllString(strings.ToLower(name), -1) {
		switch w {
		case "castellano", "castilian":
			es = true
		case "latino", "latam", "latinoamericano":
			lat = true
		case "lat", "la", "419":
			lat = lat || prev == "es" || prev == "spanish" || prev == "spa" || prev == "multi" || prev == "dual"
		case "es":
			// ES-ES names Spain's Spanish.
			es = es || prev == "es"
		}
		prev = w
	}
	switch {
	case es && lat:
		return SpanishBoth
	case lat:
		return SpanishLatin
	case es:
		return SpanishSpain
	}
	return ""
}

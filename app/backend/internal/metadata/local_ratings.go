package metadata

// localRatings reads, for each app language but English, the age rating of
// the country TMDB reads that language's text from (es: Spain, pt-br:
// Brazil). A language whose country has none, or the same as us, is left out.
func localRatings(in func(country string) string, us string) map[string]string {
	out := map[string]string{}
	for _, lang := range textLanguages {
		if lang == "en" {
			continue
		}
		_, country := tmdbParts(lang)
		if r := in(country); r != "" && r != us {
			out[lang] = r
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

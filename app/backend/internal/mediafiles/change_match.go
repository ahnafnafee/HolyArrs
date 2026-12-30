package mediafiles

// ForgetMatch clears everything the metadata source said about the movie,
// show or artist the Title was matched to, and the names and search words
// saved for it, so the next details describe only the new one. The Title's
// own choices (Pick rules, Keep up to date, tags, folders) stay.
func (t *Title) ForgetMatch() {
	t.SourceIDs, t.Aliases, t.SearchWords, t.SearchAdded = map[string]string{}, []string{}, []string{}, []string{}
	t.ProviderName, t.CustomName, t.OriginalName = "", nil, nil
	t.Year, t.Overview, t.OriginalLanguage, t.EpisodeGroupID = nil, nil, nil, nil
	t.CinemaDate, t.DigitalDate, t.PhysicalDate, t.DroppedAt, t.RefreshedAt = nil, nil, nil, nil, nil
	t.Network, t.AirTime, t.TimeZone, t.ArtistType, t.Disambiguation = nil, nil, nil, nil, nil
	t.Artwork, t.PosterURL, t.Backdrop, t.Logo = []string{}, "", "", ""
	t.Genres, t.People, t.Directors, t.Studio, t.Rating, t.RuntimeMinutes = []string{}, []string{}, []string{}, "", "", 0
	t.Score, t.Votes = nil, 0
	t.IMDbRating, t.IMDbVotes, t.RottenTomatoes, t.Metacritic, t.OMDbCheckedAt = nil, 0, nil, nil, nil
	t.TraktRating, t.TraktVotes, t.TraktCheckedAt = nil, 0, nil
}

// SameMatch says whether ids name what the Title is already matched to:
// they share an id, and no id they both have differs.
func (t Title) SameMatch(ids map[string]string) bool {
	same := false
	for _, k := range []string{"tmdb", "tvdb", "tvmaze", "imdb", "musicbrainz"} {
		if a, b := t.SourceIDs[k], ids[k]; a != "" && b != "" {
			if a != b {
				return false
			}
			same = true
		}
	}
	return same
}

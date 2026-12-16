package metadata

// DetailsFallback is the text side of a title's page as a plugin read it
// from the owner's own media server. It carries no name, year or pictures:
// those stay with the Library and its artwork.
type DetailsFallback struct {
	// IDs are the plugin's own ids for the title (tmdb, imdb, tvdb).
	IDs            map[string]string `json:"ids"`
	Overview       string            `json:"overview,omitempty"`
	Tagline        string            `json:"tagline,omitempty"`
	Genres         []string          `json:"genres,omitempty"`
	Rating         string            `json:"rating,omitempty"`
	RuntimeMinutes int               `json:"runtime_minutes,omitempty"`
	Score          float64           `json:"score,omitempty"`
	Votes          int               `json:"votes,omitempty"`
	People         []DetailPerson    `json:"people,omitempty"`
}

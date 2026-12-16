package discover

import (
	"context"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// libraryDetails builds a details page for a Library title whose lookup
// failed and that has no saved copy: the stored record first, then a
// metadata plugin's answer (read from the owner's media server) for only
// what the record lacks. Name and year are always the Library's, so naming
// and release matching stay put. ok is false without a plugin answer: the
// page then opens from the stored record as before.
func (h *Handlers) libraryDetails(ctx context.Context, kind, tmdbID string) (*metadata.Details, bool) {
	if h.PluginDetails == nil || h.Store == nil {
		return nil, false
	}
	var t mediafiles.Title
	if found, err := mediafiles.TitleByTMDB(ctx, h.Store.Read(), kind, tmdbID, &t); err != nil || !found {
		return nil, false
	}
	fb, ok := h.PluginDetails(ctx, kind, t.SourceIDs)
	if !ok {
		return nil, false
	}
	d := &metadata.Details{
		DiscoverItem:   metadata.DiscoverItem{TMDBID: tmdbID, Kind: kind, Name: t.Name, Backdrop: t.Backdrop, Genres: t.Genres},
		RuntimeMinutes: t.RuntimeMinutes, Rating: t.Rating, Votes: t.Votes, OriginalLanguage: deref(t.OriginalLanguage),
	}
	if t.Year != nil {
		d.Year = *t.Year
	}
	if t.Overview != nil {
		d.Overview = *t.Overview
	}
	if t.Score != nil {
		d.Score = *t.Score
	}
	if links := ArtworkLinks(t.Artwork); len(links) > 0 {
		d.Poster = links[0]
	}
	for _, name := range t.People {
		d.People = append(d.People, metadata.DetailPerson{Name: name, Role: "actor"})
	}
	fillGaps(d, fb)
	return d, true
}

// fillGaps puts the plugin's texts only where the stored record has none.
func fillGaps(d *metadata.Details, fb metadata.DetailsFallback) {
	if d.Overview == "" {
		d.Overview = fb.Overview
	}
	d.Tagline = fb.Tagline
	if len(d.Genres) == 0 {
		d.Genres = fb.Genres
	}
	if d.RuntimeMinutes == 0 {
		d.RuntimeMinutes = fb.RuntimeMinutes
	}
	if d.Rating == "" {
		d.Rating = fb.Rating
	}
	if d.Score == 0 && d.Votes == 0 {
		d.Score, d.Votes = fb.Score, fb.Votes
	}
	// The plugin's cast carries roles and characters; stored people are bare names.
	if len(fb.People) > 0 {
		d.People = fb.People
	}
	if d.Genres == nil {
		d.Genres = []string{}
	}
}

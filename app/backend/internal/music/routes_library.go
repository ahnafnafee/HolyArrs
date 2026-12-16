package music

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// LibraryHandlers serves an artist's albums, their Pressings and the music
// settings.
type LibraryHandlers struct {
	Store   *database.Store
	Library *library.Service
	// ArtistID reads an artist Title from the path; false means an answer was sent.
	ArtistID func(w http.ResponseWriter, r *http.Request) (mediafiles.Title, bool)
	// Actor is who made the request.
	Actor func(r *http.Request) domain.Actor
	// Fallback answers errors that are not music refusals.
	Fallback func(w http.ResponseWriter, err error)
}

// Routes registers the album and music settings routes.
func (h LibraryHandlers) Routes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/titles/{id}/albums", h.ListAlbums)
	m.HandleFunc("GET /api/v1/albums/{id}", h.GetAlbum)
	m.HandleFunc("PUT /api/v1/albums/{id}", h.SetAlbum)
	m.HandleFunc("GET /api/v1/settings/music", h.GetSettings)
	m.HandleFunc("PUT /api/v1/settings/music", h.PutSettings)
	m.HandleFunc("POST /api/v1/settings/music/apply", h.ApplySettings)
}

// Error answers music refusals with a status and a reason; anything else
// goes to fallback.
func Error(w http.ResponseWriter, err error, fallback func(http.ResponseWriter, error)) {
	var dup *library.ArtistAlreadyAddedError
	switch {
	case metadata.SourceOff(err):
		metadata.WriteSourceOff(w)
	case errors.As(err, &dup):
		webserver.WriteJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "title_id": dup.TitleID})
	case errors.Is(err, library.ErrNoMusicFolder), errors.Is(err, library.ErrArtistNeverAdd), errors.Is(err, library.ErrAlbumNotIncluded),
		errors.Is(err, library.ErrEditionIsAlbum), errors.Is(err, library.ErrEditionKept), errors.Is(err, library.ErrEditionSameName),
		errors.Is(err, library.ErrEditionPinned), errors.Is(err, library.ErrEditionOfEdition):
		webserver.Fail(w, http.StatusConflict, err.Error())
	case errors.Is(err, library.ErrBadAlbumChoice), errors.Is(err, library.ErrBadNewAlbums), errors.Is(err, library.ErrBadAlbumKinds),
		errors.Is(err, library.ErrBadExtraKinds), errors.Is(err, library.ErrBadStatuses), errors.Is(err, library.ErrBadPressingRule),
		errors.Is(err, library.ErrBadMusicURL), errors.Is(err, library.ErrBadCacheHours), errors.Is(err, library.ErrNotMusicFolder),
		errors.Is(err, library.ErrBadArtistID), errors.Is(err, library.ErrBadAlbumFolder):
		webserver.Fail(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, library.ErrNotArtist), errors.Is(err, library.ErrNotAlbum), errors.Is(err, library.ErrNoSuchPressing),
		errors.Is(err, metadata.ErrArtistNotFound):
		webserver.Fail(w, http.StatusNotFound, err.Error())
	case errors.Is(err, library.ErrNoMusicSource), errors.Is(err, metadata.ErrMusicBusy):
		webserver.Fail(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, metadata.ErrMusicUnavailable):
		// Plain words only: no status code or connection detail.
		webserver.Fail(w, http.StatusBadGateway, metadata.ErrMusicUnavailable.Error())
	default:
		fallback(w, err)
	}
}

func (h LibraryHandlers) fail(w http.ResponseWriter, err error) { Error(w, err, h.Fallback) }

// ListOr is v, or an empty list for nil.
func ListOr(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

// ListAlbums lists an artist's albums, newest first; ?included=true leaves
// out the albums the artist's kinds do not include.
func (h LibraryHandlers) ListAlbums(w http.ResponseWriter, r *http.Request) {
	t, ok := h.ArtistID(w, r)
	if !ok {
		return
	}
	// A removed artist keeps its rows but has no albums to report.
	als := []library.AlbumSummary{}
	if t.State != "removed" {
		var err error
		if als, err = library.Albums(r.Context(), h.Store.Read(), t.ID); err != nil {
			webserver.Internal(w, "api", err)
			return
		}
	}
	if r.URL.Query().Get("included") == "true" {
		kept := als[:0]
		for _, al := range als {
			if al.Included {
				kept = append(kept, al)
			}
		}
		als = kept
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"albums": als})
}

// AlbumID reads an album from the path.
func AlbumID(w http.ResponseWriter, r *http.Request, db database.Querier) (mediafiles.Part, bool) {
	var p mediafiles.Part
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		webserver.Fail(w, http.StatusNotFound, "not found")
		return p, false
	}
	// An album of a removed artist is gone too.
	var t mediafiles.Title
	if err := database.Get(r.Context(), db, "parts", id, &p); err != nil || p.Kind != "album" ||
		database.Get(r.Context(), db, "titles", p.TitleID, &t) != nil || t.State == "removed" {
		webserver.Fail(w, http.StatusNotFound, "no such album")
		return p, false
	}
	return p, true
}

// PressingView is one Pressing of an album with its tracks.
type PressingView struct {
	ID             int64                  `json:"id"`
	MBID           string                 `json:"mbid"`
	Name           string                 `json:"name"`
	Status         string                 `json:"status"`
	Country        string                 `json:"country,omitempty"`
	Date           string                 `json:"date,omitempty"`
	Disambiguation string                 `json:"disambiguation,omitempty"`
	Formats        []string               `json:"formats"`
	TrackCount     int                    `json:"track_count"`
	Chosen         bool                   `json:"chosen"`
	ChosenBy       string                 `json:"chosen_by,omitempty"` // auto, person (the chosen one only)
	Tracks         []domain.PressingTrack `json:"tracks"`
}

// GetAlbum answers GET /api/v1/albums/{id}.
func (h LibraryHandlers) GetAlbum(w http.ResponseWriter, r *http.Request) {
	p, ok := AlbumID(w, r, h.Store.Read())
	if !ok {
		return
	}
	sum, err := library.AlbumOf(r.Context(), h.Store.Read(), p)
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	ps, err := database.Select[domain.AlbumPressing](r.Context(), h.Store.Read(), "pressings", "part_id = ? ORDER BY chosen DESC, date, id", p.ID)
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	views := make([]PressingView, 0, len(ps))
	for _, x := range ps {
		v := PressingView{ID: x.ID, MBID: x.MBID, Name: x.Name, Status: x.Status, Country: x.Country, Date: x.Date, Disambiguation: x.Disambiguation,
			Formats: ListOr(x.Formats), TrackCount: x.TrackCount, Chosen: x.Chosen, Tracks: x.Tracks}
		if x.Chosen {
			v.ChosenBy = x.ChosenBy
		}
		if v.Tracks == nil {
			v.Tracks = []domain.PressingTrack{}
		}
		views = append(views, v)
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"album": sum, "title_id": p.TitleID, "pressings": views})
}

const albumHelp = `send {"include": true} to include just this album without changing album kinds; or {"keep_up_to_date": true or false} and/or {"pressing_id": <id of one of the album's Pressings>} or {"edition": "<MusicBrainz release id of one of its Pressings, read first when not read yet>"}, or {"keep_edition": <id of another of its Pressings>} to keep that edition as its own album too, and/or {"folder": "<one album folder inside the artist's folder>"} to link that folder's files to the album's tracks by hand; add "dry_run": true to see the track each file would take and the artist's folders, without linking (an empty folder lists only the folders)`

// SetAlbum answers PUT /api/v1/albums/{id}. A "folder" links that folder's
// files to the album's tracks by hand, for a folder no scan could place: the
// person's own word is all it takes.
func (h LibraryHandlers) SetAlbum(w http.ResponseWriter, r *http.Request) {
	p, ok := AlbumID(w, r, h.Store.Read())
	if !ok {
		return
	}
	var body struct {
		Include      bool    `json:"include"`
		KeepUpToDate *bool   `json:"keep_up_to_date"`
		PressingID   int64   `json:"pressing_id"`
		Folder       *string `json:"folder"`
		DryRun       bool    `json:"dry_run"`
		KeepEdition  int64   `json:"keep_edition"`
		Edition      string  `json:"edition"`
	}
	if !webserver.Decode(w, r, &body, albumHelp) {
		return
	}
	if body.Edition != "" {
		if body.Include || body.KeepUpToDate != nil || body.PressingID != 0 || body.Folder != nil || body.DryRun || body.KeepEdition != 0 || !metadata.ValidMBID(body.Edition) {
			webserver.Fail(w, http.StatusBadRequest, albumHelp)
			return
		}
		found, err := h.Library.ChooseEdition(r.Context(), p.ID, body.Edition, h.Actor(r))
		if err == nil && !found {
			err = library.ErrNoSuchPressing
		}
		if err != nil {
			h.fail(w, err)
			return
		}
		if err := database.Get(r.Context(), h.Store.Read(), "parts", p.ID, &p); err != nil {
			webserver.Internal(w, "api", err)
			return
		}
		sum, err := library.AlbumOf(r.Context(), h.Store.Read(), p)
		if err != nil {
			webserver.Internal(w, "api", err)
			return
		}
		webserver.WriteJSON(w, http.StatusOK, sum)
		return
	}
	if body.KeepEdition != 0 {
		if body.Include || body.KeepUpToDate != nil || body.PressingID != 0 || body.Folder != nil || body.DryRun {
			webserver.Fail(w, http.StatusBadRequest, albumHelp)
			return
		}
		e, err := h.Library.KeepEdition(r.Context(), p.ID, body.KeepEdition, h.Actor(r))
		if err != nil {
			h.fail(w, err)
			return
		}
		sum, err := library.AlbumOf(r.Context(), h.Store.Read(), e)
		if err != nil {
			webserver.Internal(w, "api", err)
			return
		}
		webserver.WriteJSON(w, http.StatusCreated, sum)
		return
	}
	if !body.Include && body.KeepUpToDate == nil && body.PressingID == 0 && body.Folder == nil {
		webserver.Fail(w, http.StatusBadRequest, albumHelp)
		return
	}
	if body.DryRun {
		if body.Folder == nil || body.Include || body.KeepUpToDate != nil || body.PressingID != 0 {
			webserver.Fail(w, http.StatusBadRequest, albumHelp)
			return
		}
		out, err := h.Library.PreviewAlbumFolder(r.Context(), p.ID, *body.Folder)
		if err != nil {
			h.fail(w, err)
			return
		}
		webserver.WriteJSON(w, http.StatusOK, map[string]any{"folder": out})
		return
	}
	if body.Include {
		if err := h.Library.IncludeAlbums(r.Context(), p.TitleID, []int64{p.ID}, h.Actor(r)); err != nil {
			h.fail(w, err)
			return
		}
		if err := database.Get(r.Context(), h.Store.Read(), "parts", p.ID, &p); err != nil {
			webserver.Internal(w, "api", err)
			return
		}
	}
	if body.KeepUpToDate != nil || body.PressingID != 0 {
		var err error
		if p, err = h.Library.SetAlbum(r.Context(), p.ID, body.KeepUpToDate, body.PressingID, h.Actor(r)); err != nil {
			h.fail(w, err)
			return
		}
	}
	var linked *library.AlbumFolderLink
	if body.Folder != nil {
		out, err := h.Library.LinkAlbumFolder(r.Context(), p.ID, *body.Folder, h.Actor(r))
		if err != nil {
			h.fail(w, err)
			return
		}
		linked = &out
	}
	sum, err := library.AlbumOf(r.Context(), h.Store.Read(), p)
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	if linked == nil {
		webserver.WriteJSON(w, http.StatusOK, sum)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"album": sum, "folder": linked})
}

// GetSettings answers GET /api/v1/settings/music.
func (h LibraryHandlers) GetSettings(w http.ResponseWriter, r *http.Request) {
	d, err := library.ReadMusicDefaults(r.Context(), h.Store.Read())
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, d)
}

// PutSettings answers PUT /api/v1/settings/music.
func (h LibraryHandlers) PutSettings(w http.ResponseWriter, r *http.Request) {
	d, err := library.ReadMusicDefaults(r.Context(), h.Store.Read())
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	if !webserver.Decode(w, r, &d, "send any of album_choice, new_albums, album_types, secondary_types, release_statuses, pressing_rule, musicbrainz_url, musicbrainz_allow_local_network, cache_hours") {
		return
	}
	if err := library.SetMusicDefaults(r.Context(), h.Store, d, h.Actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	d, err = library.ReadMusicDefaults(r.Context(), h.Store.Read())
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, d)
}

// ApplySettings answers POST /api/v1/settings/music/apply: the saved music
// defaults go to the artists already in the Library (all, or title_ids).
func (h LibraryHandlers) ApplySettings(w http.ResponseWriter, r *http.Request) {
	body := struct {
		Monitor  *bool   `json:"monitor"`
		TitleIDs []int64 `json:"title_ids"`
	}{}
	if !webserver.Decode(w, r, &body, "send {\"monitor\": true} to want the albums the new kinds bring in, false to only include them; title_ids limits it to those artists") {
		return
	}
	n, err := h.Library.ApplyMusicDefaults(r.Context(), body.TitleIDs, body.Monitor == nil || *body.Monitor, h.Actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]int{"artists": n})
}

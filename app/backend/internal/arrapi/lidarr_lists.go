package arrapi

import (
	"net/http"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

type lidarrArtist struct {
	ID              int64  `json:"id"`
	ArtistName      string `json:"artistName"`
	SortName        string `json:"sortName"`
	ForeignArtistID string `json:"foreignArtistId"`
	Monitored       bool   `json:"monitored"`
}

type lidarrAlbum struct {
	ID             int64  `json:"id"`
	ArtistID       int64  `json:"artistId"`
	Title          string `json:"title"`
	ForeignAlbumID string `json:"foreignAlbumId"`
	ReleaseDate    *utc   `json:"releaseDate,omitempty"`
	Monitored      bool   `json:"monitored"`
}

// missingAlbumSorts maps each lower-case sort key of the missing album list
// to the name answered and the order sorted on. Lidarr's default is the
// release date.
var missingAlbumSorts = map[string][2]string{
	"releasedate":        {"releaseDate", "release"},
	"albums.releasedate": {"albums.releaseDate", "release"},
	"title":              {"title", "title"},
	"albums.title":       {"albums.title", "title"},
}

func (h *handler) listArtists(w http.ResponseWriter, r *http.Request) {
	titles, err := library.ArrArtists(r.Context(), h.Store.Read())
	if err != nil {
		internalError(w, err)
		return
	}
	artists := make([]lidarrArtist, 0, len(titles))
	for _, t := range titles {
		artists = append(artists, lidarrArtist{ID: t.ID, ArtistName: t.Name, SortName: t.SortName,
			ForeignArtistID: t.SourceIDs["musicbrainz"], Monitored: t.KeepUpToDate})
	}
	writeJSON(w, http.StatusOK, artists)
}

func (h *handler) missingAlbums(w http.ResponseWriter, r *http.Request) {
	sort, ok := missingAlbumSorts[strings.ToLower(query(r, "sortKey"))]
	if !ok {
		sort = missingAlbumSorts["releasedate"]
	}
	pg := pagingOf(r)
	albums, total, err := library.MissingAlbums(r.Context(), h.Store.Read(), pg.kept, sort[1], !pg.asc, pg.page, pg.size)
	if err != nil {
		internalError(w, err)
		return
	}
	records := make([]lidarrAlbum, 0, len(albums))
	for _, a := range albums {
		records = append(records, lidarrAlbum{ID: a.ID, ArtistID: a.ArtistID, Title: a.Title,
			ForeignAlbumID: a.ForeignAlbumID, ReleaseDate: utcPtr(parseTime(a.ReleaseDate)), Monitored: a.Monitored})
	}
	writeJSON(w, http.StatusOK, map[string]any{"page": pg.page, "pageSize": pg.size, "sortKey": sort[0],
		"sortDirection": pg.word, "totalRecords": total, "records": records})
}

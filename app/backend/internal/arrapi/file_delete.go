package arrapi

import (
	"errors"
	"log"
	"net/http"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// filesOff is the answer when an app asks to delete a file while "Let
// these apps delete files" is off. Deleting the file is all these calls
// do, so they are refused rather than answered as done.
const filesOff = "Let these apps delete files is off in Settings > API, so the file was kept"

// episodeFile answers one episode file, as /episodefile?seriesId lists it.
func (h *handler) episodeFile(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	show, items, err := mediafiles.ShowEpisodesOfFile(ctx, h.Store.Read(), id)
	if err != nil || len(items) == 0 {
		internalError(w, notFoundIfNil(err))
		return
	}
	eps, err := h.episodesWhere(ctx, "id IN "+idList(items))
	if err == nil {
		// Asked for by id it answers even when it reads as missing elsewhere:
		// a repair tool looks its file up to delete it.
		for i := range eps {
			eps[i].EpisodeFileID = id
		}
		err = h.withFiles(ctx, eps)
	}
	if err != nil {
		internalError(w, err)
		return
	}
	for _, e := range eps {
		if e.EpisodeFile != nil && e.EpisodeFile.ID == id {
			f := *e.EpisodeFile
			f.SeriesID = show
			if f.SeasonNumber == nil {
				f.SeasonNumber = ptr(e.SeasonNumber)
			}
			writeJSON(w, http.StatusOK, f)
			return
		}
	}
	notFound(w)
}

// deleteEpisodeFile deletes one episode file, as Sonarr does: only that
// file goes, to the holding folder; another Version's copy of the same
// episodes stays. The episodes stop being kept up to date only when the
// owner chose that for deleted files. The show stays.
func (h *handler) deleteEpisodeFile(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	show, items, err := mediafiles.ShowEpisodesOfFile(ctx, h.Store.Read(), id)
	if err != nil || len(items) == 0 {
		internalError(w, notFoundIfNil(err))
		return
	}
	if h.DeleteFiles == nil || !h.DeleteFiles(ctx) {
		message(w, http.StatusConflict, filesOff)
		return
	}
	_, err = h.Library.RemoveEpisodeFile(ctx, show, id, actor(r))
	h.answerFileDelete(w, id, err)
}

// deleteMovieFile deletes one movie file. It goes to the holding folder
// and the movie stays, as deleting one file in the Library does; Keep up
// to date follows the owner's choice for deleted files, as in Radarr.
func (h *handler) deleteMovieFile(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	movie, err := h.movieOfFile(r, id)
	if err != nil || movie == 0 {
		internalError(w, notFoundIfNil(err))
		return
	}
	if h.DeleteFiles == nil || !h.DeleteFiles(ctx) {
		message(w, http.StatusConflict, filesOff)
		return
	}
	_, err = h.Library.RemoveMovieFile(ctx, movie, id, actor(r))
	h.answerFileDelete(w, id, err)
}

// movieOfFile gives the movie whose main Version holds the file, or 0.
func (h *handler) movieOfFile(r *http.Request, fileID int64) (int64, error) {
	ids, err := mediafiles.MoviesOfFiles(r.Context(), h.Store.Read(), []int64{fileID})
	if err != nil {
		return 0, err
	}
	files, err := h.movieFilesOf(r, ids, []int64{fileID})
	if err != nil || len(files) == 0 {
		return 0, err
	}
	return files[0].MovieID, nil
}

// answerFileDelete answers a file delete the way the old apps do: an
// empty object once the file is gone.
func (h *handler) answerFileDelete(w http.ResponseWriter, id int64, err error) {
	var kept library.ErrFileKept
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, map[string]any{})
	case errors.Is(err, library.ErrAlreadyRemoved), errors.Is(err, library.ErrNoSuchFile), errors.Is(err, library.ErrNotShow), errors.Is(err, library.ErrNotMovieFile):
		notFound(w)
	case errors.As(err, &kept):
		message(w, http.StatusConflict, kept.Why)
	case errors.Is(err, library.ErrProtectedFile), errors.Is(err, library.ErrProtectedCopy):
		message(w, http.StatusConflict, library.ErrProtectedFile.Error())
	default:
		log.Printf("arrapi: delete file %d: %v", id, err)
		message(w, http.StatusConflict, removeReason(err))
	}
}

// notFoundIfNil turns "nothing found" into the not-found error that
// internalError answers with 404.
func notFoundIfNil(err error) error {
	if err != nil {
		return err
	}
	return database.ErrNotFound
}

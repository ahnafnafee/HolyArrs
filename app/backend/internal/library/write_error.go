package library

import (
	"errors"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
	"net/http"
	"strconv"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// WriteError answers the library's refusals with a status and a reason.
func WriteError(w http.ResponseWriter, err error) {
	if ServiceError(w, err) {
		return
	}
	var dup *AlreadyAddedError
	var fe *FolderError
	var pf *PathFileError
	var held *HeldFilesError
	var choose *ChooseFolderError
	var none *NoStorageError
	var inGroup *FolderInGroupError
	switch {
	case errors.As(err, &choose):
		webserver.WriteJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "storage_group": choose.Group, "choices": choose.Choices})
	case errors.As(err, &none):
		webserver.WriteJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "passed": none.Reasons})
	case errors.As(err, &inGroup):
		webserver.Fail(w, http.StatusConflict, err.Error())
	case errors.Is(err, ErrGroupNameTaken), errors.Is(err, ErrPriorityTaken):
		webserver.Fail(w, http.StatusConflict, err.Error())
	case errors.Is(err, ErrGroupName), errors.Is(err, ErrGroupPriority), errors.Is(err, ErrGroupStrategy), errors.Is(err, ErrGroupMinFree), errors.Is(err, ErrGroupFolder), errors.Is(err, ErrGroupOrder):
		webserver.Fail(w, http.StatusBadRequest, err.Error())
	case errors.As(err, &pf):
		webserver.WriteJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "file": pf.RelativePath})
	case errors.As(err, &held):
		webserver.WriteJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "held": held.N})
	case errors.As(err, &dup):
		webserver.WriteJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "title_id": dup.TitleID})
	case errors.As(err, &fe):
		webserver.WriteJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "health": fe.Health.State, "reason": fe.Health.Reason})
	case errors.Is(err, ErrNeverAdd), errors.Is(err, ErrNoFolder), errors.Is(err, ErrFolderInUse), errors.Is(err, ErrFolderHeld), errors.Is(err, ErrFolderListed),
		errors.Is(err, ErrFolderTaken), errors.Is(err, ErrFolderName), errors.Is(err, ErrMainVersion), errors.Is(err, ErrVersionHasFiles), errors.Is(err, ErrVersionBusy), errors.Is(err, ErrTitleBusy), errors.Is(err, ErrSameMatch), errors.Is(err, ErrMatchChanged), errors.Is(err, ErrFileBack), errors.Is(err, ErrFolderUnread),
		errors.Is(err, ErrVersionFolder), errors.Is(err, ErrMoveBlocked), errors.Is(err, ErrProtectedCopy), errors.Is(err, ErrFolderFilesChanged), errors.Is(err, mediafiles.ErrLookOnly):
		webserver.Fail(w, http.StatusConflict, err.Error())
	case errors.Is(err, ErrBadGate), errors.Is(err, ErrBadDelay), errors.Is(err, ErrBadCustomName), errors.Is(err, ErrBadSearchWords), errors.Is(err, ErrNotMovieFolder), errors.Is(err, ErrNotShowFolder), errors.Is(err, ErrNotMusicFolder),
		errors.Is(err, ErrNoPickRules), errors.Is(err, ErrNotMusicRules), errors.Is(err, ErrNotVideoRules), errors.Is(err, ErrFolderPath), errors.Is(err, ErrFolderKind),
		errors.Is(err, ErrFolderAbsent), errors.Is(err, ErrNoMetadataIDs), errors.Is(err, ErrVersionLabel), errors.Is(err, ErrNewEpisodes),
		errors.Is(err, ErrTooManyVersions), errors.Is(err, ErrCopyChoice), errors.Is(err, ErrVersionDownloader), errors.Is(err, ErrVersionCategory):
		webserver.Fail(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, database.ErrNotFound):
		webserver.Fail(w, http.StatusNotFound, "not found")
	case errors.Is(err, metadata.ErrNotFound):
		webserver.Fail(w, http.StatusNotFound, "no movie with that id")
	case errors.Is(err, metadata.ErrNoAccess):
		webserver.Fail(w, http.StatusServiceUnavailable, err.Error())
	default:
		webserver.Internal(w, "api", err)
	}
}

// ServiceError keeps service failures useful without exposing transport
// or credential details. Direct provider errors retain their existing answers.
func ServiceError(w http.ResponseWriter, err error) bool {
	var message string
	status := http.StatusServiceUnavailable
	switch {
	case metadata.SourceOff(err):
		metadata.WriteSourceOff(w)
		return true
	case errors.Is(err, metadata.ErrServiceAccess):
		message = metadata.ErrServiceAccess.Error()
	case metadata.FakeIPHost(err) != "":
		message = outbound.FakeIPMessage(metadata.FakeIPHost(err))
	case errors.Is(err, metadata.ErrServiceSlow):
		message = metadata.ErrServiceSlow.Error()
	case errors.Is(err, metadata.ErrServiceUnavailable):
		message = metadata.ErrServiceUnavailable.Error()
	case errors.Is(err, metadata.ErrServiceBusy):
		var secs int
		if message, secs = metadata.BusyLine(time.Now()); secs > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(secs))
		}
	case errors.Is(err, metadata.ErrServiceIncomplete):
		message = metadata.ErrServiceIncomplete.Error()
	case errors.Is(err, metadata.ErrServiceInvalid):
		status = http.StatusBadGateway
		message = metadata.ErrServiceInvalid.Error()
	default:
		return false
	}
	webserver.Fail(w, status, message)
	return true
}

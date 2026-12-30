package downloads

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// Stage 4.1: the Downloads screen and Needs a decision.
func (a *Web) downloadsRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/downloads/view", a.DownloadsView)
	m.HandleFunc("POST /api/v1/downloads/{id}/remove", a.removeDownload)
	m.HandleFunc("POST /api/v1/downloads/{id}/import", a.importDownload)
	m.HandleFunc("POST /api/v1/downloads/clear-now", a.clearNow)
	m.HandleFunc("POST /api/v1/downloads/{id}/cancel-removal", a.cancelRemoval)
	m.HandleFunc("GET /api/v1/needs-decision", a.needsDecision)
	a.downloadControlRoutes(m)
	a.clientMatchRoutes(m)
	m.HandleFunc("POST /api/v1/needs-decision/{id}/decide", a.decide)
}

// DownloadRow is one row of the Downloads screen, in plain words.
type DownloadRow struct {
	DownloadView
	Phase      string `json:"phase"` // waiting, downloading, stalled, paused, failed, vanished, removed, waiting_to_import, importing, needs_a_decision, done
	Name       string `json:"name"`
	TitleID    int64  `json:"title_id,omitempty"`
	Title      string `json:"title"`
	Year       *int   `json:"year,omitempty"`
	Version    string `json:"version"`
	Downloader string `json:"downloader"`
	// Path is the folder or file the Downloader holds it in, as it sees it
	// (the Remove confirm names it when files go too). Empty when unknown.
	Path string `json:"path,omitempty"`
	// DownloaderKind is the Downloader's adapter (qbittorrent, sabnzbd...) and
	// Protocol its torrent or usenet.
	DownloaderKind string     `json:"downloader_kind,omitempty"`
	Protocol       string     `json:"protocol,omitempty"`
	Size           int64      `json:"size"`
	StartedAt      *time.Time `json:"started_at,omitempty"`
	FinishedAt     *time.Time `json:"finished_at,omitempty"`
	UpdatedAt      time.Time  `json:"updated_at"`
	SlotState      string     `json:"slot_state,omitempty"`
	CanAct         bool       `json:"can_act"` // Mark failed and Remove
	// ClientLocked says HolyArrs may not change this row's Downloader (its switch
	// is off, or it is listed read only): pause, queue and torrent controls are off,
	// Mark failed and Remove (HolyArrs' own records) still work.
	ClientLocked bool `json:"client_locked,omitempty"`
	// HideOnly says Remove only takes this ended job off the Downloads
	// screen: its Downloader is read-only and keeps it (#2547).
	HideOnly bool `json:"hide_only,omitempty"`
	// DownloaderGone says the row's Downloader was removed and no other one
	// holds it: Remove clears HolyArrs' own record only.
	DownloaderGone bool `json:"downloader_gone,omitempty"`
	// CanImport says a finished download still waits for its import, which
	// Import again asks for.
	CanImport bool `json:"can_import,omitempty"`
	// Processing says a plugin is working on the files before the import,
	// and ProcessingNote is what it says it is doing.
	Processing     bool   `json:"processing,omitempty"`
	ProcessingNote string `json:"processing_note,omitempty"`
	// A refused import: why, in the importer's words, and the download's
	// folder Import files by hand opens on (managers only; "" when unread).
	RefusedWhy   string `json:"refused_why,omitempty"`
	ImportFolder string `json:"import_folder,omitempty"`
	// CleanupWait names the episodes a partly done import still waits for:
	// remove after seeding holds this torrent until they are in or no
	// longer wanted.
	CleanupWait []string `json:"cleanup_wait,omitempty"`
	// Replaced says a failed copy was turned down and HolyArrs moved on (it
	// searches again or already has another copy), so it is no problem.
	Replaced bool `json:"replaced,omitempty"`
	// Shows: the kind of Title, the episodes the download covers and a
	// short line naming them ("S01E01-E03, 3 episodes").
	// Artists: Episodes lists the tracks and Album names the album.
	Kind     string        `json:"kind,omitempty"` // movie, show, artist
	Episodes []EpisodeLine `json:"episodes,omitempty"`
	Covers   string        `json:"covers,omitempty"`
	Album    string        `json:"album,omitempty"`
	// Client items: a torrent read straight from the client's own list.
	// ClientItem rows have no HolyArrs download id (ID 0) and are addressed
	// by DownloaderID and Hash; Outside says HolyArrs never sent it.
	ClientItem bool `json:"client_item,omitempty"`
	// FilesStay: Remove keeps this finished download's files (in or around a Library folder).
	FilesStay bool `json:"files_stay,omitempty"`
	Outside   bool `json:"outside,omitempty"`
	// Linked says an outside torrent is matched to a Library title (a
	// client_links row): Title, Kind and Covers come from that link.
	Linked       bool   `json:"linked,omitempty"`
	DownloaderID int64  `json:"downloader_id,omitempty"`
	Hash         string `json:"hash,omitempty"`
	Category     string `json:"category,omitempty"`
	// Tags are the torrent client's own tags. Automatic says HolyArrs started
	// this download itself, not a person.
	Tags      []string `json:"tags,omitempty"`
	Automatic bool     `json:"automatic,omitempty"`
	// Group joins the torrents of one Downloader that seed the same data
	// (cross-seeds); "" for a torrent with no twin.
	Group string `json:"group,omitempty"`
	// RequestedBy names who added the row's Library title ("Added in
	// <client>" for an outside item whose title nobody added by hand).
	// SourceName and SourceID are the Source the release came from, for
	// downloads HolyArrs sent; PostedAt when the Usenet post was made.
	RequestedBy string     `json:"requested_by,omitempty"`
	SourceName  string     `json:"source_name,omitempty"`
	SourceID    int64      `json:"source_id,omitempty"`
	PostedAt    *time.Time `json:"posted_at,omitempty"`
	// Ratio is a torrent's share ratio as the client reports it; nil unknown.
	Ratio *float64 `json:"ratio,omitempty"`
	// Limits are a client torrent's own seeding rules (-2 the client's
	// global rule, -1 none), when the client reports them.
	Limits *ShareLimits `json:"limits,omitempty"`
	// ClientHint is a client torrent's finer state where the phase is too
	// coarse: checking, moving, errored, missing (files gone) or idle_seed
	// (finished, nobody asking for it now).
	ClientHint string `json:"client_hint,omitempty"`
	// QueuePos is a client torrent's place in the client's queue (0 not
	// queued); Tracker the host of the tracker it works with now.
	QueuePos int    `json:"queue_pos,omitempty"`
	Tracker  string `json:"tracker,omitempty"`
	// ClearWaiting is set for an imported Usenet download whose clear from
	// its Downloader failed and is tried again later.
	ClearWaiting *ClearWait `json:"clear_waiting,omitempty"`
	// TrackerProblem: error, warning or announce (no tracker answered).
	TrackerProblem string `json:"tracker_problem,omitempty"`
	// Availability is a downloading torrent's full copies in the swarm
	// (under 1: nobody holds every piece); nil when unknown.
	Availability *float64 `json:"availability,omitempty"`
	// LiveKey is the row's key in push updates ("<downloader id>:<external
	// id>"); empty for rows no client item backs.
	LiveKey string `json:"live_key,omitempty"`
	// LimitDown and LimitUp are a client torrent's own speed caps (bytes per
	// second, absent when none).
	LimitDown int64 `json:"limit_down,omitempty"`
	LimitUp   int64 `json:"limit_up,omitempty"`
}

// DownloadTotals are the bytes per second moving across every active download.
type DownloadTotals struct {
	Speed   int64 `json:"speed"`
	UpSpeed int64 `json:"up_speed"`
}

// EpisodeLine is one episode (or track) a download covers, with where its
// Slot is. A track carries its disc in Season and its number in Episode.
type EpisodeLine struct {
	SlotID  int64  `json:"slot_id"`
	Season  int    `json:"season"`
	Episode int    `json:"episode"`
	Label   string `json:"label"` // S01E02; a track: Track 02, Disc 2 track 03
	Name    string `json:"name,omitempty"`
	State   string `json:"state"`
	Track   bool   `json:"track,omitempty"`
	// elsewhere: the Slot waits on another download now.
	elsewhere bool
}

// episodeLines reads the episodes of a show download's Slots, in order.
func episodeLines(ctx context.Context, db *sql.DB, slotIDs []int64) []EpisodeLine {
	byID := episodeLinesMap(ctx, db, slotIDs)
	out := make([]EpisodeLine, 0, len(byID))
	seen := map[int64]bool{}
	for _, id := range slotIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		if e, ok := byID[id]; ok {
			out = append(out, e)
		}
	}
	SortLines(out)
	return out
}

func episodeLinesMap(ctx context.Context, db *sql.DB, slotIDs []int64) map[int64]EpisodeLine {
	out := map[int64]EpisodeLine{}
	if len(slotIDs) == 0 {
		return out
	}
	raw, _ := json.Marshal(slotIDs)
	rows, err := db.QueryContext(ctx, `SELECT s.id, s.state, i.kind, CASE i.kind WHEN 'track' THEN COALESCE(json_extract(i.numbers, '$.disc'), 1) ELSE json_extract(i.numbers, '$.season') END,
		CASE i.kind WHEN 'track' THEN json_extract(i.numbers, '$.track') ELSE json_extract(i.numbers, '$.episode') END, i.name
		FROM slots s JOIN items i ON i.id = s.item_id WHERE s.id IN (SELECT value FROM json_each(?))`, string(raw))
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var e EpisodeLine
		var season, episode sql.NullInt64
		var name sql.NullString
		var kind string
		if rows.Scan(&e.SlotID, &e.State, &kind, &season, &episode, &name) != nil {
			continue
		}
		e.Season, e.Episode, e.Name = int(season.Int64), int(episode.Int64), name.String
		labelLine(&e, kind)
		out[e.SlotID] = e
	}
	return out
}

// PhaseLabels are the words people see on the Downloads screen.
var PhaseLabels = map[string]string{
	"waiting": "Waiting its turn", "downloading": "Downloading", "stalled": "Stalled", "paused": "Paused in the Downloader",
	"failed": "Failed", "vanished": "Failed", "removed": "Removed", "waiting_to_import": "Waiting to import",
	"importing": "Importing", "needs_a_decision": "Review", "import_refused": "Import refused", "done": "Done",
}

// FilesGoneText is a finished download's row when another app took its files first.
const FilesGoneText = "Another app took the files before HolyArrs could import them."

// phase is a Download's place in plain words: its own state while it
// downloads, then where its Slot is once the Downloader is done.
func phase(d domain.Download, slot string) string {
	switch d.State {
	case "sent", "queued":
		return "waiting"
	case "downloading", "stalled", "paused", "failed", "vanished":
		return d.State
	case "cleaned":
		return "removed"
	}
	switch mediafiles.SlotState(slot) {
	case mediafiles.SlotImporting:
		return "importing"
	case mediafiles.SlotNeedsADecision:
		return "needs_a_decision"
	case mediafiles.SlotRejected:
		return "import_refused"
	case mediafiles.SlotDownloading, mediafiles.SlotStalled, mediafiles.SlotChosen:
		return "waiting_to_import"
	}
	return "done"
}

func (a *Web) DownloadsView(w http.ResponseWriter, r *http.Request) {
	if maySeeStandaloneSearch(r.Context()) {
		w.Header().Set("Cache-Control", "private, no-store")
	}
	// People who may not manage the Library watch only the downloads for
	// titles they asked for, and act on none of them. A plugin reads every
	// download, and acts on none either.
	// (No person on the request: the sign-in layer is off, as in tests.)
	who, ok := webserver.From(r.Context())
	manage := !ok || who.Has(webserver.PermManageLibrary)
	// A download a person removed, or one removed in the Downloader itself
	// (vanished), leaves the list; its row stays for History.
	// Its Downloader's copy is kept off the client rows below while the removal
	// is pending or new, and after that shows as an outside row (see
	// knownTitles).
	where, args := "state NOT IN ('cleaned', 'vanished')", []any{}
	// People who approve read the downloads of every approved ask on the
	// Requests page (?asked=1), as they read everyone's asks there;
	// the rows stay the plain ones members get.
	asked := r.URL.Query().Get("asked") == "1"
	if !manage && !who.IsPlugin() && !(asked && ok && who.Has(webserver.PermApprove)) {
		where += ` AND EXISTS (SELECT 1 FROM json_each(downloads.slot_ids) j JOIN slots s ON s.id = j.value JOIN items i ON i.id = s.item_id
			JOIN asks a ON a.title_id = i.title_id JOIN ask_people p ON p.ask_id = a.id WHERE p.user_id = ?)`
		args = append(args, who.UserID)
	}
	// Downloads of a Library part hidden from the person stay out (#1346).
	if hide := (metadata.View{Hidden: who.HiddenParts}).HiddenKinds(); len(hide) > 0 {
		where += ` AND NOT EXISTS (SELECT 1 FROM json_each(downloads.slot_ids) j JOIN slots s ON s.id = j.value JOIN items i ON i.id = s.item_id
			JOIN titles t ON t.id = i.title_id WHERE t.kind IN (?` + strings.Repeat(",?", len(hide)-1) + `))`
		args = append(args, hide...)
	}
	// ?client=<id> reads one client's rows only (the page lost that client's
	// patches). Its rev is taken before the rows, so the rows are at least as
	// new as the rev and the patches after it apply on top.
	only, _ := strconv.ParseInt(r.URL.Query().Get("client"), 10, 64)
	var revs map[int64]uint64
	if a.syncOn() {
		revs = a.DLSync.Store.Revs()
		if only > 0 {
			revs = map[int64]uint64{only: revs[only]}
		}
	}
	if only > 0 {
		where += " AND downloader_id = ?"
		args = append(args, only)
	}
	// ?asked=1 reads each download that matches an approved ask, with no
	// cap, so the Requests page counts failed asks exactly.
	n := viewLimit(r)
	if asked {
		where += ` AND EXISTS (SELECT 1 FROM asks a WHERE ` + strings.ReplaceAll(downloadMatchesAskSQL, "d.slot_ids", "downloads.slot_ids") + ` AND a.state = 'approved')`
		n = -1
	}
	db := a.read()
	ctx := r.Context()
	q, qargs := where+" ORDER BY id DESC", append([]any{}, args...)
	if n > 0 {
		// The limit is for history only: a download openSQL picks is always
		// sent, however old, so it never drops off Now or the counter. One row past the limit is read to learn whether older
		// history is left out, with no extra query when there is none.
		q = where + ` AND (id >= COALESCE((SELECT id FROM downloads WHERE ` + where + ` ORDER BY id DESC LIMIT 1 OFFSET ?), 0) OR ` + openSQL + `) ORDER BY id DESC`
		qargs = append(append(append([]any{}, args...), args...), n)
	}
	ds, err := database.Select[domain.Download](ctx, db, "downloads", q, qargs...)
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	// The older history this answer leaves out is counted per stage, so the
	// tabs show real totals and the list can ask for more.
	var older []domain.Download
	if n > 0 && len(ds) > n {
		// ds is newest first and the older open downloads come last, so
		// ds[n] is the first row past the limit.
		past := ds[n]
		// ?rest=0 (the sidebar counter) skips the count and only learns
		// whether the row past the limit is history.
		upTo, count := "id <= ?", r.URL.Query().Get("rest") != "0"
		if !count {
			upTo = "id = ?"
		}
		older, err = olderDownloads(ctx, db, where+` AND `+upTo+` AND NOT (`+openSQL+`)`, append(append([]any{}, args...), past.ID)...)
		if err != nil {
			webserver.Internal(w, "api", err)
			return
		}
		// The row past the limit stays only when it is an open one.
		if slices.ContainsFunc(older, func(d domain.Download) bool { return d.ID == past.ID }) {
			ds = append(ds[:n:n], ds[n+1:]...)
		}
		if !count {
			older = nil
		}
	}
	// One read per related table for the whole page (no read per row).
	names := a.downloaderNames(ctx)
	relIDs, slotIDs, doneIDs, endIDs := []int64{}, []int64{}, []int64{}, []int64{}
	for _, d := range ds {
		if d.ReleaseID != nil {
			relIDs = append(relIDs, *d.ReleaseID)
		}
		slotIDs = append(slotIDs, d.SlotIDs...)
		if d.State == "finished" {
			doneIDs = append(doneIDs, d.ID)
		}
		if d.State == "finished" || d.State == "seeding" {
			endIDs = append(endIDs, d.ID)
		}
	}
	rels := releaseNames(ctx, db, relIDs)
	// A finished download whose own import was refused says so, whatever its
	// Slot did next (kept the copy it had, or looks for another).
	var refused map[int64]string
	if len(doneIDs) > 0 {
		refused, _ = mediafiles.RefusedDownloads(ctx, db, doneIDs)
	}
	gone, _ := mediafiles.GoneDownloads(ctx, db, endIDs)
	// Read only when a row waits for its import.
	processing := sync.OnceValue(func() map[int64]string { return processingDownloads(ctx, db) })
	// Only torrents whose Downloader removes them after seeding can be held.
	holdIDs := map[int64][]int64{}
	for _, d := range ds {
		if n := names[d.DownloaderID]; d.State == "finished" && n.Protocol == "torrent" && n.AfterImport == "remove" {
			holdIDs[d.ID] = d.SlotIDs
		}
	}
	held, _ := mediafiles.CleanupWaiting(ctx, db, holdIDs)
	// Videos no episode fits keep their download and can be imported by hand (#2571).
	doneDL := []int64{}
	for _, d := range ds {
		if d.State == "finished" || d.State == "seeding" {
			doneDL = append(doneDL, d.ID)
		}
	}
	unmatched, _ := mediafiles.UnmatchedWaiting(ctx, db, doneDL)
	slots := slotInfos(ctx, db, slotIDs)
	titleIDs := []int64{}
	for _, si := range slots {
		if si.full {
			titleIDs = append(titleIDs, si.titleID)
		}
	}
	local := mediafiles.LocalNames(r, a.Metadata, db, titleIDs)
	a.localEpisodes(r, db, slots)
	waits := ClearWaits(ctx, db)
	latest := map[int64]int64{}
	recordLatestSlots(latest, ds)
	recordLatestSlots(latest, older)
	if only > 0 {
		newerTriesElsewhere(ctx, db, latest, only, ds, older)
	}
	rows := make([]DownloadRow, 0, len(ds))
	shown := map[clientKey]bool{}
	for _, d := range ds {
		row := DownloadRow{DownloadView: DownloadViewOf(d), StartedAt: d.StartedAt, FinishedAt: d.FinishedAt, UpdatedAt: d.UpdatedAt, Name: d.ExternalID, Path: d.SavePath}
		if cw, ok := waits[d.ID]; ok && manage {
			row.ClearWaiting = &cw
		}
		if d.ExternalID != "" {
			shown[clientKey{d.DownloaderID, strings.ToLower(d.ExternalID)}] = true
			row.LiveKey = LiveKey(d.DownloaderID, d.ExternalID)
		}
		n := names[d.DownloaderID]
		row.Downloader, row.DownloaderKind, row.Protocol = n.Name, n.Adapter, n.Protocol
		if manage {
			a.storeLabels(&row, d.DownloaderID, d.ExternalID)
		}
		// A torrent of HolyArrs' own is also addressed by Downloader and hash,
		// so a selection can act on it together with outside torrents.
		if h := strings.ToLower(d.ExternalID); n.Protocol == "torrent" && validHash(h) {
			row.DownloaderID, row.Hash = d.DownloaderID, h
		}
		if d.ReleaseID != nil {
			if rl, ok := rels[*d.ReleaseID]; ok {
				row.Name, row.Size = rl.name, rl.size
				// Which Source and who asked are for people who manage the Library.
				if manage {
					row.SourceName, row.SourceID = rl.source, rl.sourceID
				}
				if n.Protocol == "usenet" {
					row.PostedAt = rl.posted
				}
			}
		}
		if len(d.SlotIDs) > 0 {
			if si, ok := slots[d.SlotIDs[0]]; ok && si.full {
				row.SlotState, row.TitleID, row.Title, row.Version, row.Kind = si.line.State, si.titleID, cmp.Or(local[si.titleID], si.title), si.version, si.kind
				if si.year.Valid {
					y := int(si.year.Int64)
					row.Year = &y
				}
			}
		}
		own := ownStateOf(d, slots, refused, latest)
		row.Phase = own.phase
		// The save folder on the host is for people who manage the Library.
		if !manage {
			row.Path = ""
		}
		if row.Kind == "artist" && len(d.SlotIDs) > 0 {
			row.Album, row.Year = "", nil
			if si, ok := slots[d.SlotIDs[0]]; ok && si.album.Valid {
				row.Album = si.album.String
				if y, err := strconv.Atoi(si.albumYear.String); err == nil && y > 0 {
					row.Year = &y
				}
			}
		}
		if row.Kind == "show" || row.Kind == "artist" {
			row.Episodes = linesOf(d.ID, d.SlotIDs, slots)
			row.Covers = Covers(row.Episodes)
		}
		for _, id := range held[d.ID] {
			label := row.Title
			if si, ok := slots[id]; ok && si.line.Label != "" && (row.Kind == "show" || row.Kind == "artist") {
				label = si.line.Label
			}
			row.CleanupWait = append(row.CleanupWait, label)
		}
		if left := unmatched[d.ID]; len(left) > 0 {
			row.CleanupWait = append(row.CleanupWait, left...)
			if manage && row.ImportFolder == "" {
				row.ImportFolder = a.importer().ReviewFolder(ctx, d.ID)
			}
		}
		if why, ok := refused[d.ID]; ok {
			row.RefusedWhy = why
			if manage {
				row.ImportFolder = a.importer().ReviewFolder(ctx, d.ID)
			}
		}
		pendingFiles := own.pending
		// Its Release is gone (deleting a Source deletes its Releases): name
		// it by what the Downloader held, else its Title, not by a hash.
		if row.Name == d.ExternalID {
			if n := cmp.Or(seenName(d.FilesSeen), row.Title); n != "" {
				row.Name = n
			}
		}
		row.Label = PhaseLabels[row.Phase]
		ended := finishedState(d.State)
		// A finished one may be removed while its Downloader may be changed
		// and no import is placing its files.
		row.CanAct = (row.Active || ended && !ReadOnlyFor(n) && row.Phase != "importing" || d.State == "failed") && manage
		row.ClientLocked = ReadOnlyFor(n)
		row.HideOnly = manage && row.ClientLocked && (ended && row.Phase != "importing" || d.State == "failed")
		if n.ID == 0 || n.Removed {
			// Its Downloader was removed: only HolyArrs' own record can change,
			// and a finished one can still be removed.
			row.DownloaderGone = row.Active || ended || d.State == "failed"
			row.CanAct = manage && row.DownloaderGone
			row.ClientLocked = true
			row.HideOnly = false
		}
		row.CanImport = manage && ended && row.Phase == "waiting_to_import" && !pendingFiles
		row.Replaced = own.replaced
		if row.Phase == "waiting_to_import" {
			row.ProcessingNote, row.Processing = processing()[d.ID]
		}
		if d.State == "cleaned" && d.StateReason != nil {
			row.Text = upperFirst(*d.StateReason) + "."
		}
		switch row.Phase {
		case "waiting_to_import":
			row.Text = "The Downloader is done; HolyArrs will import it next."
		case "importing":
			row.Text = "HolyArrs is putting the files in the library."
		case "needs_a_decision":
			row.Text = "The import could not finish on its own; see Needs a decision."
		case "import_refused":
			row.Text = "The files were not what the name said; HolyArrs looks for another copy."
			if d.ReleaseID == nil {
				row.Text = "The files were not what the name said; they stay in the Downloader."
			}
			if row.SlotState == string(mediafiles.SlotInLibrary) {
				row.Text = "The files were not what the name said; the copy already in the library stays."
			}
		case "done":
			row.Text = "In the library."
			if gone[d.ID] {
				row.Text = FilesGoneText
			}
		}
		if t := showText(row.Phase, row.Episodes); t != "" && d.State != "cleaned" && !row.Active {
			row.Text = t
		}
		if pendingFiles {
			row.Text = "Waiting for the files to arrive; HolyArrs will check again automatically."
		}
		rows = append(rows, row)
	}
	if manage {
		a.rowOwners(ctx, rows)
	}
	// Managers see everything in their torrent clients, as the client's own
	// screen does: the torrents HolyArrs did not send come after its own.
	// Rows come from the background reader's snapshots: a client that is
	// slow or down never holds the page up, and its health says why.
	var outside []DownloadRow
	health := []ClientHealth{}
	if manage {
		outside, health = a.clientRows(ctx, names, shown)
		// HolyArrs' own torrents take the ratio and the real size the reader's
		// snapshot saw (the pane shows that size too).
		if a.DLSync != nil {
			for i := range rows {
				if rows[i].Ratio == nil && rows[i].Protocol == "torrent" {
					rows[i].Ratio = a.storeRatio(rows[i].DownloaderID, rows[i].Hash)
				}
				if s := a.storeSize(rows[i].DownloaderID, rows[i].Hash); s > 0 && rows[i].Protocol == "torrent" {
					rows[i].Size = s
				}
				a.storeLive(&rows[i])
			}
		}
		a.markFilesStay(ctx, rows, names)
		if a.DLSync != nil {
			all := make([]*DownloadRow, 0, len(rows)+len(outside))
			for i := range rows {
				all = append(all, &rows[i])
			}
			for i := range outside {
				all = append(all, &outside[i])
			}
			markGroups(all, func(id int64, hash string) (Job, bool) {
				return a.DLSync.Store.Item(id, strings.ToLower(hash))
			})
		}
	}
	// Totals count every row, before the outside rows are paged: download
	// speed from what is moving, upload from everything that sends (seeding
	// torrents too).
	if only > 0 {
		keep := outside[:0:0]
		for _, row := range outside {
			if row.DownloaderID == only {
				keep = append(keep, row)
			}
		}
		outside = keep
	}
	total := viewTotals(rows, outside)
	// An older download of HolyArrs' own that its Downloader still holds is
	// already an outside row, counted in outside_rest: it is not counted twice.
	inClient := map[clientKey]bool{}
	for _, row := range outside {
		inClient[clientKey{row.DownloaderID, strings.ToLower(row.Hash)}] = true
	}
	cursor := r.URL.Query().Get("cursor")
	page, next := pageOutside(outside, cursor, outsideLimit(r))
	rows = append(rows, page...)
	out := map[string]any{"downloads": rows, "totals": total, "clients": health, "outside_total": len(outside), "next_cursor": next,
		"outside_rest": outsideRest(outside, cursor, len(page)), "own_rest": ownRest(ctx, db, older, names, inClient, latest)}
	if manage && spaceFeature() {
		out["space_waits"] = a.Manager().spaceWaits(ctx)
	}
	if a.syncOn() {
		// Someone is watching: the reader reads faster (no write, no call).
		a.DLSync.Watched()
		out["revs"] = revs
		if a.Live != nil {
			out["boot"] = a.Live.Boot()
		}
	}
	webserver.WriteJSON(w, http.StatusOK, out)
}

// RestOf is the outside rows of one Downloader a view answer left out:
// its protocol (so a Torrent or Usenet filter counts only its own) and how
// many there are per stage.
type RestOf struct {
	Protocol string         `json:"protocol"`
	Stages   map[string]int `json:"stages"`
}

// outsideRest counts, per Downloader id and stage, the outside rows this
// answer leaves out (those before the cursor and after its page), so the
// tabs can count every torrent while the page counts its own rows live.
func outsideRest(outside []DownloadRow, cursor string, sent int) map[string]RestOf {
	from, err := strconv.Atoi(cursor)
	if err != nil || from < 0 {
		from = 0
	}
	rest := map[string]RestOf{}
	for i, row := range outside {
		if i >= from && i < from+sent {
			continue
		}
		k := strconv.FormatInt(row.DownloaderID, 10)
		e, ok := rest[k]
		if !ok {
			e = RestOf{Protocol: row.Protocol, Stages: map[string]int{}}
		}
		e.Stages[stageOf(row)]++
		rest[k] = e
	}
	return rest
}

// stageOf places a row on the stage the Downloads tabs count it under. It
// must match stageOf in frontend/src/lib/downloads/status-tabs.ts.
func stageOf(r DownloadRow) string {
	if r.ClientHint == "checking" || r.ClientHint == "moving" {
		return "checking"
	}
	switch r.Phase {
	case "waiting":
		return "queued"
	case "paused":
		return "paused"
	case "downloading":
		if r.Progress >= 1 {
			return "importing"
		}
		return "downloading"
	case "stalled":
		return "stalled"
	case "waiting_to_import", "importing":
		return "importing"
	case "needs_a_decision":
		return "decide"
	case "failed", "vanished":
		if r.Replaced {
			return "done"
		}
		return "failed"
	case "import_refused":
		return "failed"
	case "done":
		if r.State == "seeding" {
			return "seeding"
		}
		return "done"
	}
	return "done"
}

// viewTotals adds up the speeds of HolyArrs' rows and every client row.
func viewTotals(sets ...[]DownloadRow) DownloadTotals {
	var t DownloadTotals
	for _, rows := range sets {
		for _, row := range rows {
			if row.Active && row.State == "downloading" {
				t.Speed += row.Speed
			}
			t.UpSpeed += row.UpSpeed
		}
	}
	return t
}

// OutsideCap is how many outside rows one view answer carries by default.
const OutsideCap = 200

// outsideMax is the most outside rows one view answer carries (the page asks
// for 2,000 at a time and more as the list scrolls). It keeps one answer to a
// few megabytes; the rest are counted, and reached with the cursor.
const outsideMax = 5000

// outsideLimit is the page size for outside rows (?outside_limit=, 1-5000;
// more is held at 5000, so asking past it never drops back to the first 200).
func outsideLimit(r *http.Request) int {
	n, err := strconv.Atoi(r.URL.Query().Get("outside_limit"))
	if err != nil || n <= 0 {
		return OutsideCap
	}
	return min(n, outsideMax)
}

// pageOutside returns one page of outside rows from the cursor (an offset
// into the stable order clientRows gives) and the cursor of the next page,
// "" when this page is the last.
func pageOutside(rows []DownloadRow, cursor string, n int) ([]DownloadRow, string) {
	from, err := strconv.Atoi(cursor)
	if err != nil || from < 0 {
		from = 0
	}
	if from >= len(rows) {
		return nil, ""
	}
	to := min(from+n, len(rows))
	if to == len(rows) {
		return rows[from:to], ""
	}
	return rows[from:to], strconv.Itoa(to)
}

// releaseNames reads the names and sizes of many Releases at once.
func releaseNames(ctx context.Context, db *sql.DB, ids []int64) map[int64]releaseLine {
	out := map[int64]releaseLine{}
	inChunks(ids, func(part []any, marks string) {
		rs, err := db.QueryContext(ctx, `SELECT r.id, r.name, r.size, r.source_id, COALESCE(s.name, ''), COALESCE(r.published_at, '')
			FROM releases r LEFT JOIN sources s ON s.id = r.source_id WHERE r.id IN (`+marks+")", part...)
		if err != nil {
			return
		}
		defer rs.Close()
		for rs.Next() {
			var id int64
			var v releaseLine
			var posted string
			if rs.Scan(&id, &v.name, &v.size, &v.sourceID, &v.source, &posted) == nil {
				if v.source == "" {
					v.sourceID = 0
				}
				if t, err := time.Parse(time.RFC3339Nano, posted); err == nil {
					t = t.UTC()
					v.posted = &t
				}
				out[id] = v
			}
		}
	})
	return out
}

// slotInfos reads many Slots at once.
func slotInfos(ctx context.Context, db *sql.DB, ids []int64) map[int64]slotInfo {
	out := map[int64]slotInfo{}
	inChunks(ids, func(part []any, marks string) {
		rs, err := db.QueryContext(ctx, `SELECT s.id, s.state, i.kind, CASE i.kind WHEN 'track' THEN COALESCE(json_extract(i.numbers, '$.disc'), 1) ELSE json_extract(i.numbers, '$.season') END,
			CASE i.kind WHEN 'track' THEN json_extract(i.numbers, '$.track') ELSE json_extract(i.numbers, '$.episode') END, i.name,
			t.id, t.name, t.year, t.kind, v.label, p.name, substr(p.release_date, 1, 4), s.active_download_id, COALESCE(s.last_reason, '')
			FROM slots s JOIN items i ON i.id = s.item_id JOIN titles t ON t.id = i.title_id
			LEFT JOIN versions v ON v.id = s.version_id LEFT JOIN parts p ON p.id = i.part_id WHERE s.id IN (`+marks+`)`, part...)
		if err != nil {
			return
		}
		defer rs.Close()
		for rs.Next() {
			var si slotInfo
			var season, episode sql.NullInt64
			var name, version sql.NullString
			var kind string
			if rs.Scan(&si.line.SlotID, &si.line.State, &kind, &season, &episode, &name, &si.titleID, &si.title, &si.year, &si.kind, &version, &si.album, &si.albumYear, &si.active, &si.lastReason) != nil {
				continue
			}
			si.line.Season, si.line.Episode, si.line.Name = int(season.Int64), int(episode.Int64), name.String
			labelLine(&si.line, kind)
			si.version, si.full = version.String, version.Valid
			out[si.line.SlotID] = si
		}
	})
	return out
}

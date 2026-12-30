package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/discover"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
	"github.com/HolyArrs/holyarrs/app/backend/internal/shows"
	"github.com/HolyArrs/holyarrs/app/backend/internal/subtitles"
)

// SubtitleFileView is one main File with its subtitles.
type SubtitleFileView = subtitles.FileView

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// SlotView, TitleView, VersionView and ArtistInfo are the titleview module's views.
type (
	SlotView    = discover.SlotView
	TitleView   = discover.TitleView
	VersionView = discover.VersionView
	ArtistInfo  = discover.ArtistInfo
)

// showError answers show refusals; anything else goes to library.WriteError.
func showError(w http.ResponseWriter, err error) { shows.ShowError(w, err, library.WriteError) }

// EpisodeSlot and EpisodeView are the shows module's episode views.
type (
	EpisodeSlot = shows.EpisodeSlot
	EpisodeView = shows.EpisodeView
)

// ShowInfo is what a show's page needs besides the shared Title fields.
type ShowInfo = shows.Info

// StateLabels are the words people see for Slot states.
var StateLabels = mediafiles.StateLabels

// artworkLinks is discover.ArtworkLinks.
var artworkLinks = discover.ArtworkLinks

func (a *handlers) titleView(ctx context.Context, t mediafiles.Title) (TitleView, error) {
	return a.tv().View(ctx, t)
}

// tv is the title view builder over this API's services.
func (a *handlers) tv() *discover.ViewHandlers {
	d := discover.ViewDeps{Store: a.s.Store, Asks: a.s.Asks, Live: a.s.Live}
	if a.s.Library != nil {
		d.Groups = a.s.Library.EpisodeGroups
	}
	return discover.NewView(d)
}

// publishTitle sends the changed title to live pages (discover.PublishTitle).
func (a *handlers) publishTitle(r *http.Request, id int64) { a.tv().PublishTitle(r.Context(), id) }

func (a *handlers) titlesTag(r *http.Request) string {
	key := a.titleReadKey(r)
	if key == "" {
		return ""
	}
	return webserver.TagFor(key, strconv.FormatInt(time.Now().UTC().Truncate(time.Minute).Unix(), 10))
}

func (a *handlers) titleReadKey(r *http.Request) string {
	rev := a.s.Store.HomeTag()
	if rev == "" {
		return ""
	}
	who, signed := webserver.From(r.Context())
	kid := a.kidMax(r)
	safeMode := a.s.Parts != nil && a.s.Parts.SafeMode
	return webserver.TagFor(
		"titles",
		rev,
		r.URL.RawQuery,
		fmt.Sprintf("%t:%d:%s:%d:%t:%t:%s", signed, who.UserID, who.Role, who.KeyID, who.Has(webserver.PermManageLibrary), who.Has(webserver.PermApprove), strings.Join(who.HiddenParts, ",")),
		kid.Max+":"+strings.Join(kid.Hidden, ","),
		metadata.TextLanguage(r),
		fmt.Sprintf("%t:%t:%t:%t", safeMode, a.partIsOn(parts.Movies), a.partIsOn(parts.Shows), a.partIsOn(parts.Music)),
	)
}

func (a *handlers) listTitles(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Has("newest") {
		a.listNewestTitles(w, r)
		return
	}
	query := r.URL.Query().Get("q")
	kind := strings.TrimSpace(r.URL.Query().Get("kind"))
	if kind != "" && kind != "movie" && kind != "show" && kind != "artist" {
		webserver.Fail(w, http.StatusBadRequest, "kind must be movie, show or artist")
		return
	}
	wantBrief := r.URL.Query().Has("brief")
	var ids []int64
	byID := r.URL.Query().Has("ids")
	if byID {
		var bad string
		if ids, bad = briefIDs(r, wantBrief, query); bad != "" {
			webserver.Fail(w, http.StatusBadRequest, bad)
			return
		}
	}
	tag := a.titlesTag(r)
	webserver.CacheHeaders(w, "", false)
	if tag != "" && webserver.Unchanged(w, r, tag) {
		return
	}
	if kind != "" {
		if p, ok := parts.ForTitleKind(kind); ok && !a.partIsOn(p) && !a.s.Parts.SafeMode {
			webserver.CacheHeaders(w, "", false)
			webserver.WriteKeyedJSON(w, r, tag, map[string]any{"titles": []TitleView{}})
			return
		}
	}
	var ts []mediafiles.Title
	var err error
	if byID {
		ts, err = mediafiles.TitlesWithIDs(r.Context(), a.s.Store, ids, kind)
	} else {
		ts, err = mediafiles.SearchTitlesOfKind(r.Context(), a.s.Store, query, kind)
	}
	if errors.Is(err, mediafiles.ErrTitleSearchQuery) {
		webserver.Fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		webserver.Internal(w, "api", err)
		return
	}
	if wantBrief {
		a.listTitlesBrief(w, r, tag, ts, byID)
		return
	}
	if len(ts) == 0 {
		webserver.CacheHeaders(w, "", false)
		webserver.WriteKeyedJSON(w, r, tag, map[string]any{"titles": []TitleView{}})
		return
	}
	// A narrow search reads facts for its matches only; a wide one (over
	// 1000 titles) reads every Title of the asked kind, which is faster at
	// that size.
	selection := mediafiles.SelectTitleKind(kind)
	if (strings.TrimSpace(query) != "" || kind != "") && len(ts) <= 1000 {
		selection = mediafiles.SelectTitleIDs(ts)
	}
	wantGrid := r.URL.Query().Has("grid")
	out, grid, err := a.buildTitleRows(r, ts, selection, kind, wantGrid)
	if err != nil {
		if r.Context().Err() == nil {
			webserver.Internal(w, "api", err)
		}
		return
	}
	webserver.CacheHeaders(w, "", false)
	if wantGrid {
		webserver.WriteKeyedJSON(w, r, tag, map[string]any{"titles": grid})
		return
	}
	webserver.WriteKeyedJSON(w, r, tag, map[string]any{"titles": out})
}

func (a *handlers) buildTitleRows(r *http.Request, ts []mediafiles.Title, selection mediafiles.TitleSelection, kind string, wantGrid bool) ([]TitleView, []gridTitle, error) {
	out := []TitleView{}
	grid := []gridTitle{}
	who, signed := webserver.From(r.Context())
	manage := !signed || who.Has(webserver.PermManageLibrary)
	ctx, err := discover.WithTitleFacts(discover.WithLookupMemo(r.Context()), a.s.Store.Reader(r.Context()), selection)
	if err == nil {
		if wantGrid {
			ctx, err = a.tv().WithTitleBatchGrid(ctx, selection)
		} else {
			ctx, err = a.tv().WithTitleBatch(ctx, selection)
		}
	}
	if err == nil {
		ctx, err = discover.WithShowBatch(ctx, a.s.Store.Reader(ctx), ts)
	}
	if err == nil && wantGrid && (kind == "" || kind == "show") {
		err = discover.WithShowResolutions(ctx, a.s.Store.Reader(r.Context()), selection)
	}
	if err != nil {
		return nil, nil, err
	}
	fillText := discover.TitleTextFiller(r, a.s.Metadata, ts)
	for _, t := range ts {
		if r.Context().Err() != nil {
			return nil, nil, r.Context().Err()
		}
		if p, ok := parts.ForTitleKind(t.Kind); ok && !a.partIsOn(p) && !a.s.Parts.SafeMode {
			continue // its part is off: hidden, not removed (safe mode lists every title)
		}
		if !a.titleAllowed(r, t) {
			continue // above a Kid's age-rating limit
		}
		v, err := a.titleView(ctx, t)
		if err != nil {
			return nil, nil, err
		}
		fillText(&v, t.TrustedTMDB())
		if v.Artist != nil {
			v.Artist.Bio = mediafiles.KeptArtistBio(r.Context(), v.Artist.MBID, t.Name, a.mh().SideKept)
		}
		if !manage {
			v.Copy = nil
		}
		if wantGrid {
			g := gridOf(v)
			g.Resolutions = discover.ShowResolutions(ctx, t.ID)
			g.ExtraCopies = discover.ExtraCopies(ctx, t.ID)
			g.FileVersions = discover.ShowVersionsWithFiles(ctx, t.ID)
			grid = append(grid, g)
			continue
		}
		out = append(out, v)
	}
	return out, grid, r.Context().Err()
}

func (a *handlers) titleID(w http.ResponseWriter, r *http.Request) (mediafiles.Title, bool) {
	return a.tv().TitleID(w, r)
}

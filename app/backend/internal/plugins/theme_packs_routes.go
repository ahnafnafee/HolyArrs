package plugins

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"path"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// ThemeImportPath takes a theme file or bundle brought by hand; it sets its
// own body limit, above the app's usual one.
const ThemeImportPath = "/api/v1/theme-packs/import"

// ThemePackHandlers serves /api/v1/theme-packs and the packs' public files.
type ThemePackHandlers struct {
	Packs *ThemePacks
}

// Routes registers the theme pack routes.
func (h *ThemePackHandlers) Routes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/theme-packs", h.list)
	m.HandleFunc("POST /api/v1/theme-packs/import", h.importPack)
	m.HandleFunc("POST /api/v1/theme-packs/{id}", h.install)
	m.HandleFunc("DELETE /api/v1/theme-packs/{id}", h.remove)
	// A look at a listed pack before it is installed: checked like Install, kept in memory.
	m.HandleFunc("GET /api/v1/theme-packs/{id}/preview", h.preview)
	// Public: the sign-in page can wear an installed theme too.
	m.HandleFunc("GET /api/v1/public/theme-assets/{id}/{version}/{file...}", h.asset)
}

func (h *ThemePackHandlers) ready(w http.ResponseWriter) bool {
	if h.Packs == nil {
		webserver.Fail(w, http.StatusServiceUnavailable, "theme packs are not set up in this build")
		return false
	}
	return true
}

func (h *ThemePackHandlers) list(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	webserver.WriteJSON(w, http.StatusOK, h.Packs.List(ctx))
}

func (h *ThemePackHandlers) install(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w) {
		return
	}
	// The download goes on when the page is closed; the page asks again.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 2*time.Minute)
	defer cancel()
	if err := h.Packs.Install(ctx, r.PathValue("id")); err != nil {
		failThemePack(w, err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, h.Packs.List(r.Context()))
}

func (h *ThemePackHandlers) preview(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
	defer cancel()
	p, err := h.Packs.Preview(ctx, r.PathValue("id"))
	if err != nil {
		failThemePack(w, err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, p)
}

func (h *ThemePackHandlers) remove(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w) {
		return
	}
	if err := h.Packs.Remove(r.PathValue("id")); err != nil {
		failThemePack(w, err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, h.Packs.List(r.Context()))
}

// importPack takes a .theme or an offline bundle as the multipart field
// "file". ?unsigned=1 is the admin's OK for a pack the signed list does
// not name.
func (h *ThemePackHandlers) importPack(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxThemeBundle+64<<10)
	f, _, err := r.FormFile("file")
	if err != nil {
		webserver.Fail(w, http.StatusBadRequest, "send the theme file as the form field \"file\" (up to 5 MB)")
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxThemeBundle+1))
	if err != nil || len(data) > maxThemeBundle {
		webserver.Fail(w, http.StatusRequestEntityTooLarge, "a theme file can be up to 5 MB")
		return
	}
	ids, err := h.Packs.Import(r.Context(), data, r.URL.Query().Get("unsigned") == "1")
	if err != nil {
		failThemePack(w, err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"installed": ids, "packs": h.Packs.List(r.Context()).Packs})
}

func (h *ThemePackHandlers) asset(w http.ResponseWriter, r *http.Request) {
	if h.Packs == nil {
		http.NotFound(w, r)
		return
	}
	rel := r.PathValue("file")
	f, err := h.Packs.Asset(r.PathValue("id"), r.PathValue("version"), rel)
	if err != nil {
		// A pack being looked at before install is served from memory.
		b, ok := h.Packs.previewAsset(r.PathValue("id"), r.PathValue("version"), rel)
		if !ok || !themeAssetRe.MatchString(rel) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", assetType(rel))
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(b))
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", assetType(rel))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// The version is in the address, so the file never changes there.
	cache := "public, max-age=31536000, immutable"
	if r.PathValue("version") == currentThemeVersion {
		cache = "no-cache"
	}
	w.Header().Set("Cache-Control", cache)
	http.ServeContent(w, r, "", fi.ModTime(), f)
}

func assetType(rel string) string {
	if path.Ext(rel) == ".mp4" {
		return "video/mp4"
	}
	return "image/webp"
}

func failThemePack(w http.ResponseWriter, err error) {
	switch {
	case offlineFetch(err):
		webserver.Fail(w, http.StatusConflict, offlineMessage)
	case errors.Is(err, ErrNotListed):
		webserver.Fail(w, http.StatusNotFound, "this theme is not on the theme list")
	case errors.Is(err, ErrNotInstalled):
		webserver.Fail(w, http.StatusNotFound, "this theme is not installed")
	case errors.Is(err, ErrThemeUnsigned):
		webserver.Fail(w, http.StatusConflict, "this theme file is not signed by HolyArrs; an admin can still add it after confirming")
	case errors.Is(err, ErrNeedsNewerApp):
		webserver.Fail(w, http.StatusConflict, "this theme needs a newer HolyArrs")
	case errors.Is(err, ErrNoKey), errors.Is(err, ErrThemeNoList):
		webserver.Fail(w, http.StatusConflict, "themes can't be installed: this build has no theme list set up")
	case errors.Is(err, ErrFetch):
		webserver.Fail(w, http.StatusBadGateway, "the theme couldn't be downloaded; check this server's internet connection")
	default:
		webserver.Fail(w, http.StatusUnprocessableEntity, "the theme failed its safety check, so it wasn't installed: "+shortReason(err))
	}
}

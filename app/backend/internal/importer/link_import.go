package importer

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

const maxLinkBytes = 16 << 30

var (
	megaLink     = regexp.MustCompile(`^https://mega\.nz/file/[A-Za-z0-9_-]{8}#[A-Za-z0-9_-]{43}$`)
	linkDownload = make(chan struct{}, 1)
	linkClient   = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
)

func (h *Handlers) linkImportURL() string {
	if !filepath.IsAbs(h.SavePath) || wholeDisk(h.SavePath) {
		return ""
	}
	return strings.TrimSpace(os.Getenv("HOLYARRS_MEGA_IMPORT_URL"))
}

func (h *Handlers) scanLink(w http.ResponseWriter, r *http.Request, link string) {
	if !webserver.RequireStrong(w, r) {
		return
	}
	endpoint := h.linkImportURL()
	if endpoint == "" {
		webserver.Fail(w, http.StatusServiceUnavailable, "Import from a link is off")
		return
	}
	link = strings.TrimSpace(link)
	if !megaLink.MatchString(link) {
		webserver.Fail(w, http.StatusBadRequest, "Paste a MEGA file link with its key")
		return
	}
	select {
	case linkDownload <- struct{}{}:
		defer func() { <-linkDownload }()
	default:
		webserver.Fail(w, http.StatusConflict, "Another link download is in progress")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewBufferString(link))
	if err != nil {
		webserver.Fail(w, http.StatusBadGateway, "The link downloader is unavailable")
		return
	}
	req.Header.Set("Content-Type", "text/plain")
	res, err := linkClient.Do(req)
	if err != nil {
		webserver.Fail(w, http.StatusBadGateway, "The link downloader is unavailable")
		return
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		msg := "MEGA could not download this file. Check the link and try again."
		switch res.StatusCode {
		case http.StatusRequestEntityTooLarge:
			msg = "This file is over the 16 GiB link download limit"
		case http.StatusUnsupportedMediaType:
			msg = "This MEGA link does not point to a supported video file"
		case http.StatusTooManyRequests:
			msg = "MEGA's transfer limit was reached. Try again later."
		}
		webserver.Fail(w, http.StatusBadGateway, msg)
		return
	}
	size, sizeErr := strconv.ParseInt(res.Header.Get("X-Media-Size"), 10, 64)
	name, err := url.PathUnescape(res.Header.Get("X-Media-Filename"))
	if err != nil || name == "" || strings.ContainsAny(name, "/\\\x00") || filepath.Base(name) != name ||
		!videoExt[strings.ToLower(filepath.Ext(name))] || sizeErr != nil || size <= 0 || size > maxLinkBytes {
		webserver.Fail(w, http.StatusBadGateway, "The link did not return a supported video file")
		return
	}
	dir, err := os.MkdirTemp(h.SavePath, "link-import-")
	if err != nil {
		webserver.Fail(w, http.StatusInternalServerError, "Could not open the download folder")
		return
	}

	tmp := filepath.Join(dir, "download.part")
	path := filepath.Join(dir, name)
	keep := false
	defer func() {
		if !keep {
			_ = os.Remove(tmp)
			_ = os.Remove(path)
			_ = os.Remove(dir)
		}
	}()
	file, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		webserver.Fail(w, http.StatusInternalServerError, "Could not open the download file")
		return
	}
	n, copyErr := io.Copy(file, io.LimitReader(res.Body, size+1))
	closeErr := file.Close()
	if copyErr != nil || closeErr != nil || n != size || ctx.Err() != nil {
		webserver.Fail(w, http.StatusBadGateway, "The file download did not finish")
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		webserver.Fail(w, http.StatusInternalServerError, "Could not save the downloaded file")
		return
	}
	out, err := h.byHandImporter().ScanByHand(ctx, path)
	if err != nil || len(out.Files) != 1 {
		webserver.Fail(w, http.StatusUnprocessableEntity, "The downloaded file could not be scanned")
		return
	}
	keep = true
	webserver.WriteJSON(w, http.StatusOK, out)
}

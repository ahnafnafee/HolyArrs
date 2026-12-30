package downloads

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// ErrNoDownloaderFor: no Downloader takes the Release's kind of download.
var ErrNoDownloaderFor = errors.New("no Downloader takes this kind of download")

// SendOutside hands a Release to a Downloader as an outside download, tied
// to no Library title: it is added with no category, so HolyArrs never
// imports or changes it. downloaderID 0 picks the first working Downloader
// for the protocol. link is the full link, key included; src is the Source
// it came from, whose network rule applies.
func (m *Manager) SendOutside(ctx context.Context, downloaderID int64, protocol, name, link, infoHash string, src domain.Source) (domain.Downloader, error) {
	var d domain.Downloader
	if downloaderID > 0 {
		if err := database.Get(ctx, m.Store.Read(), "downloaders", downloaderID, &d); err != nil || d.Removed {
			return d, ErrNoDownloader
		}
		if d.Protocol != protocol {
			return d, fmt.Errorf("%s does not take %s downloads", d.Name, protocol)
		}
	} else {
		ds, err := database.Select[domain.Downloader](ctx, m.Store.Read(), "downloaders",
			"protocol = ? AND removed = 0 AND writable = 1 AND state <> 'disabled' ORDER BY priority, id", protocol)
		if err != nil {
			return d, err
		}
		if len(ds) == 0 {
			return d, ErrNoDownloaderFor
		}
		d = ds[0]
	}
	if !d.Writable {
		return d, fmt.Errorf("%s is read-only in HolyArrs", d.Name)
	}
	link, err := grabLinkAllowed(d.Adapter, link, src.AllowLocal)
	if err != nil {
		return d, err
	}
	e, err := m.EngineFor(ctx, d)
	if err != nil {
		return d, fmt.Errorf("%s: %w", d.Name, err)
	}
	added, err := e.Add(ctx, AddRequest{URL: link, Name: name, InfoHash: infoHash, AllowLocal: src.AllowLocal, SourceURL: src.URL})
	if err != nil {
		return d, fmt.Errorf("%s: %w", d.Name, err)
	}
	// One left there earlier shows on Downloads again.
	if err := m.ShowItems(ctx, d.ID, []string{added}); err != nil {
		log.Printf("downloads: showing a sent job again: %v", err)
	}
	return d, nil
}

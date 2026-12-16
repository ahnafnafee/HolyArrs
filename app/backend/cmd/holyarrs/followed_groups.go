package main

import (
	"context"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/downloads"
)

// sendOutside lets the sources module send a followed group's Release to a
// Downloader without importing the downloads module.
func sendOutside(dm *downloads.Manager) func(ctx context.Context, downloaderID int64, protocol, name, link, infoHash string, src domain.Source) (string, error) {
	return func(ctx context.Context, downloaderID int64, protocol, name, link, infoHash string, src domain.Source) (string, error) {
		d, err := dm.SendOutside(ctx, downloaderID, protocol, name, link, infoHash, src)
		return d.Name, err
	}
}

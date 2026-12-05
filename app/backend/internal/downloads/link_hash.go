package downloads

import (
	"context"
	"errors"
	"strings"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

// LinkHash reads a torrent link of a Source the way a send does (same network rules, and the Source's own local address allowed when the Source may use the local network) and says the torrent's info hash and whether the torrent is private. A link that redirects to a magnet gives the magnet's hash. It is here, not in sources, because sources cannot import this package; the Searcher gets it as its LinkHash.
func LinkHash(ctx context.Context, link string, src domain.Source) (hash string, private bool, err error) {
	file, magnet, err := fetchGrabLinkHeader(ctx, link, torrentFetchMax, nil, sourceLocalHost(src.URL, src.AllowLocal), nil)
	if err != nil {
		return "", false, err
	}
	if magnet != "" {
		clean, _, err := safeMagnet(magnet, src.AllowLocal)
		if err != nil {
			return "", false, err
		}
		if h := sources.MagnetHash(clean); h != "" {
			return h, false, nil
		}
		return "", false, errors.New("the magnet has no info hash")
	}
	h, err := torrentFileHash(file)
	if err != nil {
		return "", false, err
	}
	return strings.ToLower(h), torrentPrivate(file), nil
}

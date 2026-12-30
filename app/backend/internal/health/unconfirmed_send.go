package health

import (
	"context"
	"strconv"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/downloads"
)

// unconfirmedAfter is how long a send may stay unknown before it gets a line.
const unconfirmedAfter = 15 * time.Minute

// unconfirmedSends warns about each Downloader with sends whose outcome is
// still unknown: only a person can end one, and its titles are not searched
// meanwhile. The line stays while the Downloader is down or paused, since a
// pending send blocks even fixing its password, and a dropped row would alert
// again after every outage. It gives a count, never a Release name: a manager
// can have a Library part hidden.
func (e *Engine) unconfirmedSends(ctx context.Context) ([]Result, error) {
	ds, err := database.Select[domain.Downloader](ctx, e.Store.Read(), "downloaders", "removed = 0 ORDER BY id")
	if err != nil {
		return nil, err
	}
	sends, err := downloads.UnconfirmedSends(ctx, e.Store.Read(), e.now().Add(-unconfirmedAfter))
	if err != nil {
		return nil, err
	}
	var out []Result
	for _, d := range ds {
		n := sends[d.ID]
		if n == 0 {
			continue
		}
		what, rest := "1 download", "it in Settings > Downloaders. A download already there stays"
		if n > 1 {
			what, rest = strconv.Itoa(n)+" downloads", "it for each in Settings > Downloaders. Downloads already there stay"
		}
		msg := "HolyArrs can't tell whether " + d.Name + " got " + what + ". Look in " + d.Name + ", then press Give up on " + rest
		out = append(out, Result{Key: "unconfirmed_send:" + strconv.FormatInt(d.ID, 10), Kind: "unconfirmed_send", Subject: d.Name, State: Warning, Message: msg})
	}
	return out, nil
}

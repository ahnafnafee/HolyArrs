package downloads

import (
	"context"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// cantCheckShared is why files stay when the client's list could not be read.
const cantCheckShared = "HolyArrs could not check whether another torrent uses them"

// sharedKeep says, for each id about to be removed with its files, why its
// files must stay: another torrent in the same Downloader, not removed in
// the same request, has data at, in or around the same place (a cross-seed).
// Ids missing from the answer may lose their files.
func (m *Manager) sharedKeep(ctx context.Context, e Engine, dr domain.Downloader, ids []string) map[string]string {
	out := map[string]string{}
	if dr.Protocol == "usenet" || len(ids) == 0 {
		return out
	}
	jobs, err := m.clientJobs(ctx, e, dr)
	if err != nil {
		for _, id := range ids {
			out[id] = cantCheckShared
		}
		return out
	}
	asked := map[string]bool{}
	for _, id := range ids {
		asked[strings.ToLower(id)] = true
	}
	inRequest := func(j Job) bool { return asked[strings.ToLower(j.ID)] || j.AltID != "" && asked[strings.ToLower(j.AltID)] }
	for _, id := range ids {
		for _, j := range jobs {
			if sameJob(j, id) {
				if why := sharedWhy(dr, jobs, j, inRequest); why != "" {
					out[id] = why
				}
				break
			}
		}
	}
	return out
}

// clientJobs is every torrent the Downloader holds: the sync reader's copy
// when it is fresh and whole, else a fresh list.
func (m *Manager) clientJobs(ctx context.Context, e Engine, dr domain.Downloader) ([]Job, error) {
	if m.Sync != nil {
		if v := m.Sync.View(dr.ID); v.Fresh && v.Complete && v.Scope == "" && len(v.Items) > 0 {
			jobs := make([]Job, 0, len(v.Items))
			for _, j := range v.Items {
				jobs = append(jobs, j)
			}
			return jobs, nil
		}
	}
	return listEverything(ctx, e, dr)
}

// sameJob says j is the torrent known by id, by either of its hashes.
func sameJob(j Job, id string) bool {
	return id != "" && (strings.EqualFold(j.ID, id) || strings.EqualFold(j.AltID, id))
}

// sharedWhy says why target's files must stay because another torrent,
// not skipped, uses them, or "".
func sharedWhy(dr domain.Downloader, jobs []Job, target Job, skip func(Job) bool) string {
	content := contentOf(target)
	if content == "" {
		return ""
	}
	local := mapLocal(content, dr.PathMap)
	for _, o := range jobs {
		if sameJob(o, target.ID) || sameJob(o, target.AltID) || skip(o) {
			continue
		}
		oc := contentOf(o)
		if oc == "" {
			continue
		}
		ol := mapLocal(oc, dr.PathMap)
		if domain.SameOrUnder(ol, local) || domain.SameOrUnder(local, ol) {
			return "another torrent in " + dr.Name + " uses " + content
		}
	}
	return ""
}

// sharedKeepByID is sharedKeep for a Downloader known by its id.
func (m *Manager) sharedKeepByID(ctx context.Context, e Engine, downloaderID int64, ids []string) map[string]string {
	var dr domain.Downloader
	if err := database.Get(ctx, m.Store.Read(), "downloaders", downloaderID, &dr); err != nil || e == nil {
		out := map[string]string{}
		for _, id := range ids {
			out[id] = cantCheckShared
		}
		return out
	}
	return m.sharedKeep(ctx, e, dr, ids)
}

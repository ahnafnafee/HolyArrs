package downloads

import (
	"context"
	"encoding/json"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// SettingEarlyEpisodes keeps a multi-episode torrent in qBittorrent fetching
// its episodes in order and imports each episode as soon as its own file is
// complete, without waiting for the whole torrent. Off unless "true".
const SettingEarlyEpisodes = importer.SettingPackEpisodes

const (
	// earlyEvery is how often one pack is looked at: one file list per pass.
	earlyEvery = 15 * time.Second
	// earlySettle is when an import is asked for once more after an episode
	// finished: the importer leaves a file alone for a minute after its last
	// write, and the first request may have met an import already running.
	earlySettle = 90 * time.Second

	// filePriorityNormal is the priority every file starts at.
	filePriorityNormal = 1
)

// earlyPriorities are the Downloader priorities of the next unfinished episode
// files, the next one first. Each is lower than the one before, so the next
// episode is fetched first; the one after it takes the speed the first cannot
// use.
var earlyPriorities = []int{7, 6}

// earlyMark is what the last pass over one pack did.
type earlyMark struct {
	at     time.Time // the last pass
	done   int       // how many episode files were complete then
	queued time.Time // when an import was last asked for
	again  bool      // an import is asked for once more at queued + earlySettle
	// raised is the priority this pass gave each file it put first in the
	// Downloader, by file index.
	raised map[int]int
}

var (
	// creditless is how anime batches name an opening or ending without
	// credits: "Show - NCOP 01", "Show - NCED 02b". A tag in brackets
	// ("Show - 05 [NCOP]") marks an episode instead.
	creditless = regexp.MustCompile(`(?i)\bNC(?:OP|ED)\d*[a-z]?(?:[^\]\w]|$)`)
	// bonusClip is a numbered clip that is not an episode: "OP 01", "ED2",
	// "PV 01", "CM 03", "Menu 01", "Preview 05", "Creditless Opening 01".
	// OP and ED count only in capitals, so a show called "Ed" keeps its
	// episodes. A dash before it is a release group's ("x264-cm8"), and
	// letters after the number are another word ("ED2K").
	bonusClip = regexp.MustCompile(`(?:^|[\s._\[(])(?:OP|ED|(?i:PV|CM|Menu|Preview|Trailer|Teaser|Creditless[\s._]+(?:Opening|Ending)))[\s._]?\d+[a-z]?(?:[\s._\-\])]|$)`)
	// bonusFolders hold bonus material in a pack.
	bonusFolders = []string{"extra", "extras", "bonus", "special features", "featurette", "featurettes", "behind the scenes", "deleted scenes", "interviews", "shorts", "trailers", "sps", "specials", "nc", "ncop", "nced", "menu", "menus", "ova", "ovas", "season 00", "season 0"}
)

// packExtra says a file of a pack is bonus material. Its number counts
// openings or clips, so it must not be taken for an episode's. With rooted,
// the outermost folder is the pack itself and can carry the title of a show
// named "Extras". sh is the file name read as a show's: a name with a season
// and episode ("S01E03 The Menu 2") is an episode whatever words follow.
func packExtra(name string, rooted bool, sh *releasename.ShowNumbers) bool {
	dir, file := path.Split(strings.ReplaceAll(name, `\`, "/"))
	folders := strings.Split(strings.ToLower(strings.TrimSuffix(dir, "/")), "/")
	if rooted && len(folders) > 0 {
		folders = folders[1:]
	}
	if slices.ContainsFunc(folders, func(d string) bool { return slices.Contains(bonusFolders, d) }) {
		return true
	}
	if sh != nil && len(sh.Seasons) == 1 && len(sh.Episodes) > 0 {
		return false
	}
	return creditless.MatchString(file) || bonusClip.MatchString(file)
}

// rootFolder says every file of a pack sits in one top folder, the pack's own.
func rootFolder(files []File) bool {
	top := ""
	for _, f := range files {
		first, _, ok := strings.Cut(strings.ReplaceAll(f.Name, `\`, "/"), "/")
		if !ok || top != "" && first != top {
			return false
		}
		top = first
	}
	return top != ""
}

// earlyPack reports a download that fetches several episodes in one torrent
// the Downloader runs by itself: not a season pack taken a few episodes at a
// time (that one has its own switch-on and import cycle), and only
// qBittorrent, which tells the progress and priority of each file.
func earlyPack(dr domain.Downloader, d domain.Download) bool {
	return dr.Adapter == "qbittorrent" && dr.Protocol == "torrent" && d.PackFiles == nil && len(d.SlotIDs) > 1 && !domain.HasLinkPair(dr.PathMap)
}

// keepEarlyMarks forgets the marks of downloads that are no longer active.
func (m *Manager) keepEarlyMarks(dls []domain.Download) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.early) == 0 {
		return
	}
	if len(dls) == 0 {
		m.early = nil
		return
	}
	keep := make(map[int64]bool, len(dls))
	for _, d := range dls {
		keep[d.ID] = true
	}
	for id := range m.early {
		if !keep[id] {
			delete(m.early, id)
		}
	}
}

// packEarly runs for a multi-episode torrent that is still downloading. It
// puts the lowest unfinished episode files first in the Downloader, records
// each file's progress on the Download, and asks for an Import when another
// episode file has completed. The Import places only the episodes whose file
// is complete (see importer.earlyReady) and leaves the others downloading.
// A torrent kept in qBittorrent's folder for incomplete torrents is fetched
// in order too, but imported only when it finishes (see inTempFolder).
// It never fails the Download: any problem waits for the next pass.
func (m *Manager) packEarly(ctx context.Context, dr domain.Downloader, d *domain.Download, e Engine, st settings) {
	if !st.earlyEpisodes || !earlyPack(dr, *d) || (st.failDangerous && len(d.FilesSeen) == 0) {
		return
	}
	now := m.now()
	m.mu.Lock()
	if m.early == nil {
		m.early = map[int64]earlyMark{}
	}
	mark := m.early[d.ID]
	first := mark.at.IsZero() // the first pass since HolyArrs started
	if !mark.at.IsZero() && now.Sub(mark.at) < earlyEvery {
		m.mu.Unlock()
		return
	}
	mark.at = now
	m.early[d.ID] = mark
	m.mu.Unlock()

	j, err := e.Get(ctx, d.ExternalID)
	if err != nil || len(j.Files) < 2 {
		return
	}
	type epFile struct{ i, season, ep int }
	var eps []epFile
	complete := 0
	seen := make([]domain.SeenFile, len(j.Files))
	rooted := rootFolder(j.Files)
	names := sync.OnceValue(func() []string { return m.packNames(ctx, *d) })
	for i, f := range j.Files {
		seen[i] = domain.SeenFile{Name: f.Name, Size: f.Size, Progress: f.Progress, Priority: f.Priority}
		if f.Priority == 0 || !importer.IsVideo(path.Ext(f.Name)) {
			continue
		}
		p := releasename.Parse(path.Base(f.Name), releasename.Hints{Show: true})
		sh := p.Show
		if importer.IsSample(f.Name, p) && importer.IsSample(f.Name, p, names()...) || packExtra(f.Name, rooted, sh) {
			continue
		}
		if f.Progress >= 1 {
			complete++
			continue
		}
		// A special (season 0, an OVA) is not the next episode either.
		if sh != nil && !sh.Special && len(sh.Episodes)+len(sh.Absolute) > 0 && len(sh.Seasons) <= 1 {
			ef := epFile{i: i, ep: append(sh.Episodes, sh.Absolute...)[0]}
			if len(sh.Seasons) == 1 {
				ef.season = sh.Seasons[0]
			}
			eps = append(eps, ef)
		}
	}
	slices.SortStableFunc(eps, func(a, b epFile) int {
		if a.season != b.season {
			return a.season - b.season
		}
		if a.ep != b.ep {
			return a.ep - b.ep
		}
		return a.i - b.i
	})
	if first && mark.raised == nil {
		idx := make([]int, len(eps))
		for k, f := range eps {
			idx[k] = f.i
		}
		mark.raised = adoptRaised(idx, j.Files)
	}
	byHand := false
	for _, f := range eps {
		// Every file starts at normal. A priority other than the one this pass
		// gave the file is a person's choice.
		expected, mine := mark.raised[f.i]
		if !mine {
			expected = filePriorityNormal
		}
		if j.Files[f.i].Priority != expected {
			byHand = true
		}
	}
	if !readOnlyFor(dr) && !byHand {
		want := map[int]int{}
		change := map[int][]int{} // the files to set, by their new priority
		for k, f := range eps {
			priority := filePriorityNormal
			if k < len(earlyPriorities) {
				priority = earlyPriorities[k]
				want[f.i] = priority
			}
			if j.Files[f.i].Priority != priority {
				change[priority] = append(change[priority], f.i)
			}
		}
		if len(change) > 0 {
			// What the Downloader holds after each call that went through, so
			// a call that fails halfway is not later taken for a person's.
			applied := maps.Clone(mark.raised)
			if applied == nil {
				applied = map[int]int{}
			}
			err := m.ControlEngine(ctx, dr, func(e Engine) error {
				return asInspector(e, func(t TorrentInspector) error {
					for _, priority := range append(slices.Clone(earlyPriorities), filePriorityNormal) {
						if err := t.SetFilePriority(ctx, d.ExternalID, change[priority], priority); err != nil {
							return err
						}
						// Normal is set last: once it goes through nothing is
						// left to fail, so only the raised ones need noting.
						for _, i := range change[priority] {
							applied[i] = priority
						}
					}
					return nil
				})
			})
			if err != nil {
				want = applied
			}
		}
		mark.raised = want
	}
	raised := mark.raised
	d.FilesSeen = seen
	if b, err := json.Marshal(seen); err == nil {
		if err := m.saveFilesSeen(ctx, d.ID, string(b)); err != nil {
			return
		}
	}
	m.mu.Lock()
	mark = m.early[d.ID]
	mark.raised = raised
	ask := complete > mark.done
	if ask {
		mark.again = true
	} else if mark.again && now.Sub(mark.queued) >= earlySettle {
		ask, mark.again = true, false
	}
	if ask {
		mark.queued = now
	}
	mark.done = complete
	m.early[d.ID] = mark
	m.mu.Unlock()
	if !ask || complete == 0 || inTempFolder(j) {
		return
	}
	switch {
	case m.QueueImport != nil:
		_ = m.QueueImport(ctx, d.ID)
	case m.OnFinished != nil:
		m.OnFinished(ctx, d.ID)
	}
}

// packNames are the names of a Download's show and of its episodes, which its
// files may carry.
func (m *Manager) packNames(ctx context.Context, d domain.Download) []string {
	if len(d.SlotIDs) == 0 {
		return nil
	}
	show := mediafiles.ShowOfSlot(ctx, m.Store.Read(), d.SlotIDs[0])
	names := show.Names()
	its, err := mediafiles.EpisodesOfTitle(ctx, m.Store.Read(), show.ID)
	if err != nil {
		return names
	}
	for _, it := range its {
		names = append(names, mediafiles.RefOf(it).Name)
	}
	return names
}

// inTempFolder says qBittorrent keeps the unfinished torrent in its folder for
// incomplete torrents, not in its save folder: its content path is neither the
// save folder nor a folder right in it. The files move to the save folder only
// when the whole torrent is done, so nothing is imported before then.
func inTempFolder(j Job) bool {
	if j.ContentPath == "" || j.SavePath == "" {
		return false
	}
	clean := func(p string) string { return path.Clean(strings.ReplaceAll(p, `\`, "/")) }
	c, s := clean(j.ContentPath), clean(j.SavePath)
	return c != s && path.Dir(c) != s
}

// episodesWaiting says a torrent whose episodes are imported one by one still
// has some to give: it is downloading, or an episode still waits for it.
func (m *Manager) episodesWaiting(ctx context.Context, d domain.Download) bool {
	if d.PackFiles != nil || len(d.SlotIDs) < 2 {
		return false
	}
	if isActive(d.State) {
		return true
	}
	if database.SettingOr(ctx, m.Store.Read(), "links", SettingEarlyEpisodes, "") != "true" {
		return false
	}
	wait, err := mediafiles.SlotsWaiting(ctx, m.Store.Read(), d.ID)
	return err != nil || wait
}

// adoptRaised takes the raised priorities found on the first pass after a
// restart or an update as this feature's own: at most as many files as it
// raises, each at a priority it uses (two at 7 is what 1.4.7 and earlier set).
// Anything else is left as a person's choice.
func adoptRaised(eps []int, files []File) map[int]int {
	raised := map[int]int{}
	for _, i := range eps {
		switch pr := files[i].Priority; {
		case pr == filePriorityNormal:
		case slices.Contains(earlyPriorities, pr):
			raised[i] = pr
		default:
			return nil
		}
	}
	if len(raised) == 0 || len(raised) > len(earlyPriorities) {
		return nil
	}
	return raised
}

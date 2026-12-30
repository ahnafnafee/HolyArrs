package shows

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/downloads"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// maxShowVideos is the most videos one show folder scan reads.
const maxShowVideos = 5000

var reShowTag = regexp.MustCompile(`(?i)[\[{(]?(tvdb|tmdb|tvmaze|imdb)(?:id)?[-_=: ]?(tt\d+|\d+)[\]})]?`)

// showFolderName reads "Name (Year)", a bare name or a release-style name
// from a show folder name.
func showFolderName(s string) (string, int) {
	name, year := showFolderNameRaw(s)
	return library.LeadingArticle(name), year
}

func showFolderNameRaw(s string) (string, int) {
	if library.ReFolderYear.MatchString(s) {
		return library.FolderName(s)
	}
	p := releasename.Parse(s, releasename.Hints{Show: true})
	if p.IsShow() && strings.TrimSpace(p.Title.Value) != "" {
		return trimShowTail(p.Title.Value), p.Year.Value
	}
	// No season, but release details (quality, source) were read: the
	// title before them is the show's name, as in Sonarr.
	if strings.TrimSpace(p.Title.Value) != "" && (p.Resolution.Value > 0 || p.Source.Value != "") {
		return trimShowTail(p.Title.Value), p.Year.Value
	}
	return strings.Trim(s, " -._"), 0
}

// reShowTail is a pack word left at the end of a show name read from a
// release-style folder ("Dragon Ball Super Complete Season 2").
var reShowTail = regexp.MustCompile(`(?i)\s+(complete(\s+(series|collection|box\s*set))?)$`)

// reShowCountry is a country code ending a show name ("The Office US").
var reShowCountry = regexp.MustCompile(`(?i)\s+(US|UK|AU|NZ|CA)$`)

// trimShowTail drops pack words from the end of a read show name.
func trimShowTail(n string) string {
	if t := strings.TrimSpace(reShowTail.ReplaceAllString(n, "")); t != "" {
		return t
	}
	return n
}

// showScore scores a show answer by its best-matching name, its other
// names (original, alternative, translated) included, as in Sonarr.
func showScore(name string, year int, sh metadata.Show) float64 {
	best := library.NameScore(name, year, sh.Name, sh.Year)
	for _, o := range sh.OtherNames {
		if v := library.NameScore(name, year, o, sh.Year); v > best {
			best = v
		}
	}
	return best
}

// showID is the id a show answer is looked up by: "<source>:<id>".
func showID(sh metadata.Show) string {
	if sh.IDs[sh.Source] != "" {
		return sh.Source + ":" + sh.IDs[sh.Source]
	}
	for _, k := range idOrder {
		if sh.IDs[k] != "" {
			return k + ":" + sh.IDs[k]
		}
	}
	return ""
}

// matchShowFolder looks a show folder up at the details source.
func matchShowFolder(ctx context.Context, p metadata.ShowProvider, folder string) (string, int, []library.AdoptMatch, error) {
	if m := reShowTag.FindStringSubmatch(folder); m != nil {
		kind := strings.ToLower(m[1])
		id := kind + ":" + strings.ToLower(m[2])
		if kind == "imdb" || kind == "tmdb" {
			id = library.TagID(m)
		}
		sh, err := metadata.Show{}, metadata.ErrShowNotFound
		if id != "" && !(kind != "imdb" && strings.HasPrefix(id, kind+":tt")) {
			sh, err = p.Show(ctx, id)
		}
		if err == nil && (kind == "tvdb" || kind == "tvmaze") && sh.Source == "tmdb" && copiedTMDB(sh.IDs) {
			// The TMDB show whose own id is the tag's number is another
			// show: the folder is matched by its name instead.
			err = metadata.ErrShowNotFound
		}
		if err == nil {
			return sh.Name, sh.Year, []library.AdoptMatch{{ID: showID(sh), TMDB: sh.IDs["tmdb"], Name: sh.Name, Year: sh.Year, Score: 1, Poster: sh.Poster, ByID: true}}, nil
		}
		if !errors.Is(err, metadata.ErrShowNotFound) {
			return "", 0, nil, err
		}
	}
	name, year := showFolderName(strings.TrimSpace(reShowTag.ReplaceAllString(folder, "")))
	// "The Office US": the search uses the name without the country code;
	// answers are scored by both, the plain name a little lower, so a show
	// also named "The Office (US)" ranks first.
	query := name
	if t := strings.TrimSpace(reShowCountry.ReplaceAllString(name, "")); t != "" && t != name {
		query = t
	}
	shs, err := p.SearchShows(ctx, query)
	if err != nil {
		return name, year, nil, err
	}
	var out []library.AdoptMatch
	for _, sh := range shs {
		id := showID(sh)
		if id == "" {
			continue
		}
		out = append(out, library.AdoptMatch{ID: id, TMDB: sh.IDs["tmdb"], Name: sh.Name, Year: sh.Year, Score: max(showScore(name, year, sh), math.Round(showScore(query, year, sh)*98)/100), Poster: sh.Poster})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	if len(out) > 4 {
		out = out[:4]
	}
	return name, year, out, nil
}

// mapEpisodeFiles matches each video of a show folder to its episodes by
// name (S01E02, multi-episode names, an air day or a running number),
// checked against the episode name the file name gives (adopt_identity.go).
// The folder is the show's, so the show name in a file name does not
// count, as in Sonarr. A file naming no episode, whose numbers and name
// disagree, or naming an episode a bigger file holds too, is listed with
// the reason and left alone.
func mapEpisodeFiles(vids []library.AdoptVideo, sh metadata.Show, order string) []library.AdoptEpisodeFile {
	x, ref := newEpisodeIndex(sh), nameRef(sh)
	by := folderNumbering(vids, ref, order, x.refs)
	out := make([]library.AdoptEpisodeFile, 0, len(vids))
	ms := make([]fileMatch, 0, len(vids))
	for _, v := range vids { // biggest first
		var m fileMatch
		p := mediafiles.ParseForShow(path.Base(v.Path), releasename.Hints{Size: v.Size}, ref, nil, order, x.refs, by)
		switch {
		case !p.IsShow():
			m.why = "the file name gives no episode numbers"
		case mediafiles.IsPack(p):
			m.why = "the file name names whole seasons, not episodes"
		default:
			m = x.matchFile(p, path.Base(v.Path), order)
		}
		out = append(out, library.AdoptEpisodeFile{Path: v.Path, Size: v.Size, Episodes: []string{}})
		ms = append(ms, m)
	}
	x.claim(out, ms)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// PlanShowAdoptFrom scans a show Library folder: each folder in it is
// matched to a show at the details source with a confidence score, and
// its videos to the episodes of the best match. Nothing is written.
func PlanShowAdoptFrom(ctx context.Context, db library.Reader, shows metadata.ShowSources, folderID int64, after string) (library.AdoptPlan, error) {
	var lf mediafiles.LibraryFolder
	if err := database.Get(ctx, db, "library_folders", folderID, &lf); err != nil {
		return library.AdoptPlan{}, library.ErrNoFolder
	}
	if lf.Kind != "show" {
		return library.AdoptPlan{}, library.ErrNotShowFolder
	}
	ns, err := mediafiles.ReadNaming(ctx, db)
	if err != nil {
		return library.AdoptPlan{}, err
	}
	defs, err := library.ReadShowDefaults(ctx, db)
	if err != nil {
		return library.AdoptPlan{}, err
	}
	p := library.AdoptPlan{Kind: "show", LibraryFolderID: lf.ID, Path: lf.Path, Folders: []library.AdoptCandidate{}, Counts: map[string]int{}, Limit: ns.AdoptScanLimit}
	if shows == nil {
		return p, library.ErrNoShowSources
	}
	src, err := shows.Get(defs.Source)
	if err != nil {
		return p, err
	}
	ents, err := os.ReadDir(lf.Path)
	if err != nil {
		return p, fmt.Errorf("the Library folder cannot be read: %w", err)
	}
	known := map[string]int64{}
	vs, err := database.Select[mediafiles.Version](ctx, db, "versions", "library_folder_id = ? AND title_id IN (SELECT id FROM titles WHERE state != 'removed')", lf.ID)
	if err != nil {
		return p, err
	}
	fold := library.FoldsCase(lf.Path)
	copies, err := mediafiles.CopyFileOwners(ctx, db, lf.ID, fold)
	if err != nil {
		return p, err
	}
	for _, v := range vs {
		known[library.FolderKey(v.FolderName, fold)] = v.TitleID
	}
	p.Warning = library.MountWarning(ctx, db, lf, ents)
	// Show folders may sit in letter, genre or language folders.
	all := library.ShowFolders(lf.Path, ents)
	todo := library.AfterIn(all, after)
	p.Offset, p.Total = len(all)-len(todo), len(all)
	total := min(len(todo), p.Limit)
	defer func() { library.ReportScan(ctx, len(p.Folders), total) }()
	for _, name := range todo {
		if len(p.Folders) >= p.Limit {
			p.More, p.Next = true, p.Folders[len(p.Folders)-1].Folder
			break
		}
		library.ReportScan(ctx, len(p.Folders), total)
		vids := library.ListVideosN(lf.Path, name, maxShowVideos)
		c := library.AdoptCandidate{Folder: name, Videos: vids, Others: []library.AdoptMatch{}}
		if id, ok := known[library.FolderKey(name, fold)]; ok {
			c.Status, c.Why, c.TitleID = "in_library", "this folder already belongs to a show in the Library", id
			p.Folders = append(p.Folders, c)
			p.Counts[c.Status]++
			continue
		}
		parsed, year, ms, err := matchShowFolder(ctx, src, path.Base(name))
		c.ParsedName, c.ParsedYear = parsed, year
		library.LibraryFirst(ms, func(m library.AdoptMatch) (int64, error) {
			source, id, _ := strings.Cut(m.ID, ":")
			return library.ShowByIDs(ctx, db, map[string]string{"tmdb": m.TMDB, source: id})
		})
		if err != nil {
			if ctx.Err() != nil {
				return p, ctx.Err()
			}
			c.Status, c.Why = "unmatched", "the show lookup failed ("+err.Error()+"); look it up by hand or scan again later"
			if library.MetadataDown(err) {
				c.Status, c.Why, p.Warning = library.NotLookedUp, library.MetadataNotAnswering, cmp.Or(p.Warning, library.MetadataNotAnsweringScan)
			}
			p.Folders = append(p.Folders, c)
			p.Counts[c.Status]++
			continue
		}
		if said := library.RecordedOwner(copies, fold, vids); said != 0 && (len(ms) == 0 || !ms[0].ByID) {
			library.AnotherVersion(ctx, db, &c, lf, said, "show")
			p.Folders = append(p.Folders, c)
			p.Counts[c.Status]++
			continue
		}
		if len(ms) > 0 && ms[0].Score >= library.MatchUnsure {
			c.Match = &ms[0]
			c.Others = append(c.Others, ms[1:]...)
		} else {
			c.Others = append(c.Others, ms...)
		}
		if c.Match == nil {
			c.Status, c.Why = "unmatched", "no show at the details source fits this folder name; pick one by hand"
			p.Folders = append(p.Folders, c)
			p.Counts[c.Status]++
			continue
		}
		sh, err := src.Show(ctx, c.Match.ID)
		if err != nil {
			if ctx.Err() != nil {
				return p, ctx.Err()
			}
			c.Status, c.Why = "unmatched", "the episode list could not be read ("+err.Error()+"); scan again later"
			if library.MetadataDown(err) {
				c.Status, c.Why, p.Warning = library.NotLookedUp, library.MetadataNotAnswering, cmp.Or(p.Warning, library.MetadataNotAnsweringScan)
			}
			p.Folders = append(p.Folders, c)
			p.Counts[c.Status]++
			continue
		}
		ids := sh.IDs
		if ids == nil {
			ids = map[string]string{}
		}
		inLib, err := library.ShowByIDs(ctx, db, ids)
		if err != nil {
			return p, err
		}
		never, err := library.ShowOnNeverAdd(ctx, db, ids)
		if err != nil {
			return p, err
		}
		// An episode with "sample" in its own name is known only now.
		if names := showFileNames(sh); strings.Contains(strings.ToLower(strings.Join(names, " ")), "sample") {
			vids = library.ListVideosN(lf.Path, name, maxShowVideos, names...)
			c.Videos = vids
		}
		c.Files = mapEpisodeFiles(vids, sh, defs.EpisodeOrder)
		for _, f := range c.Files {
			if len(f.Episodes) > 0 {
				c.Episodes += len(f.Episodes)
			} else {
				c.Unknown++
			}
			// A link is not an agreement: the plan says how many files the
			// episode name in their name confirms, and how many it contradicts.
			switch f.Check {
			case checkAgree:
				c.Agree++
			case checkByName, checkDisagree:
				c.Disagree++
			}
		}
		close := len(ms) > 1 && ms[1].Score > c.Match.Score-0.1
		label := c.Match.Name
		if c.Match.Year > 0 {
			label += fmt.Sprintf(" (%d)", c.Match.Year)
		}
		switch {
		case inLib != 0:
			library.AnotherVersion(ctx, db, &c, lf, inLib, "show")
		case never:
			c.Status, c.Why = "never_add", "this show is on the Never-add list"
		case len(vids) == 0:
			c.Status, c.Why = "no_video", "no video file in the folder; adopting adds the show with every episode missing"
		case close && c.Match.Score >= library.MatchSure:
			other := ms[1].Name
			if ms[1].Year > 0 {
				other += fmt.Sprintf(" (%d)", ms[1].Year)
			}
			c.Status, c.Why = "unsure", fmt.Sprintf("%s and %s both fit this folder name; check which one it is", label, other)
		case c.Match.Score < library.MatchSure || close:
			c.Status, c.Why = "unsure", fmt.Sprintf("best match %s at %.0f%%; check it", label, c.Match.Score*100)
		default:
			c.Status, c.Why = "matched", fmt.Sprintf("%s at %.0f%%: %d episodes in %d files, %d files with no episode", label, c.Match.Score*100,
				c.Episodes, len(c.Files)-c.Unknown, c.Unknown)
			if c.Agree+c.Disagree > 0 {
				c.Why += fmt.Sprintf("; episode names agree in %d files and disagree in %d", c.Agree, c.Disagree)
			}
		}
		p.Folders = append(p.Folders, c)
		p.Counts[c.Status]++
	}
	return p, nil
}

// ShowAdoption is a show folder found on disk that the person confirmed:
// the folder is kept as it is and its videos become adopted Files of the
// episodes their names give.
type ShowAdoption struct {
	FolderName string
	// SeasonsDiffer leaves every file for the person to place (leftover
	// reason seasons_differ): the old app numbers the seasons differently.
	SeasonsDiffer bool
	// inspected holds each mapped file's header facts, read by AddShow
	// before its write: reading hundreds of files inside the write held
	// it past its time cap on slow disks.
	inspected map[string]map[string]any
	// Filled in by AddShow: the files adopted and the ones left alone.
	Adopted  int
	Episodes int
	Unknown  []string
}

// adoptEpisodesTx records the mapped files of a show folder as adopted
// Files of the new show's main Version: each file fills the Slots of the
// episodes it holds (in the Library, or looking for a better copy when it
// is below good enough and kept up to date).
func adoptEpisodesTx(ctx context.Context, tx *sql.Tx, v mediafiles.Version, keep bool, files []library.AdoptEpisodeFile, a *ShowAdoption, now time.Time, by domain.Actor) error {
	var pr mediafiles.PickRules
	if err := database.Get(ctx, tx, "pick_rules", v.PickRulesID, &pr); err != nil {
		return err
	}
	var ti mediafiles.Title
	if err := database.Get(ctx, tx, "titles", v.TitleID, &ti); err != nil {
		return err
	}
	for _, af := range files {
		if len(af.Keys) == 0 {
			a.Unknown = append(a.Unknown, af.Path+": "+af.Why)
			if a.SeasonsDiffer {
				// Noted in this same write, so no scan links it first.
				release := strings.TrimSuffix(path.Base(af.Path), path.Ext(af.Path))
				reason := seasonsDiffer
				f := &mediafiles.File{SlotIDs: []int64{}, VersionID: v.ID, RelativePath: af.Path, Size: af.Size, AddedAt: now, Languages: []string{},
					MediaInfo: map[string]any{}, ReleaseName: &release, Origin: "found", PlacedBy: "none", Role: "main", State: "present", LeftoverReason: &reason}
				if _, err := database.Insert(tx, "files", f, by); err != nil {
					return err
				}
			}
			continue
		}
		var slotIDs []int64
		for _, k := range af.Keys {
			var sid int64
			err := tx.QueryRow(`SELECT s.id FROM slots s JOIN items i ON i.id = s.item_id WHERE i.title_id = ? AND s.version_id = ?
				AND json_extract(i.numbers, '$.season') = ? AND json_extract(i.numbers, '$.episode') = ?`, v.TitleID, v.ID, k[0], k[1]).Scan(&sid)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			slotIDs = append(slotIDs, sid)
		}
		if len(slotIDs) == 0 {
			a.Unknown = append(a.Unknown, af.Path+": its episodes are not in the show's episode list")
			continue
		}
		ext := path.Ext(af.Path)
		release := strings.TrimSuffix(path.Base(af.Path), ext)
		p := releasename.Parse(release, releasename.Hints{Size: af.Size, Show: true})
		info, ok := a.inspected[af.Path]
		if !ok {
			info = adoptFileInfo("", af, false, "") // what the name says, no file is read
		}
		judge := mediafiles.JudgeName(release, info)
		if judge != release {
			p = releasename.Parse(judge, releasename.Hints{Size: af.Size, Show: true})
			info["step"] = mediafiles.StepFor(p)
		}
		f := &mediafiles.File{SlotIDs: slotIDs, VersionID: v.ID, RelativePath: af.Path, Size: af.Size, AddedAt: now,
			Quality:   mediafiles.Quality{Resolution: p.Resolution.Value, Source: p.Source.Value, Codec: p.Codec.Value, HDR: p.HDR.Value},
			Languages: library.InspectedLanguages(info), MediaInfo: info, ReleaseName: &release, Origin: "adopted",
			PlacedBy: "none", Role: "main", State: "present"}
		if f.Languages == nil {
			f.Languages = []string{}
		}
		if g := p.Group.Value; g != "" {
			f.Group = &g
		}
		fileID, err := database.Insert(tx, "files", f, by)
		if err != nil {
			return err
		}
		ge := mediafiles.OwnedFileReachesGoodEnough(*f, release, v, ti, pr.Body)
		state, why := mediafiles.SlotInLibrary, "adopted from "+a.FolderName
		if !ge && keep {
			state, why = mediafiles.SlotBetterWanted, "adopted below good enough, so a better copy is sought"
		}
		for _, sid := range slotIDs {
			// The Slots were written moments ago in this same write, or found
			// empty in it, so they take the adopted state as a new movie's
			// Slot does.
			if _, err := tx.Exec(`UPDATE slots SET file_id = ?, good_enough = ?, state = ?, last_reason = ?, held_release_id = NULL WHERE id = ? AND state != 'removed'`,
				fileID, ge, string(state), why, sid); err != nil {
				return err
			}
		}
		a.Adopted++
		a.Episodes += len(slotIDs)
	}
	return nil
}

// adoptShowOne adds one show folder as a show with its folder and files as
// they are.
func (s *Service) adoptShowOne(ctx context.Context, lf mediafiles.LibraryFolder, c library.AdoptChoice, by domain.Actor) (library.AdoptResult, error) {
	r := library.AdoptResult{Folder: c.Folder}
	if !showFolderOK(c.Folder) {
		return r, errors.New("the folder must be a show folder in the Library folder, or in one folder there")
	}
	if fi, err := os.Lstat(filepath.Join(lf.Path, c.Folder)); err != nil || !fi.IsDir() {
		return r, errors.New("no such folder in the Library folder")
	}
	// A folder already in the Library (an import run again after a restart)
	// counts as brought in, so its title is followed too.
	if id, err := library.FolderTaken(ctx, s.Store.Read(), lf, c.Folder); err != nil || id != 0 {
		r.TitleID = id
		return r, err
	}
	keep, err := library.AdoptKeep(ctx, s.Store.Read(), "show", c)
	if err != nil {
		return r, err
	}
	a := &ShowAdoption{FolderName: c.Folder}
	seasons, keepHave := c.Seasons, c.Seasons == library.SeasonsHave
	if keepHave {
		seasons = library.SeasonsFuture
	}
	id, _, err := s.AddShow(ctx, c.ID, ShowAddOptions{MoreVersions: c.MoreVersions(), LibraryFolderID: lf.ID, WhyAdded: "import", Source: c.Source, Adopt: a, KeepUpToDate: keep, SeasonsDiffer: c.SeasonsDiffer,
		EpisodeOrder: c.EpisodeOrder, NewSeasons: c.NewSeasons, SeasonFolders: c.SeasonFolders, Seasons: seasons, KeepHave: keepHave}, by)
	if dup := (*ShowAlreadyAddedError)(nil); errors.As(err, &dup) {
		// In the Library from another Library folder: this one is another Version.
		r.TitleID = dup.TitleID
		return r, s.AdoptVersion(ctx, lf, dup.TitleID, c.Folder, c.FromMove, by)
	}
	if err != nil {
		return r, err
	}
	r.TitleID, r.Episodes, r.Unknown = id, a.Episodes, a.Unknown
	if len(a.Unknown) > 0 {
		s.noteLeftAlone(ctx, lf, id, by)
	}
	var name string
	_ = s.Store.Read().QueryRowContext(ctx, "SELECT name FROM titles WHERE id = ?", id).Scan(&name)
	summary := fmt.Sprintf("Adopted %s from %s: %d episodes in %d files", name, c.Folder, a.Episodes, a.Adopted)
	if len(a.Unknown) > 0 {
		summary += fmt.Sprintf(", %d files left alone", len(a.Unknown))
	}
	s.Emit(ctx, &domain.Event{Actor: by, Kind: domain.EventAdopted, TitleID: &id, Summary: summary,
		Data:     map[string]any{"library_folder_id": lf.ID, "folder": c.Folder, "id": c.ID, "files": a.Adopted, "episodes": a.Episodes, "left_alone": a.Unknown},
		GroupKey: library.GroupKey(id)})
	return r, nil
}

// noteLeftAlone records the files adopting left alone as found Files, so
// the show lists them as leftovers at once instead of after the next
// rescan. A failure only delays that to the rescan.
func (s *Service) noteLeftAlone(ctx context.Context, lf mediafiles.LibraryFolder, titleID int64, by domain.Actor) {
	vs, err := database.Select[mediafiles.Version](ctx, s.Store.Read(), "versions", "title_id = ? AND library_folder_id = ? ORDER BY id", titleID, lf.ID)
	if err != nil {
		return
	}
	for _, v := range vs {
		known := map[string]bool{}
		rows, err := s.Store.Read().QueryContext(ctx, "SELECT relative_path FROM files WHERE version_id = ?", v.ID)
		if err != nil {
			return
		}
		for rows.Next() {
			var rel string
			if rows.Scan(&rel) == nil {
				known[strings.ToLower(rel)] = true
			}
		}
		_ = rows.Close()
		_, _ = s.recordFoundEpisodes(ctx, lf, v, known, by)
	}
}

// storedShow is the show as the Library holds it, for the file matcher: its
// episodes, the item of each season and episode, and its episode order.
func storedShow(ctx context.Context, db library.Reader, t mediafiles.Title) (metadata.Show, map[[2]int]int64, string, error) {
	items, err := database.Select[mediafiles.Item](ctx, db, "items", "title_id = ? AND kind = 'episode' ORDER BY id", t.ID)
	if err != nil {
		return metadata.Show{}, nil, "", err
	}
	// The source says whether the stored running numbers are its own or
	// counted by place, which the matcher does not trust.
	sh := metadata.Show{Source: t.MetadataSource, Name: t.Name, OtherNames: append(slices.Clone(t.Aliases), t.SearchName()), Seasons: storedSeasons(ctx, db, t.ID)}
	if t.Year != nil {
		sh.Year = *t.Year
	}
	byKey := map[[2]int]int64{}
	for _, it := range items {
		if it.Numbers.Season == nil || it.Numbers.Episode == nil {
			continue
		}
		e := metadata.Episode{Season: *it.Numbers.Season, Number: *it.Numbers.Episode}
		if it.Name != nil {
			e.Name = *it.Name
		}
		if it.Numbers.Absolute != nil {
			e.Absolute = *it.Numbers.Absolute
		}
		if it.AirDay != nil {
			e.AirDay = *it.AirDay
		}
		if it.Numbers.AltSeason != nil && it.Numbers.AltEpisode != nil {
			e.AltSeason, e.AltEpisode = *it.Numbers.AltSeason, *it.Numbers.AltEpisode
		}
		sh.Episodes = append(sh.Episodes, e)
		byKey[[2]int{e.Season, e.Number}] = it.ID
	}
	order := mediafiles.OrderAired
	if t.EpisodeOrder != nil && *t.EpisodeOrder != "" {
		order = *t.EpisodeOrder
	}
	return sh, byKey, order, nil
}

var errNotLinked = errors.New("not linked")

// recordFoundEpisodes links unknown videos in a show's folder to the
// episodes their names give while those are all still empty, the way
// adopting does, and records the others as found Files: shown, never
// renamed, moved or deleted, and never filling a Slot.
func (s *Service) recordFoundEpisodes(ctx context.Context, lf mediafiles.LibraryFolder, v mediafiles.Version, known map[string]bool, by domain.Actor) (int, error) {
	db := s.Store.Read()
	var t mediafiles.Title
	if err := database.Get(ctx, db, "titles", v.TitleID, &t); err != nil {
		return 0, err
	}
	sh, byKey, order, err := storedShow(ctx, db, t)
	if err != nil {
		return 0, err
	}
	// Found notes of earlier rescans are looked at again, so one whose
	// episodes are still empty gets linked.
	// While a show's files wait to be placed because the old app numbers
	// its seasons differently, none is linked by the numbers in its name;
	// a file noted for that reason never is.
	notes, oldNumbers, otherwise := map[string]int64{}, map[int64]bool{}, map[int64]bool{}
	waiting := mediafiles.SeasonsDiffer(ctx, db, t.ID) == 1
	found, err := mediafiles.FoundNotes(ctx, db, v.ID)
	if err != nil {
		return 0, err
	}
	for _, f := range found {
		notes[strings.ToLower(f.Path)] = f.ID
		oldNumbers[f.ID] = f.Reason == seasonsDiffer
		// Its season is numbered another way: the numbers in its name
		// never link it.
		otherwise[f.ID] = f.Reason == mediafiles.ReasonNumberedOtherwise
	}
	var unknown []library.AdoptVideo
	for _, vid := range library.ListVideosN(lf.Path, v.FolderName, maxShowVideos, showFileNames(sh)...) {
		if !known[strings.ToLower(vid.Path)] || notes[strings.ToLower(vid.Path)] != 0 {
			unknown = append(unknown, vid)
		}
	}
	n := 0
	for _, af := range mapEpisodeFiles(unknown, sh, order) {
		note := notes[strings.ToLower(af.Path)]
		if otherwise[note] {
			continue
		}
		if note == 0 {
			var exists int
			_ = db.QueryRowContext(ctx, "SELECT count(*) FROM files WHERE version_id = ? AND relative_path = ?", v.ID, af.Path).Scan(&exists)
			if exists > 0 {
				continue
			}
		}
		slotIDs := []int64{}
		for _, k := range af.Keys {
			var sid int64
			if db.QueryRowContext(ctx, "SELECT id FROM slots WHERE version_id = ? AND item_id = ?", v.ID, byKey[k]).Scan(&sid) == nil {
				slotIDs = append(slotIDs, sid)
			}
		}
		differ := waiting || oldNumbers[note]
		if differ {
			slotIDs = []int64{}
		}
		if len(slotIDs) > 0 && len(slotIDs) == len(af.Keys) {
			linked := false
			a := &ShowAdoption{FolderName: v.FolderName, LibraryPath: lf.Path,
				inspected: map[string]map[string]any{af.Path: adoptFileInfo(lf.Path, af, true, mediafiles.OriginalLanguageOf(ctx, s.Store.Read(), v.ID))}}
			err := s.Store.Write(ctx, func(tx *sql.Tx) error {
				var stale []int64
				for _, sid := range slotIDs {
					var sl mediafiles.Slot
					if err := database.Get(ctx, tx, "slots", sid, &sl); err != nil {
						return err
					}
					switch sl.State {
					case mediafiles.SlotRemoved, mediafiles.SlotChosen, mediafiles.SlotDownloading, mediafiles.SlotImporting:
						return nil
					}
					if sl.FileID != nil {
						// A copy gone from disk does not hold the episode.
						freed, err := mediafiles.UnlinkMissingTx(ctx, tx, *sl.FileID, s.Clock(), by)
						if err != nil || !freed {
							return err
						}
					}
					// A download that is no longer running (another app took
					// its files) does not hold the episode back.
					if sl.ActiveDownloadID != nil {
						running, err := downloads.RunningTx(tx, *sl.ActiveDownloadID)
						if err != nil || running {
							return err
						}
						stale = append(stale, sid)
					}
				}
				for _, sid := range stale {
					if err := mediafiles.ClearSlotDownloadTx(tx, sid); err != nil {
						return err
					}
				}
				protected := false
				if note != 0 {
					var err error
					if protected, err = mediafiles.ProtectedAt(ctx, tx, v.ID, af.Path); err != nil {
						return err
					}
					if _, err := tx.Exec("DELETE FROM files WHERE id = ? AND origin = 'found'", note); err != nil {
						return err
					}
				}
				a.Adopted, a.Episodes, a.Unknown = 0, 0, nil
				if err := adoptEpisodesTx(ctx, tx, v, v.KeepUpToDate, []library.AdoptEpisodeFile{af}, a, s.Clock(), by); err != nil {
					return err
				}
				if a.Adopted == 0 {
					return errNotLinked // keeps the note
				}
				if protected {
					if err := mediafiles.ProtectAt(ctx, tx, v.ID, af.Path); err != nil {
						return err
					}
				}
				linked = true
				return nil
			})
			if err != nil && !errors.Is(err, errNotLinked) {
				return n, err
			}
			if linked {
				n++
				known[strings.ToLower(af.Path)] = true
				continue
			}
		}
		reason := leftoverReason(af, len(slotIDs))
		if differ {
			reason = seasonsDiffer
		}
		if note != 0 {
			if err := s.Store.Write(ctx, func(tx *sql.Tx) error { return mediafiles.SetLeftoverReason(ctx, tx, note, reason) }); err != nil {
				return n, err
			}
			continue
		}
		release := strings.TrimSuffix(path.Base(af.Path), path.Ext(af.Path))
		info, _ := library.InspectLibraryVideo(lf.Path, af.Path, nil, false, mediafiles.OriginalLanguageOf(ctx, s.Store.Read(), v.ID))
		if info == nil {
			info = map[string]any{}
		}
		f := &mediafiles.File{SlotIDs: slotIDs, VersionID: v.ID, RelativePath: af.Path, Size: af.Size, AddedAt: s.Clock(),
			Quality: mediafiles.OwnedQuality(release, info), Languages: []string{},
			MediaInfo: info, ReleaseName: &release, Origin: "found", PlacedBy: "none", Role: "main", State: "present", LeftoverReason: &reason}
		f.Languages = library.InspectedLanguages(info)
		if err := s.Store.Write(ctx, func(tx *sql.Tx) error { _, err := database.Insert(tx, "files", f, by); return err }); err != nil {
			return n, err
		}
		n++
		known[strings.ToLower(af.Path)] = true
	}
	return n, nil
}

// seasonsDiffer is the leftover reason of a file the old app numbered by
// other seasons than the show here.
const seasonsDiffer = "seasons_differ"

// leftoverReason is the short key the app translates for why a found file
// fills no episode; slots is how many of its episodes have a Slot.
func leftoverReason(af library.AdoptEpisodeFile, slots int) string {
	switch {
	case len(af.Keys) > 0 && slots == len(af.Keys):
		return "episode_has_file"
	case len(af.Keys) > 0:
		return "episode_not_listed"
	case strings.Contains(af.Why, whyOtherLayout) || strings.Contains(af.Why, whyNumbersAlone):
		// Other files of its season are numbered another way (outvoted, shaky).
		return mediafiles.ReasonNumberedOtherwise
	case strings.Contains(af.Why, "no episode numbers"):
		return "no_episode_numbers"
	case strings.Contains(af.Why, "whole seasons"):
		return "whole_season"
	case strings.Contains(af.Why, "bigger file"):
		return "bigger_file_same_episode"
	case af.Check == checkDisagree && !strings.Contains(af.Why, "claims"):
		// Its episode name is another episode's, or close to one.
		return "name_disagrees"
	}
	return "episode_not_listed"
}

// showFolderOK says folder is a show folder directly in the Library
// folder, or one level down in a letter or genre folder: plain names with
// forward slashes, nothing hidden and no way out.
func showFolderOK(folder string) bool {
	segs := strings.Split(folder, "/")
	if folder == "" || len(segs) > 2 || strings.Contains(folder, `\`) || !filepath.IsLocal(filepath.FromSlash(folder)) {
		return false
	}
	for _, seg := range segs {
		if seg == "" || seg == "." || seg == ".." || strings.HasPrefix(seg, ".") || seg != strings.TrimSpace(seg) {
			return false
		}
	}
	return true
}

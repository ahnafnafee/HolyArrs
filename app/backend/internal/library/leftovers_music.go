package library

import (
	"context"
	"database/sql"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// maxMusicLeftovers caps how many of an artist's unmatched files are read
// again for their tags when the list is asked for.
const maxMusicLeftovers = 2000

// MusicLeftover is where an unmatched music file came closest: the album and
// track it nearly fits (0 when none), or the other artist its tags name.
type MusicLeftover struct {
	AlbumID   int64  `json:"album_id,omitempty"`
	AlbumName string `json:"album_name,omitempty"`
	TrackID   int64  `json:"track_id,omitempty"`
	TrackName string `json:"track_name,omitempty"`
	Release   string `json:"release,omitempty"` // the MusicBrainz release id in its tags
	Owner     string `json:"owner,omitempty"`
	Pressing  string `json:"pressing,omitempty"` // the other Pressing of the album the file belongs to
}

// Reasons only worked out when the list is read: the file belongs to another
// Pressing of its album than the chosen one.
const (
	musicOtherPressing = "music_other_pressing" // its recording is on another Pressing, not the chosen one
	musicOtherEdition  = "music_other_edition"  // its track has a file; this copy is from another Pressing
)

// otherPressing names the not-chosen Pressing a file belongs to: by its
// release id, or for byRecording by its recording id. "" when none.
func otherPressing(ps []domain.AlbumPressing, f importer.FoundMusicFile, byRecording bool) string {
	for _, p := range ps {
		if p.Chosen {
			continue
		}
		if f.Tags.ReleaseID != "" && strings.EqualFold(f.Tags.ReleaseID, p.MBID) {
			return p.Name
		}
		if byRecording && f.Tags.RecordingID != "" {
			for _, tr := range p.Tracks {
				if strings.EqualFold(f.Tags.RecordingID, tr.RecordingID) {
					return p.Name
				}
			}
		}
	}
	return ""
}

// PressingHint says the unmatched files of an album fit another of its
// Pressings better than the chosen one. It is only offered: the person
// switches.
type PressingHint struct {
	AlbumID      int64  `json:"album_id"`
	AlbumName    string `json:"album_name"`
	PressingID   int64  `json:"pressing_id"`       // 0 when the Pressing is not read yet: see Release
	Release      string `json:"release,omitempty"` // the MusicBrainz release id the files are tagged with, for a Pressing not read yet
	PressingName string `json:"pressing_name"`
	TrackCount   int    `json:"track_count"`
	Fits         int    `json:"fits"`   // files that fit a track of that Pressing
	Chosen       int    `json:"chosen"` // files that fit a track of the chosen one
	Files        int    `json:"files"`  // unmatched files of the album
}

// LeftoverList is Leftovers with, for an artist, the Pressings its unmatched files fit better.
func (s *Service) LeftoverList(ctx context.Context, titleID int64) ([]LeftoverView, []PressingHint, error) {
	ls, err := s.Leftovers(ctx, titleID)
	if err != nil {
		return nil, nil, err
	}
	var t mediafiles.Title
	if err := database.Get(ctx, s.Store.Read(), "titles", titleID, &t); err != nil || t.Kind != "artist" {
		return ls, []PressingHint{}, err
	}
	hints, err := s.musicLeftovers(ctx, t, ls)
	return ls, hints, err
}

// musicLeftovers words an artist's leftovers: the reason (read again now, so
// it is current), the album and track each came closest to, and the
// Pressings that fit them better. One artist is read at a time.
func (s *Service) musicLeftovers(ctx context.Context, t mediafiles.Title, ls []LeftoverView) ([]PressingHint, error) {
	db := s.Store.Read()
	at := map[int64]int{}
	for i := range ls {
		at[ls[i].FileID] = i
		if ls[i].Reason == "episode_not_listed" {
			ls[i].Reason = "music_not_listed"
		}
	}
	ns, err := mediafiles.ReadNaming(ctx, db)
	if err != nil {
		return nil, err
	}
	vs, err := database.Select[mediafiles.Version](ctx, db, "versions", "title_id = ? ORDER BY id", t.ID)
	if err != nil {
		return nil, err
	}
	byAlbum := map[int64][]importer.FoundMusicFile{}
	songOf := map[int64]string{} // file id: the song its title tag or file name names
	read := 0
	var owners *importer.MusicOwners
	type pressingCheck struct {
		at int
		f  importer.FoundMusicFile
	}
	var checkPressing []pressingCheck
	for _, v := range vs {
		if read >= maxMusicLeftovers {
			break
		}
		found, err := database.Select[mediafiles.File](ctx, db, "files",
			"version_id = ? AND origin = 'found' AND state = 'present' AND role = 'main' AND slot_ids = '[]' ORDER BY size DESC LIMIT ?", v.ID, maxMusicLeftovers-read)
		if err != nil {
			return nil, err
		}
		if len(found) == 0 {
			continue
		}
		read += len(found)
		var lf mediafiles.LibraryFolder
		if err := database.Get(ctx, db, "library_folders", v.LibraryFolderID, &lf); err != nil {
			return nil, err
		}
		files, _, err := foundMusicFiles(ctx, db, lf, v, t, found)
		if err != nil {
			return nil, err
		}
		if err := importer.MatchFoundMusic(ctx, db, t, v.ID, ns.MusicReadTags, files); err != nil {
			return nil, err
		}
		for k, ff := range files {
			li, ok := at[found[k].ID]
			if !ok {
				continue
			}
			l := &ls[li]
			if ff.SlotID != 0 {
				ff.Reason = importer.FoundUnsure // it fits now; the next scan links it
			}
			if stored := l.Reason; strings.HasPrefix(stored, "music_") || stored == "" {
				l.Reason = ff.Reason
			}
			if l.Reason == importer.FoundOtherArtist || importer.NoAlbum(ff.Reason) && !ff.Tags.Empty() {
				if owners == nil {
					if owners, err = importer.NewMusicOwners(ctx, db); err != nil {
						return nil, err
					}
				}
				to, err := owners.Owner(ctx, t.ID, ff.Tags, ff.AlbumFolder, ff.AlbumYear)
				if err != nil {
					return nil, err
				}
				if to != 0 {
					var name string
					_ = db.QueryRowContext(ctx, "SELECT name FROM titles WHERE id = ?", to).Scan(&name)
					l.Reason, l.Music = importer.FoundOtherArtist, &MusicLeftover{Owner: name}
					continue
				}
				if l.Reason == importer.FoundOtherArtist {
					l.Reason = importer.FoundNoAlbum
				}
			}
			if ff.AlbumID != 0 {
				songOf[found[k].ID] = songTitle(ff)
				l.Music = &MusicLeftover{AlbumID: ff.AlbumID, TrackID: ff.ItemID, Release: strings.ToLower(ff.Tags.ReleaseID)}
				if l.Reason == importer.FoundNoRecording || l.Reason == importer.FoundHasFile {
					checkPressing = append(checkPressing, pressingCheck{li, ff})
				}
				if ff.Reason == importer.FoundNoTrack || ff.Reason == importer.FoundNoRecording || ff.Reason == importer.FoundUnsure || ff.Reason == importer.FoundHasFile {
					byAlbum[ff.AlbumID] = append(byAlbum[ff.AlbumID], ff)
				}
			}
		}
	}
	// Album names, and the Pressings that fit an album's unmatched files better.
	names := map[int64]string{}
	nameOf := func(id int64) string {
		if n, ok := names[id]; ok {
			return n
		}
		var n string
		_ = db.QueryRowContext(ctx, "SELECT name FROM parts WHERE id = ?", id).Scan(&n)
		names[id] = n
		return n
	}
	albumTracks := map[int64][]namedTrack{}
	for i := range ls {
		if m := ls[i].Music; m != nil && m.AlbumID != 0 {
			m.AlbumName = nameOf(m.AlbumID)
			if _, ok := albumTracks[m.AlbumID]; !ok {
				albumTracks[m.AlbumID] = trackNames(ctx, db, m.AlbumID)
			}
			ts := albumTracks[m.AlbumID]
			// A file of a left-out album gets no guess: it cannot be matched there.
			if m.TrackID == 0 && ls[i].Reason != importer.FoundAlbumOff {
				m.TrackID = closestTrack(ts, songOf[ls[i].FileID])
			}
			for _, x := range ts {
				if x.id == m.TrackID {
					m.TrackName = x.name
				}
			}
		}
	}
	pressings := map[int64][]domain.AlbumPressing{}
	pressingsOf := func(album int64) ([]domain.AlbumPressing, error) {
		if ps, ok := pressings[album]; ok {
			return ps, nil
		}
		ps, err := database.Select[domain.AlbumPressing](ctx, db, "pressings", "part_id = ? AND dropped_at IS NULL ORDER BY id", album)
		pressings[album] = ps
		return ps, err
	}
	for _, c := range checkPressing {
		ps, err := pressingsOf(c.f.AlbumID)
		if err != nil {
			return nil, err
		}
		l := &ls[c.at]
		byRecording := l.Reason == importer.FoundNoRecording
		if name := otherPressing(ps, c.f, byRecording); name != "" {
			l.Music.Pressing = name
			if byRecording {
				l.Reason = musicOtherPressing
			} else {
				l.Reason = musicOtherEdition
			}
		}
	}
	hints := []PressingHint{}
	for album, files := range byAlbum {
		ps, err := pressingsOf(album)
		if err != nil {
			return nil, err
		}
		h, ok := pressingHint(files, ps)
		if !ok {
			var part mediafiles.Part
			if err := database.Get(ctx, db, "parts", album, &part); err != nil {
				return nil, err
			}
			// An edition kept as its own album keeps its edition.
			if part.Edition() == "" {
				h, ok = taggedPressing(files, ps, part.SourceIDs["musicbrainz"])
			}
		}
		if ok {
			h.AlbumID, h.AlbumName = album, nameOf(album)
			if h.PressingName == "" {
				h.PressingName = h.AlbumName
			}
			hints = append(hints, h)
		}
	}
	sort.Slice(hints, func(i, j int) bool { return hints[i].AlbumName < hints[j].AlbumName })
	return hints, nil
}

var leadNumber = regexp.MustCompile(`^\s*(?:\d{1,3}[\s.\-_]+)+`)

// pressingHint scores each Pressing by how many files fit one of its tracks
// (by recording id, pressing id, title, or the file name when untagged). The
// best one is offered when it is not the chosen one, fits at least two
// files and half of them, and fits more than the chosen one.
func pressingHint(files []importer.FoundMusicFile, ps []domain.AlbumPressing) (PressingHint, bool) {
	if len(files) < 2 || len(ps) < 2 {
		return PressingHint{}, false
	}
	fits := func(p domain.AlbumPressing) int {
		n := 0
		for _, f := range files {
			if f.Tags.ReleaseID != "" {
				// The file names its pressing: it fits that one and no other.
				if strings.EqualFold(f.Tags.ReleaseID, p.MBID) {
					n++
				}
				continue
			}
			title := songTitle(f)
			for _, tr := range p.Tracks {
				if f.Tags.RecordingID != "" && strings.EqualFold(f.Tags.RecordingID, tr.RecordingID) || title != "" && importer.SameSong(title, tr.Name) {
					n++
					break
				}
			}
		}
		return n
	}
	chosen, bestFits := 0, 0
	var best *domain.AlbumPressing
	for i := range ps {
		n := fits(ps[i])
		if ps[i].Chosen {
			chosen = n
			continue
		}
		if n > bestFits {
			best, bestFits = &ps[i], n
		}
	}
	if best == nil || bestFits < 2 || bestFits*2 < len(files) || bestFits <= chosen {
		return PressingHint{}, false
	}
	name := best.Name
	if best.Disambiguation != "" {
		name += " (" + best.Disambiguation + ")"
	}
	return PressingHint{PressingID: best.ID, PressingName: name, TrackCount: best.TrackCount, Fits: bestFits, Chosen: chosen, Files: len(files)}, true
}

// songTitle is the song a file names: its title tag, else its file name
// without the leading track number.
func songTitle(f importer.FoundMusicFile) string {
	if f.Tags.Title != "" {
		return f.Tags.Title
	}
	base := path.Base(strings.ReplaceAll(f.Path, "\\", "/"))
	return leadNumber.ReplaceAllString(strings.TrimSuffix(base, path.Ext(base)), "")
}

type namedTrack struct {
	id   int64
	name string
}

// trackNames lists an album's tracks with their names.
func trackNames(ctx context.Context, db *sql.DB, album int64) []namedTrack {
	rows, err := db.QueryContext(ctx, "SELECT id, COALESCE(name, '') FROM items WHERE part_id = ? AND kind = 'track' AND dropped_at IS NULL ORDER BY id", album)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []namedTrack
	for rows.Next() {
		var t namedTrack
		if rows.Scan(&t.id, &t.name) == nil {
			out = append(out, t)
		}
	}
	return out
}

// closestTrack is the track whose name is the same song as title, for a
// file whose number or recording id pointed nowhere. 0 when none.
func closestTrack(ts []namedTrack, title string) int64 {
	if title == "" {
		return 0
	}
	for _, t := range ts {
		if importer.SameSong(title, t.name) {
			return t.id
		}
	}
	return 0
}

// taggedPressing offers the Pressing most of an album's unmatched files are
// tagged with (their MusicBrainz release id) when it is not read yet: big
// albums keep only some of their Pressings until one is asked for. A file
// tagged with another album's release group does not count, and the files
// must make up at least half of the chosen Pressing, so a few stray copies
// never offer to move a whole album.
func taggedPressing(files []importer.FoundMusicFile, ps []domain.AlbumPressing, releaseGroup string) (PressingHint, bool) {
	ids, albums := map[string]int{}, map[string]string{}
	for _, f := range files {
		id := strings.ToLower(f.Tags.ReleaseID)
		if id == "" || f.Tags.ReleaseGroupID != "" && releaseGroup != "" && !strings.EqualFold(f.Tags.ReleaseGroupID, releaseGroup) {
			continue
		}
		ids[id]++
		if albums[id] == "" {
			albums[id] = f.Tags.Album
		}
	}
	best, n := "", 0
	for id, c := range ids {
		if c > n || c == n && id < best {
			best, n = id, c
		}
	}
	chosen := 0
	for _, p := range ps {
		if p.Chosen {
			chosen = p.TrackCount
		}
	}
	if n < 2 || n*2 < len(files) || n*2 < chosen || pressingByID(ps, best) >= 0 {
		return PressingHint{}, false
	}
	return PressingHint{Release: best, PressingName: albums[best], Fits: n, Files: len(files)}, true
}

// UnmatchedArtist is one artist with found music files that fit no track.
type UnmatchedArtist struct {
	TitleID int64  `json:"title_id"`
	Name    string `json:"name"`
	Files   int    `json:"files"`
}

// UnmatchedMusic counts the found music files the last scans could not
// match, left alone ones aside: the total and the artists with the most.
func (s *Service) UnmatchedMusic(ctx context.Context) (int, []UnmatchedArtist, error) {
	rows, err := s.Store.Read().QueryContext(ctx, `SELECT t.id, t.name, count(*) FROM files f JOIN versions v ON v.id = f.version_id JOIN titles t ON t.id = v.title_id
		WHERE t.kind = 'artist' AND t.state != 'removed' AND f.origin = 'found' AND f.state = 'present' AND f.role = 'main' AND f.leftover_dismissed = 0
		AND substr(f.leftover_reason, 1, 6) = 'music_' AND NOT `+mediafiles.FillsListed("f")+` GROUP BY t.id ORDER BY count(*) DESC, t.name`)
	if err != nil {
		return 0, nil, err
	}
	defer rows.Close()
	total, out := 0, []UnmatchedArtist{}
	for rows.Next() {
		var a UnmatchedArtist
		if err := rows.Scan(&a.TitleID, &a.Name, &a.Files); err != nil {
			return 0, nil, err
		}
		total += a.Files
		if len(out) < 50 {
			out = append(out, a)
		}
	}
	return total, out, rows.Err()
}

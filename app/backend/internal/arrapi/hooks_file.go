package arrapi

import (
	"context"
	"database/sql"
	"encoding/hex"
	"path"
	"path/filepath"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/downloads"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
	"github.com/HolyArrs/holyarrs/app/backend/internal/subtitles"
)

// hookFile is a movie's or episode's file in an import event. As in the old
// apps, what is not known is left out rather than sent empty.
type hookFile struct {
	ID             int64          `json:"id"`
	RelativePath   string         `json:"relativePath"`
	Path           string         `json:"path"`
	Quality        string         `json:"quality"`
	QualityVersion int            `json:"qualityVersion"`
	ReleaseGroup   string         `json:"releaseGroup,omitempty"`
	SceneName      string         `json:"sceneName,omitempty"`
	IndexerFlags   string         `json:"indexerFlags,omitempty"` // Radarr's only, and text there
	Size           int64          `json:"size"`
	DateAdded      utc            `json:"dateAdded"`
	Languages      []language     `json:"languages"`
	MediaInfo      *hookMediaInfo `json:"mediaInfo,omitempty"`
	SourcePath     string         `json:"sourcePath,omitempty"`
	RecycleBinPath string         `json:"recycleBinPath,omitempty"` // our holding folder; replaced files only
}

// hookMediaInfo is smaller than the API's mediaInfo, and lists its languages.
type hookMediaInfo struct {
	AudioChannels         any      `json:"audioChannels"`
	AudioCodec            any      `json:"audioCodec"`
	AudioLanguages        []string `json:"audioLanguages"`
	Height                int64    `json:"height"`
	Width                 int64    `json:"width"`
	Subtitles             []string `json:"subtitles"`
	VideoCodec            any      `json:"videoCodec"`
	VideoDynamicRange     string   `json:"videoDynamicRange"`
	VideoDynamicRangeType string   `json:"videoDynamicRangeType"`
}

// hookFileOf describes a file of the Version in folder under root.
func hookFileOf(side string, f mediafiles.File, root, folder string) *hookFile {
	mf := mediaFileOf(side, f, root, folder)
	out := &hookFile{ID: f.ID, RelativePath: mf.RelativePath, Path: path.Join(root, f.RelativePath), Quality: mf.Quality["quality"].(wireQuality).Name,
		QualityVersion: 1, ReleaseGroup: mf.ReleaseGroup, SceneName: mf.SceneName, Size: f.Size, DateAdded: mf.DateAdded, Languages: mf.Languages}
	if side == "radarr" {
		out.IndexerFlags = "0"
	}
	if releasename.Parse(mf.SceneName, releasename.Hints{}).Fix > 0 {
		out.QualityVersion = 2 // a proper or repack
	}
	// Only a file that could be read has media details.
	if s, _ := f.MediaInfo["inspection_status"].(string); s == "complete" || s == "partial" {
		mi := mf.MediaInfo
		out.MediaInfo = &hookMediaInfo{AudioChannels: mi["audioChannels"], AudioCodec: mi["audioCodec"], VideoCodec: mi["videoCodec"],
			AudioLanguages: languageCodes(f.MediaInfo["audio_languages"]), Subtitles: languageCodes(f.MediaInfo["subtitle_languages"]),
			Width: int64Of(f.MediaInfo["width"]), Height: int64Of(f.MediaInfo["height"]),
		}
		if out.MediaInfo.VideoDynamicRangeType = hookHDR(f); out.MediaInfo.VideoDynamicRangeType != "" {
			out.MediaInfo.VideoDynamicRange = "HDR"
		}
	}
	return out
}

// hookHDR is a file's HDR kinds in the old apps' words ("DV HDR10"), empty for
// SDR. The file's own say goes before its name's, but only the name can tell
// HDR10+, which the file reader sees as HDR10.
func hookHDR(f mediafiles.File) string {
	said := strings.ToUpper(strings.Join(f.Quality.HDR, " "))
	plus := strings.Contains(said, "HDR10PLUS")
	if hdr, _ := f.MediaInfo["hdr"].(string); hdr != "" {
		said = strings.ReplaceAll(hdr, "+", " ")
		if plus {
			said = strings.Replace(said, "HDR10", "HDR10Plus", 1)
		}
	}
	return strings.Replace(said, "HDR10PLUS", "HDR10Plus", 1)
}

// languageCodes are a file's track languages as three letters ("eng"), the
// form the old apps send here. One without such a code stays as it is.
func languageCodes(v any) []string {
	out := []string{}
	l, _ := v.([]any)
	for _, x := range l {
		s, _ := x.(string)
		if s == "" {
			continue
		}
		if three := subtitles.ThreeLetter(s); three != "" {
			s = three
		}
		out = append(out, s)
	}
	return out
}

// replacedFileOf is a copy an import replaced: where it was, and where it
// waits now unless replaced copies are deleted at once. Nil when its record is
// gone, or when it stays in the Library for another episode it holds.
func replacedFileOf(ctx context.Context, db *sql.DB, side string, id int64, root, folder string) *hookFile {
	var f mediafiles.File
	if id <= 0 || database.Get(ctx, db, "files", id, &f) != nil || f.State == "present" {
		return nil
	}
	now := f.RelativePath
	was, held := importer.WasAt(now, f.ID)
	f.RelativePath = was
	out := hookFileOf(side, f, root, folder)
	if held && !importer.DeletesAtOnce(ctx, db) {
		out.RecycleBinPath = path.Join(root, now)
	}
	return out
}

// hookDownload is where an imported or sent file came from.
type hookDownload struct {
	client, clientType, id string
	release                map[string]any
}

// hookDownloadOf reads the Download behind an event; what is not known stays
// empty. The release is always an object, as in the old apps.
func hookDownloadOf(ctx context.Context, db *sql.DB, side string, downloadID int64) hookDownload {
	d := hookDownload{release: map[string]any{}}
	if side == "radarr" {
		d.release["size"], d.release["indexerFlags"] = 0, []string{}
	} else {
		d.release["releaseType"] = "unknown"
	}
	if downloadID <= 0 {
		return d
	}
	o, err := downloads.OriginOf(ctx, db, downloadID)
	if err != nil {
		return d
	}
	d.client, d.clientType, d.id = o.Client, clientTypeOf(o.Adapter), arrDownloadID(o.ExternalID)
	facts, _ := sources.ReleaseFactsOf(ctx, db, []int64{o.ReleaseID})
	r, ok := facts[o.ReleaseID]
	if !ok {
		return d
	}
	d.release["releaseTitle"], d.release["size"] = r.Name, r.Size
	if r.SourceName != "" {
		d.release["indexer"] = r.SourceName
	}
	if side == "sonarr" {
		d.release["releaseType"] = releaseTypeOf(r.Name)
	}
	return d
}

// clientTypeOf is the old apps' name for a Downloader's adapter; a plugin's
// adapter keeps its own.
func clientTypeOf(adapter string) string {
	if names, ok := clientKinds[adapter]; ok {
		return names[1]
	}
	return adapter
}

// arrDownloadID writes a torrent's hash in capitals, as the old apps do.
// Other ids, such as SABnzbd's, stay as they are.
func arrDownloadID(id string) string {
	if _, err := hex.DecodeString(id); err == nil && len(id) >= 40 {
		return strings.ToUpper(id)
	}
	return id
}

// releaseTypeOf says whether a show release is one episode, several or a
// season.
func releaseTypeOf(name string) string {
	s := releasename.Parse(name, releasename.Hints{}).Show
	if s == nil {
		return "unknown"
	}
	switch n := max(len(s.Episodes), len(s.Absolute)); {
	case n > 1:
		return "multiEpisode"
	case n == 1 || s.AirDate != "":
		return "singleEpisode"
	case len(s.Seasons) > 0:
		return "seasonPack"
	}
	return "unknown"
}

// sourcePathOf is where a file was before its import; an import from a
// download may name it inside the download's folder.
func sourcePathOf(from, file string) string {
	if file == "" || from == "" || filepath.IsAbs(file) || path.IsAbs(file) {
		return file
	}
	return path.Join(filepath.ToSlash(from), filepath.ToSlash(file))
}

// remoteMovieOf is the movie a release was matched to.
func remoteMovieOf(t mediafiles.Title) map[string]any {
	m := map[string]any{"tmdbId": sourceID(t.SourceIDs, "tmdb"), "title": t.Name, "year": derefInt(t.Year)}
	if id := t.SourceIDs["imdb"]; id != "" {
		m["imdbId"] = id
	}
	return m
}

// noFormats is an event's format part, sent empty: Quality Rules have no
// score the old apps would know.
func noFormats() map[string]any {
	return map[string]any{"customFormats": []any{}, "customFormatScore": 0}
}

func downloadIDOf(e domain.Event) int64 {
	if e.DownloadID != nil {
		return *e.DownloadID
	}
	return 0
}

package importer

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// episodeName gives the name an episode file from a download is recorded
// and named by, and p (the file name's parse) with the quality the grabbed
// release adds. Fansub groups often name the file without its quality
// ("[EMBER] Show - 01.mkv") while the release they posted gives it
// ("[EMBER] Show S01E01 [1080p] [HEVC WEBRip]"), so reading the file name
// alone recorded such a file with no resolution and named it SD TV. What the
// file name says for sure still wins.
//
// A download of a one-episode release with a single video in it keeps the
// release name as the file's name, as Sonarr keeps the scene name: the
// Library judges and names a file by it later. A pack keeps each file's own
// name, because the pack's name does not say which episode a file holds.
func (t ShowTarget) episodeName(source string, p releasename.Result) (string, releasename.Result) {
	name := releaseStem(source)
	if t.ReleaseName == "" {
		return name, p
	}
	rel := releasename.Parse(t.ReleaseName, releasename.Hints{Show: true})
	p = withReleaseQuality(p, rel)
	if t.oneVideo && rel.IsShow() && !mediafiles.IsPack(rel) {
		name = t.ReleaseName
		p = withReleaseHDR(p, rel)
	}
	return name, p
}

// movieName is episodeName for a movie: the file's parse p takes the
// quality the grabbed release gives where the file name gives none
// ("abc123.mkv" grabbed as "Some.Movie.2024.1080p.WEB-DL.H264-GRP"), and a
// download with a single video in it keeps the release name as the file's
// name, as Radarr keeps the scene name. With more videos the file keeps its
// own name: the release's may name a collection.
func (t Target) movieName(source string, p releasename.Result) (string, releasename.Result) {
	name := releaseStem(source)
	if t.ReleaseName == "" {
		return name, p
	}
	rel := releasename.Parse(t.ReleaseName, releasename.Hints{})
	p = withReleaseQuality(p, rel)
	if t.oneVideo {
		name = t.ReleaseName
		p = withReleaseHDR(p, rel)
	}
	return name, p
}

// withReleaseHDR gives p the HDR kinds rel names, for a file kept under the
// release's name: Rename files reads the HDR kind from that name later, so
// the import reads it there too. A file named "DV" inside a "DV HDR10+"
// release carries both.
func withReleaseHDR(p, rel releasename.Result) releasename.Result {
	if len(rel.HDR.Value) > 0 {
		p.HDR = rel.HDR
	}
	return p
}

// withReleaseQuality fills the resolution, source, codec, HDR and group p
// lacks from rel, the grabbed release's parse.
func withReleaseQuality(p, rel releasename.Result) releasename.Result {
	fill(&p.Resolution, rel.Resolution, func(v int) bool { return v > 0 })
	fill(&p.Source, rel.Source, func(v string) bool { return v != "" })
	fill(&p.Codec, rel.Codec, func(v string) bool { return v != "" })
	fill(&p.HDR, rel.HDR, func(v []string) bool { return len(v) > 0 })
	fill(&p.Group, rel.Group, func(v string) bool { return v != "" })
	// A file named BluRay inside a remux release is the remux (mediafiles.RemuxName).
	if p.Source.Value == "bluray" && rel.Source.Value == "remux" && rel.Source.Conf == releasename.Sure &&
		(p.Resolution.Value == 0 || rel.Resolution.Value == 0 || p.Resolution.Value == rel.Resolution.Value) {
		p.Source = rel.Source
	}
	return p
}

// fill takes the release's value when the file name gives none, or only a
// guess where the release is sure ("[EMBER]" alone reads as a likely
// web_dl).
func fill[T any](f *releasename.Field[T], rel releasename.Field[T], has func(T) bool) {
	if has(rel.Value) && (!has(f.Value) || f.Conf != releasename.Sure && rel.Conf == releasename.Sure) {
		*f = rel
	}
}

// withInspectedResolution gives p the resolution the file inspection read
// when no name gives one, as JudgeName does for files in the Library.
func withInspectedResolution(p releasename.Result, facts map[string]any) releasename.Result {
	r, _ := facts["resolution"].(string)
	if n, err := strconv.Atoi(strings.TrimSuffix(r, "p")); err == nil && n > 0 && p.Resolution.Value == 0 {
		p.Resolution = releasename.Field[int]{Value: n, Conf: releasename.Sure}
	}
	return p
}

// videoFiles counts the videos among cands that are not samples; names are
// those of the title they are for (see isSample).
func videoFiles(cands []Candidate, names ...string) int {
	n := 0
	for _, c := range cands {
		if videoExt[candidateExt(c.Path)] && !isSample(c.Path, releasename.Parse(filepath.Base(c.Path), releasename.Hints{Size: c.Size, Show: true}), names...) {
			n++
		}
	}
	return n
}

func (t Target) fileName(p releasename.Result, source string) string {
	ns := mediafiles.NamingDefaults()
	if t.Naming != nil {
		ns = *t.Naming
	}
	base, ext := libraryExt(source)
	if !ns.RenameOnImport {
		return EditionFileName(mediafiles.CleanWith(ns, base)+strings.ToLower(ext), mediafiles.CleanWith(ns, t.Edition))
	}
	release, p := t.movieName(source, p)
	facts := mediafiles.FactsFrom(t.TitleName, t.Year, t.IDs, p, release, ext).WithTorrent(t.ReleaseName)
	if facts.FrenchVersion == "" && mediafiles.UsesWord(ns.FilePattern, "french_version") {
		facts.AddFrenchVersion(FrenchVersionOf(source))
	}
	if t.Edition != "" {
		facts.Edition = t.Edition
	}
	if facts.NeedsMedia(ns.FilePattern) {
		facts.AddMedia(InspectFacts(source, t.OriginalLanguage)) // as Rename files does later, so both agree
	}
	name := mediafiles.FileName(ns, facts)
	return NameWithEdition(ns, name, t.Edition)
}

package mediafiles

import (
	"regexp"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

var inspectedRes = regexp.MustCompile(`^\d{3,4}p$`)

// JudgeName is the name a File's quality is judged by: its release name,
// plus the quality the old app recorded for it when the name gives no
// source, plus the HDR, the audio codec of a video file and the resolution
// the file inspection read when the name gives none. Files moved over from
// the old apps are often named without quality ("Show - S01E02 - Title");
// without this they always looked below good enough and a better copy was
// sought for each.
func JudgeName(name string, mediaInfo map[string]any) string {
	if tn, _ := mediaInfo["torrent_name"].(string); tn != "" {
		name = RemuxName(name, tn)
	}
	p := releasename.Parse(name, releasename.Hints{})
	if rec, _ := mediaInfo[RecordedQualityKey].(string); rec != "" && p.Source.Value == "" {
		name += " " + rec
		p = releasename.Parse(name, releasename.Hints{})
	}
	if fv, _ := mediaInfo["french_version"].(string); fv != "" && releasename.FrenchVersion(name) == "" {
		// Read from the .nfo or the audio tracks after download.
		name += " " + fv
		p = releasename.Parse(name, releasename.Hints{})
	}
	if h, _ := mediaInfo["hdr"].(string); h != "" && len(p.HDR.Value) == 0 {
		// Read from the video track ("HDR10", "HLG", "DV", "DV+HDR10"):
		// a file renamed without "HDR" is still HDR, not 4K SDR.
		name += " " + strings.ReplaceAll(h, "+", " ")
	}
	if r, _ := mediaInfo["resolution"].(string); inspectedRes.MatchString(r) && p.Resolution.Value == 0 {
		name += " " + r
	}
	// Last, so a name that gave no quality at all has the resolution in it:
	// the parser only reads an audio word after one.
	return withInspectedAudio(name, mediaInfo)
}

// withInspectedAudio is name with the audio codec of a video file's first
// track, when the name gives none, so it still counts as TrueHD or DTS for
// the audio traits. The word is added only when the parser reads it back as
// the audio and still finds the same group.
func withInspectedAudio(name string, mediaInfo map[string]any) string {
	ac, _ := mediaInfo["audio_codec"].(string)
	if ac == "" || !isVideoInfo(mediaInfo) {
		return name
	}
	p := releasename.Parse(name, releasename.Hints{})
	if p.Audio.Format != "" {
		return name
	}
	q := name + " " + AudioLabel(ac)
	if qp := releasename.Parse(q, releasename.Hints{}); qp.Audio.Format == "" || qp.Group.Value != p.Group.Value {
		return name
	}
	return q
}

// isVideoInfo says the inspection read a video track. A music file's media
// info has an audio codec and no video, and its name is judged as an album,
// where an added codec word would change the step.
func isVideoInfo(mediaInfo map[string]any) bool {
	vc, _ := mediaInfo["video_codec"].(string)
	r, _ := mediaInfo["resolution"].(string)
	return vc != "" || inspectedRes.MatchString(r)
}

// OwnedQuality is the quality a File's release name and inspected facts give:
// the name judged with the inspection's resolution, read for resolution,
// source, codec and HDR.
func OwnedQuality(name string, mediaInfo map[string]any) Quality {
	p := releasename.Parse(JudgeName(name, mediaInfo), releasename.Hints{})
	return Quality{Resolution: p.Resolution.Value, Source: p.Source.Value, Codec: p.Codec.Value, HDR: p.HDR.Value}
}

// RecordedQualityKey is the media info key of the quality the old app
// recorded for a moved-over file ("WEBDL-1080p").
const RecordedQualityKey = "recorded_quality"

// OwnedReachesGoodEnough is ReachesGoodEnough for a file already in the
// Library. It reads the name with the inspected resolution (JudgeName). A
// file whose name says nothing about its source (web, Blu-ray, TV), as the
// old apps name episodes, gets the benefit of the doubt: it counts as good
// enough when its resolution reaches the good-enough step's, so moving a
// Library over never asks for a better copy of every file.
func OwnedReachesGoodEnough(name string, mediaInfo map[string]any, rules PickRulesBody) bool {
	return OwnedReachesGoodEnoughFor(name, mediaInfo, Title{}, rules)
}

// OwnedReachesGoodEnoughFor is OwnedReachesGoodEnough for a file of Title
// t: language and year tests read t's original language and year.
func OwnedReachesGoodEnoughFor(name string, mediaInfo map[string]any, t Title, rules PickRulesBody) bool {
	return ownedReachesGoodEnough(name, mediaInfo, "", t, rules)
}

// ownedReachesGoodEnough is OwnedReachesGoodEnoughFor with the group stored
// on the File (withGroup).
func ownedReachesGoodEnough(name string, mediaInfo map[string]any, group string, t Title, rules PickRulesBody) bool {
	judge := JudgeName(name, mediaInfo)
	if reachesGoodEnough(judge, group, t, rules) {
		return true
	}
	p := releasename.Parse(judge, hintsFor(rules))
	if p.Music != nil || p.Source.Value != "" || p.Resolution.Value == 0 {
		return false
	}
	need := stepResolution(rules.GoodEnoughAt)
	return need > 0 && p.Resolution.Value >= need
}

// stepResolution is the resolution a video ladder step stands for
// ("1080p_web" is 1080; the SD steps are 480), 0 when it has none.
func stepResolution(step string) int {
	switch {
	case strings.HasPrefix(step, "2160p"):
		return 2160
	case strings.HasPrefix(step, "1080p"):
		return 1080
	case strings.HasPrefix(step, "720p"):
		return 720
	case strings.HasPrefix(step, "sd_"):
		return 480
	}
	return 0
}

// RemuxName is name with REMUX added when it reads as a Blu-ray and the
// release it came in reads as a remux of the same resolution. Files inside a
// remux release are often named BluRay alone; the release is the only place
// that says remux, as Sonarr and Radarr take each part of the quality from
// whichever name is sure of it.
func RemuxName(name, release string) string {
	if release == "" {
		return name
	}
	p, r := releasename.Parse(name, releasename.Hints{}), releasename.Parse(release, releasename.Hints{})
	if p.Source.Value != "bluray" || r.Source.Value != "remux" || r.Source.Conf != releasename.Sure {
		return name
	}
	if p.Resolution.Value > 0 && r.Resolution.Value > 0 && p.Resolution.Value != r.Resolution.Value {
		return name
	}
	return name + " REMUX"
}

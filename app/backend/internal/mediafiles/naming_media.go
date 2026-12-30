package mediafiles

import (
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// audioLabels are the display names of the audio codecs the release parser
// and the media inspection read.
var audioLabels = map[string]string{
	"aac": "AAC", "ac3": "AC3", "eac3": "EAC3", "dts": "DTS", "dts_hd_ma": "DTS-HD", "truehd": "TrueHD",
	"flac": "FLAC", "alac": "ALAC", "mp3": "MP3", "opus": "Opus", "vorbis": "Vorbis", "pcm": "PCM",
}

// AudioLabel names one audio codec for a file name, such as EAC3; "" when
// the codec is not known. It reads the release parser's format ("eac3") and
// the media inspection's ("ac3").
func AudioLabel(codec string) string {
	c := strings.ToLower(strings.TrimSpace(codec))
	if c == "" {
		return ""
	}
	if l, ok := audioLabels[c]; ok {
		return l
	}
	return strings.ToUpper(c)
}

// hdrLabels are the display names of the HDR kinds the release parser and the
// media inspection read.
var hdrLabels = map[string]string{"dv": "DolbyVision", "hdr": "HDR10", "hdr10": "HDR10", "hdr10plus": "HDR10+", "hlg": "HLG"}

// HDRLabel names a file's HDR kinds for a file name, such as DolbyVision or
// DolbyVisionHDR10; "" for SDR. It reads the release parser's kinds ("dv",
// "hdr10", "hdr10plus") and the media inspection's name ("DV+HDR10"), so a
// file name says the same thing whichever named it.
func HDRLabel(kinds string) string {
	// "HDR10+" is one word with a plus in it, not two.
	in := strings.ReplaceAll(strings.ToLower(kinds), "hdr10+", "hdr10plus ")
	var keys []string
	seen := map[string]bool{}
	for _, k := range strings.FieldsFunc(in, func(r rune) bool {
		return r == '+' || r == ' ' || r == ',' || r == '/'
	}) {
		if _, ok := hdrLabels[k]; !ok || seen[k] {
			continue
		}
		seen[k] = true
		keys = append(keys, k)
	}
	var out strings.Builder
	for _, k := range keys {
		// HDR10+ already says HDR10, so the base layer is not named again.
		if seen["hdr10plus"] && (k == "hdr10" || k == "hdr") || seen["hdr10"] && k == "hdr" {
			continue
		}
		out.WriteString(hdrLabels[k])
	}
	return out.String()
}

// AddMedia fills an audio codec, channel count or HDR kind the release name
// left out from what the media inspection read (the facts stored as a
// File's MediaInfo): a hash-named file says nothing in its name, and a mono
// release rarely writes 1.0, while the inspection still knows. A label the
// release name gave stays, as it is the finer of the two (DTS-HD MA against
// the inspection's DTS), unless the inspection read a different codec: a
// release named DD whose audio is really EAC3 is named EAC3.
//
// The channels come from the same audio track as the codec, also when the
// release name gives others: a name can describe a track the file does not
// have, or one that is not its main track.
func (f *NameFacts) AddMedia(info map[string]any) {
	codec, _ := info["audio_codec"].(string)
	channels, _ := info["audio_channels"].(string)
	label := AudioLabel(codec)
	if codec != "" {
		// Only a codec we know replaces a release's label; an odd one
		// (a server's "pcm_s24le") only fills a blank.
		_, known := audioLabels[strings.ToLower(strings.TrimSpace(codec))]
		if f.Audio == "" || known && !sameAudio(f.Audio, label) {
			f.Audio, f.Channels = label, channels
		} else if _, read := info["audio_track_list"]; read && known && channels != "" && speakers(f.Channels) != speakers(channels) {
			// Facts from before the track list describe the first track, and
			// the header counts a 4.1 track as 5.0: the release name stays then.
			f.Channels = channels
		}
	}
	// A release can identify Atmos where the container only gives its base codec.
	if codec == "" || label == f.Audio {
		f.AddAtmos(f.Release, f.Torrent)
	}
	if f.Channels == "" {
		f.Channels = channels
	}
	if f.HDR == "" {
		if h, ok := info["hdr"].(string); ok && h != "" {
			f.HDR = HDRLabel(h)
		}
	}
}

// AddAtmos adds Atmos to an EAC3 or TrueHD label when one of names (the
// release, the download, the file's current name) says Atmos for that same
// codec: the container header names only the base codec, as the Atmos badge
// reads it (NameAudio).
func (f *NameFacts) AddAtmos(names ...string) {
	if f.Audio != "EAC3" && f.Audio != "TrueHD" {
		return
	}
	for _, n := range names {
		// Reading a name is slow next to this check; most names have no Atmos.
		if low := strings.ToLower(n); !strings.Contains(low, "atmos") && !strings.Contains(low, "ddpa") {
			continue
		}
		if a := releasename.Parse(n, releasename.Hints{}).Audio; a.Atmos && (a.Format == "" || AudioLabel(a.Format) == f.Audio) {
			f.Audio += " Atmos"
			return
		}
	}
}

// sameAudio says a release name's audio label and the inspection's name the
// same codec, the release's possibly more finely.
func sameAudio(release, inspected string) bool {
	return release == inspected ||
		inspected == "DTS" && strings.HasPrefix(release, "DTS") || // DTS-HD, DTS_X, DTS_ES
		inspected == "PCM" && release == "LPCM"
}

// NeedsMedia says a pattern uses a word the inspection can fill and the
// release name left empty, or {audio} or {audio_channels}, which the file's
// main audio track can correct, so an import reads the file before naming it.
func (f NameFacts) NeedsMedia(patterns ...string) bool {
	need := map[string]bool{"audio": true, "audio_channels": true, "hdr": f.HDR == "", "hdr_type": f.HDR == ""}
	for _, p := range patterns {
		for w, empty := range need {
			if empty && UsesWord(p, w) {
				return true
			}
		}
	}
	return false
}

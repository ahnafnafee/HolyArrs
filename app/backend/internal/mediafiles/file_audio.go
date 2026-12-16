package mediafiles

import (
	"path"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// NameAudio adds "atmos" and "dts:x" to f.Quality.Audio, for the screens, when
// the names the file came under say so: container headers only name the base
// codec. A name is not believed when the header read another codec. Call it on
// a copy going out; the stored file keeps its quality.
func NameAudio(f *File) {
	codec, _ := f.MediaInfo["audio_codec"].(string)
	names := []string{path.Base(strings.ReplaceAll(f.RelativePath, `\`, "/"))}
	if f.ReleaseName != nil {
		names = append(names, *f.ReleaseName)
	}
	var atmos, dtsx bool
	for _, n := range names {
		// Reading a name is slow next to this check, and a show page reads every episode's.
		if low := strings.ToLower(n); !strings.Contains(low, "atmos") && !strings.Contains(low, "ddpa") && !strings.Contains(low, "dts") {
			continue
		}
		a := releasename.Parse(n, releasename.Hints{}).Audio
		atmos = atmos || a.Atmos
		dtsx = dtsx || a.Format == "dts_x"
	}
	words := strings.Fields(f.Quality.Audio)
	has := func(w string) bool { return strings.Contains(strings.ToLower(f.Quality.Audio), w) }
	if atmos && !has("atmos") && (codec == "" || codec == "truehd" || codec == "eac3") {
		words = append(words, "atmos")
	}
	if dtsx && !has("dts:x") && (codec == "" || codec == "dts") {
		words = append(words, "dts:x")
	}
	f.Quality.Audio = strings.Join(words, " ")
}

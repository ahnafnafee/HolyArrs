package sources

import (
	"context"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// NoDownloader says in plain words that nothing can take a protocol's
// downloads: "no Usenet Downloader is set up".
func NoDownloader(protocol string) string {
	if protocol == "usenet" {
		return "no Usenet Downloader is set up"
	}
	return "no " + protocol + " Downloader is set up"
}

// autoOffWhy is why nothing is chosen while automatic downloads are off.
const autoOffWhy = "automatic downloads are off"

func (s *Searcher) autoOff(ctx context.Context) bool {
	return Setting(ctx, s.Store.Read(), SettingAutoDownloads) == "false"
}

// noDownloader passes over a Release that must not be chosen on its own: no
// Downloader could take it, or automatic downloads are off. It returns true
// when it did.
func (s *Searcher) noDownloader(ctx context.Context, protocol string, v *mediafiles.Verdict) bool {
	rule, why := "auto_off", autoOffWhy
	if !s.autoOff(ctx) {
		if s.HasDownloader == nil || s.HasDownloader(ctx, protocol) {
			return false
		}
		rule, why = "no_downloader", NoDownloader(protocol)
	}
	v.Outcome = "passed_over"
	v.HoldUntil = nil
	v.Reasons = append(v.Reasons, mediafiles.Reason{Step: "rank", Rule: rule, Effect: "rank", Detail: why})
	return true
}

// blockedWhy is the reason a search chose nothing when the only passing
// Releases had no Downloader to go to, automatic downloads are off or their
// Sources had no pick left, or "".
func blockedWhy(vs []mediafiles.Verdict) string {
	for _, v := range vs {
		for _, r := range v.Reasons {
			if r.Rule == "no_downloader" || r.Rule == "auto_off" || r.Rule == limitRule {
				return r.Detail
			}
		}
	}
	return ""
}

package migrate

import (
	"github.com/HolyArrs/holyarrs/app/backend/internal/requests"
	"strings"
)

func next(rep *Report) []string {
	var out []string
	missing, all := missingFolders(rep)
	if missing != "" {
		out = append(out, "These old app folders are not on this server, so nothing from them came over: "+missing+". Add path rules or make the folders reachable here, then import again (nothing is added twice).")
	}
	if rep.Counts[ResNotFound] > 0 && !all {
		out = append(out, "Some folders were not found on this server: add path rules and import again (nothing is added twice).")
	}
	if folders := unreachableFolders(rep); folders != "" {
		out = append(out, "These old app folders are not reachable from this server, so their titles came over without files: "+folders+". Add path rules or make the folders reachable here, then import again (nothing is added twice).")
	}
	if len(rep.NeedsInput) > 0 {
		out = append(out, "Type the keys and passwords listed under \"needs your input\": Sources, Downloaders, Alerts and subtitle sites stay paused until then.")
	}
	links, people, linked, same, outside, trakt, complete := false, false, false, false, false, false, false
	for _, l := range rep.Lines {
		made := l.Result == ResCreated || l.Result == ResCreate
		switch {
		case l.Group == GroupLists && made:
			outside = true
			trakt = trakt || strings.HasPrefix(l.Key, "outside_list:"+requests.ListTrakt+":")
		case l.Group == GroupCollections && (l.Result == ResChanged || l.Result == ResChange):
			complete = true
		case (l.Group == GroupSources || l.Group == GroupDownloaders) && made:
			links = true
		case l.Group == GroupPeople && made && l.Needs != "":
			people = true
		case l.Group == GroupPeople && (made || l.Result == ResChanged || l.Result == ResChange):
			linked = true
		case l.Group == GroupPeople && l.Choose != "" && l.open:
			same = true
		}
	}
	if links {
		out = append(out, "Imported Indexers and Downloaders are always added paused. Check each one under Settings › Indexers and Settings › Downloaders, then resume it. An Indexer on your home network also needs \"May reach the local network\" turned on.")
	}
	if outside {
		out = append(out, "Outside lists come over paused; turn each on under Settings › Lists & Tracking after checking its folder and quality set.")
	}
	if complete {
		out = append(out, "Keep complete is on for collections Radarr monitored: every day, HolyArrs adds their released movies you don't have and searches for them at once. To turn it off for one, "+whereNote+".")
	}
	if trakt {
		out = append(out, "Add your Trakt key under Settings › Lists & Tracking before you turn a Trakt list on; a private list also needs Sign in with Trakt there.")
	}
	if people {
		out = append(out, "People came over turned off, as members (admin or owner only where you confirmed it): invite them from Settings › People.")
	}
	if linked {
		out = append(out, "People who signed in to the old app with Plex, Jellyfin or Emby turn on at their first sign-in that way, once it is on under Settings › Sign-in.")
	}
	if same {
		out = append(out, "Some people need a choice: pick Same person or Leave out for each, then try and import again.")
	}
	if rep.Counts[ResFailed] > 0 {
		out = append(out, "Some items failed; their reason is on their line. Fix it and import again: the old apps' keys are kept until an import finishes with nothing failed.")
	}
	if len(rep.NotMoved) > 0 {
		out = append(out, "Look over the not-imported list: those settings have no HolyArrs match and stay in the old apps.")
	}
	out = append(out, "Keep the old apps until HolyArrs runs the way you want; this import changed nothing in them.")
	return out
}

package migrate

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A Clean word comes over as written, so the folder and the file get the
// names Radarr and Sonarr gave them.
func TestNamingKeepsCleanWords(t *testing.T) {
	facts := mediafiles.NameFacts{Title: "Law & Order: Pokémon", Year: 1990, Step: "1080p_web", Ext: ".mkv"}
	_, it := planNaming(t, Radarr, map[string]any{"movieFolderFormat": "{Movie CleanTitle} ({Release Year})", "standardMovieFormat": "{Movie CleanTitle} {(Release Year)} {[Quality Full]}"})
	s := mediafiles.NamingDefaults()
	s.FolderPattern, s.FilePattern = it.Naming["folder_pattern"], it.Naming["file_pattern"]
	if got, want := mediafiles.MovieFolder(s, facts), "Law and Order Pokemon (1990)"; got != want {
		t.Errorf("folder %q, want %q", got, want)
	}
	if got, want := mediafiles.FileName(s, facts), "Law and Order Pokemon (1990) [WEBDL-1080p].mkv"; got != want {
		t.Errorf("file %q, want %q", got, want)
	}
	_, it = planNaming(t, Sonarr, map[string]any{"seriesFolderFormat": "{Series CleanTitle}", "standardEpisodeFormat": "{Series Title} - S{season:00}E{episode:00} - {Episode CleanTitle}"})
	s.ShowFolderPattern, s.EpisodePattern = it.Naming["show_folder_pattern"], it.Naming["episode_pattern"]
	if got, want := mediafiles.ShowFolder(s, facts), "Law and Order Pokemon"; got != want {
		t.Errorf("show folder %q, want %q", got, want)
	}
	ep := mediafiles.EpisodeFacts{NameFacts: mediafiles.NameFacts{Title: "Copper & Valley", Ext: ".mkv"}, Order: mediafiles.OrderAired, Season: 1, Episodes: []int{2, 3}, Titles: []string{"Fire & Ice", "Embers"}}
	if got, want := mediafiles.EpisodeFile(s, ep), "Copper & Valley - S01E02-E03 - Fire and Ice + Embers.mkv"; got != want {
		t.Errorf("episode %q, want %q", got, want)
	}
}

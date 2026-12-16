package library

import (
	"slices"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func pAudio(lang string, def bool) mediafiles.Track {
	return mediafiles.Track{Kind: "audio", Language: lang, Default: def}
}

func pVideo() mediafiles.Track { return mediafiles.Track{Kind: "video", Format: "hevc"} }

func TestPlanAudioKeepsFolderLanguagesAndSetsDefault(t *testing.T) {
	tracks := []mediafiles.Track{pVideo(), pAudio("eng", true), pAudio("fre", false), pAudio("ger", false)}
	plan, change := planAudio(tracks, mediafiles.ProcessRecipe{DefaultAudio: "fr", KeepAudio: true}, []string{"fr", "en"})
	if !change {
		t.Fatal("dropping German and moving the default is a change")
	}
	if !slices.Equal(plan.Keep, []int{0, 1}) || plan.Default != 1 {
		t.Fatalf("plan = %+v, want keep [0 1] (English, French) and French (1) as default", plan)
	}
}

func TestPlanAudioNeverDropsTheLastTrack(t *testing.T) {
	tracks := []mediafiles.Track{pVideo(), pAudio("jpn", true), pAudio("ger", false)}
	plan, change := planAudio(tracks, mediafiles.ProcessRecipe{KeepAudio: true}, []string{"fr"})
	if change || !slices.Equal(plan.Keep, []int{0, 1}) {
		t.Fatalf("no track is in French, so every track stays and nothing changes: %+v %v", plan, change)
	}
}

func TestPlanAudioKeepsTracksWithNoLanguage(t *testing.T) {
	untagged := mediafiles.Track{Kind: "audio", Language: "eng", Untagged: true}
	tracks := []mediafiles.Track{pVideo(), pAudio("fre", true), untagged, pAudio("", false), pAudio("ita", false)}
	plan, change := planAudio(tracks, mediafiles.ProcessRecipe{KeepAudio: true}, []string{"fr"})
	if !change || !slices.Equal(plan.Keep, []int{0, 1, 2}) || plan.Default != -1 {
		t.Fatalf("a track whose language is not known is never dropped: %+v %v", plan, change)
	}
}

func TestPlanAudioNothingToDoWhenDefaultIsAlreadyRight(t *testing.T) {
	tracks := []mediafiles.Track{pVideo(), pAudio("fre", true), pAudio("eng", false)}
	if _, change := planAudio(tracks, mediafiles.ProcessRecipe{DefaultAudio: "fr"}, nil); change {
		t.Fatal("French is already the only default track")
	}
	tracks = []mediafiles.Track{pVideo(), pAudio("eng", true), pAudio("fre", true)}
	if plan, change := planAudio(tracks, mediafiles.ProcessRecipe{DefaultAudio: "fr"}, nil); !change || plan.Default != 1 {
		t.Fatalf("two default tracks: French must become the only one: %+v %v", plan, change)
	}
}

func TestPlanAudioDefaultLanguageMissing(t *testing.T) {
	tracks := []mediafiles.Track{pVideo(), pAudio("eng", true)}
	if _, change := planAudio(tracks, mediafiles.ProcessRecipe{DefaultAudio: "fr"}, nil); change {
		t.Fatal("no French track: nothing to mark")
	}
}

func TestPlanAudioKeepAudioWithoutFolderLanguages(t *testing.T) {
	tracks := []mediafiles.Track{pVideo(), pAudio("eng", true), pAudio("ger", false)}
	if _, change := planAudio(tracks, mediafiles.ProcessRecipe{KeepAudio: true}, nil); change {
		t.Fatal("a folder with no languages for new titles keeps every track")
	}
}

func pSub(lang string) mediafiles.Track { return mediafiles.Track{Kind: "subtitle", Language: lang} }

func pInfo(d time.Duration, tracks ...mediafiles.Track) mediafiles.Info {
	return mediafiles.Info{Duration: d, Tracks: tracks}
}

func TestCheckProcessed(t *testing.T) {
	orig := pInfo(2*time.Hour, pVideo(), pAudio("eng", true), pAudio("fre", false), pAudio("ger", false), pSub("fre"))
	plan := AudioPlan{Keep: []int{0, 1}, Default: 1}
	good := pInfo(2*time.Hour+30*time.Second, pVideo(), pAudio("eng", false), pAudio("fre", true), pSub("fre"))
	if err := checkProcessed(orig, good, plan); err != nil {
		t.Fatalf("a file that follows the plan passes: %v", err)
	}
	for name, made := range map[string]mediafiles.Info{
		"no video":            pInfo(2*time.Hour, pAudio("eng", false), pAudio("fre", true), pSub("fre")),
		"other video codec":   pInfo(2*time.Hour, mediafiles.Track{Kind: "video", Format: "h264"}, pAudio("eng", false), pAudio("fre", true), pSub("fre")),
		"too short":           pInfo(time.Hour+58*time.Minute, pVideo(), pAudio("eng", false), pAudio("fre", true), pSub("fre")),
		"length not known":    pInfo(0, pVideo(), pAudio("eng", false), pAudio("fre", true), pSub("fre")),
		"german kept":         pInfo(2*time.Hour, pVideo(), pAudio("eng", false), pAudio("fre", true), pAudio("ger", false), pSub("fre")),
		"tracks swapped":      pInfo(2*time.Hour, pVideo(), pAudio("fre", true), pAudio("eng", false), pSub("fre")),
		"wrong default":       pInfo(2*time.Hour, pVideo(), pAudio("eng", true), pAudio("fre", false), pSub("fre")),
		"two defaults":        pInfo(2*time.Hour, pVideo(), pAudio("eng", true), pAudio("fre", true), pSub("fre")),
		"subtitle track lost": pInfo(2*time.Hour, pVideo(), pAudio("eng", false), pAudio("fre", true)),
	} {
		if err := checkProcessed(orig, made, plan); err == nil {
			t.Errorf("%s: the check passed a file it must refuse", name)
		}
	}
}

func TestCheckProcessedLeavesMarksWhenNoDefault(t *testing.T) {
	orig := pInfo(time.Hour, pVideo(), pAudio("eng", true), pAudio("ita", false))
	made := pInfo(time.Hour, pVideo(), pAudio("eng", true))
	if err := checkProcessed(orig, made, AudioPlan{Keep: []int{0}, Default: -1}); err != nil {
		t.Fatalf("dropping Italian only: %v", err)
	}
}

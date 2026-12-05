package library

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

func TestMergeAliases(t *testing.T) {
	got := MergeAliases([]string{"Kaze no Tsubasa"}, "Wings of the Wind",
		[]string{"kaze no tsubasa!", "The Wings of the Wind", "La Casa de Papel", "la casa de papel", "1923", "Movie", "Ice", "Haus des Geldes", "  "})
	want := []string{"kaze no tsubasa!", "La Casa de Papel", "Haus des Geldes"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestMergeAliasesCap(t *testing.T) {
	var more []string
	for i := 0; i < maxAliases+50; i++ {
		more = append(more, fmt.Sprintf("Another Name %c%c", 'a'+i/26, 'a'+i%26))
	}
	if got := MergeAliases([]string{"Old Name"}, "Main", more); len(got) != maxAliases || got[0] != "Another Name aa" {
		t.Errorf("%d aliases, first %q", len(got), got[0])
	}
}

func TestApplyFillsAliasesForMovie(t *testing.T) {
	var mv mediafiles.Title
	applyMovie(&mv, metadata.Movie{Name: "Amelie", Year: 2001, OtherNames: []string{"Le Fabuleux Destin d'Amélie Poulain", "Amélie", "2001"}}, time.Now())
	if !slices.Equal(mv.Aliases, []string{"Le Fabuleux Destin d'Amélie Poulain"}) {
		t.Errorf("movie aliases %q", mv.Aliases)
	}
}

func TestUsableAliasShortScripts(t *testing.T) {
	for clean, want := range map[string]bool{"тьма": true, "寄生虫": true, "ζ": false, "ice": false, "dark": false, "ab": false, "君の": true} {
		if got := usableAlias(clean); got != want {
			t.Errorf("usableAlias(%q) = %v, want %v", clean, got, want)
		}
	}
}

// Other names in every script the app's languages use survive the
// merge, so word-only sites can be searched with each of them.
func TestMergeAliasesEveryScript(t *testing.T) {
	more := []string{"夜桜さんちの大作戦", "오징어 게임", "Слово пацана", "الحشاشين", "पंचायत", "เด็กใหม่", "三体",
		"Le Bureau des Légendes", "Büro der Legenden", "El juego del calamar", "Ψέματα", "שעת נעילה"}
	got := MergeAliases(nil, "Show", more)
	if len(got) != len(more) {
		t.Fatalf("kept %q, want all of %q", got, more)
	}
}

// A Title that an older version filled to the old cap with other spellings
// gets the fresh translations on refresh.
func TestMergeAliasesRefreshRebuildsFullList(t *testing.T) {
	var have []string
	for i := 0; i < 30; i++ {
		have = append(have, fmt.Sprintf("Old Spelling %c%c", 'a'+i/26, 'a'+i%26))
	}
	got := MergeAliases(have, "Puss in Boots", []string{"Il gatto con gli stivali", "Le Chat potté"})
	if got[0] != "Il gatto con gli stivali" || !slices.Contains(got, "Old Spelling aa") || len(got) != 32 {
		t.Errorf("got %d names, first %q", len(got), got[0])
	}
}

// A fresh add of a show with TMDB's real list shape: Percy Jackson has 54
// other names and the Italian one is 34th, past the old cap of 30.
func TestMergeAliasesKeepsLateTranslation(t *testing.T) {
	var more []string
	for i := 0; i < 54; i++ {
		more = append(more, fmt.Sprintf("Translated Name %c%c", 'a'+i/26, 'a'+i%26))
	}
	more[33] = "Percy Jackson e gli dei dell'Olimpo"
	if got := MergeAliases(nil, "Percy Jackson and the Olympians", more); !slices.Contains(got, more[33]) || len(got) != 54 {
		t.Errorf("kept %d names, Italian kept %v", len(got), slices.Contains(got, more[33]))
	}
}

package sources

import (
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// An alias is the number only another provider uses, so it names a Slot only
// when no Slot has the number itself. Otherwise one old episode would turn
// down an unrelated episode as well.
func TestMatchNamedSlotsOwnNumberBeatsAlias(t *testing.T) {
	all := []mediafiles.NumberedSlot{
		{ID: 14, Season: 4, Episode: 14, Alias: mediafiles.EpisodeAlias{Season: 4, Episode: 14, Through: 15}},
		{ID: 15, Season: 4, Episode: 15},
	}
	got := matchNamedSlots("The.Office.S04E15.1080p.WEB-GRP", []EpisodeNumber{{Season: 4, Episode: 15}}, all)
	if !slices.Equal(got, []int64{15}) {
		t.Fatalf("one old episode turned down %v, want only the Slot numbered S04E15", got)
	}
}

// An episode kept in two Versions (HD and 4K) has a Slot for each: a release
// the old app turned down by a number only it uses is turned down for both, as
// it is by the episode's own number.
func TestMatchNamedSlotsAliasCoversEveryVersion(t *testing.T) {
	special := mediafiles.EpisodeAlias{Season: 8, Episode: 21}
	all := []mediafiles.NumberedSlot{{ID: 1, Season: 0, Episode: 19, Alias: special}, {ID: 2, Season: 0, Episode: 19, Alias: special}, {ID: 3, Season: 8, Episode: 20}}
	got := matchNamedSlots("Show.S08E21.1080p.WEB-GRP", []EpisodeNumber{{Season: 8, Episode: 21}}, all)
	if !slices.Equal(got, []int64{1, 2}) {
		t.Fatalf("turned down for %v, want both Versions", got)
	}
}

// A show in a chosen episode order is numbered by release names in that
// order. The old app's exact (1,3) is the Slot named S01E03, not the one
// whose stored TMDB number happens to be the same.
func TestMatchNamedSlotsNamedNumbersBeforeStored(t *testing.T) {
	all := []mediafiles.NumberedSlot{
		{ID: 3, Season: 1, Episode: 3, NamedSeason: 1, NamedEpisode: 2},
		{ID: 4, Season: 1, Episode: 4, NamedSeason: 1, NamedEpisode: 3},
	}
	got := matchNamedSlots("Show.S01E03.1080p.WEB-GRP", []EpisodeNumber{{Season: 1, Episode: 3}}, all)
	if !slices.Equal(got, []int64{4}) {
		t.Fatalf("turned down %v, want the Slot named S01E03", got)
	}
	// With no Slot named that way, the stored number still counts.
	got = matchNamedSlots("Show.S01E03.1080p.WEB-GRP", []EpisodeNumber{{Season: 1, Episode: 3}}, all[:1])
	if !slices.Equal(got, []int64{3}) {
		t.Fatalf("turned down %v, want the stored S01E03", got)
	}
}

// Two old episodes that name one Slot turn it down once.
func TestMatchNamedSlotsEachSlotOnce(t *testing.T) {
	all := []mediafiles.NumberedSlot{{ID: 14, Season: 4, Episode: 14, Alias: mediafiles.EpisodeAlias{Season: 4, Episode: 14, Through: 15}}}
	got := matchNamedSlots("The.Office.S04E14E15.1080p.WEB-GRP", []EpisodeNumber{{Season: 4, Episode: 14}, {Season: 4, Episode: 15}}, all)
	if !slices.Equal(got, []int64{14}) {
		t.Fatalf("got %v, want [14] once", got)
	}
}

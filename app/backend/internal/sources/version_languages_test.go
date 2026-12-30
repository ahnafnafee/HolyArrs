package sources

import (
	"context"
	"slices"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func TestJudgeAll_VersionAudioLanguages(t *testing.T) {
	f := seed(t, "http://127.0.0.1:1/api")
	sr := &Searcher{Store: f.s}
	c, err := sr.loadSlot(context.Background(), f.slotID)
	if err != nil {
		t.Fatal(err)
	}
	c.ti.OriginalLanguage = ptr("en")
	names := []string{
		"Dune.Part.Two.2024.FRENCH.1080p.WEB.H264-GROUP",
		"Dune.Part.Two.2024.GERMAN.1080p.WEB.H264-GROUP",
		"Dune.Part.Two.2024.1080p.WEB.H264-GROUP",
		"Dune.Part.Two.2024.MULTI.1080p.WEB.H264-GROUP",
		"Dune.Part.Two.2024.VOSTFR.1080p.WEB.H264-GROUP",
	}
	all := make([]found, len(names))
	for i, n := range names {
		all[i] = found{src: domain.Source{ID: f.srcID}, item: Item{Title: n, Protocol: "torrent"}}
	}

	// The original Version keeps today's behaviour.
	shared := c.pr.Body.Language.Wanted
	_, vs, err := sr.judgeAll(context.Background(), c, all, true, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if vs[0].Passed || vs[1].Passed || !vs[2].Passed || !vs[3].Passed || !vs[4].Passed {
		t.Fatalf("original Version: %v %v %v %v %v", vs[0].Passed, vs[1].Passed, vs[2].Passed, vs[3].Passed, vs[4].Passed)
	}

	// A French Version takes FRENCH, refuses GERMAN and the untagged name.
	c.ver.AudioLanguages = []string{"fr"}
	_, vs, err = sr.judgeAll(context.Background(), c, all, true, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if !vs[0].Passed {
		t.Fatalf("FRENCH refused for a French Version: %+v", vs[0].Reasons)
	}
	for _, i := range []int{1, 2, 4} {
		if vs[i].Passed || !verdictHas(vs[i], "French audio") {
			t.Errorf("%s: passed=%v reasons %+v", names[i], vs[i].Passed, vs[i].Reasons)
		}
	}
	if !vs[3].Passed || !verdictHas(vs[3], "MULTI") {
		t.Errorf("MULTI is unclear and must only warn: %+v", vs[3])
	}
	if !slices.Equal(c.pr.Body.Language.Wanted, shared) || len(c.pr.Body.Language.Wanted) != 0 {
		t.Fatalf("shared Pick rules body changed: %v", c.pr.Body.Language.Wanted)
	}

	// Asking for the original language: the untagged name is the original.
	c.ver.AudioLanguages = []string{"en"}
	_, vs, err = sr.judgeAll(context.Background(), c, all[2:3], true, true, false)
	if err != nil || !vs[0].Passed {
		t.Fatalf("untagged name for an English Version: %+v %v", vs, err)
	}
}

func TestWithVersionAudio_LeavesSharedBody(t *testing.T) {
	backing := make([]string, 1, 4)
	backing[0] = "en"
	body := mediafiles.PickRulesBody{Language: mediafiles.LanguageRule{Wanted: backing}}
	got := withVersionAudio(body, []string{"fr", "en"})
	if !slices.Equal(got.Language.Wanted, []string{"en", "fr"}) {
		t.Fatalf("joined: %v", got.Language.Wanted)
	}
	if len(body.Language.Wanted) != 1 || backing[:2][1] != "" {
		t.Fatalf("shared slice written: %v %v", body.Language.Wanted, backing[:2])
	}
	if same := withVersionAudio(body, nil); !slices.Equal(same.Language.Wanted, []string{"en"}) {
		t.Fatalf("no audio languages changed the body: %v", same.Language.Wanted)
	}
}

func TestJudgeShow_VersionAudioLanguages(t *testing.T) {
	f := seedShow(t, "http://127.0.0.1:1/api", nil)
	sr := &Searcher{Store: f.s}
	ctx := context.Background()
	exec(t, f.fixture, `UPDATE versions SET audio_languages = '["fr"]' WHERE id = ?`, f.verID)
	set, err := sr.loadShow(ctx, mustTitle(t, f), mustVersion(t, f))
	if err != nil {
		t.Fatal(err)
	}
	set.target[f.slots["S01E01"]] = true
	names := []string{"Copper.Valley.S01E01.FRENCH.720p.HDTV.x264-OXBOW", "Copper.Valley.S01E01.GERMAN.720p.HDTV.x264-OXBOW", "Copper.Valley.S01E01.720p.HDTV.x264-OXBOW"}
	all := make([]found, len(names))
	for i, n := range names {
		all[i] = found{src: domain.Source{ID: f.srcID}, item: Item{Title: n, Size: 600 << 20, Protocol: "torrent", Published: time.Now().Add(-time.Hour)}}
	}
	_, vs, err := sr.judgeShow(ctx, set, all, true, true, sr.showRules(ctx))
	if err != nil {
		t.Fatal(err)
	}
	if !vs[0].Passed {
		t.Fatalf("FRENCH episode refused: %+v", vs[0].Reasons)
	}
	if vs[1].Passed || vs[2].Passed || !verdictHas(vs[1], "French audio") || !verdictHas(vs[2], "French audio") {
		t.Fatalf("German and untagged episodes: %+v / %+v", vs[1].Reasons, vs[2].Reasons)
	}
}

func TestAudioChoiceVerdict_LanguageNamesDoNotShow(t *testing.T) {
	// The name reader cannot see Swahili, so a SWAHILI name only warns; the media inspected at import decides.
	ro := releasename.Parse("Quiet.Harbour.2019.SWAHILI.1080p.WEB.H264-GROUP", releasename.Hints{})
	if v := audioChoiceVerdict([]string{"sw"}, "en", ro, mediafiles.Verdict{Passed: true}, false); !v.Passed || !verdictHas(v, "inspected media decides") {
		t.Fatalf("Swahili Version: %+v", v)
	}
	// A language the reader knows is still refused when clearly missing, whatever order the Version lists it in.
	de := releasename.Parse("Quiet.Harbour.2019.GERMAN.1080p.WEB.H264-GROUP", releasename.Hints{})
	if v := audioChoiceVerdict([]string{"sw", "fr"}, "en", de, mediafiles.Verdict{Passed: true}, false); v.Passed || !verdictHas(v, "French audio") {
		t.Fatalf("Swahili and French Version: %+v", v)
	}
	// A MULTI from a Source that says what MULTi means there holds those languages only: a Spanish Version refuses it before any download.
	known := releasename.Parse("Quiet.Harbour.2019.MULTi.1080p.BluRay.x265-GROUP", releasename.Hints{MultiLanguages: []string{"fr", "en"}})
	if v := audioChoiceVerdict([]string{"es"}, "en", known, mediafiles.Verdict{Passed: true}, false); v.Passed || !verdictHas(v, "Spanish audio") {
		t.Fatalf("Spanish Version, MULTi known as French and English: %+v", v)
	}
	if v := audioChoiceVerdict([]string{"fr"}, "en", known, mediafiles.Verdict{Passed: true}, false); !v.Passed || verdictHas(v, "inspected media decides") {
		t.Fatalf("French Version, MULTi known as French and English: %+v", v)
	}
	// Without the Source's list, the same MULTI may hold Spanish, so it only warns.
	open := releasename.Parse("Quiet.Harbour.2019.MULTi.1080p.BluRay.x265-GROUP", releasename.Hints{})
	if v := audioChoiceVerdict([]string{"es"}, "en", open, mediafiles.Verdict{Passed: true}, false); !v.Passed || !verdictHas(v, "MULTI or DUAL may hold Spanish") {
		t.Fatalf("Spanish Version, MULTi with no Source list: %+v", v)
	}
	// An untagged dotted WEB.DL name is the original language, not a dual-language one.
	web := releasename.Parse("Quiet.Harbour.2019.1080p.WEB.DL.DD5.1.H264-GROUP", releasename.Hints{})
	if v := audioChoiceVerdict([]string{"fr"}, "en", web, mediafiles.Verdict{Passed: true}, false); v.Passed || !verdictHas(v, "French audio") {
		t.Fatalf("WEB.DL name for a French Version: %+v", v)
	}
}

// With the name check on, a DUAL or MULTI name that does not show the Version's language is refused before any download; names that show it, or that the Source describes, still pass.
func TestAudioChoiceVerdict_NameShowsAudio(t *testing.T) {
	for _, c := range []struct {
		name, hint string
		need       string
		hints      releasename.Hints
		strict     bool
		pass       bool
	}{
		{"Quiet.Harbour.2019.DUAL.1080p.WEB.H264-GROUP", "dual off", "it", releasename.Hints{}, false, true},
		{"Quiet.Harbour.2019.DUAL.1080p.WEB.H264-GROUP", "dual on", "it", releasename.Hints{}, true, false},
		{"Quiet.Harbour.2019.MULTi.1080p.WEB.H264-GROUP", "multi on", "it", releasename.Hints{}, true, false},
		{"Quiet.Harbour.2019.ITA.1080p.WEB.H264-GROUP", "ita on", "it", releasename.Hints{}, true, true},
		{"Quiet.Harbour.2019.ITA.ENG.1080p.WEB.H264-GROUP", "ita eng on", "it", releasename.Hints{}, true, true},
		{"Quiet.Harbour.2019.MULTi.1080p.WEB.H264-GROUP", "multi known on", "it", releasename.Hints{MultiLanguages: []string{"it", "en"}}, true, true},
	} {
		p := releasename.Parse(c.name, c.hints)
		v := audioChoiceVerdict([]string{c.need}, "en", p, mediafiles.Verdict{Passed: true}, c.strict)
		if v.Passed != c.pass {
			t.Errorf("%s (%s): passed %v, want %v: %+v", c.name, c.hint, v.Passed, c.pass, v.Reasons)
		}
	}
}

// Which names count as unsure (ranked after names that show the language), and
// strict mode refusing a bare name when the original language is unknown (#2541).
func TestAudioChoiceVerdict_UnsureMarks(t *testing.T) {
	for _, c := range []struct {
		name, original string
		strict         bool
		pass, unsure   bool
	}{
		{"Quiet.Harbour.2019.DUAL.1080p.WEB.H264-GROUP", "en", false, true, true},
		{"Quiet.Harbour.2019.MULTi.1080p.WEB.H264-GROUP", "en", false, true, true},
		{"Quiet.Harbour.2019.ITA.1080p.WEB.H264-GROUP", "en", false, true, false},
		{"Quiet.Harbour.2019.1080p.WEB.H264-GROUP", "", false, true, true},
		{"Quiet.Harbour.2019.1080p.WEB.H264-GROUP", "", true, false, false},
		{"Quiet.Harbour.2019.1080p.WEB.H264-GROUP", "it", true, true, false}, // Italian original: a bare name is Italian
		{"Quiet.Harbour.2019.DUAL.1080p.WEB.H264-GROUP", "it", true, true, false},
	} {
		p := releasename.Parse(c.name, releasename.Hints{})
		v := audioChoiceVerdict([]string{"it"}, c.original, p, mediafiles.Verdict{Passed: true}, c.strict)
		if v.Passed != c.pass || v.AudioUnsure != c.unsure {
			t.Errorf("%s original %q strict %v: passed %v unsure %v, want %v %v: %+v", c.name, c.original, c.strict, v.Passed, v.AudioUnsure, c.pass, c.unsure, v.Reasons)
		}
	}
}

// A file in place is asked for the languages its Version names, not for those
// of the Pick rules: a pack fills only the episodes whose file lacks them, and
// a movie's file without them is replaced even though it is good enough.
func TestJudge_FileLacksTheVersionsLanguages(t *testing.T) {
	const german = `UPDATE pick_rules SET body = json_set(body, '$.language', json('{"wanted":["de"],"original_ok":false}'))`
	file := func(t *testing.T, f fixture, verID, slotID int64, name, lang string) {
		t.Helper()
		exec(t, f, `INSERT INTO files (slot_ids, version_id, relative_path, size, added_at, quality, languages, media_info, origin, placed_by, role, state, created_at, updated_at, created_by, updated_by)
			VALUES ('[]', ?, ?, 900000000, '2020-01-01T00:00:00Z', '{}', '[]', json_object('audio_languages', json_array(?), 'audio_unknown', json('false')), 'imported', 'move', 'main', 'present', '2020-01-01T00:00:00Z', '2020-01-01T00:00:00Z', ?, ?)`,
			verID, name+".mkv", lang, actorText(domain.System), actorText(domain.System))
		exec(t, f, `UPDATE slots SET state = 'better_wanted', file_id = (SELECT max(id) FROM files) WHERE id = ?`, slotID)
	}
	ctx := context.Background()
	t.Run("pack", func(t *testing.T) {
		f := seedShow(t, "http://127.0.0.1:1/api", nil)
		exec(t, f.fixture, german)
		exec(t, f.fixture, `UPDATE versions SET audio_languages = '["fr"]' WHERE id = ?`, f.verID)
		for ep, lang := range map[string]string{"S01E01": "fr", "S01E02": "en", "S01E03": "de"} {
			file(t, f.fixture, f.verID, f.slots[ep], "Copper.Valley."+ep+".720p.HDTV.x264-OXBOW", lang)
		}
		sr := &Searcher{Store: f.s}
		set, err := sr.loadShow(ctx, mustTitle(t, f), mustVersion(t, f))
		if err != nil {
			t.Fatal(err)
		}
		for _, ep := range []string{"S01E01", "S01E02", "S01E03"} {
			set.target[f.slots[ep]] = true
		}
		all := []found{{src: domain.Source{ID: f.srcID}, item: Item{Title: "Copper.Valley.S01.FRENCH.720p.HDTV.x264-OTHER", Size: 1800 << 20, Protocol: "torrent", Published: time.Now().Add(-time.Hour)}}}
		_, vs, err := sr.judgeShow(ctx, set, all, true, true, sr.showRules(ctx))
		if err != nil {
			t.Fatal(err)
		}
		want := []int64{f.slots["S01E02"], f.slots["S01E03"]}
		if got := vs[0].SlotIDs; !slices.Equal(got, want) {
			t.Fatalf("pack for slots %v, want %v: %+v", got, want, vs[0])
		}
	})
	t.Run("movie", func(t *testing.T) {
		f := seed(t, "http://127.0.0.1:1/api")
		exec(t, f, german)
		exec(t, f, `UPDATE versions SET audio_languages = '["fr"]'`)
		sr := &Searcher{Store: f.s}
		c, err := sr.loadSlot(ctx, f.slotID)
		if err != nil {
			t.Fatal(err)
		}
		for lang, passed := range map[string]bool{"en": true, "de": true, "fr": false} {
			file(t, f, c.ver.ID, f.slotID, "Dune.Part.Two.2024.1080p.WEB.H264-"+lang, lang)
			c, err := sr.loadSlot(ctx, f.slotID)
			if err != nil {
				t.Fatal(err)
			}
			_, vs, err := sr.judgeAll(ctx, c, []found{{src: domain.Source{ID: f.srcID}, item: Item{Title: "Dune.Part.Two.2024.FRENCH.1080p.WEB.H264-GROUP", Protocol: "torrent"}}}, true, true, false)
			if err != nil {
				t.Fatal(err)
			}
			if vs[0].Passed != passed {
				t.Errorf("over a file in %s: passed %v, want %v: %+v", lang, vs[0].Passed, passed, vs[0].Reasons)
			}
		}
	})
}

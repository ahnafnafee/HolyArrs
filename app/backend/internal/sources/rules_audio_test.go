package sources

import (
	"context"
	"strconv"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A Version with no languages of its own follows the ones its Quality Rules
// want: names that show one come first, and the Search setting skips the rest.
func TestRulesAudioVerdict(t *testing.T) {
	it := mediafiles.LanguageRule{Wanted: []string{"it"}}
	itOrFr := mediafiles.LanguageRule{Wanted: []string{"it", "fr"}}
	itOrOriginal := mediafiles.LanguageRule{Wanted: []string{"it"}, OriginalOK: true}
	itWait := mediafiles.LanguageRule{Wanted: []string{"it"}, OriginalOK: true, WaitDays: 7}
	en := mediafiles.LanguageRule{Wanted: []string{"en"}}
	for _, c := range []struct {
		tag, original string
		rules         mediafiles.LanguageRule
		unsure, skip  bool // skip: refused with the Search setting on
	}{
		{"DUAL", "en", it, true, true},
		{"MULTi", "en", it, true, true},
		{"ITA", "en", it, false, false},
		{"ITA.ENG", "en", it, false, false},
		{"DUAL", "", it, true, true},
		{"", "", it, true, true},
		{"", "it", it, false, false}, // no word means the original language
		{"DUAL", "it", it, false, false},
		{"MULTi", "it", it, false, false},
		{"DUAL", "ja", en, false, false}, // the original and English
		{"MULTi", "ja", en, true, true},
		{"DUAL", "en", itOrFr, true, true},
		{"FRENCH", "en", itOrFr, false, false},
		{"DUAL", "en", itOrOriginal, false, false}, // the original is fine
		{"", "", itOrOriginal, false, false},
		{"DUAL", "en", itWait, true, false},
		{"DUAL", "en", mediafiles.LanguageRule{Wanted: []string{"sw"}}, true, false}, // names never show Swahili
		{"DUAL", "en", mediafiles.LanguageRule{OriginalOK: true}, false, false},
		{"DUAL", "en", mediafiles.LanguageRule{}, false, false},
		{"DUAL", "cn", mediafiles.LanguageRule{Wanted: []string{"zh"}}, false, false},
	} {
		p := releasename.Parse("Quiet.Harbour.2019."+c.tag+".1080p.WEB.H264-GROUP", releasename.Hints{})
		for _, strict := range []bool{false, true} {
			v := rulesAudioVerdict(c.rules, c.original, p, mediafiles.Verdict{Passed: true}, strict)
			if want := !(strict && c.skip); v.Passed != want || v.AudioUnsure != c.unsure {
				t.Errorf("%q original %q rules %+v strict %v: passed %v unsure %v, want %v %v", c.tag, c.original, c.rules, strict, v.Passed, v.AudioUnsure, want, c.unsure)
			}
		}
	}
}

// Whole search with names like the reported ones: rules that want Italian take
// ITA over a DUAL with better points, and skip the DUAL with the setting on.
func TestJudge_RulesLanguageBeatsDual(t *testing.T) {
	ctx := context.Background()
	rules := func(b *mediafiles.PickRulesBody) { b.Language = mediafiles.LanguageRule{Wanted: []string{"it"}} }
	check := func(t *testing.T, on bool, vs []mediafiles.Verdict) {
		t.Helper()
		if vs[0].Passed == on {
			t.Errorf("setting on %v: DUAL passed %v: %+v", on, vs[0].Passed, vs[0].Reasons)
		}
		if !vs[1].Passed || vs[1].Rank != 1 {
			t.Errorf("setting on %v: ITA passed %v rank %d, want first: %+v", on, vs[1].Passed, vs[1].Rank, vs[1].Reasons)
		}
	}
	for _, on := range []bool{false, true} {
		name := strconv.FormatBool(on)
		t.Run("movie "+name, func(t *testing.T) {
			f := seed(t, "http://127.0.0.1:1/api")
			setSetting(t, f, SettingNameShowsAudio, name)
			sr := &Searcher{Store: f.s}
			c, err := sr.loadSlot(ctx, f.slotID)
			if err != nil {
				t.Fatal(err)
			}
			rules(&c.pr.Body)
			var all []found
			for _, n := range []string{"Dune.Part.Two.2024.1080p.DUAL.BluRay.x264.EAC3.5.1-HdT", "Dune.Part.Two.2024.1080p.ITA-ENG.WEB.x265.AAC-V3SP4EV3R"} {
				all = append(all, found{src: domain.Source{ID: f.srcID}, item: Item{Title: n, Protocol: "torrent"}})
			}
			_, vs, err := sr.judgeAll(ctx, c, all, true, true, false)
			if err != nil {
				t.Fatal(err)
			}
			check(t, on, vs)
		})
		t.Run("show "+name, func(t *testing.T) {
			f := seedShow(t, "http://127.0.0.1:1/api", nil)
			setSetting(t, f.fixture, SettingNameShowsAudio, name)
			sr := &Searcher{Store: f.s}
			set, err := sr.loadShow(ctx, mustTitle(t, f), mustVersion(t, f))
			if err != nil {
				t.Fatal(err)
			}
			rules(&set.pr.Body)
			set.target[f.slots["S01E01"]] = true
			var all []found
			for _, n := range []string{"Copper.Valley.S01E01.DUAL.1080p.WEB.H264-OXBOW", "Copper.Valley.S01E01.ITA.720p.HDTV.x264-OXBOW"} {
				all = append(all, found{src: domain.Source{ID: f.srcID}, item: Item{Title: n, Size: 900 << 20, Protocol: "torrent", Published: time.Now().Add(-time.Hour)}})
			}
			_, vs, err := sr.judgeShow(ctx, set, all, true, true, sr.showRules(ctx))
			if err != nil {
				t.Fatal(err)
			}
			check(t, on, vs)
		})
	}
}

// A file in place that holds a wanted language is not replaced by a higher DUAL
// that shows none; one that lacks it still is, and so is one in ITA by a better ITA.
func TestJudge_DualNeverReplacesTheWantedLanguage(t *testing.T) {
	ctx := context.Background()
	const dual, ita = "Dune.Part.Two.2024.DUAL.1080p.WEB.H264-NEW", "Dune.Part.Two.2024.ITA.1080p.WEB.H264-NEW"
	for _, c := range []struct {
		name, tracks, release string
		original              bool
		passed                bool
	}{
		{"DUAL over Italian", `["it","en"]`, dual, false, false},
		{"ITA over Italian", `["it","en"]`, ita, false, true},
		{"ITA over English", `["en"]`, ita, false, true},
		{"DUAL over English", `["en"]`, dual, false, true},
		{"DUAL over Italian, original fine", `["it","en"]`, dual, true, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := seed(t, "http://127.0.0.1:1/api")
			c0, err := (&Searcher{Store: f.s}).loadSlot(ctx, f.slotID)
			if err != nil {
				t.Fatal(err)
			}
			exec(t, f, `UPDATE pick_rules SET body = json_set(body, '$.language', json(?))`, `{"wanted":["it"],"original_ok":`+strconv.FormatBool(c.original)+`}`)
			exec(t, f, `INSERT INTO files (slot_ids, version_id, relative_path, size, added_at, quality, languages, media_info, origin, placed_by, role, state, created_at, updated_at, created_by, updated_by, release_name)
				VALUES ('[]', ?, 'old.mkv', 900000000, '2020-01-01T00:00:00Z', '{}', '[]', json_object('audio_languages', json(?), 'audio_unknown', json('false')), 'imported', 'move', 'main', 'present', '2020-01-01T00:00:00Z', '2020-01-01T00:00:00Z', ?, ?, 'Dune.Part.Two.2024.ITA.720p.HDTV.x264-OLD')`,
				c0.ver.ID, c.tracks, actorText(domain.System), actorText(domain.System))
			exec(t, f, `UPDATE slots SET state = 'better_wanted', file_id = (SELECT max(id) FROM files) WHERE id = ?`, f.slotID)
			sr := &Searcher{Store: f.s}
			sl, err := sr.loadSlot(ctx, f.slotID)
			if err != nil {
				t.Fatal(err)
			}
			_, vs, err := sr.judgeAll(ctx, sl, []found{{src: domain.Source{ID: f.srcID}, item: Item{Title: c.release, Protocol: "torrent"}}}, true, true, false)
			if err != nil {
				t.Fatal(err)
			}
			if vs[0].Passed != c.passed {
				t.Errorf("passed %v, want %v: %+v", vs[0].Passed, c.passed, vs[0].Reasons)
			}
		})
	}
}

// A pack picked by hand is read with the languages its Source sent, as when it was judged.
func TestAsJudged_KeepsTheSourceLanguages(t *testing.T) {
	const name = "Copper.Valley.S01.DUAL.1080p.WEB.H264-OXBOW"
	it := mediafiles.LanguageRule{Wanted: []string{"it"}}
	bare := releasename.Parse(name, releasename.Hints{Show: true})
	stored := toMap(toMap(parseItem(Item{Title: name, Languages: []string{"it", "en"}}, releasename.Hints{Show: true})))
	if p := asJudged(bare, stored); !it.NameShows(p, "en") {
		t.Errorf("languages %v, want the Source's Italian", p.Languages)
	}
	if p := asJudged(bare, nil); it.NameShows(p, "en") {
		t.Errorf("languages %v from nowhere", p.Languages)
	}
}

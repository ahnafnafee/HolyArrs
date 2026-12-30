package sources

import (
	"slices"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func TestParseItemsReadsSourceLanguages(t *testing.T) {
	body := []byte(`<rss xmlns:torznab="http://torznab.com/schemas/2015/feed"><channel>
<item><title>Movie.2019.1080p.BluRay.x264.ENG-GRP</title><link>http://x/1</link>
<torznab:attr name="language" value="French"/><torznab:attr name="language" value="German"/><torznab:attr name="language" value="Klingon"/></item>
<item><title>Movie.2019.1080p.WEB-GRP</title><link>http://x/2</link>
<newznab:attr xmlns:newznab="http://www.newznab.com/DTD/2010/feeds/attributes/" name="language" value="Spanish, English"/></item>
<item><title>Movie.2019.1080p.WEB-GRP</title><link>http://x/3</link><language>Italian</language></item>
<item><title>Movie.2019.FRENCH.1080p.WEB-GRP</title><link>http://x/4</link></item>
</channel></rss>`)
	items, err := parseItems(body, "torrent")
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"fr", "de"}, {"es", "en"}, {"it"}, nil}
	for i, w := range want {
		if !slices.Equal(items[i].Languages, w) {
			t.Errorf("item %d languages = %v, want %v", i, items[i].Languages, w)
		}
	}
	if got := parseItem(items[0], releasename.Hints{}).Languages; !slices.Equal(got, []string{"en"}) {
		t.Errorf("a language the name shows should win over the Source's, got %v", got)
	}
	if got := parseItem(items[3], releasename.Hints{}).Languages; !slices.Equal(got, []string{"fr"}) {
		t.Errorf("no Source languages should keep the name's, got %v", got)
	}
}

// Indexers write one value several ways (#1789); subtitles are never read.
func TestAddLanguagesListFormats(t *testing.T) {
	for _, v := range []string{"English - Spanish", "English / Spanish", "English | Spanish", "English; Spanish", "English + Spanish", "eng,spa", "en-US, es-ES"} {
		if got := addLanguages(nil, v); !slices.Equal(got, []string{"en", "es"}) {
			t.Errorf("%q = %v, want [en es]", v, got)
		}
	}
	for _, v := range []string{"English (Subs: French/Spanish/German)", "English (Original) / Spanish (Subs: French)"} {
		if got := addLanguages(nil, v); slices.Contains(got, "fr") || slices.Contains(got, "de") || !slices.Contains(got, "en") {
			t.Errorf("%q = %v, bracketed subtitles must not count", v, got)
		}
	}
	for _, v := range []string{"", "und", "mul", "Unknown", "Dual Audio"} {
		if got := addLanguages(nil, v); len(got) != 0 {
			t.Errorf("%q = %v, want none", v, got)
		}
	}
}

// A MULTi whose Source lists its audio holds those languages only (#1789).
func TestListedMultiIsKnown(t *testing.T) {
	name := "Movie.2019.MULTi.1080p.WEB-GRP"
	if p := parseItem(Item{Title: name, Languages: []string{"en", "es"}}, releasename.Hints{}); !p.Has("multi_known") {
		t.Errorf("listed languages should settle MULTi: %v", p.Flags)
	}
	if p := parseItem(Item{Title: name, Languages: []string{"en"}}, releasename.Hints{}); p.Has("multi_known") {
		t.Errorf("one language does not describe a MULTi: %v", p.Flags)
	}
}

// The reporter's cases (#1789): German wanted, original (English) off.
// Listed audio decides a MULTi; subtitles never count; no audio info is no match.
func TestIssue1789Cases(t *testing.T) {
	title := mediafiles.TitleRef{ID: 1, Name: "Dune", Year: 2021, Kind: "movie", OriginalLanguage: "en"}
	rules := mediafiles.GoodEveryday()
	rules.Language = mediafiles.LanguageRule{Wanted: []string{"de"}}
	out := time.Now().Add(-48 * time.Hour)
	for _, c := range []struct {
		lang string
		ok   bool
	}{
		{"German, English", true},
		{"English / Spanish", false},
		{"English (Subs: German)", false},
		{"", false},
	} {
		it := Item{Title: "Dune.2021.MULTi.1080p.WEB-DL.x264-GRP", Languages: addLanguages(nil, c.lang)}
		p := parseItem(it, releasename.Hints{})
		v := mediafiles.Judge(mediafiles.ReleaseFacts{Name: it.Title, Parse: p, Size: 4 << 30, PublishedAt: out},
			mediafiles.SlotSet{Match: mediafiles.Match{Title: &title, Conf: releasename.Sure, Detail: "t"}, SlotIDs: []int64{1}, RuntimeMinutes: 155, Out: true, OutSince: &out}, rules)
		if (v.Outcome != "refused") != c.ok {
			t.Errorf("%q: %s %+v", c.lang, v.Outcome, v.Reasons)
		}
	}
}

// The name's language wins; the Source's fill in where the name can't say (#2161).
func TestNameLanguageBeatsSource(t *testing.T) {
	src := []string{"en", "pl"}
	for _, c := range []struct {
		name string
		want []string
	}{
		{"Title.2017.POLISH.1080p.WEB.H264-GROUP", []string{"pl"}},
		{"Title.2017.POLISH.MULTi-Subs.1080p.WEB.H264-GROUP", []string{"pl"}},
		{"Doctor.Strange.in.the.Multiverse.of.Madness.2022.POLISH.Multi-Subs.1080p.WEB-GRP", []string{"pl"}},
		{"Title.2017.POLISH.Multi.Subtitles.1080p.WEB-GRP", []string{"pl"}},
		{"Title_2017_POLISH_Multi_Subs_1080p_WEB-GRP", []string{"pl"}},
		{"Title.2017.1080p.WEB.H264-GROUP", src},
		{"Title.2017.MULTi.VFF.1080p.Multi-Subs.WEB-GRP", src},
		{"Title.2017.POLISH.MULTi.1080p.WEB.H264-GROUP", src},
		{"Title.2017.POLISH.DUAL.1080p.WEB.H264-GROUP", src},
		{"Title.2017.German.DL.1080p.WEB.H264-GROUP", src},
		{"Title.2017.POLISH.ORiGiNAL.1080p.WEB.H264-GROUP", src},
	} {
		got := parseItem(Item{Title: c.name, Languages: src}, releasename.Hints{}).Languages
		if !slices.Equal(got, c.want) {
			t.Errorf("%s = %v, want %v", c.name, got, c.want)
		}
	}
	// A Source setting for unnamed releases is not something the name shows.
	got := parseItem(Item{Title: "Title.2017.1080p.WEB-GRP", Languages: src}, releasename.Hints{NoLanguage: []string{"de"}}).Languages
	if !slices.Equal(got, src) {
		t.Errorf("Source languages should beat the no-language setting, got %v", got)
	}
}

// A language word that is part of the title or episode title is not audio,
// so the Source's languages still apply (#2161).
func TestTitleWordKeepsSourceLanguages(t *testing.T) {
	for _, c := range []struct {
		name     string
		title    mediafiles.TitleRef
		episodes []string
	}{
		{"The.Italian.Job.1080p.BluRay.x264-GRP", mediafiles.TitleRef{ID: 1, Name: "The Italian Job", Kind: "movie", OriginalLanguage: "en"}, nil},
		{"Show.S01E01.The.German.Job.1080p.WEB-GRP", mediafiles.TitleRef{ID: 1, Name: "Show", Kind: "show", OriginalLanguage: "en"}, []string{"The German Job"}},
	} {
		p := parseItem(Item{Title: c.name, Languages: []string{"en"}}, releasename.Hints{Show: c.title.Kind == "show"})
		rules := mediafiles.GoodEveryday()
		rules.Language = mediafiles.LanguageRule{OriginalOK: true}
		v := mediafiles.Judge(mediafiles.ReleaseFacts{Name: c.name, Parse: p, Size: 4 << 30},
			mediafiles.SlotSet{Match: mediafiles.Match{Title: &c.title, Conf: releasename.Sure}, EpisodeTitles: c.episodes, SlotIDs: []int64{1}, Out: true}, rules)
		for _, r := range v.Reasons {
			if r.Rule == "language" && r.Effect == "fail" {
				t.Errorf("%s: %+v", c.name, r)
			}
		}
	}
}

// Languages read from the file's own report (UNIT3D) are facts, so they win
// over the name, also when a stored Release is judged again (#2161).
func TestFileReportLanguagesBeatName(t *testing.T) {
	it := Item{Title: "Title.2017.POLISH.1080p.WEB-GRP", Languages: []string{"en", "pl"}, AudioListed: true}
	p := parseItem(it, releasename.Hints{})
	if !slices.Equal(p.Languages, it.Languages) {
		t.Fatalf("got %v, want the file's %v", p.Languages, it.Languages)
	}
	again := Item{Title: it.Title}
	// As a version before this one stored it: the list, nothing on where it came from.
	again.readStored(toMap(map[string]any{"source_languages": it.Languages}), domain.Source{Extra: map[string]string{extraSiteKind: siteUnit3D}})
	if q := parseItem(again, releasename.Hints{}); !slices.Equal(q.Languages, it.Languages) {
		t.Errorf("judged again: %v, want %v", q.Languages, it.Languages)
	}
	// A tag only a person filled in stays a tag when judged again.
	tag := Item{Title: it.Title, Languages: it.Languages}
	again = Item{Title: it.Title}
	again.readStored(toMap(toMap(parseItem(tag, releasename.Hints{}))), domain.Source{})
	if q := parseItem(again, releasename.Hints{}); !slices.Equal(again.Languages, it.Languages) || !slices.Equal(q.Languages, []string{"pl"}) {
		t.Errorf("stored tag %v read %v, want pl", again.Languages, q.Languages)
	}
}

// A title word is not audio for a Version's languages either (#2161).
func TestTitleWordVersionAudio(t *testing.T) {
	en := "en"
	ti := mediafiles.Title{ID: 1, Name: "The Italian Job", Kind: "movie", OriginalLanguage: &en}
	ref := mediafiles.TitleRef{ID: 1, Name: ti.Name, Kind: "movie", OriginalLanguage: en}
	for _, c := range []struct {
		name   string
		source []string
		need   string
		ok     bool
	}{
		{"The.Italian.Job.1080p.BluRay.x264-GRP", []string{"en"}, "en", true},
		{"The.Italian.Job.1080p.BluRay.x264-GRP", nil, "en", true},
		{"The.Italian.Job.1080p.BluRay.x264-GRP", []string{"it"}, "en", false}, // the Source itself says Italian
		{"The.Italian.Job.1080p.BluRay.x264-GRP", []string{"it"}, "it", true},
		{"The.Italian.Job.1080p.BluRay.x264-GRP", nil, "it", false},
		{"The.Italian.Job.1080p.BluRay.x264-GRP", []string{"en", "it"}, "it", true},
		{"The.Italian.Job.2003.POLISH.1080p.BluRay.x264-GRP", []string{"en", "pl"}, "en", false},
	} {
		rel := mediafiles.ReleaseFacts{Name: c.name, Parse: parseItem(Item{Title: c.name, Languages: c.source}, releasename.Hints{})}
		rel.Parse.Languages = mediafiles.AudioNamed(rel, mediafiles.SlotSet{Match: mediafiles.Match{Title: &ref}})
		v := copyChoiceVerdict(ti, mediafiles.Version{AudioLanguages: []string{c.need}}, mediafiles.LanguageRule{}, "", rel, mediafiles.Verdict{Passed: true, Outcome: "chosen"}, false)
		if v.Passed != c.ok {
			t.Errorf("%s from %v needing %s: passed %v (%v)", c.name, c.source, c.need, v.Passed, v.Reasons)
		}
	}
}

// The reporter's rule, through the judge: English original, nothing else wanted (#2161).
func TestIssue2161Verdicts(t *testing.T) {
	title := mediafiles.TitleRef{ID: 1, Name: "Title", Year: 2017, Kind: "movie", OriginalLanguage: "en"}
	rules := mediafiles.GoodEveryday()
	rules.Language = mediafiles.LanguageRule{OriginalOK: true}
	for _, c := range []struct {
		name   string
		source []string
		ok     bool
	}{
		{"Title.2017.POLISH.1080p.WEB.H264-GROUP", []string{"en", "pl"}, false},
		{"Title 2017 POLISH 1080p WEB H264-GROUP", nil, false},
		{"Title.2017.POLISH.MULTi-Subs.1080p.WEB.H264-GROUP", []string{"en", "pl"}, false},
		{"Title.2017.POLISH.MULTi.1080p.WEB.H264-GROUP", []string{"en", "pl"}, true},
		{"Title.2017.POLISH.MULTi.1080p.WEB.H264-GROUP", nil, true},
		{"Title.2017.1080p.WEB.H264-GROUP", []string{"en"}, true},
		{"Title.2017.1080p.WEB.H264-GROUP", []string{"pl"}, false},
	} {
		p := parseItem(Item{Title: c.name, Languages: c.source}, releasename.Hints{})
		v := mediafiles.Judge(mediafiles.ReleaseFacts{Name: c.name, Parse: p, Size: 4 << 30},
			mediafiles.SlotSet{Match: mediafiles.Match{Title: &title, Conf: releasename.Sure}, SlotIDs: []int64{1}, Out: true}, rules)
		refused := slices.ContainsFunc(v.Reasons, func(r mediafiles.Reason) bool { return r.Rule == "language" && r.Effect == "fail" })
		if refused == c.ok {
			t.Errorf("%s tagged %v: %+v", c.name, c.source, v.Reasons)
		}
	}
}

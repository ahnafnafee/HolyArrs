package sources

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// addNamesake adds another show, with nothing wanted, to the Library.
func addNamesake(t *testing.T, f showFix, name string, year int) {
	t.Helper()
	if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := database.Insert(tx, "titles", &mediafiles.Title{Kind: "show", GateDriver: "none", Name: name, SortName: strings.ToLower(name), Year: &year,
			Aliases: []string{}, SourceIDs: map[string]string{"tvdb": "777"}, MetadataSource: "tvmaze", EpisodeOrder: ptr("aired"), NewPartsPolicy: "all", ReleaseGate: "released",
			MusicTypes: []string{}, WhyAdded: "by_hand", Artwork: []string{}, Status: "ended", State: "active"}, domain.System)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// Two shows of the Library with one name: a release with no year is
// not taken for the one searched, by a season or an episode search, and
// stays for a person to pick.
func TestSearchLeavesNamesakeReleaseToAPerson(t *testing.T) {
	const pack, one = "Copper.Valley.S01.1080p.WEB-DL.H.264-QUILL", "Copper.Valley.S01E02.1080p.WEB-DL.H.264-QUILL"
	for _, c := range []struct {
		other string
		year  int
		name  string
		taken bool
	}{
		{"Copper Valley", 2001, pack, false},
		{"Copper Valley (2001)", 2001, pack, false},
		{"Copper Valley", 2001, "Copper.Valley.2015.S01.1080p.WEB-DL.H.264-QUILL", true},
		{"Copper Valley", 2999, pack, true}, // posted before the other began
		{"Copper Hills", 2001, pack, true},
	} {
		f, sr, rel := seasonSearchRel(t, c.name, func(f showFix) { addNamesake(t, f, c.other, c.year) })
		if got := !RefusedByRules(rel); got != c.taken {
			t.Errorf("%s with %s (%d): matched %v, reasons %v", c.name, c.other, c.year, rel.MatchedSlotIDs, rel.Verdict)
		}
		if c.taken {
			continue
		}
		var nf *NeedsForceError
		if _, err := sr.Choose(context.Background(), rel.ID, 0, false, domain.System); !errors.As(err, &nf) || !strings.Contains(strings.Join(nf.Reasons, " "), "2 shows are called") {
			t.Errorf("%s without force: %v", c.name, err)
		}
		if ch, err := sr.Choose(context.Background(), rel.ID, 0, true, domain.System); err != nil || !ch.Forced || f.state(t, "S01E02") != mediafiles.SlotChosen {
			t.Errorf("%s forced: %+v %v", c.name, ch, err)
		}
	}

	ts := &tvServer{answer: func(url.Values) []string { return []string{one} }}
	f := seedShow(t, ts.start(t), nil)
	addNamesake(t, f, "Copper Valley", 2001)
	runKind(t, f.fixture, &Searcher{Store: f.s}, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S01E02"]}, nil)
	if st := f.state(t, "S01E02"); st == mediafiles.SlotChosen {
		t.Error("an episode search took a release that may be the other show's")
	}

	// A person picking by hand still reads that a release holds another episode.
	set, err := (&Searcher{Store: f.s}).loadShow(context.Background(), mustTitle(t, f), mustVersion(t, f))
	if err != nil {
		t.Fatal(err)
	}
	set.target[f.slots["S01E02"]], set.single = true, true
	sr := &Searcher{Store: f.s}
	_, vs, err := sr.judgeShow(context.Background(), set, []found{{item: Item{Title: "Copper.Valley.S01E03.1080p.WEB-DL.H.264-QUILL", Size: 1200 << 20, Protocol: "torrent"}}}, true, false, sr.showRules(context.Background()))
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range []string{"not_asked", "namesake"} {
		if !slices.ContainsFunc(vs[0].Reasons, func(r mediafiles.Reason) bool { return r.Rule == rule && r.Effect == "fail" }) {
			t.Errorf("no %s among %+v", rule, vs[0].Reasons)
		}
	}
}

// The Source's id settles it, also when the release is judged again without it.
func TestNamesakeSettledByID(t *testing.T) {
	f := seedShow(t, (&tvServer{answer: func(url.Values) []string { return nil }}).start(t), nil)
	addNamesake(t, f, "Copper Valley", 2001)
	ctx, sr := context.Background(), &Searcher{Store: f.s}
	set, err := sr.loadShow(ctx, mustTitle(t, f), mustVersion(t, f))
	if err != nil {
		t.Fatal(err)
	}
	set.target[f.slots["S01E02"]] = true
	item := Item{Title: "Copper.Valley.S01E02.1080p.WEB-DL.H.264-QUILL", Size: 1200 << 20, Protocol: "torrent", Seeders: ptr(50)}
	with := item
	with.TVDB = 4242
	_, vs, err := sr.judgeShow(ctx, set, []found{{item: item}, {item: with}, {item: item, byID: true}}, true, false, sr.showRules(ctx))
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []bool{false, true, true} {
		if got := !slices.ContainsFunc(vs[i].Reasons, func(r mediafiles.Reason) bool { return r.Rule == "namesake" }); got != want {
			t.Errorf("release %d matched %v, want %v: %+v", i, got, want, vs[i].Reasons)
		}
	}
	if !slices.ContainsFunc(vs[1].Reasons, func(r mediafiles.Reason) bool { return r.Rule == sourceIDRule && r.Effect == "pass" }) {
		t.Errorf("the id is not kept with the release: %+v", vs[1].Reasons)
	}
}

// A release read by a season's name is the other show's as well when that has
// such a season too.
func TestNamesakeBySeasonName(t *testing.T) {
	const name = "Copper.Valley.Kyoto.Arc.05.1080p.WEB-DL.H.264-QUILL"
	for other, shared := range map[string]bool{"Kyoto Arc": true, "Tokyo Arc": false} {
		f := seedShow(t, (&tvServer{answer: func(url.Values) []string { return nil }}).start(t), nil)
		addNamesake(t, f, "Copper Valley", 2001)
		exec(t, f.fixture, "UPDATE parts SET name = 'Kyoto Arc' WHERE id = ?", f.parts[2])
		exec(t, f.fixture, `INSERT INTO parts (title_id, kind, number, name, keep_up_to_date, source_ids, pressings, created_at, created_by, updated_at, updated_by)
			SELECT id, 'season', 1, ?, 0, '{}', '[]', created_at, created_by, updated_at, updated_by FROM titles WHERE name = 'Copper Valley' AND year = 2001`, other)
		sr := &Searcher{Store: f.s}
		set, err := sr.loadShow(context.Background(), mustTitle(t, f), mustVersion(t, f))
		if err != nil {
			t.Fatal(err)
		}
		p := parseItem(Item{Title: name}, releasename.Hints{Show: true}, set.ref())
		if got := sr.namesakes(context.Background(), set.ref())(found{item: Item{Title: name, Published: time.Now()}}, p, false).why != ""; got != shared {
			t.Errorf("other show with a season %q: %v, want %v", other, got, shared)
		}
	}
}

// "Rising-09" and "Rising - 09" are both the other show's as well.
func TestNamesakeGluedNumber(t *testing.T) {
	f := seedShow(t, (&tvServer{answer: func(url.Values) []string { return nil }}).start(t), nil)
	addNamesake(t, f, "Copper Valley Rising", 2001)
	exec(t, f.fixture, `UPDATE titles SET aliases = '["Copper Valley Rising"]' WHERE id = ?`, f.titleID)
	exec(t, f.fixture, "UPDATE parts SET name = 'Rising' WHERE id = ?", f.parts[2])
	sr := &Searcher{Store: f.s}
	set, err := sr.loadShow(context.Background(), mustTitle(t, f), mustVersion(t, f))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"[Grp] Copper Valley Rising-09 [1080p]", "[Grp] Copper Valley Rising - 09 [1080p]"} {
		p := parseItem(Item{Title: name}, releasename.Hints{Show: true}, set.ref())
		if sr.namesakes(context.Background(), set.ref())(found{item: Item{Title: name, Published: time.Now()}}, p, false).why == "" {
			t.Errorf("%s: taken as surely this show's", name)
		}
	}
}

// A name a person gave the season is searched for and read as that season.
func TestSearchSeasonByAddedName(t *testing.T) {
	const rel = "Copper.Valley.Big.Bang.Mission.01-03.1080p.WEB-DL.H.264-QUILL"
	ts := &tvServer{answer: func(q url.Values) []string {
		if q.Get("q") == "Copper Valley Big Bang Mission" {
			return []string{rel}
		}
		return nil
	}}
	f := seedShow(t, ts.start(t), nil)
	exec(t, f.fixture, `UPDATE titles SET name = 'Copper Valley: The Animation', aliases = '["Copper Valley", "CPVY"]' WHERE id = ?`, f.titleID)
	exec(t, f.fixture, `UPDATE parts SET name = 'Copper Valley The Animation: Rising', other_names = '[{"name":"Big Bang Mission"}]' WHERE id = ?`, f.parts[1])
	runKind(t, f.fixture, &Searcher{Store: f.s}, jobs.KindSearchSeason, &domain.Subject{Type: "part", ID: f.parts[1]}, map[string]any{"version_id": f.verID, "bulk": true})
	if asked := askedFor(ts); !slices.Contains(asked, "Copper Valley Rising") || !slices.Contains(asked, "Copper Valley Big Bang Mission") {
		t.Fatalf("asked for %q", asked)
	}
	if r := relByName(t, f.fixture, rel); r.State != "chosen" || len(r.MatchedSlotIDs) != 3 {
		t.Errorf("release %s with slots %v, reasons %v", r.State, r.MatchedSlotIDs, reasonCodes(r))
	}
}

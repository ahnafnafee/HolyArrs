package sources

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// protectSlotCopy gives the Slot a protected file and returns its ID.
func protectSlotCopy(t *testing.T, f fixture, slotID, versionID int64) int64 {
	t.Helper()
	var fileID int64
	err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		fl := &mediafiles.File{Protected: true, SlotIDs: []int64{slotID}, VersionID: versionID, RelativePath: "protected.mkv",
			Size: 1, AddedAt: time.Now(), Languages: []string{}, MediaInfo: map[string]any{}, Origin: "imported", PlacedBy: "move", Role: "main", State: "present"}
		if _, err := database.Insert(tx, "files", fl, domain.System); err != nil {
			return err
		}
		fileID = fl.ID
		_, err := tx.Exec("UPDATE slots SET file_id = ?, state = ? WHERE id = ?", fl.ID, mediafiles.SlotBetterWanted, slotID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return fileID
}

func TestChoose_CannotForceProtectedCopy(t *testing.T) {
	f := seed(t, "http://127.0.0.1:1/api")
	var versionID int64
	if err := f.s.Read().QueryRow("SELECT version_id FROM slots WHERE id = ?", f.slotID).Scan(&versionID); err != nil {
		t.Fatal(err)
	}
	protectSlotCopy(t, f, f.slotID, versionID)
	releaseID := addRelease(t, f, "Dune.Part.Two.2024.2160p.WEB.H265-GROUP", "refused")

	_, err := (&Searcher{Store: f.s}).Choose(context.Background(), releaseID, f.slotID, true, domain.System)
	if !errors.Is(err, ErrBusy) || !strings.Contains(err.Error(), "protected") {
		t.Fatalf("forced protected choice: %v", err)
	}
	if got := slotState(t, f).State; got != mediafiles.SlotBetterWanted {
		t.Fatalf("slot moved to %s", got)
	}
}

func TestChoose_AutomaticRechecksProtectionInsideWrite(t *testing.T) {
	f := seed(t, "http://127.0.0.1:1/api")
	releaseID := addRelease(t, f, "Dune.Part.Two.2024.2160p.WEB.H265-GROUP", "judged")
	var versionID int64
	if err := f.s.Read().QueryRow("SELECT version_id FROM slots WHERE id = ?", f.slotID).Scan(&versionID); err != nil {
		t.Fatal(err)
	}
	protectSlotCopy(t, f, f.slotID, versionID)

	err := (&Searcher{Store: f.s}).settleChosen(context.Background(), f.slotID, releaseID, "new copy", domain.System)
	if !errors.Is(err, ErrBusy) || !strings.Contains(err.Error(), "protected") {
		t.Fatalf("stale automatic choice: %v", err)
	}
	var state string
	if err := f.s.Read().QueryRow("SELECT state FROM releases WHERE id = ?", releaseID).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state == "chosen" {
		t.Fatal("protected Slot accepted the stale automatic choice")
	}
}

func TestChoose_MovieEditionConstrainsEachVersion(t *testing.T) {
	f := seed(t, "http://127.0.0.1:1/api")
	c, err := (&Searcher{Store: f.s}).loadSlot(context.Background(), f.slotID)
	if err != nil {
		t.Fatal(err)
	}
	all := []found{
		{src: domain.Source{ID: f.srcID}, item: Item{Title: "Dune.Part.Two.2024.Directors.Cut.1080p.WEB.H264-GROUP", Protocol: "torrent"}},
		{src: domain.Source{ID: f.srcID}, item: Item{Title: "Dune.Part.Two.2024.Theatrical.Cut.1080p.WEB.H264-GROUP", Protocol: "torrent"}},
		{src: domain.Source{ID: f.srcID}, item: Item{Title: "Dune.Part.Two.2024.1080p.WEB.H264-GROUP", Protocol: "torrent"}},
		{src: domain.Source{ID: f.srcID}, item: Item{Title: "Dune.Part.Two.2024.Directors.Cut.Extended.1080p.WEB.H264-GROUP", Protocol: "torrent"}},
	}
	c.ver.Edition = "Director's Cut"
	_, verdicts, err := (&Searcher{Store: f.s}).judgeAll(context.Background(), c, all, true, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if !verdicts[0].Passed || verdicts[1].Passed || verdicts[2].Passed || verdicts[3].Passed {
		t.Fatalf("director version verdicts: %+v", verdicts)
	}
	for i, word := range []string{"", "does not match", "unknown", "ambiguous"} {
		if word != "" && !verdictHas(verdicts[i], word) {
			t.Errorf("verdict %d lacks %q: %+v", i, word, verdicts[i].Reasons)
		}
	}

	c.ver.Edition = "Theatrical"
	_, verdicts, err = (&Searcher{Store: f.s}).judgeAll(context.Background(), c, all[:2], true, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if verdicts[0].Passed || !verdicts[1].Passed {
		t.Fatalf("theatrical version verdicts: %+v", verdicts)
	}
	c.ver.Edition = ""
	_, verdicts, err = (&Searcher{Store: f.s}).judgeAll(context.Background(), c, all[2:3], true, true, false)
	if err != nil || !verdicts[0].Passed {
		t.Fatalf("unconstrained version changed quality-only behavior: %+v %v", verdicts, err)
	}

	c.ver.Edition = "Directors Cut Extended"
	_, verdicts, err = (&Searcher{Store: f.s}).judgeAll(context.Background(), c, all[3:4], true, true, false)
	if err != nil || verdicts[0].Passed || !verdictHas(verdicts[0], "ambiguous") {
		t.Fatalf("joined ambiguous edition was accepted: %+v %v", verdicts, err)
	}
}

func TestChoose_ExistingCopyEditionConstrainsUpgrade(t *testing.T) {
	f := seed(t, "http://127.0.0.1:1/api")
	var versionID int64
	if err := f.s.Read().QueryRow("SELECT version_id FROM slots WHERE id = ?", f.slotID).Scan(&versionID); err != nil {
		t.Fatal(err)
	}
	err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		fl := &mediafiles.File{
			SlotIDs:      []int64{f.slotID},
			VersionID:    versionID,
			RelativePath: "Dune.Part.Two.2024.720p.WEB.H264-OLD.mkv",
			Size:         1,
			AddedAt:      time.Now(),
			Languages:    []string{},
			MediaInfo:    map[string]any{"edition": "IMAX"},
			Origin:       "imported",
			PlacedBy:     "move",
			Role:         "main",
			State:        "present",
		}
		if _, err := database.Insert(tx, "files", fl, domain.System); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE slots SET file_id = ?, state = ? WHERE id = ?", fl.ID, mediafiles.SlotBetterWanted, f.slotID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	c, err := (&Searcher{Store: f.s}).loadSlot(context.Background(), f.slotID)
	if err != nil {
		t.Fatal(err)
	}
	if c.ver.Edition != "" || c.cur == nil || c.cur.Edition != "IMAX" {
		t.Fatalf("unexpected slot edition state: ver=%q cur=%+v", c.ver.Edition, c.cur)
	}

	all := []found{
		{src: domain.Source{ID: f.srcID}, item: Item{Title: "Dune.Part.Two.2024.IMAX.1080p.WEB.H264-GROUP", Protocol: "torrent"}},
		{src: domain.Source{ID: f.srcID}, item: Item{Title: "Dune.Part.Two.2024.Extended.1080p.WEB.H264-GROUP", Protocol: "torrent"}},
		{src: domain.Source{ID: f.srcID}, item: Item{Title: "Dune.Part.Two.2024.IMAX.Extended.1080p.WEB.H264-GROUP", Protocol: "torrent"}},
		{src: domain.Source{ID: f.srcID}, item: Item{Title: "Dune.Part.Two.2024.1080p.WEB.H264-GROUP", Protocol: "torrent"}},
	}
	_, verdicts, err := (&Searcher{Store: f.s}).judgeAll(context.Background(), c, all, true, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if !verdicts[0].Passed || verdicts[1].Passed || verdicts[2].Passed || verdicts[3].Passed {
		t.Fatalf("existing-copy edition verdicts: %+v", verdicts)
	}
	for i, want := range [][]string{
		{"matches the copy in place"},
		{"does not match", "the copy in place"},
		{"ambiguous", "the copy in place"},
		{"unknown", "the copy in place"},
	} {
		for _, word := range want {
			if !verdictHas(verdicts[i], word) {
				t.Errorf("verdict %d lacks %q: %+v", i, word, verdicts[i].Reasons)
			}
		}
	}
}

// verdictHas reports whether any reason detail contains the word.
func verdictHas(v mediafiles.Verdict, word string) bool {
	for _, reason := range v.Reasons {
		if strings.Contains(reason.Detail, word) {
			return true
		}
	}
	return false
}

func TestChoose_ShowPackLeavesProtectedEpisode(t *testing.T) {
	ts := &tvServer{answer: func(_ url.Values) []string { return []string{"Copper.Valley.S01.720p.HDTV.x264-OXBOW"} }}
	f := seedShow(t, ts.start(t), nil)
	addFile(t, f, f.slots["S01E02"], "protected-episode")
	exec(t, f.fixture, `UPDATE files SET protected = 1 WHERE id = (SELECT file_id FROM slots WHERE id = ?)`, f.slots["S01E02"])
	exec(t, f.fixture, `UPDATE slots SET state = ? WHERE id = ?`, mediafiles.SlotInLibrary, f.slots["S01E02"])
	sr := &Searcher{Store: f.s}
	runKind(t, f.fixture, sr, jobs.KindSearchSeason, &domain.Subject{Type: "part", ID: f.parts[1]}, map[string]any{"version_id": f.verID, "choose": false, "by_hand": true})
	pack := relByName(t, f.fixture, "Copper.Valley.S01.720p.HDTV.x264-OXBOW")

	choice, err := sr.Choose(context.Background(), pack.ID, 0, false, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if len(choice.SlotIDs) != 2 || !strings.Contains(strings.Join(choice.Warnings, " "), "protected") {
		t.Fatalf("choice did not leave out protected episode: %+v", choice)
	}
	if got := f.state(t, "S01E02"); got != mediafiles.SlotInLibrary {
		t.Fatalf("protected episode moved to %s", got)
	}
	var protected bool
	if err := f.s.Read().QueryRow(`SELECT f.protected FROM files f JOIN slots s ON s.file_id = f.id WHERE s.id = ?`, f.slots["S01E02"]).Scan(&protected); err != nil || !protected {
		t.Fatalf("protected file detached or changed: protected=%v err=%v", protected, err)
	}
}

// TestCopyChoiceEditionVersionAndCopy checks the Version's edition and the
// copy in place's edition together, as the importer does at an upgrade.
func TestCopyChoiceEditionVersionAndCopy(t *testing.T) {
	movie := mediafiles.Title{Kind: "movie"}
	for _, c := range []struct {
		name, kind, ver, copy, rel string
		ok                         bool
		word                       string
	}{
		{name: "no edition anywhere", ver: "", copy: "", rel: "Dune.2021.1080p.WEB-G", ok: true},
		{name: "copy only, match", copy: "IMAX", rel: "Dune.2021.IMAX.1080p.WEB-G", ok: true, word: "matches the copy in place"},
		{name: "copy only, case and spacing", copy: " imax ", rel: "Dune.2021.IMAX.1080p.WEB-G", ok: true},
		{name: "copy only, wrong", copy: "IMAX", rel: "Dune.2021.Extended.1080p.WEB-G", word: "does not match the copy in place"},
		{name: "copy only, unstated", copy: "IMAX", rel: "Dune.2021.1080p.WEB-G", word: "unknown"},
		{name: "no copy", rel: "Dune.2021.Extended.1080p.WEB-G", ok: true},
		{name: "version only, match", ver: "Extended", rel: "Dune.2021.Extended.1080p.WEB-G", ok: true, word: "matches this Version"},
		{name: "version and copy agree", ver: "IMAX", copy: "IMAX", rel: "Dune.2021.IMAX.1080p.WEB-G", ok: true},
		{name: "fits version, not copy", ver: "Extended", copy: "IMAX", rel: "Dune.2021.Extended.1080p.WEB-G", word: "does not match the copy in place"},
		{name: "fits copy, not version", ver: "Extended", copy: "IMAX", rel: "Dune.2021.IMAX.1080p.WEB-G", word: "does not match the selected Version"},
		{name: "copy is Criterion, unstated", copy: "Criterion", rel: "Heat 1995 UHD BluRay 2160p DDP5.1 DV HDR x265-GRP2", ok: true},
		{name: "copy is Remastered, unstated", copy: "Remastered", rel: "Dune.2021.1080p.WEB-G", ok: true},
		{name: "copy is Theatrical, unstated", copy: "Theatrical", rel: "Dune.2021.1080p.WEB-G", ok: true},
		{name: "copy is Theatrical, another cut", copy: "Theatrical", rel: "Dune.2021.Extended.1080p.WEB-G", ok: true},
		{name: "copy is Criterion, version still asks", ver: "Criterion", copy: "Criterion", rel: "Dune.2021.1080p.WEB-G", word: "unknown"},
		{name: "copy is a cut, release is Criterion", copy: "Directors Cut", rel: "Dune.2021.Criterion.1080p.WEB-G", word: "does not match the copy in place"},
		{name: "both name the same two", copy: "Extended Remastered", rel: "Dune.2021.Extended.Remastered.1080p.WEB-G", ok: true, word: "matches the copy in place"},
		{name: "both have the same tag, in its own order", copy: "Directors Cut Extended", rel: "Dune (2021) {edition-Extended Director's Cut} 1080p WEB-G", ok: true, word: "matches the copy in place"},
		{name: "one more cut than the copy", copy: "Directors Cut", rel: "Dune.2021.Extended.Directors.Cut.1080p.WEB-G", word: "ambiguous"},
		{name: "confirmed words of its own", copy: "Black and White Remastered", rel: "Dune.2021.Remastered.1080p.WEB-G", word: "does not match the copy in place"},
		{name: "release tag words it longer", ver: "Extended", copy: "Extended", rel: "Dune (2021) {edition-Ultimate Extended Edition} 1080p WEB-G", ok: true, word: "matches the copy in place"},
		{name: "release tag has one more edition", copy: "Extended", rel: "Dune (2021) {edition-Extended Remastered} 1080p WEB-G", word: "does not match the copy in place"},
		{name: "release tag is another cut", ver: "Extended", rel: "Dune (2021) {edition-Final Cut} 1080p WEB-G", word: "does not match the selected Version"},
		{name: "show ignores editions", kind: "show", copy: "IMAX", rel: "Show.S01E01.1080p.WEB-G", ok: true},
		{name: "music ignores editions", kind: "music", copy: "IMAX", rel: "Artist-Album-2020-FLAC", ok: true},
	} {
		ti := movie
		if c.kind != "" {
			ti.Kind = c.kind
		}
		rel := mediafiles.ReleaseFacts{Name: c.rel, Parse: parseItem(Item{Title: c.rel}, releasename.Hints{})}
		v := copyChoiceVerdict(ti, mediafiles.Version{Edition: c.ver}, mediafiles.LanguageRule{}, c.copy, rel, mediafiles.Verdict{Passed: true, Outcome: "chosen"}, false)
		if v.Passed != c.ok {
			t.Errorf("%s: passed %v, want %v (%+v)", c.name, v.Passed, c.ok, v.Reasons)
		}
		if c.word != "" && !verdictHas(v, c.word) {
			t.Errorf("%s: lacks %q: %+v", c.name, c.word, v.Reasons)
		}
	}
}

// TestChoose_CopyEditionWithoutStep keeps the edition check for a copy whose
// name gives no step, such as an adopted "Dune Part Two.mkv".
func TestChoose_CopyEditionWithoutStep(t *testing.T) {
	copyEditionWithoutStep(t, "Dune Part Two.mkv", "IMAX")
	// #3007: a copy stored before its tag was read.
	copyEditionWithoutStep(t, "Dune Part Two {edition-The IMAX Edition}.mkv", "")
}

func copyEditionWithoutStep(t *testing.T, name, stored string) {
	t.Helper()
	f := seed(t, "http://127.0.0.1:1/api")
	var versionID int64
	if err := f.s.Read().QueryRow("SELECT version_id FROM slots WHERE id = ?", f.slotID).Scan(&versionID); err != nil {
		t.Fatal(err)
	}
	err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		fl := &mediafiles.File{
			SlotIDs: []int64{f.slotID}, VersionID: versionID, RelativePath: name, Size: 1,
			AddedAt: time.Now(), Languages: []string{}, MediaInfo: map[string]any{"edition": stored, "edition_source": "name"},
			Origin: "adopted", PlacedBy: "move", Role: "main", State: "present",
		}
		if _, err := database.Insert(tx, "files", fl, domain.System); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE slots SET file_id = ?, state = ? WHERE id = ?", fl.ID, mediafiles.SlotBetterWanted, f.slotID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	c, err := (&Searcher{Store: f.s}).loadSlot(context.Background(), f.slotID)
	if err != nil {
		t.Fatal(err)
	}
	if !c.hasFile || c.copyEdition != "IMAX" {
		t.Fatalf("copy edition not read: hasFile=%v cur=%+v edition=%q", c.hasFile, c.cur, c.copyEdition)
	}
	all := []found{
		{src: domain.Source{ID: f.srcID}, item: Item{Title: "Dune.Part.Two.2024.IMAX.1080p.WEB.H264-GROUP", Protocol: "torrent"}},
		{src: domain.Source{ID: f.srcID}, item: Item{Title: "Dune.Part.Two.2024.Extended.1080p.WEB.H264-GROUP", Protocol: "torrent"}},
	}
	_, verdicts, err := (&Searcher{Store: f.s}).judgeAll(context.Background(), c, all, true, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if !verdicts[0].Passed || verdicts[1].Passed || !verdictHas(verdicts[1], "the copy in place") {
		t.Fatalf("verdicts: %+v", verdicts)
	}
}

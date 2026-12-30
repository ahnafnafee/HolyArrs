package importer

import (
	"context"
	"database/sql"
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// #3007: which edition a tag's own wording is.
func TestIsEditionWording(t *testing.T) {
	for _, c := range []struct {
		edition, asked string
		same           bool
	}{
		{"Extended Edition", "Extended", true}, {"The Final Cut", "Final Cut", true}, {"Director’s Cut", "Directors Cut", true},
		{"Final.Cut", "Final Cut", true}, {"25th Anniversary Edition", "Anniversary", true}, {"Original Theatrical Cut", "Theatrical", true},
		{"Workprint", "workprint", true}, {"Édition Spéciale", "édition spéciale", true},
		{"Final Cut", "Directors Cut", false}, {"Extended Remastered", "Extended", true}, {"Unrated Extended Cut", "Extended", true}, {"Extended", "Extended Remastered", false}, {"Workprint", "", false}, {"", "Extended", false},
		{"Black and White Remastered", "Black and White", false},
	} {
		if releasename.IsEdition(c.edition, c.asked) != c.same {
			t.Errorf("%q asked %q: %v", c.edition, c.asked, !c.same)
		}
	}
}

// #3007: a tag in any letter case is the one the writer replaces or keeps.
func TestEditionFileNameKeepsOneTag(t *testing.T) {
	for _, c := range [][3]string{
		{"Heat (1995) {Edition-Final Cut}.mkv", "Final Cut", "Heat (1995) {Edition-Final Cut}.mkv"},
		{"Heat (1995) {Edition-Theatrical}.mkv", "Final Cut", "Heat (1995) {edition-Final Cut}.mkv"},
		{"Heat (1995) {edition-A} {edition-B}.mkv", "Final Cut", "Heat (1995) {edition-Final Cut}.mkv"},
	} {
		if got := EditionFileName(c[0], c[1]); got != c[2] {
			t.Errorf("%q + %q = %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

// #3007: a copy added before its tag was read (stored "") is not replaced by
// another cut before the next rescan. A tag that names no known cut holds
// back nothing, and a confirmed edition counts word for word.
func TestUpgradeReadsTheTagOfAnOldCopy(t *testing.T) {
	const plain, r = "Dune.Part.Two.2024.1080p.WEB.H264-HOLYARRS", ".1080p.WEB.H264-HOLYARRS"
	for _, c := range []struct {
		tag, confirmed, release string
		replaced                bool
	}{
		{tag: "Final Cut", release: plain},
		{tag: "The Final Cut", release: "Dune.Part.Two.2024.Final.Cut" + r, replaced: true},
		{tag: "Ultimate Extended Edition", release: "Dune.Part.Two.2024.Ultimate.Extended.Edition" + r, replaced: true},
		{tag: "4K Restoration", release: plain, replaced: true},
		{tag: "Workprint", release: plain, replaced: true},
		{tag: "2019 Remastered", release: plain, replaced: true},
		{tag: "Unrated Extended Cut", release: plain},
		{tag: "Extended Remastered", release: "Dune.Part.Two.2024.Extended" + r, replaced: true},
		{tag: "Extended Remastered", release: "Dune.Part.Two.2024.Extended.Remastered" + r, replaced: true},
		{tag: "Extended Remastered", release: "Dune.Part.Two.2024.Remastered" + r},
		{tag: "Unrated Director's Cut", release: "Dune.Part.Two.2024.UNRATED.DIRECTORS.CUT" + r, replaced: true},
		{tag: "Unrated Director's Cut", release: "Dune.Part.Two.2024.Directors.Cut" + r, replaced: true},
		{tag: "4K", confirmed: "Theatrical Cut", release: "Dune.Part.Two.2024.Extended" + r},
		{tag: "4K", confirmed: "Black and White Remastered", release: plain},
	} {
		w, _, oldID := upgradeWorld(t, c.release, c.release, "Dune.Part.Two.2024.720p.HDTV.x264-OTHER")
		ctx := context.Background()
		source := "unknown"
		if c.confirmed != "" {
			source = "confirmed"
		}
		if err := w.s.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec(`UPDATE files SET media_info = json_object('edition', ?, 'edition_source', ?),
				relative_path = replace(relative_path, '.mkv', ' {edition-' || ? || '}.mkv') WHERE id = ?`, c.confirmed, source, c.tag, oldID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		imp, err := (&Importer{Store: w.s}).Import(ctx, w.dlID, false, domain.System)
		if err != nil {
			t.Fatal(err)
		}
		if refused := slices.Contains(imp.Plan[0].Why, editionDiffersWhy); refused == c.replaced {
			t.Errorf("%s over {edition-%s} %q: %s %v", c.release, c.tag, c.confirmed, imp.State, imp.Plan[0].Why)
		}
		var old mediafiles.File
		if err := database.Get(ctx, w.s.Read(), "files", oldID, &old); err != nil {
			t.Fatal(err)
		}
		if replaced := old.State != "present"; replaced != c.replaced {
			t.Errorf("{edition-%s} %q: old copy is %s", c.tag, c.confirmed, old.State)
		}
	}
}

// #3007: a Version that asks for an edition takes a file whose tag words it
// longer, and one whose Release does, but no other cut.
func TestVersionTakesATagsWording(t *testing.T) {
	v := mediafiles.Version{Edition: "Extended"}
	for _, c := range []struct {
		file, release string
		ok            bool
	}{
		{"M (2010) {edition-Ultimate Extended Edition}.mkv", "M.2010.Extended.1080p.WEB-G", true},
		{"M (2010) {edition-Ultimate Extended Edition}.mkv", "", true},
		{"M (2010) {edition-Final Cut}.mkv", "", false},
		{"M (2010) {edition-Workprint}.mkv", "", false},
		{"M (2010) {edition-4K}.mkv", "M.2010.Extended.1080p.WEB-G", true},
		{"M (2010) Extended {edition-4K}.mkv", "", true},
		{"M.2010.Extended.1080p.WEB-G.mkv", "M (2010) {edition-Ultimate Extended Edition} 1080p WEB-G", true},
	} {
		facts := map[string]any{}
		if why := copyRefusal(v, c.file, c.release, "", facts); (why == "") != c.ok || c.ok && facts["edition_source"] != mediafiles.EditionRead {
			t.Errorf("%s from %q: %q, facts %v", c.file, c.release, why, facts)
		}
	}
}

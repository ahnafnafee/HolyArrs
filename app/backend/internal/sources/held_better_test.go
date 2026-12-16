package sources

import (
	"fmt"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A held pack is offered beside the files it would replace; episodes it waits
// for without a file count for nothing.
func TestHeldBetter_PackBesideTheFilesItReplaces(t *testing.T) {
	var feed string
	f, _ := heldPackShow(t, &feed)
	h := &Handlers{Store: f.s, Catalog: rigCatalog{}}
	var title mediafiles.Title
	if err := database.Get(t.Context(), f.s.Read(), "titles", f.titleID, &title); err != nil {
		t.Fatal(err)
	}

	got, err := h.heldBetter(t.Context(), title)
	if err != nil || len(got) != 0 {
		t.Fatalf("with no file: %+v %v", got, err)
	}

	exec(t, f.fixture, `INSERT INTO files (slot_ids, version_id, relative_path, size, added_at, quality, languages, media_info, origin, placed_by, role, state, created_at, updated_at, created_by, updated_by)
		VALUES ('[]', ?, 'S02/Copper.Valley.S02E01.720p.HDTV.x264-OXBOW.mkv', 700, '2020-01-01T00:00:00Z', '{}', '[]', '{}', 'imported', 'move', 'main', 'present', '2020-01-01T00:00:00Z', '2020-01-01T00:00:00Z', ?, ?)`, f.verID, actorText(domain.System), actorText(domain.System))
	exec(t, f.fixture, `UPDATE slots SET file_id = (SELECT max(id) FROM files) WHERE id = ?`, f.slots[heldPackEps[0]])

	got, err = h.heldBetter(t.Context(), title)
	if err != nil || len(got) != 1 {
		t.Fatalf("got %+v %v", got, err)
	}
	row := got[0]
	if row.Release.Name != heldPack || row.SlotID != nil {
		t.Errorf("release %q, slot %v: want the pack, chosen for every episode", row.Release.Name, row.SlotID)
	}
	if len(row.Files) != 1 || row.Files[0].Size != 700 || row.Files[0].Read.Resolution != 720 || row.Files[0].Step == "" {
		t.Errorf("files %+v", row.Files)
	}
}

// Replace sends the pack only to the episodes the row shows; the one held
// without a file keeps waiting.
func TestHeldBetter_ReplaceKeepsToShownEpisodes(t *testing.T) {
	var feed string
	f, sr := heldPackShow(t, &feed)
	h := &Handlers{Store: f.s, Catalog: rigCatalog{}}
	for i, ep := range heldPackEps[:2] {
		exec(t, f.fixture, `INSERT INTO files (slot_ids, version_id, relative_path, size, added_at, quality, languages, media_info, origin, placed_by, role, state, created_at, updated_at, created_by, updated_by)
			VALUES ('[]', ?, ?, 700, '2020-01-01T00:00:00Z', '{}', '[]', '{}', 'imported', 'move', 'main', 'present', '2020-01-01T00:00:00Z', '2020-01-01T00:00:00Z', ?, ?)`, f.verID, fmt.Sprintf("S01/Copper.Valley.S01E0%d.720p.HDTV.x264-OXBOW.mkv", i+1), actorText(domain.System), actorText(domain.System))
		exec(t, f.fixture, `UPDATE slots SET file_id = (SELECT max(id) FROM files) WHERE id = ?`, f.slots[ep])
	}
	var title mediafiles.Title
	if err := database.Get(t.Context(), f.s.Read(), "titles", f.titleID, &title); err != nil {
		t.Fatal(err)
	}
	got, err := h.heldBetter(t.Context(), title)
	if err != nil || len(got) != 1 || len(got[0].SlotIDs) != 2 {
		t.Fatalf("got %+v %v", got, err)
	}
	if _, err := sr.ChooseFor(t.Context(), got[0].Release.ID, got[0].SlotIDs, true, domain.System); err != nil {
		t.Fatal(err)
	}
	for _, ep := range heldPackEps[:2] {
		if st := f.state(t, ep); st == mediafiles.SlotHeld {
			t.Errorf("%s still held after replace", ep)
		}
	}
	if st := f.state(t, heldPackEps[2]); st != mediafiles.SlotHeld {
		t.Errorf("%s: %s, want still held (it was not shown)", heldPackEps[2], st)
	}
	if _, err := sr.ChooseFor(t.Context(), got[0].Release.ID, []int64{999999}, true, domain.System); err != ErrNoSlot {
		t.Errorf("a Slot the pack does not match: %v, want ErrNoSlot", err)
	}
}

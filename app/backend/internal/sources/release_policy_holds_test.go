package sources

import (
	"context"
	"database/sql"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

type holdFix struct {
	fixture
	slots [3]int64 // 0, 1: policy holds of release pol; 2: independent timed hold of ind
	pol   int64
	ind   int64
}

// holdSeed holds one release indefinitely for two slots on behalf of provider
// "pre" (owned in its verdict) and another, independent one, with a timed wait.
func holdSeed(t *testing.T, chosen string) holdFix {
	t.Helper()
	f := holdFix{fixture: seed(t, "http://127.0.0.1:1/api")}
	f.slots[0] = f.slotID
	err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		var itemID, verID int64
		if err := tx.QueryRow("SELECT item_id, version_id FROM slots WHERE id = ?", f.slotID).Scan(&itemID, &verID); err != nil {
			return err
		}
		var titleID int64
		if err := tx.QueryRow("SELECT title_id FROM items WHERE id = ?", itemID).Scan(&titleID); err != nil {
			return err
		}
		for k := 1; k < 3; k++ {
			it := &mediafiles.Item{TitleID: titleID, Kind: "movie", KeepUpToDate: true}
			if _, err := database.Insert(tx, "items", it, domain.System); err != nil {
				return err
			}
			sl := &mediafiles.Slot{ItemID: it.ID, VersionID: verID, State: mediafiles.SlotWanted}
			if _, err := database.Insert(tx, "slots", sl, domain.System); err != nil {
				return err
			}
			f.slots[k] = sl.ID
		}
		rel := func(name string, verdict map[string]any, slots []int64) (int64, error) {
			r := &domain.Release{SourceID: f.srcID, Name: name, LinkRef: "x", Protocol: "torrent", Flags: []string{}, Parsed: map[string]any{},
				MatchedSlotIDs: slots, Verdict: verdict, FoundBy: "feed", State: "held"}
			return database.Insert(tx, "releases", r, domain.System)
		}
		var err error
		f.pol, err = rel("Policy.Held.2024.1080p", map[string]any{
			"pick_slot_ids": []int64{f.slots[0], f.slots[1]},
			"policy_holds":  map[string]any{itoa(f.slots[0]): "pre", itoa(f.slots[1]): "pre"},
		}, []int64{f.slots[0], f.slots[1]})
		if err != nil {
			return err
		}
		f.ind, err = rel("Independent.Held.2024.1080p", map[string]any{"pick_slot_ids": []int64{f.slots[2]}}, []int64{f.slots[2]})
		if err != nil {
			return err
		}
		for _, id := range f.slots[:2] {
			if _, err := tx.Exec("UPDATE slots SET state='held', held_release_id=?, next_try_at=NULL WHERE id=?", f.pol, id); err != nil {
				return err
			}
		}
		_, err = tx.Exec("UPDATE slots SET state='held', held_release_id=?, next_try_at='2999-01-01T00:00:00Z' WHERE id=?", f.ind, f.slots[2])
		if err != nil {
			return err
		}
		_, err = tx.Exec("UPDATE pick_rules SET body = json_set(body, '$.release_policy', ?)", chosen)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func itoa(n int64) string { return string(appendInt(nil, n)) }
func appendInt(b []byte, n int64) []byte {
	if n >= 10 {
		b = appendInt(b, n/10)
	}
	return append(b, byte('0'+n%10))
}

func (f holdFix) slotRow(t *testing.T, id int64) (state string, held sql.NullInt64, next sql.NullString) {
	t.Helper()
	if err := f.s.Read().QueryRow("SELECT state, held_release_id, next_try_at FROM slots WHERE id = ?", id).Scan(&state, &held, &next); err != nil {
		t.Fatal(err)
	}
	return
}

func (f holdFix) assertIndependentIntact(t *testing.T) {
	t.Helper()
	st, held, next := f.slotRow(t, f.slots[2])
	if st != "held" || held.Int64 != f.ind || !next.Valid {
		t.Fatalf("independent hold changed: %s %v %v", st, held, next)
	}
	rel := relByName(t, f.fixture, "Independent.Held.2024.1080p")
	if rel.State != "held" {
		t.Fatalf("independent release state %s", rel.State)
	}
}

func TestReleasePolicyHolds_RemovedProviderRequeuesOnlyItsHolds(t *testing.T) {
	f := holdSeed(t, "pre")
	var grabbed int
	s := &Searcher{Store: f.s, OnChosen: func(context.Context, int64, int64) { grabbed++ }}
	// Available and still selected, also after a restart: nothing changes.
	if err := s.RequeueReleasePolicyHolds(context.Background(), func(id string) bool { return id == "pre" }); err != nil {
		t.Fatal(err)
	}
	for _, id := range f.slots[:2] {
		if st, _, _ := f.slotRow(t, id); st != "held" {
			t.Fatalf("held by an available provider: %s", st)
		}
	}
	// Gone: only its holds go back to looking, nothing is grabbed.
	if err := s.RequeueReleasePolicyHolds(context.Background(), func(string) bool { return false }); err != nil {
		t.Fatal(err)
	}
	for _, id := range f.slots[:2] {
		st, held, next := f.slotRow(t, id)
		if st != "wanted" || held.Valid || next.Valid {
			t.Fatalf("policy slot %d: %s %v %v", id, st, held, next)
		}
	}
	rel := relByName(t, f.fixture, "Policy.Held.2024.1080p")
	if rel.State != "passed_over" || grabbed != 0 {
		t.Fatalf("policy release %s, grabs %d", rel.State, grabbed)
	}
	if _, ok := rel.Verdict["policy_holds"].(map[string]any)[itoa(f.slots[0])]; ok {
		t.Fatalf("policy owner kept: %v", rel.Verdict)
	}
	f.assertIndependentIntact(t)
}

func TestReleasePolicyHolds_ProfileNoLongerSelectsProvider(t *testing.T) {
	f := holdSeed(t, "")
	s := &Searcher{Store: f.s}
	if err := s.RequeueReleasePolicyHolds(context.Background(), func(string) bool { return true }); err != nil {
		t.Fatal(err)
	}
	if st, _, _ := f.slotRow(t, f.slots[0]); st != "wanted" {
		t.Fatalf("state %s", st)
	}
	f.assertIndependentIntact(t)
}

// A shared release keeps its state and wait when another slot still holds it,
// and a slot with a file goes to better wanted.
func TestReleasePolicyHolds_SharedReleaseKeepsOtherSlots(t *testing.T) {
	f := holdSeed(t, "pre")
	// Slot 1 is held by the same release independently of the policy (no owner entry).
	exec(t, f.fixture, `UPDATE releases SET verdict = json_remove(verdict, '$.policy_holds."`+itoa(f.slots[1])+`"') WHERE id = ?`, f.pol)
	s := &Searcher{Store: f.s}
	if err := s.RequeueReleasePolicyHolds(context.Background(), func(string) bool { return false }); err != nil {
		t.Fatal(err)
	}
	if st, _, _ := f.slotRow(t, f.slots[0]); st != "wanted" {
		t.Fatalf("owned slot %s", st)
	}
	if st, held, _ := f.slotRow(t, f.slots[1]); st != "held" || held.Int64 != f.pol {
		t.Fatalf("unowned slot %s %v", st, held)
	}
	rel := relByName(t, f.fixture, "Policy.Held.2024.1080p")
	ids, _ := rel.Verdict["pick_slot_ids"].([]any)
	if rel.State != "held" || len(ids) != 1 || ids[0] != float64(f.slots[1]) {
		t.Fatalf("shared release %s picks %v", rel.State, ids)
	}
}

// A hold settled for another reason before the cleanup writes is not undone.
func TestReleasePolicyHolds_SettledMeanwhileStays(t *testing.T) {
	f := holdSeed(t, "pre")
	s := &Searcher{Store: f.s}
	// The write re-reads the slots, so a slot chosen first is not requeued.
	exec(t, f.fixture, "UPDATE slots SET state='chosen', held_release_id=NULL WHERE id=?", f.slots[0])
	if err := s.RequeueReleasePolicyHolds(context.Background(), func(string) bool { return false }); err != nil {
		t.Fatal(err)
	}
	if st, _, _ := f.slotRow(t, f.slots[0]); st != "chosen" {
		t.Fatalf("chosen slot %s", st)
	}
}

// No policy hold, no write: stock holds are never read as policy holds.
func TestReleasePolicyHolds_StockHoldUntouched(t *testing.T) {
	f := holdSeed(t, "pre")
	exec(t, f.fixture, "UPDATE releases SET verdict = json_remove(verdict, '$.policy_holds')")
	s := &Searcher{Store: f.s}
	called := false
	if err := s.RequeueReleasePolicyHolds(context.Background(), func(string) bool { called = true; return false }); err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("provider asked for a hold it does not own")
	}
	if st, _, _ := f.slotRow(t, f.slots[0]); st != "held" {
		t.Fatalf("stock indefinite hold changed: %s", st)
	}
}

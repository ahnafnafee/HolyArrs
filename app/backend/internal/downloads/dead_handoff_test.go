package downloads

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// The replacement has already been seen when HolyArrs asks about the old
// torrent. A change during that request must still prevent the pause.
func TestPauseRechecksHandoff(t *testing.T) {
	const replacement = "e0d30bf8704c5b4072a4ace55734837786c2ae7e"
	for _, tc := range []struct {
		name   string
		change func(*world) error
		want   []string
	}{
		{"unchanged", nil, []string{"stop " + hash}},
		{"keep stalled torrents", func(w *world) error {
			return execSQL(w, setRule(SettingRemoveStalled, "false"))
		}, nil},
		{"replacement gone", func(w *world) error {
			w.fake.drop(replacement)
			return nil
		}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			w, m := setup(t)
			letChange(t, m)
			w.setting(t, SettingRemoveFailed, "false")
			w.exec(t, setRule(SettingDeadMetadata, "30"))
			w.exec(t, "UPDATE releases SET link_ref=?", "magnet:?xt=urn:btih:"+hash)
			var pending atomic.Bool
			srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/v2/torrents/properties" && r.URL.Query().Get("hash") == hash && pending.CompareAndSwap(true, false) && tc.change != nil {
					if err := tc.change(w); err != nil {
						t.Error(err)
					}
				}
				w.fake.ServeHTTP(rw, r)
			}))
			defer srv.Close()
			w.exec(t, "UPDATE downloaders SET url=?", srv.URL)
			first, err := m.Grab(ctx, w.slotID, w.relID, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			w.fake.set(hash, map[string]any{"category": "holyarrs", "added_on": w.now().Unix(), "state": "metaDL",
				"properties": map[string]any{"total_size": 0, "is_private": false}})
			if _, err := m.SyncOnce(ctx); err != nil {
				t.Fatal(err)
			}
			w.advance(31 * time.Minute)
			m.deadRule(ctx)
			wantFailedPath(t, w, first, "metadata", false)

			w.fake.set(replacement, map[string]any{"category": "holyarrs", "state": "downloading"})
			rel := otherRelease(t, w)
			w.exec(t, "UPDATE releases SET state='chosen', info_hash=?, link_ref=? WHERE id=?", replacement, "magnet:?xt=urn:btih:"+replacement, rel)
			w.exec(t, "UPDATE slots SET state='chosen', chosen_release_id=? WHERE id=?", rel, w.slotID)
			before := len(w.fake.steps)
			pending.Store(true)
			next, err := m.Grab(ctx, w.slotID, rel, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			if sl := w.slot(t); pending.Load() || sl.ActiveDownloadID == nil || *sl.ActiveDownloadID != next || first == next {
				t.Fatal("the replacement did not reach the handoff check")
			}
			if got := w.fake.steps[before:]; !slices.Equal(got, tc.want) || len(w.fake.deleted) != 0 {
				t.Fatalf("steps %v, want %v, deleted %v", got, tc.want, w.fake.deleted)
			}
		})
	}
}

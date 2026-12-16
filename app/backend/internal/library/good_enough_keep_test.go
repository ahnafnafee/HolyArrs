package library

import (
	"context"
	"database/sql"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// Re-saving a show asks for a better copy only of the episodes search would
// look for, and puts back the ones wrongly asked for before.
func TestGoodEnoughFollowsEpisodeAndSeasonKeep(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	addFolder(t, s)
	svc, _, _ := runQueue(t, s, &metadata.Static{Movies: []metadata.Movie{dune}})
	id, err := AddMovie(ctx, s, dune, AddOptions{}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	version := slotsOf(t, s, id)[0].VersionID

	yes, no := true, false
	cases := []struct {
		name       string
		season, ep bool
		own        *bool
		dropped    bool
		want       mediafiles.SlotState
	}{
		{"on", true, true, nil, false, mediafiles.SlotBetterWanted},
		{"episode off", true, false, nil, false, mediafiles.SlotInLibrary},
		{"season off", false, true, nil, false, mediafiles.SlotInLibrary},
		{"own choice on", false, false, &yes, false, mediafiles.SlotBetterWanted},
		{"own choice off", true, true, &no, false, mediafiles.SlotInLibrary},
		{"season dropped", true, true, &yes, true, mediafiles.SlotInLibrary},
	}
	slotIDs := make([]int64, len(cases))
	err = s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM items WHERE title_id = ?", id); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE titles SET kind = 'show' WHERE id = ?", id); err != nil {
			return err
		}
		for i, c := range cases {
			p := &mediafiles.Part{TitleID: id, Kind: "season", Name: c.name, KeepUpToDate: c.season,
				SourceIDs: map[string]string{}}
			if c.dropped {
				p.DroppedAt = &now
			}
			if _, err := database.Insert(tx, "parts", p, domain.System); err != nil {
				return err
			}
			it := &mediafiles.Item{TitleID: id, PartID: &p.ID, Kind: "episode", KeepUpToDate: c.ep}
			if _, err := database.Insert(tx, "items", it, domain.System); err != nil {
				return err
			}
			name := "Show.S01E01.480p.HDTV.x264-GRP"
			f := &mediafiles.File{VersionID: version, RelativePath: c.name + ".mkv", Size: 1, AddedAt: now, Languages: []string{},
				MediaInfo: map[string]any{}, ReleaseName: &name, Origin: "imported", PlacedBy: "hardlink", Role: "main", State: "present"}
			if _, err := database.Insert(tx, "files", f, domain.System); err != nil {
				return err
			}
			// Every slot starts flagged, as the fault left the unkept ones.
			sl := &mediafiles.Slot{ItemID: it.ID, VersionID: version, State: mediafiles.SlotBetterWanted, FileID: &f.ID, KeepUpToDate: c.own}
			if _, err := database.Insert(tx, "slots", sl, domain.System); err != nil {
				return err
			}
			slotIDs[i] = sl.ID
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	on := true
	if _, err := svc.Edit(ctx, id, TitleChange{KeepUpToDate: &on}, false, domain.System); err != nil {
		t.Fatal(err)
	}
	for i, c := range cases {
		var state mediafiles.SlotState
		if err := s.Read().QueryRow("SELECT state FROM slots WHERE id = ?", slotIDs[i]).Scan(&state); err != nil {
			t.Fatal(err)
		}
		if state != c.want {
			t.Errorf("%s: state %s, want %s", c.name, state, c.want)
		}
	}
}

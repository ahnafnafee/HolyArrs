package library

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// How a storage group picks one of its Library folders for a new title.
const (
	// StrategyManual leaves the pick to the person adding the title.
	StrategyManual = "manual"
	// StrategyMostFree picks the folder with the most bytes free.
	StrategyMostFree = "most_free"
	// StrategyRoundRobin takes the folders in turn.
	StrategyRoundRobin = "round_robin"
	// StrategyMostFreePercent picks the folder whose disk is the least full.
	StrategyMostFreePercent = "most_free_percent"
)

// Strategies are the storage group strategies, in the order the settings show them.
var Strategies = []string{StrategyMostFree, StrategyMostFreePercent, StrategyRoundRobin, StrategyManual}

// The storage group refusals.
var (
	ErrGroupName      = errors.New("give the storage group a name of up to 100 characters")
	ErrGroupNameTaken = errors.New("another storage group has that name")
	ErrGroupPriority  = errors.New("the priority must be a whole number from 1 to 1000")
	ErrPriorityTaken  = errors.New("another storage group has that priority: each group has its own place in the order")
	ErrGroupOrder     = errors.New("send every storage group's id once, the first tried first")
	ErrGroupStrategy  = errors.New("the strategy must be most_free, most_free_percent, round_robin or manual")
	ErrGroupMinFree   = errors.New("the free space to keep cannot be below 0")
	ErrGroupFolder    = errors.New("a storage group holds only Library folders HolyArrs writes to")
)

// FolderInGroupError says a Library folder is already in another storage group.
type FolderInGroupError struct {
	Folder string
	Group  string
}

func (e *FolderInGroupError) Error() string {
	return fmt.Sprintf("the Library folder %s is already in the storage group %s", e.Folder, e.Group)
}

// StorageGroup is a set of Library folders a new title is placed in, tried
// before the groups with a higher priority number.
type StorageGroup struct {
	database.Meta
	Name     string `db:"name"`
	Priority int    `db:"priority"`
	Strategy string `db:"strategy"`
	// MinFreeSpace is the bytes a folder's disk must keep free, on top of
	// what HolyArrs already keeps free for imports, to take a new title.
	MinFreeSpace int64   `db:"min_free_space"`
	Enabled      bool    `db:"enabled"`
	FolderIDs    []int64 `db:"folder_ids,json"`
	// LastPicked is the folder the round robin gave the last title, by kind.
	LastPicked map[string]int64 `db:"last_picked,json"`
}

// StorageGroupInput is what a new or changed storage group is made from.
// Fields left out of a change keep their value.
type StorageGroupInput struct {
	Name         *string  `json:"name"`
	Priority     *int     `json:"priority"`
	Strategy     *string  `json:"strategy"`
	MinFreeSpace *int64   `json:"min_free_space"`
	Enabled      *bool    `json:"enabled"`
	FolderIDs    *[]int64 `json:"library_folder_ids"`
}

// ListStorageGroups reads every storage group, the first tried first. Folder
// ids of Library folders that are gone are left out.
func ListStorageGroups(ctx context.Context, db database.Lister) ([]StorageGroup, error) {
	gs, err := listStorageGroups(ctx, db)
	if err != nil {
		return nil, err
	}
	have, err := realFolders(ctx, db)
	if err != nil {
		return nil, err
	}
	for i := range gs {
		gs[i].FolderIDs = slices.DeleteFunc(slices.Clone(gs[i].FolderIDs), func(id int64) bool { _, ok := have[id]; return !ok })
	}
	return gs, nil
}

// realFolders reads every Library folder that is not a stand-in, by id.
func realFolders(ctx context.Context, db database.Lister) (map[int64]mediafiles.LibraryFolder, error) {
	fs, err := database.Select[mediafiles.LibraryFolder](ctx, db, "library_folders", "stand_in = 0 ORDER BY id")
	if err != nil {
		return nil, err
	}
	out := make(map[int64]mediafiles.LibraryFolder, len(fs))
	for _, f := range fs {
		out[f.ID] = f
	}
	return out, nil
}

// apply puts the fields in sent on g and checks the result.
func (in StorageGroupInput) apply(g *StorageGroup) error {
	if in.Name != nil {
		g.Name = strings.TrimSpace(*in.Name)
	}
	if in.Priority != nil {
		g.Priority = *in.Priority
	}
	if in.Strategy != nil {
		g.Strategy = *in.Strategy
	}
	if in.MinFreeSpace != nil {
		g.MinFreeSpace = *in.MinFreeSpace
	}
	if in.Enabled != nil {
		g.Enabled = *in.Enabled
	}
	if in.FolderIDs != nil {
		ids := []int64{}
		for _, id := range *in.FolderIDs {
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
		g.FolderIDs = ids
	}
	switch {
	case g.Name == "" || len([]rune(g.Name)) > 100:
		return ErrGroupName
	case g.Priority < 1 || g.Priority > 1000:
		return ErrGroupPriority
	case !slices.Contains(Strategies, g.Strategy):
		return ErrGroupStrategy
	case g.MinFreeSpace < 0:
		return ErrGroupMinFree
	}
	return nil
}

// checkGroupFolders refuses a group whose folders are gone, are look-only
// (nothing is ever placed there) or are already in another group. Each
// folder is in one group at most, so the order groups are tried in decides
// where it is used, and its disk is counted once.
func checkGroupFolders(ctx context.Context, tx *sql.Tx, g StorageGroup) error {
	have, err := realFolders(ctx, tx)
	if err != nil {
		return err
	}
	others, err := listStorageGroups(ctx, tx)
	if err != nil {
		return err
	}
	for _, id := range g.FolderIDs {
		lf, ok := have[id]
		if !ok || lf.LookOnly {
			return ErrGroupFolder
		}
		for _, o := range others {
			if o.ID != g.ID && slices.Contains(o.FolderIDs, id) {
				return &FolderInGroupError{Folder: lf.Path, Group: o.Name}
			}
		}
	}
	return nil
}

// checkGroupUnique refuses g when another group has its name or its priority.
func checkGroupUnique(ctx context.Context, tx *sql.Tx, g StorageGroup) error {
	gs, err := listStorageGroups(ctx, tx)
	if err != nil {
		return err
	}
	for _, o := range gs {
		switch {
		case o.ID == g.ID:
		case strings.EqualFold(o.Name, g.Name):
			return ErrGroupNameTaken
		case o.Priority == g.Priority:
			return ErrPriorityTaken
		}
	}
	return nil
}

// nextGroupPriority is the priority after the last group's: a new group is
// tried last unless it is given a place.
func nextGroupPriority(ctx context.Context, tx *sql.Tx) (int, error) {
	gs, err := listStorageGroups(ctx, tx)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, g := range gs {
		n = max(n, g.Priority)
	}
	if n >= 1000 {
		return 0, ErrGroupPriority
	}
	return n + 1, nil
}

// AddStorageGroup checks and stores a new storage group. A left-out field
// takes its default: tried after every other group, the most free space,
// nothing kept free on top, turned on, no folders.
func AddStorageGroup(ctx context.Context, s *database.Store, in StorageGroupInput, by domain.Actor) (StorageGroup, error) {
	g := StorageGroup{Priority: 1, Strategy: StrategyMostFree, Enabled: true, FolderIDs: []int64{}, LastPicked: map[string]int64{}}
	if err := in.apply(&g); err != nil {
		return g, err
	}
	err := s.Write(ctx, func(tx *sql.Tx) error {
		if in.Priority == nil {
			p, err := nextGroupPriority(ctx, tx)
			if err != nil {
				return err
			}
			g.Priority = p
		}
		if err := checkGroupUnique(ctx, tx, g); err != nil {
			return err
		}
		if err := checkGroupFolders(ctx, tx, g); err != nil {
			return err
		}
		return insertStorageGroup(tx, &g, by)
	})
	return g, err
}

// EditStorageGroup changes the fields in sends on the storage group id.
func EditStorageGroup(ctx context.Context, s *database.Store, id int64, in StorageGroupInput, by domain.Actor) (StorageGroup, error) {
	var g StorageGroup
	err := s.Write(ctx, func(tx *sql.Tx) error {
		if err := getStorageGroup(ctx, tx, id, &g); err != nil {
			return err
		}
		if err := in.apply(&g); err != nil {
			return err
		}
		if err := checkGroupUnique(ctx, tx, g); err != nil {
			return err
		}
		if in.FolderIDs != nil {
			if err := checkGroupFolders(ctx, tx, g); err != nil {
				return err
			}
		}
		if g.LastPicked == nil {
			g.LastPicked = map[string]int64{}
		}
		return updateStorageGroup(tx, &g, by)
	})
	return g, err
}

// DeleteStorageGroup removes the storage group id. Its folders and the
// titles in them stay as they are; new titles no longer go there by the group.
func DeleteStorageGroup(ctx context.Context, s *database.Store, id int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error { return deleteStorageGroup(tx, id) })
}

// StorageGroupsOn says whether storage groups are turned on. They start off:
// until they are turned on, new titles go where they went before groups
// existed, and the saved groups are kept.
func StorageGroupsOn(ctx context.Context, db database.Querier) bool {
	return storageGroupsOn(ctx, db)
}

// StorageGroupsChange turns storage groups on or off, and sets the order the
// groups are tried in. A left-out field keeps its value.
type StorageGroupsChange struct {
	On *bool `json:"on"`
	// Order is every group's id, the first tried first; the groups get the
	// priorities 1, 2, 3 and on in that order.
	Order *[]int64 `json:"order"`
}

// ChangeStorageGroups saves c in one go.
func ChangeStorageGroups(ctx context.Context, s *database.Store, c StorageGroupsChange, by domain.Actor) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		if c.On != nil {
			if err := putStorageGroupsOn(tx, *c.On, by, time.Now()); err != nil {
				return err
			}
		}
		if c.Order == nil {
			return nil
		}
		gs, err := listStorageGroups(ctx, tx)
		if err != nil {
			return err
		}
		ids := *c.Order
		if len(ids) != len(gs) {
			return ErrGroupOrder
		}
		for _, g := range gs {
			if !slices.Contains(ids, g.ID) {
				return ErrGroupOrder
			}
		}
		return setStorageGroupPriorities(ctx, tx, ids)
	})
}

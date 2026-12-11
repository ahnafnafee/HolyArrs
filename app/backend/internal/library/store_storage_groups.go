package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// listStorageGroups reads every storage group, the first tried first: by
// priority, then by the order they were made in.
func listStorageGroups(ctx context.Context, q database.Lister) ([]StorageGroup, error) {
	return database.Select[StorageGroup](ctx, q, "storage_groups", "1 = 1 ORDER BY priority, id")
}

// getStorageGroup reads one storage group by id.
func getStorageGroup(ctx context.Context, q database.Querier, id int64, g *StorageGroup) error {
	return database.Get(ctx, q, "storage_groups", id, g)
}

// insertStorageGroup adds g and sets its id.
func insertStorageGroup(tx *sql.Tx, g *StorageGroup, by database.Actor) error {
	_, err := database.Insert(tx, "storage_groups", g, by)
	return err
}

// updateStorageGroup writes every field of g.
func updateStorageGroup(tx *sql.Tx, g *StorageGroup, by database.Actor) error {
	return database.Update(tx, "storage_groups", g, by)
}

// deleteStorageGroup removes the group id; a missing one is ErrNotFound.
func deleteStorageGroup(tx *sql.Tx, id int64) error {
	res, err := tx.Exec("DELETE FROM storage_groups WHERE id = ?", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return database.ErrNotFound
	}
	return nil
}

// The settings row that turns storage groups on ("1"). Off, the groups stay
// saved but new titles go where they went before groups existed.
const (
	storageGroupsGrp = "where_files_go"
	storageGroupsKey = "storage_groups"
)

// storageGroupsOn says whether storage groups are turned on.
func storageGroupsOn(ctx context.Context, q database.Querier) bool {
	return database.SettingOr(ctx, q, storageGroupsGrp, storageGroupsKey, "") == "1"
}

// putStorageGroupsOn saves whether storage groups are turned on.
func putStorageGroupsOn(tx *sql.Tx, on bool, by database.Actor, now time.Time) error {
	v := "0"
	if on {
		v = "1"
	}
	return database.PutSetting(tx, storageGroupsGrp, storageGroupsKey, v, by, now)
}

// setStorageGroupPriorities gives each group of ids the priority of its place
// in ids, from 1. Every priority first moves out of the way, as no two groups
// may share one even for a moment.
func setStorageGroupPriorities(ctx context.Context, tx *sql.Tx, ids []int64) error {
	if _, err := tx.ExecContext(ctx, "UPDATE storage_groups SET priority = priority + 1000000"); err != nil {
		return err
	}
	for i, id := range ids {
		if _, err := tx.ExecContext(ctx, "UPDATE storage_groups SET priority = ? WHERE id = ?", i+1, id); err != nil {
			return err
		}
	}
	return nil
}

// setStorageGroupPicked stores the round robin's last pick of kind in group
// id, leaving the other kinds' picks and every other field as they are, so a
// pick never undoes an edit saved meanwhile.
func setStorageGroupPicked(ctx context.Context, tx *sql.Tx, id int64, kind string, folderID int64) error {
	b, err := json.Marshal(folderID)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE storage_groups SET last_picked = json_set(last_picked, '$.' || ?, json(?)) WHERE id = ?`, kind, string(b), id)
	return err
}

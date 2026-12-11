package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/files"
	"github.com/HolyArrs/holyarrs/app/backend/internal/health"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

const (
	settingMetadataMB = "metadata_cache_mb"
	// DefaultMetadataMB keeps stored answers (packed) well under what a
	// big library needs; 0 means no limit.
	DefaultMetadataMB = 1024
)

// MetadataChoices are the sizes offered for the stored answers, in MB (0: no limit).
var MetadataChoices = []int{128, 256, 512, 1024, 2048, 4096, 0}

// ArtworkChoices mirrors the picture sizes Settings offers, in GB.
var ArtworkChoices = []int{1, 2, 5, 10, 20}

var (
	// ErrPart means the part is unknown or cannot be cleared.
	ErrPart = errors.New("that part cannot be cleared here")
	// ErrLimit means a limit is not one of the choices.
	ErrLimit = errors.New("that limit is not one of the choices")
	// ErrNoRoom means the disk is too full to give space back safely.
	ErrNoRoom = errors.New("not enough free disk to shrink the database; free some space first")
)

// Service reads and changes what the folder holds.
type Service struct {
	Store   *database.Store
	Artwork *library.ArtworkCache
	// SetArtworkCap applies a new picture cap at once.
	SetArtworkCap func(int64)
}

func (s *Service) cache() metadata.LookupCache { return metadata.LookupCache{Store: s.Store} }

// Report measures every part.
func (s *Service) Report(ctx context.Context) (Report, error) {
	r := Report{DiskFree: -1, ArtworkGBs: ArtworkChoices, MetadataMBs: MetadataChoices}
	use, err := s.cache().Usage(ctx)
	if err != nil {
		return r, err
	}
	meta := Part{ID: PartMetadata, Clearable: true}
	for _, u := range use {
		meta.Items += u.Rows
		meta.Bytes += u.Bytes
		meta.Detail = append(meta.Detail, Detail{Kind: u.Kind, Items: u.Rows, Bytes: u.Bytes})
	}
	r.MetadataMB = s.MetadataMB(ctx)
	meta.Limit = int64(r.MetadataMB) << 20
	pr, pb, err := s.cache().PoolUsage(ctx)
	if err != nil {
		return r, err
	}
	explore := Part{ID: PartExplore, Items: pr, Bytes: pb, Clearable: true}

	k := database.ReadHistoryKeep(ctx, s.Store.Read())
	r.HistoryRoutine, r.HistoryOther = k.RoutineDays, k.OtherDays
	mainFile, evFile := s.Store.FileBytes()
	er, _, err := s.Store.EventsUsage(ctx)
	if err != nil {
		return r, err
	}
	hist := Part{ID: PartHistory, Items: er, Bytes: evFile, Clearable: true, DaysKept: &k.RoutineDays}

	art := Part{ID: PartArtwork, Clearable: true}
	if s.Artwork != nil {
		f, b := s.Artwork.Usage()
		art.Items, art.Bytes = int64(f), b
	}
	r.ArtworkGB = health.UISettingsOf(ctx, s.Store).ArtworkCacheGB
	art.Limit = int64(r.ArtworkGB) << 30

	back := Part{ID: PartBackups}
	back.Items, back.Bytes = dirUse(filepath.Join(s.Store.Dir(), "backups"))

	// Everything else in the main database is the person's own library data.
	own := mainFile - meta.Bytes - explore.Bytes
	r.Reclaimable = s.freePages(ctx)
	lib := Part{ID: PartLibrary, Bytes: max(own-r.Reclaimable, 0)}

	r.Parts = []Part{meta, explore, art, hist, back, lib}
	for _, p := range r.Parts {
		r.Total += p.Bytes
	}
	r.Total += r.Reclaimable
	if f, err := files.DiskFree(s.Store.Dir()); err == nil {
		r.DiskFree = int64(f)
	}
	return r, nil
}

// MetadataMB reads the stored-answers limit (0: none).
func (s *Service) MetadataMB(ctx context.Context) int {
	v, found, err := database.SettingFound(ctx, s.Store.Read(), "this_app", settingMetadataMB)
	if err != nil || !found {
		return DefaultMetadataMB
	}
	n, err := strconv.Atoi(v)
	if err != nil || !validMetadataMB(n) {
		return DefaultMetadataMB
	}
	return n
}

func validMetadataMB(n int) bool {
	for _, c := range MetadataChoices {
		if c == n {
			return true
		}
	}
	return false
}

// SetLimits saves the limits sent and applies them now.
func (s *Service) SetLimits(ctx context.Context, in Limits, by database.Actor) error {
	if in.ArtworkGB != nil && !health.ValidArtworkGB(*in.ArtworkGB) {
		return fmt.Errorf("%w: artwork_gb", ErrLimit)
	}
	if in.MetadataMB != nil && !validMetadataMB(*in.MetadataMB) {
		return fmt.Errorf("%w: metadata_mb", ErrLimit)
	}
	if in.HistoryRoutine != nil || in.HistoryOther != nil {
		k := database.ReadHistoryKeep(ctx, s.Store.Read())
		if in.HistoryRoutine != nil {
			k.RoutineDays = *in.HistoryRoutine
		}
		if in.HistoryOther != nil {
			k.OtherDays = *in.HistoryOther
		}
		if err := s.Store.SaveHistoryKeep(ctx, k, by); err != nil {
			return err
		}
	}
	err := s.Store.Write(ctx, func(tx *sql.Tx) error {
		now := time.Now()
		if in.ArtworkGB != nil {
			if err := database.PutSetting(tx, "this_app", health.SettingArtworkCache, strconv.Itoa(*in.ArtworkGB), by, now); err != nil {
				return err
			}
		}
		if in.MetadataMB != nil {
			return database.PutSetting(tx, "this_app", settingMetadataMB, strconv.Itoa(*in.MetadataMB), by, now)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if in.ArtworkGB != nil && s.SetArtworkCap != nil {
		s.SetArtworkCap(int64(*in.ArtworkGB) << 30)
	}
	if in.MetadataMB != nil {
		_, _ = s.cache().CapTo(ctx, int64(*in.MetadataMB)<<20)
	}
	return nil
}

// Clear wipes a part: days 0 wipes all of it, days N only what came in
// during the last N days. It returns how many items went.
func (s *Service) Clear(ctx context.Context, part string, days int) (int64, error) {
	var since time.Time
	if days > 0 {
		since = time.Now().Add(-time.Duration(days) * 24 * time.Hour)
	}
	switch part {
	case PartMetadata:
		return s.cache().Clear(ctx, since)
	case PartExplore:
		return s.cache().ClearPools(ctx, since)
	case PartHistory:
		n, err := s.Store.ClearRoutineEvents(ctx, since)
		return int64(n), err
	case PartArtwork:
		if s.Artwork == nil {
			return 0, nil
		}
		f, _ := s.Artwork.Clear(since)
		return int64(f), nil
	}
	return 0, ErrPart
}

// Compact shrinks the database files after a clean-up, when the disk has
// room for the copy VACUUM makes.
func (s *Service) Compact(ctx context.Context) error {
	m, e := s.Store.FileBytes()
	free, err := files.DiskFree(s.Store.Dir())
	if err == nil && free < uint64(m+e)+(64<<20) {
		return ErrNoRoom
	}
	if err := s.Store.Compact(ctx, false); err != nil {
		return err
	}
	return s.Store.Compact(ctx, true)
}

// autoShrinkMin is the free space inside the main database that makes the
// daily pass shrink it (and at least a quarter of the file).
var autoShrinkMin int64 = 64 << 20

// Enforce is the daily pass: pack answers stored before packing existed,
// drop the oldest ones over the limit, and give the space back to the disk
// when a lot of it is free. It never touches the person's own data.
func (s *Service) Enforce(ctx context.Context) (packed int, dropped int64, err error) {
	for ctx.Err() == nil {
		n, e := s.cache().PackOld(ctx, 500)
		packed += n
		if e != nil {
			return packed, dropped, e
		}
		if n == 0 {
			break
		}
	}
	dropped, err = s.cache().CapTo(ctx, int64(s.MetadataMB(ctx))<<20)
	if err != nil {
		return packed, dropped, err
	}
	if free, size := s.freePages(ctx), s.mainBytes(); free >= autoShrinkMin && free*4 >= size {
		if e := s.Compact(ctx); e != nil && !errors.Is(e, ErrNoRoom) {
			err = e
		}
	}
	return packed, dropped, err
}

func (s *Service) mainBytes() int64 {
	m, _ := s.Store.FileBytes()
	return m
}

func (s *Service) freePages(ctx context.Context) int64 {
	var free, size int64
	if s.Store.Read().QueryRowContext(ctx, "PRAGMA freelist_count").Scan(&free) != nil ||
		s.Store.Read().QueryRowContext(ctx, "PRAGMA page_size").Scan(&size) != nil {
		return 0
	}
	return free * size
}

func dirUse(dir string) (n, bytes int64) {
	es, err := os.ReadDir(dir)
	if err != nil {
		return 0, 0
	}
	for _, e := range es {
		if in, err := e.Info(); err == nil && !e.IsDir() {
			n++
			bytes += in.Size()
		}
	}
	return n, bytes
}

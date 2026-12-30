package discover

import (
	"context"
	"path/filepath"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// VersionView is one wanted copy of a title as the API shows it.
type VersionView struct {
	ID              int64    `json:"id"`
	Label           string   `json:"label"`
	Main            bool     `json:"main"`
	PickRulesID     int64    `json:"pick_rules_id"`
	PickRulesName   string   `json:"pick_rules_name"`
	LibraryFolderID int64    `json:"library_folder_id"`
	FolderPath      string   `json:"folder_path"`
	DownloaderID    *int64   `json:"downloader_id,omitempty"`
	Category        string   `json:"category,omitempty"`
	KeepUpToDate    bool     `json:"keep_up_to_date"`
	Edition         string   `json:"edition"`
	AudioLanguages  []string `json:"audio_languages"`
	// LookOnly: the Version's Library folder is look-only, so HolyArrs never
	// changes or deletes its files.
	LookOnly bool `json:"look_only"`
	// NewEpisodes is what the Version does with episodes listed later:
	// follow, want or skip.
	NewEpisodes string `json:"new_episodes"`
	// HandsMainTo is the Version that becomes main when this one, the main
	// one, is removed. Left out while main can't go, and in lists.
	HandsMainTo int64 `json:"hands_main_to,omitempty"`
}

func VersionViewOf(ctx context.Context, db database.Querier, v mediafiles.Version) VersionView {
	out := VersionView{ID: v.ID, Label: v.Label, Main: v.IsMain, PickRulesID: v.PickRulesID, LibraryFolderID: v.LibraryFolderID,
		KeepUpToDate: v.KeepUpToDate, Edition: v.Edition, AudioLanguages: v.AudioLanguages, DownloaderID: v.DownloaderID, Category: v.Category}
	if out.AudioLanguages == nil {
		out.AudioLanguages = []string{}
	}
	out.NewEpisodes = "follow"
	if v.NewEpisodes != nil {
		out.NewEpisodes = *v.NewEpisodes
	}
	m, _ := ctx.Value(lookupMemoKey{}).(*lookupMemo)
	if path, ok := m.folder(ctx, db, v.LibraryFolderID); ok {
		out.FolderPath = filepath.Join(path, v.FolderName)
	}
	out.LookOnly = m.lookOnly(ctx, db, v.LibraryFolderID)
	if name, ok := m.rules(ctx, db, v.PickRulesID); ok {
		out.PickRulesName = name
	}
	return out
}

// lookupMemo keeps the Library folder paths and Pick rules names read during
// one request, so listing every Title reads each row once, not per Version.
type lookupMemo struct{ folders, looks, picks map[int64]*string }

type lookupMemoKey struct{}

// WithLookupMemo keeps a memo on ctx for VersionViewOf.
func WithLookupMemo(ctx context.Context) context.Context {
	return context.WithValue(ctx, lookupMemoKey{}, &lookupMemo{folders: map[int64]*string{}, looks: map[int64]*string{}, picks: map[int64]*string{}})
}

// memoRead answers id from seen, or reads it once with get and keeps it
// (a nil memo just reads).
func memoRead(seen map[int64]*string, id int64, get func() (string, bool)) (string, bool) {
	if seen != nil {
		if v, ok := seen[id]; ok {
			return deref(v), v != nil
		}
	}
	v, ok := get()
	if seen != nil {
		if ok {
			seen[id] = &v
		} else {
			seen[id] = nil
		}
	}
	return v, ok
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (m *lookupMemo) folder(ctx context.Context, db database.Querier, id int64) (string, bool) {
	var seen map[int64]*string
	if m != nil {
		seen = m.folders
	}
	return memoRead(seen, id, func() (string, bool) {
		var lf mediafiles.LibraryFolder
		if err := database.Get(ctx, db, "library_folders", id, &lf); err != nil {
			if m != nil {
				m.looks[id] = nil
			}
			return "", false
		}
		if m != nil {
			flag := ""
			if lf.LookOnly {
				flag = "1"
			}
			m.looks[id] = &flag
		}
		return lf.Path, true
	})
}

func (m *lookupMemo) rules(ctx context.Context, db database.Querier, id int64) (string, bool) {
	var seen map[int64]*string
	if m != nil {
		seen = m.picks
	}
	return memoRead(seen, id, func() (string, bool) {
		var pr mediafiles.PickRules
		err := database.Get(ctx, db, "pick_rules", id, &pr)
		return pr.Name, err == nil
	})
}

// lookOnly says whether the Library folder is look-only ("1" in the memo).
func (m *lookupMemo) lookOnly(ctx context.Context, db database.Querier, id int64) bool {
	var seen map[int64]*string
	if m != nil {
		seen = m.looks
	}
	v, _ := memoRead(seen, id, func() (string, bool) {
		var lf mediafiles.LibraryFolder
		if err := database.Get(ctx, db, "library_folders", id, &lf); err != nil {
			return "", false
		}
		if lf.LookOnly {
			return "1", true
		}
		return "", true
	})
	return v == "1"
}

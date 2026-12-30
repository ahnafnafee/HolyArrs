package importer

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A plugin may work on a finished download before it is imported: it answers
// the import check with wait until it is done, then with replace and the
// folder holding what to import. The download itself is never changed.

// recheckEvery is how long an import waits before asking again.
var recheckEvery = time.Minute

const (
	// maxProcessing is how long a download is waited for before the
	// original is imported.
	maxProcessing = 48 * time.Hour
	// maxReplacementFiles stops a folder that is not one download.
	maxReplacementFiles = 10000
)

// ProcessingError says a plugin is still working on the download.
type ProcessingError struct {
	Plugins []string
	Reason  string
	// Files are the files as the plugins first saw them (checkedFiles.marks).
	Files map[string]string
}

func (e *ProcessingError) Error() string {
	if e.Reason != "" {
		return "processing: " + e.Reason
	}
	return "processing by " + strings.Join(e.Plugins, ", ")
}

type checkPlanKey struct{}

// withCheckPlan marks the plan made for a plugin check: archives are
// unpacked for real and kept, so the plugin sees the files to import.
func withCheckPlan(ctx context.Context) context.Context {
	return context.WithValue(ctx, checkPlanKey{}, true)
}

func checkPlanFrom(ctx context.Context) bool {
	on, _ := ctx.Value(checkPlanKey{}).(bool)
	return on
}

type waitingKey struct{}

type waitingState struct {
	plugins []string
	giveUp  bool
	files   map[string]string
}

func withWaiting(ctx context.Context, plugins []string, giveUp bool, files map[string]string) context.Context {
	return context.WithValue(ctx, waitingKey{}, waitingState{plugins, giveUp, files})
}

func waitingFrom(ctx context.Context) waitingState {
	w, _ := ctx.Value(waitingKey{}).(waitingState)
	return w
}

// waitingResult reads what an import Job kept about the plugins it waits for.
func waitingResult(result map[string]any) (plugins []string, since time.Time, files map[string]string) {
	list, _ := result["waiting_on"].([]any)
	for _, v := range list {
		if s, ok := v.(string); ok {
			plugins = append(plugins, s)
		}
	}
	s, _ := result["waiting_since"].(string)
	since, _ = time.Parse(time.RFC3339, s)
	if m, ok := result["checked_files"].(map[string]any); ok {
		files = map[string]string{}
		for k, v := range m {
			files[k], _ = v.(string)
		}
	}
	return plugins, since, files
}

// replacement is the folder a plugin handed back, the files in it, and the
// download's videos no episode fits, which the plugin was not asked for.
type replacement struct {
	dir   string
	files []domain.SeenFile
	left  []mediafiles.PlanStep
}

type replacementKey struct{}

func withReplacement(ctx context.Context, r *replacement) context.Context {
	return context.WithValue(ctx, replacementKey{}, r)
}

func replacementFrom(ctx context.Context) *replacement {
	r, _ := ctx.Value(replacementKey{}).(*replacement)
	return r
}

// reload reads the download again, keeping the import pointed at a
// replacement: the row names the originals.
func (im *Importer) reload(ctx context.Context, d *domain.Download, dr *domain.Downloader) error {
	if err := database.Get(ctx, im.Store.Read(), "downloads", d.ID, d); err != nil {
		return err
	}
	replacementFrom(ctx).apply(d, dr)
	return nil
}

// importable plans the download without placing anything and returns what
// an import would bring in for the waiting Slots: the videos and their side
// files. left are the videos no episode fits. all is false when a waiting
// Slot would get nothing.
func (im *Importer) importable(ctx context.Context, downloadID int64, waiting []int64, by domain.Actor) (files []string, left []mediafiles.PlanStep, all bool) {
	imp, err := im.Import(withCheckPlan(ctx), downloadID, true, by)
	if err != nil {
		return nil, nil, false
	}
	var d domain.Download
	if err := database.Get(ctx, im.Store.Read(), "downloads", downloadID, &d); err != nil {
		return nil, nil, false
	}
	side := ReadSideFiles(ctx, im.Store.Read())
	filled := map[int64]bool{}
	for _, st := range imp.Plan {
		if st.Unmatched {
			left = append(left, st)
		}
		if st.Method != "hardlink" {
			continue
		}
		wanted := false
		for _, id := range st.TargetSlotIDs {
			if slices.Contains(waiting, id) {
				wanted, filled[id] = true, true
			}
		}
		// A dry run also plans Slots of the download another one fills by now.
		// One that is not the download's joins it, and is checked with it.
		if !wanted && slices.ContainsFunc(st.TargetSlotIDs, func(id int64) bool { return slices.Contains(d.SlotIDs, id) }) {
			continue
		}
		files = append(files, st.SourceFile)
		if !side.On {
			continue
		}
		for _, sf := range sidesOf(imp.FromPath, st, imp.Plan, imp.Kind != "movie", side.Types, nil) {
			if !slices.Contains(files, sf.src) {
				files = append(files, sf.src)
			}
		}
	}
	return files, left, len(filled) == len(waiting)
}

// replacementFiles lists the plain files under dir. Links are left out, so
// none can lead the import outside the folder.
func replacementFiles(dir string) ([]domain.SeenFile, error) {
	var out []domain.SeenFile
	err := filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil || !e.Type().IsRegular() {
			return err
		}
		if len(out) == maxReplacementFiles {
			return errors.New("too many files")
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		out = append(out, domain.SeenFile{Name: filepath.ToSlash(rel), Size: info.Size(), Progress: 1, Priority: 1})
		return nil
	})
	if err == nil && len(out) == 0 {
		err = errors.New("the folder holds no files")
	}
	return out, err
}

// apply points the import at the replacement, in memory only: the stored
// download keeps naming its own files.
func (r *replacement) apply(d *domain.Download, dr *domain.Downloader) {
	if r == nil {
		return
	}
	d.SavePath, d.FilesSeen, d.PackFiles = r.dir, slices.Clone(r.files), nil
	dr.PathMap = nil // the folder is already a path on this machine
}

// keepLeft adds the download's own videos no episode fits to a plan of a
// plugin's files, so the download still waits for a person. A plugin's
// copy of one gives way, converted or not: it goes with the plugin's folder.
func keepLeft(ctx context.Context, plan []mediafiles.PlanStep) []mediafiles.PlanStep {
	r := replacementFrom(ctx)
	if r == nil {
		return plan
	}
	own := map[string]bool{}
	for _, st := range r.left {
		own[releaseStem(st.SourceFile)] = true
	}
	plan = slices.DeleteFunc(plan, func(st mediafiles.PlanStep) bool {
		return st.Unmatched && own[releaseStem(st.SourceFile)]
	})
	return append(plan, r.left...)
}

// moveReplacement moves a plugin's files into the Library instead of linking
// them: they are its working output and nothing seeds them.
func moveReplacement(ctx context.Context, plan []mediafiles.PlanStep) {
	if replacementFrom(ctx) == nil {
		return
	}
	for i := range plan {
		if plan[i].Method == "hardlink" {
			plan[i].Move = true
		}
	}
}

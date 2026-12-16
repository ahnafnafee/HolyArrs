package library

import (
	"path/filepath"
	"strings"
	"unicode"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// MainLabel is a new title's main copy label: 4K when it is the 4K copy.
func MainLabel(fourK bool) string {
	if fourK {
		return mediafiles.FourKName
	}
	return "Main"
}

// MainLabelFor is the main copy's label: the label asked for when it is a
// usable one, else MainLabel.
func MainLabelFor(fourK bool, label string) string {
	if !fourK {
		if l, err := CleanLabel(label); err == nil && l != "" {
			return l
		}
	}
	return MainLabel(fourK)
}

// ExistingVersionFolderOK says a folder already on disk, named as another
// app named it, can be kept as a Version's folder: the check adding a
// Version with ExistingFolder makes, so the move's plan can make it first.
func ExistingVersionFolderOK(folder string) bool {
	return folder == strings.TrimSpace(folder) && (customFolderOK(folder) || validFolder(folder) && !strings.Contains(folder, "/"))
}

// NewVersionFolderOK says a folder not on disk yet can be a Version's
// folder: a name every system can create, the check adding a Version
// without ExistingFolder makes.
func NewVersionFolderOK(folder string) bool {
	return folder == strings.TrimSpace(folder) && customFolderOK(folder)
}

// customFolderOK says a Version's own folder name is safe: one folder, or
// folders inside grouping folders written with forward slashes, each a
// plain folder name.
func customFolderOK(folder string) bool {
	if len(folder) > 200 || !validFolder(folder) {
		return false
	}
	for _, seg := range strings.Split(folder, "/") {
		if !filepath.IsLocal(seg) || strings.ContainsAny(seg, `:*?"<>|`) || strings.HasSuffix(seg, ".") || reservedName(seg) || strings.IndexFunc(seg, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) >= 0 {
			return false
		}
	}
	return true
}

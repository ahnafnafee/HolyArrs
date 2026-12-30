package importer

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/files"
)

func copyFile(src, dst string) error { return copyWithProgress(src, dst, nil) }

func copyWithProgress(src, dst string, started func(string)) (err error) {
	in, err := openSource(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := CreateTemp(filepath.Dir(dst), ".holyarrs-", ".part")
	if err != nil {
		return err
	}
	tmp := out.Name()
	activeParts.Store(tmp, true)
	if started != nil {
		started(tmp)
	}
	defer activeParts.Delete(tmp)
	defer os.Remove(tmp)
	if _, err = files.CopyData(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err = out.Sync(); err != nil {
		_ = out.Close()
		return err
	}
	if err = out.Close(); err != nil {
		return err
	}
	if _, err = os.Lstat(dst); err == nil {
		return fmt.Errorf("%s appeared while copying", dst)
	}
	if beforeFinish != nil {
		beforeFinish()
	}
	link := os.Link
	if linkHook != nil {
		link = linkHook
	}
	if err = link(tmp, dst); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("%s appeared while copying", dst)
		}
		// No hardlink here: rename the finished copy into place rather than
		// writing the whole file a second time.
		rerr := renameNoReplace(tmp, dst)
		if rerr == nil {
			return nil
		}
		if errors.Is(rerr, fs.ErrExist) {
			return fmt.Errorf("%s appeared while copying", dst)
		}
		return copyDirect(src, dst)
	}
	return nil
}

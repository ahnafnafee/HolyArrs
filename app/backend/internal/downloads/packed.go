package downloads

import (
	"context"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// PackedReason is why a torrent was dropped by the Pick rules' "packed"
// never-trait: its video sits only inside an archive.
const PackedReason = "skipped: the video is packed in a RAR, ZIP or 7z archive, and the Pick rules say never packed"

// neverPacked reports whether the Pick rules of any of the Slots hold the
// "packed" never-trait.
func (m *Manager) neverPacked(ctx context.Context, slotIDs []int64) bool {
	return mediafiles.SlotsNeverPacked(ctx, m.Store.Read(), slotIDs)
}

// packedOnly reports whether a torrent's files hold an archive and no media
// of a real size: the video can only be inside the archive.
func packedOnly(files []File) bool {
	return len(files) > 0 && !hasMedia(files) && archiveSetSize(files) > 0
}

// torrentFileNames lists the file paths a .torrent file holds, with sizes.
func torrentFileNames(b []byte) []File {
	top, _, err := bdecode(b, 0, 0)
	if err != nil || top.kind != 'd' {
		return nil
	}
	info := dictGet(top, "info")
	if info.kind != 'd' {
		return nil
	}
	name := string(dictGet(info, "name").s)
	files := dictGet(info, "files")
	if files.kind != 'l' {
		return []File{{Name: name, Size: dictGet(info, "length").i}}
	}
	var out []File
	for _, f := range files.l {
		var parts []string
		for _, p := range dictGet(f, "path").l {
			parts = append(parts, string(p.s))
		}
		out = append(out, File{Name: name + "/" + strings.Join(parts, "/"), Size: dictGet(f, "length").i})
	}
	return out
}

func dictGet(v bval, key string) bval {
	for _, kv := range v.d {
		if string(kv.key) == key {
			return kv.val
		}
	}
	return bval{}
}

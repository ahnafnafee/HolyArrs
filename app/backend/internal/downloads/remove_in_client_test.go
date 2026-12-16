package downloads

import (
	"context"
	"testing"
)

// Leave it there ends HolyArrs' record only; the Downloader is not asked.
func TestRemoveLeaveItThere(t *testing.T) {
	w, m, id, eng := seededDownload(t, "qbittorrent", `{}`, Job{Detail: "uploading", Ratio: 2})
	if err := m.Remove(context.Background(), id, RemoveChoice{InClient: InClientLeave}, luis, "luis"); err != nil {
		t.Fatal(err)
	}
	if len(eng.removed) != 0 {
		t.Fatalf("removed %v", eng.removed)
	}
	if d := w.download(t, id); d.State != "cleaned" {
		t.Fatalf("state %s", d.State)
	}
}

// Remove it removes with the files.
func TestRemoveItWithFiles(t *testing.T) {
	_, m, id, eng := seededDownload(t, "qbittorrent", `{}`, Job{Detail: "uploading", Ratio: 2})
	if err := m.Remove(context.Background(), id, RemoveChoice{InClient: InClientRemove}, luis, "luis"); err != nil {
		t.Fatal(err)
	}
	if len(eng.removed) != 1 {
		t.Fatalf("removed %v", eng.removed)
	}
}

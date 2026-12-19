package importer

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// With no plugin that checks imports, the import does not plan twice.
func TestNoCheckingPluginSkipsThePlan(t *testing.T) {
	w := setup(t)
	asked := 0
	im := &Importer{Store: w.s, CheckOn: func() bool { return false }, Check: func(context.Context, CheckAsk) CheckAnswer {
		asked++
		return CheckAnswer{Answer: CheckPass}
	}}
	imp, err := im.Import(context.Background(), w.dlID, false, domain.System)
	if err != nil || imp.State != "done" {
		t.Fatalf("import %v %+v", err, imp)
	}
	if asked != 0 {
		t.Fatalf("asked %d times with no plugin checking", asked)
	}
}

func packedRel(t *testing.T) world {
	fakeDisk(t, 10<<30)
	return packedWorld(t, map[string][]byte{
		"Rel/" + relName + ".rar": rar4(relName+".mkv", video[:1500], len(video), false, true, false, true),
		"Rel/" + relName + ".r00": rar4(relName+".mkv", video[1500:], len(video), true, false, false, false),
	})
}

// A packed release gives the plugin the unpacked video, and the unpack is
// reused by the import and then removed.
func TestPluginIsGivenTheUnpackedVideo(t *testing.T) {
	w := packedRel(t)
	var given []string
	answer := CheckWait
	im := &Importer{Store: w.s, Check: func(_ context.Context, a CheckAsk) CheckAnswer {
		given = a.Import
		return CheckAnswer{Answer: answer, Waiting: []string{"enc"}}
	}}
	_, _ = im.Import(context.Background(), w.dlID, false, domain.System)
	if len(given) != 1 || !strings.Contains(given[0], ".holyarrs-unpack-") || filepath.Ext(given[0]) != ".mkv" {
		t.Fatalf("given %v", given)
	}
	if b, err := os.ReadFile(given[0]); err != nil || !bytes.Equal(b, video) {
		t.Fatalf("unpacked file not kept while waiting: %v", err)
	}
	answer = CheckPass
	imp, err := im.Import(context.Background(), w.dlID, false, domain.System)
	if err != nil || imp.State != "done" {
		t.Fatalf("import %v %+v", err, imp)
	}
	noLeftovers(t, w.dl)
}

func zippedRel(t *testing.T) world {
	fakeDisk(t, 10<<30)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	f, err := zw.Create(relName + ".mkv")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write(video); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return packedWorld(t, map[string][]byte{"Rel/" + relName + ".zip": buf.Bytes()})
}

// A zipped release gives the plugin the unpacked video too, kept while it
// works and reused by the import.
func TestPluginIsGivenTheUnzippedVideo(t *testing.T) {
	w := zippedRel(t)
	var given []string
	answer := CheckWait
	im := &Importer{Store: w.s, Check: func(_ context.Context, a CheckAsk) CheckAnswer {
		given = a.Import
		for _, p := range a.Import {
			if b, err := os.ReadFile(p); err != nil || !bytes.Equal(b, video) {
				t.Errorf("plugin was given %s, not readable: %v", p, err)
			}
		}
		return CheckAnswer{Answer: answer, Waiting: []string{"enc"}}
	}}
	_, _ = im.Import(context.Background(), w.dlID, false, domain.System)
	if len(given) != 1 || !strings.Contains(given[0], ".holyarrs-unpack-") || filepath.Ext(given[0]) != ".mkv" {
		t.Fatalf("given %v", given)
	}
	answer = CheckPass
	imp, err := im.Import(context.Background(), w.dlID, false, domain.System)
	if err != nil || imp.State != "done" {
		t.Fatalf("import %v %+v", err, imp)
	}
	noLeftovers(t, w.dl)
}

// A plugin that turns a zipped release down leaves no unpack behind.
func TestRejectedZippedReleaseLeavesNoUnpack(t *testing.T) {
	w := zippedRel(t)
	im := &Importer{Store: w.s, Check: func(context.Context, CheckAsk) CheckAnswer {
		return CheckAnswer{Answer: CheckReject, Reason: "bad audio"}
	}}
	_, _ = im.Import(context.Background(), w.dlID, false, domain.System)
	noLeftovers(t, w.dl)
}

// A plugin that turns a packed release down leaves no unpack behind.
func TestRejectedPackedReleaseLeavesNoUnpack(t *testing.T) {
	w := packedRel(t)
	im := &Importer{Store: w.s, Check: func(context.Context, CheckAsk) CheckAnswer {
		return CheckAnswer{Answer: CheckReject, Reason: "bad audio"}
	}}
	_, _ = im.Import(context.Background(), w.dlID, false, domain.System)
	noLeftovers(t, w.dl)
}

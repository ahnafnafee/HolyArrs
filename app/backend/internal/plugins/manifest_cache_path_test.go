package plugins

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// A plugin id that climbs out of the plugins folder is never read or written.
func TestManifestCacheRefusesPathIDs(t *testing.T) {
	root := t.TempDir()
	e := &Engine{Dir: filepath.Join(root, "plugins"), Platform: PlatformAMD64}
	if err := os.MkdirAll(filepath.Join(e.Dir, manifestDir), 0o700); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "plugins", "x.json")
	if err := os.WriteFile(outside, []byte(`{"id":"x"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	e.saveManifest("../../evil", []byte("{}"))
	if _, err := os.Stat(filepath.Join(root, "evil.json")); err == nil {
		t.Fatal("saveManifest wrote outside the manifest folder")
	}
	if m := e.readManifest("../x"); m != nil {
		t.Fatal("readManifest followed a path id")
	}
	en := Entry{ID: "../../evil", Version: "1.0.0", ManifestSHA256: "00"}
	if m := e.listedManifest(context.Background(), en); m != nil {
		t.Fatal("listedManifest accepted a path id")
	}
	if safeName("../x") || safeName("a/b") || safeName("") || !safeName("linux-amd64") {
		t.Fatal("safeName misjudged a name")
	}
}

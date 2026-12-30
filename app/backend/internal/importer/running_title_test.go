package importer

import (
	"context"
	"testing"
)

// An update that waits names the one import it waits for.
func TestRunningTitleNamesTheImport(t *testing.T) {
	w, _, _ := upgradeWorld(t, properName, properName, oldSameName)
	importJob(t, w.s, w.dlID, "running")
	if got := RunningTitle(context.Background(), w.s.Read()); got != "Dune: Part Two" {
		t.Fatalf("named %q", got)
	}
	importJob(t, w.s, w.dlID, "queued")
	if got := RunningTitle(context.Background(), w.s.Read()); got != "" {
		t.Fatalf("named %q while nothing runs", got)
	}
}

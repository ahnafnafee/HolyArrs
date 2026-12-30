//go:build linux

package main

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// The network-lock probe launches this very test binary. If TestMain did not
// hand the probe argument to the sandbox helper, the child would run the whole
// suite (and start more probes). The helper has no inherited socket here, so it
// must exit fast without running any test.
func TestTestBinaryDispatchesNetlockProbe(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "__holyarrs-netlock-probe", "1")
	cmd.Env = []string{}
	out, _ := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatal("probe invocation did not exit: the test suite ran instead of the helper")
	}
	if strings.Contains(string(out), "--- ") || strings.Contains(string(out), "PASS") {
		t.Fatalf("probe invocation ran tests: %s", out)
	}
}

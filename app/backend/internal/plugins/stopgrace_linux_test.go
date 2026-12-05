//go:build linux

package plugins

import (
	"os/exec"
	"syscall"
	"testing"
	"time"
)

// A program that exits on SIGTERM is stopped by it, not killed.
func TestStopSendsTermFirst(t *testing.T) {
	cmd := exec.Command("sh", "-c", `trap 'exit 7' TERM; while :; do sleep 0.05; done`)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	p := &execProcess{cmd: cmd, done: make(chan struct{})}
	go func() { p.err = cmd.Wait(); close(p.done) }()
	time.Sleep(200 * time.Millisecond)
	if err := p.Stop(); err != nil {
		t.Fatal(err)
	}
	if code := cmd.ProcessState.ExitCode(); code != 7 {
		t.Fatalf("exit code %d, want 7 (stopped by SIGTERM)", code)
	}
}

// A program that ignores SIGTERM is killed after the grace time.
func TestStopKillsAfterGrace(t *testing.T) {
	old := stopGrace
	stopGrace = 300 * time.Millisecond
	defer func() { stopGrace = old }()
	cmd := exec.Command("sh", "-c", `trap '' TERM; while :; do sleep 0.05; done`)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	p := &execProcess{cmd: cmd, done: make(chan struct{})}
	go func() { p.err = cmd.Wait(); close(p.done) }()
	time.Sleep(200 * time.Millisecond)
	if err := p.Stop(); err != nil {
		t.Fatal(err)
	}
	if ws := cmd.ProcessState.Sys().(syscall.WaitStatus); !ws.Signaled() || ws.Signal() != syscall.SIGKILL {
		t.Fatalf("want SIGKILL, got %v", ws)
	}
}

// A child that ignores SIGTERM is still killed when the main process exits on it.
func TestStopKillsLeftoverChildren(t *testing.T) {
	cmd := exec.Command("sh", "-c", `(trap '' TERM; while :; do sleep 0.05; done) & trap 'exit 0' TERM; while :; do sleep 0.05; done`)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	p := &execProcess{cmd: cmd, done: make(chan struct{})}
	go func() { p.err = cmd.Wait(); close(p.done) }()
	time.Sleep(200 * time.Millisecond)
	pgid := cmd.Process.Pid
	if err := p.Stop(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	if err := syscall.Kill(-pgid, 0); err != syscall.ESRCH {
		t.Fatalf("group still alive after Stop: %v", err)
	}
}

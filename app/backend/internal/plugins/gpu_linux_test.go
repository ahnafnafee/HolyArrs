//go:build linux

package plugins

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"golang.org/x/sys/unix"
)

// Only a plugin with the GPU grant reaches the graphics paths: it may write a
// device, read a library and driver details, and start a dynamically linked
// program. Without the grant none of that works.
func TestLinuxSandboxGPU(t *testing.T) {
	if landlockABI() < 1 {
		t.Skip("kernel has no Landlock; sandbox test skipped")
	}
	root, data, probe := probeDirs(t)
	paths := &gpuPaths{Devices: []string{filepath.Join(root, "dev")}, Libs: []string{filepath.Join(root, "lib")}, Info: []string{filepath.Join(root, "info")}, Proc: []string{filepath.Join(root, "proc")}}
	for _, d := range []string{"dev", "lib", "info", "proc"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, d, "f"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(gpu bool, args ...string) error {
		p, err := (ExecRunner{Sandbox: LinuxSandbox{gpu: paths}}).Start(context.Background(), Spec{Program: probe, Args: args, DataDir: data, GPU: gpu})
		if err != nil {
			t.Fatal(err)
		}
		return p.Wait()
	}
	if err := run(true, "write", filepath.Join(root, "proc", "new")); err == nil {
		t.Error("with the GPU, a file was made in the process folder")
	}
	if err := run(true, "listen"); err != nil {
		t.Errorf("with the GPU, listen: %v", err)
	}
	if err := run(false, "listen"); err == nil {
		t.Error("without the GPU, listen worked")
	}
	for _, c := range []struct {
		op, dir string
		ok      bool
	}{
		{"write", "dev", true}, {"read", "lib", true}, {"read", "info", true},
		{"write", "lib", false}, {"write", "info", false},
		{"write", "proc", true},
	} {
		if err := run(true, c.op, filepath.Join(root, c.dir, "f")); (err == nil) != c.ok {
			t.Errorf("with the GPU, %s %s: err %v", c.op, c.dir, err)
		}
		if err := run(false, c.op, filepath.Join(root, c.dir, "f")); err == nil {
			t.Errorf("without the GPU, %s %s worked", c.op, c.dir)
		}
	}
}

// The real library folders let a dynamically linked program start, which the
// plain sandbox refuses.
func TestLinuxSandboxGPUDynamicProgram(t *testing.T) {
	if landlockABI() < 1 {
		t.Skip("kernel has no Landlock; sandbox test skipped")
	}
	raw, err := os.ReadFile("/usr/bin/true")
	if err != nil {
		t.Skip("no /usr/bin/true")
	}
	root := t.TempDir()
	data, program := filepath.Join(root, "data"), filepath.Join(root, "run-true")
	if err := os.MkdirAll(data, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(program, raw, 0o700); err != nil {
		t.Fatal(err)
	}
	run := func(gpu bool) error {
		p, err := (ExecRunner{Sandbox: LinuxSandbox{}}).Start(context.Background(), Spec{Program: program, DataDir: data, GPU: gpu})
		if err != nil {
			t.Fatal(err)
		}
		return p.Wait()
	}
	if err := run(true); err != nil {
		t.Errorf("with the GPU: %v", err)
	}
	if err := run(false); err == nil {
		t.Error("a dynamic program started without the GPU grant")
	}
}

// NVIDIA's library names its threads as it starts.
func TestLinuxSandboxGPUThreadName(t *testing.T) {
	if landlockABI() < 1 {
		t.Skip("kernel has no Landlock; sandbox test skipped")
	}
	_, data, probe := probeDirs(t)
	for _, gpu := range []bool{true, false} {
		p, err := (ExecRunner{Sandbox: LinuxSandbox{}}).Start(context.Background(), Spec{Program: probe, Args: []string{"write", "/proc/self/comm"}, DataDir: data, GPU: gpu})
		if err != nil {
			t.Fatal(err)
		}
		if err := p.Wait(); (err == nil) != gpu {
			t.Errorf("GPU %t: writing a thread name: %v", gpu, err)
		}
	}
}

// With the network lock a card plugin may listen on a local socket, never a
// network one, and cannot change HolyArrs through /proc.
func TestLinuxSandboxGPUGuards(t *testing.T) {
	requireNetLock(t)
	_, data, probe := probeDirs(t)
	run := func(args ...string) error {
		p, err := (ExecRunner{Sandbox: LinuxSandbox{NetLock: true}}).Start(context.Background(), Spec{Program: probe, Args: args, DataDir: data, GPU: true, SelfAddr: "127.0.0.1:9"})
		if err != nil {
			t.Fatal(err)
		}
		return p.Wait()
	}
	if err := run("listen"); err != nil {
		t.Errorf("local listen: %v", err)
	}
	if err := run("listennet"); err == nil {
		t.Error("the plugin listened where the network reaches it")
	}
	if os.Geteuid() == 0 {
		return // not dumpable does not stop root: no card there (gpuGrant), except in a rootless container
	}
	if d, _ := unix.PrctlRetInt(unix.PR_GET_DUMPABLE, 0, 0, 0, 0); d != 0 {
		t.Errorf("HolyArrs still dumpable: %d", d)
	}
	app := "/proc/" + strconv.Itoa(os.Getpid())
	for _, f := range []string{"oom_score_adj", "comm", "coredump_filter", "clear_refs"} {
		if err := run("openw", app+"/"+f); err == nil {
			t.Errorf("the plugin opened HolyArrs's %s for writing", f)
		}
	}
	if err := run("openw", "/proc/thread-self/comm"); err != nil {
		t.Errorf("own thread name: %v", err)
	}
}

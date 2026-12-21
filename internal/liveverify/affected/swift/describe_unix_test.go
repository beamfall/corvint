// SPDX-License-Identifier: Apache-2.0

//go:build unix

package swift

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Beamfall/corvint/internal/execfile"
)

// SATS-V0-766: a describe that succeeds still leaves no child of its own
// process group running: the group is killed on every exit, not only at the
// timeout or on cancellation.
func TestDescribeKillsTheProcessGroupOnSuccess_SATSV0766(t *testing.T) {
	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	previous, previousUnconfined := describeWritable, describeUnconfined
	describeWritable, describeUnconfined = []string{directory}, true
	t.Cleanup(func() { describeWritable, describeUnconfined = previous, previousUnconfined })
	record := filepath.Join(directory, "child")
	script := "#!/bin/sh\nsleep 120 </dev/null >/dev/null 2>&1 &\necho $! > '" + record + "'\necho '{}'\n"
	executable := filepath.Join(directory, "swift")
	if err := execfile.WriteFile(executable, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, ok := (Language{swift: executable}).runDescribe(context.Background(), directory, t.TempDir()); !ok {
		t.Fatal("describe failed")
	}
	body, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(body)))
	if err != nil || pid <= 0 {
		t.Fatalf("no child pid in %q", body)
	}
	t.Cleanup(func() { syscall.Kill(pid, syscall.SIGKILL) })
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if !processRunning(pid) {
			return
		}
	}
	t.Fatal("a child of describe's process group outlived a successful describe")
}

// processRunning reports whether pid names a process that has not exited.
// A killed child whose parent exited waits for PID 1 to reap it, and a
// container's PID 1 may never do so: that zombie still answers signal 0, so
// it counts as stopped here.
func processRunning(pid int) bool {
	if syscall.Kill(pid, 0) != nil {
		return false
	}
	if stat, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat")); err == nil {
		// The state follows the command name, which closes with the last ')'.
		if end := strings.LastIndexByte(string(stat), ')'); end >= 0 {
			return !strings.HasPrefix(strings.TrimSpace(string(stat[end+1:])), "Z")
		}
	}
	output, err := exec.Command("/bin/ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output() //nolint:gosec // G204: a fixed tool, the pid as a decimal argument.
	if err != nil {
		return true
	}
	state := strings.TrimSpace(string(output))
	return state != "" && !strings.HasPrefix(state, "Z")
}

// SATS-V0-766: the liveness check behind the group-kill test treats a
// zombie as stopped and a process that still runs as running.
func TestProcessRunningSeesZombiesAsStopped_SATSV0766(t *testing.T) {
	child := exec.Command("/bin/sleep", "120")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	pid := child.Process.Pid
	t.Cleanup(func() { _ = child.Process.Kill(); _ = child.Wait() })
	if !processRunning(pid) {
		t.Fatal("a running child must count as running")
	}
	if err := child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	// Unreaped until Wait, the killed child is a zombie that answers signal 0.
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if !processRunning(pid) {
			return
		}
	}
	t.Fatal("an unreaped killed child must count as stopped")
}

// SPDX-License-Identifier: Apache-2.0

//go:build unix

package swift

import (
	"context"
	"os"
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
		if syscall.Kill(pid, 0) != nil {
			return
		}
	}
	t.Fatal("a child of describe's process group outlived a successful describe")
}

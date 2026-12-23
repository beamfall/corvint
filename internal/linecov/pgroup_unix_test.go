//go:build unix

// SPDX-License-Identifier: Apache-2.0

package linecov

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// GLS-V0-008: tests signalling their group cannot kill the collector, and
// cancellation closes descendant-held pipes without waiting for WaitDelay.
func TestCollectorProcessGroup(t *testing.T) {
	cmd := exec.CommandContext(context.Background(), "sh", "-c", "kill -TERM 0")
	if err := RunIsolated(cmd); err == nil {
		t.Fatal("group signal did not terminate the test process")
	}
	// A successful parent leaving a descendant is still incomplete.
	cmd = exec.CommandContext(context.Background(), "sh", "-c", "sleep 60 </dev/null >/dev/null 2>&1 &")
	unfinished, err := runIsolated(cmd, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !unfinished {
		t.Fatal("unfinished process tree was accepted as complete")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	cmd = exec.CommandContext(ctx, "sh", "-c", "sleep 60 & wait")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	cmd.WaitDelay = 5 * time.Second
	start := time.Now()
	if err := RunIsolated(cmd); err == nil {
		t.Fatal("cancelled test passed")
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("descendant held output after cancellation: %s", elapsed)
	}
}

// GLS-V0-008: RunIsolated kills a cancelled command's whole process group and
// does not wait on an output pipe a descendant still holds.
func TestRunIsolatedKillsTheGroupOnCancel(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	var out bytes.Buffer
	cmd := exec.CommandContext(ctx, "sh", "-c", "sleep 60 & echo $!; wait")
	cmd.Stdout = &out
	start := time.Now()
	if err := RunIsolated(cmd); err == nil {
		t.Fatal("cancelled command passed")
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("descendant held the command after cancellation: %s", elapsed)
	}
	child, err := strconv.Atoi(strings.TrimSpace(out.String()))
	if err != nil {
		t.Fatalf("child pid not reported: %q", out.String())
	}
	deadline := time.Now().Add(5 * time.Second)
	for syscall.Kill(child, 0) == nil {
		if time.Now().After(deadline) {
			syscall.Kill(child, syscall.SIGKILL)
			t.Fatalf("descendant %d survived cancellation", child)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// LPCV-V0-7601: an exec audit the collector cannot read may name an
// uninstrumented child, so the test yields no record.
func TestUnreadableExecAuditYieldsNoRecord(t *testing.T) {
	requireGo(t)
	if os.Geteuid() == 0 {
		t.Skip("root reads a file whatever its mode")
	}
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"go.mod":        fixture["go.mod"],
		"um/um.go":      "package um\n\nfunc U() {}\n",
		"um/um_test.go": "package um\n\nimport (\n\t\"os\"\n\t\"os/exec\"\n\t\"syscall\"\n\t\"testing\"\n)\n\nfunc TestU(t *testing.T) {\n\tos.Getenv(\"HOME\") // creates the readable environment audit\n\told := syscall.Umask(0o777)\n\terr := exec.Command(\"true\").Run()\n\tsyscall.Umask(old)\n\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n\tU()\n}\n",
	})
	out, err := Collect(context.Background(), root, CollectOptions{
		Module: "example.com/m", Packages: []string{"um"}, Work: t.TempDir(),
		Timeout: time.Minute, SuiteTimeout: time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) == 0 {
		t.Fatal("no outcome")
	}
	for _, o := range out {
		if o.Record != nil || !strings.Contains(o.Divergent, "exec-audit") {
			t.Errorf("%s kept a record over an unreadable exec audit: %+v", o.Name, o)
		}
	}
}

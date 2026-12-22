// SPDX-License-Identifier: Apache-2.0

//go:build unix

package docsenvelope

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Beamfall/corvint/internal/execfile"
	"github.com/Beamfall/corvint/internal/versionline"
)

// CMS-V0-002, V1-5239: the probe leaves no process behind. A corvint-docs that hangs is ended with
// its descendants, and one that answers while a descendant still holds its stdout is compared.
func TestCMSV0002ProbeLeavesNoProcess(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("needs process groups")
	}
	self := versionline.Line{Name: "Corvint", Version: "1.0.0"}
	for _, test := range []struct {
		name, body, refusal string
		wait                time.Duration
	}{
		{"hanging", "wait", "", 2 * time.Second},
		{"answered", "echo corvint-docs 9.9.9", "corvint-docs is version 9.9.9", time.Minute},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			sibling, pidFile := filepath.Join(dir, "corvint-docs"), filepath.Join(dir, "pid")
			script := "#!/bin/sh\nsleep 300 &\necho $! > '" + pidFile + ".new' && mv '" + pidFile + ".new' '" + pidFile + "'\n" + test.body + "\n"
			if err := execfile.WriteFile(sibling, []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), test.wait)
			defer cancel()
			got := CheckSibling(ctx, sibling, nil, self)
			if (test.refusal == "") != (got.Refusal == "") || !strings.Contains(got.Refusal, test.refusal) || (got.Warning == "") != (test.refusal != "") {
				t.Errorf("handshake %+v", got)
			}
			raw, err := os.ReadFile(pidFile)
			if err != nil {
				t.Skipf("the stand-in did not start its descendant in time: %v", err)
			}
			pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
			if err != nil {
				t.Fatal(err)
			}
			// The descendant was killed; its new parent reaps it a moment later.
			for range 100 {
				if syscall.Kill(pid, 0) != nil {
					return
				}
				time.Sleep(50 * time.Millisecond)
			}
			_ = syscall.Kill(pid, syscall.SIGKILL)
			t.Errorf("descendant %d outlived the probe", pid)
		})
	}
}

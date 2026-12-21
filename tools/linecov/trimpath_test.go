// SPDX-License-Identifier: Apache-2.0
package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/linecov"
)

// TestTrimpathCollect builds linecov the way the Linecov index workflow does,
// with -trimpath, and collects without GOROOT in the environment: the stdlib
// sources the collector overlay patches must come from the go command's
// GOROOT, not runtime.GOROOT, which such a build reports as "" (V1-5647).
func TestTrimpathCollect(t *testing.T) {
	if testing.Short() {
		t.Skip("builds linecov and collects a module")
	}
	bin := filepath.Join(t.TempDir(), "linecov")
	build := exec.Command("go", "build", "-trimpath", "-buildvcs=false", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build -trimpath: %v: %s", err, out)
	}
	root := module(t)
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GOROOT=") && !strings.HasPrefix(kv, "GOFLAGS=") {
			env = append(env, kv)
		}
	}
	out := filepath.Join(t.TempDir(), "part.idx")
	cmd := exec.Command(bin, "collect", "-root", root, "-packages", "p", "-parallel", "1", "-work", t.TempDir(), "-out", out)
	cmd.Env = env
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("collect from a -trimpath build: %v: %s", err, b)
	}
	// A written index alone does not show a test ran: collect skips outcomes
	// without records, so require the passing test's record.
	ix, err := linecov.Load(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, rec := range ix.Tests {
		if rec.Name == "TestPass" {
			return
		}
	}
	t.Fatalf("index records no TestPass: %+v", ix.Tests)
}

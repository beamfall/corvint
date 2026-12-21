//go:build darwin || linux

// SPDX-License-Identifier: Apache-2.0
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/sessiontest"
)

// STR-V0-5802 (V1-5802): the planner indexes a directory whose only Go file
// is excluded by a build constraint and go list ./... omits it. The bound run
// passes with the directory present and names it as not tested.
func TestSTRV05802CLIExcludedPackage(t *testing.T) {
	root := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	affectedGit(t, root, "init", "-q")
	affectedGit(t, root, "config", "user.name", "Test")
	affectedGit(t, root, "config", "user.email", "test@example.test")
	write("go.mod", "module example.test/r\n\ngo 1.27\n")
	write("a/a.go", "package a\n\nfunc A() int { return 1 }\n")
	test := "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) { _ = A() }\n"
	write("a/a_test.go", test)
	write("gen/gen.go", "//go:build ignore\n\npackage main\n\nfunc main() {}\n")
	affectedGit(t, root, "add", ".")
	affectedGit(t, root, "commit", "-qm", "base")
	base := strings.TrimSpace(affectedGit(t, root, "rev-parse", "HEAD"))
	write("a/a_test.go", test+"\nfunc TestB(t *testing.T) { _ = A() }\n")
	affectedGit(t, root, "commit", "-qam", "second test")

	manifest := filepath.Join(t.TempDir(), "m.json")
	if code, _, stderr := runCLI(t, "--root", root, "test", "--base", base, "--dry-run", "--summary", "--manifest", manifest); code != 0 {
		t.Fatalf("dry run code %d stderr %q", code, stderr)
	}
	code, _, stderr := runCLI(t, "--root", root, "test", "--base", base, "--manifest", manifest)
	const entry = "go:example.test/r/gen: build constraints exclude every Go file; not built or tested"
	if code != 0 || strings.Count(stderr, "corvint-test: EXCLUDED "+entry+"\n") != 1 {
		t.Fatalf("run code %d stderr %q", code, stderr)
	}
	receipt := readSessionReceipt(t, filepath.Join(root, ".git", "corvint", "test-run.json"))
	if receipt.Result != sessiontest.ResultPass || len(receipt.Excluded) != 1 || receipt.Excluded[0] != entry ||
		!strings.HasPrefix(receipt.Summary, "selected units passed: 1 of 1; ") {
		t.Fatalf("receipt %+v", receipt)
	}

	// A run whose only unit is an excluded package says it tested nothing, on
	// stderr, in its receipt and in the verify-shards result.
	head := strings.TrimSpace(affectedGit(t, root, "rev-parse", "HEAD"))
	write("live/live.go", "//go:build dev_live\n\npackage live\n")
	write("live/live_test.go", "//go:build dev_live\n\npackage live\n\nimport \"testing\"\n\nfunc TestLive(t *testing.T) {}\n")
	affectedGit(t, root, "add", ".")
	affectedGit(t, root, "commit", "-qm", "tagged package")
	manifest = filepath.Join(t.TempDir(), "m.json")
	receiptPath := filepath.Join(t.TempDir(), "r.json")
	if code, _, stderr := runCLI(t, "--root", root, "test", "--base", head, "--dry-run", "--summary", "--manifest", manifest); code != 0 {
		t.Fatalf("dry run code %d stderr %q", code, stderr)
	}
	if code, _, stderr := runCLI(t, "--root", root, "test", "--base", head, "--manifest", manifest, "--receipt", receiptPath); code != 0 ||
		!strings.Contains(stderr, "selected units passed: 0 of 1; 1 excluded by build constraints, not tested; ") {
		t.Fatalf("excluded-only run code %d stderr %q", code, stderr)
	}
	code, stdout, stderr := runCLI(t, "--root", root, "test", "verify-shards", "--manifest", manifest, receiptPath)
	if code != 0 || !strings.Contains(stdout, `"excluded":["go:example.test/r/live"]`) || !strings.Contains(stdout, `"result":"PASS"`) {
		t.Fatalf("verify-shards code %d stdout %q stderr %q", code, stdout, stderr)
	}
}

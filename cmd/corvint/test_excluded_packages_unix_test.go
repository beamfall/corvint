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

	// The package is outside the selected units, so no outcome names it; the
	// fan-in still does, from the receipt.
	receiptPath := filepath.Join(root, ".git", "corvint", "test-run.json")
	code, stdout, stderr := runCLI(t, "test", "verify-shards", "--manifest", manifest, receiptPath)
	if code != 0 || !strings.Contains(stdout, `"excluded":["go:example.test/r/gen"]`) || !strings.Contains(stdout, `"result":"PASS"`) {
		t.Fatalf("verify-shards code %d stdout %q stderr %q", code, stdout, stderr)
	}

	// A change to a package whose tag nothing declares selects only that
	// package. Its failing test never ran, so neither the run nor the fan-in
	// passes.
	head := strings.TrimSpace(affectedGit(t, root, "rev-parse", "HEAD"))
	write("live/live.go", "//go:build dev_live\n\npackage live\n")
	write("live/live_test.go", "//go:build dev_live\n\npackage live\n\nimport \"testing\"\n\nfunc TestLive(t *testing.T) { t.Fatal() }\n")
	affectedGit(t, root, "add", ".")
	affectedGit(t, root, "commit", "-qm", "tagged package")
	stderr, stdout = untestedRun(t, root, head, "example.test/r/live")
	if !strings.Contains(stderr, "selected units passed: 0 of 1; 1 excluded by build constraints, not tested; ") {
		t.Fatalf("narrowed stderr %q", stderr)
	}
	if !strings.Contains(stdout, `"excluded":["go:example.test/r/gen","go:example.test/r/live"]`) {
		t.Fatalf("narrowed verify-shards %q", stdout)
	}
}

// untestedRun plans, runs and verifies one change whose only Go package is
// excluded: every step after the plan is INCOMPLETE and names it.
func untestedRun(t *testing.T, root, base, pkg string) (stderr, verified string) {
	t.Helper()
	manifest, receipt := filepath.Join(t.TempDir(), "m.json"), filepath.Join(t.TempDir(), "r.json")
	if code, _, stderr := runCLI(t, "--root", root, "test", "--base", base, "--dry-run", "--summary", "--manifest", manifest); code != 0 {
		t.Fatalf("dry run code %d stderr %q", code, stderr)
	}
	reason := "no selected Go package was tested: build constraints exclude them all (" + pkg + "); declare the build tag in goFlags, or run the full gate"
	code, _, stderr := runCLI(t, "--root", root, "test", "--base", base, "--manifest", manifest, "--receipt", receipt)
	if code != testCommandExit[sessiontest.ResultIncomplete] || !strings.Contains(stderr, "corvint-test: INCOMPLETE "+reason+"\n") {
		t.Fatalf("run code %d stderr %q", code, stderr)
	}
	code, verified, _ = runCLI(t, "test", "verify-shards", "--manifest", manifest, receipt)
	if code != testCommandExit[sessiontest.ResultIncomplete] || !strings.Contains(verified, reason) {
		t.Fatalf("verify-shards code %d stdout %q", code, verified)
	}
	return stderr, verified
}

// STR-V0-5802: a mistyped build tag on the only package of a module leaves a
// FULL run nothing to test, as go test ./... itself reports.
func TestSTRV05802CLIFullRunTestsNothing(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		"go.mod":    "module example.test/r\n\ngo 1.27\n",
		"a.go":      "//go:build darwn\n\npackage r\n",
		"a_test.go": "//go:build darwn\n\npackage r\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) { t.Fatal() }\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	affectedGit(t, root, "init", "-q")
	affectedGit(t, root, "config", "user.name", "Test")
	affectedGit(t, root, "config", "user.email", "test@example.test")
	affectedGit(t, root, "add", ".")
	affectedGit(t, root, "commit", "-qm", "base")
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.test/r\n\ngo 1.27\n\n// dirty\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stderr, _ := untestedRun(t, root, strings.TrimSpace(affectedGit(t, root, "rev-parse", "HEAD")), "example.test/r")
	if !strings.Contains(stderr, "FULL units passed: 0 of 1; 1 excluded by build constraints, not tested") {
		t.Fatalf("stderr %q", stderr)
	}
}

// STR-V0-5802: the declared Go suite records its exclusions with no outcome.
// verify-shards lists each once, and only the build exclusions: a nested
// module left out for its own reason (STR-V0-069) is not one.
func TestSTRV05802CLIVerifyListsReceiptExclusions(t *testing.T) {
	source := sessiontest.SourceIdentity{Head: "h", Paths: []sessiontest.PathDigest{}, Tree: "t"}
	digest := func(value any) string {
		t.Helper()
		sum, err := sessiontest.Digest(value)
		if err != nil {
			t.Fatal(err)
		}
		return sum
	}
	const suffix = ": build constraints exclude every Go file; not built or tested"
	m := sessiontest.Manifest{
		Checks: []string{}, Excluded: []string{"go:example.test/r/nested: a dependent nested module"}, Incomplete: []string{},
		Profile: sessiontest.ManifestProfile, RunnerProfile: sessiontest.ProfileLocal, Scope: sessiontest.ScopeFull,
		ShardCount: 2, Source: source, SourceDigest: digest(source),
		Units: []sessiontest.Unit{
			{Adapter: sessiontest.AdapterDeclared, Slice: sessiontest.SliceWhole, Unit: "declared:go"},
			{Adapter: sessiontest.AdapterDeclared, Shard: 1, Slice: sessiontest.SliceWhole, Unit: "declared:vet"},
		},
	}
	dir := t.TempDir()
	write := func(name string, value any) string {
		t.Helper()
		encoded, err := sessiontest.Encode(value)
		if err == nil {
			err = sessiontest.WriteFile(filepath.Join(dir, name), encoded)
		}
		if err != nil {
			t.Fatal(err)
		}
		return filepath.Join(dir, name)
	}
	args := []string{"test", "verify-shards", "--manifest", write("m.json", m)}
	for shard, unit := range m.Units {
		receipt := sessiontest.NewReceipt(m, digest(m), shard, "corvint test")
		receipt.Excluded = append(receipt.Excluded, "go:example.test/r/z"+suffix, "go:example.test/r/gen"+suffix)
		receipt.Invocations = []sessiontest.Invocation{{
			Adapter: unit.Adapter, AdapterManifest: sessiontest.AdapterManifests()[unit.Adapter].Profile, Argv: []string{"go"},
			Outcomes: []sessiontest.Outcome{{Outcome: sessiontest.OutcomePass, Slice: unit.Slice, Unit: unit.Unit}},
		}}
		args = append(args, write(unit.Unit[len("declared:"):]+".json", sessiontest.Finish(receipt, m)))
	}
	code, stdout, stderr := runCLI(t, args...)
	if code != 0 || !strings.Contains(stdout, `"excluded":["go:example.test/r/gen","go:example.test/r/z"]`) || !strings.Contains(stdout, `"result":"PASS"`) {
		t.Fatalf("verify-shards code %d stdout %q stderr %q", code, stdout, stderr)
	}
}

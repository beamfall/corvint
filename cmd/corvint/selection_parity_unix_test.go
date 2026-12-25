// SPDX-License-Identifier: Apache-2.0

//go:build darwin || linux

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/gateselect"
	"github.com/Beamfall/corvint/internal/testid"
)

// parityCISet is the package set CI's selector (internal/gateselect, run there
// as tools/gate-affected-select) takes from one full affected receipt; every
// package of the module when it falls back.
func parityCISet(t *testing.T, root, receipt string) []string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "affected.json")
	if err := os.WriteFile(path, []byte(receipt), 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err := gateselect.ReadPlan(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := gateselect.SelectQualified(plan, "example.test/m", root)
	verdict := lines[len(lines)-1]
	if strings.HasPrefix(verdict, "FALLBACK ") {
		return []string{"example.test/m/a", "example.test/m/b"}
	}
	packages := strings.Fields(strings.TrimPrefix(verdict, "run "))
	if !strings.HasPrefix(verdict, "run ") || len(packages) == 0 {
		t.Fatalf("CI selector verdict %q", verdict)
	}
	slices.Sort(packages)
	return packages
}

// parityHeavySet is the package set of the commands script/heavy.sh --plan
// prints for a manifest.
func parityHeavySet(t *testing.T, root, manifest string) []string {
	t.Helper()
	script, err := filepath.Abs("../../script/heavy.sh")
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command("bash", script, "--plan", manifest)
	command.Dir = root
	// heavy.sh runs tools/selection-miss, so it needs the Go tool that the
	// session fixture's fake, first on PATH, hides.
	_, path, _ := strings.Cut(os.Getenv("PATH"), string(os.PathListSeparator))
	command.Env = append(os.Environ(), "PATH="+path)
	var stderr strings.Builder
	command.Stderr = &stderr
	out, err := command.Output()
	if err != nil {
		t.Fatalf("heavy.sh --plan: %v %s%s", err, out, stderr.String())
	}
	var packages []string
	for _, word := range strings.Fields(string(out)) {
		if directory, local := strings.CutPrefix(strings.Trim(word, "'"), "./"); local {
			packages = append(packages, "example.test/m/"+directory)
		}
	}
	slices.Sort(packages)
	return slices.Compact(packages)
}

// RSP-V0-038: for the same base, head and policy, `corvint test` runs every
// package CI's selector runs, and script/heavy.sh --plan prints every package
// `corvint test` runs. The cases cover a source change, a test-only change, a
// change the planner cannot attribute, and a seeded confirmed miss.
func TestRSPV0038LocalSelectionIsNeverNarrowerThanCI(t *testing.T) {
	for name, c := range map[string]struct {
		policy, path, body string
		want               int
	}{
		"source change":      {"", "a/a.go", "package a\n\nfunc A() int { return 5 }\n", 1},
		"test change":        {"", "b/b_test.go", "package b\n\nimport \"testing\"\n\nfunc TestB(t *testing.T) { _ = B() + 1 }\n", 1},
		"module change":      {"", "go.mod", "module example.test/m\n\ngo 1.27.0\n", 2},
		"seeded Go miss":     {missPolicy(testid.Go), "a/a.go", "package a\n\nfunc A() int { return 5 }\n", 2},
		"seeded Jest miss":   {missPolicy(testid.Jest), "a/a.go", "package a\n\nfunc A() int { return 5 }\n", 1},
		"unreadable policy":  {"{", "a/a.go", "package a\n\nfunc A() int { return 5 }\n", 2},
		"unattributed input": {"", "a/data.bin", "\x00\x01", 1},
	} {
		t.Run(name, func(t *testing.T) {
			root, _, _ := missFixture(t, c.policy)
			base := strings.TrimSpace(affectedGit(t, root, "rev-parse", "HEAD"))
			if err := os.WriteFile(filepath.Join(root, c.path), []byte(c.body), 0o644); err != nil {
				t.Fatal(err)
			}
			affectedGit(t, root, "add", "-A")
			affectedGit(t, root, "commit", "-qm", name)
			head := strings.TrimSpace(affectedGit(t, root, "rev-parse", "HEAD"))
			stubSelfBuildInfo(t, selfBinaryInfo("example.test/m", head))

			code, receipt, stderr := runCLI(t, "--root", root, "affected", "--base", base, "--full")
			if code != 0 {
				t.Fatalf("affected: exit %d %s", code, stderr)
			}
			ci := parityCISet(t, root, receipt)
			manifest := filepath.Join(t.TempDir(), "manifest.json")
			if code, _, stderr := runCLI(t, "--root", root, "test", "--base", base, "--dry-run", "--manifest", manifest); code != 0 && code != 3 {
				t.Fatalf("test --dry-run: exit %d %s", code, stderr)
			}
			local := goUnits(readManifest(t, manifest))
			for index := range local {
				local[index] = strings.TrimPrefix(local[index], "go:")
			}
			heavy := parityHeavySet(t, root, manifest)
			for _, pkg := range ci {
				if !slices.Contains(local, pkg) {
					t.Errorf("corvint test leaves out %s, which CI runs (CI %v, local %v)", pkg, ci, local)
				}
			}
			for _, pkg := range local {
				if !slices.Contains(heavy, pkg) {
					t.Errorf("heavy.sh --plan leaves out %s (local %v, plan %v)", pkg, local, heavy)
				}
			}
			if len(ci) != c.want {
				t.Errorf("CI runs %v, want %d packages", ci, c.want)
			}
		})
	}
}

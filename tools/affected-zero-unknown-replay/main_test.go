// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/execfile"
)

func replayFixture() (safetyReceipt, plan, plan, map[string]map[int]bool) {
	old := plan{Selected: []selection{{UnitID: "go:a", Tests: []string{"a_test.go"}}}, Excluded: []selection{{UnitID: "go:b"}}, Unknown: []unknown{}}
	now := old
	r := safetyReceipt{Format: recordFormat, Merge: strings.Repeat("a", 40), Parent: strings.Repeat("b", 40), MutationComplete: true,
		ParentSuite: suite{Revision: strings.Repeat("b", 40), Complete: true, Inventory: []string{"go:a", "go:b"}, Results: []observation{{"go:a", "TestA", "pass"}, {"go:b", "TestB", "pass"}}},
		MergeSuite:  suite{Revision: strings.Repeat("a", 40), Complete: true, Inventory: []string{"go:a", "go:b"}, Results: []observation{{"go:a", "TestA", "pass"}, {"go:b", "TestB", "pass"}}},
		Mutants:     []mutant{{ID: "mutant-1", Side: "merge", Path: "a.go", Line: 2, KilledBy: []observation{{Unit: "go:a", Test: "TestA"}}}},
	}
	return r, old, now, map[string]map[int]bool{"merge:a.go": {2: true}, "parent:a.go": {2: true}}
}

// AZU-V0-8903: additive/symbol exclusions are part of complete external
// suite inventories, and remain subject to the same unsafe-drop check.
func TestSafetyIncludesAdditiveExclusions_AZU_V0_8903(t *testing.T) {
	r, old, _, lines := replayFixture()
	var now plan
	if err := json.Unmarshal([]byte(`{"selected":[{"unitId":"go:a"}],"excluded":[],"goAdditiveExcluded":[{"unitId":"go:b","through":"go:a"}],"unknown":[]}`), &now); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(r)
	if got := safety(body, r.Merge, r.Parent, old, now, lines); got.Status != "OBSERVED_NO_MISS" {
		t.Fatalf("complete additive inventory refused: %+v", got)
	}
	r.MergeSuite.Results[1].Outcome = "fail"
	body, _ = json.Marshal(r)
	if got := safety(body, r.Merge, r.Parent, old, now, lines); got.Status != "UNSAFE_DROP" {
		t.Fatalf("additively excluded differing outcome admitted: %+v", got)
	}
}

// AZU-V0-009/8903: an extended frozen list through its newest merge must
// not append that merge twice, while duplicate supplied rows still refuse.
func TestReplayGrowingFrozenList_AZU_V0_8903(t *testing.T) {
	root := t.TempDir()
	gitOK := func(args ...string) string {
		t.Helper()
		out, err := git(root, args...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	gitOK("init", "--initial-branch=main")
	gitOK("config", "user.name", "Russell Lewis")
	gitOK("config", "user.email", "me@russe11.com")
	gitOK("commit", "--allow-empty", "-m", "root")
	merge := func(branch string) string {
		t.Helper()
		gitOK("checkout", "-b", branch)
		gitOK("commit", "--allow-empty", "-m", branch)
		gitOK("checkout", "main")
		gitOK("merge", "--no-ff", "-m", "merge "+branch, branch)
		return gitOK("rev-parse", "HEAD")
	}
	anchor, newest := merge("first"), merge("second")
	for _, refs := range [][]string{{anchor}, {anchor, newest}} {
		got, tip, used, err := replayMerges(root, refs, newest)
		if err != nil || tip != newest || used != anchor || !slices.Equal(got, []string{anchor, newest}) {
			t.Fatalf("growing list %v: got %v through %s: %v", refs, got, tip, err)
		}
	}
	if _, _, _, err := replayMerges(root, []string{anchor, newest, newest}, newest); err == nil || err.Error() != "duplicate frozen merge "+newest {
		t.Fatalf("supplied duplicate accepted: %v", err)
	}
}

// AZU-V0-10043: rewriting history changes every commit ID. The later merges
// then follow the one merge with the anchor's tree and first-parent tree; no
// such merge, or two, is refused.
func TestReplayFollowsRewrittenHistory_AZU_V0_10043(t *testing.T) {
	root := t.TempDir()
	gitOK := func(args ...string) string {
		t.Helper()
		out, err := git(root, args...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	gitOK("init", "--initial-branch=main")
	gitOK("config", "user.name", "Replay")
	gitOK("config", "user.email", "replay@example.test")
	trees := map[string]string{}
	for _, name := range []string{"zero", "one", "two"} {
		if err := os.WriteFile(filepath.Join(root, "file"), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
		gitOK("add", "file")
		trees[name] = gitOK("write-tree")
	}
	commit := func(tree, message string, parents ...string) string {
		t.Helper()
		args := []string{"commit-tree", trees[tree], "-m", message}
		for _, parent := range parents {
			args = append(args, "-p", parent)
		}
		return gitOK(args...)
	}
	history := func(message string) (string, string) {
		base := commit("zero", message)
		anchor := commit("one", "anchor", base, commit("one", "side", base))
		return anchor, commit("two", "later", anchor, commit("two", "side", anchor))
	}
	frozen, _ := history("original")
	copied, later := history("rewritten")
	if frozen == copied {
		t.Fatal("fixture histories are not distinct")
	}
	got, _, used, err := replayMerges(root, []string{frozen}, later)
	if err != nil || used != copied || !slices.Equal(got, []string{frozen, later}) {
		t.Fatalf("rewritten history: merges %v after %s: %v", got, used, err)
	}
	unrelated := commit("two", "same tree, other parent", commit("two", "base"), commit("one", "side"))
	undone := commit("zero", "undo", later)
	twice := commit("one", "again", undone, commit("one", "side", undone))
	for name, tip := range map[string]string{"no copy": unrelated, "two copies": twice} {
		if got, _, used, err := replayMerges(root, []string{frozen}, tip); err == nil {
			t.Errorf("%s: accepted %v after %s", name, got, used)
		}
	}
}

// AZU-V0-009, AZU-V0-8903: mutating selection must fail the same checker CI
// uses, both for changed full-suite outcomes and changed-line mutant killers.
func TestSafetyRejectsUnsafeDrop_AZU_V0_8903(t *testing.T) {
	for _, kind := range []string{"outcome", "mutant", "both"} {
		t.Run(kind, func(t *testing.T) {
			r, old, now, lines := replayFixture()
			if kind == "outcome" || kind == "both" {
				r.MergeSuite.Results[1].Outcome = "fail"
			}
			if kind == "mutant" || kind == "both" {
				r.Mutants[0].KilledBy = append(r.Mutants[0].KilledBy, observation{Unit: "go:b", Test: "TestB"})
			}
			body, _ := json.Marshal(r)
			got := safety(body, r.Merge, r.Parent, old, now, lines)
			if got.Status != "UNSAFE_DROP" || len(got.Misses) == 0 {
				t.Fatalf("unsafe selection admitted: %+v", got)
			}
			now.Selected = append(now.Selected, selection{UnitID: "go:b"})
			now.Excluded = []selection{}
			body, _ = json.Marshal(r)
			if fixed := safety(body, r.Merge, r.Parent, old, now, lines); fixed.Status != "OBSERVED_NO_MISS" {
				t.Fatalf("repair rejected: %+v", fixed)
			}
		})
	}
}

// AZU-V0-009, AZU-V0-9900: an ownership-only selection runs one test of its
// package. Another test in that package changing outcome or killing a mutant
// is not caught by it, and an unevaluable filter refuses safety success.
func TestSafetyHonorsSelectionTestFilter_AZU_V0_009(t *testing.T) {
	ratchet := []string{"go", "test", "-run", "^(TestOwnershipAuditRatchet_AZU_V0_002)$", "a"}
	for _, kind := range []string{"outcome", "mutant"} {
		t.Run(kind, func(t *testing.T) {
			r, old, now, lines := replayFixture()
			now.Selected = []selection{{UnitID: "go:a", Tests: []string{"a_test.go"}, Argv: ratchet}}
			r.ParentSuite.Results = append(r.ParentSuite.Results, observation{"go:a", "TestOwnershipAuditRatchet_AZU_V0_002", "pass"})
			r.MergeSuite.Results = append(r.MergeSuite.Results, observation{"go:a", "TestOwnershipAuditRatchet_AZU_V0_002", "pass"})
			if kind == "outcome" {
				r.Mutants[0].KilledBy[0].Test = "TestOwnershipAuditRatchet_AZU_V0_002"
				r.MergeSuite.Results[0].Outcome = "fail"
			}
			body, _ := json.Marshal(r)
			got := safety(body, r.Merge, r.Parent, old, now, lines)
			want := map[string]string{"outcome": "outcome:go:a:TestA", "mutant": "mutant:merge:a.go:2:go:a:TestA"}[kind]
			if got.Status != "UNSAFE_DROP" || !slices.Equal(got.Misses, []string{want}) {
				t.Fatalf("filtered-out test counted as run: %+v", got)
			}
			for _, argv := range [][]string{nil, {"go", "test", "-run", "TestA|TestOwnership", "a"}, {"go", "test", "-test.run=^(TestA|TestOwnershipAuditRatchet_AZU_V0_002)$", "-count=1", "a"}} {
				now.Selected[0].Argv = argv
				if got := safety(body, r.Merge, r.Parent, old, now, lines); got.Status != "OBSERVED_NO_MISS" {
					t.Fatalf("matching filter %q rejected: %+v", argv, got)
				}
			}
			for _, argv := range [][]string{
				{"go", "test", "-run", "TestA/sub", "a"},
				{"go", "test", "-run", "TestA", "-skip", "TestB", "a"},
				{"go", "test", "-run", "TestA", "-run", "TestB", "a"},
				{"go", "test", "-list", ".", "a"},
				{"go", "test", "-run", "(", "a"},
				{"go", "test", "a", "-run"},
			} {
				now.Selected[0].Argv = argv
				if got := safety(body, r.Merge, r.Parent, old, now, lines); got.Status != "NOT_PRODUCED" || got.Detail == "" {
					t.Fatalf("unevaluable filter %q admitted: %+v", argv, got)
				}
			}
		})
	}
}

// AZU-V0-8903: missing, incomplete, wrong-revision, unbound mutation and
// unknown test evidence cannot turn an unobserved safety run into acceptance.
func TestSafetyRefusesIncompleteEvidence_AZU_V0_8903(t *testing.T) {
	for _, kind := range []string{"missing-suite", "wrong-revision", "missing-mutation", "unchanged-line", "unknown-killer", "duplicate-result", "missing-result", "dropped-test-in-unit", "wrong-inventory", "no-format", "older-format"} {
		t.Run(kind, func(t *testing.T) {
			r, old, now, lines := replayFixture()
			switch kind {
			case "missing-suite":
				r.MergeSuite.Complete = false
			case "wrong-revision":
				r.Parent = "other"
			case "no-format":
				r.Format = 0
			case "older-format":
				r.Format = recordFormat - 1
			case "missing-mutation":
				r.MutationComplete = false
			case "unchanged-line":
				r.Mutants[0].Line = 3
			case "unknown-killer":
				r.Mutants[0].KilledBy[0].Unit = "go:ghost"
			case "duplicate-result":
				r.MergeSuite.Results = append(r.MergeSuite.Results, r.MergeSuite.Results[0])
			case "missing-result":
				r.MergeSuite.Results = r.MergeSuite.Results[:1]
			case "dropped-test-in-unit":
				r.ParentSuite.Results = append(r.ParentSuite.Results, observation{Unit: "go:a", Test: "TestDisappeared", Outcome: "pass"})
			case "wrong-inventory":
				r.MergeSuite.Inventory = []string{"go:a"}
			}
			body, _ := json.Marshal(r)
			got := safety(body, strings.Repeat("a", 40), strings.Repeat("b", 40), old, now, lines)
			if got.Status != "NOT_PRODUCED" || got.Detail == "" {
				t.Fatalf("incomplete evidence admitted: %+v", got)
			}
		})
	}
}

func TestChangedLineCoordinates_AZU_V0_8903(t *testing.T) {
	diff := "diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -1,0 +2,2 @@\n+x\n+y\n@@ -8 +10 @@\n-z\n+q\ndiff --git a/b.go b/b.go\n--- a/b.go\n+++ b/b.go\n@@ -1 +1,0 @@\n-x\n"
	lines := changedLines(diff)
	if len(lines["merge:a.go"]) != 3 || !lines["merge:a.go"][2] || !lines["merge:a.go"][3] || !lines["merge:a.go"][10] || len(lines["merge:b.go"]) != 0 {
		t.Fatalf("wrong changed lines: %+v", lines)
	}
}

// AZU-V0-009, AZU-V0-8903: use Git's actual quoting and header delimiters
// to bind valid mutants, including the parent coordinates of deleted files.
func TestChangedLineGitPaths_AZU_V0_8903(t *testing.T) {
	for _, name := range []string{"café.go", "with space.go", "with\ttab.go"} {
		for _, deleted := range []bool{false, true} {
			operation := "modify"
			if deleted {
				operation = "delete"
			}
			t.Run(name+"/"+operation, func(t *testing.T) {
				if runtime.GOOS == "windows" && strings.Contains(name, "\t") {
					t.Skip("Windows file names cannot contain tabs")
				}
				root := t.TempDir()
				gitOK := func(args ...string) string {
					t.Helper()
					out, err := git(root, args...)
					if err != nil {
						t.Fatal(err)
					}
					return out
				}
				gitOK("init", "--initial-branch=main")
				gitOK("config", "user.name", "Russell Lewis")
				gitOK("config", "user.email", "me@russe11.com")
				gitOK("config", "core.quotePath", "true")
				file := filepath.Join(root, name)
				// These content lines resemble headers after Git's +/- prefix.
				if err := os.WriteFile(file, []byte("-- a/phantom.go\n"), 0600); err != nil {
					t.Fatal(err)
				}
				gitOK("add", "--", name)
				gitOK("commit", "-m", "parent")
				if deleted {
					if err := os.Remove(file); err != nil {
						t.Fatal(err)
					}
				} else if err := os.WriteFile(file, []byte("++ b/phantom.go\n"), 0600); err != nil {
					t.Fatal(err)
				}
				diff := gitOK("diff", "--no-ext-diff", "--no-textconv", "--unified=0", "--", name)
				lines := changedLines(diff)
				if !lines["parent:"+name][1] || len(lines["parent:"+name]) != 1 {
					t.Fatalf("parent coordinates lost: %+v\n%s", lines, diff)
				}
				wantFiles := 2
				if deleted {
					wantFiles = 1
				} else if !lines["merge:"+name][1] || len(lines["merge:"+name]) != 1 {
					t.Fatalf("merge coordinates lost: %+v\n%s", lines, diff)
				}
				if len(lines) != wantFiles {
					t.Fatalf("unexpected changed paths: %+v\n%s", lines, diff)
				}
				r, old, now, _ := replayFixture()
				r.Mutants[0].Path, r.Mutants[0].Line = name, 1
				if deleted {
					r.Mutants[0].Side = "parent"
				}
				body, err := json.Marshal(r)
				if err != nil {
					t.Fatal(err)
				}
				if got := safety(body, r.Merge, r.Parent, old, now, lines); got.Status != "OBSERVED_NO_MISS" {
					t.Fatalf("bound changed-line mutant rejected: %+v\n%s", got, diff)
				}
			})
		}
	}
}

// AZU-V0-009, AZU-V0-8903: local diff presentation settings and textconv
// drivers cannot change the source coordinates used to admit mutation receipts.
func TestSourceDiffConfiguration_AZU_V0_8903(t *testing.T) {
	root := t.TempDir()
	gitOK := func(args ...string) string {
		t.Helper()
		out, err := git(root, args...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	gitOK("init", "--initial-branch=main")
	gitOK("config", "user.name", "Russell Lewis")
	gitOK("config", "user.email", "me@russe11.com")
	file := filepath.Join(root, "a.go")
	if err := os.WriteFile(file, []byte("unchanged\nold\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".gitattributes"), []byte("*.go diff=source-test\n"), 0600); err != nil {
		t.Fatal(err)
	}
	gitOK("add", ".")
	gitOK("commit", "-m", "parent")
	parent := gitOK("rev-parse", "HEAD")
	if err := os.WriteFile(file, []byte("unchanged\nnew\n"), 0600); err != nil {
		t.Fatal(err)
	}
	gitOK("commit", "-am", "merge")
	ref := gitOK("rev-parse", "HEAD")
	for _, config := range []string{"diff.noprefix", "diff.mnemonicPrefix", "diff.source-test.textconv"} {
		t.Run(config, func(t *testing.T) {
			value := "true"
			if config == "diff.source-test.textconv" {
				// Both sides convert to the same Git version, hiding the edit.
				value = "git --version"
			}
			gitOK("config", config, value)
			t.Cleanup(func() { gitOK("config", "--unset", config) })
			diff, err := sourceDiff(root, parent, ref)
			if err != nil {
				t.Fatal(err)
			}
			lines := changedLines(diff)
			if len(lines) != 2 || len(lines["parent:a.go"]) != 1 || !lines["parent:a.go"][2] || len(lines["merge:a.go"]) != 1 || !lines["merge:a.go"][2] {
				t.Fatalf("source coordinates changed by %s: %+v\n%s", config, lines, diff)
			}
			r, old, now, _ := replayFixture()
			r.Merge, r.Parent = ref, parent
			r.ParentSuite.Revision, r.MergeSuite.Revision = parent, ref
			body, err := json.Marshal(r)
			if err != nil {
				t.Fatal(err)
			}
			if got := safety(body, r.Merge, r.Parent, old, now, lines); got.Status != "OBSERVED_NO_MISS" {
				t.Fatalf("valid source-line receipt rejected under %s: %+v", config, got)
			}
		})
	}
}

// AZU-V0-009, AZU-V0-8903: inter-hunk context is unchanged source,
// never mutation evidence, on either side of a real Git diff.
func TestInterHunkContextRejectsUnchangedMutants_AZU_V0_8903(t *testing.T) {
	root := t.TempDir()
	gitOK := func(args ...string) string {
		t.Helper()
		out, err := git(root, args...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	gitOK("init", "--initial-branch=main")
	gitOK("config", "user.name", "Russell Lewis")
	gitOK("config", "user.email", "me@russe11.com")
	file := filepath.Join(root, "a.go")
	if err := os.WriteFile(file, []byte("old\nunchanged\nold\n"), 0600); err != nil {
		t.Fatal(err)
	}
	gitOK("add", ".")
	gitOK("commit", "-m", "parent")
	parent := gitOK("rev-parse", "HEAD")
	if err := os.WriteFile(file, []byte("new\nunchanged\nnew\n"), 0600); err != nil {
		t.Fatal(err)
	}
	gitOK("commit", "-am", "merge")
	ref := gitOK("rev-parse", "HEAD")
	gitOK("config", "diff.interHunkContext", "20")
	// Exercise both the parser's handling of real context and sourceDiff's
	// independent guarantee that local configuration cannot introduce it.
	contextDiff := gitOK("diff", "--unified=0", parent, ref)
	if !strings.Contains(contextDiff, "\n unchanged\n") {
		t.Fatalf("fixture has no inter-hunk context: %s", contextDiff)
	}
	canonical, err := sourceDiff(root, parent, ref)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(canonical, "\n unchanged\n") {
		t.Errorf("sourceDiff retained configured inter-hunk context: %s", canonical)
	}
	for _, tc := range []struct{ name, diff string }{{"context", contextDiff}, {"canonical", canonical}} {
		t.Run(tc.name, func(t *testing.T) {
			lines := changedLines(tc.diff)
			for _, side := range []string{"parent", "merge"} {
				if len(lines[side+":a.go"]) != 2 || !lines[side+":a.go"][1] || !lines[side+":a.go"][3] || lines[side+":a.go"][2] {
					t.Errorf("unchanged coordinate admitted on %s: %+v", side, lines)
				}
				r, old, now, _ := replayFixture()
				r.Merge, r.Parent = ref, parent
				r.ParentSuite.Revision, r.MergeSuite.Revision = parent, ref
				r.Mutants[0].Side, r.Mutants[0].Line = side, 2
				body, err := json.Marshal(r)
				if err != nil {
					t.Fatal(err)
				}
				if got := safety(body, ref, parent, old, now, lines); got.Status != "NOT_PRODUCED" {
					t.Fatalf("unchanged-line mutant admitted: %+v", got)
				}
			}
		})
	}
}

func TestBeforeAfterNamesEveryRemovedUnknown_AZU_V0_8903(t *testing.T) {
	old := plan{Selected: []selection{{UnitID: "kept"}, {UnitID: "dropped"}}, Unknown: []unknown{{"LANGUAGE_FRONTIER", "shell:foreign"}}}
	now := plan{Selected: []selection{{UnitID: "kept"}, {UnitID: "added"}}, Unknown: []unknown{}}
	var r row
	compare(&r, old, now)
	if len(r.RemovedUnknown) != 1 || strings.Join(r.AddedSelections, ",") != "added" || strings.Join(r.DroppedSelections, ",") != "dropped" {
		t.Fatalf("incomplete delta: %+v", r)
	}
}

// AZU-V0-8903: the frozen acceptance set cannot be shortened or repointed.
func TestFrozenMergePrefix_AZU_V0_8903(t *testing.T) {
	if !validFrozenPrefix(frozenMergePrefix) {
		t.Fatal("contractual prefix rejected")
	}
	if validFrozenPrefix(frozenMergePrefix[:7]) {
		t.Fatal("missing frozen merge accepted")
	}
	altered := append([]string(nil), frozenMergePrefix...)
	altered[1] = strings.Repeat("0", 40)
	if validFrozenPrefix(altered) {
		t.Fatal("repointed frozen merge accepted")
	}
}

// AZU-V0-009, AZU-V0-8903: one qualified merge cannot accept an incomplete
// replay. Missing receipts and planning errors retain an explicit failed row.
func TestReplayIncompleteRemainsUnaccepted_AZU_V0_8903(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture planner is a POSIX shell executable")
	}
	root := t.TempDir()
	gitOK := func(args ...string) string {
		t.Helper()
		out, err := git(root, args...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	write := func(path string, body []byte, mode os.FileMode) {
		t.Helper()
		if err := os.WriteFile(path, body, mode); err != nil {
			t.Fatal(err)
		}
	}
	gitOK("init", "--initial-branch=main")
	gitOK("config", "user.name", "Russell Lewis")
	gitOK("config", "user.email", "me@russe11.com")
	gitOK("commit", "--allow-empty", "-m", "root")
	merge := func(branch string) string {
		t.Helper()
		gitOK("checkout", "-b", branch)
		write(filepath.Join(root, "change.go"), []byte(branch+"\n"), 0600)
		gitOK("add", "change.go")
		gitOK("commit", "-m", branch)
		gitOK("checkout", "main")
		gitOK("merge", "--no-ff", "-m", "merge "+branch, branch)
		return gitOK("rev-parse", "HEAD")
	}
	refs := []string{merge("first"), merge("second")}
	scratch := filepath.Join(t.TempDir(), "clone")
	if err := cloneSnapshot(root, root, scratch); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(t.TempDir(), "planner")
	write(binary, []byte(`#!/bin/sh
if [ -n "$REPLAY_FAIL_REV" ] && [ "$(git -C "$2" rev-parse HEAD)" = "$REPLAY_FAIL_REV" ]; then
    exit 1
fi
printf '%s\n' '{"ok":true,"plan":{"selected":[{"unitId":"go:a","tests":["a_test.go"]}],"excluded":[{"unitId":"go:b"}],"unknown":[]}}'
`), 0700)
	safetyDir := t.TempDir()
	writeReceipt := func(ref string) {
		t.Helper()
		r, _, _, _ := replayFixture()
		r.Merge, r.Parent = ref, gitOK("rev-parse", ref+"^1")
		r.ParentSuite.Revision, r.MergeSuite.Revision = r.Parent, r.Merge
		r.Mutants[0].Path, r.Mutants[0].Line = "change.go", 1
		body, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		write(filepath.Join(safetyDir, ref+".json"), body, 0600)
	}
	writeReceipt(refs[0])
	for _, kind := range []string{"missing-receipt", "planning-error", "complete", "complete-part"} {
		t.Run(kind, func(t *testing.T) {
			t.Setenv("REPLAY_FAIL_REV", "")
			if kind == "planning-error" {
				t.Setenv("REPLAY_FAIL_REV", refs[1])
			}
			if kind == "complete" {
				writeReceipt(refs[1])
			}
			part := ""
			if kind == "complete-part" {
				part = "1/2" // AZU-V0-10043: the same evidence as "complete".
			}
			out := t.TempDir()
			err := replayRevisions(root, scratch, binary, "", out, safetyDir, refs, report{Through: refs[1], Part: part, Merges: []row{}})
			body, readErr := os.ReadFile(filepath.Join(out, "report.json"))
			if readErr != nil {
				t.Fatal(readErr)
			}
			var got report
			if decodeErr := json.Unmarshal(body, &got); decodeErr != nil {
				t.Fatal(decodeErr)
			}
			if len(got.Merges) != 2 || got.Planned != 2 || got.Merges[0].Safety.Status != "OBSERVED_NO_MISS" {
				t.Fatalf("missing qualifying first merge or incomplete second row: %s", body)
			}
			if kind == "complete-part" {
				if err == nil || got.Accepted || got.Part != part || got.Merges[1].Safety.Status != "OBSERVED_NO_MISS" {
					t.Fatalf("part of the list accepted: %v\n%s", err, body)
				}
				return
			}
			if kind == "complete" {
				if err != nil || !got.Accepted || got.Merges[1].Safety.Status != "OBSERVED_NO_MISS" {
					t.Fatalf("complete replay not accepted: %v\n%s", err, body)
				}
				return
			}
			if err == nil || got.Accepted || got.Merges[1].Merge != refs[1] || got.Merges[1].Safety.Status != "NOT_PRODUCED" || !strings.Contains(got.Merges[1].Safety.Detail, "replay incomplete:") {
				t.Fatalf("incomplete replay accepted or error lost: %v\n%s", err, body)
			}
		})
	}
}

// A run that ends before its first report must not leave the report of an
// earlier run in the same directory: that one can say accepted.
func TestReplayRemovesEarlierReport_AZU_V0_10043(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	stale := filepath.Join(out, "report.json")
	if err := os.WriteFile(stale, []byte(`{"accepted":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run(root, filepath.Join(root, "no-such-binary"), "", "", "", "", out, ""); err == nil {
		t.Fatal("a run without a candidate binary succeeded")
	}
	if _, err := os.Stat(stale); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the earlier report is still there: %v", err)
	}
}

// AZU-V0-8903: the replay snapshot clone is self-contained, so the
// candidate's immutable Git reader sees the same objects as a normal checkout.
func TestSnapshotCloneHasNoAlternates_AZU_V0_8903(t *testing.T) {
	root := t.TempDir()
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"config", "user.name", "t"}, {"config", "user.email", "t@example.invalid"}, {"commit", "-q", "--allow-empty", "-m", "root"}} {
		if _, err := git(root, args...); err != nil {
			t.Fatal(err)
		}
	}
	scratch := filepath.Join(t.TempDir(), "clone")
	if err := cloneSnapshot(root, root, scratch); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(scratch, ".git", "objects", "info", "alternates")); !os.IsNotExist(err) {
		t.Fatalf("snapshot clone has an alternates file (err=%v)", err)
	}
	if _, err := git(scratch, "cat-file", "-e", "HEAD^{commit}"); err != nil {
		t.Fatalf("snapshot clone cannot read HEAD without alternates: %v", err)
	}
}

// V1-5124 (AZU-V0-009): the report counts unknown entries per reason category,
// LANGUAGE_FRONTIER by plugin and category, so frontier progress is measurable
// per merge; the per-merge line carries the same counts.
func TestUnknownByCategory_V1_5124(t *testing.T) {
	entries := []unknown{
		{Reason: "LANGUAGE_FRONTIER", Detail: "typescript:bare-import-undeclared:a.ts:1 `x`"},
		{Reason: "LANGUAGE_FRONTIER", Detail: "typescript:bare-import-undeclared:+3"},
		{Reason: "LANGUAGE_FRONTIER", Detail: "go:build-constraint-variants"},
		{Reason: "UNOWNED_DIRTY_PATH", Detail: "data.bin"},
	}
	counts := map[string]int{}
	for _, entry := range entries {
		counts[unknownCategory(entry)]++
	}
	want := map[string]int{"LANGUAGE_FRONTIER typescript:bare-import-undeclared": 2, "LANGUAGE_FRONTIER go:build-constraint-variants": 1, "UNOWNED_DIRTY_PATH": 1}
	for key, value := range want {
		if counts[key] != value {
			t.Errorf("%s: %d, want %d (%v)", key, counts[key], value, counts)
		}
	}
	if len(counts) != len(want) {
		t.Errorf("categories %v, want %v", counts, want)
	}
	if got := categorySummary(counts); got != " categories=LANGUAGE_FRONTIER go:build-constraint-variants=1,LANGUAGE_FRONTIER typescript:bare-import-undeclared=2,UNOWNED_DIRTY_PATH=1" {
		t.Errorf("summary %q", got)
	}
	if categorySummary(nil) != "" {
		t.Error("empty summary must be empty")
	}
}

// AZU-V0-10031 (V1-5124): the candidate is stale against every replayed tree by
// construction, so a self-binary-stale refusal is retried once with
// --accept-stale-binary; any other failure, and a refusal the retry repeats,
// still fails the plan, and a binary that does not refuse never sees the flag.
func TestReadPlanAcceptsStaleCandidate_AZU_V0_10031(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture planner is a POSIX shell executable")
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "argv.log")
	binary := filepath.Join(dir, "planner")
	if err := execfile.WriteFile(binary, []byte(`#!/bin/sh
printf '%s\n' "$*" >> "$PLANNER_LOG"
case "$PLANNER_MODE:$*" in
  stale:*--accept-stale-binary*|fresh:*) ;;
  stale:*|stuck:*) printf '%s\n' '{"code": "self-binary-stale", "error": "rebuild"}' >&2; exit 2 ;;
  other:*) printf '%s\n' '{"code": "base-unresolved", "error": "no base"}' >&2; exit 2 ;;
esac
printf '%s\n' '{"ok":true,"plan":{"selected":[],"excluded":[],"unknown":[]}}'
`), 0700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		mode   string
		ok     bool
		invoke int
	}{{"fresh", true, 1}, {"stale", true, 2}, {"stuck", false, 2}, {"other", false, 1}} {
		t.Run(tc.mode, func(t *testing.T) {
			if err := os.WriteFile(log, nil, 0600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PLANNER_LOG", log)
			t.Setenv("PLANNER_MODE", tc.mode)
			_, _, err := readPlan(binary, dir, strings.Repeat("b", 40))
			body, readErr := os.ReadFile(log)
			if readErr != nil {
				t.Fatal(readErr)
			}
			calls := strings.Split(strings.TrimSpace(string(body)), "\n")
			if (err == nil) != tc.ok || len(calls) != tc.invoke {
				t.Fatalf("mode %s: err=%v calls=%q", tc.mode, err, calls)
			}
			if strings.Contains(calls[0], "--accept-stale-binary") {
				t.Fatalf("first invocation passed the flag: %q", calls[0])
			}
			if tc.invoke == 2 && !strings.HasSuffix(calls[1], " --accept-stale-binary") {
				t.Fatalf("retry lacks the flag: %q", calls[1])
			}
		})
	}
}

// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// AZU-V0-10043: the parts of a replay hold every merge exactly once, in list
// order, and a malformed part is refused.
func TestReplayPartsCoverTheList_AZU_V0_10043(t *testing.T) {
	refs := []string{"a", "b", "c", "d", "e", "f", "g"}
	for _, count := range []string{"1", "2", "3", "7"} {
		joined := []string{}
		for index := 1; index <= len(refs); index++ {
			slice, err := slicePart(refs, string(rune('0'+index))+"/"+count)
			if index > int(count[0]-'0') {
				if err == nil {
					t.Fatalf("part %d of %s accepted", index, count)
				}
				continue
			}
			if err != nil || len(slice) == 0 {
				t.Fatalf("part %d of %s: %v %v", index, count, slice, err)
			}
			joined = append(joined, slice...)
		}
		if !slices.Equal(joined, refs) {
			t.Fatalf("%s parts hold %v", count, joined)
		}
	}
	for _, bad := range []string{"1", "0/2", "3/2", "1/8", "-1/2", "a/b", "1/2/3", "/"} {
		if slice, err := slicePart(refs, bad); err == nil {
			t.Errorf("part %q accepted as %v", bad, slice)
		}
	}
}

// AZU-V0-10043: a killer is a test that did not fail before the mutant and
// fails, or is cut off by a crash, under it.
func TestKillersIncludeCutOffTests_AZU_V0_10043(t *testing.T) {
	clean := unitRecord{Results: []observation{{"go:a", "TestCut", "pass"}, {"go:a", "TestFails", "pass"}, {"go:a", "TestHolds", "pass"}, {"go:a", "TestWasRed", "fail"}, {"go:a", "TestWasSkipped", "skip"}}}
	mutated := unitRecord{Failed: true, Results: []observation{{"go:a", "TestFails", "fail"}, {"go:a", "TestHolds", "pass"}, {"go:a", "TestWasRed", "fail"}, {"go:a", "TestWasSkipped", "fail"}}}
	names := []string{}
	for _, killer := range killers(clean, mutated) {
		names = append(names, killer.Test)
	}
	if want := []string{"TestCut", "TestFails", "TestWasSkipped"}; !slices.Equal(names, want) {
		t.Fatalf("killers %v, want %v", names, want)
	}
	mutated.Failed = false
	if got := killers(clean, mutated); len(got) != 0 {
		t.Fatalf("a passing unit killed the mutant: %v", got)
	}
}

// AZU-V0-10043: the producer runs both suites and every changed-line mutant,
// continues where a budget ended, and writes a receipt the comparator reads.
// What it could not run keeps the receipt incomplete.
func TestObserveProducesReceipt_AZU_V0_10043(t *testing.T) {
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
	write := func(file, body string, mode os.FileMode) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
	}
	gitOK("init", "--initial-branch=main")
	gitOK("config", "user.name", "Replay")
	gitOK("config", "user.email", "replay@example.test")
	write(filepath.Join(root, "go.mod"), "module example.test/m\n\ngo 1.22\n", 0600)
	write(filepath.Join(root, "a/a.go"), "package a\n\nfunc Small(n int) bool {\n\treturn true\n}\n", 0600)
	write(filepath.Join(root, "a/a_test.go"), "package a\n\nimport \"testing\"\n\nfunc TestSmall(t *testing.T) {\n\tif !Small(1) {\n\t\tt.Fatal()\n\t}\n}\n", 0600)
	write(filepath.Join(root, "b/b_test.go"), "package b\n\nimport (\n\t\"testing\"\n\n\t\"example.test/m/a\"\n)\n\nfunc TestLimit(t *testing.T) {\n\tif !a.Small(2) {\n\t\tt.Fatal()\n\t}\n}\n", 0600)
	gitOK("add", ".")
	gitOK("commit", "-m", "root")
	gitOK("checkout", "-b", "change")
	write(filepath.Join(root, "a/a.go"), "package a\n\nfunc Small(n int) bool {\n\treturn n < 3\n}\n", 0600)
	gitOK("commit", "-am", "change")
	gitOK("checkout", "main")
	gitOK("merge", "--no-ff", "-m", "merge", "change")
	ref := gitOK("rev-parse", "HEAD")
	parent := gitOK("rev-parse", "HEAD^1")

	planner := filepath.Join(t.TempDir(), "planner")
	write(planner, "#!/bin/sh\ncat \"$REPLAY_PLAN\"\n", 0700)
	const both = `{"ok":true,"plan":{"selected":[{"unitId":"go:example.test/m/a","tests":[]},{"unitId":"go:example.test/m/b","tests":[]}],"excluded":[],"unknown":[]}}`
	usePlan := func(t *testing.T, body string) {
		t.Helper()
		file := filepath.Join(t.TempDir(), "plan.json")
		write(file, body, 0600)
		t.Setenv("REPLAY_PLAN", file)
	}
	observeOnce := func(out string, budget time.Duration) (string, error) {
		var printed bytes.Buffer
		err := observeMerge(root, planner, strings.Repeat("c", 64), ref, out, []string{ref}, time.Now(), budget, &printed)
		return printed.String(), err
	}
	verdict := func(t *testing.T, out string) (safetyResult, observationReport) {
		t.Helper()
		body, err := os.ReadFile(filepath.Join(out, "safety", ref+".json"))
		if err != nil {
			t.Fatal(err)
		}
		p, _, err := readPlan(planner, root, parent)
		if err != nil {
			t.Fatal(err)
		}
		diff, err := sourceDiff(root, parent, ref)
		if err != nil {
			t.Fatal(err)
		}
		var seen observationReport
		detail, err := os.ReadFile(filepath.Join(out, "safety", ref+".observation.json"))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(detail, &seen); err != nil {
			t.Fatal(err)
		}
		return safety(body, ref, parent, p, p, changedLines(diff)), seen
	}

	t.Run("budget-then-complete", func(t *testing.T) {
		usePlan(t, both)
		out := t.TempDir()
		if _, err := observeOnce(out, time.Nanosecond); err == nil {
			t.Fatal("a run without any test accepted")
		}
		if got, seen := verdict(t, out); got.Status != "NOT_PRODUCED" || seen.MergeUnitsRun != 0 || len(seen.UncoveredMerge) != 2 {
			t.Fatalf("budgeted run: %+v %+v", got, seen)
		}
		printed, err := observeOnce(out, 0)
		if err != nil {
			t.Fatalf("complete run refused: %v\n%s", err, printed)
		}
		got, seen := verdict(t, out)
		if got.Status != "OBSERVED_NO_MISS" || !seen.ReceiptComplete || seen.MutantsRun == 0 || seen.MutantsRun != seen.Mutants {
			t.Fatalf("complete run: %+v %+v", got, seen)
		}
		if seen.CountedMerges != 1 || seen.ListMutants < seen.Mutants {
			t.Fatalf("list projection: %+v", seen)
		}
		if !strings.Contains(printed, "projected merge=") || !strings.Contains(printed, " list=") {
			t.Fatalf("no projected total: %s", printed)
		}
		// Every unit is retained, so a repeated command runs none again.
		records, err := filepath.Glob(filepath.Join(out, "observe", "*", "merge", "*.json"))
		if err != nil || len(records) != 2 {
			t.Fatalf("retained merge units: %v %v", records, err)
		}
		before, err := os.Stat(records[0])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := observeOnce(out, 0); err != nil {
			t.Fatal(err)
		}
		after, err := os.Stat(records[0])
		if err != nil || !after.ModTime().Equal(before.ModTime()) {
			t.Fatalf("finished unit ran again: %v", err)
		}
	})
	t.Run("unselected-killer", func(t *testing.T) {
		usePlan(t, `{"ok":true,"plan":{"selected":[{"unitId":"go:example.test/m/a","tests":[]}],"excluded":[{"unitId":"go:example.test/m/b"}],"unknown":[]}}`)
		out := t.TempDir()
		if _, err := observeOnce(out, 0); err == nil || !strings.Contains(err.Error(), "UNSAFE_DROP") {
			t.Fatalf("unselected killer not refused: %v", err)
		}
		got, seen := verdict(t, out)
		if got.Status != "UNSAFE_DROP" || !slices.Equal(got.Misses, seen.MissesSoFar) || !strings.Contains(strings.Join(got.Misses, "\n"), "go:example.test/m/b:TestLimit") {
			t.Fatalf("unselected killer: %+v %+v", got, seen)
		}
	})
	t.Run("unit-without-runner", func(t *testing.T) {
		usePlan(t, strings.Replace(both, `"excluded":[]`, `"excluded":[{"unitId":"go:example.test/m"},{"unitId":"swift:App"}]`, 1))
		out := t.TempDir()
		if _, err := observeOnce(out, 0); err == nil || !strings.Contains(err.Error(), "NOT_PRODUCED") {
			t.Fatalf("uncovered units accepted: %v", err)
		}
		got, seen := verdict(t, out)
		if got.Status != "NOT_PRODUCED" || len(seen.UncoveredMerge) != 2 || seen.ReceiptComplete {
			t.Fatalf("uncovered units: %+v %+v", got, seen)
		}
	})
}

// AZU-V0-10043: a changed file no mutant can represent is named, so the
// mutation part of the receipt stays incomplete.
func TestCandidatesNameUnmutatedFiles_AZU_V0_10043(t *testing.T) {
	root := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		out, err := git(root, args...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "--initial-branch=main")
	run("config", "user.name", "Replay")
	run("config", "user.email", "replay@example.test")
	write("a.go", "package a\n\nfunc F(n int) bool { return n < 1 }\n\nfunc G() {}\n")
	write("gone.go", "package a\n\nfunc H(n int) bool { return n < 1 }\n")
	run("add", ".")
	run("commit", "-m", "one")
	write("a.go", "package a\n\nfunc F(n int) bool { return n < 2 }\n\nfunc G() {}\n")
	write("a_test.go", "package a\n")
	write("run.sh", "exit 0\n")
	write("broken.go", "package a\n\nfunc {\n")
	if err := os.Remove(filepath.Join(root, "gone.go")); err != nil {
		t.Fatal(err)
	}
	run("add", "-A")
	run("commit", "-m", "two")
	found, unmutated, err := candidates(root, run("rev-parse", "HEAD^"), run("rev-parse", "HEAD"))
	if err != nil {
		t.Fatal(err)
	}
	if len(found) == 0 || slices.ContainsFunc(found, func(m candidate) bool { return m.path != "a.go" || m.line != 3 }) {
		t.Fatalf("mutants outside the changed line: %+v", found)
	}
	names := []string{}
	for _, file := range unmutated {
		names = append(names, file.Name)
	}
	if want := []string{"broken.go", "gone.go", "run.sh"}; !slices.Equal(names, want) {
		t.Fatalf("unmutated files %v, want %v", names, want)
	}
}

// AZU-V0-10043: the list projection respects the budget, always counts the
// observed merge, and continues from the counts it kept.
func TestCountMutantsContinues_AZU_V0_10043(t *testing.T) {
	root, dir := t.TempDir(), t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		out, err := git(root, args...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	run("init", "--initial-branch=main")
	run("config", "user.name", "Replay")
	run("config", "user.email", "replay@example.test")
	refs := []string{}
	for _, limit := range []string{"1", "2", "3"} {
		if err := os.WriteFile(filepath.Join(root, "a.go"), []byte("package a\n\nfunc F(n int) bool { return n < "+limit+" }\n"), 0600); err != nil {
			t.Fatal(err)
		}
		run("add", ".")
		run("commit", "-m", limit)
		refs = append(refs, run("rev-parse", "HEAD"))
	}
	refs = refs[1:] // the root commit has no parent
	ended := observer{deadline: time.Now().Add(-time.Second)}
	counts, err := ended.countMutants(root, dir, refs[1], refs)
	if err != nil || len(counts) != 1 || counts[refs[1]].Mutants == 0 {
		t.Fatalf("ended budget: %+v %v", counts, err)
	}
	counts, err = observer{}.countMutants(root, dir, refs[1], refs)
	if err != nil || len(counts) != 2 || counts[refs[0]].Mutants == 0 {
		t.Fatalf("continued count: %+v %v", counts, err)
	}
	// The repository is gone, so only retained counts can answer.
	counts, err = ended.countMutants(filepath.Join(dir, "absent"), dir, refs[1], refs)
	if err != nil || len(counts) != 2 {
		t.Fatalf("retained counts: %+v %v", counts, err)
	}
}

// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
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

const (
	planBoth  = `{"ok":true,"plan":{"selected":[{"unitId":"go:example.test/m/a","tests":[]},{"unitId":"go:example.test/m/b","tests":[]}],"excluded":[],"unknown":[]}}`
	planOnlyA = `{"ok":true,"plan":{"selected":[{"unitId":"go:example.test/m/a","tests":[]}],"excluded":[{"unitId":"go:example.test/m/b"}],"unknown":[]}}`
	// limitTest is b's test that kills the mutants of a/a.go.
	limitTest = "func TestZLimit(t *testing.T) {\n\tif !a.Small(2) {\n\t\tt.Fatal()\n\t}\n}\n"
)

// observeFixture is a repository whose one merge changes a/a.go, and a planner
// that prints the plan usePlan sets.
type observeFixture struct{ root, planner, ref, parent string }

func writeFixture(t *testing.T, file, body string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
}

// fixtureA is a/a.go with the results of its two functions.
func fixtureA(small, loud string) string {
	return "package a\n\nimport \"strings\"\n\nfunc Small(n int) bool {\n\treturn " + small + "\n}\n\nfunc Loud(s string) string {\n\ts = strings.ToUpper(s)\n\treturn " + loud + "\n}\n"
}

// newObserveFixture gives package b the imports "testing", a and imports, and
// the tests in tests.
func newObserveFixture(t *testing.T, imports, tests string) observeFixture {
	t.Helper()
	return newChangedFixture(t, imports, tests, `s + "!"`)
}

// newChangedFixture also lets the merge change what Loud returns.
func newChangedFixture(t *testing.T, imports, tests, loud string) observeFixture {
	t.Helper()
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
	gitOK("init", "--initial-branch=main")
	gitOK("config", "user.name", "Replay")
	gitOK("config", "user.email", "replay@example.test")
	writeFixture(t, filepath.Join(root, "go.mod"), "module example.test/m\n\ngo 1.22\n", 0600)
	writeFixture(t, filepath.Join(root, "a/a.go"), fixtureA("true", `s + "!"`), 0600)
	writeFixture(t, filepath.Join(root, "a/a_test.go"), "package a\n\nimport \"testing\"\n\nfunc TestSmall(t *testing.T) {\n\tif !Small(1) {\n\t\tt.Fatal()\n\t}\n}\n", 0600)
	writeFixture(t, filepath.Join(root, "b/b_test.go"), "package b\n\nimport (\n\t\"testing\"\n\n\t\"example.test/m/a\"\n"+imports+")\n\n"+tests, 0600)
	gitOK("add", ".")
	gitOK("commit", "-m", "root")
	gitOK("checkout", "-b", "change")
	writeFixture(t, filepath.Join(root, "a/a.go"), fixtureA("n < 3", loud), 0600)
	gitOK("commit", "-am", "change")
	gitOK("checkout", "main")
	gitOK("merge", "--no-ff", "-m", "merge", "change")
	planner := filepath.Join(t.TempDir(), "planner")
	writeFixture(t, planner, "#!/bin/sh\ncat \"$REPLAY_PLAN\"\n", 0700)
	return observeFixture{root: root, planner: planner, ref: gitOK("rev-parse", "HEAD"), parent: gitOK("rev-parse", "HEAD^1")}
}

func usePlan(t *testing.T, body string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "plan.json")
	writeFixture(t, file, body, 0600)
	t.Setenv("REPLAY_PLAN", file)
}

func (f observeFixture) observe(out string, budget time.Duration) (string, error) {
	var printed bytes.Buffer
	err := observeMerge(f.root, f.planner, strings.Repeat("c", 64), f.ref, out, []string{f.ref}, time.Now(), budget, &printed)
	return printed.String(), err
}

// verdict is what the comparator makes of the receipt, and the report beside it.
func (f observeFixture) verdict(t *testing.T, out string) (safetyResult, observationReport) {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(out, "safety", f.ref+".json"))
	if err != nil {
		t.Fatal(err)
	}
	p, _, err := readPlan(f.planner, f.root, f.parent)
	if err != nil {
		t.Fatal(err)
	}
	diff, err := sourceDiff(f.root, f.parent, f.ref)
	if err != nil {
		t.Fatal(err)
	}
	var seen observationReport
	detail, err := os.ReadFile(filepath.Join(out, "safety", f.ref+".observation.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(detail, &seen); err != nil {
		t.Fatal(err)
	}
	return safety(body, f.ref, f.parent, p, p, changedLines(diff)), seen
}

// AZU-V0-10043: a test binary that stops early leaves its unit uncovered, so
// the killer it never reached cannot hide behind a complete receipt.
func TestObserveStoppedBinary_AZU_V0_10043(t *testing.T) {
	first := "func TestAFirst(t *testing.T) {}\n\n"
	for _, c := range []struct{ name, imports, stop, flags string }{
		{"exit-1", "\t\"os\"\n", "os.Exit(1)", ""},
		{"exit-0", "\t\"os\"\n", "os.Exit(0)", ""},
		{"exit-0-unseen-by-testing", "\t\"syscall\"\n", "syscall.Exit(0)", ""},
		{"panic", "", "panic(1)", ""},
		{"timeout", "\t\"time\"\n", "time.Sleep(time.Hour)", "-timeout=2s"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newObserveFixture(t, c.imports, first+"func TestMid(t *testing.T) { "+c.stop+" }\n\n"+limitTest)
			usePlan(t, planOnlyA)
			if c.flags != "" {
				t.Setenv("GOFLAGS", c.flags)
			}
			out := t.TempDir()
			printed, err := f.observe(out, 0)
			if err == nil {
				t.Fatalf("a suite cut off before its killer accepted: %s", printed)
			}
			got, seen := f.verdict(t, out)
			if got.Status != "NOT_PRODUCED" || seen.ReceiptComplete || len(seen.UncoveredMerge) != 1 || len(seen.UncoveredParent) != 1 || !strings.Contains(seen.UncoveredMerge[0].Reason, "TestZLimit") {
				t.Fatalf("%+v %+v", got, seen)
			}
		})
	}
	t.Run("control", func(t *testing.T) {
		f := newObserveFixture(t, "", first+limitTest)
		usePlan(t, planOnlyA)
		out := t.TempDir()
		if _, err := f.observe(out, 0); err == nil || !strings.Contains(err.Error(), "UNSAFE_DROP") {
			t.Fatalf("the killer was not reported: %v", err)
		}
		if _, seen := f.verdict(t, out); !seen.ReceiptComplete {
			t.Fatalf("%+v", seen)
		}
	})
}

// AZU-V0-10043: a test that already fails cannot show a mutant. It is listed,
// and it keeps the receipt incomplete unless the selection runs it.
func TestObserveListsFailingTests_AZU_V0_10043(t *testing.T) {
	f := newObserveFixture(t, "", "func TestRed(t *testing.T) { t.Fatal() }\n\nfunc TestSkipped(t *testing.T) { t.Skip() }\n\nfunc TestUses(t *testing.T) { a.Small(1) }\n")
	for _, c := range []struct {
		name, plan string
		complete   bool
	}{{"unselected", planOnlyA, false}, {"selected", planBoth, true}} {
		t.Run(c.name, func(t *testing.T) {
			usePlan(t, c.plan)
			out := t.TempDir()
			_, err := f.observe(out, 0)
			_, seen := f.verdict(t, out)
			if seen.ReceiptComplete != c.complete || (err == nil) != c.complete || len(seen.UncoveredMerge) != 0 {
				t.Fatalf("%v %+v", err, seen)
			}
			if want := []observation{{"go:example.test/m/b", "TestRed", "fail"}}; !slices.Equal(seen.FailingAtMerge, want) || seen.SkippedAtMerge != 1 {
				t.Fatalf("failing %v, skipped %d", seen.FailingAtMerge, seen.SkippedAtMerge)
			}
		})
	}
}

// AZU-V0-10043: INT and TERM end go test and the test binary, keep no record
// of the unit they cut off and write no receipt.
func TestObserveInterrupt_AZU_V0_10043(t *testing.T) {
	if out := os.Getenv("REPLAY_INTERRUPT_OUT"); out != "" {
		f := observeFixture{root: os.Getenv("REPLAY_INTERRUPT_ROOT"), planner: os.Getenv("REPLAY_INTERRUPT_PLANNER"), ref: os.Getenv("REPLAY_INTERRUPT_REF")}
		_, err := f.observe(out, 0)
		fmt.Printf("observe ended: %v\n", err)
		return
	}
	f := newObserveFixture(t, "\t\"fmt\"\n\t\"os\"\n\t\"time\"\n", "func TestSlow(t *testing.T) {\n\ta.Small(1)\n\tname := os.Getenv(\"REPLAY_INTERRUPT_PIDS\")\n\tos.WriteFile(name+\".tmp\", []byte(fmt.Sprint(os.Getppid(), \" \", os.Getpid())), 0600)\n\tos.Rename(name+\".tmp\", name)\n\ttime.Sleep(2 * time.Minute)\n}\n")
	usePlan(t, planBoth)
	for _, sent := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		t.Run(sent.String(), func(t *testing.T) {
			out, pids := t.TempDir(), filepath.Join(t.TempDir(), "pids")
			command := exec.Command(os.Args[0], "-test.run=^TestObserveInterrupt_AZU_V0_10043$")
			command.Env = append(os.Environ(), "REPLAY_INTERRUPT_OUT="+out, "REPLAY_INTERRUPT_ROOT="+f.root, "REPLAY_INTERRUPT_PLANNER="+f.planner, "REPLAY_INTERRUPT_REF="+f.ref, "REPLAY_INTERRUPT_PIDS="+pids)
			var printed bytes.Buffer
			command.Stdout, command.Stderr = &printed, &printed
			if err := command.Start(); err != nil {
				t.Fatal(err)
			}
			ended := make(chan error, 1)
			go func() { ended <- command.Wait() }()
			var parent, child int
			for limit := time.Now().Add(90 * time.Second); child == 0; time.Sleep(20 * time.Millisecond) {
				if body, err := os.ReadFile(pids); err == nil {
					if _, err := fmt.Sscan(string(body), &parent, &child); err != nil {
						t.Fatal(err)
					}
				} else if time.Now().After(limit) {
					command.Process.Kill()
					<-ended
					t.Fatalf("the slow test never started: %s", printed.String())
				}
			}
			if err := command.Process.Signal(sent); err != nil {
				t.Fatal(err)
			}
			select {
			case <-ended:
			case <-time.After(30 * time.Second):
				command.Process.Kill()
				<-ended
			}
			for _, pid := range []int{parent, child} {
				process, err := os.FindProcess(pid)
				if err != nil {
					continue
				}
				limit := time.Now().Add(5 * time.Second)
				for process.Signal(syscall.Signal(0)) == nil {
					if time.Now().After(limit) {
						process.Kill()
						t.Errorf("process %d still runs after %s", pid, sent)
						break
					}
					time.Sleep(20 * time.Millisecond)
				}
			}
			if !strings.Contains(printed.String(), "observe ended: interrupted") {
				t.Errorf("printed %q", printed.String())
			}
			// b is the unit that was cut off; a may have finished.
			records, err := filepath.Glob(filepath.Join(out, "observe", "*", "parent", "*.json"))
			if err != nil || len(records) > 1 {
				t.Errorf("records of a cut-off suite: %v %v", records, err)
			}
			if _, err := os.Stat(filepath.Join(out, "safety")); err == nil {
				t.Error("an interrupted run wrote a receipt")
			}
		})
	}
}

// AZU-V0-10043: two runs never share one output directory.
func TestObserveRefusesSharedOut_AZU_V0_10043(t *testing.T) {
	f := newObserveFixture(t, "", limitTest)
	usePlan(t, planBoth)
	out := t.TempDir()
	if err := os.MkdirAll(filepath.Join(out, "observe"), 0700); err != nil {
		t.Fatal(err)
	}
	release, err := lockObserve(filepath.Join(out, "observe", "lock"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.observe(out, 0); err == nil || !strings.Contains(err.Error(), "another --observe run") {
		t.Fatalf("a second run was not refused: %v", err)
	}
	release()
	if _, err := f.observe(out, 0); err != nil {
		t.Fatal(err)
	}
}

// AZU-V0-10043: records are kept apart by everything that changes them.
func TestHostKeySeparatesRecords_AZU_V0_10043(t *testing.T) {
	root := t.TempDir()
	key, err := newHostKey(root, "implementation")
	if err != nil {
		t.Fatal(err)
	}
	if key.Tool == "" || key.Host == "" || !strings.Contains(key.Go, "GOVERSION=go") || !strings.Contains(key.Go, "GOARCH="+runtime.GOARCH) {
		t.Fatalf("%+v", key)
	}
	again, err := newHostKey(root, "implementation")
	if err != nil || again.digest() != key.digest() {
		t.Fatalf("the same host gave another key: %+v %v", again, err)
	}
	t.Setenv("GOFLAGS", "-tags=other")
	flagged, err := newHostKey(root, "implementation")
	if err != nil {
		t.Fatal(err)
	}
	digests := map[string]bool{key.digest(): true, flagged.digest(): true}
	for _, change := range []func(*hostKey){
		func(k *hostKey) { k.Implementation += "x" },
		func(k *hostKey) { k.Tool += "x" },
		func(k *hostKey) { k.Go += "x" },
		func(k *hostKey) { k.Host += "x" },
	} {
		other := key
		change(&other)
		digests[other.digest()] = true
	}
	if len(digests) != 6 {
		t.Fatalf("%d keys of 6", len(digests))
	}
}

// AZU-V0-10043: the producer runs both suites and every changed-line mutant,
// continues where a budget ended, and writes a receipt the comparator reads.
// What it could not run keeps the receipt incomplete.
func TestObserveProducesReceipt_AZU_V0_10043(t *testing.T) {
	f := newObserveFixture(t, "", strings.ReplaceAll(limitTest, "TestZLimit", "TestLimit"))
	const both = planBoth
	observeOnce := f.observe
	verdict := func(t *testing.T, out string) (safetyResult, observationReport) { return f.verdict(t, out) }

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
		usePlan(t, planOnlyA)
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

// goWrapper puts a go command first on PATH that runs script, a POSIX shell
// fragment, before the real one. $tree is the observed checkout.
func goWrapper(t *testing.T, script string) {
	t.Helper()
	real, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	writeFixture(t, filepath.Join(dir, "go"), "#!/bin/sh\n"+script+"\nexec '"+real+"' \"$@\"\n", 0700)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// withoutStrings is a GOROOT that lacks the package strings, as one does while
// it is being replaced.
func withoutStrings(t *testing.T) string {
	t.Helper()
	printed, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		t.Fatal(err)
	}
	whole, partial := strings.TrimSpace(string(printed)), t.TempDir()
	for _, dir := range []string{"", "src"} {
		if err := os.MkdirAll(filepath.Join(partial, dir), 0700); err != nil {
			t.Fatal(err)
		}
		entries, err := os.ReadDir(filepath.Join(whole, dir))
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if name := entry.Name(); name != "src" && name != "strings" {
				if err := os.Symlink(filepath.Join(whole, dir, name), filepath.Join(partial, dir, name)); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	return partial
}

// once is a shell condition that holds the first time only.
func once(t *testing.T) string {
	return "mkdir '" + filepath.Join(t.TempDir(), "once") + "' 2>/dev/null"
}

// wantUnsafe repeats an observation and expects what an undisturbed one finds:
// a complete receipt with b's dropped killer.
func (f observeFixture) wantUnsafe(t *testing.T, out string) {
	t.Helper()
	_, err := f.observe(out, 0)
	_, seen := f.verdict(t, out)
	if err == nil || !strings.Contains(err.Error(), "UNSAFE_DROP") || !seen.ReceiptComplete || seen.Mutants == 0 || seen.MutantsRun != seen.Mutants || len(seen.Unresolved) != 0 || len(seen.NotCompiling) != 0 {
		t.Fatalf("the repeated run lost a mutant: %v %+v", err, seen)
	}
}

// AZU-V0-10043: TERM during a mutant's build says nothing about the mutant, so
// the repeated run still reports the miss it shows.
func TestObserveInterruptedBuild_AZU_V0_10043(t *testing.T) {
	if out := os.Getenv("REPLAY_BUILD_OUT"); out != "" {
		f := observeFixture{root: os.Getenv("REPLAY_BUILD_ROOT"), planner: os.Getenv("REPLAY_BUILD_PLANNER"), ref: os.Getenv("REPLAY_BUILD_REF")}
		_, err := f.observe(out, 0)
		fmt.Printf("observe ended: %v\n", err)
		return
	}
	f := newObserveFixture(t, "", limitTest)
	usePlan(t, planOnlyA)
	out, ready := t.TempDir(), filepath.Join(t.TempDir(), "ready")
	t.Setenv("REPLAY_BUILD_READY", ready)
	goWrapper(t, "if [ \"$1\" = build ] && "+once(t)+"; then : >\"$REPLAY_BUILD_READY\"; exec sleep 120; fi")
	command := exec.Command(os.Args[0], "-test.run=^TestObserveInterruptedBuild_AZU_V0_10043$")
	command.Env = append(os.Environ(), "REPLAY_BUILD_OUT="+out, "REPLAY_BUILD_ROOT="+f.root, "REPLAY_BUILD_PLANNER="+f.planner, "REPLAY_BUILD_REF="+f.ref)
	var printed bytes.Buffer
	command.Stdout, command.Stderr = &printed, &printed
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { ended <- command.Wait() }()
	for limit := time.Now().Add(90 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if _, err := os.Stat(ready); err == nil {
			break
		}
		if time.Now().After(limit) {
			command.Process.Kill()
			<-ended
			t.Fatalf("the mutant build never started: %s", printed.String())
		}
	}
	if err := command.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ended:
	case <-time.After(30 * time.Second):
		command.Process.Kill()
		<-ended
	}
	if !strings.Contains(printed.String(), "observe ended: interrupted") {
		t.Errorf("printed %q", printed.String())
	}
	f.wantUnsafe(t, out)
}

// AZU-V0-10043: a mutant whose build the host ended is unresolved. It keeps
// the receipt incomplete, and the repeated run builds it again.
func TestObserveBuildEndedByHost_AZU_V0_10043(t *testing.T) {
	for _, c := range []struct{ name, end string }{
		{"no-space", "echo 'go: creating work dir: mkdir /tmp/go-build1: no space left on device' >&2; exit 1"},
		{"no-space-in-compiler", "printf '# example.test/m/a\\na/a.go:4:2: could not write export data: no space left on device\\n' >&2; exit 1"},
		{"killed-compiler", "printf '# example.test/m/a\\n/go/tool/compile: signal: killed\\n' >&2; exit 1"},
		{"killed", "kill -9 $$"},
		{"silent", "exit 1"},
		{"missing-package", "export GOROOT='" + withoutStrings(t) + "'"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newObserveFixture(t, "", limitTest)
			usePlan(t, planOnlyA)
			goWrapper(t, "if [ \"$1\" = build ] && "+once(t)+"; then "+c.end+"; fi")
			out := t.TempDir()
			_, err := f.observe(out, 0)
			_, seen := f.verdict(t, out)
			if err == nil || seen.ReceiptComplete || len(seen.Unresolved) != 1 || len(seen.NotCompiling) != 0 || seen.MutantsRun != seen.Mutants-1 {
				t.Fatalf("%v %+v", err, seen)
			}
			f.wantUnsafe(t, out)
		})
	}
}

// AZU-V0-10043: build verdicts of the first record format, which also called
// a build broken that the host had ended, are determined again.
func TestObserveIgnoresOldVerdicts_AZU_V0_10043(t *testing.T) {
	f := newObserveFixture(t, "", limitTest)
	usePlan(t, planOnlyA)
	out := t.TempDir()
	f.wantUnsafe(t, out)
	files, err := filepath.Glob(filepath.Join(out, "observe", "*", "population.json"))
	if err != nil || len(files) != 1 {
		t.Fatalf("%v %v", files, err)
	}
	body, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	var kept population
	if err := json.Unmarshal(body, &kept); err != nil || len(kept.Verdicts) == 0 {
		t.Fatalf("%s: %v", body, err)
	}
	for id := range kept.Verdicts {
		kept.Verdicts[id] = "broken"
	}
	kept.Format = recordFormat - 1
	for name, old := range map[string]any{"map": kept.Verdicts, "format": kept} {
		if err := writeJSON(files[0], old); err != nil {
			t.Fatal(err)
		}
		t.Run(name, func(t *testing.T) { f.wantUnsafe(t, out) })
	}
}

// AZU-V0-10043: a unit the host ended has no result in any phase. The record
// is not retained, so the repeated run runs the unit again.
func TestObserveUnitEndedByHost_AZU_V0_10043(t *testing.T) {
	events := func(lines ...string) string {
		body := ""
		for _, line := range lines {
			body += "echo '" + line + "'; "
		}
		return body + "exit 1"
	}
	const failed = `{"Action":"fail","Package":"example.test/m/b"}`
	ends := []struct{ name, end string }{
		{"no-space", events(`{"Action":"run","Test":"TestZLimit"}`, `{"Action":"output","Test":"TestZLimit","Output":"write x: no space left on device\\n"}`, `{"Action":"fail","Test":"TestZLimit"}`, failed)},
		{"killed-binary", events(`{"Action":"run","Test":"TestZLimit"}`, `{"Action":"output","Test":"TestZLimit","Output":"signal: killed\\n"}`, failed)},
		{"killed", "kill -9 $$"},
		{"build-failed", events(`{"ImportPath":"example.test/m/b","Action":"build-output","Output":"link: mapping output file failed\\n"}`, `{"ImportPath":"example.test/m/b","Action":"build-fail"}`, `{"Action":"fail","Package":"example.test/m/b","FailedBuild":"example.test/m/b"}`)},
		{"missing-package", "export GOROOT='" + withoutStrings(t) + "'"},
	}
	// The nth test command of b is the parent's, the merge's or a mutant's.
	for nth, phase := range []string{"parent", "merge", "mutant"} {
		for _, c := range ends {
			t.Run(phase+"-"+c.name, func(t *testing.T) {
				f := newObserveFixture(t, "", limitTest)
				usePlan(t, planOnlyA)
				count := filepath.Join(t.TempDir(), "count")
				goWrapper(t, "case \"$*\" in 'test -json'*m/b) echo >>'"+count+"'; if [ $(wc -l <'"+count+"') -eq "+strconv.Itoa(nth+1)+" ]; then "+c.end+"; fi;; esac")
				out := t.TempDir()
				_, err := f.observe(out, 0)
				_, seen := f.verdict(t, out)
				unsettled := map[string][]reasoned{"parent": seen.UncoveredParent, "merge": seen.UncoveredMerge, "mutant": seen.Unresolved}[phase]
				if err == nil || seen.ReceiptComplete || len(unsettled) != 1 {
					t.Fatalf("%v %+v", err, seen)
				}
				f.wantUnsafe(t, out)
			})
		}
	}
}

// AZU-V0-10043: only compiler messages about the changed file's own package
// prove that a mutant does not build.
func TestCompileErrorIsProven_AZU_V0_10043(t *testing.T) {
	const header = "# example.test/m/a\n"
	tree := t.TempDir()
	writeFixture(t, filepath.Join(tree, "go.mod"), "module example.test/m\n", 0600)
	writeFixture(t, filepath.Join(tree, "a/a.go"), "package a\n\nimport \"strings\"\n", 0600)
	writeFixture(t, filepath.Join(tree, "a/b.go"), "package a\n", 0600)
	writeFixture(t, filepath.Join(tree, "a/c.go"), "package a\n\n// #include <x.h>\nimport \"C\"\n", 0600)
	for _, c := range []struct {
		name, output string
		proven       bool
	}{
		{"message", header + "a/a.go:4:9: undefined: x\n", true},
		{"dot path", header + "./a/a.go:4:9: undefined: x\n", true},
		{"continued", header + "a/a.go:4:9: cannot use x as T value:\n\tT is an interface\na/a.go:9:1: too many errors\n", true},
		{"with another file", header + "a/b.go:4:9: undefined: y\na/a.go:4:9: undefined: x\n", true},
		{"nothing", "", false},
		{"header only", header, false},
		{"another file only", header + "a/b.go:4:9: undefined: y\n", false},
		{"another package", "# example.test/m/c\nc/c.go:4:9: undefined: y\n" + header + "a/a.go:4:9: undefined: x\n", false},
		{"no position", "go: mkdir /tmp/x: permission denied\n", false},
		{"disk full after a message", header + "a/a.go:4:9: undefined: x\nmkdir /tmp/x: no space left on device\n", false},
		{"disk full in a message", header + "a/a.go:4:9: write x: no space left on device\n", false},
		{"missing import", header + "a/a.go:3:8: could not import fmt (open /c/x-d: no such file or directory)\n", false},
		{"killed", header + "a/a.go:4:9: undefined: x\n/go/compile: signal: killed\n", false},
		{"device gone", header + "a/a.go:5:1: I/O error: read a/a.go: device not configured\n", false},
		{"read timed out", header + "a/a.go:5:1: I/O error: read a/a.go: operation timed out\n", false},
		{"package not in std", "a/a.go:3:8: package strings is not in std (/go/src/strings)\n", false},
		{"module proxy down", "a/a.go:3:8: example.test/dep@v1.0.0: Get \"http://127.0.0.1:9/x.zip\": dial tcp 127.0.0.1:9: connect: connection refused\n", false},
		{"module proxy off", "go: downloading example.test/dep v1.0.0\na/a.go:3:8: module lookup disabled by GOPROXY=off\n", false},
		{"module unreadable", "a/a.go:3:8: open /cache/go.mod: permission denied\n", false},
		{"load error under a header", header + "a/a.go:3:8: package strings is not in std (/go/src/strings)\n", false},
		{"load error before a header", "a/a.go:3:8: package strings is not in std (/go/src/strings)\n" + header + "a/a.go:4:9: undefined: x\n", false},
		{"load error after a message", header + "a/a.go:4:9: undefined: x\na/a.go:3:8: package strings is not in std (/go/src/strings)\n", false},
		{"load error below the imports", "a/a.go:7:12: pattern x.txt: no matching files found\n", false},
		{"header of another package", "# example.test/m/b\na/a.go:4:9: undefined: x\n", false},
		{"header of another module", "# example.org/a\na/a.go:4:9: undefined: x\n", false},
		{"vet header", "# [example.test/m/a]\na/a.go:4:9: undefined: x\n", false},
		{"linker", header + "main.main: relocation target main.x not defined\n", false},
		{"C compiler", header + "a/a.go:4:9: undefined: x\na/c.go:9:9: could not determine what C.x refers to\n", false},
		{"unused import only", header + "a/a.go:3:8: \"strings\" imported and not used\n", false},
		{"unused import too", header + "a/a.go:3:8: \"strings\" imported and not used\na/a.go:4:9: undefined: x\n", true},
		{"file is gone", header + "a/a.go:4:9: undefined: x\na/z.go:4:9: undefined: x\n", false},
	} {
		if got := compileError(tree, []byte(c.output), "a/a.go"); (got != "") != c.proven {
			t.Errorf("%s: %q", c.name, got)
		}
	}
}

// AZU-V0-10043: a mutant the compiler refuses is not run, and one that builds
// but breaks a package using it is noticed by that package's tests. So is one
// that ends a test binary early with status 0.
func TestObserveCompilerNotices_AZU_V0_10043(t *testing.T) {
	f := newObserveFixture(t, "", "func TestUses(t *testing.T) { a.Small(1) }\n")
	usePlan(t, planOnlyA)
	for _, c := range []struct {
		name, end string
		killed    bool
	}{
		{"mutant", "if [ \"$1\" = build ]; then printf '# example.test/m/a\\na/a.go:4:9: undefined: x\\n' >&2; exit 1; fi", false},
		{"user", `case "$*" in 'test -json'*m/b) if ! git diff --quiet; then echo '{"ImportPath":"example.test/m/b","Action":"build-output","Output":"# example.test/m/b [example.test/m/b.test]\\n"}'; echo '{"ImportPath":"example.test/m/b","Action":"build-output","Output":"b/b_test.go:9:1: undefined: x\\n"}'; echo '{"Action":"fail","FailedBuild":"example.test/m/b"}'; exit 1; fi;; esac`, true},
		{"early-exit", `case "$*" in 'test -json'*m/b) if ! git diff --quiet; then echo '{"Action":"pass","Test":"TestOther"}'; echo '{"Action":"pass"}'; exit 0; fi;; esac`, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			goWrapper(t, c.end)
			out := t.TempDir()
			_, err := f.observe(out, 0)
			_, seen := f.verdict(t, out)
			unsafe := err != nil && strings.Contains(err.Error(), "UNSAFE_DROP")
			if len(seen.Unresolved) != 0 || unsafe != c.killed || (len(seen.NotCompiling) == 0) != c.killed || seen.ReceiptComplete != c.killed {
				t.Fatalf("%v %+v", err, seen)
			}
		})
	}
}

// AZU-V0-10043: the proof reads what the installed Go prints. A type error is
// one in every form, and a package it cannot load is none.
func TestCompileErrorReadsGo_AZU_V0_10043(t *testing.T) {
	const good = "package a\n\nimport \"strings\"\n\nfunc F(s string) string { return strings.ToUpper(s) }\n"
	partial := withoutStrings(t)
	for _, c := range []struct {
		name, file, body, goroot string
		run                      []string
		proven                   bool
	}{
		{"type error", "a/a.go", strings.Replace(good, "(s) }", "(s) - s }", 1), "", []string{"build", "./a"}, true},
		{"type error in the root", "m.go", "package m\n\nvar X int = \"s\"\n", "", []string{"build", "./."}, true},
		{"unused import", "a/a.go", strings.Replace(good, "strings.ToUpper(s)", "s", 1), "", []string{"build", "./a"}, false},
		{"package missing", "a/a.go", good, partial, []string{"build", "./a"}, false},
		{"embedded file missing", "a/a.go", "package a\n\nimport _ \"embed\"\n\n//go:embed x.txt\nvar X string\n", "", []string{"build", "./a"}, false},
		{"test in the package", "a/a.go", strings.Replace(good, "F(s string)", "F()", 1), "", []string{"test", "example.test/m/a"}, true},
		{"test beside the package", "a/a.go", strings.Replace(good, "func F(", "func G(", 1), "", []string{"test", "example.test/m/a"}, true},
		{"user", "a/a.go", strings.Replace(good, "func F(", "func G(", 1), "", []string{"test", "example.test/m/b"}, true},
		{"user, package missing", "a/a.go", good, partial, []string{"test", "example.test/m/b"}, false},
		{"test, package missing", "a/a.go", good, partial, []string{"test", "example.test/m/a"}, false},
		{"test, embedded file missing", "a/a.go", "package a\n\nimport _ \"embed\"\n\n//go:embed x.txt\nvar X string\n", "", []string{"test", "example.test/m/a"}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			tree := t.TempDir()
			writeFixture(t, filepath.Join(tree, "go.mod"), "module example.test/m\n\ngo 1.22\n", 0600)
			writeFixture(t, filepath.Join(tree, "a/a.go"), good, 0600)
			internal := "package a\n\nimport \"testing\"\n\nfunc TestF(t *testing.T) { _ = F(\"x\") }\n"
			external := "package a_test\n\nimport (\n\t\"testing\"\n\n\t\"example.test/m/a\"\n)\n\nfunc TestF(t *testing.T) { _ = a.F(\"x\") }\n"
			if c.name == "test beside the package" {
				internal = "package a\n"
				writeFixture(t, filepath.Join(tree, "a/x_test.go"), external, 0600)
			}
			writeFixture(t, filepath.Join(tree, "a/a_test.go"), internal, 0600)
			writeFixture(t, filepath.Join(tree, "b/b_test.go"), strings.Replace(external, "package a_test", "package b", 1), 0600)
			writeFixture(t, filepath.Join(tree, filepath.FromSlash(c.file)), c.body, 0600)
			if c.goroot != "" {
				t.Setenv("GOROOT", c.goroot)
			}
			o := observer{interrupt: t.Context(), tree: tree}
			if c.run[0] == "build" {
				seen := o.goCommand("build", "-o", os.DevNull, c.run[1])
				if got := compileError(tree, seen.Stderr, c.file); seen.ExitStatus == 0 || (got != "") != c.proven {
					t.Fatalf("status %d, %q from:\n%s", seen.ExitStatus, got, seen.Stderr)
				}
				return
			}
			if record := o.runUnit("go:"+c.run[1], false); !record.Failed || record.unsettled == c.proven {
				t.Fatalf("%+v", record)
			}
		})
	}
}

// AZU-V0-10043: a mutant the real compiler refuses still counts as one that
// does not compile, and the receipt is complete without it.
func TestObserveRealCompileError_AZU_V0_10043(t *testing.T) {
	f := newChangedFixture(t, "", limitTest, `s + "?"`)
	usePlan(t, planOnlyA)
	out := t.TempDir()
	_, err := f.observe(out, 0)
	_, seen := f.verdict(t, out)
	if err == nil || !strings.Contains(err.Error(), "UNSAFE_DROP") || !seen.ReceiptComplete || len(seen.Unresolved) != 0 ||
		len(seen.NotCompiling) != 1 || !strings.Contains(seen.NotCompiling[0], "swap-binary") {
		t.Fatalf("%v %+v", err, seen)
	}
}

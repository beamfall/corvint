// SPDX-License-Identifier: Apache-2.0

//go:build unix

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func goEvents(events ...string) []byte {
	var out strings.Builder
	for _, e := range events {
		f := strings.Fields(e)
		switch {
		case f[0] == "panic":
			fmt.Fprintf(&out, "{\"Action\":\"output\",\"Package\":%q,\"Output\":\"panic: %s\\n\"}\n", f[1], strings.Join(f[2:], " "))
		case len(f) == 2:
			fmt.Fprintf(&out, "{\"Action\":%q,\"Package\":%q}\n", f[0], f[1])
		default:
			fmt.Fprintf(&out, "{\"Action\":%q,\"Package\":%q,\"Test\":%q}\n", f[0], f[1], f[2])
		}
	}
	return []byte(out.String())
}

// One Go package that breaks must not hide the failure of a test the plan does
// not select in another package. A break that hides no miss, or beside which
// nothing reports, still drops the case.
func TestGoPackageBreaksBesideOthers_FIH_V1_005_006(t *testing.T) {
	const leaf, other, third = "oracle.invalid/leaf", "oracle.invalid/leaf/other", "oracle.invalid/leaf/third"
	goneFails := []string{"pass " + leaf + " TestValue", "fail " + other + " TestGone", "fail " + other}
	for _, tc := range []struct {
		name   string
		events []string
		status string
		detail string
	}{
		{"does not build", append(slices.Clone(goneFails), "fail "+third), faultError, "other#TestGone"},
		{"does not build, reported first", append([]string{"fail " + third}, goneFails...), faultError, "other#TestGone"},
		{"panics", append([]string{"panic " + third + " boom", "fail " + third + " TestThird", "fail " + third}, goneFails...), faultError, "other#TestGone"},
		{"times out", append([]string{"panic " + third + " test timed out after 1m0s", "fail " + third}, goneFails...), faultError, "other#TestGone"},
		{"beside a selected failure", []string{"fail " + leaf + " TestValue", "fail " + leaf, "pass " + other + " TestGone", "fail " + third}, faultNoKill, "without a failing test"},
		{"beside passing packages", []string{"pass " + leaf + " TestValue", "pass " + other + " TestGone", "fail " + third}, faultNoKill, "without a failing test"},
		{"beside a failure that is no evidence", []string{"pass " + leaf + " TestValue", "pass " + other + " TestGone", "fail " + other + " TestFlaky", "fail " + other, "fail " + third}, faultNoKill, "without a failing test"},
		{"no package reports", []string{"fail " + leaf, "fail " + other, "fail " + third}, faultNoKill, "without a failing test"},
		{"the only report is of the broken package", []string{"panic " + other + " boom", "fail " + other + " TestGone", "fail " + other}, faultNoKill, "panicked"},
	} {
		for _, measures := range []int{0, 1, 2} {
			c := scriptedCase(t, measures, []string{"go:" + other + "#TestFlaky"}, func(tree string, _ []planEntry) (RunResult, error) {
				if tree == "faulted" {
					return goOutcomes(goEvents(tc.events...))
				}
				return RunResult{"go:" + leaf + "#TestValue": Pass, "go:" + other + "#TestGone": Pass, "go:" + third + "#TestThird": Pass}, nil
			})
			fr := c.Faults[0]
			if fr.Status != tc.status || !strings.Contains(fr.Detail, tc.detail) || (fr.Dropped == dropTreeBroken) != (tc.status == faultNoKill) {
				t.Errorf("%s, measures %d: %s, dropped %q, detail %q; want %s", tc.name, measures, fr.Status, fr.Dropped, fr.Detail, tc.status)
			}
		}
	}
}

// `go test` exits 1 for every defect of a package. With another status the
// command itself ended early, so what it had not reported is lost.
func TestGoCommandEndsEarly_FIH_V1_005(t *testing.T) {
	for events, want := range map[string]string{string(goEvents("pass p TestA")): caseError, string(goEvents("pass p TestA", "panic q boom", "fail q")): caseError, string(goEvents("pass p TestA")) + "{\"Action\":": caseError, "{\"Action\":": caseDropped, "": caseDropped} {
		file := filepath.Join(t.TempDir(), "events")
		if err := os.WriteFile(file, []byte(events), 0o600); err != nil {
			t.Fatal(err)
		}
		a := goAdapter{goTest: []string{"sh", "-c", `cat "$0"; exit 2`, file}, timeout: time.Minute}
		_, err := a.Run(context.Background(), t.TempDir(), nil)
		if got := caseOf(t, err); got != want {
			t.Errorf("events %q: case %s, want %s (%v)", events, got, want, err)
		}
	}
}

// A run that ends with a status that is no test outcome has lost tests when some
// did report. One in which no test reported is a tree that does not run.
func TestOtherExitStatus_FIH_V1_005_008(t *testing.T) {
	check := func(t *testing.T, name string, err error, want string) {
		t.Helper()
		if got := caseOf(t, err); got != want {
			t.Errorf("%s: case %s, want %s (run error: %v)", name, got, want, err)
		}
	}
	const passed = `<testcase classname="tests.test_a" name="test_one" file="tests/test_a.py" time="0"/>`
	const collector = `<testcase classname="" name="tests.test_b" file="tests/test_b.py"><error message="collection failure"/></testcase>`
	const internal = `<testcase classname="pytest" name="internal" time="0"><error message="internal error">E</error></testcase>`
	wrap := func(body string) string { return `<testsuites><testsuite>` + body + `</testsuite></testsuites>` }
	for _, tc := range []struct{ name, report, exit, want string }{
		{"interrupted", wrap(passed), "2", caseError},
		{"internal error", wrap(passed + internal), "3", caseError},
		{"cut short", `<testsuites><testsuite>` + passed + `<testca`, "3", caseError},
		{"interrupted before a test", wrap(""), "2", caseDropped},
		{"interrupted in collection", wrap(collector), "2", caseDropped},
		{"internal error before a test", wrap(internal), "3", caseDropped},
		{"cut short, exit 1", `<testsuites><testsuite>` + passed + `<testca`, "1", caseError},
		{"a testcase the contract refuses, exit 1", wrap(passed + internal), "1", caseError},
		{"cut short before a test, exit 1", `<testsuites><testsui`, "1", caseDropped},
		{"no report", "", "2", caseDropped},
		{"no tests collected", wrap(""), "5", caseDropped},
	} {
		adapter, _ := pytestHarness(t, tc.report, tc.exit)
		_, err := adapter.Run(context.Background(), t.TempDir(), nil)
		check(t, "pytest "+tc.name, err, tc.want)
	}
	for _, runner := range []string{"vitest", "jest"} {
		s := newStubbed(t, runner, map[string]string{"src/a.test.ts": "", "src/z.test.ts": ""})
		failing := s.jestReport(jestFile{"src/z.test.ts", "failed", []jestTest{{[]string{"z"}, "failed"}}})
		_, _, err := s.run(failing, "7", nil) // Jest's testFailureExitCode
		check(t, runner+" failure status", err, caseError)
		_, _, err = s.run(failing[:len(failing)-1], "7", nil)
		check(t, runner+" cut short", err, caseError)
		_, _, err = s.run(failing[:len(failing)-1], "1", nil)
		check(t, runner+" cut short, exit 1", err, caseError)
		_, _, err = s.run(s.jestReport(jestFile{"src/a.test.ts", "failed", nil}), "7", nil)
		check(t, runner+" no test reported", err, caseDropped)
	}
	s := newStubbed(t, "rspec", map[string]string{"spec/a_spec.rb": ""})
	_, _, err := s.run(`{"summary":{"errors_outside_of_examples_count":0,"example_count":1,"failure_count":1,"pending_count":0},"examples":[{"id":"./spec/a_spec.rb[1:1]","description":"x","full_description":"x","status":"failed","file_path":"./spec/a_spec.rb","line_number":1,"run_time":0.1,"exception":{"class":"E","message":"m"}}]}`, "7", nil)
	check(t, "rspec --failure-exit-code", err, caseError)
	_, _, err = s.run(`{"summary":{"errors_outside_of_examples_count":0,"example_count":0,"failure_count":0,"pending_count":0},"examples":[]}`, "7", nil)
	check(t, "rspec no example", err, caseDropped)
	m := newStubbed(t, "minitest", map[string]string{"test/z_test.rb": strings.Replace(strings.Replace(minitestSource, "%s", "ZTest", 1), "%s", "def test_x; end", 1)})
	m.minitestReport("test/z_test.rb", rubyTest{"ZTest#test_x", "FAILED"})
	_, _, err = m.run("", "7", nil)
	check(t, "minitest", err, caseError)
	// The first file writes no report, and only the later one shows a test.
	source := strings.Replace(strings.Replace(minitestSource, "%s", "ATest", 1), "%s", "def test_x; end", 1)
	m = newStubbed(t, "minitest", map[string]string{"test/a_test.rb": source, "test/z_test.rb": strings.Replace(source, "ATest", "ZTest", 1)})
	m.minitestReport("test/z_test.rb", rubyTest{"ZTest#test_x", "FAILED"})
	_, _, err = m.run("", "7", nil)
	check(t, "minitest, no report before a report", err, caseError)
}

// Output past the capture bound and a process cleanup that is not proved say
// nothing about the tree, for pytest as for every other runner.
func TestPytestStoppedByHarness_FIH_V1_005(t *testing.T) {
	overflow := pytestAdapter{pytest: []string{"sh", "-c", "head -c 34000000 /dev/zero; exit 1", "pytest"}, timeout: time.Minute}
	unproved := pytestAdapter{pytest: []string{"pytest"}, timeout: time.Minute, command: func(context.Context, string, time.Duration, ...string) ([]byte, error) {
		return nil, fmt.Errorf("%w: state HOLD", errCleanupUnproved)
	}}
	for mark, adapter := range map[error]pytestAdapter{errOutputOverflow: overflow, errCleanupUnproved: unproved} {
		_, err := adapter.Run(context.Background(), t.TempDir(), nil)
		if !errors.Is(err, mark) {
			t.Errorf("Run error = %v, want %v in its chain", err, mark)
		}
		if got := caseOf(t, err); got != caseError {
			t.Errorf("%v: case %s, want %s", mark, got, caseError)
		}
	}
}

// Measure 2 compares with one clean run of the head. A test whose name changes
// from run to run is in none of the others, and must not stop the case.
func TestUnstableNames_FIH_V1_005_010(t *testing.T) {
	for _, measures := range []int{0, 1, 2} {
		n := 0
		c := scriptedCase(t, measures, nil, func(tree string, _ []planEntry) (RunResult, error) {
			n++
			o := Pass
			if tree == "faulted" {
				o = Fail
			}
			return RunResult{lostUnit + "#TestValue": o, fmt.Sprintf("%s#Test_%d", lostUnit, n): Pass}, nil
		})
		if c.Status != caseCounted {
			t.Errorf("measures %d: case %s, %+v", measures, c.Status, c.Faults[0])
		}
	}
}

// A later faulted run that breaks does not take back what an earlier one said,
// and a rerun of the failing tests is no whole run even when a later one is.
func TestLaterFaultedRunBreaks_FIH_V1_005_006_010(t *testing.T) {
	const value, gone, broken = lostUnit + "#TestValue", lostUnit + "/other#TestGone", "the tree does not build"
	for _, measures := range []int{0, 1, 2} {
		for failing, want := range map[string]string{gone: caseError, value: caseDropped} {
			n := 0
			c := scriptedCase(t, measures, nil, func(tree string, _ []planEntry) (RunResult, error) {
				run := RunResult{value: Pass, gone: Pass}
				if tree == "faulted" {
					if n++; n > 1 {
						return nil, errors.New(broken)
					}
					run[failing] = Fail
				}
				return run, nil
			})
			if c.Status != want || !strings.Contains(c.Faults[0].Detail, broken) {
				t.Errorf("%s fails, measures %d: case %s, want %s: %+v", failing, measures, c.Status, want, c.Faults[0])
			}
		}
	}
	reruns := 0
	c := scriptedCase(t, 2, nil, func(tree string, entries []planEntry) (RunResult, error) {
		run := RunResult{value: Pass, gone: Pass}
		if tree == "faulted" {
			if run[value] = Fail; entries != nil {
				if reruns++; reruns == 2 {
					return nil, errors.New("does not run alone")
				}
			}
		}
		return run, nil
	})
	if c.Status != caseCounted {
		t.Errorf("fallback in the third run: %s, %+v", c.Status, c.Faults[0])
	}
}

// The real pytest, when FAULT_HARNESS_PYTHON names a Python that has it.
func TestRealPytestStopsEarly_FIH_V1_005_008(t *testing.T) {
	python := os.Getenv("FAULT_HARNESS_PYTHON")
	if python == "" {
		t.Skip("FAULT_HARNESS_PYTHON names no Python with pytest")
	}
	const first = "import os, sys, pytest\n\ndef test_first():\n    assert True\n\n"
	const last = "\ndef test_last():\n    assert True\n"
	for _, tc := range []struct {
		name, body string
		flags      []string
		want       string
	}{
		{"pytest.exit", first + "def test_stop():\n    pytest.exit('stop')\n" + last, nil, caseError},
		{"KeyboardInterrupt", first + "def test_stop():\n    raise KeyboardInterrupt\n" + last, nil, caseError},
		{"--stepwise", first + "def test_stop():\n    assert False\n" + last, []string{"--stepwise"}, caseError},
		{"exit in collection", "import pytest\npytest.exit('stop')\n", nil, caseDropped},
		{"80 MB of output", first + "def test_stop():\n    for _ in range(80):\n        os.write(1, b'x' * (1 << 20))\n" + last, []string{"-s"}, caseError},
	} {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, "test_a.py"), []byte(tc.body), 0o600); err != nil {
			t.Fatal(err)
		}
		adapter := pytestAdapter{pytest: append([]string{python, "-m", "pytest"}, tc.flags...), timeout: time.Minute}
		_, err := adapter.Run(context.Background(), root, nil)
		if got := caseOf(t, err); got != tc.want {
			t.Errorf("%s: case %s, want %s (%v)", tc.name, got, tc.want, err)
		}
	}
}

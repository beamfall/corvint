// SPDX-License-Identifier: Apache-2.0

//go:build unix

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Beamfall/corvint/internal/execfile"
)

const lostUnit = "go:oracle.invalid/leaf"

// scriptedCase runs one mutant of a three-commit repository (base, head, pin)
// through an adapter that answers by tree: "pin", "head" or "faulted". The plan
// selects lostUnit. measures is the --cost-measures level.
func scriptedCase(t *testing.T, measures int, unrunnable []string, answer func(tree string, entries []planEntry) (RunResult, error)) caseResult {
	t.Helper()
	repo := newFixtureRepo(t)
	repo.writeGoModule()
	base := repo.commit("base")
	repo.write("leaf.go", "package leaf\n\nfunc Value() int { return 2 - 1 }\n")
	head := repo.commit("older head")
	repo.write("leaf.go", "package leaf\n\nfunc Value() int { return 1 * 1 }\n")
	pin := repo.commit("pin")
	adapter := &scriptedAdapter{answer: func(root string, entries []planEntry) (RunResult, error) {
		body, _ := os.ReadFile(filepath.Join(root, "leaf.go"))
		tree := "pin"
		if bytes.Contains(body, []byte("2 + 1")) {
			tree = "faulted"
		} else if bytes.Contains(body, []byte("2 - 1")) {
			tree = "head"
		}
		run, err := answer(tree, entries)
		for id := range run {
			if entries != nil && !selects(entries, id) {
				delete(run, id)
			}
		}
		return run, err
	}}
	planner, mode := fakePlanner(t)
	setMode(t, mode, lostUnit)
	cfg := runConfig{Source: repo.root, Clones: t.TempDir(), Adapter: adapter, Binary: planner, Unrunnable: unrunnable, ConfirmFailingOnly: measures == 2}
	if measures > 0 {
		cfg.PinSHA = pin
	}
	f := fault{ID: "m1", Path: "leaf.go", Line: 3, Offset: len("package leaf\n\nfunc Value() int { return 2 "), Before: "-", After: "+", Operator: "arithmetic-swap"}
	c := newHarness(cfg).runCase(context.Background(), harnessCase{ID: "a", Kind: "mutants", BaseSHA: base, HeadSHA: head, Faults: []fault{f}})
	if len(c.Faults) != 1 {
		t.Fatalf("case: %+v", c)
	}
	return c
}

const absent = Outcome("") // a test the run does not report

// The tests of a repository are lostUnit#TestValue, which the plan selects, and
// other#TestGone, which it does not. Each row gives TestGone's outcome at the
// pin, at the case head and with the fault.
func TestLostAndUnprovenTests_FIH_V1_005_006_010(t *testing.T) {
	const value, gone = lostUnit + "#TestValue", lostUnit + "/other#TestGone"
	for _, tc := range []struct {
		name               string
		measures           []int
		pin, head, faulted Outcome
		valueFails         bool
		unrunnable         bool
		status             string
		misses             []string
		detail             string
	}{
		// A runner that stops at the first failure reports the rest nowhere.
		{"lost with the fault", []int{0, 1, 2}, Pass, Pass, absent, true, false, faultError, nil, "have no result"},
		{"lost with the fault, new since the pin", []int{0, 1, 2}, absent, Pass, absent, true, false, faultError, nil, "have no result"},
		{"lost with the fault, new since the pin, nothing fails", []int{0, 2}, absent, Pass, absent, false, false, faultError, nil, "have no result"},
		{"removed by the change", []int{1, 2}, Pass, absent, absent, true, false, faultKilled, nil, ""},
		// The pin does not say what a test does at the case head.
		{"absent at the pin", []int{0, 1, 2}, absent, Pass, Fail, true, false, faultKilled, []string{gone}, ""},
		{"failing at the pin", []int{0, 1, 2}, Fail, Pass, Fail, true, false, faultKilled, []string{gone}, ""},
		{"skipped at the pin", []int{0, 1, 2}, Skip, Pass, Fail, true, false, faultKilled, []string{gone}, ""},
		{"absent at the pin, the only failure", []int{0, 1, 2}, absent, Pass, Fail, false, false, faultKilled, []string{gone}, ""},
		{"clean nowhere", []int{1, 2}, Fail, Fail, Fail, true, false, faultError, nil, "TestGone"},
		{"clean nowhere, no measures", []int{0}, Fail, Fail, Fail, true, false, faultKilled, nil, ""},
		{"clean nowhere, declared unrunnable", []int{1, 2}, Fail, Fail, Fail, true, true, faultKilled, nil, ""},
	} {
		for _, measures := range tc.measures {
			var unrunnable []string
			if tc.unrunnable {
				unrunnable = []string{gone}
			}
			c := scriptedCase(t, measures, unrunnable, func(tree string, _ []planEntry) (RunResult, error) {
				run := RunResult{value: Pass, lostUnit + "/other#TestDouble": Pass}
				if tree == "faulted" && tc.valueFails {
					run[value] = Fail
				}
				if o := map[string]Outcome{"pin": tc.pin, "head": tc.head, "faulted": tc.faulted}[tree]; o != absent {
					run[gone] = o
				}
				return run, nil
			})
			fr := c.Faults[0]
			if fr.Status != tc.status || !slices.Equal(fr.Misses, tc.misses) || !strings.Contains(fr.Detail, tc.detail) || (c.Status == caseError) != (tc.status == faultError) {
				t.Errorf("%s, measures %d: case %s, fault %s, kills %v, misses %v, detail %q; want %s, misses %v", tc.name, measures, c.Status, fr.Status, fr.Kills, fr.Misses, fr.Detail, tc.status, tc.misses)
			}
		}
	}
}

// Without the fault the failing tests must give outcomes: a clean run that
// breaks says nothing about them, so it is no reason to drop the case.
func TestCleanRunBreaks_FIH_V1_005_010(t *testing.T) {
	c := scriptedCase(t, 1, nil, func(tree string, _ []planEntry) (RunResult, error) {
		switch tree {
		case "head":
			return nil, errors.New("the clean head does not run")
		case "faulted":
			return RunResult{lostUnit + "#TestValue": Fail}, nil
		}
		return RunResult{lostUnit + "#TestValue": Pass}, nil
	})
	if c.Status != caseError || !strings.Contains(c.Faults[0].Detail, "the clean head does not run") {
		t.Fatalf("case %s: %+v", c.Status, c.Faults[0])
	}
}

// caseOf is the status of a case whose faulted runs all end in runErr.
func caseOf(t *testing.T, runErr error) string {
	t.Helper()
	if runErr == nil {
		t.Error("the run was accepted")
		return ""
	}
	return scriptedCase(t, 0, nil, func(tree string, _ []planEntry) (RunResult, error) {
		if tree == "faulted" {
			return nil, runErr
		}
		return RunResult{lostUnit + "#TestValue": Pass}, nil
	}).Status
}

// One file that does not load must not hide what the others report: the case is
// a failed measurement. A tree in which nothing reports is dropped, as before.
func TestOneFileDoesNotLoad_FIH_V1_005_008(t *testing.T) {
	check := func(t *testing.T, name string, err error, want string) {
		t.Helper()
		if got := caseOf(t, err); got != want {
			t.Errorf("%s: case %s, want %s (run error: %v)", name, got, want, err)
		}
	}
	for _, runner := range []string{"vitest", "jest"} {
		t.Run(runner, func(t *testing.T) {
			s := newStubbed(t, runner, map[string]string{"src/a.test.ts": "", "src/z.test.ts": ""})
			broken := jestFile{"src/a.test.ts", "failed", nil}
			failing := jestFile{"src/z.test.ts", "failed", []jestTest{{[]string{"z"}, "failed"}}}
			passing := jestFile{"src/z.test.ts", "passed", []jestTest{{[]string{"z"}, "passed"}}}
			_, _, err := s.run(s.jestReport(broken, failing), "1", nil)
			check(t, "beside a failing test", err, caseError)
			_, _, err = s.run(s.jestReport(broken, passing), "1", nil)
			check(t, "beside a passing test", err, caseError)
			_, _, err = s.run(s.jestReport(passing), "1", nil)
			check(t, "error outside every test", err, caseError)
			_, _, err = s.run(s.jestReport(broken), "1", nil)
			check(t, "alone", err, caseDropped)
		})
	}
	t.Run("pytest", func(t *testing.T) {
		const broken = `<testcase classname="" name="tests.test_a" file="tests/test_a.py"><error message="collection failure"/></testcase>`
		const other = `<testcase classname="tests.test_z" name="test_z" file="tests/test_z.py" time="0"><failure message="assert">E</failure></testcase>`
		for body, want := range map[string]string{broken + other: caseError, broken: caseDropped} {
			adapter, _ := pytestHarness(t, `<testsuites><testsuite>`+body+`</testsuite></testsuites>`, "1")
			_, err := adapter.Run(context.Background(), t.TempDir(), nil)
			check(t, want, err, want)
		}
	})
	t.Run("minitest", func(t *testing.T) {
		source := func(class string) string { return strings.Replace(minitestSource, "%s", class, 1) }
		s := newStubbed(t, "minitest", map[string]string{"test/a_test.rb": strings.Replace(source("ATest"), "%s", "def test_x; end", 1), "test/z_test.rb": strings.Replace(source("ZTest"), "%s", "def test_x; end", 1)})
		s.minitestReport("test/z_test.rb", rubyTest{"ZTest#test_x", "FAILED"})
		_, _, err := s.run("", "1", nil)
		check(t, "beside a failing test", err, caseError)
	})
	t.Run("rspec", func(t *testing.T) {
		s := newStubbed(t, "rspec", map[string]string{"spec/a_spec.rb": ""})
		_, _, err := s.run(`{"summary":{"errors_outside_of_examples_count":1},"examples":[]}`, "1", nil)
		check(t, "load error", err, caseError)
	})
}

// A setting of the repository must not end the run at the first failure.
func TestNoEarlyStop_FIH_V1_005_008(t *testing.T) {
	for _, runner := range []string{"vitest", "jest"} {
		s := newStubbed(t, runner, map[string]string{"src/a.test.ts": ""})
		report := s.jestReport(jestFile{"src/a.test.ts", "passed", []jestTest{{[]string{"a"}, "passed"}}})
		for _, entries := range [][]planEntry{nil, {{Unit: runner + ":src/a.test.ts"}}} {
			_, argv, err := s.run(report, "0", entries)
			if err != nil || !slices.Contains(argv, "--bail=0") {
				t.Errorf("%s %v: argv %q, %v", runner, entries, argv, err)
			}
		}
	}
	adapter, dir := pytestHarness(t, `<testsuites><testsuite><testcase classname="tests.test_a" name="test_a" file="tests/test_a.py" time="0"/></testsuite></testsuites>`, "0")
	if _, err := adapter.Run(context.Background(), t.TempDir(), nil); err != nil {
		t.Fatal(err)
	}
	argv, _ := os.ReadFile(filepath.Join(dir, "argv"))
	for _, want := range []string{"--maxfail=0", "--continue-on-collection-errors"} {
		if !slices.Contains(strings.Fields(string(argv)), want) {
			t.Errorf("pytest argv %q has no %s", argv, want)
		}
	}
}

// A report that counts more tests than it lists is whole only when the files it
// skipped whole hold exactly the missing ones.
func TestUnexplainedLostTests_FIH_V1_008(t *testing.T) {
	for _, runner := range []string{"vitest", "jest"} {
		s := newStubbed(t, runner, map[string]string{"src/a.test.ts": "", "src/b.test.ts": ""})
		report := s.jestReport(jestFile{"src/a.test.ts", "passed", []jestTest{{[]string{"a"}, "passed"}, {[]string{"later"}, "skipped"}}}, jestFile{"src/b.test.ts", "skipped", nil})
		counts := func(total, pending string) string {
			return strings.Replace(report, `"numTotalTests":2`, `"numPendingTests":`+pending+`,"numTotalTests":`+total, 1)
		}
		s.refused("lost beside a skipped file", strings.Replace(report, `"numTotalTests":2`, `"numTotalTests":9`, 1), "0", nil, "counts 9")
		s.refused("more lost than skipped", counts("9", "3"), "0", nil, "counts 9")
		s.refused("fewer counted than listed", counts("1", "0"), "0", nil, "counts 1")
		got, _, err := s.run(counts("9", "8"), "0", nil)
		s.want(got, err, RunResult{runner + ":src/a.test.ts#a": Pass, runner + ":src/a.test.ts#later": Skip})
	}
}

// The planner's list is the whole Minitest suite, so a file named like a test
// that it leaves out could never show as a miss.
func TestMinitestUnlistedFile_FIH_V1_006_008(t *testing.T) {
	s := newStubbed(t, "minitest", map[string]string{
		"test/a_test.rb":      strings.Replace(strings.Replace(minitestSource, "%s", "ATest", 1), "%s", "def test_x; end", 1),
		"test/test_helper.rb": "require 'minitest/autorun'\n",
	})
	s.minitestReport("test/a_test.rb", rubyTest{"ATest#test_x", "PASSED"})
	s.refused("unlisted file", "", "0", nil, "test/test_helper.rb")
	s.scope = []string{"test", "!test/test_helper.rb"}
	got, _, err := s.run("", "0", nil)
	s.want(got, err, RunResult{"minitest:test/a_test.rb#ATest#test_x": Pass})
}

// versionScript prints the version file nearest to the directory it runs in,
// the way node resolves node_modules, after a warning that names another one.
func versionScript(t *testing.T, warning string) string {
	t.Helper()
	script := filepath.Join(t.TempDir(), "version")
	body := "#!/bin/sh\necho 'warning: " + warning + "' >&2\nwhile [ ! -f tool-version ]; do [ \"$PWD\" != / ] || exit 1; cd ..; done\ncat tool-version\n"
	if err := execfile.WriteFile(script, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	return script
}

func TestVersionsAskedWhereTheSuiteRuns_FIH_V1_009(t *testing.T) {
	f := newPinnedFixture(t)
	digest := "imageDigest=cat " + f.digest
	write := func(dir, version string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "tool-version"), []byte(version+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	pinned := f.manifest["toolchains"].([]any)[0].(map[string]any)["version"].(string)
	script := versionScript(t, pinned)
	refused := func(name, want string, m map[string]any, observe ...string) {
		t.Helper()
		var extra []string
		for _, o := range observe {
			extra = append(extra, "--observe", o)
		}
		code, out, res := f.run(t, m, extra...)
		if code != 1 || !strings.Contains(out, "refused: pin-mismatch") || !strings.Contains(out, want) || len(res.Cases) != 0 {
			t.Errorf("%s: %d %s", name, code, out)
		}
	}
	// The source checkout has the pinned version, the clones another one, and
	// the warning on stderr names the pinned one.
	write(f.repo.root, pinned)
	write(f.clones, "0.0.1")
	refused("another version beside the clones", "go is", f.manifest, digest, "go="+script)
	write(f.clones, pinned)
	code, out, res := f.run(t, f.manifest, "--observe", digest, "--observe", "go="+script)
	if code != 0 {
		t.Fatalf("the pinned version beside the clones: %d %s", code, out)
	}
	// The results say what answered for each pin and what ran the suite.
	body, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"command":["` + script + `"]`, `"command":["cat","` + f.digest + `"]`, `"runnerArgv":["go","test"`} {
		if !strings.Contains(string(body), want) {
			t.Errorf("results lack %s", want)
		}
	}

	other := map[string]any{}
	for k, v := range f.manifest {
		other[k] = v
	}
	other["toolchains"] = []any{map[string]any{"name": "yarn", "version": "4.1.0"}}
	refused("no pin for the runner", "pins no go", other, digest, "yarn=echo 4.1.0")
}

// The results of a Minitest run name the scope, which decides what the whole
// suite is.
func TestResultsNameMinitestScope_FIH_V1_009(t *testing.T) {
	f := newPinnedFixture(t)
	path := func(flag string) string { return f.args[slices.Index(f.args, flag)+1] }
	rewrite := func(flag string, doc map[string]any) {
		f.args[slices.Index(f.args, flag)+1] = writeJSON(t, doc)
	}
	load := func(file string) map[string]any {
		body, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		doc := map[string]any{}
		if err := json.Unmarshal(body, &doc); err != nil {
			t.Fatal(err)
		}
		return doc
	}
	pre := basePrereg(t)
	pre.Repository.SHA, pre.Runner = f.head, "minitest"
	prePath, preHash := writePrereg(t, pre)
	p, err := loadPreregistration(prePath, preHash)
	if err != nil {
		t.Fatal(err)
	}
	f.args[slices.Index(f.args, "--preregistration")+1], f.args[slices.Index(f.args, "--hash")+1] = prePath, preHash
	set, seal := load(path("--set")), load(path("--seal"))
	set["runner"], set["preregistrationSha256"] = "minitest", p.SHA256
	rewrite("--set", set)
	setBody, _ := os.ReadFile(path("--set"))
	seal["runner"], seal["preregistrationSha256"], seal["faultSetSha256"] = "minitest", p.SHA256, sha(setBody)
	rewrite("--seal", seal)
	out := filepath.Join(t.TempDir(), "results.json")
	var w bytes.Buffer
	code := run(context.Background(), append(slices.Clone(f.args), "--out", out, "--minitest", "/bin/false", "--minitest-scope", "!test/slow"), &w)
	body, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("exit %d: %s: %v", code, w.String(), err)
	}
	for key, want := range map[string]string{"minitestScope": "!test/slow", "runnerArgv": "/bin/false"} {
		if got, _ := load(out)[key].([]any); len(got) != 1 || got[0] != want {
			t.Errorf("%s is %v, want %q: %.300s", key, got, want, body)
		}
	}
}

// The verdict says why it dropped cases, by reason.
func TestDroppedByReason_FIH_V1_014(t *testing.T) {
	quiet := scriptedCase(t, 0, nil, func(string, []planEntry) (RunResult, error) {
		return RunResult{lostUnit + "#TestValue": Pass}, nil
	})
	broken := scriptedCase(t, 0, nil, func(tree string, _ []planEntry) (RunResult, error) {
		if tree == "faulted" {
			return nil, errors.New("does not build")
		}
		return RunResult{lostUnit + "#TestValue": Pass}, nil
	})
	stale := scriptedCase(t, 1, nil, func(tree string, _ []planEntry) (RunResult, error) {
		if tree == "pin" {
			return RunResult{lostUnit + "#TestValue": Pass}, nil
		}
		return RunResult{lostUnit + "#TestValue": Fail}, nil
	})
	old := caseResult{ID: "old", Kind: "mutants", Status: caseDropped, Faults: []faultResult{{ID: "f", Status: faultNoKill}}}
	v := buildVerdict(fixtureResults([]caseResult{quiet, broken, broken, stale, old}))
	var w bytes.Buffer
	printVerdict(&w, v)
	for _, want := range []string{"code: dropped 1: no-confirmed-kill\n", "code: dropped 2: tree-does-not-run\n", "code: dropped 1: fails-without-the-fault\n", "code: dropped 1: not-recorded\n"} {
		if !strings.Contains(w.String(), want) {
			t.Errorf("verdict lacks %q:\n%s", want, w.String())
		}
	}
	if v.Code.DroppedNoKill != 5 {
		t.Errorf("dropped %d", v.Code.DroppedNoKill)
	}
}

// The real runners, when FAULT_HARNESS_NODE_MODULES names a node_modules
// directory that holds them: a project that bails, and one file that does not
// load with the fault, both hide the failure of another file.
func TestRealNodeRunners_FIH_V1_005_008(t *testing.T) {
	modules := os.Getenv("FAULT_HARNESS_NODE_MODULES")
	if modules == "" {
		t.Skip("FAULT_HARNESS_NODE_MODULES names no node_modules directory")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node")
	}
	for runner, bin := range map[string]string{"vitest": "vitest/vitest.mjs", "jest": "jest/bin/jest.js"} {
		if _, err := os.Stat(filepath.Join(modules, bin)); err != nil {
			t.Logf("%s: not in %s", runner, modules)
			continue
		}
		t.Run(runner, func(t *testing.T) {
			root, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			write := func(name, body string) {
				t.Helper()
				if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Symlink(modules, filepath.Join(root, "node_modules")); err != nil {
				t.Fatal(err)
			}
			argv := []string{node, filepath.Join(modules, bin)}
			header, test := "const { v } = require('./shared.js');\n", "test('NAME', () => { expect(v).toBe(1) });\n"
			set := func(v string) { write("src/shared.js", "module.exports = { v: "+v+" };\n") }
			if runner == "vitest" {
				argv = append(argv, "run")
				header = "import { expect, test } from 'vitest';\nimport { v } from './shared.js';\n"
				set = func(v string) { write("src/shared.js", "export const v = "+v+";\n") }
				write("package.json", `{"type":"module"}`)
				write("vitest.config.mjs", "export default { test: { bail: 1, fileParallelism: false } };\n")
			} else {
				argv = append(argv, "--runInBand")
				write("package.json", `{"jest":{"bail":1}}`)
			}
			pad := "// " + strings.Repeat("x", 4000) + "\n" // the larger file runs first
			write("src/a.test.js", header+pad+strings.Replace(test, "NAME", "a", 1))
			write("src/z.test.js", header+strings.Replace(test, "NAME", "z", 1))
			adapter, err := adapterFor(runner, adapterOptions{Vitest: argv, Jest: argv, Timeout: 2 * time.Minute})
			if err != nil {
				t.Fatal(err)
			}
			run := func() (RunResult, error) { return adapter.Run(context.Background(), root, nil) }
			a, z := runner+":src/a.test.js#a", runner+":src/z.test.js#z"
			for v, want := range map[string]Outcome{"1": Pass, "2": Fail} {
				set(v)
				if got, err := run(); err != nil || len(got) != 2 || got[a] != want || got[z] != want {
					t.Errorf("v = %s: %v, %v; want both %v", v, got, err, want)
				}
			}
			write("src/a.test.js", header+"if (v !== 1) throw new Error('load');\n"+strings.Replace(test, "NAME", "a", 1))
			got, err := run()
			if err == nil {
				t.Fatalf("a file that does not load: %v", got)
			}
			if status := caseOf(t, err); status != caseError {
				t.Errorf("a file that does not load: case %s: %v", status, err)
			}
		})
	}
}

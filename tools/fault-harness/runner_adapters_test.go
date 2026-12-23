// SPDX-License-Identifier: Apache-2.0

//go:build unix

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Beamfall/corvint/internal/execfile"
	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/ruby"
	"github.com/Beamfall/corvint/internal/liveverify/affected/typescript"
)

// runnerStub stands in for the four runners: it logs its argv one argument a
// line, writes the hand-written report in $FHA_REPORT to the path the runner
// would and exits with $FHA_EXIT. A Minitest run gives the report path after
// the reporter script; its report is $FHA_REPORT.<test file name>.
const runnerStub = `#!/bin/sh
printf '%s\n' "$@" >> "$FHA_ARGV"
out= src=$FHA_REPORT prev=
for arg in "$@"; do
  case "$arg" in --outputFile=*) out=${arg#--outputFile=};; esac
  case "$prev" in --out) out=$arg;; */minitest_reporter.rb) out=$arg;; esac
  prev=$arg
done
case "$1" in */minitest_reporter.rb) src=$FHA_REPORT.$(basename "$prev");; esac
[ -f "$src" ] && cp "$src" "$out"
echo runner said this >&2
exit "${FHA_EXIT:-0}"
`

type stubbed struct {
	t            *testing.T
	runner, root string
	dir          string
	scope        []string
}

func newStubbed(t *testing.T, runner string, files map[string]string) *stubbed {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := &stubbed{t: t, runner: runner, root: root, dir: t.TempDir()}
	for name, body := range files {
		s.write(filepath.Join(root, name), body)
	}
	if err := execfile.WriteFile(filepath.Join(s.dir, "stub"), []byte(runnerStub), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FHA_ARGV", filepath.Join(s.dir, "argv"))
	t.Setenv("FHA_REPORT", filepath.Join(s.dir, "report"))
	return s
}

func (s *stubbed) write(name, body string) {
	s.t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(body), 0o644); err != nil {
		s.t.Fatal(err)
	}
}

func (s *stubbed) adapter() Adapter {
	s.t.Helper()
	stub := []string{filepath.Join(s.dir, "stub")}
	a, err := adapterFor(s.runner, adapterOptions{Vitest: stub, Jest: stub, RSpec: stub, Minitest: stub, MinitestScope: s.scope, Timeout: time.Minute})
	if err != nil {
		s.t.Fatal(err)
	}
	return a
}

// run runs the adapter over one report ("" writes none) and returns its argv.
func (s *stubbed) run(report, exit string, entries []planEntry) (RunResult, []string, error) {
	s.t.Helper()
	os.Remove(filepath.Join(s.dir, "report"))
	os.Remove(filepath.Join(s.dir, "argv"))
	if report != "" {
		s.write(filepath.Join(s.dir, "report"), report)
	}
	s.t.Setenv("FHA_EXIT", exit)
	result, err := s.adapter().Run(context.Background(), s.root, entries)
	argv, _ := os.ReadFile(filepath.Join(s.dir, "argv"))
	return result, strings.Split(strings.TrimSpace(string(argv)), "\n"), err
}

// refused asserts a run is an error naming want, with no outcome at all.
func (s *stubbed) refused(name, report, exit string, entries []planEntry, want string) {
	s.t.Helper()
	result, _, err := s.run(report, exit, entries)
	if err == nil || !strings.Contains(err.Error(), want) || result != nil && len(result) != 0 {
		s.t.Errorf("%s %s: result %v, error %v; want an error with %q", s.runner, name, result, err, want)
	}
}

func (s *stubbed) want(got RunResult, err error, want RunResult) {
	s.t.Helper()
	if err != nil || !reflect.DeepEqual(got, want) {
		s.t.Fatalf("%s: got %v, error %v; want %v", s.runner, got, err, want)
	}
}

type jestTest struct {
	titles []string
	status string
}

type jestFile struct {
	name, status string
	tests        []jestTest
}

// jestReport is a report in the shape Jest and Vitest write.
func (s *stubbed) jestReport(files ...jestFile) string {
	s.t.Helper()
	total, failed, success := 0, 0, true
	results := []any{}
	for _, f := range files {
		tests := []any{}
		for _, test := range f.tests {
			total++
			if test.status == "failed" {
				failed, success = failed+1, false
			}
			last := len(test.titles) - 1
			tests = append(tests, map[string]any{"ancestorTitles": test.titles[:last], "title": test.titles[last],
				"fullName": strings.Join(test.titles, " "), "status": test.status, "failureMessages": []string{}})
		}
		success = success && f.status != "failed"
		results = append(results, map[string]any{"name": filepath.Join(s.root, f.name), "status": f.status, "message": "", "assertionResults": tests})
	}
	body, err := json.Marshal(map[string]any{"success": success, "numTotalTests": total, "numFailedTests": failed, "testResults": results})
	if err != nil {
		s.t.Fatal(err)
	}
	return string(body)
}

const awkward = `adds "a b" [x] (1+1) $^.*?`

// FIH-V1-008: the Vitest and Jest adapters key outcomes by the plan's unit
// and the canonical title path, for a whole suite and for a selection.
func TestJestShapeAdapters_FIH_V1_008(t *testing.T) {
	for _, runner := range []string{"vitest", "jest"} {
		t.Run(runner, func(t *testing.T) {
			s := newStubbed(t, runner, map[string]string{"src/a b.test.ts": "", "src/b.test.ts": ""})
			a, b := runner+":src/a b.test.ts", runner+":src/b.test.ts"
			both := s.jestReport(
				jestFile{"src/a b.test.ts", "failed", []jestTest{{[]string{"group", awkward}, "passed"}, {[]string{"group", "x::y"}, "failed"}}},
				jestFile{"src/b.test.ts", "passed", []jestTest{{[]string{"b"}, "passed"}, {[]string{"later"}, "skipped"}}})
			whole, argv, err := s.run(both, "1", nil)
			if err != nil || len(whole) != 4 {
				t.Fatalf("whole suite: %v, %v", whole, err)
			}
			if len(argv) != 3 || argv[0] != "--bail=0" { // and the two report arguments
				t.Fatalf("whole-suite argv: %q", argv)
			}
			if whole[b+"#b"] != Pass || whole[b+"#later"] != Skip {
				t.Fatalf("whole suite: %v", whole)
			}
			// Each reported name selects exactly its own test again, although
			// the runner reports the whole file.
			for id, outcome := range whole {
				unit, name, _ := strings.Cut(id, "#")
				got, argv, err := s.run(both, "1", []planEntry{{Unit: unit, Run: []string{name}}})
				s.want(got, err, RunResult{id: outcome})
				if joined := strings.Join(argv, "\n"); runner == "vitest" && !strings.Contains(joined, strings.SplitN(unit, ":", 2)[1]) {
					t.Fatalf("argv does not select the file: %q", argv)
				}
			}
			got, _, err := s.run(both, "1", []planEntry{{Unit: b}})
			s.want(got, err, RunResult{b + "#b": Pass, b + "#later": Skip})

			one := s.jestReport(jestFile{"src/b.test.ts", "passed", []jestTest{{[]string{"b"}, "passed"}}})
			s.refused("no report", "", "0", nil, "no readable report")
			s.refused("crash", "", "1", nil, "no readable report")
			s.refused("crash status with a report", one, "137", nil, "exited 137")
			s.refused("truncated", one[:len(one)/2], "0", nil, "report")
			s.refused("lost tests", strings.Replace(one, `"numTotalTests":1`, `"numTotalTests":2`, 1), "0", nil, "counts 2")
			s.refused("no count", strings.Replace(one, `"numTotalTests":1`, `"other":1`, 1), "0", nil, "no test count")
			s.refused("zero files", s.jestReport(), "0", nil, "no test file")
			s.refused("zero tests", s.jestReport(jestFile{"src/b.test.ts", "passed", nil}), "0", nil, "")
			s.refused("load error", s.jestReport(jestFile{"src/b.test.ts", "failed", nil}), "1", nil, "outside its tests")
			s.refused("error outside tests", one, "1", nil, "no failing test")
			s.refused("hidden failure", both, "0", nil, "with a failing test")
			s.refused("selected file absent", one, "0", []planEntry{{Unit: b}, {Unit: a}}, "no result for "+runner)
			s.refused("selected test absent", one, "0", []planEntry{{Unit: b, Run: []string{"gone"}}}, "no result for "+runner)
			s.refused("empty selection", one, "0", []planEntry{}, "empty selection")
			for _, unit := range []string{"typescript:" + runner + ":src/b.test.ts", "playwright:a.spec.ts", "typescript:unknown:a.test.ts", "python:a", "src/b.test.ts", runner + ":src/b.test.ts::b", runner + ":a#b.test.ts", ""} {
				s.refused("unit "+unit, one, "0", []planEntry{{Unit: unit}}, "cannot run unit")
			}
			units, err := s.adapter().DependentUnits(context.Background(), s.root, nil)
			if err != nil || !reflect.DeepEqual(units, []string{a, b}) {
				t.Fatalf("dependent units %v, %v", units, err)
			}
		})
	}
}

// Jest's own name filter is used only when the contract proves it; then it is
// one anchored argument with every regular-expression character escaped.
func TestJestAdapterNamePattern_FIH_V1_008(t *testing.T) {
	s := newStubbed(t, "jest", map[string]string{
		"src/a.test.ts":                  "test('adds [x] (1+1)', () => {});\ntest('other', () => {});\n",
		"package.json":                   `{"jest":{}}`,
		"node_modules/jest/package.json": `{"name":"jest","version":"30.0.0"}`,
	})
	unit := "jest:src/a.test.ts"
	report := s.jestReport(jestFile{"src/a.test.ts", "passed", []jestTest{{[]string{"adds [x] (1+1)"}, "passed"}, {[]string{"other"}, "pending"}}})
	whole, _, err := s.run(strings.Replace(report, "pending", "passed", 1), "0", nil)
	if err != nil {
		t.Fatal(err)
	}
	var id string
	for test := range whole {
		if strings.Contains(test, "adds") {
			id = test
		}
	}
	got, argv, err := s.run(report, "0", []planEntry{{Unit: unit, Run: []string{strings.TrimPrefix(id, unit+"#")}}})
	s.want(got, err, RunResult{id: Pass})
	if i := len(argv) - 1; argv[i-1] != "-t" || !regexp.MustCompile(argv[i]).MatchString("adds [x] (1+1)") || regexp.MustCompile(argv[i]).MatchString("other") {
		t.Fatalf("argv: %q", argv)
	}
}

type rubyTest struct{ id, status string }

func (s *stubbed) rspecReport(tests ...rubyTest) string {
	s.t.Helper()
	examples, failed, pending := []any{}, 0, 0
	for _, test := range tests {
		switch test.status {
		case "failed":
			failed++
		case "pending":
			pending++
		}
		examples = append(examples, map[string]any{"id": test.id, "description": awkward, "full_description": awkward,
			"status": test.status, "file_path": strings.SplitN(test.id, "[", 2)[0], "line_number": 1, "run_time": 0.01})
	}
	body, err := json.Marshal(map[string]any{"version": "3.13.0", "examples": examples,
		"summary":      map[string]any{"duration": 0.1, "example_count": len(tests), "failure_count": failed, "pending_count": pending, "errors_outside_of_examples_count": 0},
		"summary_line": ""})
	if err != nil {
		s.t.Fatal(err)
	}
	return string(body)
}

// FIH-V1-008: the RSpec adapter keys outcomes by the plan's unit and the
// example's position, which selects one example whatever its description.
func TestRSpecAdapter_FIH_V1_008(t *testing.T) {
	s := newStubbed(t, "rspec", map[string]string{"spec/a b_spec.rb": "RSpec.describe('a') {}\n", "spec/c_spec.rb": "RSpec.describe('c') {}\n"})
	a, c := "rspec:spec/a b_spec.rb", "rspec:spec/c_spec.rb"
	all := s.rspecReport(rubyTest{"./spec/a b_spec.rb[1:1]", "passed"}, rubyTest{"./spec/a b_spec.rb[1:2:1]", "failed"}, rubyTest{"./spec/c_spec.rb[1:1]", "pending"})
	want := RunResult{a + "#[1:1]": Pass, a + "#[1:2:1]": Fail, c + "#[1:1]": Skip}
	got, argv, err := s.run(all, "1", nil)
	s.want(got, err, want)
	if argv[len(argv)-1] != "--no-fail-fast" {
		t.Fatalf("whole-suite argv: %q", argv)
	}
	got, argv, err = s.run(all, "1", []planEntry{{Unit: a, Run: []string{"[1:1]", "[1:2:1]"}}, {Unit: c}})
	s.want(got, err, want)
	if tail := argv[len(argv)-2:]; !reflect.DeepEqual(tail, []string{"./spec/a b_spec.rb[1:1,1:2:1]", "./spec/c_spec.rb"}) {
		t.Fatalf("selection argv: %q", tail)
	}
	got, _, err = s.run(all, "1", []planEntry{{Unit: a, Run: []string{"[1:1]"}}})
	s.want(got, err, RunResult{a + "#[1:1]": Pass})

	one := s.rspecReport(rubyTest{"./spec/c_spec.rb[1:1]", "passed"})
	s.refused("no report", "", "0", nil, "no readable report")
	s.refused("crash status with a report", one, "2", nil, "exited 2")
	s.refused("truncated", one[:len(one)/2], "0", nil, "rspec report")
	s.refused("zero examples", s.rspecReport(), "0", nil, "no test")
	s.refused("load error", strings.Replace(s.rspecReport(), `"errors_outside_of_examples_count":0`, `"errors_outside_of_examples_count":1`, 1), "1", nil, "rspec report")
	s.refused("lost examples", strings.Replace(one, `"example_count":1`, `"example_count":2`, 1), "0", nil, "rspec report")
	s.refused("exit without failure", one, "1", nil, "no failing test")
	s.refused("hidden failure", all, "0", nil, "with a failing test")
	s.refused("selected file absent", one, "0", []planEntry{{Unit: c}, {Unit: a}}, "no result for selected unit "+a)
	s.refused("selected example absent", one, "0", []planEntry{{Unit: c, Run: []string{"[1:1]", "[1:9]"}}}, "no result for selected test")
	s.refused("name", one, "0", []planEntry{{Unit: c, Run: []string{"[1:1] --dry-run"}}}, "not an RSpec example position")
	s.refused("outside the tree", s.rspecReport(rubyTest{"./../x_spec.rb[1:1]", "passed"}), "0", nil, "names no unit")
	s.refused("empty selection", one, "0", []planEntry{}, "empty selection")
	for _, unit := range []string{"ruby:rspec:spec/c_spec", "minitest:spec/c_spec.rb", "rspec:", "spec/c_spec.rb", "rspec:spec/c_spec.rb::a", "rspec:spec/a#b_spec.rb", ""} {
		s.refused("unit "+unit, one, "0", []planEntry{{Unit: unit}}, "cannot run unit")
	}
	units, err := s.adapter().DependentUnits(context.Background(), s.root, nil)
	if err != nil || !reflect.DeepEqual(units, []string{a, c}) {
		t.Fatalf("dependent units %v, %v", units, err)
	}
	s.write(filepath.Join(s.root, ".rspec"), "--dry-run\n")
	s.refused("dry run", one, "0", nil, "dry run")
}

func (s *stubbed) minitestReport(file string, tests ...rubyTest) {
	s.t.Helper()
	rows := []any{}
	for _, test := range tests {
		rows = append(rows, map[string]any{"ID": test.id, "Name": test.id, "File": file, "State": test.status, "Message": ""})
	}
	body, err := json.Marshal(map[string]any{"Profile": "corvint-minitest/0", "Complete": true, "Count": len(rows), "Tests": rows, "Problems": []any{}})
	if err != nil {
		s.t.Fatal(err)
	}
	s.write(filepath.Join(s.dir, "report."+filepath.Base(file)), string(body))
}

const minitestSource = "require 'minitest/autorun'\nclass %s < Minitest::Test\n%s\nend\n"

// FIH-V1-008: the Minitest adapter runs one process per file, so every
// outcome belongs to the plan's unit of that file.
func TestMinitestAdapter_FIH_V1_008(t *testing.T) {
	source := func(class string) string { return fmt.Sprintf(minitestSource, class, "def test_x; end") }
	s := newStubbed(t, "minitest", map[string]string{"test/a_test.rb": source("ATest"), "test/b_test.rb": source("BTest"), "test/fixtures/c_test.rb": source("CTest")})
	a, b, c := "minitest:test/a_test.rb", "minitest:test/b_test.rb", "minitest:test/fixtures/c_test.rb"
	s.minitestReport("test/a_test.rb", rubyTest{"ATest#test_x", "PASSED"}, rubyTest{"ATest#" + awkward, "SKIPPED"})
	s.minitestReport("test/b_test.rb", rubyTest{"BTest#test_x", "PASSED"})
	units, err := s.adapter().DependentUnits(context.Background(), s.root, nil)
	if err != nil || !reflect.DeepEqual(units, []string{a, b, c}) {
		t.Fatalf("dependent units %v, %v", units, err)
	}
	s.refused("a file with no report", "", "0", nil, "test/fixtures/c_test.rb")
	s.scope = []string{"test", "!test/fixtures"}
	got, argv, err := s.run("", "0", nil)
	s.want(got, err, RunResult{a + "#ATest#test_x": Pass, a + "#ATest#" + awkward: Skip, b + "#BTest#test_x": Pass})
	if joined := strings.Join(argv, "\n"); strings.Contains(joined, "--require") || strings.Contains(joined, "fixtures") {
		t.Fatalf("whole-suite argv: %q", argv)
	}
	got, argv, err = s.run("", "0", []planEntry{{Unit: a, Run: []string{"ATest#" + awkward}}, {Unit: c}})
	s.want(got, err, RunResult{a + "#ATest#" + awkward: Skip})
	if joined := strings.Join(argv, "\n"); !strings.Contains(joined, "--require") || strings.Contains(joined, awkward) {
		t.Fatalf("selection argv: %q", argv)
	}
	s.refused("named test out of scope", "", "0", []planEntry{{Unit: c, Run: []string{"CTest#test_x"}}}, "outside the suite's scope")
	s.refused("selected test absent", "", "0", []planEntry{{Unit: b, Run: []string{"BTest#gone"}}}, "reported no test")
	s.refused("one selected test absent", "", "0", []planEntry{{Unit: b, Run: []string{"BTest#test_x", "BTest#gone"}}}, "no result for selected test")
	s.refused("exit without failure", "", "1", []planEntry{{Unit: b}}, "no failing test")
	s.refused("crash status", "", "139", []planEntry{{Unit: b}}, "exited 139")
	s.refused("empty selection", "", "0", []planEntry{}, "empty selection")
	for _, unit := range []string{"ruby:minitest:test/a_test", "ruby:rails-test:test/a_test", "rspec:spec/a_spec.rb", "test/a_test.rb", "minitest:test/a_test.rb::ATest::test_x", ""} {
		s.refused("unit "+unit, "", "0", []planEntry{{Unit: unit}}, "cannot run unit")
	}
	s.minitestReport("test/b_test.rb", rubyTest{"BTest#test_x", "FAILED"})
	s.refused("hidden failure", "", "0", []planEntry{{Unit: b}}, "with a failing test")
	s.minitestReport("test/b_test.rb")
	s.refused("zero tests", "", "0", nil, "reported no test")
	s.write(filepath.Join(s.dir, "report.b_test.rb"), `{"Profile":"corvint-minitest/0","Comp`)
	s.refused("truncated", "", "0", nil, "minitest report")
}

// The selection file is Ruby, so a fake runner proves nothing about it: run
// it with the host's Ruby and Minitest when both are there.
func TestMinitestAdapterRealRuby_FIH_V1_008(t *testing.T) {
	if err := exec.Command("ruby", "-e", "require 'minitest'").Run(); err != nil {
		t.Skipf("NOT_RUN: no ruby with minitest: %v", err)
	}
	body := `  def test_a; assert true; end
  def test_ab; assert false; end
  def test_later; skip; end
  define_method(%q{test_` + awkward + ` 'q' /s/ #1}) { assert true }`
	s := newStubbed(t, "minitest", map[string]string{
		"test/a_test.rb":      fmt.Sprintf(minitestSource, "ATest", body),
		"test/broken_test.rb": "require 'minitest/autorun'\nclass BrokenTest < Minitest::Test\n  raise 'load error'\n  def test_x; end\nend\n",
	})
	adapter, err := adapterFor("minitest", adapterOptions{Minitest: []string{"ruby", "-Itest"}, MinitestScope: []string{"!test/broken_test.rb"}, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	unit := "minitest:test/a_test.rb"
	odd := "ATest#test_" + awkward + " 'q' /s/ #1"
	whole, err := adapter.Run(context.Background(), s.root, nil)
	s.want(whole, err, RunResult{unit + "#ATest#test_a": Pass, unit + "#ATest#test_ab": Fail, unit + "#ATest#test_later": Skip, unit + "#" + odd: Pass})
	// checkExit fails a selection that also ran the failing test_ab.
	for _, name := range []string{"ATest#test_a", odd} {
		got, err := adapter.Run(context.Background(), s.root, []planEntry{{Unit: unit, Run: []string{name}}})
		s.want(got, err, RunResult{unit + "#" + name: Pass})
	}
	if got, err := adapter.Run(context.Background(), s.root, []planEntry{{Unit: unit, Run: []string{"ATest#test_gone"}}}); err == nil {
		t.Fatalf("absent test: %v", got)
	}
	all, err := adapterFor("minitest", adapterOptions{Minitest: []string{"ruby", "-Itest"}, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := all.Run(context.Background(), s.root, nil); err == nil || len(got) != 0 {
		t.Fatalf("a file that does not load: %v, %v", got, err)
	}
}

func TestInScope_FIH_V1_008(t *testing.T) {
	for _, c := range []struct {
		scope []string
		file  string
		want  bool
	}{
		{nil, "test/a_test.rb", true},
		{[]string{"test"}, "test/a_test.rb", true},
		{[]string{"test/"}, "tests/a_test.rb", false},
		{[]string{"."}, "x/a_test.rb", true},
		{[]string{"!test/fixtures"}, "test/a_test.rb", true},
		{[]string{"test", "!test/fixtures"}, "test/fixtures/a_test.rb", false},
		{[]string{"test/a_test.rb"}, "test/b_test.rb", false},
	} {
		if got := inScope(c.scope, c.file); got != c.want {
			t.Errorf("inScope(%q, %q) = %v", c.scope, c.file, got)
		}
	}
}

// FIH-V1-006, FIH-V1-008: the units an adapter reports its whole suite and its
// dependent units by are the entries planEntries makes of the planner's own
// units, so a planned test is never compared under another name.
func TestAdapterUnitsMatchPlan_FIH_V1_006_008(t *testing.T) {
	for runner, tc := range map[string]struct {
		language affected.Language
		files    map[string]string
		report   func(*stubbed) string
	}{
		"vitest": {typescript.New(), map[string]string{"package.json": `{"devDependencies":{"vitest":"1.0.0"}}`, "src/a b%.test.ts": "import { test } from 'vitest'\n"},
			func(s *stubbed) string {
				return s.jestReport(jestFile{"src/a b%.test.ts", "passed", []jestTest{{[]string{"x"}, "passed"}}})
			}},
		"jest": {typescript.New(), map[string]string{"package.json": `{"devDependencies":{"jest":"1.0.0"}}`, "src/a b%.test.ts": "import { test } from '@jest/globals'\n"},
			func(s *stubbed) string {
				return s.jestReport(jestFile{"src/a b%.test.ts", "passed", []jestTest{{[]string{"x"}, "passed"}}})
			}},
		"rspec": {ruby.New(), map[string]string{"spec/a b%_spec.rb": "RSpec.describe('a') {}\n"},
			func(s *stubbed) string { return s.rspecReport(rubyTest{"./spec/a b%_spec.rb[1:1]", "passed"}) }},
		"minitest": {ruby.New(), map[string]string{"test/a b%_test.rb": fmt.Sprintf(minitestSource, "ATest", "def test_x; end")},
			func(s *stubbed) string {
				s.minitestReport("test/a b%_test.rb", rubyTest{"ATest#test_x", "PASSED"})
				return ""
			}},
	} {
		t.Run(runner, func(t *testing.T) {
			s := newStubbed(t, runner, tc.files)
			observed, err := tc.language.Units(context.Background(), s.root)
			if err != nil {
				t.Fatal(err)
			}
			var printed []any
			for _, unit := range observed.Units {
				if len(unit.Tests) > 0 {
					printed = append(printed, selection{UnitID: unit.ID, Witness: witness{Kind: "OWN"}})
				}
			}
			var files []string
			for name := range tc.files {
				files = append(files, name)
			}
			entries, other, err := planEntries(runner, receiptOf(t, printed...), files)
			if err != nil || len(entries) != 1 || len(other) != 0 {
				t.Fatalf("plan: %v, %v, %v", entries, other, err)
			}
			whole, _, err := s.run(tc.report(s), "0", nil)
			if err != nil || len(whole) != 1 {
				t.Fatalf("whole suite: %v, %v", whole, err)
			}
			for id := range whole {
				if testUnit(id) != entries[0].Unit {
					t.Errorf("the adapter reports %q, the plan names %q", id, entries[0].Unit)
				}
			}
			selected, _, err := s.run(tc.report(s), "0", entries)
			s.want(selected, err, whole)
			units, err := s.adapter().DependentUnits(context.Background(), s.root, nil)
			if err != nil || !reflect.DeepEqual(units, []string{entries[0].Unit}) {
				t.Errorf("dependent units %v, %v; the plan names %q", units, err, entries[0].Unit)
			}
		})
	}
}

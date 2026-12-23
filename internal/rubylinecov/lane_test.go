// SPDX-License-Identifier: Apache-2.0
package rubylinecov

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Beamfall/corvint/internal/linecov"
)

// laneProject commits test/case_test.rb holding source, plus extra
// path/content pairs.
func laneProject(t *testing.T, source string, extra ...string) string {
	t.Helper()
	root := t.TempDir()
	files := append([]string{"test/case_test.rb", source}, extra...)
	for i := 0; i+1 < len(files); i += 2 {
		full := filepath.Join(root, filepath.FromSlash(files[i]))
		if err := os.MkdirAll(filepath.Dir(full), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(files[i+1]), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git(t, root, "init", "-q")
	git(t, root, "add", ".")
	git(t, root, "commit", "-qm", "base")
	return root
}

// LPCV-V0-7605: isolation divergence and unobservable children preserve fallback.
func TestIsolationAndChildren(t *testing.T) {
	requireRuby(t, "minitest")
	cases := []struct{ name, body, want, lib string }{
		{"order", "def test_a; $state = true; assert true; end\ndef test_b; assert $state; end", "isolation-divergent", ""},
		// Both pass alone, but test_b reaches lib/helper.rb only after test_a sets the flag.
		{"reach", "require_relative '../lib/helper'\ndef test_a; $flag = true; assert true; end\ndef test_b; helper if $flag; assert true; end", "isolation-divergent: ordinary-order reach", "def helper\n  1\nend\n"},
		{"cleared", "def test_child; assert system({'RUBYOPT'=>nil}, 'ruby', '-e', 'exit 0'); end", "uninstrumented-child", ""},
		{"nonruby", "def test_child; assert system('true'); end", "uninstrumented-child", ""},
		{"abrupt-fork", "def test_child; pid = fork { exit! 0 }; Process.wait(pid); assert true; end", "uninstrumented-child", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var extra []string
			if c.lib != "" {
				extra = []string{"lib/helper.rb", c.lib}
			}
			root := laneProject(t, "require 'minitest/autorun'\nclass LaneTest < Minitest::Test\n i_suck_and_my_tests_are_order_dependent!\n"+c.body+"\nend\n", extra...)
			run, err := Collect(context.Background(), Options{Root: root, Work: t.TempDir(), Argv: []string{"ruby", "test/case_test.rb"}, Timeout: time.Minute})
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, o := range run.Outcomes {
				if strings.Contains(o.Reason, c.want) && !o.Recorded {
					found = true
				}
			}
			if !found {
				t.Fatalf("missing %s: %+v", c.want, run.Outcomes)
			}
			head := git(t, root, "rev-parse", "HEAD")
			oids, err := linecov.OIDs(context.Background(), root, head)
			if err != nil {
				t.Fatal(err)
			}
			ix, err := Index(".", head, run, oids)
			if err != nil {
				t.Fatal(err)
			}
			p, _ := Plan(ix, []string{"test/case_test.rb"}, linecov.Effect{}, linecov.Effect{})
			if p["test/case_test.rb"].Mode != linecov.Whole {
				t.Fatalf("unsafe plan %+v", p)
			}
		})
	}
}

// LPCV-V0-7605: a syntax edit within a never-called method is conservative.
func TestUncalledMethodFallback(t *testing.T) {
	ix := &linecov.Index{Format: linecov.Format, Module: ".", Commit: "c", Runner: "ruby 3.3.8 minitest 5.27.0 coverage=lines,methods,reads,launches", Files: []linecov.File{{Path: "lib/a.rb", OID: "oid", Blocks: []linecov.Block{{Start: 1, StartCol: 1, End: 5, EndCol: 4}}}}}
	ix, err := linecov.Merge(ix)
	if err != nil {
		t.Fatal(err)
	}
	e := Analyze(ix, []linecov.FileDiff{{Path: "lib/a.rb", OldOID: "oid", NewOID: "edit", Hunks: []linecov.Hunk{{Start: 3, End: 3}}}})
	if e.Fallback == "" {
		t.Fatal("uncalled method edit excluded all tests")
	}
}

func TestLiveRSpecIsolation(t *testing.T) {
	requireRuby(t, "rspec-core")
	root := t.TempDir()
	head := project(t, root, "rspec")
	run, ix := collect(t, root, head, Options{Argv: []string{"ruby", "-e", `require "rspec/core"; exit RSpec::Core::Runner.run(ARGV)`, "spec"}})
	if run.ExitCode() != 1 || len(run.Outcomes) != 5 || strings.Join(ix.Unordered, ",") != "spec/calc_spec.rb" {
		t.Fatalf("outcomes %+v unordered %v", run.Outcomes, ix.Unordered)
	}
	checkCalc(t, ix, sorted("./spec/calc_spec.rb[1:1]", "./spec/other_spec.rb[1:1]"), "./spec/calc_spec.rb[1:2]", "./spec/calc_spec.rb[1:3]")
}

// A dry run reports every example as passed without running it, so its
// coverage would say that no test reaches any line (LPCV-V0-954).
func TestLiveRSpecDryRunRefused(t *testing.T) {
	requireRuby(t, "rspec-core")
	root := t.TempDir()
	project(t, root, "rspec")
	t.Setenv("SPEC_OPTS", "--dry-run")
	run, err := Collect(context.Background(), Options{Root: root, Work: t.TempDir(), Timeout: 2 * time.Minute,
		Argv: []string{"ruby", "-e", `require "rspec/core"; exit RSpec::Core::Runner.run(ARGV)`, "spec"}})
	if err == nil {
		t.Fatalf("a dry run was collected: %+v", run.Outcomes)
	}
	if !strings.Contains(err.Error(), "dry run") {
		t.Fatalf("error = %v, want the dry run named", err)
	}
}

func TestDataDrivenTestUnit(t *testing.T) {
	requireRuby(t, "test-unit")
	root := laneProject(t, "require 'test/unit'\nclass LaneTest < Test::Unit::TestCase\n data('one'=>1, 'two'=>2)\n def test_value(value); assert(value > 0); end\nend\n")
	run, err := Collect(context.Background(), Options{Root: root, Work: t.TempDir(), Argv: []string{"ruby", "test/case_test.rb"}, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if len(run.Outcomes) != 2 || run.Outcomes[0].Name == run.Outcomes[1].Name {
		t.Fatalf("identities %+v", run.Outcomes)
	}
	head := git(t, root, "rev-parse", "HEAD")
	oids, err := linecov.OIDs(context.Background(), root, head)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = Index(".", head, run, oids); err != nil {
		t.Fatal(err)
	}
	for _, o := range run.Outcomes {
		if !o.Recorded {
			t.Fatalf("data test not isolated %+v", o)
		}
	}
}

func TestLoadedEvalAndNewTestFallback(t *testing.T) {
	requireRuby(t, "minitest")
	root := laneProject(t, "require 'minitest/autorun'\nrequire_relative '../lib'\nclass LaneTest < Minitest::Test\n def test_load; load File.expand_path('../lib.rb',__dir__); assert_equal 1, Lib.value; end\n def test_eval; eval('Lib.value'); assert true; end\nend\n")
	os.WriteFile(filepath.Join(root, "lib.rb"), []byte("class Lib\n def self.value\n  1\n end\nend\n"), 0600)
	git(t, root, "add", ".")
	git(t, root, "commit", "-qm", "lib")
	head := git(t, root, "rev-parse", "HEAD")
	run, ix := collect(t, root, head, Options{Argv: []string{"ruby", "test/case_test.rb"}})
	if run.ExitCode() != 0 {
		t.Fatalf("outcomes %+v", run.Outcomes)
	}
	effect := Analyze(ix, edit(ix, "lib.rb", 3, false))
	if effect.Fallback == "" {
		t.Fatal("load/eval code narrowed")
	}
	// An added head test in an existing file keeps the complete current file,
	// even though the index has no record of its new name.
	e := Analyze(ix, []linecov.FileDiff{{Path: "test/case_test.rb", OldOID: "base", NewOID: "head", Hunks: []linecov.Hunk{{Start: 4, End: 3}}}})
	p, _ := Plan(ix, []string{"test/case_test.rb"}, linecov.Effect{}, e)
	if p["test/case_test.rb"].Mode != linecov.Whole {
		t.Fatal("new head test omitted")
	}
}

// LPCV-V0-7609: a required file outside the root is compiled without
// coverage, so a test sees no counters of the framework it loaded, while the
// repository's own lines are still recorded.
func TestCollectorSkipsOutsideFiles(t *testing.T) {
	requireRuby(t, "minitest")
	root := laneProject(t, "require 'minitest/autorun'\nrequire_relative '../lib/helper'\nclass LaneTest < Minitest::Test\n def test_outside; assert_equal 1, helper; assert Coverage.peek_result.keys.none? { |k| k.include?('/minitest') }, Coverage.peek_result.keys.grep(/minitest/).first(3).inspect; end\nend\n", "lib/helper.rb", "def helper\n  1\nend\n")
	run, err := Collect(context.Background(), Options{Root: root, Work: t.TempDir(), Argv: []string{"ruby", "test/case_test.rb"}, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if len(run.Outcomes) != 1 || !run.Outcomes[0].Recorded {
		t.Fatalf("outcomes %+v", run.Outcomes)
	}
	head := git(t, root, "rev-parse", "HEAD")
	oids, err := linecov.OIDs(context.Background(), root, head)
	if err != nil {
		t.Fatal(err)
	}
	ix, err := Index(".", head, run, oids)
	if err != nil {
		t.Fatal(err)
	}
	if got := lineTests(ix, "lib/helper.rb", 2); got != "LaneTest#test_outside" {
		t.Fatalf("repository line recorded for %q", got)
	}
}

// LPCV-V0-7609: a fork whose child completes its dump is observed: the test
// keeps its record and gains the child's reach; an abrupt child stays
// uninstrumented (TestIsolationAndChildren).
func TestObservedFork(t *testing.T) {
	requireRuby(t, "minitest")
	root := laneProject(t, "require 'minitest/autorun'\nrequire_relative '../lib/helper'\nclass LaneTest < Minitest::Test\n def test_fork; pid = fork { helper }; Process.wait(pid); assert $?.success?; end\nend\n", "lib/helper.rb", "def helper\n  1\nend\n")
	run, err := Collect(context.Background(), Options{Root: root, Work: t.TempDir(), Argv: []string{"ruby", "test/case_test.rb"}, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if len(run.Outcomes) != 1 || !run.Outcomes[0].Recorded {
		t.Fatalf("outcomes %+v", run.Outcomes)
	}
	head := git(t, root, "rev-parse", "HEAD")
	oids, err := linecov.OIDs(context.Background(), root, head)
	if err != nil {
		t.Fatal(err)
	}
	ix, err := Index(".", head, run, oids)
	if err != nil {
		t.Fatal(err)
	}
	if got := lineTests(ix, "lib/helper.rb", 2); got != "LaneTest#test_fork" {
		t.Fatalf("the child's line is recorded for %q", got)
	}
}

// A timed-out suite's descendants inherit its stderr pipe: the timeout must
// end the run and the descendants, not wait for them (LPCV-V0-954).
func TestTimeoutStopsSuiteDescendants(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in suite is a shell command")
	}
	root := laneProject(t, "")
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	started := time.Now()
	_, err := collectOnce(context.Background(), Options{Root: root, Work: t.TempDir(), Timeout: time.Second,
		Argv: []string{"sh", "-c", `sleep 20 & echo $! > "$1"; wait`, "sh", pidFile}})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("error = %v, want the deadline", err)
	}
	if took := time.Since(started); took > 15*time.Second {
		t.Errorf("a 1s timeout took %s", took)
	}
	pid, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(5 * time.Second); exec.Command("kill", "-0", strings.TrimSpace(string(pid))).Run() == nil; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the suite's child outlived the timed-out run")
		}
	}
}

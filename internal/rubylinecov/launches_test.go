// SPDX-License-Identifier: Apache-2.0
package rubylinecov

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Beamfall/corvint/internal/linecov"
)

// whole is the answer for a test whose record is incomplete: its file runs
// whole whatever the diff selects.
const whole = "whole"

// tabHistory collects test/case_test.rb at a commit where lib/a.rb holds no
// tab, commits a tab in a method no test calls, and returns what the change
// selects: whole, a fallback, or the selected tests. breaks says that the
// suite fails at that commit, so leaving the file out would be a miss.
func tabHistory(t *testing.T, source string, argv []string, breaks bool, extra ...string) string {
	t.Helper()
	ctx := context.Background()
	root := laneProject(t, source, append([]string{"lib/a.rb", liveReadsLib}, extra...)...)
	run, err := Collect(ctx, Options{Root: root, Work: t.TempDir(), Argv: argv, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range run.Outcomes {
		if o.Status != "passed" {
			t.Fatalf("outcome %+v at the base", o)
		}
	}
	base := git(t, root, "rev-parse", "HEAD")
	oids, err := linecov.OIDs(ctx, root, base)
	if err != nil {
		t.Fatal(err)
	}
	ix, err := Index(".", base, run, oids)
	if err != nil {
		t.Fatal(err)
	}
	if got := lineTests(ix, "lib/a.rb", 7); got != "" {
		t.Fatalf("lib/a.rb:7 was hit by %q", got)
	}
	if err := os.WriteFile(filepath.Join(root, "lib", "a.rb"), []byte(strings.Replace(liveReadsLib, "x = 1", "x =\t1", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, root, "commit", "-qam", "tab")
	head := git(t, root, "rev-parse", "HEAD")
	if breaks {
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err == nil {
			t.Fatalf("the suite passes with the tab:\n%s", out)
		}
	}
	diffs, err := linecov.Diff(ctx, root, base, head)
	if err != nil {
		t.Fatal(err)
	}
	src := liveSources(ctx, root, base, head)
	src.Lex = lexerAgrees
	e := AnalyzeLines(ix, diffs, src)
	p, _ := Plan(ix, []string{"test/case_test.rb"}, linecov.Effect{}, e)
	if p["test/case_test.rb"].Mode == linecov.Whole && e.Fallback == "" {
		return whole
	}
	if excluded := p["test/case_test.rb"].Mode == linecov.Exclude; excluded != (selected(ix, e) == "") {
		t.Fatalf("plan %+v for %q", p, selected(ix, e))
	}
	return selected(ix, e)
}

// LPCV-V0-7643, LPCV-V0-952: a test that depends on a file through a parser, a
// pipe or a launched process never drops out when that file changes. The
// first six are histories where it once did.
func TestLiveMinitestTabHistories(t *testing.T) {
	requireRuby(t, "minitest")
	const read = "LaneTest#test_lib"
	const loaded = "fallback: load-time code reads lib/a.rb"
	const tab = `refute_includes %s, "\t"`
	refute := func(source string) string { return strings.Replace(tab, "%s", source, 1) }
	for _, c := range []struct {
		name, require, class, body, want string
		// same says the suite cannot tell the edited file from the old one.
		same bool
	}{
		{name: "prism at load", require: "prism", class: "SRC = Prism.parse_file('lib/a.rb').source.source", body: refute("SRC"), want: loaded},
		{name: "prism in a child", body: `assert system('ruby', '-e', 'require "prism"; exit !Prism.parse_file("lib/a.rb").source.source.include?("\t")')`, want: read},
		{name: "pipe named by a pathname", require: "pathname", body: refute("open(Pathname.new('|cat lib/a.rb'), &:read)"), want: whole},
		{name: "shell line that ends in ruby", body: `assert system("! grep -q '\t' lib/a.rb && ruby -e 1")`, want: whole},
		{name: "redirected input", body: `assert system('ruby', '-e', 'exit !$stdin.read.include?("\t")', in: 'lib/a.rb')`, want: whole},
		{name: "pty", require: "pty", body: `n = nil; PTY.spawn("grep -c '\t' lib/a.rb") { |out, _, _| n = out.gets }; assert_equal 0, n.to_i`, want: whole},

		// Requiring Prism evaluates code, so the test counts as load-time code too.
		{name: "prism in the test", body: "require 'prism'; " + refute("Prism.parse_file('lib/a.rb').source.source"), want: loaded},
		{name: "shell pipe into ruby", body: `assert system("cat lib/a.rb | ruby -e 'exit !$stdin.read.include?(%q(\t))'")`, want: whole},
		{name: "shell input", body: `assert system("ruby -e 'exit !$stdin.read.include?(%q(\t))' < lib/a.rb")`, want: whole},
		{name: "shell that becomes ruby", body: `assert system("grep -q '\t' lib/a.rb && exit 1; exec ruby -e 1")`, want: whole},
		{name: "script that runs ruby", body: `assert system('sh', '-c', "! grep -q '\t' lib/a.rb && ruby -e 1")`, want: whole},
		{name: "redirected in a hash", body: `assert system(*['ruby', '-e', 'exit !$stdin.read.include?("\t")', {in: 'lib/a.rb'}])`, want: whole},
		{name: "ruby that reads its arguments", body: `assert system('ruby', '-ne', 'exit 1 if $_.include?("\t")', 'lib/a.rb')`, want: read},
		{name: "spawned program", body: `Process.wait(spawn('grep', '-q', "\t", 'lib/a.rb')); refute $?.success?`, want: whole},
		{name: "process spawn", body: `Process.wait(Process.spawn('grep', '-q', "\t", 'lib/a.rb')); refute $?.success?`, want: whole},
		{name: "spawned ruby", body: `Process.wait(spawn('ruby', '-e', 'exit !File.read("lib/a.rb").include?("\t")')); assert $?.success?`, want: read},
		{name: "exec in a fork", body: `Process.wait(fork { exec('grep', '-q', "\t", 'lib/a.rb') }); refute $?.success?`, want: whole},
		{name: "read in a fork", body: `Process.wait(fork { exit File.read('lib/a.rb').include?("\t") }); refute $?.success?`, want: read},
		{name: "fork through an override", body: `Process.singleton_class.prepend(Module.new { def _fork; super; end }); Process.wait(fork { exit File.read('lib/a.rb').include?("\t") }); refute $?.success?`, want: read},
		{name: "fork past the hooks", body: `Process.wait(fork {}); (pid = Process._fork).zero? ? exit!(File.read('lib/a.rb').include?("\t")) : Process.wait(pid); refute $?.success?`, want: whole},
		{name: "backtick", body: refute("`cat lib/a.rb`"), want: whole},
		{name: "popen", body: refute("IO.popen(['ruby', '-e', 'print File.read(%q(lib/a.rb))'], &:read)"), want: whole},
		{name: "open3", require: "open3", body: refute("Open3.capture2('ruby', '-e', 'print $stdin.read', stdin_data: `cat lib/a.rb`).first"), want: whole},
		{name: "open3 ruby", require: "open3", body: refute("Open3.capture2e('ruby', '-e', 'print File.read(%q(lib/a.rb))').first"), want: whole},
		{name: "launch past the hooks", require: "delegate", body: `refute SimpleDelegator.new(1).send(:system, 'grep', '-q', "\t", 'lib/a.rb')`, want: whole},
		{name: "ARGF of its own", body: refute("ARGF.class.new('lib/a.rb').read"), want: read},
		{name: "gets from ARGV", body: "ARGV.replace(['lib/a.rb']); " + refute("readlines.join"), want: read},
		{name: "hard link", require: "tmpdir", body: "Dir.mktmpdir('rc5-linecov-', '.') { |d| File.link('lib/a.rb', \"#{d}/b\"); " + refute("File.read(\"#{d}/b\")") + " }", want: read},
		{name: "directory by descriptor", body: "d = Dir.new('lib'); assert_equal 1, Dir.for_fd(d.fileno).children.size", want: whole, same: true},
		{name: "tree of a method", body: "assert RubyVM::AbstractSyntaxTree.of(A.method(:used))", want: read, same: true},
		{name: "compiled by prism", body: "assert RubyVM::InstructionSequence.compile_file_prism('lib/a.rb')", want: read, same: true},
		{name: "read kept from another test", class: "def test_a; assert src; end; def src; $src ||= File.read('lib/a.rb'); end", body: refute("src"), want: "LaneTest#test_a " + read},
		{name: "ractor", body: refute("Ractor.new { File.read('lib/a.rb') }.take"), want: whole},
	} {
		t.Run(c.name, func(t *testing.T) {
			source := "require 'minitest/autorun'\n"
			if c.require != "" {
				source += "require '" + c.require + "'\n"
			}
			source += "require_relative '../lib/a'\nclass LaneTest < Minitest::Test\n  " + c.class +
				"\n  def test_used; assert_equal 1, A.used; end\n  def test_lib; " + c.body + "; end\nend\n"
			if got := tabHistory(t, source, []string{"ruby", "test/case_test.rb"}, !c.same); got != c.want {
				t.Errorf("the tab selects %q, want %q", got, c.want)
			}
		})
	}
}

// LPCV-V0-7643: what a wrapper reads before it replaces itself with the suite
// is load-time code, and a wrapper that runs another program first is not
// collected at all.
func TestLiveSuiteWrapper(t *testing.T) {
	requireRuby(t, "minitest")
	const source = "require 'minitest/autorun'\nrequire_relative '../lib/a'\nclass LaneTest < Minitest::Test\n  def test_used; assert_equal '1false', A.used.to_s + ENV['TAB']; end\nend\n"
	const wrapper = `ENV['TAB'] = File.read('lib/a.rb').include?("\t").to_s; exec('ruby', 'test/case_test.rb', close_others: false)`
	if got := tabHistory(t, source, []string{"ruby", "-e", wrapper}, true); got != "fallback: load-time code reads lib/a.rb" {
		t.Errorf("the tab selects %q", got)
	}
	root := laneProject(t, source, "lib/a.rb", liveReadsLib)
	run, err := Collect(context.Background(), Options{Root: root, Work: t.TempDir(), Timeout: time.Minute,
		Argv: []string{"ruby", "-e", `exec('sh', '-c', 'TAB=false; export TAB; exec ruby test/case_test.rb')`}})
	if err == nil || !strings.Contains(err.Error(), "uninstrumented-child") {
		t.Errorf("a shell wrapper was collected: %+v, %v", run, err)
	}
}

// LPCV-V0-7643: the hooks change nothing a test can see: arity, visibility,
// the random sequence, and calls made in a Ractor.
func TestLiveHooksKeepBehaviour(t *testing.T) {
	requireRuby(t, "minitest")
	root := laneProject(t, `require 'minitest/autorun'
require 'prism'
class LaneTest < Minitest::Test
  def arity(object, name)
    own = object.method(name)
    # An observer is an anonymous module in front of Ruby's own method.
    own = own.super_method until own.owner.name || own.owner.singleton_class?
    [own.arity, object.method(name).arity]
  end
  def test_arity
    [[Dir, :glob], [Dir, :open], [Dir, :children], [Dir, :empty?], [File, :read], [File, :link], [Prism, :parse_file]].each do |object, name|
      assert_equal(*arity(object, name), name)
    end
  end
  def test_private
    %i[open system spawn exec fork popen].each { |name| refute_respond_to Object.new, name }
    refute_respond_to File, :system
    refute_respond_to Process, :popen
  end
  def test_random
    srand 42
    want = rand
    srand 42
    Process.wait(fork {})
    assert_equal want, rand
  end
  def test_ractor
    got = Ractor.new do
      [File.read('data/x'), File.open('data/x', &:read), Dir.glob('data/*'), Dir.children('data'),
       open('data/x', &:read), system('true'), IO.popen('true', &:read)]
    end.take
    assert_equal ["x\n", "x\n", %w[data/x], %w[x], "x\n", true, ''], got
  end
end
`, "data/x", "x\n")
	run, err := Collect(context.Background(), Options{Root: root, Work: t.TempDir(), Argv: []string{"ruby", "test/case_test.rb"}, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range run.Outcomes {
		if o.Status != "passed" || o.Recorded == strings.HasSuffix(o.Name, "test_ractor") {
			t.Errorf("outcome %+v", o)
		}
	}
	if t.Failed() {
		cmd := exec.Command("ruby", "test/case_test.rb")
		cmd.Dir = root
		out, _ := cmd.CombinedOutput()
		t.Logf("without the collector:\n%s", out)
	}
}

// LPCV-V0-7643: a Ractor still running when the next test begins may read for
// that test too.
func TestLiveRactorOutlivesItsTest(t *testing.T) {
	requireRuby(t, "minitest")
	root := laneProject(t, `require 'minitest/autorun'
class LaneTest < Minitest::Test
  i_suck_and_my_tests_are_order_dependent!
  def test_a; $r = Ractor.new { Ractor.receive; File.read('data/x') }; end
  def test_b; assert_equal("x\n", $r.send(1).take) if $r; end
  def test_c; end
end
`, "data/x", "x\n")
	run, err := Collect(context.Background(), Options{Root: root, Work: t.TempDir(), Argv: []string{"ruby", "test/case_test.rb"}, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range run.Outcomes {
		if o.Status != "passed" || o.Recorded != strings.HasSuffix(o.Name, "test_c") {
			t.Errorf("outcome %+v", o)
		}
	}
}

// LPCV-V0-7643: what a forked process does, tests of its own included, counts
// for the test that forked it, never for the parent's test of the same number.
func TestReadForkedTests(t *testing.T) {
	dir := t.TempDir()
	writeDump(t, dir, "suite.jsonl", dumpStart,
		`{"kind":"launch","test":"1","launch":"fork-7-1"}`,
		`{"kind":"test","seq":1,"package":"spec/a_spec.rb","name":"forks","status":"passed","lines":{},"methods":{}}`,
		`{"kind":"test","seq":2,"package":"spec/b_spec.rb","name":"next","status":"passed","lines":{},"methods":{}}`,
		`{"kind":"framework","name":"rspec","version":"3.13.6"}`, dumpFiles, dumpDone)
	child := []string{`{"kind":"start","ruby":"3.4.1","test":"1","launch":"fork-7-1"}`,
		`{"kind":"test","seq":2,"package":"spec/c_spec.rb","name":"inner","status":"passed","lines":{},"methods":{},"reads":["lib/a.rb"]}`,
		`{"kind":"child","test":"load","lines":{},"methods":{}}`, dumpFiles, dumpDone}
	writeDump(t, dir, "child-1.jsonl", child...)
	run, err := read(dir)
	if err != nil {
		t.Fatal(err)
	}
	ix, err := Index("m", "c0", run, map[string]string{"lib/a.rb": "oid-a"})
	if err != nil {
		t.Fatal(err)
	}
	if got := lineTests(ix, "lib/a.rb/", 1); got != "forks" {
		t.Errorf("lib/a.rb is read by %q", got)
	}
	writeDump(t, dir, "child-1.jsonl", append([]string{child[0], `{"kind":"unobserved-child","test":"2"}`}, child[1:]...)...)
	if run, err = read(dir); err != nil {
		t.Fatal(err)
	}
	if run.Outcomes[0].Recorded || !run.Outcomes[1].Recorded {
		t.Errorf("outcomes %+v", run.Outcomes)
	}
}

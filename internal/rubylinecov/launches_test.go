// SPDX-License-Identifier: Apache-2.0
package rubylinecov

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
	return history(t, source, argv, breaks, libEdit{path: "lib/a.rb", from: "x = 1", to: "x =\t1", unhit: true}, extra...)
}

// libEdit replaces from by to in path, a file that holds text, or liveReadsLib
// when there is none. unhit says that the index must show no test on the
// edited line of liveReadsLib.
type libEdit struct {
	path, from, to string
	unhit          bool
	text           string
}

func history(t *testing.T, source string, argv []string, breaks bool, change libEdit, extra ...string) string {
	t.Helper()
	ctx := context.Background()
	if change.text == "" {
		change.text = liveReadsLib
	}
	root := laneProject(t, source, append([]string{"lib/a.rb", liveReadsLib, change.path, change.text}, extra...)...)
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
	if got := lineTests(ix, change.path, 7); change.unhit && got != "" {
		t.Fatalf("%s:7 was hit by %q", change.path, got)
	}
	if err := os.WriteFile(filepath.Join(root, change.path), []byte(strings.Replace(change.text, change.from, change.to, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, root, "commit", "-qam", "edit")
	head := git(t, root, "rev-parse", "HEAD")
	if breaks {
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err == nil {
			t.Fatalf("the suite passes with the edit:\n%s", out)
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
		{name: "ruby that reads its arguments", body: `assert system('ruby', '-ne', 'exit 1 if $_.include?("\t")', 'lib/a.rb')`, want: whole},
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
		{name: "ARGF of its own", body: refute("ARGF.class.new('lib/a.rb').read"), want: whole},
		{name: "gets from ARGV", body: "ARGV.replace(['lib/a.rb']); " + refute("readlines.join"), want: whole},
		{name: "ARGF after its file name", body: "ARGV.replace(['lib/a.rb']); $FILENAME; " + refute("ARGF.read"), want: whole},
		{name: "readlines after the file name", body: "ARGV.replace(['lib/a.rb']); $FILENAME; " + refute("readlines.join"), want: whole},
		{name: "ruby that names its argument first", body: `assert system('ruby', '-ne', 'BEGIN { $FILENAME }; exit 1 if $_.include?("\t")', 'lib/a.rb')`, want: whole},
		{name: "child that names its argument first", body: `assert system('ruby', '-e', '$FILENAME; exit !ARGF.read.include?("\t")', 'lib/a.rb')`, want: whole},
		{name: "ARGV that grows as ARGF reads", body: "s = +''; more = ['lib/a.rb']; ARGV.replace(['test/case_test.rb']); ARGF.each_line { |l| s << l; ARGV.concat(more.shift(1)) }; " + refute("s"), want: whole},
		{name: "directory renamed", body: "File.rename('lib', 'lob'); s = File.read('lob/a.rb'); File.rename('lob', 'lib'); " + refute("s"), want: whole},
		{name: "ARGF in a trace", body: "ARGV.replace(['lib/a.rb']); s = nil; TracePoint.new(:call) { s ||= ARGF.read }.enable { A.used }; " + refute("s"), want: whole},
		{name: "ARGF in a trace function", body: "ARGV.replace(['lib/a.rb']); s = nil; set_trace_func(proc { s ||= ARGF.read }); A.used; set_trace_func(nil); " + refute("s"), want: whole},
		{name: "name that is not UTF-8", body: `assert_equal "x\n", File.read("odd/\xE9")`, want: whole, same: true},
		{name: "loaded name that is not UTF-8", body: `load "./odd/\xE9.rb"; assert_equal 1, X`, want: whole, same: true},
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
			var odd []string
			if strings.Contains(c.body, `\xE9`) {
				if runtime.GOOS == "darwin" {
					t.Skip("macOS refuses the name")
				}
				odd = []string{"odd/\xe9", "x\n", "odd/\xe9.rb", "X = 1\n"}
			}
			if got := tabHistory(t, source, []string{"ruby", "test/case_test.rb"}, !c.same, odd...); got != c.want {
				t.Errorf("the tab selects %q, want %q", got, c.want)
			}
		})
	}
}

// LPCV-V0-7643, LPCV-V0-952: a launched Ruby that loads a file before the
// collector leaves its test unrecorded, however the option is spelled. The
// control loads the same file from its code, and is recorded and selected.
func TestLiveChildThatLoadsFirst(t *testing.T) {
	requireRuby(t, "minitest")
	const read = "LaneTest#test_lib"
	value := libEdit{path: "lib/a.rb", from: "x = 1", to: "x = 2"}
	tab := libEdit{path: "lib/a.rb", from: "x = 1", to: "x =\t1"}
	for _, c := range []struct {
		name, launch, want string
		change             libEdit
	}{
		{"control", `system('ruby', '-e', 'require "./lib/a"; exit A.unused == 1')`, read, value},
		{"control with a directory", `system('ruby', '-w', '-I', 'lib', '-Itest', '-e', 'require "a"; exit A.unused == 1', 'x')`, read, value},
		{"control with a script", `system('ruby', '--', 'test/script.rb', '-ra')`, read, value},
		{"joined", `system('ruby', '-r./lib/a.rb', '-e', 'exit A.unused == 1')`, whole, value},
		{"after a directory", `system('ruby', '-Ilib', '-ra', '-e', 'exit A.unused == 1')`, whole, value},
		{"separate", `system(RbConfig.ruby, '-I', 'lib', '-r', 'a', '-e', 'exit A.unused == 1')`, whole, value},
		{"bundled", `system('ruby', '-Ilib', '-wra', '-e', 'exit A.unused == 1')`, whole, value},
		{"after a warning level", `system('ruby', '-W0', '-r./lib/a.rb', '-e', 'exit A.unused == 1')`, whole, value},
		{"after a change of directory", `system('ruby', '-C', 'lib', '-r./a.rb', '-e', 'exit A.unused == 1')`, whole, value},
		{"spawned", `Process.wait2(spawn('ruby', '-r./lib/a.rb', '-e', 'exit A.unused == 1')).last.success?`, whole, value},
		{"library path", `system({'RUBYLIB' => 'lib'}, 'ruby', '-ra', '-e', 'exit A.unused == 1')`, whole, value},
		{"own library", `system('ruby', '-rset', '-e', 'require "./lib/a"; exit A.unused == 1')`, whole, value},
		{"read by a helper", `system('ruby', '-Itest', '-rhelper', '-e', 'exit OK')`, whole, tab},
		{"options of the child", `system({'RUBYOPT' => "-r./test/helper.rb #{ENV['RUBYOPT']}"}, 'ruby', '-e', 'exit OK')`, whole, tab},
		{"options of the test", `(ENV['RUBYOPT'] = "-r./test/helper.rb #{old = ENV['RUBYOPT']}"; ok = system('ruby', '-e', 'exit OK'); ENV['RUBYOPT'] = old; ok)`, whole, tab},
		{"library that hides Ruby's", `system('ruby', '-Itest/shadow', '-e', 'exit OK')`, whole, tab},
	} {
		t.Run(c.name, func(t *testing.T) {
			source := "require 'minitest/autorun'\nrequire_relative '../lib/a'\nclass LaneTest < Minitest::Test\n" +
				"  def test_used; assert_equal 1, A.used; end\n  def test_lib; assert(" + c.launch + "); end\nend\n"
			const helper = "OK = !File.read('lib/a.rb').include?(\"\\t\")\n"
			got := history(t, source, []string{"ruby", "test/case_test.rb"}, true, c.change, "test/helper.rb", helper,
				"test/script.rb", "require './lib/a'; exit A.unused == 1\n",
				"test/shadow/monitor.rb", helper+"load File.join(RbConfig::CONFIG['rubylibdir'], 'monitor.rb')\n")
			if got != c.want {
				t.Errorf("the edit selects %q, want %q", got, c.want)
			}
		})
	}
}

// LPCV-V0-7643: a suite command that loads a file before the collector, or
// that something replaces with one, is not collected. Under bundle exec
// Bundler's setup loads after the collector, so the Gemfile is load-time code.
func TestLiveSuiteThatLoadsFirst(t *testing.T) {
	requireRuby(t, "minitest")
	const source = "require 'minitest/autorun'\nrequire_relative '../lib/a'\nclass LaneTest < Minitest::Test\n  def test_used; assert_equal 1, A.used; assert $ok; end\nend\n"
	const helper = "$ok = !File.read('lib/a.rb').include?(\"\\t\")\n"
	for name, argv := range map[string][]string{
		"command":       {"ruby", "-r./test/helper.rb", "test/case_test.rb"},
		"ruby wrapper":  {"ruby", "-e", `exec('ruby', '-r./test/helper.rb', 'test/case_test.rb')`},
		"options":       {"ruby", "-e", `exec({'RUBYOPT' => "-r./test/helper.rb #{ENV['RUBYOPT']}"}, 'ruby', 'test/case_test.rb')`},
		"shell wrapper": {"sh", "-c", `exec ruby -r./test/helper.rb test/case_test.rb`},
		"shell options": {"sh", "-c", `RUBYOPT="-r./test/helper.rb $RUBYOPT" exec ruby test/case_test.rb`},
		"bundler":       {"ruby", "-rbundler/setup", "-r./test/helper.rb", "test/case_test.rb"},
	} {
		t.Run(name, func(t *testing.T) {
			root := laneProject(t, source, "lib/a.rb", liveReadsLib, "test/helper.rb", helper, "Gemfile", "gem 'minitest'\n")
			run, err := Collect(context.Background(), Options{Root: root, Work: t.TempDir(), Argv: argv, Timeout: time.Minute})
			if err == nil || !strings.Contains(err.Error(), "coverage outside every test is incomplete") {
				t.Errorf("collected: %+v, %v", run, err)
			}
		})
	}
	t.Run("bundle exec", func(t *testing.T) {
		if out, err := exec.Command("bundle", "--version").CombinedOutput(); err != nil {
			t.Skipf("no Bundler: %s", out)
		}
		got := tabHistory(t, source, []string{"bundle", "exec", "ruby", "-Itest", "test/case_test.rb"}, true, "Gemfile", "source 'https://rubygems.org'\ngem 'minitest'\n"+helper)
		if got != "fallback: load-time code reads lib/a.rb" {
			t.Errorf("the tab selects %q", got)
		}
	})
}

// LPCV-V0-7643, LPCV-V0-952: a name is recorded by its bytes, whatever the
// locale or the string calls them, so a file whose name is not ASCII still
// selects its readers.
func TestLiveNamesOutsideASCII(t *testing.T) {
	requireRuby(t, "minitest")
	for _, c := range []struct{ name, locale, body string }{
		{"C locale", "C", `Dir.children('lib').each { |f| refute_includes File.binread("lib/#{f}"), "\t" }`},
		{"binary name", "C.UTF-8", `refute_includes File.binread("lib/é.rb".b), "\t"`},
	} {
		t.Run(c.name, func(t *testing.T) {
			source := "require 'minitest/autorun'\nrequire_relative '../lib/é'\nclass LaneTest < Minitest::Test\n" +
				"  def test_used; assert_equal 1, A.used; end\n  def test_lib; " + c.body + "; end\nend\n"
			got := history(t, source, []string{"env", "LC_ALL=" + c.locale, "ruby", "test/case_test.rb"}, true,
				libEdit{path: "lib/é.rb", from: "x = 1", to: "x =\t1", unhit: true})
			if got != "LaneTest#test_lib" {
				t.Errorf("the tab selects %q", got)
			}
		})
	}
}

// LPCV-V0-7643: Minitest's stub aliases a method and restores the alias. A
// hooked method behaves as Ruby's own during the stub and after it. Prism's
// are hooked before they exist: a test that uses one after its stub fails, and
// is kept.
func TestLiveStubbedHooks(t *testing.T) {
	requireRuby(t, "minitest")
	root := laneProject(t, `require 'minitest/autorun'
require 'minitest/mock'
require 'prism'
class LaneTest < Minitest::Test
  def answer(object, name, args)
    got = object.public_send(name, *args)
    got.is_a?(IO) ? got.read : got.class
  rescue SystemCallError => e
    e.class
  end
  {
    rename: [File, 'nope', 'n2'], link: [File, 'nope', 'n2'], glob: [Dir, 'data/*'], children: [Dir, 'data'],
    for_fd: [Dir, 99], open: [Dir, 'nope'], popen: [IO, 'echo x'], readlines: [IO, 'data/x'], read: [IO, 'nope'],
    spawn: [Process, 'nope-7643'], system: [Kernel, 'true'], of: [RubyVM::AbstractSyntaxTree, proc {}],
    parse_file: [Prism, 'nope']
  }.each do |name, (object, *args)|
    define_method("test_#{name}") do
      before = answer(object, name, args)
      object.stub(name, 7643) { assert_equal 7643, object.public_send(name, *args) }
      assert_equal before, answer(object, name, args)
    end
  end
end
`, "data/x", "x\n")
	run, err := Collect(context.Background(), Options{Root: root, Work: t.TempDir(), Argv: []string{"ruby", "test/case_test.rb"}, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if len(run.Outcomes) != 13 {
		t.Errorf("outcomes %+v", run.Outcomes)
	}
	for _, o := range run.Outcomes {
		if prism := strings.HasSuffix(o.Name, "test_parse_file"); prism == (o.Status == "passed") || prism && o.Recorded {
			t.Errorf("outcome %+v", o)
		}
	}
}

// LPCV-V0-7643: a suite's own version of a launch method or of open, on Kernel
// or in front of it, is still the one called. The test that calls it never
// drops out when that version changes.
func TestLiveOverridesOfHooks(t *testing.T) {
	requireRuby(t, "minitest")
	const (
		opens  = `assert_equal "x\n", open('data/x', &:read)`
		runs   = `assert system('ruby', '-e', 'exit true')`
		forks  = `Process.wait(fork { exit $code }); assert $?.success?`
		open   = "  def open(name, *rest, &block)\n    super(name, *rest, &block)\n  end\n"
		system = "  def system(*args)\n    super(*args)\n  end\n"
		fork   = "  def fork(&block)\n    $code = true\n    super(&block)\n  end\n"
		read   = "LaneTest#test_lib"
	)
	for _, c := range []struct{ name, text, from, to, body, want string }{
		// The call trace reports a method that the suite defines on Kernel itself.
		{"open in Kernel", "module Kernel\n  alias_method :old_open, :open\n" + strings.Replace(open, "super", "old_open", 1) + "end\n", "(name, *rest, &block)\n  end", "(name + 'z', *rest, &block)\n  end", opens, whole},
		{"system in Kernel", "module Kernel\n  alias_method :old_system, :system\n" + strings.Replace(system, "super", "old_system", 1) + "end\n", "old_system(*args)", "old_system('false')", runs, whole},
		{"system in front of Kernel", "module Loud\n" + system + "end\nKernel.prepend(Loud)\n", "super(*args)", "super('false')", runs, read},
		{"open included", "module Loud\n" + open + "end\ninclude Loud\n", "super(name", "super(name + 'z'", opens, read},
		{"fork included", "module Loud\n" + fork + "end\ninclude Loud\n", "$code = true", "$code = false", forks, read},
		{"system in Object", "class Object\n" + system + "end\n", "super(*args)", "super('false')", runs, read},
	} {
		t.Run(c.name, func(t *testing.T) {
			source := "require 'minitest/autorun'\nrequire_relative '../lib/k'\nclass LaneTest < Minitest::Test\n  def test_other; end\n  def test_lib; " + c.body + "; end\nend\n"
			got := history(t, source, []string{"ruby", "test/case_test.rb"}, true,
				libEdit{path: "lib/k.rb", from: c.from, to: c.to, text: c.text}, "data/x", "x\n")
			if got != c.want {
				t.Errorf("the edit selects %q, want %q", got, c.want)
			}
		})
	}
}

// LPCV-V0-7643: a command or a file that the suite fakes is not run or opened,
// and a method that a test removes and defines again behaves as in plain Ruby.
func TestLiveFakedLaunches(t *testing.T) {
	requireRuby(t, "minitest")
	const (
		fakes = `
  def system(*) = 'fake system'
  def spawn(*) = 'fake spawn'
  def fork(*) = 'fake fork'
  def exec(*) = 'fake exec'
  def open(*) = 'fake open'
  define_method(:` + "`" + `) { |_| 'fake backtick' }
`
		calls = `
  def test_system; assert_equal 'fake system', system('touch ran'); end
  def test_spawn; assert_equal 'fake spawn', spawn('touch ran'); end
  def test_fork; assert_equal 'fake fork', fork { File.write('ran', '') }; end
  def test_exec; assert_equal 'fake exec', exec('touch ran'); end
  def test_open; assert_equal 'fake open', open('mem:x'); end
  def test_backtick; assert_equal 'fake backtick', ` + "`touch ran`" + `; end
`
		again = `
  def self.again(name, fake)
    own = Kernel.instance_method(name)
    Kernel.send(:remove_method, name)
    Kernel.send(:define_method, name) { |*| fake }
    yield
  ensure
    Kernel.send(:remove_method, name)
    Kernel.send(:define_method, name, own)
    Kernel.send(:private, name)
  end
  %i[open system].each { |name| again(name, 'fake') {} }
  def again(...) = self.class.again(...)
  def test_restored; assert_equal "x\n", open('data/x', &:read); end
  def test_open
    again(:open, 'fake') { assert_equal 'fake', open('mem:x') }
    assert_equal "x\n", open('data/x', &:read)
  end
  def test_system
    again(:system, 'fake') { assert_equal 'fake', system('touch ran') }
    assert_equal true, system('ruby', '-e', '1')
  end
`
	)
	for _, c := range []struct {
		name, setup, tests string
		// recorded ends the names of the tests that have a record. The call
		// trace reports a fake defined on Kernel itself.
		recorded string
		count    int
	}{
		{"included", "module Fakes" + fakes + "end\ninclude Fakes\n", calls, "", 6},
		{"in Kernel", "module Kernel" + fakes + "end\n", calls, "none", 6},
		{"in front of Kernel", "module Fakes" + fakes + "end\nKernel.prepend(Fakes)\n", calls, "", 6},
		{"in Object", "class Object" + fakes + "end\n", calls, "", 6},
		{"refined", "module Fakes\nrefine(Kernel) do" + fakes + "end\nend\nusing Fakes\n", calls, "", 6},
		{"defined again", "", again, "test_restored", 3},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := laneProject(t, "require 'minitest/autorun'\n"+c.setup+"class LaneTest < Minitest::Test"+c.tests+"end\n", "data/x", "x\n")
			run, err := Collect(context.Background(), Options{Root: root, Work: t.TempDir(), Argv: []string{"ruby", "test/case_test.rb"}, Timeout: time.Minute})
			if _, missing := os.Stat(filepath.Join(root, "ran")); !os.IsNotExist(missing) {
				t.Errorf("the faked command ran: %v", missing)
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(run.Outcomes) != c.count {
				t.Errorf("outcomes %+v", run.Outcomes)
			}
			for _, o := range run.Outcomes {
				if o.Status != "passed" || o.Recorded != strings.HasSuffix(o.Name, c.recorded) {
					t.Errorf("outcome %+v", o)
				}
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
    # Prism's hook is in an anonymous module in front of the method, and any
    # other hook calls the method by a second name.
    own = own.super_method until own.owner.name || own.owner.singleton_class?
    kept = object.singleton_class.private_instance_methods.grep(/\Acorvint_linecov_/).map { |second| object.method(second) }
    own = kept.find { |method| method.original_name == name } || own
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

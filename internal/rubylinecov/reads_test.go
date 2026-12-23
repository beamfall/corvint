// SPDX-License-Identifier: Apache-2.0

package rubylinecov

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/Beamfall/corvint/internal/linecov"
)

// readsIndex is linesIndex's lib/a.rb with one test of the called method and,
// when observed, two tests that execute nothing of it: Q#reads opened
// lib/a.rb and test/a_test.rb, and Q#lists listed test/. Load-time code
// opened lib/boot.rb and listed the root.
func readsIndex(t *testing.T, observed bool) *linecov.Index {
	t.Helper()
	x, unused := span{2, 2, 9, 5}, span{11, 2, 13, 5}
	reads := record{pkg: "test/quality_test.rb", name: "Q#reads", lines: map[string][]int32{}, methods: map[string][]span{}}
	lists := record{pkg: "test/quality_test.rb", name: "Q#lists", lines: map[string][]int32{}, methods: map[string][]span{}}
	load := record{pkg: Load, name: Load, lines: map[string][]int32{"lib/a.rb": {1, 2, 11}}, methods: map[string][]span{}}
	if observed {
		// tmp/scratch.rb is untracked, and lib/a.rb is no directory.
		reads.observe([]string{"lib/a.rb", "test/a_test.rb", "tmp/scratch.rb"}, nil)
		lists.observe(nil, []string{"test", "lib/a.rb"})
		load.observe([]string{"lib/boot.rb"}, []string{"."})
	}
	run := &Run{
		Runner:   "ruby 3.3.8 minitest 5.27.0 coverage=lines,methods,reads,launches",
		isolated: true,
		files:    map[string]fileShape{"lib/a.rb": {Lines: []int32{1, 2, 3, 5, 7, 11, 12}, Methods: []span{x, unused}}},
		Outcomes: []Outcome{
			{Package: "test/a_test.rb", Name: "A#t1", Status: "passed", Recorded: true},
			{Package: "test/quality_test.rb", Name: "Q#reads", Status: "passed", Recorded: true},
			{Package: "test/quality_test.rb", Name: "Q#lists", Status: "passed", Recorded: true},
		},
		records: []record{
			{pkg: "test/a_test.rb", name: "A#t1", lines: map[string][]int32{"lib/a.rb": {3, 7}}, methods: map[string][]span{"lib/a.rb": {x}}},
			reads, lists, load,
		},
	}
	ix, err := Index(".", "c", run, map[string]string{"lib/a.rb": "old", "lib/boot.rb": "boot", "test/a_test.rb": "t", "test/quality_test.rb": "q"})
	if err != nil {
		t.Fatal(err)
	}
	return ix
}

// LPCV-V0-952: coverage proves execution, not filesystem reads. A test that
// read a changed file is selected although it executed none of it, a test
// that listed a directory is selected when a file appears in or leaves it,
// and a file load-time code read keeps the static plan. Without the
// observations the same edits select nothing, which is the miss this guards.
func TestLPCVV0952RubyFileReaders(t *testing.T) {
	uncalled, source := linesEdit(12, false, "    :other")
	both := func(ix *linecov.Index, d linecov.FileDiff) (linecov.Effect, linecov.Effect) {
		return Analyze(ix, []linecov.FileDiff{d}), AnalyzeLines(ix, []linecov.FileDiff{d}, linesSources(source))
	}
	// Analyze never maps an uncalled method, so only the line analysis can
	// leave the reader out.
	const unmapped = "fallback: edit outside a method body lib/a.rb:12"
	blind := readsIndex(t, false)
	if a, b := both(blind, uncalled); selected(blind, a) != unmapped || selected(blind, b) != "" {
		t.Fatalf("unobserved index selects %q and %q for an uncalled method", selected(blind, a), selected(blind, b))
	}
	ix := readsIndex(t, true)
	var packed bytes.Buffer
	if err := ix.Encode(&packed); err != nil {
		t.Fatal(err)
	}
	decoded, err := linecov.Decode(&packed)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name   string
		diff   linecov.FileDiff
		want   string
		whole  string
		method string // what Analyze answers, when not want
	}{
		{name: "uncalled method of a read file", diff: uncalled, want: "Q#reads", method: unmapped},
		{name: "read test file modified", diff: linecov.FileDiff{Path: "test/a_test.rb", OldOID: "t", NewOID: "t2"}, want: "Q#reads", whole: "test/a_test.rb"},
		{name: "read test file deleted", diff: linecov.FileDiff{Path: "test/a_test.rb", OldOID: "t"}, want: "Q#lists Q#reads", whole: "test/a_test.rb"},
		{name: "test file added to a listed directory", diff: linecov.FileDiff{Path: "test/new_test.rb", NewOID: "n"}, want: "Q#lists", whole: "test/new_test.rb"},
		{name: "test file added beneath a listed directory", diff: linecov.FileDiff{Path: "test/unit/new_test.rb", NewOID: "n"}, want: "Q#lists", whole: "test/unit/new_test.rb"},
		// The root was listed only at load time, which is not kept.
		{name: "test file added outside every listing", diff: linecov.FileDiff{Path: "spec/new_spec.rb", NewOID: "n"}, want: "", whole: "spec/new_spec.rb"},
		{name: "unread test file modified", diff: linecov.FileDiff{Path: "test/quality_test.rb", OldOID: "q", NewOID: "q2"}, want: "", whole: "test/quality_test.rb"},
		{name: "file load-time code read", diff: linecov.FileDiff{Path: "lib/boot.rb", OldOID: "boot", NewOID: "boot2"}, want: "fallback: load-time code reads lib/boot.rb", whole: ""},
	} {
		for _, index := range []*linecov.Index{ix, decoded} {
			a, b := both(index, c.diff)
			for i, e := range []linecov.Effect{a, b} {
				want, wantWhole := c.want, c.whole
				if i == 0 && c.method != "" {
					want, wantWhole = c.method, ""
				}
				var whole []string
				for p := range e.Whole {
					whole = append(whole, p)
				}
				if got := selected(index, e); got != want || strings.Join(whole, " ") != wantWhole {
					t.Errorf("%s: selected %q whole %v, want %q whole %q", c.name, got, whole, want, wantWhole)
				}
			}
		}
	}
	// The observation entries bind the blobs observed, never a path Git does
	// not track, and a file named as a directory is not a listing.
	if f, ok := ix.FileByPath("lib/a.rb/"); !ok || f.OID != "old" || lineTests(ix, "lib/a.rb/", 1) != "Q#reads" {
		t.Fatalf("lib/a.rb/ entry %+v %v", f, ok)
	}
	if _, ok := ix.FileByPath("tmp/scratch.rb/"); ok {
		t.Fatal("an untracked read is indexed")
	}
	if _, ok := ix.FileByPath("./"); ok {
		t.Fatal("a load-time listing is indexed")
	}
	p, _ := Plan(ix, []string{"test/a_test.rb", "test/quality_test.rb"}, linecov.Effect{}, AnalyzeLines(ix, []linecov.FileDiff{uncalled}, linesSources(source)))
	if p["test/a_test.rb"].Mode != linecov.Exclude || p["test/quality_test.rb"].Mode == linecov.Exclude {
		t.Fatalf("plan %+v", p)
	}
}

// LPCV-V0-7643: an index whose collector did not record reads says nothing
// about which tests read a file, so no diff selects from it. The same index
// under the reading runner answers.
func TestLPCVV7643RefusesAnIndexWithoutReads(t *testing.T) {
	ix := readsIndex(t, false)
	called, calledSource := linesEdit(3, false, "    :other")
	uncalled, uncalledSource := linesEdit(12, false, "    :other")
	recorded := ix.Runner
	for _, runner := range []string{"ruby 3.3.8 minitest 5.27.0 coverage=lines,methods", "ruby 3.3.8 minitest 5.27.0 coverage=lines,methods,reads", "ruby 3.3.8", ""} {
		ix.Runner = runner
		for i, e := range []linecov.Effect{
			Analyze(ix, []linecov.FileDiff{called}),
			AnalyzeLines(ix, []linecov.FileDiff{called}, linesSources(calledSource)),
			AnalyzeLines(ix, []linecov.FileDiff{uncalled}, linesSources(uncalledSource)),
			AnalyzeLines(ix, nil, linesSources("")),
		} {
			if !strings.Contains(e.Fallback, "does not record the files its tests read") {
				t.Errorf("runner %q case %d selects %q", runner, i, selected(ix, e))
			}
		}
	}
	ix.Runner = recorded
	if e := AnalyzeLines(ix, []linecov.FileDiff{uncalled}, linesSources(uncalledSource)); selected(ix, e) != "" {
		t.Errorf("the reading runner selects %q", selected(ix, e))
	}
}

// LPCV-V0-952, LPCV-V0-962: the dump's reads and listings join their test
// (a subprocess's by its sequence number, a loading test's into load-time
// code as well), and a test with a read the collector could not see has no
// record.
func TestReadDumpObservations(t *testing.T) {
	dir := t.TempDir()
	writeDump(t, dir, "suite.jsonl", dumpStart,
		`{"kind":"load","lines":{"lib/a.rb":[1,2,5]},"methods":{},"reads":["Gemfile"],"listings":["spec"]}`,
		`{"kind":"test","seq":1,"package":"spec/a_spec.rb","name":"one","status":"passed","lines":{"lib/a.rb":[3]},"methods":{"lib/a.rb":[[2,2,4,5]]}}`,
		`{"kind":"test","seq":2,"package":"spec/q_spec.rb","name":"reads","status":"passed","lines":{},"methods":{},"reads":["lib/a.rb"],"listings":["lib"]}`,
		`{"kind":"test","seq":3,"package":"spec/q_spec.rb","name":"child","status":"passed","lines":{},"methods":{}}`,
		`{"kind":"test","seq":4,"package":"spec/l_spec.rb","name":"loading","status":"passed","loaded":true,"lines":{},"methods":{},"reads":["lib/b.rb"]}`,
		`{"kind":"unobserved-read","test":"5"}`,
		`{"kind":"test","seq":5,"package":"spec/u_spec.rb","name":"unseen","status":"passed","lines":{},"methods":{}}`,
		`{"kind":"framework","name":"rspec","version":"3.13.6"}`, dumpFiles, dumpDone)
	writeDump(t, dir, "child-1.jsonl", `{"kind":"start","ruby":"3.4.1","test":"3"}`,
		`{"kind":"child","test":"3","lines":{},"methods":{},"reads":["spec/a_spec.rb"]}`, dumpFiles, dumpDone)
	run, err := read(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range run.Outcomes {
		if (o.Name == "unseen") == o.Recorded || o.Name == "unseen" && o.Reason != "unobserved-read" {
			t.Fatalf("outcome %+v", o)
		}
	}
	ix, err := Index("m", "c0", run, map[string]string{"lib/a.rb": "oid-a", "lib/b.rb": "oid-b", "spec/a_spec.rb": "oid-s", "Gemfile": "oid-g"})
	if err != nil {
		t.Fatal(err)
	}
	for entry, want := range map[string]string{"lib/a.rb/": "reads", "lib/": "reads", "spec/a_spec.rb/": "child", "lib/b.rb/": Load + " loading", "Gemfile/": Load, "spec/": ""} {
		if got := lineTests(ix, entry, 1); got != want {
			t.Errorf("%s observed by %q, want %q", entry, got, want)
		}
	}
	readers := map[int32]bool{}
	if observers(ix, linecov.FileDiff{Path: "lib/a.rb", OldOID: "oid-a", NewOID: "new"}, -1, readers); len(readers) != 1 {
		t.Fatalf("lib/a.rb has readers %v", readers)
	}
}

const liveReadsLib = "module A\n  def self.used\n    1\n  end\n\n  def self.unused\n    x = 1\n    x\n  end\nend\n"

// LPCV-V0-952: the collector observes a test's reads through File, IO, Dir
// and Pathname, keyword arguments included, without changing what the calls
// return, and a command opened as a pipe leaves its test without a record.
func TestLiveMinitestFileReads(t *testing.T) {
	requireRuby(t, "minitest")
	root := laneProject(t, `require 'minitest/autorun'
require 'pathname'
require_relative '../lib/a'
class LaneTest < Minitest::Test
  def test_used; assert_equal 1, A.used; end
  def test_no_tabs
    files = Dir.glob(File.expand_path('../lib/**/*.rb', __dir__))
    assert_equal 4, files.size
    files.each { |f| refute_includes File.read(f), "\t" }
  end
  def test_keywords
    assert_equal %w[a.rb b.rb c.rb d.rb], Dir.glob('*.rb', base: 'lib').sort
    assert_equal "# b\n", File.read('lib/b.rb', encoding: 'utf-8')
    assert_equal ['# b'], File.readlines('lib/b.rb', chomp: true)
  end
  def test_open
    assert_equal "# c\n", File.open('lib/c.rb', &:read)
    assert_equal "# c\n", open('lib/c.rb') { |f| f.read }
  end
  def test_pathname; assert_equal "# d\n", Pathname.new('lib/d.rb').read; end
  def test_reopen
    f = File.open(File::NULL)
    assert_equal "# d\n", f.reopen('lib/d.rb').read
  ensure
    f.close
  end
  def test_children; assert_equal 4, Dir.children('lib').size; end
  def test_pipe_open; assert_equal "x\n", open('|echo x', &:read); end
  def test_pipe_read; assert_equal "x\n", IO.read('|echo x'); end
  def test_open_stays_private; refute_respond_to Object.new, :open; end
end
`, "lib/a.rb", liveReadsLib,
		"lib/b.rb", "# b\n", "lib/c.rb", "# c\n", "lib/d.rb", "# d\n")
	run, err := Collect(context.Background(), Options{Root: root, Work: t.TempDir(), Argv: []string{"ruby", "test/case_test.rb"}, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range run.Outcomes {
		piped := strings.Contains(o.Name, "test_pipe_")
		if o.Status != "passed" || o.Recorded == piped || piped && !strings.Contains(o.Reason, "uninstrumented-child") {
			t.Fatalf("outcome %+v", o)
		}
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
	names := func(tests ...string) string {
		for i := range tests {
			tests[i] = "LaneTest#test_" + tests[i]
		}
		sort.Strings(tests)
		return strings.Join(tests, " ")
	}
	for entry, want := range map[string]string{
		"lib/a.rb/": names("no_tabs"),
		"lib/b.rb/": names("no_tabs", "keywords"),
		"lib/c.rb/": names("no_tabs", "open"),
		"lib/d.rb/": names("no_tabs", "pathname", "reopen"),
		"lib/":      names("no_tabs", "keywords", "children"),
	} {
		if got := lineTests(ix, entry, 1); got != want {
			t.Errorf("%s observed by %q, want %q", entry, got, want)
		}
	}
	// The retained reproduction of V1-5674: a tab in a method no test calls.
	ctx := context.Background()
	if got := lineTests(ix, "lib/a.rb", 7); got != "" {
		t.Fatalf("lib/a.rb:7 was hit by %q", got)
	}
	if err := os.WriteFile(filepath.Join(root, "lib", "a.rb"), []byte(strings.Replace(liveReadsLib, "x = 1", "x =\t1", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, root, "commit", "-qam", "tab")
	diffs, err := linecov.Diff(ctx, root, head, git(t, root, "rev-parse", "HEAD"))
	if err != nil {
		t.Fatal(err)
	}
	// The stand-in lexer keeps this on interpreters older than the selector's.
	src := liveSources(ctx, root, head, git(t, root, "rev-parse", "HEAD"))
	src.Lex = lexerAgrees
	e := AnalyzeLines(ix, diffs, src)
	if got := selected(ix, e); got != names("no_tabs") {
		t.Fatalf("a tab in the uncalled method selects %q", got)
	}
	if p, _ := Plan(ix, []string{"test/case_test.rb"}, linecov.Effect{}, e); p["test/case_test.rb"].Mode == linecov.Exclude {
		t.Fatalf("plan %+v excludes the reader's file", p)
	}
}

// LPCV-V0-7643: a name reaches the collector as Ruby converts it. to_str
// objects, a literal leading "~" and Dir.empty? are recorded, a conversion the
// collector cannot make leaves the test without a record, and a stream that
// names no file costs its test nothing.
func TestLiveMinitestConvertedReads(t *testing.T) {
	requireRuby(t, "minitest")
	root := laneProject(t, `require 'minitest/autorun'
require 'stringio'
class Named
  def initialize(name); @name = name; end
  def to_str; @name; end
end
class Hidden
  def initialize(name); @name = name; end
  def method_missing(name, *args); name == :to_str ? @name : super; end
end
class LaneTest < Minitest::Test
  def test_kernel_open; assert_equal "k\n", open('data/kernel.txt') { |f| f.read }; end
  def test_to_str
    assert_equal "s\n", File.read(Named.new('data/str.txt'))
    assert_equal "s\n", File.open(Named.new('data/str.txt'), &:read)
  end
  def test_to_str_listing; assert_equal %w[one.txt], Dir.children(Named.new('data/listed')); end
  def test_to_str_glob; assert_equal %w[data/globbed/one.txt], Dir.glob(Named.new('data/globbed/*')); end
  def test_glob_base; assert_equal %w[one.txt], Dir.glob('*', base: Named.new('data/globbed')); end
  def test_empty; refute Dir.empty?('data/listed'); end
  def test_tilde
    assert_equal "t\n", File.read('~corvint/one.txt')
    assert_equal %w[~corvint/one.txt], Dir.glob('~corvint/*')
  end
  def test_copy
    out = StringIO.new
    IO.copy_stream('data/copied.txt', out)
    assert_equal "c\n", out.string
  end
  def test_streams
    out = StringIO.new
    IO.copy_stream(StringIO.new('x'), out)
    assert_equal 'x', out.string
    r, w = IO.pipe
    w.write('y')
    w.close
    File.open(File::NULL) do |f|
      File.open(f.fileno, autoclose: false) { |g| assert_equal '', g.read }
      f.reopen(r)
      assert_equal 'y', f.read
    end
  ensure
    r&.close
  end
  def test_pipe_to_str; assert_equal "x\n", open(Named.new('|echo x'), &:read); end
  def test_unseen_read; assert_equal "h\n", File.read(Hidden.new('data/hidden.txt')); end
  def test_unseen_list; assert_equal %w[one.txt], Dir.children(Hidden.new('data/listed')); end
  def test_unseen_pipe; assert_equal "x\n", open(Hidden.new('|echo x'), &:read); end
end
`, "lib/a.rb", liveReadsLib, "data/kernel.txt", "k\n", "data/str.txt", "s\n", "data/copied.txt", "c\n",
		"data/hidden.txt", "h\n", "data/listed/one.txt", "l\n", "data/globbed/one.txt", "g\n", "~corvint/one.txt", "t\n")
	run, err := Collect(context.Background(), Options{Root: root, Work: t.TempDir(), Argv: []string{"ruby", "test/case_test.rb"}, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range run.Outcomes {
		reason := ""
		if strings.Contains(o.Name, "test_pipe_") {
			reason = "uninstrumented-child"
		} else if strings.Contains(o.Name, "test_unseen_") {
			reason = "unobserved-read"
		}
		if o.Status != "passed" || o.Recorded != (reason == "") || !strings.Contains(o.Reason, reason) {
			t.Errorf("outcome %+v, want reason %q", o, reason)
		}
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
	for entry, want := range map[string]string{
		"data/kernel.txt/":  "LaneTest#test_kernel_open",
		"data/str.txt/":     "LaneTest#test_to_str",
		"data/copied.txt/":  "LaneTest#test_copy",
		"data/listed/":      "LaneTest#test_empty LaneTest#test_to_str_listing",
		"data/globbed/":     "LaneTest#test_glob_base LaneTest#test_to_str_glob",
		"~corvint/one.txt/": "LaneTest#test_tilde",
		"~corvint/":         "LaneTest#test_tilde",
	} {
		if got := lineTests(ix, entry, 1); got != want {
			t.Errorf("%s observed by %q, want %q", entry, got, want)
		}
	}
}

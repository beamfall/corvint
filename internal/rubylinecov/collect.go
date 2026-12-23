// SPDX-License-Identifier: Apache-2.0

// Package rubylinecov is the Ruby coverage sub-plugin of the ruby language
// plugin: the per-test line-coverage collector of
// docs/specs/live-proof-carrying-verification-v0.md for RSpec, Minitest,
// test-unit and Rails (LPCV-V0-950, LPCV-V0-954, LPCV-V0-955), kept in the
// internal/linecov index format, and the analysis that maps a Ruby change to
// the tests it can reach (LPCV-V0-952, LPCV-V0-953).
//
// One suite run collects every test: linecov.rb, loaded through RUBYOPT, takes
// Coverage.result(stop: false, clear: true) around each test, so the counters
// each test sees are its own, and every Ruby subprocess the test starts dumps
// its coverage under that test.
//
// Coverage proves execution, not filesystem reads. The collector therefore
// also reports the repository files each window opened and the directories it
// listed, Index keeps them as observation entries, and Analyze and
// AnalyzeLines select a changed file's readers (LPCV-V0-952). A read the
// collector cannot see leaves its test without a record (LPCV-V0-962).
package rubylinecov

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Beamfall/corvint/internal/linecov"
)

//go:embed linecov.rb
var script []byte

// Load names the pseudo-test holding the coverage no test window owns:
// loading files, before(:all) hooks, and the windows of tests that required a
// file. A change reaching it keeps the static plan (LPCV-V0-953).
const Load = "(load)"

// Options configures one suite run.
type Options struct {
	// Root is the clean checkout the suite runs in; the index binds to its HEAD.
	Root string
	// Work is a host directory for the collector script and its dumps. A run
	// through a container needs it inside a mounted directory.
	Work string
	// Argv runs the whole suite in Root: {"bundle", "exec", "rspec"},
	// {"ruby", "-Itest", "-e", "Dir['test/**/*_test.rb'].each { |f| require File.expand_path(f) }"},
	// or a Rails app's {"bin/rails", "test"}. It must run tests serially in
	// one process (PARALLEL_WORKERS=1 for Rails).
	Argv []string
	// Prefix, when set, returns the argv prefix that runs Argv in a process
	// that does not inherit this environment, such as `docker run -e K=V ...
	// image`; env is the collector environment it must pass through. PathIn
	// maps a host path to the path that process sees.
	Prefix func(env []string) []string
	PathIn func(host string) string
	// Timeout bounds the suite run; zero means no bound beyond ctx.
	Timeout         time.Duration
	IsolatedTimeout time.Duration // per isolated test; zero uses Timeout
	// State, when set, replaces Work with a persistent directory bound to
	// this collection; Collect resumes from the runs it retains. Parallel
	// bounds the isolated runs at once (below 1 means 1), and a positive
	// Budget stops launching isolated runs after it elapses (LPCV-V0-7609).
	State    string
	Parallel int
	Budget   time.Duration
	// Env names further environment variables the suite's results depend on
	// (NO_CONNECTION). State binds their values beside the Ruby and gem
	// environment, and a resume under another value is refused.
	Env                   []string
	onlyPackage, onlyName string
}

// Outcome is one test the run reported, with the reason it has no record
// when it has none (LPCV-V0-962).
type Outcome struct {
	Package, Name string
	Status        string // passed, failed or pending
	Recorded      bool
	Reason        string
}

// Run is one completed suite run.
type Run struct {
	Runner   string
	Outcomes []Outcome
	records  []record // passing tests with complete coverage, and Load
	files    map[string]fileShape
	exit     int
	isolated bool
}

// ExitCode is the suite process's exit status; failing tests make it nonzero
// without voiding the passing tests' records.
func (r *Run) ExitCode() int { return r.exit }

type span [4]int32 // start line, start column, end line, end column; columns 0-based

type fileShape struct {
	Lines   []int32 `json:"lines"`
	Methods []span  `json:"methods"`
}

type record struct {
	pkg, name string
	elapsed   time.Duration
	lines     map[string][]int32
	methods   map[string][]span
	// reads are the repository files the test's windows opened and listings
	// the directories they listed, both relative to the root.
	reads, listings map[string]bool
}

type event struct {
	Launch    string               `json:"launch"`
	Kind      string               `json:"kind"`
	Ruby      string               `json:"ruby"`
	Test      string               `json:"test"`
	Seq       int                  `json:"seq"`
	Package   string               `json:"package"`
	Name      string               `json:"name"`
	Version   string               `json:"version"`
	Status    string               `json:"status"`
	Loaded    bool                 `json:"loaded"`
	DryRun    bool                 `json:"dry_run"`
	ElapsedNS int64                `json:"elapsed_ns"`
	Lines     map[string][]int32   `json:"lines"`
	Methods   map[string][]span    `json:"methods"`
	Reads     []string             `json:"reads"`
	Listings  []string             `json:"listings"`
	Files     map[string]fileShape `json:"files"`
}

// Collect runs the suite once with the collector loaded. A run whose suite
// process wrote no completion marker (a crash, a timeout, a kill) publishes
// nothing, and a test whose subprocess dump is incomplete has no record
// (LPCV-V0-954, LPCV-V0-962).
func collectOnce(ctx context.Context, o Options) (*Run, error) {
	if len(o.Argv) == 0 {
		return nil, errors.New("rubylinecov: no suite command")
	}
	// The index binds to blobs at HEAD, so a modified tracked file would bind
	// coverage of other content (LPCV-V0-954).
	status, err := exec.CommandContext(ctx, "git", "-C", o.Root, "status", "--porcelain", "--untracked-files=no").Output()
	if err != nil {
		return nil, fmt.Errorf("rubylinecov: git status: %w", err)
	}
	if len(bytes.TrimSpace(status)) != 0 {
		return nil, errors.New("rubylinecov: the checkout has modified tracked files")
	}
	// The suite runs in Root, so a relative Work must not resolve against it.
	work, err := filepath.Abs(o.Work)
	if err != nil {
		return nil, err
	}
	o.Work = work
	pathIn := o.PathIn
	if pathIn == nil {
		pathIn = func(p string) string { return p }
	}
	dumps := filepath.Join(o.Work, "dumps")
	if err := os.RemoveAll(dumps); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dumps, 0o755); err != nil {
		return nil, err
	}
	rb := filepath.Join(o.Work, "corvint_linecov.rb")
	if err := os.WriteFile(rb, script, 0o644); err != nil {
		return nil, err
	}
	rubyopt := "-r" + pathIn(rb)
	if o.Prefix == nil { // keep the caller's own options for a process that inherits them
		rubyopt = strings.TrimSpace(rubyopt + " " + os.Getenv("RUBYOPT"))
	}
	env := []string{
		"RUBYOPT=" + rubyopt,
		"CORVINT_LINECOV_DIR=" + pathIn(dumps),
		"CORVINT_LINECOV_ROOT=" + pathIn(o.Root),
		"CORVINT_LINECOV_ONLY=" + o.onlyName,
		"CORVINT_LINECOV_PACKAGE=" + o.onlyPackage,
	}
	if o.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, o.Timeout)
		defer cancel()
	}
	argv := o.Argv
	if o.Prefix != nil {
		argv = append(o.Prefix(env), argv...)
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = o.Root
	if o.Prefix == nil {
		cmd.Env = append(withoutCollectorEnv(os.Environ()), env...)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err = linecov.RunIsolated(cmd)
	if ctx.Err() != nil {
		return nil, fmt.Errorf("rubylinecov: suite run: %w", ctx.Err())
	}
	exit := 0
	var exitErr *exec.ExitError
	switch {
	case errors.As(err, &exitErr):
		exit = exitErr.ExitCode()
	case err != nil:
		return nil, fmt.Errorf("rubylinecov: suite run: %w", err)
	}
	run, err := read(dumps)
	if err != nil {
		return nil, fmt.Errorf("%w (exit %d): %s", err, exit, tail(stderr.Bytes()))
	}
	run.exit = exit
	return run, nil
}

// withoutCollectorEnv drops inherited collector settings, so a collection
// started inside another never joins it.
func withoutCollectorEnv(env []string) []string {
	out := env[:0:0]
	for _, kv := range env {
		if !strings.HasPrefix(kv, "CORVINT_LINECOV_") && !strings.HasPrefix(kv, "RUBYOPT=") {
			out = append(out, kv)
		}
	}
	return out
}

func tail(b []byte) string {
	if len(b) > 2000 {
		b = b[len(b)-2000:]
	}
	return strings.TrimSpace(string(b))
}

// dump is one process's events.
type dump struct {
	start, framework *event
	tests            []event
	child, load      []event
	files            map[string]fileShape
	done             bool
	launches         []event
	unobserved       []event
}

func readDump(path string) (*dump, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	d := &dump{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<16), 1<<30)
	for sc.Scan() {
		var e event
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			return nil, fmt.Errorf("rubylinecov: %s: %w", filepath.Base(path), err)
		}
		switch e.Kind {
		case "launch-cancel":
			d.unobserved = append(d.unobserved, e)
		case "launch":
			d.launches = append(d.launches, e)
		case "unobserved-child", "unobserved-read", "unobserved-load":
			d.unobserved = append(d.unobserved, e)
		case "start":
			d.start = &e
		case "framework":
			d.framework = &e
		case "test":
			d.tests = append(d.tests, e)
		case "load":
			d.load = append(d.load, e)
		case "child":
			d.child = append(d.child, e)
		case "files":
			d.files = e.Files
		case "done":
			d.done = true
		default:
			return nil, fmt.Errorf("rubylinecov: %s: unknown event %q", filepath.Base(path), e.Kind)
		}
	}
	return d, sc.Err()
}

// runnerCoverage ends the runner identity of an index whose collector recorded
// the files each test read and joined only the launches it could observe
// whole. An older index ends in "coverage=lines,methods", with or without
// ",reads": its missing reads mean unrecorded, never that no test read a file
// (LPCV-V0-7643).
const runnerCoverage = "coverage=lines,methods,reads,launches"

// unrecordedReads is the reason ix is no evidence for a selection, or "".
func unrecordedReads(ix *linecov.Index) string {
	if strings.HasSuffix(ix.Runner, " "+runnerCoverage) {
		return ""
	}
	return fmt.Sprintf("the index does not record the files its tests read (runner %q)", ix.Runner)
}

// read joins the suite dump and every subprocess dump of one run.
func read(dir string) (*Run, error) {
	suite, err := readDump(filepath.Join(dir, "suite.jsonl"))
	if err != nil {
		return nil, fmt.Errorf("rubylinecov: no suite dump: %w", err)
	}
	if !suite.done || suite.start == nil {
		return nil, errors.New("rubylinecov: the suite process wrote no completion marker")
	}
	if suite.framework == nil || suite.framework.Name == "" {
		return nil, errors.New("rubylinecov: no RSpec, Minitest or test-unit test ran")
	}
	if suite.framework.DryRun {
		return nil, errors.New("rubylinecov: the suite ran as an RSpec dry run, which reports examples as passed without running them")
	}
	run := &Run{
		Runner: fmt.Sprintf("ruby %s %s %s %s", suite.start.Ruby, suite.framework.Name, suite.framework.Version, runnerCoverage),
		files:  map[string]fileShape{},
	}
	mergeShapes(run.files, suite.files)
	load := record{pkg: Load, name: Load, lines: map[string][]int32{}, methods: map[string][]span{}}
	for _, e := range suite.load {
		load.add(e)
	}
	bySeq := map[string]*record{}
	incomplete := map[string]string{}
	launches := append([]event(nil), suite.launches...)
	completed := map[string]bool{}
	for _, e := range suite.unobserved {
		if e.Kind == "launch-cancel" {
			completed[e.Launch] = true
		} else {
			incomplete[e.Test] = unobserved(e)
		}
	}
	var seqs []string
	var order []event
	for _, e := range suite.tests {
		order = append(order, e)
		if e.Status != "passed" {
			continue
		}
		r := &record{pkg: e.Package, name: e.Name, elapsed: time.Duration(e.ElapsedNS), lines: map[string][]int32{}, methods: map[string][]span{}}
		r.add(e)
		if e.Loaded {
			load.add(e)
		}
		bySeq[strconv.Itoa(e.Seq)] = r
		seqs = append(seqs, strconv.Itoa(e.Seq))
	}
	children, err := filepath.Glob(filepath.Join(dir, "child-*.jsonl"))
	if err != nil {
		return nil, err
	}
	sort.Strings(children)
	for _, path := range children {
		d, err := readDump(path)
		if err != nil {
			return nil, err
		}
		// Everything a subprocess did belongs to the test that started it. Its
		// own sequence numbers, when a fork runs tests itself, name others.
		test := ""
		if d.start != nil {
			test = d.start.Test
		}
		// Only a suite process closes with a framework event: this one replaced
		// itself, and its successor kept the dump.
		replaced := d.framework != nil
		for _, e := range d.launches {
			if replaced && strings.HasPrefix(e.Launch, "suite-") {
				completed[e.Launch] = true
			}
			e.Test = test
			launches = append(launches, e)
		}
		for _, e := range d.unobserved {
			if e.Kind == "launch-cancel" {
				completed[e.Launch] = true
			} else {
				incomplete[test] = unobserved(e)
			}
		}
		if !d.done || d.start == nil {
			incomplete[test] = "a subprocess wrote no completion marker"
			continue
		}
		if d.start.Ruby != suite.start.Ruby && !replaced {
			incomplete[test] = "a subprocess ran Ruby " + d.start.Ruby
		}
		if d.start.Launch != "" {
			completed[d.start.Launch] = true
		}
		mergeShapes(run.files, d.files)
		target := bySeq[test]
		if test == "load" || test == "" {
			target = &load
		}
		for _, events := range [][]event{d.load, d.tests, d.child} {
			for _, e := range events {
				if target != nil {
					target.add(e)
				}
			}
		}
	}
	for _, e := range launches {
		if !completed[e.Launch] {
			incomplete[e.Test] = "uninstrumented-child: no completed instrumented process"
		}
	}
	for _, e := range order {
		o := Outcome{Package: e.Package, Name: e.Name, Status: e.Status}
		seq := strconv.Itoa(e.Seq)
		switch {
		case e.Status != "passed":
			o.Reason = "the test did not pass"
		case incomplete[seq] != "":
			o.Reason = incomplete[seq]
			delete(bySeq, seq)
		default:
			o.Recorded = true
		}
		run.Outcomes = append(run.Outcomes, o)
	}
	if reason := incomplete["load"] + incomplete[""]; reason != "" {
		return nil, errors.New("rubylinecov: coverage outside every test is incomplete: " + reason)
	}
	for _, seq := range seqs {
		if r := bySeq[seq]; r != nil {
			run.records = append(run.records, *r)
		}
	}
	run.records = append(run.records, load)
	return run, nil
}

// unobserved names why a test whose window held e has no record: it started
// a process the collector is not loaded in, or whose code ran before the
// collector's, or read through a path no hook sees.
func unobserved(e event) string {
	switch e.Kind {
	case "unobserved-read":
		return "unobserved-read"
	case "unobserved-load":
		return "unobserved-load: a file was loaded before the collector"
	}
	return "uninstrumented-child"
}

func (r *record) add(e event) {
	for p, lines := range e.Lines {
		r.lines[p] = append(r.lines[p], lines...)
	}
	for p, ms := range e.Methods {
		r.methods[p] = append(r.methods[p], ms...)
	}
	r.observe(e.Reads, e.Listings)
}

func (r *record) observe(reads, listings []string) {
	if len(reads) > 0 && r.reads == nil {
		r.reads = map[string]bool{}
	}
	for _, p := range reads {
		r.reads[p] = true
	}
	if len(listings) > 0 && r.listings == nil {
		r.listings = map[string]bool{}
	}
	for _, p := range listings {
		r.listings[p] = true
	}
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// mergeShapes unions file shapes, keeping each line and method once in
// first-seen order: every isolated run reports the same shapes again, and
// a suite of thousands of tests must not multiply them (LPCV-V0-7609).
func mergeShapes(into, from map[string]fileShape) {
	for p, s := range from {
		cur := into[p]
		cur.Lines = appendNew(cur.Lines, s.Lines)
		cur.Methods = appendNew(cur.Methods, s.Methods)
		into[p] = cur
	}
}

func appendNew[T comparable](cur, add []T) []T {
	if len(add) == 0 {
		return cur
	}
	seen := make(map[T]bool, len(cur)+len(add))
	for _, v := range cur {
		seen[v] = true
	}
	for _, v := range add {
		if !seen[v] {
			seen[v] = true
			cur = append(cur, v)
		}
	}
	return cur
}

// Index builds the linecov index of a run collected at commit. oids maps every
// path at commit to its blob OID; a covered file absent from it (untracked,
// vendored outside Git) is not instrumented content and is left out. Each
// executable line is one block spanning its line with zero columns; each
// method is one block from its def to its end with 1-based columns, executed
// by the tests that called it.
//
// What a record observed without executing is kept beside the coverage as
// observation entries, which no blob path can collide with because each ends
// in a slash: "lib/a.rb/" holds one block run by the records that opened
// lib/a.rb, load-time code included, and "lib/" (the root is "./") one block
// run by the tests that listed that directory or globbed beneath it. An
// entry's OID is the file's blob, or for a directory a digest of the tracked
// paths and blobs beneath it. A listing made at load time is not kept: runners
// list their test directories to load them.
func Index(module, commit string, run *Run, oids map[string]string) (*linecov.Index, error) {
	if module == "" {
		module = "."
	}
	entries := map[string]string{}
	var records []linecov.Record
	for _, r := range run.records {
		var profile strings.Builder
		profile.WriteString("mode: atomic\n")
		paths := make([]string, 0, len(run.files))
		for p := range run.files {
			if oids[p] != "" {
				paths = append(paths, p)
			}
		}
		sort.Strings(paths)
		for _, p := range paths {
			shape := run.files[p]
			lines := map[int32]bool{}
			methods := map[span]bool{}
			for _, l := range r.lines[p] {
				lines[l] = true
			}
			for _, m := range r.methods[p] {
				methods[m] = true
			}
			for _, l := range shape.Lines {
				n := 0
				if lines[l] {
					n = 1
				}
				fmt.Fprintf(&profile, "%s/%s:%d.0,%d.0 1 %d\n", module, p, l, l, n)
			}
			for _, m := range shape.Methods {
				n := 0
				if methods[m] {
					n = 1
				}
				fmt.Fprintf(&profile, "%s/%s:%d.%d,%d.%d 1 %d\n", module, p, m[0], m[1]+1, m[2], m[3]+1, n)
			}
		}
		observed := []string{}
		for _, p := range sortedKeys(r.reads) {
			if oids[p] != "" {
				entries[p+"/"] = oids[p]
				observed = append(observed, p)
			}
		}
		if r.pkg != Load {
			for _, d := range sortedKeys(r.listings) {
				if oids[d] != "" { // a file named as a directory lists nothing
					continue
				}
				if entries[d+"/"] == "" {
					entries[d+"/"] = listingOID(d, oids)
				}
				observed = append(observed, d)
			}
		}
		for _, p := range observed {
			fmt.Fprintf(&profile, "%s/%s/:1.0,1.0 1 1\n", module, p)
		}
		records = append(records, linecov.Record{Package: r.pkg, Name: r.name, Elapsed: r.elapsed, Profile: []byte(profile.String())})
	}
	if len(entries) > 0 {
		all := make(map[string]string, len(oids)+len(entries))
		for p, oid := range oids {
			all[p] = oid
		}
		for p, oid := range entries {
			all[p] = oid
		}
		oids = all
	}
	ix, err := linecov.Build(module, commit, run.Runner, oids, records)
	if err != nil {
		return nil, err
	}
	ix.Language = "ruby" // its records lie inside one ordinary-order run (LPCV-V0-953)
	unordered := map[string]bool{}
	for _, o := range run.Outcomes {
		if !run.isolated || !o.Recorded {
			unordered[o.Package] = true
		}
	}
	for p := range unordered {
		ix.Unordered = append(ix.Unordered, p)
	}
	sort.Strings(ix.Unordered)
	return ix, nil
}

// RubySyntax returns the Sources.Check that asks the interpreter ruby, run
// with env, whether a source parses (`ruby -c`). The source is staged as a
// file rather than piped in: Ruby reads a script on stdin in the locale's
// encoding, US-ASCII when no UTF-8 locale is set, so any non-ASCII line would
// fail, while it reads a script file as UTF-8 unless the file's magic comment
// names another encoding, which is how the project itself loads the source
// (LPCV-V0-7605, V1-5789). Ruby runs in the caller's directory, where a version
// manager's shim picks the same Ruby the caller's version check saw. The error
// is Ruby's first line with the staged name replaced by path. The caller
// answers for ruby being the index's Ruby; an empty name, or one Ruby's
// launcher would read as an option, is refused.
func RubySyntax(ctx context.Context, ruby string, env []string) func(path string, src []byte) error {
	return func(path string, src []byte) error {
		if ruby == "" || strings.HasPrefix(ruby, "-") {
			return fmt.Errorf("no usable Ruby for the syntax check of %s: interpreter %q", path, ruby)
		}
		dir, err := os.MkdirTemp("", "corvint-ruby-syntax-")
		if err != nil {
			return fmt.Errorf("cannot stage %s for the syntax check: %v", path, err)
		}
		defer os.RemoveAll(dir)
		staged := filepath.Join(dir, "source.rb")
		if err := os.WriteFile(staged, src, 0o600); err != nil {
			return fmt.Errorf("cannot stage %s for the syntax check: %v", path, err)
		}
		cmd := exec.CommandContext(ctx, ruby, "-c", staged) //nolint:gosec // ruby is the caller's checked interpreter, never a shell or an option; staged is an absolute path this check created, not derived from the source or its path.
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if err == nil {
			return nil
		}
		message, _, _ := strings.Cut(strings.TrimSpace(strings.ReplaceAll(string(out), staged, path)), "\n")
		if message == "" {
			message = err.Error()
		}
		return fmt.Errorf("%s", message)
	}
}

// listingOID digests the tracked paths beneath dir with their blobs: what a
// listing of dir at the indexed commit could have seen.
func listingOID(dir string, oids map[string]string) string {
	prefix := dir + "/"
	if dir == "." {
		prefix = ""
	}
	var under []string
	for p := range oids {
		if strings.HasPrefix(p, prefix) {
			under = append(under, p)
		}
	}
	sort.Strings(under)
	h := sha256.New()
	for _, p := range under {
		fmt.Fprintf(h, "%s\x00%s\n", p, oids[p])
	}
	return hex.EncodeToString(h.Sum(nil))
}

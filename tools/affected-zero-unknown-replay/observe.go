// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/build"
	"go/parser"
	"go/token"
	"io"
	"maps"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Beamfall/corvint/internal/linecov"
	"github.com/Beamfall/corvint/internal/liveverify/mutate"
	"github.com/Beamfall/corvint/internal/procgroup"
)

const (
	// observeWorkers is how many test units run at once.
	observeWorkers = 4
	// observeUnitTimeout bounds one unit; go test's own limit is lower, so it
	// normally reports the timeout itself.
	observeUnitTimeout = 30 * time.Minute
	// mutantCap is the largest population SelectionPopulation accepts; it
	// refuses a larger one whole.
	mutantCap = 4096
	// recordFormat is raised when the meaning of a retained record changes. A
	// record of another format, or of none, is ignored and its work repeated,
	// and a receipt of one is refused. Format 1, which was not written down,
	// also kept builds and units that the host had cut off. Format 2 also took
	// a package the go command could not load for a compiler message.
	recordFormat = 3
)

// unitRecord is the result of one test unit in one phase. Uncovered says why
// the results may not be those of every test of the unit.
type unitRecord struct {
	Format     int           `json:"format"`
	Unit       string        `json:"unit"`
	Results    []observation `json:"results"`
	Failed     bool          `json:"failed"`
	Uncovered  string        `json:"uncovered,omitempty"`
	WallMillis int64         `json:"wallMillis"`
	// unsettled marks a record a repeated run may answer differently, because
	// the host and not the code ended the unit. It is never retained.
	unsettled bool
}

// population is the retained build verdict of each mutant of a merge. A mutant
// without one is unresolved.
type population struct {
	Format   int               `json:"format"`
	Verdicts map[string]string `json:"verdicts"`
}

const (
	verdictBuilds   = "builds"
	verdictBroken   = "broken"
	verdictExcluded = "excluded"
)

// candidate is one changed-line mutant: source replaces the file at path.
type candidate struct {
	id, path string
	line     int
	source   []byte
}

type reasoned struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// observationReport says what the receipt beside it does and does not cover.
type observationReport struct {
	Merge                string     `json:"merge"`
	Parent               string     `json:"parent"`
	ImplementationSHA256 string     `json:"implementationSha256"`
	GoUnits              int        `json:"goUnits"`
	ParentUnitsRun       int        `json:"parentUnitsRun"`
	MergeUnitsRun        int        `json:"mergeUnitsRun"`
	Mutants              int        `json:"mutants"`
	MutantsRun           int        `json:"mutantsRun"`
	UncoveredParent      []reasoned `json:"uncoveredParentUnits"`
	UncoveredMerge       []reasoned `json:"uncoveredMergeUnits"`
	Unmutated            []reasoned `json:"unmutatedFiles"`
	NotCompiling         []string   `json:"notCompilingMutants"`
	// Unresolved mutants were cut off by the host, so nothing is known of
	// them. A repeated run tries them again.
	Unresolved []reasoned `json:"unresolvedMutants"`
	// FailingAtMerge cannot show a mutant that breaks them. One the selection
	// does not run keeps the receipt incomplete.
	FailingAtMerge []observation `json:"failingAtMerge"`
	// SkippedAtMerge counts the tests this host skips.
	SkippedAtMerge int `json:"skippedAtMerge"`
	// Host is what the retained records depend on beside the revisions.
	Host hostKey `json:"host"`
	// MissesSoFar covers only units observed at both revisions. An empty list
	// is no safety result while the receipt is incomplete.
	MissesSoFar           []string `json:"missesSoFar"`
	ReceiptComplete       bool     `json:"receiptComplete"`
	ProjectedMergeSeconds int64    `json:"projectedMergeSeconds"`
	ListMerges            int      `json:"listMerges"`
	// ListMutants is scaled from the CountedMerges whose mutants are counted;
	// ListUnmutated changed files of those merges add no mutant to it.
	CountedMerges        int   `json:"countedMerges"`
	ListUnmutated        int   `json:"listUnmutatedFiles"`
	ListMutants          int   `json:"listMutants"`
	ProjectedListSeconds int64 `json:"projectedListSeconds"`
}

// hostKey names what changes the result of a unit or a mutant beside the
// merge. Its digest is part of the state directory's name, so records of
// another tool, toolchain or host are never reused.
type hostKey struct {
	Implementation string `json:"implementationSha256"`
	Tool           string `json:"replayToolSha256"`
	Go             string `json:"go"`
	Host           string `json:"host"`
}

// goSettings are the go env values that decide what a unit builds and runs.
var goSettings = []string{"GOVERSION", "GOOS", "GOARCH", "GOFLAGS", "GOEXPERIMENT", "GOTOOLCHAIN", "GOWORK", "CGO_ENABLED"}

func newHostKey(root, implementation string) (hostKey, error) {
	name, err := os.Executable()
	if err != nil {
		return hostKey{}, err
	}
	tool, err := os.ReadFile(name) //nolint:gosec // G304: this program's own file
	if err != nil {
		return hostKey{}, err
	}
	host, err := os.Hostname()
	if err != nil {
		return hostKey{}, err
	}
	command := exec.Command("go", append([]string{"env"}, goSettings...)...) //nolint:gosec // G204: a fixed tool and fixed setting names, no shell
	command.Dir = root
	settings, err := command.Output()
	if err != nil {
		return hostKey{}, fmt.Errorf("go env: %w", err)
	}
	values := strings.Split(strings.TrimSuffix(string(settings), "\n"), "\n")
	if len(values) != len(goSettings) {
		return hostKey{}, fmt.Errorf("go env printed %d values, want %d", len(values), len(goSettings))
	}
	for i := range values {
		values[i] = goSettings[i] + "=" + values[i]
	}
	return hostKey{Implementation: implementation, Tool: digest(tool), Go: strings.Join(values, " "), Host: host}, nil
}

func (k hostKey) digest() string {
	return digest([]byte(strings.Join([]string{k.Implementation, k.Tool, k.Go, k.Host}, "\x00")))
}

// observer runs the phases of one merge in one stable tree, so the Go build
// cache is reused, and retains one file per finished unit, so a later call
// continues where the budget ended (AZU-V0-10043).
type observer struct {
	// interrupt ends when the user stops the run.
	interrupt   context.Context
	tree, state string
	deadline    time.Time
}

func (o observer) context() context.Context {
	if o.interrupt == nil {
		return context.Background()
	}
	return o.interrupt
}

// expired reports whether nothing more may start.
func (o observer) expired() bool {
	return o.context().Err() != nil || !o.deadline.IsZero() && !time.Now().Before(o.deadline)
}

func (o observer) goCommand(args ...string) procgroup.Observation {
	tool, err := exec.LookPath("go")
	if err == nil {
		tool, err = filepath.Abs(tool)
	}
	if err != nil {
		return procgroup.Observation{Err: err}
	}
	// The process group is owned, so a unit that times out or is interrupted
	// leaves no child.
	return procgroup.Run(o.context(), procgroup.Spec{Argv: append([]string{tool}, args...), Dir: o.tree, Env: os.Environ(), Timeout: observeUnitTimeout, OutputLimit: 256 << 20})
}

// unfinished says why a command's exit status is not its own answer, or
// nothing when it is: it did not start, was stopped, was killed by a signal or
// lost output.
func unfinished(seen procgroup.Observation) string {
	switch {
	case seen.Err != nil:
		return seen.Err.Error()
	case seen.Cancelled:
		return "it was cancelled"
	case seen.TimedOut:
		return "it timed out"
	case seen.OutputOverflow:
		return "it printed too much"
	case seen.Signal != "":
		return "signal: " + seen.Signal
	case !seen.ExitObserved:
		return "its exit was not observed"
	}
	return ""
}

// hostFailure finds the text of an operating-system error that says the host,
// and not the code, ended a command.
var hostFailure = regexp.MustCompile(`(?i)no space left on device|disk quota exceeded|file too large|cannot allocate memory|out of memory|too many open files|resource temporarily unavailable|read-only file system|input/output error|stale file handle`)

// killedBySignal is the line go test prints for a test binary that something
// else ended. A crash of the binary itself reads otherwise.
var killedBySignal = regexp.MustCompile(`^(signal: (killed|terminated|interrupt|hangup|quit)\b|\*\*\* Test killed)`)

// testName is a line of go test -list that names a test go test runs.
// Benchmarks are listed too and do not run.
var testName = regexp.MustCompile(`^(Test|Example|Fuzz)\S*$`)

// runUnit runs every test of one Go package. The test cache is off: it does
// not see files that a child process of the test reads. With list set the
// outcomes are compared with the tests the package holds, because a binary
// that stops early leaves the rest without one.
//
// The record is unsettled when the host ended the unit, and, with list set,
// whenever a failed unit is uncovered. Without it a crash or go test's own
// timeout is a result: a mutant may cause both, and killers then names every
// test it cut off.
func (o observer) runUnit(unit string, list bool) unitRecord {
	start := time.Now()
	name := strings.TrimPrefix(unit, "go:")
	seen := o.goCommand("test", "-json", "-count=1", "-vet=off", name)
	ran := goResults(unit, seen.Stdout)
	record := unitRecord{Format: recordFormat, Unit: unit, Results: ran.results, WallMillis: time.Since(start).Milliseconds()}
	// A binary can also stop early with status 0.
	record.Failed = seen.ExitStatus != 0 || seen.Err != nil || len(ran.open) != 0 || len(ran.results) == 0
	cut := func(reason string) unitRecord {
		record.Results, record.Uncovered, record.unsettled = []observation{}, reason, true
		return record
	}
	if why := unfinished(seen); why != "" {
		return cut("test command did not finish: " + why)
	}
	if record.Failed && ran.host == "" {
		ran.host = hostFailure.FindString(string(seen.Stderr))
	}
	switch {
	case record.Failed && ran.host != "":
		return cut("the host ended it: " + ran.host)
	case ran.unbuilt && (list || ran.unloaded || compileError(o.tree, ran.build, "") == ""):
		// A mutant that builds can still break a package that uses it, and the
		// compiler then notices it.
		return cut("package failed without a test outcome: its test binary was not built")
	case !ran.ended && seen.ExitStatus != 0:
		// With status 0 the binary itself ended early, and its missing tests
		// show it.
		return cut("go test gave no package result")
	case len(ran.results) == 0 && seen.ExitStatus != 0:
		record.Uncovered = "package failed without a test outcome"
		record.unsettled = list
	case len(ran.results) == 0:
		record.Uncovered = "package has no test outcome on this host"
	case list:
		record.Uncovered = o.incomplete(name, ran.results, ran.open, seen.ExitStatus)
		record.unsettled = record.Uncovered != ""
	}
	return record
}

// incomplete says why results are not the outcomes of every test the package
// holds, or nothing when they are.
func (o observer) incomplete(name string, results []observation, open []string, status int) string {
	listed := o.goCommand("test", "-list", ".", "-vet=off", name)
	if why := unfinished(listed); why != "" || listed.ExitStatus != 0 {
		return fmt.Sprintf("its tests cannot be listed: status %d %s", listed.ExitStatus, why)
	}
	ended, failed := map[string]bool{}, false
	for _, r := range results {
		ended[r.Test] = true
		failed = failed || r.Outcome == "fail"
	}
	missing := slices.Clone(open)
	for _, line := range strings.Split(string(listed.Stdout), "\n") {
		if line = strings.TrimSuffix(line, "\r"); testName.MatchString(line) && !ended[line] {
			missing = append(missing, line)
		}
	}
	slices.Sort(missing)
	missing = slices.Compact(missing)
	switch {
	case len(missing) > 5:
		return fmt.Sprintf("%d tests have no outcome: %s and more", len(missing), strings.Join(missing[:5], ", "))
	case len(missing) != 0:
		return "tests without an outcome: " + strings.Join(missing, ", ")
	case status != 0 && !failed:
		return "package failed although no test did"
	}
	return ""
}

// goRun is what go test -json printed for one package.
type goRun struct {
	// results hold the terminal outcome of each top-level test, and open the
	// tests that started and have none.
	results []observation
	open    []string
	// ended reports a terminal package event, and unbuilt that the package's
	// test binary was not built. It is unloaded when the go command never came
	// to compile it.
	ended, unbuilt, unloaded bool
	// build is the output of the package's build.
	build []byte
	// host is the sign that the host ended the package or a test that did not
	// pass, or nothing.
	host string
}

// goResults reads go test -json output. Lines that are not events are build
// output.
func goResults(unit string, output []byte) goRun {
	ran := goRun{results: []observation{}}
	// The signs are kept by test, "" for the package, until the test ends well.
	started, hosts, signals := map[string]bool{}, map[string]string{}, map[string]string{}
	lines := bufio.NewScanner(bytes.NewReader(output))
	lines.Buffer(nil, len(output)+1)
	for lines.Scan() {
		var event struct{ Action, Test, Output, FailedBuild string }
		if json.Unmarshal(lines.Bytes(), &event) != nil {
			if sign := hostFailure.FindString(lines.Text()); sign != "" {
				hosts[""] = sign
			}
			continue
		}
		if event.Action == "build-output" {
			ran.build = append(ran.build, event.Output...)
		}
		ran.unloaded = ran.unloaded || event.Test == "" && strings.HasSuffix(event.Output, " [setup failed]\n")
		ran.unbuilt = ran.unbuilt || ran.unloaded || event.FailedBuild != "" || event.Action == "build-fail" ||
			event.Test == "" && strings.HasSuffix(event.Output, " [build failed]\n")
		if sign := hostFailure.FindString(event.Output); sign != "" {
			hosts[event.Test] = sign
		}
		if killedBySignal.MatchString(event.Output) {
			signals[event.Test] = strings.TrimSpace(event.Output)
		}
		switch event.Action {
		case "run":
			if !strings.Contains(event.Test, "/") {
				started[event.Test] = true
			}
		case "pass", "fail", "skip":
			if event.Test == "" {
				ran.ended = true
				continue
			}
			// A test that ended printed the line itself.
			delete(signals, event.Test)
			if event.Action != "fail" {
				delete(hosts, event.Test)
			}
			if !strings.Contains(event.Test, "/") {
				delete(started, event.Test)
				ran.results = append(ran.results, observation{Unit: unit, Test: event.Test, Outcome: event.Action})
			}
		}
	}
	sort.Slice(ran.results, func(i, j int) bool { return ran.results[i].Test < ran.results[j].Test })
	ran.open = slices.Sorted(maps.Keys(started))
	for _, signs := range []map[string]string{signals, hosts} {
		for _, test := range slices.Sorted(maps.Keys(signs)) {
			if ran.host == "" {
				ran.host = signs[test]
			}
		}
	}
	return ran
}

func (o observer) recordPath(phase, unit string) string {
	return filepath.Join(o.state, phase, digest([]byte(unit))+".json")
}

func readJSON(file string, into any) (bool, error) {
	body, err := os.ReadFile(file) //nolint:gosec // G304: a receipt below the caller's --out directory
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal(body, into)
}

func writeJSON(file string, value any) error {
	body, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		return err
	}
	// A rename keeps an interrupted write from looking like a finished unit.
	if err := os.WriteFile(file+".tmp", append(body, '\n'), 0600); err != nil {
		return err
	}
	return os.Rename(file+".tmp", file)
}

func (o observer) finished(phase string, units []string) (map[string]unitRecord, error) {
	out := map[string]unitRecord{}
	for _, unit := range units {
		var record unitRecord
		found, err := readJSON(o.recordPath(phase, unit), &record)
		if err != nil {
			return nil, err
		}
		if found && record.Format == recordFormat {
			out[unit] = record
		}
	}
	return out, nil
}

// checkout puts the tree at exactly rev, without files an earlier unit left.
func (o observer) checkout(rev string) error {
	if _, err := git(o.tree, "checkout", "--quiet", "--detach", "--force", rev); err != nil {
		return err
	}
	_, err := git(o.tree, "clean", "-ffdxq")
	return err
}

// phase runs the units that have no retained record, starting none after the
// deadline and waiting for those already started, and returns every record.
// It retains the settled ones, so a repeated run tries the others again.
func (o observer) phase(name, rev string, units []string, change *candidate) (map[string]unitRecord, error) {
	done, err := o.finished(name, units)
	if err != nil || len(done) == len(units) || o.expired() {
		return done, err
	}
	if err := o.checkout(rev); err != nil {
		return nil, err
	}
	if change != nil {
		if err := os.WriteFile(filepath.Join(o.tree, filepath.FromSlash(change.path)), change.source, 0600); err != nil {
			return nil, err
		}
	}
	work := make(chan string)
	var workers sync.WaitGroup
	var mu sync.Mutex
	for range observeWorkers {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for unit := range work {
				record := o.runUnit(unit, change == nil)
				if o.context().Err() != nil {
					continue // cut off, so it is no result
				}
				var writeErr error
				if !record.unsettled {
					writeErr = writeJSON(o.recordPath(name, unit), record)
				}
				mu.Lock()
				done[unit] = record
				err = errors.Join(err, writeErr)
				mu.Unlock()
			}
		}()
	}
	for _, unit := range units {
		mu.Lock()
		_, recorded := done[unit]
		mu.Unlock()
		if recorded {
			continue
		}
		if o.expired() {
			break
		}
		work <- unit
	}
	close(work)
	workers.Wait()
	return done, errors.Join(err, o.context().Err())
}

// candidates derives the mutants of a merge's added Go lines, and names each
// changed file whose change they cannot represent.
func candidates(root, parent, ref string) ([]candidate, []reasoned, error) {
	diff, err := sourceDiff(root, parent, ref)
	if err != nil {
		return nil, nil, err
	}
	names, err := git(root, "diff", "--no-ext-diff", "--no-renames", "--name-only", "-z", parent, ref)
	if err != nil {
		return nil, nil, err
	}
	lines := changedLines(diff)
	found, unmutated := []candidate{}, []reasoned{}
	for _, name := range strings.Split(strings.Trim(names, "\x00"), "\x00") {
		skip := func(reason string) { unmutated = append(unmutated, reasoned{Name: name, Reason: reason}) }
		switch {
		case name == "", strings.HasSuffix(name, "_test.go"):
			continue
		case !strings.HasSuffix(name, ".go"):
			skip("no mutation operators for this file type")
			continue
		case slices.Contains(strings.Split(path.Dir(name), "/"), "testdata"):
			skip("test data")
			continue
		case len(lines["merge:"+name]) == 0:
			skip("no added line to mutate")
			continue
		}
		source, err := exec.Command("git", "-C", root, "show", ref+":"+name).Output() //nolint:gosec // G204: a fixed tool, a commit and a path git listed, no shell
		if err != nil {
			return nil, nil, fmt.Errorf("git show %s:%s: %w", ref, name, err)
		}
		population, err := mutate.SelectionPopulation(source, mutantCap)
		if err != nil {
			skip("mutants not derived: " + err.Error())
			continue
		}
		for i, m := range population {
			if lines["merge:"+name][m.Line] {
				found = append(found, candidate{id: fmt.Sprintf("%s:%d:%s:%s:%d", name, m.Line, m.Class, m.Operator, i), path: name, line: m.Line, source: m.Source})
			}
		}
	}
	return found, unmutated, nil
}

// mutantCount is the retained count of one merge's candidate mutants.
type mutantCount struct {
	Mutants   int `json:"mutants"`
	Unmutated int `json:"unmutatedFiles"`
}

// countMutants counts the candidates of each merge once. Deriving them is slow
// for large files, so it runs in parallel, ends with the budget and keeps each
// finished count in dir. It always counts first, the merge being observed.
func (o observer) countMutants(root, dir, first string, refs []string) (map[string]mutantCount, error) {
	counts := map[string]mutantCount{}
	work := make(chan string)
	var workers sync.WaitGroup
	var mu sync.Mutex
	var failure error
	count := func(ref string) error {
		var counted mutantCount
		file := filepath.Join(dir, ref+".json")
		found, err := readJSON(file, &counted)
		if err != nil {
			return err
		}
		if !found {
			if ref != first && o.expired() {
				return nil
			}
			parent, err := git(root, "rev-parse", ref+"^1")
			if err != nil {
				return err
			}
			mutants, unmutated, err := candidates(root, parent, ref)
			if err != nil {
				return err
			}
			counted = mutantCount{Mutants: len(mutants), Unmutated: len(unmutated)}
			if err := writeJSON(file, counted); err != nil {
				return err
			}
		}
		mu.Lock()
		counts[ref] = counted
		mu.Unlock()
		return nil
	}
	for range observeWorkers {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for ref := range work {
				if err := count(ref); err != nil {
					mu.Lock()
					failure = errors.Join(failure, err)
					mu.Unlock()
				}
			}
		}()
	}
	for _, ref := range refs {
		work <- ref
	}
	close(work)
	workers.Wait()
	return counts, failure
}

// diagnostic is a message at a position of a source file.
var diagnostic = regexp.MustCompile(`^(?:\./)?([^:\s][^:]*\.go):([0-9]+)(?::[0-9]+)?: (.+)$`)

// unusedImport is the one message at an import declaration that only the
// compiler prints.
var unusedImport = regexp.MustCompile(`^"[^"]+" imported (as \S+ )?and not used$`)

// compileError returns the compiler's first message for the file changed, when
// output proves that the compiler refused that file's package. Without changed
// it takes the refusal of any package of the module in tree.
//
// The go command prints its own errors in the same form: a package it cannot
// load is reported at a file's import declaration. So a message counts only
// under the header of its file's package and below the file's imports, which
// no mutant touches. Any other text proves nothing about the source.
func compileError(tree string, output []byte, changed string) string {
	module, err := linecov.ModulePath(tree)
	if err != nil {
		return ""
	}
	first, refused, open := "", "", false
	imports := map[string]int{}
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if header, found := strings.CutPrefix(line, "# "); found {
			refused, open = header, false
			continue
		}
		if strings.HasPrefix(line, "go: downloading ") || line == "too many errors" {
			continue
		}
		if hostFailure.MatchString(line) || strings.Contains(line, "could not import") || strings.Contains(line, "internal compiler error") {
			return ""
		}
		if open && strings.HasPrefix(line, "\t") {
			continue // the message above goes on
		}
		found := diagnostic.FindStringSubmatch(line)
		// The compiler reports a source file it cannot read as I/O error.
		if found == nil || strings.HasPrefix(found[3], "I/O error: ") {
			return ""
		}
		file := path.Clean(found[1])
		if !heads(refused, module, path.Dir(file)) || changed != "" && path.Dir(file) != path.Dir(changed) {
			return ""
		}
		if _, known := imports[file]; !known {
			if imports[file], err = importsEnd(filepath.Join(tree, filepath.FromSlash(file))); err != nil {
				return ""
			}
		}
		at, err := strconv.Atoi(found[2])
		if err != nil {
			return ""
		}
		open = true
		if at <= imports[file] {
			if !unusedImport.MatchString(found[3]) {
				return ""
			}
			continue // it proves nothing by itself
		}
		if first == "" && (changed == "" || file == changed) {
			first = found[3]
		}
	}
	return first
}

// heads reports whether header is the one the go command prints above compiler
// messages for the package in dir, a slash path below the root of module. A
// package built for a test names that test's binary too.
func heads(header, module, dir string) bool {
	name, binary, tested := strings.Cut(header, " ")
	if tested && !(strings.HasPrefix(binary, "[") && strings.HasSuffix(binary, ".test]")) {
		return false
	}
	want := path.Join(module, dir)
	return name == want || tested && name == want+"_test"
}

// importsEnd is the last line of a Go file's import declarations, or of its
// package clause. A file that uses cgo has none: cgo reports what the C
// compiler lacks at any line.
func importsEnd(file string) (int, error) {
	set := token.NewFileSet()
	parsed, err := parser.ParseFile(set, file, nil, parser.ImportsOnly)
	if err != nil {
		return 0, err
	}
	end := parsed.Name.End()
	for _, declared := range parsed.Decls {
		end = declared.End()
	}
	for _, imported := range parsed.Imports {
		if imported.Path.Value == `"C"` {
			return 0, errors.New("the file uses cgo")
		}
	}
	return set.PositionFor(end, false).Line, nil
}

// compiled is what is known of the mutants of one merge.
type compiled struct {
	// kept build, and broken do not: the compiler refuses their source.
	kept   []candidate
	broken []string
	// excluded are files this host's build leaves out: no test here can notice
	// their mutants.
	excluded []reasoned
	// unresolved mutants failed to build for another reason.
	unresolved []reasoned
}

// compiling builds each mutant that has no retained verdict. Only a build that
// ended by itself gives one: it succeeded, or the compiler refused the source.
func (o observer) compiling(ref string, all []candidate) (compiled, error) {
	var out compiled
	var known population
	file := filepath.Join(o.state, "population.json")
	if _, err := readJSON(file, &known); err != nil {
		return compiled{}, err
	}
	if known.Format != recordFormat || known.Verdicts == nil {
		known = population{Format: recordFormat, Verdicts: map[string]string{}}
	}
	left := map[string]bool{}
	for _, m := range all {
		verdict, why := known.Verdicts[m.id], ""
		if verdict != verdictBuilds && verdict != verdictBroken && verdict != verdictExcluded {
			if o.expired() {
				return compiled{}, errBudget
			}
			var err error
			if verdict, why, err = o.buildMutant(ref, m); err != nil {
				return compiled{}, err
			}
			if verdict != "" {
				known.Verdicts[m.id] = verdict
				if err := writeJSON(file, known); err != nil {
					return compiled{}, err
				}
			}
		}
		switch verdict {
		case verdictBuilds:
			out.kept = append(out.kept, m)
		case verdictBroken:
			out.broken = append(out.broken, m.id)
		case verdictExcluded:
			if !left[m.path] {
				left[m.path] = true
				out.excluded = append(out.excluded, reasoned{Name: m.path, Reason: "not part of this host's build"})
			}
		default:
			out.unresolved = append(out.unresolved, reasoned{Name: m.id, Reason: why})
		}
	}
	return out, nil
}

// buildMutant returns m's verdict, or none and the reason the build gave none.
// An interrupt is an error.
func (o observer) buildMutant(ref string, m candidate) (verdict, why string, err error) {
	if err := o.checkout(ref); err != nil {
		return "", "", err
	}
	target := filepath.Join(o.tree, filepath.FromSlash(m.path))
	built, err := build.Default.MatchFile(filepath.Dir(target), filepath.Base(target))
	if err != nil {
		return "", "", err
	}
	if !built {
		return verdictExcluded, "", nil
	}
	if err := os.WriteFile(target, m.source, 0600); err != nil {
		return "", "", err
	}
	seen := o.goCommand("build", "-o", os.DevNull, "./"+path.Dir(m.path))
	if err := o.context().Err(); err != nil {
		return "", "", err
	}
	if why := unfinished(seen); why != "" {
		return "", "build did not finish: " + why, nil
	}
	if seen.ExitStatus == 0 {
		return verdictBuilds, "", nil
	}
	if compileError(o.tree, seen.Stderr, m.path) != "" {
		return verdictBroken, "", nil
	}
	said := strings.Join(strings.Fields(string(seen.Stderr)), " ")
	if len(said) > 300 {
		said = strings.ToValidUTF8(said[:300], "")
	}
	return "", fmt.Sprintf("build failed with status %d and no proven compile error: %s", seen.ExitStatus, said), nil
}

var errBudget = errors.New("budget ended")

// killers lists the tests of a failed unit that did not fail at the merge
// and that failed, or gave no outcome, under the mutant. A test cut off by a
// crash counts, so an unselected one is reported and never overlooked.
func killers(clean, mutated unitRecord) []observation {
	out := []observation{}
	if !mutated.Failed {
		return out
	}
	outcome := map[string]string{}
	for _, r := range mutated.Results {
		outcome[r.Test] = r.Outcome
	}
	for _, r := range clean.Results {
		if now, present := outcome[r.Test]; r.Outcome != "fail" && (!present || now == "fail") {
			out = append(out, observation{Unit: r.Unit, Test: r.Test, Outcome: "fail"})
		}
	}
	return out
}

// cutOff reports whether a test with an outcome at the merge has none under the
// mutant, which a binary that ends early with status 0 also causes.
func cutOff(clean, mutated unitRecord) bool {
	ended := map[string]bool{}
	for _, r := range mutated.Results {
		ended[r.Test] = true
	}
	return slices.ContainsFunc(clean.Results, func(r observation) bool { return !ended[r.Test] })
}

// settled counts the records that answer for their unit.
func settled(records map[string]unitRecord) int {
	count := 0
	for _, record := range records {
		if !record.unsettled {
			count++
		}
	}
	return count
}

func assembleSuite(rev string, inventory []string, records map[string]unitRecord) (suite, []reasoned) {
	out := suite{Revision: rev, Inventory: inventory, Results: []observation{}}
	uncovered := []reasoned{}
	for _, unit := range inventory {
		record, run := records[unit]
		switch {
		case run && record.Uncovered == "":
			out.Results = append(out.Results, record.Results...)
		case run:
			uncovered = append(uncovered, reasoned{Name: unit, Reason: record.Uncovered})
		case strings.HasPrefix(unit, "go:"):
			uncovered = append(uncovered, reasoned{Name: unit, Reason: "not run yet"})
		default:
			uncovered = append(uncovered, reasoned{Name: unit, Reason: "only Go units have a runner here"})
		}
	}
	out.Complete = len(uncovered) == 0
	return out, uncovered
}

// suiteMillis projects one whole pass over units from the finished records.
func suiteMillis(records map[string]unitRecord, units int) int64 {
	if len(records) == 0 {
		return 0
	}
	total := int64(0)
	for _, record := range records {
		total += record.WallMillis
	}
	return total * int64(units) / int64(len(records)) / observeWorkers
}

func goUnits(inventory []string) []string {
	return slices.DeleteFunc(slices.Clone(inventory), func(unit string) bool { return !strings.HasPrefix(unit, "go:") })
}

// observe produces the safety receipt of one listed merge and prints the
// projected time for it and for the whole list. It returns an error unless
// the receipt is complete and shows no miss.
func observe(root, binary, list, through, ref, out string, budget time.Duration, w io.Writer) error {
	started := time.Now()
	binary, err := filepath.Abs(binary)
	if err != nil {
		return err
	}
	implementation, err := os.ReadFile(binary) //nolint:gosec // G304: the caller's own --binary path, only read
	if err != nil {
		return err
	}
	frozen, err := os.ReadFile(list) //nolint:gosec // G304: the caller's own list path, only read
	if err != nil {
		return err
	}
	refs := strings.Fields(string(frozen))
	if !validFrozenPrefix(refs) {
		return errors.New("frozen merge list must start with the contractual eight full SHAs")
	}
	refs, _, _, err = replayMerges(root, refs, through)
	if err != nil {
		return err
	}
	if !slices.Contains(refs, ref) {
		return fmt.Errorf("not a full SHA of the merge list through %s: %s", through, ref)
	}
	rootAbs, err := prepareOut(root, out)
	if err != nil {
		return err
	}
	outAbs, err := filepath.Abs(out)
	if err != nil {
		return err
	}
	return observeMerge(rootAbs, binary, digest(implementation), ref, outAbs, refs, started, budget, w)
}

func observeMerge(root, binary, implementation, ref, out string, refs []string, started time.Time, budget time.Duration, w io.Writer) (err error) {
	interrupt, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	defer func() {
		if interrupt.Err() != nil {
			err = errors.New("interrupted; repeat the command to continue")
		}
	}()
	host, err := newHostKey(root, implementation)
	if err != nil {
		return err
	}
	// Records of another merge or host key are never reused.
	state := filepath.Join(out, "observe", ref+"-"+host.digest()[:12])
	o := observer{interrupt: interrupt, tree: filepath.Join(state, "tree"), state: state}
	if budget > 0 {
		o.deadline = started.Add(budget)
	}
	if err := os.MkdirAll(state, 0700); err != nil { //nolint:gosec // G703: a fixed name below the caller's --out directory
		return err
	}
	// The receipts and the mutant counts are shared by every merge of out.
	release, err := lockObserve(filepath.Join(out, "observe", "lock"))
	if err != nil {
		return err
	}
	defer release()
	if _, err := os.Stat(filepath.Join(state, "cloned")); err != nil { //nolint:gosec // G703: a fixed name below the caller's --out directory
		// Without the marker an earlier clone was cut off.
		if err := os.RemoveAll(o.tree); err != nil {
			return err
		}
		if err := cloneSnapshot(root, root, o.tree); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(state, "cloned"), nil, 0600); err != nil { //nolint:gosec // G703: a fixed name below the caller's --out directory
			return err
		}
	}
	parent, err := git(root, "rev-parse", ref+"^1")
	if err != nil {
		return err
	}
	planAt := func(rev string) (plan, error) {
		if err := o.checkout(rev); err != nil {
			return plan{}, err
		}
		p, _, err := readPlan(binary, o.tree, parent)
		return p, err
	}
	before, err := planAt(parent)
	if err != nil {
		return err
	}
	after, err := planAt(ref)
	if err != nil {
		return err
	}
	chosen, err := runFilters(after)
	if err != nil {
		return err
	}
	counts, err := o.countMutants(root, filepath.Join(out, "observe", "mutant-counts", host.Tool[:12]), ref, refs)
	if err != nil {
		return err
	}
	parentGo, mergeGo := goUnits(units(before)), goUnits(units(after))
	parentRecords, err := o.phase("parent", parent, parentGo, nil)
	if err != nil {
		return err
	}
	mergeRecords, err := o.phase("merge", ref, mergeGo, nil)
	if err != nil {
		return err
	}
	all, unmutated, err := candidates(root, parent, ref)
	if err != nil {
		return err
	}
	built, err := o.compiling(ref, all)
	populated := err == nil
	if err != nil && !errors.Is(err, errBudget) {
		return err
	}
	mutants := built.kept
	if !populated {
		mutants = all
	}
	unmutated = append(unmutated, built.excluded...)
	total := len(mutants) + len(built.unresolved)

	receipt := safetyReceipt{Format: recordFormat, Merge: ref, Parent: parent, Mutants: []mutant{}}
	result := observationReport{Merge: ref, Parent: parent, ImplementationSHA256: implementation, GoUnits: len(mergeGo), ParentUnitsRun: settled(parentRecords), MergeUnitsRun: settled(mergeRecords), Mutants: total, Unmutated: unmutated, NotCompiling: append([]string{}, built.broken...), Unresolved: append([]reasoned{}, built.unresolved...), ListMerges: len(refs), FailingAtMerge: []observation{}, Host: host}
	receipt.ParentSuite, result.UncoveredParent = assembleSuite(parent, units(before), parentRecords)
	receipt.MergeSuite, result.UncoveredMerge = assembleSuite(ref, units(after), mergeRecords)

	// A mutant's killers are judged against the merge suite, so that suite
	// comes first.
	if populated && len(mergeRecords) == len(mergeGo) {
		for i := range mutants {
			m := &mutants[i]
			records, err := o.phase("mutant-"+digest([]byte(m.id))[:16], ref, mergeGo, m)
			if err != nil {
				return err
			}
			entry := mutant{ID: m.id, Side: "merge", Path: m.path, Line: m.line, KilledBy: []observation{}}
			for _, unit := range mergeGo {
				record, run := records[unit]
				switch {
				case !run:
				case record.unsettled:
					// Its failure is the host's and names no killer.
					result.Unresolved = append(result.Unresolved, reasoned{Name: m.id, Reason: unit + ": " + record.Uncovered})
				default:
					record.Failed = record.Failed || cutOff(mergeRecords[unit], record)
					entry.KilledBy = append(entry.KilledBy, killers(mergeRecords[unit], record)...)
				}
			}
			answered := settled(records)
			if answered > 0 {
				receipt.Mutants = append(receipt.Mutants, entry)
			}
			if answered == len(mergeGo) {
				result.MutantsRun++
			}
		}
	}
	hidden := false
	for _, r := range receipt.MergeSuite.Results {
		switch r.Outcome {
		case "fail":
			result.FailingAtMerge = append(result.FailingAtMerge, r)
			hidden = hidden || !runs(chosen, r.Unit, r.Test)
		case "skip":
			result.SkippedAtMerge++
		}
	}
	receipt.MutationComplete = populated && total > 0 && result.MutantsRun == total && len(unmutated) == 0 && !hidden
	result.ReceiptComplete = receipt.ParentSuite.Complete && receipt.MergeSuite.Complete && receipt.MutationComplete
	result.MissesSoFar = observedMisses(receipt, units(before), parentRecords, chosen)

	pass := suiteMillis(mergeRecords, len(mergeGo))
	parentPass := suiteMillis(parentRecords, len(parentGo))
	if pass == 0 {
		pass = parentPass
	}
	result.ProjectedMergeSeconds = (parentPass + pass*int64(1+len(mutants))) / 1000
	for _, counted := range counts {
		result.ListMutants += counted.Mutants
		result.ListUnmutated += counted.Unmutated
	}
	result.CountedMerges = len(counts)
	result.ListMutants = result.ListMutants * len(refs) / len(counts)
	result.ProjectedListSeconds = pass * int64(2*len(refs)+result.ListMutants) / 1000

	if err := interrupt.Err(); err != nil {
		return err
	}
	receipts := filepath.Join(out, "safety")
	if err := writeJSON(filepath.Join(receipts, ref+".json"), receipt); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(receipts, ref+".observation.json"), result); err != nil {
		return err
	}
	fmt.Fprintf(w, "observe=%s parentUnits=%d/%d mergeUnits=%d/%d mutants=%d/%d misses=%d receiptComplete=%t\n", ref, result.ParentUnitsRun, len(parentGo), result.MergeUnitsRun, len(mergeGo), result.MutantsRun, total, len(result.MissesSoFar), result.ReceiptComplete)
	fmt.Fprintf(w, "projected merge=%s list=%s (merges=%d, mutants about %d from %d counted merges, %d changed files without mutants, %d units at once)\n", time.Duration(result.ProjectedMergeSeconds)*time.Second, time.Duration(result.ProjectedListSeconds)*time.Second, len(refs), result.ListMutants, result.CountedMerges, result.ListUnmutated, observeWorkers)
	switch {
	case len(result.MissesSoFar) > 0:
		return fmt.Errorf("UNSAFE_DROP: %d tests the selection does not run; see %s", len(result.MissesSoFar), filepath.Join(receipts, ref+".observation.json"))
	case !result.ReceiptComplete:
		return fmt.Errorf("NOT_PRODUCED: the receipt is incomplete; see %s", filepath.Join(receipts, ref+".observation.json"))
	}
	return nil
}

// observedMisses applies the comparator's rule to what has been observed. A
// unit of the parent inventory without a parent result has no outcome to
// compare yet, so its outcomes are left out.
func observedMisses(receipt safetyReceipt, parentInventory []string, parentRecords map[string]unitRecord, chosen map[string][]*regexp.Regexp) []string {
	old := map[string]string{}
	for _, r := range receipt.ParentSuite.Results {
		old[r.Unit+"\x00"+r.Test] = r.Outcome
	}
	receipt.MergeSuite.Results = slices.DeleteFunc(slices.Clone(receipt.MergeSuite.Results), func(r observation) bool {
		record, run := parentRecords[r.Unit]
		return slices.Contains(parentInventory, r.Unit) && (!run || record.Uncovered != "")
	})
	return misses(old, receipt, chosen)
}

// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/typescript"
	"github.com/Beamfall/corvint/internal/testid"
)

// maxReport bounds one runner report.
const maxReport = 64 << 20

// runForReport runs argv in root and returns the report it wrote and its exit
// status, 0 or 1. Everything else is an error: the harness stopped the run,
// the command did not start, it exited with another status (a crash, a usage
// error or a failure status the project configures), or it wrote no report.
// With another status, reported says whether the report shows that a test ran:
// the outcomes it lacks are then lost, not absent.
func runForReport(ctx context.Context, runner, root string, timeout time.Duration, report string, argv []string, reported func([]byte) bool) ([]byte, int, error) {
	out, err := command(ctx, root, timeout, argv...)
	if stopped(ctx, err) {
		return nil, 0, fmt.Errorf("%s stopped by the harness: %w", runner, err)
	}
	exit := 0
	var exitErr *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exitErr):
		exit = exitErr.ExitCode()
	default:
		return nil, 0, fmt.Errorf("%s did not run: %w", runner, err)
	}
	data, err := readReport(report)
	if exit != 0 && exit != 1 {
		status := fmt.Errorf("%s exited %d, which is not a test outcome: %s", runner, exit, tail(out))
		if errors.Is(err, errLostOutcomes) || err == nil && reported(data) {
			return nil, 0, lostOutcomes("%w", status)
		}
		return nil, 0, status
	}
	if err != nil {
		return nil, 0, fmt.Errorf("%s exited %d and wrote no readable report: %w: %s", runner, exit, err, tail(out))
	}
	return data, exit, nil
}

// readReport reads the report a runner wrote. One that is there but passes the
// bound or cannot be read holds outcomes the harness does not know.
func readReport(report string) ([]byte, error) {
	data, err := boundedRead(report, maxReport)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, lostOutcomes("%w", err)
	}
	return data, err
}

// rubyReported reports whether an RSpec or Minitest report shows that a test
// ran. A report that is not whole cannot say that none did, nor can one with an
// error outside the examples: RSpec then runs none of them.
func rubyReported(data []byte) bool {
	var report struct {
		Examples []json.RawMessage `json:"examples"` // RSpec
		Tests    []json.RawMessage `json:"tests"`    // Minitest
		Summary  struct {
			Outside int `json:"errors_outside_of_examples_count"`
		} `json:"summary"`
	}
	if err := json.Unmarshal(data, &report); err != nil {
		return len(data) != 0
	}
	return len(report.Examples)+len(report.Tests)+report.Summary.Outside != 0
}

// checkExit refuses an exit status the reported outcomes do not explain, such
// as an unhandled error outside every test, or a wrapper that hides failures.
func checkExit(runner string, exit int, failing bool) error {
	switch {
	case exit != 0 && !failing:
		return fmt.Errorf("%s exited %d with no failing test", runner, exit)
	case exit == 0 && failing:
		return lostOutcomes("%s exited 0 with a failing test", runner)
	}
	return nil
}

// checkRan returns result, or refuses a run that reported nothing, or nothing for a selected
// unit or a selected test, so a test that did not run is never read as one
// that did not fail.
func checkRan(runner string, entries []planEntry, result RunResult) (RunResult, error) {
	if len(result) == 0 {
		return nil, fmt.Errorf("%s reported no test", runner)
	}
	units := map[string]bool{}
	for id := range result {
		units[testUnit(id)] = true
	}
	for _, e := range entries {
		if !units[e.Unit] {
			return nil, fmt.Errorf("%s reported no result for selected unit %s", runner, e.Unit)
		}
		for _, name := range e.Run {
			if _, ok := result[e.Unit+"#"+name]; !ok {
				return nil, fmt.Errorf("%s reported no result for selected test %s#%s", runner, e.Unit, name)
			}
		}
	}
	return result, nil
}

// unitFile is the test file of a unit of runner: the canonical file-level ID
// `<runner>:<file>` planEntries writes. A path holding `#` cannot be told from
// the test name in `UNIT#NAME`, so it is refused.
func unitFile(runner, unit string) (testid.ID, error) {
	id, err := testid.Parse(unit)
	if err != nil || id.Runner != runner || !id.IsFileLevel() || strings.Contains(unit, "#") ||
		(runner == testid.RSpec || runner == testid.Minitest) && path.Ext(id.File) != ".rb" {
		return testid.ID{}, fmt.Errorf("%s adapter cannot run unit %q", runner, unit)
	}
	return id, nil
}

// unitsOf returns the units of runner's test files in root, keyed by file. The
// language plugin of `corvint affected` names the files; the unit is the
// canonical ID planEntries makes of the plugin's own.
func unitsOf(ctx context.Context, language affected.Language, root, runner string) (map[string]string, error) {
	observed, err := language.Units(ctx, root)
	if err != nil {
		return nil, fmt.Errorf("list %s test files: %w", language.Name(), err)
	}
	units := map[string]string{}
	for _, unit := range observed.Units {
		if owner, ok := testid.UnitRunner(unit.ID); !ok || owner != runner || len(unit.Tests) == 0 {
			continue
		}
		id, ok := testid.FromUnit(unit.ID, nil)
		if !ok {
			return nil, fmt.Errorf("the planner's %s unit %q names no test file", runner, unit.ID)
		}
		units[id.File] = id.String()
	}
	return units, nil
}

// unattributed refuses a measurement in which runner ran tests of a file whose
// runner Corvint could not name (`typescript:unknown:<file>`). The plan cannot
// select such a file for this runner, so its tests would be lost or read as
// misses, when the defect is the planner's attribution (FIH-V1-006). The files
// come from the plan and from the planner's own listing of root.
func unattributed(ctx context.Context, root, runner string, r receipt, runs []RunResult) error {
	if runner != testid.Vitest && runner != testid.Jest && runner != testid.Playwright {
		return nil
	}
	observed, err := typescript.New().Units(ctx, root)
	if err != nil {
		return fmt.Errorf("list typescript test files: %w", err)
	}
	var units []string
	for _, unit := range observed.Units {
		units = append(units, unit.ID)
	}
	for _, s := range r.Plan.Selected {
		units = append(units, s.UnitID)
	}
	ran := map[string]bool{}
	for _, run := range runs {
		for id := range run {
			ran[testUnit(id)] = true
		}
	}
	var unnamed []string
	for _, unit := range units {
		file, ok := strings.CutPrefix(unit, unknownRunnerUnit)
		if !ok {
			continue
		}
		id, err := testid.New(runner, file)
		if err != nil {
			return fmt.Errorf("unit %q: %w", unit, err)
		}
		if ran[id.String()] {
			unnamed = append(unnamed, unit)
		}
	}
	return unknownRunnerError(runner, unnamed)
}

const unknownRunnerUnit = "typescript:" + testid.UnknownRunner + ":"

// unknownRunnerError names every one of units, or is nil when there are none.
func unknownRunnerError(runner string, units []string) error {
	if len(units) == 0 {
		return nil
	}
	slices.Sort(units)
	return fmt.Errorf("planner defect: Corvint does not know which runner runs these test files, in a %s measurement: %s",
		runner, strings.Join(slices.Compact(units), ", "))
}

// namedTestFiles returns the files of root whose path names them test files of
// runner. It reads no runner configuration, so it is a superset by convention.
func namedTestFiles(root, runner string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if name != root && slices.Contains([]string{".git", "node_modules", "vendor"}, entry.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, name)
		if err != nil {
			return err
		}
		if _, test := ownedByRunner(runner, filepath.ToSlash(rel)); test {
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	return files, err
}

// unlistedTests refuses a whole run whose suite is the planner's own list when
// the tree holds a file named like a test that the list leaves out: such a file
// could never show as a miss (FIH-V1-006).
func unlistedTests(root, runner string, listed map[string]string, scope []string) error {
	files, err := namedTestFiles(root, runner)
	if err != nil {
		return err
	}
	files = slices.DeleteFunc(files, func(file string) bool {
		_, known := listed[file]
		return known || !inScope(scope, file)
	})
	if len(files) == 0 {
		return nil
	}
	slices.Sort(files)
	return lostOutcomes("%s: the planner lists no test in %s; leave out a file that holds none with --%s-scope '!PATH'", runner, strings.Join(files, ", "), runner)
}

// sortedUnits is the distinct values of units, sorted.
func sortedUnits(units map[string]string) []string {
	out := make([]string, 0, len(units))
	for _, unit := range units {
		out = append(out, unit)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// inScope reports whether file is part of a whole suite limited to scope:
// files or directories, `!` before one that is left out. No scope is all.
func inScope(scope []string, file string) bool {
	under := func(p string) bool {
		p = path.Clean(p)
		return p == "." || file == p || strings.HasPrefix(file, p+"/")
	}
	included, only := false, false
	for _, entry := range scope {
		if out, ok := strings.CutPrefix(entry, "!"); ok {
			if under(out) {
				return false
			}
			continue
		}
		only = true
		included = included || under(entry)
	}
	return included || !only
}

// runnerFlags are the argv prefixes of the JavaScript and Ruby runners.
type runnerFlags struct {
	vitest, jest, rspec, minitest *string
	scope                         multiFlag
}

func addRunnerFlags(fs *flag.FlagSet) *runnerFlags {
	f := &runnerFlags{
		vitest:   fs.String("vitest", strings.Join(defaultVitest, " "), "space-separated argv prefix that runs vitest once"),
		jest:     fs.String("jest", strings.Join(defaultJest, " "), "space-separated argv prefix that runs jest"),
		rspec:    fs.String("rspec", strings.Join(defaultRSpec, " "), "space-separated argv prefix that runs rspec"),
		minitest: fs.String("minitest", strings.Join(defaultMinitest, " "), "space-separated argv prefix that runs one Ruby file with the minitest suite's load path"),
	}
	fs.Var(&f.scope, "minitest-scope", "test file or directory of the whole minitest suite, or !PATH to leave one out (repeatable; default every minitest file)")
	return f
}

func (f *runnerFlags) apply(opt adapterOptions) adapterOptions {
	opt.Vitest, opt.Jest = strings.Fields(*f.vitest), strings.Fields(*f.jest)
	opt.RSpec, opt.Minitest = strings.Fields(*f.rspec), strings.Fields(*f.minitest)
	opt.MinitestScope = f.scope
	return opt
}

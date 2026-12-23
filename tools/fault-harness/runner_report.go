// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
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
	"github.com/Beamfall/corvint/internal/testid"
)

// maxReport bounds one runner report.
const maxReport = 64 << 20

// runForReport runs argv in root and returns the report it wrote and its exit
// status, 0 or 1. Everything else is an error: the harness stopped the run,
// the command did not start, it exited with another status (a crash or a
// usage error), or it wrote no report.
func runForReport(ctx context.Context, runner, root string, timeout time.Duration, report string, argv []string) ([]byte, int, error) {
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
	if exit != 0 && exit != 1 {
		return nil, 0, fmt.Errorf("%s exited %d, which is not a test outcome: %s", runner, exit, tail(out))
	}
	data, err := boundedRead(report, maxReport)
	if err != nil {
		return nil, 0, fmt.Errorf("%s exited %d and wrote no readable report: %w: %s", runner, exit, err, tail(out))
	}
	return data, exit, nil
}

// checkExit refuses an exit status the reported outcomes do not explain, such
// as an unhandled error outside every test, or a wrapper that hides failures.
func checkExit(runner string, exit int, failing bool) error {
	switch {
	case exit != 0 && !failing:
		return fmt.Errorf("%s exited %d with no failing test", runner, exit)
	case exit == 0 && failing:
		return fmt.Errorf("%s exited 0 with a failing test", runner)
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

// unitFile is the test file of a plan unit of runner. A path holding `#`
// cannot be told from the test name in `UNIT#NAME`, so it is refused.
func unitFile(runner, unit string) (testid.ID, error) {
	id, ok := testid.FromUnit(unit, nil)
	if !ok || id.Runner != runner || strings.Contains(unit, "#") {
		return testid.ID{}, fmt.Errorf("%s adapter cannot run unit %q", runner, unit)
	}
	return id, nil
}

// unitsOf returns the plan units of root's test files under prefixes, keyed by
// file: the units the language plugin of `corvint affected` gives them, so an
// ID here is the ID a plan prints.
func unitsOf(ctx context.Context, language affected.Language, root string, prefixes ...string) (map[string]string, error) {
	observed, err := language.Units(ctx, root)
	if err != nil {
		return nil, fmt.Errorf("list %s test files: %w", language.Name(), err)
	}
	units := map[string]string{}
	for _, unit := range observed.Units {
		if len(unit.Tests) == 1 && slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(unit.ID, p) }) {
			units[unit.Tests[0]] = unit.ID
		}
	}
	return units, nil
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

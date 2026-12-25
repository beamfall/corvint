// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/Beamfall/corvint/internal/liveverify/affected/ruby"
	"github.com/Beamfall/corvint/internal/testid"
	"github.com/Beamfall/corvint/internal/testrunner"
	"github.com/Beamfall/corvint/internal/testrunner/dynamic"
)

var defaultMinitest = []string{"bundle", "exec", "ruby", "-Itest", "-Ilib"}

// minitestAdapter runs each Minitest file in its own process with the
// repository's own Minitest reporter (FIH-V1-008). The report names a class
// and a method but no file, so one file per process is what ties a test to
// its unit, the canonical ID `minitest:<file>`, which is also that of a file
// the plan prints as `ruby:rails-test:`. The name is `Class#method`.
type minitestAdapter struct {
	ruby    []string
	scope   []string // whole-suite files or directories; see inScope
	timeout time.Duration
}

func (minitestAdapter) Runner() string { return testid.Minitest }

// minitestSelect registers a Minitest extension that keeps the names in the
// JSON file beside it. Minitest 5 reads options[:filter] and Minitest 6
// options[:include]; both take the /REGEXP/ text their -n flag takes and match
// it against `Class#method`.
const minitestSelect = `# SPDX-License-Identifier: Apache-2.0
require 'json'
require 'minitest'
names = JSON.parse(File.read(File.join(__dir__, 'names.json'), encoding: 'UTF-8'))
pattern = "/\\A(?:#{names.map { |name| Regexp.escape(name) }.join('|')})\\z/"
Minitest.singleton_class.send(:define_method, :plugin_corvint_select_init) do |options|
  options[:filter] = options[:include] = pattern
end
Minitest.extensions << 'corvint_select'
`

func (a minitestAdapter) Run(ctx context.Context, root string, entries []planEntry) (RunResult, error) {
	selected := map[string][]string{} // unit to names, nil for the whole file
	var units []string
	if entries == nil {
		files, err := unitsOf(ctx, ruby.New(), root, testid.Minitest)
		if err != nil {
			return nil, err
		}
		if err := unlistedTests(root, testid.Minitest, files, a.scope); err != nil {
			return nil, err
		}
		for file := range files {
			if !inScope(a.scope, file) {
				delete(files, file)
			}
		}
		if units = sortedUnits(files); len(units) == 0 {
			return nil, errors.New("minitest: the tree has no test file in scope")
		}
	} else {
		if len(entries) == 0 {
			return nil, errors.New("minitest adapter: an empty selection runs nothing")
		}
		for _, e := range entries {
			id, err := unitFile(testid.Minitest, e.Unit)
			if err != nil {
				return nil, err
			}
			if !inScope(a.scope, id.File) {
				if len(e.Run) != 0 {
					return nil, fmt.Errorf("minitest: selected tests of %s are outside the suite's scope", id.File)
				}
				// The operator says this file is no test of the suite, so it
				// has no outcome to give; a plan naming it over-selects.
				fmt.Fprintf(os.Stderr, "fault-harness: minitest: %s is outside --minitest-scope and was not run\n", id.File)
				continue
			}
			names, seen := selected[e.Unit]
			if !seen {
				units = append(units, e.Unit)
			}
			if len(e.Run) == 0 || seen && names == nil {
				selected[e.Unit] = nil
			} else {
				selected[e.Unit] = append(slices.Clone(names), e.Run...)
			}
		}
	}
	result := RunResult{}
	var broken error
	for _, unit := range units {
		id, err := unitFile(testid.Minitest, unit)
		if err != nil {
			return nil, err
		}
		got, err := a.runFile(ctx, root, unit, id.File, selected[unit])
		if stopped(ctx, err) {
			return nil, fmt.Errorf("%s: %w", id.File, err)
		}
		if err != nil {
			// An error that shows a test ran outranks one that shows none.
			if broken == nil || errors.Is(err, errLostOutcomes) && !errors.Is(broken, errLostOutcomes) {
				broken = fmt.Errorf("%s: %w", id.File, err)
			}
			continue
		}
		for test, o := range got {
			result[test] = o
		}
	}
	if broken != nil {
		return nil, incomplete(result, broken)
	}
	return result, nil
}

// runFile runs one test file, only its names when there are any.
func (a minitestAdapter) runFile(ctx context.Context, root, unit, file string, names []string) (RunResult, error) {
	dir, err := os.MkdirTemp("", "fault-harness-minitest-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	request := testrunner.Request{Runner: testid.Minitest, Root: root, ReportDir: dir, Selectors: []string{file},
		// Build wants an absolute program; the prefix below is what runs.
		Executable: filepath.Join(dir, "ruby")}
	if names != nil {
		body, err := json.Marshal(names)
		if err != nil {
			return nil, err
		}
		request.Config = filepath.Join(dir, "select.rb")
		for name, body := range map[string][]byte{"names.json": body, "select.rb": []byte(minitestSelect)} {
			if err := os.WriteFile(filepath.Join(dir, name), body, 0o600); err != nil {
				return nil, err
			}
		}
	}
	plan, err := dynamic.Build(request)
	if err != nil {
		return nil, err
	}
	for name, body := range plan.Files {
		if err := os.WriteFile(filepath.Join(dir, name), body, 0o600); err != nil {
			return nil, err
		}
	}
	report := filepath.Join(dir, plan.ReportPaths[0])
	data, exit, err := runForReport(ctx, testid.Minitest, root, a.timeout, report, append(slices.Clone(a.ruby), plan.Argv...), rubyReported)
	if err != nil {
		return nil, err
	}
	tests, err := dynamic.RubySelectionReport(testid.Minitest, string(data))
	if err != nil {
		err = fmt.Errorf("minitest report: %w", err)
		if rubyReported(data) {
			err = lostOutcomes("%w", err)
		}
		return nil, err
	}
	result, failing := RunResult{}, false
	for _, t := range tests {
		o, err := rubyOutcome(t)
		if err != nil {
			return nil, err
		}
		failing = failing || o == Fail
		if names == nil || slices.Contains(names, t.ID) {
			result[unit+"#"+t.ID] = o
		}
	}
	if err := checkExit(testid.Minitest, exit, failing); err != nil {
		return nil, incomplete(result, err)
	}
	return checkRan(testid.Minitest, []planEntry{{Unit: unit, Run: names}}, result)
}

// DependentUnits returns every Minitest file of the tree, the conservative
// superset.
func (a minitestAdapter) DependentUnits(ctx context.Context, root string, _ []string) ([]string, error) {
	units, err := unitsOf(ctx, ruby.New(), root, testid.Minitest)
	if err != nil {
		return nil, err
	}
	return sortedUnits(units), nil
}

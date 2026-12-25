// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Beamfall/corvint/internal/liveverify/affected/ruby"
	"github.com/Beamfall/corvint/internal/rubytestprovider"
	"github.com/Beamfall/corvint/internal/testid"
	"github.com/Beamfall/corvint/internal/testrunner"
	"github.com/Beamfall/corvint/internal/testrunner/contract"
	"github.com/Beamfall/corvint/internal/testrunner/dynamic"
)

var defaultRSpec = []string{"bundle", "exec", "rspec"}

// rspecAdapter drives RSpec with the contract's report arguments and the
// strict reader of its JSON report (FIH-V1-008). The unit is the
// canonical ID of the file, `rspec:<file>`. The name is the example's position in
// RSpec's own rerun ID, `[1:2]`: it selects one example whatever its
// description holds, and two examples may share a description.
type rspecAdapter struct {
	rspec   []string
	timeout time.Duration
}

func (rspecAdapter) Runner() string { return testid.RSpec }

var rspecPosition = regexp.MustCompile(`^\[[0-9]+(:[0-9]+)*\]$`)

// rspecSelectors is one path argument per selected file, with the positions
// of its selected examples unless the whole file is selected.
func rspecSelectors(entries []planEntry) ([]string, error) {
	var files []string
	positions := map[string][]string{}
	whole := map[string]bool{}
	for _, e := range entries {
		id, err := unitFile(testid.RSpec, e.Unit)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(files, id.File) {
			files = append(files, id.File)
		}
		whole[id.File] = whole[id.File] || len(e.Run) == 0
		for _, name := range e.Run {
			if !rspecPosition.MatchString(name) {
				return nil, fmt.Errorf("unit %s: %q is not an RSpec example position", e.Unit, name)
			}
			positions[id.File] = append(positions[id.File], strings.Trim(name, "[]"))
		}
	}
	if len(files) == 0 {
		return nil, errors.New("rspec adapter: an empty selection runs nothing")
	}
	var args, paths []string
	for _, file := range files {
		arg := "./" + file // never read as a flag
		paths = append(paths, arg)
		if !whole[file] {
			arg += "[" + strings.Join(positions[file], ",") + "]"
		}
		args = append(args, arg)
	}
	if !contract.ArgvFits(args) {
		return paths, nil // the caller drops what was not selected
	}
	return args, nil
}

func (a rspecAdapter) Run(ctx context.Context, root string, entries []planEntry) (RunResult, error) {
	dir, err := os.MkdirTemp("", "fault-harness-rspec-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	runner, _ := contract.For(testid.RSpec)
	report := filepath.Join(dir, "report.json")
	call, err := runner.Command(contract.Request{Instance: contract.Instance{Runner: testid.RSpec, Root: "."}, Full: a.rspec, Report: report})
	if err != nil {
		return nil, err
	}
	// A project's --fail-fast would leave the examples after the first
	// failure out of the report without a trace.
	argv := append(call.Argv, "--no-fail-fast")
	if entries != nil {
		selectors, err := rspecSelectors(entries)
		if err != nil {
			return nil, err
		}
		argv = append(argv, selectors...)
	}
	if rubytestprovider.OptionsAskDryRun(root, argv, "") {
		return nil, errors.New("rspec is configured for a dry run, which reports examples as passed without running them")
	}
	data, exit, err := runForReport(ctx, testid.RSpec, root, a.timeout, report, argv, rubyReported)
	if err != nil {
		return nil, err
	}
	tests, err := dynamic.RubySelectionReport(testid.RSpec, string(data))
	if err != nil {
		// RSpec runs no example when one file fails to load, so the report
		// cannot say what the other files would have shown.
		return nil, lostOutcomes("rspec report: %w", err)
	}
	result, failing := RunResult{}, false
	for _, t := range tests {
		at := strings.LastIndex(t.ID, "[")
		if at < 0 || !rspecPosition.MatchString(t.ID[at:]) {
			return nil, fmt.Errorf("rspec example ID %q has no position", t.ID)
		}
		file := path.Clean(t.ID[:at])
		unit, err := testid.New(testid.RSpec, file)
		if err != nil || path.Ext(file) != ".rb" || strings.Contains(file, "#") {
			return nil, fmt.Errorf("rspec example file %q names no unit of this tree", t.ID[:at])
		}
		o, err := rubyOutcome(t)
		if err != nil {
			return nil, err
		}
		failing = failing || o == Fail
		if id := unit.String() + "#" + t.ID[at:]; entries == nil || selects(entries, id) {
			result[id] = o
		}
	}
	if err := checkExit(testid.RSpec, exit, failing); err != nil {
		return nil, incomplete(result, err)
	}
	return checkRan(testid.RSpec, entries, result)
}

func rubyOutcome(t testrunner.Test) (Outcome, error) {
	switch t.State {
	case testrunner.Passed:
		return Pass, nil
	case testrunner.Failed:
		return Fail, nil
	case testrunner.Skipped:
		return Skip, nil
	}
	return "", fmt.Errorf("test %s has state %q", t.ID, t.State)
}

// DependentUnits returns every spec file of the tree, the conservative
// superset.
func (a rspecAdapter) DependentUnits(ctx context.Context, root string, _ []string) ([]string, error) {
	units, err := unitsOf(ctx, ruby.New(), root, testid.RSpec)
	if err != nil {
		return nil, err
	}
	return sortedUnits(units), nil
}

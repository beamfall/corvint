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
	"strings"
	"time"

	"github.com/Beamfall/corvint/internal/liveverify/affected/typescript"
	"github.com/Beamfall/corvint/internal/sessiontest"
	"github.com/Beamfall/corvint/internal/testid"
	"github.com/Beamfall/corvint/internal/testrunner/contract"
)

// The default prefixes never let npx fetch a runner the tree lacks.
var (
	defaultVitest = []string{"npx", "--no-install", "vitest", "run"}
	defaultJest   = []string{"npx", "--no-install", "jest"}
)

// jestShapeAdapter drives Vitest or Jest, whose JSON reports have one shape,
// through the compiled-in runner contract (FIH-V1-008). The unit is the
// canonical ID of the file, `<runner>:<file>`. The name is the canonical test ID
// after the file: the describe titles and the test title, escaped and joined
// by `::`, so it parses back to exactly one title path.
//
// The contract may run more than the selection (Vitest runs whole files, Jest
// passes a name pattern only when it provably keeps every selected test).
// Results outside the selection are dropped.
type jestShapeAdapter struct {
	runner  string // testid.Vitest or testid.Jest
	full    []string
	timeout time.Duration
}

func (a jestShapeAdapter) Runner() string { return a.runner }

// selection is the canonical IDs entries name.
func (a jestShapeAdapter) selection(entries []planEntry) ([]string, error) {
	var ids []string
	for _, e := range entries {
		file, err := unitFile(a.runner, e.Unit)
		if err != nil {
			return nil, err
		}
		if len(e.Run) == 0 {
			ids = append(ids, file.String())
		}
		for _, name := range e.Run {
			id, err := testid.Parse(file.String() + "::" + name)
			if err != nil {
				return nil, fmt.Errorf("unit %s: unsupported test name %q: %w", e.Unit, name, err)
			}
			ids = append(ids, id.String())
		}
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("%s adapter: an empty selection runs nothing", a.runner)
	}
	return ids, nil
}

func (a jestShapeAdapter) Run(ctx context.Context, root string, entries []planEntry) (RunResult, error) {
	// The runners report resolved paths.
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "fault-harness-"+a.runner+"-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	runner, ok := contract.For(a.runner)
	if !ok {
		return nil, fmt.Errorf("no runner contract for %s", a.runner)
	}
	// A project's bail would end the run at the first failing file and leave
	// the later tests out. On the command line it overrides the configuration.
	full := append(slices.Clone(a.full), "--bail=0")
	request := contract.Request{Instance: contract.Instance{Runner: a.runner, Root: "."}, Full: full, Report: filepath.Join(dir, "report.json")}
	if entries != nil {
		if request.Tests, err = a.selection(entries); err != nil {
			return nil, err
		}
		if a.runner == testid.Jest {
			request.Jest = sessiontest.JestSetup(root, request.Instance, a.full)
		}
	}
	call, err := runner.Command(request)
	if err != nil {
		return nil, err
	}
	data, exit, err := runForReport(ctx, a.runner, root, a.timeout, request.Report, call.Argv, jestReported)
	if err != nil {
		return nil, err
	}
	// A report that lists a test, or is cut short, and cannot be read whole
	// loses the outcomes it holds.
	unread := func(err error) error {
		if jestReported(data) {
			return lostOutcomes("%w", err)
		}
		return err
	}
	skipped, err := a.checkComplete(data, root)
	if err != nil {
		return nil, unread(err)
	}
	parsed, err := runner.Parse(contract.ParseRequest{Instance: request.Instance, Report: data, Root: root})
	if err != nil {
		return nil, unread(err)
	}
	// Reconcile keeps the worst outcome of two tests with one title path, so
	// a failure is never hidden behind a pass.
	return a.outcomes(contract.Reconcile(request.Tests, parsed), request.Tests, skipped, exit)
}

// outcomes maps a reconciled run to test outcomes, or says why it is not one.
func (a jestShapeAdapter) outcomes(run contract.Run, selected []string, skipped map[string]bool, exit int) (RunResult, error) {
	var broken error // the first defect; the rest says what else is lost with it
	defect := func(format string, args ...any) {
		if broken == nil {
			broken = fmt.Errorf(format, args...)
		}
	}
	for _, id := range run.NotRun {
		wanted := selected == nil || slices.ContainsFunc(selected, func(s string) bool { return testid.Matches(s, id) })
		if wanted && !skipped[id] {
			defect("%s reported no result for %s", a.runner, id)
		}
	}
	result, failing := RunResult{}, false
	for _, r := range run.Results {
		failing = failing || r.Outcome == contract.OutcomeFail || r.Outcome == contract.OutcomeError
		if selected != nil && !slices.ContainsFunc(selected, func(s string) bool { return testid.Matches(s, r.ID) || testid.Matches(r.ID, s) }) {
			continue
		}
		id, err := testid.Parse(r.ID)
		if err != nil {
			return nil, err
		}
		if id.IsFileLevel() {
			defect("%s: test file %s failed outside its tests", a.runner, id.File)
			continue
		}
		if strings.Contains(id.File, "#") {
			return nil, fmt.Errorf("%s: test file %q holds `#`, which separates unit and test", a.runner, id.File)
		}
		var o Outcome
		switch r.Outcome {
		case contract.OutcomePass:
			o = Pass
		case contract.OutcomeFail:
			o = Fail
		case contract.OutcomeSkip:
			o = Skip
		default:
			defect("%s: test %s has outcome %q", a.runner, r.ID, r.Outcome)
			continue
		}
		result[id.FileLevel().String()+"#"+strings.TrimPrefix(r.ID, id.FileLevel().String()+"::")] = o
	}
	if broken != nil {
		return nil, incomplete(result, broken)
	}
	if err := checkExit(a.runner, exit, failing); err != nil {
		return nil, incomplete(result, err)
	}
	if len(result) == 0 && len(skipped) == 0 {
		return nil, fmt.Errorf("%s reported no test", a.runner)
	}
	return result, nil
}

// jestReported reports whether a report lists a test. One that is not whole
// cannot say that none ran.
func jestReported(data []byte) bool {
	var report struct {
		Files []struct {
			Tests []json.RawMessage `json:"assertionResults"`
		} `json:"testResults"`
	}
	if err := json.Unmarshal(data, &report); err != nil {
		return len(data) != 0
	}
	for _, file := range report.Files {
		if len(file.Tests) != 0 {
			return true
		}
	}
	return false
}

// checkComplete refuses a report that is not whole: no test files, or another
// number of tests than it counts. It returns the file-level IDs of files reported skipped with no test
// listed, which Jest may write for a file it skipped whole. Only the pending
// tests of such files, which the report counts too, may be missing.
func (a jestShapeAdapter) checkComplete(data []byte, root string) (map[string]bool, error) {
	var report struct {
		Total   *int `json:"numTotalTests"`
		Pending int  `json:"numPendingTests"`
		Files   []struct {
			Name   string `json:"name"`
			Status string `json:"status"`
			Tests  []struct {
				Status string `json:"status"`
			} `json:"assertionResults"`
		} `json:"testResults"`
	}
	if err := json.Unmarshal(data, &report); err != nil {
		return nil, fmt.Errorf("%s report: %w", a.runner, err)
	}
	if report.Total == nil || len(report.Files) == 0 {
		return nil, errors.New(a.runner + " report names no test file or no test count")
	}
	skipped, listed, pending := map[string]bool{}, 0, 0
	for _, file := range report.Files {
		listed += len(file.Tests)
		for _, test := range file.Tests {
			if slices.Contains([]string{"pending", "skipped", "disabled"}, test.Status) {
				pending++
			}
		}
		if file.Status != "skipped" || len(file.Tests) != 0 {
			continue
		}
		rel, err := filepath.Rel(root, file.Name)
		if err != nil {
			return nil, err
		}
		id, err := testid.New(a.runner, filepath.ToSlash(rel))
		if err != nil {
			return nil, err
		}
		skipped[id.String()] = true
	}
	if lost := *report.Total - listed; lost != 0 && (lost < 0 || len(skipped) == 0 || lost != report.Pending-pending) {
		return nil, lostOutcomes("%s report lists %d tests and counts %d, and the files it skipped whole do not explain the difference", a.runner, listed, *report.Total)
	}
	return skipped, nil
}

// DependentUnits returns every test file of the tree: the files the planner's
// plugin gives this runner and the files named like tests. The adapter has no
// dependency graph of its own, so this is the conservative superset, as for
// pytest.
func (a jestShapeAdapter) DependentUnits(ctx context.Context, root string, _ []string) ([]string, error) {
	units, err := unitsOf(ctx, typescript.New(), root, a.runner)
	if err != nil {
		return nil, err
	}
	files, err := namedTestFiles(root, a.runner)
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		id, err := testid.New(a.runner, file)
		if err != nil {
			return nil, err
		}
		units[file] = id.String()
	}
	return sortedUnits(units), nil
}

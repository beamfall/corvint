// SPDX-License-Identifier: Apache-2.0
package jstestprovider

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Beamfall/corvint/internal/jstestreceipt"
)

// FileSelection is the receipt's record of a run limited to its named test files.
type FileSelection = jstestreceipt.FileSelection

// maxArgvBytes bounds a filtered command line, as contract.MaxArgvBytes does for the runner
// contract: a quarter of macOS's 1 MiB ARG_MAX, which also holds the environment. That package
// is not imported because it reaches the TypeScript adapter, whose tests import this one.
const maxArgvBytes = 256 << 10

// argvBytes is the size of argv with each argument's terminating NUL.
func argvBytes(argv []string) int {
	total := 0
	for _, arg := range argv {
		total += len(arg) + 1
	}
	return total
}

// runTestFiles runs the named test files alone (STR-V0-8760). Vitest matches a file filter as
// a substring of each path, so the files its report lists must equal the named ones. When they
// do not, the report proves nothing, or the names cannot be filters, the full command runs and
// the receipt says why (STR-V0-8762). Both runs share one timeout. A filtered run that failed
// as a run, such as a timeout, is reported as that failure and never repeated.
func (cfg UnitConfig) runTestFiles(ctx context.Context, outputFile string, timeout time.Duration) (Receipt, error) {
	deadline := time.Now().Add(timeout)
	requested, reason := cfg.fileFilters(outputFile)
	var filtered Receipt
	if reason == "" {
		receipt, names, err := cfg.runVitest(ctx, outputFile, requested, timeout)
		if err != nil {
			return Receipt{}, err
		}
		ran := cfg.ranFiles(names, requested)
		receipt.Selection = &FileSelection{Requested: requested, Ran: ran, Coverage: jstestreceipt.CoverageNotMeasured}
		if failure := receipt.Infrastructure; failure != nil {
			switch failure.Reason {
			case "report-not-written", "report-unparseable", "no-suites-collected":
				reason = "the filtered run proved nothing: " + failure.Reason
			default:
				receipt.Selection.Reason = "the run failed: " + failure.Reason
				return receipt, nil
			}
		} else if reason = selectionDifference(requested, ran); reason == "" {
			receipt.Selection.Exact = true
			return receipt, nil
		}
		filtered = receipt
		if err := os.Remove(outputFile); err != nil && !os.IsNotExist(err) {
			return Receipt{}, err
		}
	}
	receipt, names, err := cfg.runVitest(ctx, outputFile, nil, max(time.Until(deadline), time.Millisecond))
	if err != nil {
		return Receipt{}, err
	}
	receipt.Tests = append(receipt.Tests, unrepeatedFailures(filtered.Tests, receipt.Tests)...)
	receipt.Selection = &FileSelection{Requested: requested, Ran: cfg.ranFiles(names, requested), Reason: reason}
	return receipt, nil
}

// fileFilters returns the named test files relative to the run directory, sorted, and why
// they cannot be passed to Vitest as filters, or "". Vitest reads a leading dash as an option
// and what follows a colon as a line number.
func (cfg UnitConfig) fileFilters(outputFile string) ([]string, string) {
	files := make([]string, 0, len(cfg.TestFiles))
	reason := ""
	for _, file := range cfg.TestFiles {
		relative, err := filepath.Rel(cfg.Dir, file)
		if err != nil {
			relative = file
		}
		name := filepath.ToSlash(relative)
		files = append(files, name)
		switch {
		case reason != "":
		case err != nil || !filepath.IsLocal(relative):
			reason = name + " is outside the run directory"
		case strings.HasPrefix(name, "-") || strings.Contains(name, ":"):
			reason = "Vitest cannot take " + name + " as a file filter"
		}
	}
	slices.Sort(files)
	files = slices.Compact(files)
	switch {
	case len(files) == 0:
		reason = "no test file was named"
	case reason == "" && argvBytes(vitestArgv(outputFile, files)) > maxArgvBytes:
		reason = "the named files do not fit one command line"
	}
	return files, reason
}

// ranFiles returns the report's files relative to the run directory, sorted and without
// repeats. Vitest reports real paths, so files are compared by real path and a requested file
// keeps its requested spelling.
func (cfg UnitConfig) ranFiles(names, requested []string) []string {
	spelled := map[string][]string{}
	for _, name := range requested {
		file := realPath(cfg.Dir, name)
		spelled[file] = append(spelled[file], name)
	}
	root := realPath(cfg.Dir, "")
	ran := make([]string, 0, len(names))
	for _, name := range names {
		file := realPath(cfg.Dir, name)
		if known := spelled[file]; known != nil {
			ran = append(ran, known...)
			continue
		}
		if relative, err := filepath.Rel(root, file); err == nil {
			file = relative
		}
		ran = append(ran, filepath.ToSlash(file))
	}
	slices.Sort(ran)
	return slices.Compact(ran)
}

// realPath is name, resolved from dir when relative, with symbolic links followed when it exists.
func realPath(dir, name string) string {
	file := filepath.FromSlash(name)
	if !filepath.IsAbs(file) {
		file = filepath.Join(dir, file)
	}
	if resolved, err := filepath.EvalSymlinks(file); err == nil {
		return resolved
	}
	return filepath.Clean(file)
}

// selectionDifference says how the files that ran differ from the requested ones, or "".
func selectionDifference(requested, ran []string) string {
	missing := without(requested, ran)
	extra := without(ran, requested)
	switch {
	case len(missing) != 0:
		return "the file filters did not run " + firstFile(missing)
	case len(extra) != 0:
		return "the file filters ran " + firstFile(extra) + ", which was not named"
	}
	return ""
}

// without returns the files not in other.
func without(files, other []string) []string {
	return slices.DeleteFunc(slices.Clone(files), func(file string) bool { return slices.Contains(other, file) })
}

func firstFile(files []string) string {
	if len(files) == 1 {
		return files[0]
	}
	return fmt.Sprintf("%s (and %d more)", files[0], len(files)-1)
}

// unrepeatedFailures returns the filtered run's failures the full run did not report again,
// so that running twice never hides one.
func unrepeatedFailures(filtered, full []TestOutcome) []TestOutcome {
	failed := func(test TestOutcome) bool {
		return test.State == StateFailed || test.State == StateInfrastructure
	}
	return slices.DeleteFunc(slices.Clone(filtered), func(test TestOutcome) bool {
		return !failed(test) || slices.ContainsFunc(full, func(other TestOutcome) bool {
			return failed(other) && other.FullName == test.FullName && other.FailureMessage == test.FailureMessage
		})
	})
}

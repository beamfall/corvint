// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/Beamfall/corvint/internal/reviewcheck"
	"github.com/Beamfall/corvint/internal/sessiontest"
	"github.com/Beamfall/corvint/internal/testid"
)

// reviewRow is one recorded outcome of the head tree.
type reviewRow struct {
	outcome    sessiontest.Outcome
	invocation *sessiontest.Invocation
	partition  string
	receipt    string
	// pass says the outcome is PASS, its invocation did not fail on its own and its command shows
	// nothing that left tests of the slice out.
	pass bool
	// reason says why a row that is neither a pass nor a failure does not count.
	reason string
}

// reviewEvidence is the outcomes that count: those of complete receipts of the clean head tree, and
// the failures of incomplete ones.
type reviewEvidence struct {
	partition string // the partition digest of the recomputed plan
	rows      map[string][]reviewRow
	// goPackageDir is the directory of a Go unit's package, nil outside a Go module.
	goPackageDir func(importPath string) (string, bool)
	root         string
}

// readReceipts reads the named receipts, or every default one of `corvint test`, and keeps the
// outcomes that describe the head tree.
func (s *reviewState) readReceipts() error {
	s.evidence = &reviewEvidence{partition: s.manifest.PartitionDigest, rows: map[string][]reviewRow{}, goPackageDir: sessiontest.GoUnitDir(s.in.Root), root: s.in.Root}
	type file struct{ name, shown string }
	files := []file{}
	for _, name := range s.in.Receipts {
		files = append(files, file{name, name})
	}
	named := len(files) != 0
	if !named {
		gitDir, err := testGitDir(s.ctx, s.git, s.in.Root)
		if err != nil {
			return err
		}
		entries, err := os.ReadDir(filepath.Join(gitDir, "corvint"))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		for _, entry := range entries {
			if testDefaultReceiptName.MatchString(entry.Name()) {
				files = append(files, file{filepath.Join(gitDir, "corvint", entry.Name()), path.Join("GIT_DIR", "corvint", entry.Name())})
			}
		}
		if len(files) > maxReviewReceipts {
			s.input(reviewcheck.InputReceipts, reviewcheck.StateNotObserved, "too-many-receipts")
			return nil
		}
	}
	counted := 0
	for _, f := range files {
		state, reason := reviewcheck.StateNotObserved, "unreadable"
		receipt, err := sessiontest.ReadReceipt(f.name)
		if err != nil {
			if named {
				return reviewInputError("--receipt", f.name, err.Error())
			}
		} else {
			state, reason = s.evidence.add(receipt, f.shown, s.source)
		}
		if state == reviewcheck.StateObserved {
			counted++
		}
		s.inputs = append(s.inputs, reviewcheck.Input{Kind: reviewcheck.InputReceipt, Path: f.shown, State: state, Reason: reason})
	}
	switch {
	case len(files) == 0:
		s.input(reviewcheck.InputReceipts, reviewcheck.StateNotObserved, "no-receipt")
	case counted == 0:
		s.input(reviewcheck.InputReceipts, reviewcheck.StateNotObserved, "no-counted-receipt")
	default:
		s.input(reviewcheck.InputReceipts, reviewcheck.StateObserved, "")
	}
	return nil
}

// failedOutcome reports an outcome that says the unit ran, or should have, and did not pass.
func failedOutcome(outcome string) bool {
	switch outcome {
	case sessiontest.OutcomePass, sessiontest.OutcomeNoTests, sessiontest.OutcomeExcluded, sessiontest.OutcomeNotRun:
		return false
	}
	return true
}

// add judges one receipt and keeps what counts of it. A receipt of another tree, or of a tree with
// uncommitted edits, says nothing about the head tree and is NOT_COUNTED. A receipt whose binding
// does not hold, whose run is incomplete or whose adapter this build does not know is NOT_OBSERVED;
// the failures it holds for the head tree are kept.
func (e *reviewEvidence) add(receipt sessiontest.Receipt, shown string, head sessiontest.SourceIdentity) (state, reason string) {
	digest, err := sessiontest.Digest(receipt.Source)
	switch {
	case err != nil || digest != receipt.SourceDigest || receipt.Revision != receipt.Source.Head:
		return reviewcheck.StateNotObserved, "source-digest-mismatch"
	case receipt.Source.Tree != head.Tree:
		return reviewcheck.StateNotCounted, "tree-mismatch"
	case len(receipt.Source.Paths) != 0:
		return reviewcheck.StateNotCounted, "dirty-source"
	}
	state = reviewcheck.StateObserved
	if len(receipt.Incomplete) != 0 || (receipt.Result != sessiontest.ResultPass && receipt.Result != sessiontest.ResultFail) {
		state, reason = reviewcheck.StateNotObserved, "receipt-incomplete"
	}
	registered := sessiontest.AdapterManifests()
	explained := receipt.Result != sessiontest.ResultFail
	for i := range receipt.Invocations {
		invocation := &receipt.Invocations[i]
		manifest, known := registered[invocation.Adapter]
		if !known || invocation.AdapterManifest != manifest.Profile {
			state, reason = reviewcheck.StateNotObserved, "adapter-unregistered"
		}
		if invocation.Exit != 0 {
			explained = true
		}
		for _, outcome := range invocation.Outcomes {
			if failedOutcome(outcome.Outcome) {
				explained = true
			}
		}
	}
	if !explained {
		// The receipt says FAIL and shows no failure, so what it leaves out is unknown.
		state, reason = reviewcheck.StateNotObserved, "failure-not-shown"
	}
	for i := range receipt.Invocations {
		invocation := &receipt.Invocations[i]
		ownFailure := invocation.Exit != 0 && !slices.ContainsFunc(invocation.Outcomes, func(o sessiontest.Outcome) bool { return failedOutcome(o.Outcome) })
		for _, outcome := range invocation.Outcomes {
			row := reviewRow{outcome: outcome, invocation: invocation, partition: receipt.PartitionDigest, receipt: shown}
			switch {
			case failedOutcome(outcome.Outcome):
			case state != reviewcheck.StateObserved:
				continue
			case ownFailure:
				row.reason = "exit-nonzero"
			case outcome.Outcome == sessiontest.OutcomePass:
				if row.pass = e.ranItsSlice(row); !row.pass {
					row.reason = "narrower-run"
				}
			case outcome.Outcome == sessiontest.OutcomeNoTests:
				if row.pass = e.hasNoTests(outcome); !row.pass {
					row.reason = "no-tests-ran"
				}
			case outcome.Outcome == sessiontest.OutcomeExcluded:
				row.reason = "excluded"
			default:
				row.reason = "not-run"
			}
			e.rows[outcome.Unit] = append(e.rows[outcome.Unit], row)
		}
	}
	return state, reason
}

// ranItsSlice refuses a pass whose own record shows that only part of the unit ran.
func (e *reviewEvidence) ranItsSlice(row reviewRow) bool {
	if row.invocation.Adapter == sessiontest.AdapterContract {
		return contractTestsRan(row)
	}
	if row.invocation.Adapter != sessiontest.AdapterGo {
		return !strings.HasPrefix(row.outcome.Unit, "go:")
	}
	run, skip, narrowed := goTestNarrowing(row.invocation)
	if row.outcome.Slice == sessiontest.SliceWhole {
		return run == "" && !skip && !narrowed
	}
	return !narrowed
}

// contractTestsRan refuses a passing file whose own test results say otherwise: one that is neither
// a pass nor a skip, or no pass at all.
func contractTestsRan(row reviewRow) bool {
	listed, passed := false, false
	for _, test := range row.invocation.Tests {
		if !testid.Matches(row.outcome.Unit, test.ID) {
			continue
		}
		listed = true
		switch test.Outcome {
		case "pass":
			passed = true
		case "skip":
		default:
			return false
		}
	}
	return !listed || passed
}

// goTestNarrowing reads the -run pattern of a recorded go test command, whether it has a -skip
// pattern (the last numbered slice of a package has one) and whether another flag of it, or of its
// GOFLAGS, makes the command run less than its packages' tests.
func goTestNarrowing(invocation *sessiontest.Invocation) (run string, skip, narrowed bool) {
	arguments := slices.Clone(invocation.Argv)
	for _, entry := range invocation.Env {
		if flags, ok := strings.CutPrefix(entry, "GOFLAGS="); ok {
			arguments = append(arguments, strings.Fields(flags)...)
		}
	}
	for i, argument := range arguments {
		name := strings.TrimPrefix(strings.TrimPrefix(argument, "-"), "-")
		if name == argument {
			continue
		}
		name, value, equals := strings.Cut(strings.TrimPrefix(name, "test."), "=")
		if !equals && i+1 < len(arguments) {
			value = arguments[i+1]
		}
		switch name {
		case "run":
			if run != "" {
				narrowed = true
			}
			run = value
		case "count":
			narrowed = narrowed || value == "0"
		case "short", "c", "n":
			narrowed = narrowed || !equals || value != "false"
		case "skip":
			skip = true
		case "list", "args":
			narrowed = true
		}
	}
	return run, skip, narrowed
}

// hasNoTests accepts NO_TESTS only for a whole Go package whose directory holds no test file.
func (e *reviewEvidence) hasNoTests(outcome sessiontest.Outcome) bool {
	importPath, isGo := strings.CutPrefix(outcome.Unit, "go:")
	if !isGo || outcome.Slice != sessiontest.SliceWhole || e.goPackageDir == nil {
		return false
	}
	directory, ok := e.goPackageDir(importPath)
	if !ok {
		return false
	}
	entries, err := os.ReadDir(filepath.Join(e.root, filepath.FromSlash(directory)))
	if err != nil {
		return false
	}
	return !slices.ContainsFunc(entries, func(entry fs.DirEntry) bool { return strings.HasSuffix(entry.Name(), "_test.go") })
}

// instanceUnit is the declared whole-instance unit that contains a contract unit.
func instanceUnit(unit sessiontest.Unit) string { return "declared:" + unit.Slice }

// contractFailures are the failures recorded for single files of one instance, in unit order.
func (e *reviewEvidence) contractFailures(key string) []reviewRow {
	failures := []reviewRow{}
	for _, name := range slices.Sorted(maps.Keys(e.rows)) {
		for _, row := range e.rows[name] {
			if row.invocation.Adapter == sessiontest.AdapterContract && row.outcome.Slice == key && failedOutcome(row.outcome.Outcome) {
				failures = append(failures, row)
			}
		}
	}
	return failures
}

// coverage is "" when the counted outcomes show the unit passed on the head tree, else the finding's
// reason and the receipt that shows it (RVE-V1-002). A failure wins over any pass.
func (e *reviewEvidence) coverage(unit sessiontest.Unit) (reason, evidence string) {
	rows := []reviewRow{}
	for _, row := range e.rows[unit.Unit] {
		if unit.Adapter != sessiontest.AdapterContract || row.outcome.Slice == unit.Slice {
			rows = append(rows, row)
		}
	}
	if unit.Adapter == sessiontest.AdapterContract {
		rows = append(rows, e.rows[instanceUnit(unit)]...)
	}
	if key, declared := strings.CutPrefix(unit.Unit, "declared:"); declared {
		// A file of the instance that failed is a failure of the whole instance.
		rows = append(rows, e.contractFailures(key)...)
	}
	for _, row := range rows {
		if failedOutcome(row.outcome.Outcome) {
			return "failed", row.receipt
		}
	}
	passes := slices.DeleteFunc(slices.Clone(rows), func(row reviewRow) bool { return !row.pass })
	for _, row := range passes {
		if row.outcome.Slice == sessiontest.SliceWhole {
			return "", row.receipt
		}
		if unit.Slice != sessiontest.SliceWhole && row.outcome.Slice == unit.Slice && e.sameSlice(unit, row) {
			return "", row.receipt
		}
	}
	if e.wholePartition(passes) {
		return "", ""
	}
	for _, row := range rows {
		if row.reason != "" {
			return row.reason, row.receipt
		}
	}
	if len(passes) != 0 {
		return "narrower-run", passes[0].receipt
	}
	return "not-run", ""
}

// sameSlice says a pass with the unit's slice name ran the unit's tests: the same pattern for a
// narrowed Go package, the same partition for a numbered slice, the same instance for a contract
// unit.
func (e *reviewEvidence) sameSlice(unit sessiontest.Unit, row reviewRow) bool {
	if unit.Slice == sessiontest.SliceSelected {
		if row.invocation.Adapter != sessiontest.AdapterGo || unit.Flag != "-run" || unit.Pattern == "" {
			return false
		}
		run, skip, _ := goTestNarrowing(row.invocation)
		return !skip && (run == "" || run == unit.Pattern)
	}
	if _, _, numbered := numberedSlice(unit.Slice); numbered {
		return e.partition != "" && row.partition == e.partition
	}
	return unit.Adapter == sessiontest.AdapterContract
}

// numberedSlice reads "<index>/<count>", counted from zero.
func numberedSlice(slice string) (index, count int, ok bool) {
	left, right, ok := strings.Cut(slice, "/")
	if !ok {
		return 0, 0, false
	}
	index, errIndex := strconv.Atoi(left)
	count, errCount := strconv.Atoi(right)
	if errIndex != nil || errCount != nil || index < 0 || count < 2 || index >= count || slice != strconv.Itoa(index)+"/"+strconv.Itoa(count) {
		return 0, 0, false
	}
	return index, count, true
}

// wholePartition says the passes hold every slice of the recomputed plan's own partition.
func (e *reviewEvidence) wholePartition(passes []reviewRow) bool {
	if e.partition == "" {
		return false
	}
	seen := map[int]map[int]bool{}
	for _, row := range passes {
		index, count, ok := numberedSlice(row.outcome.Slice)
		if !ok || row.partition != e.partition {
			continue
		}
		if seen[count] == nil {
			seen[count] = map[int]bool{}
		}
		seen[count][index] = true
		if len(seen[count]) == count {
			return true
		}
	}
	return false
}

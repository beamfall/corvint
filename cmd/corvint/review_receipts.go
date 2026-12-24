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
	"time"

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
	profile    string
	// failed says the unit did not pass, or its command exited nonzero and no outcome says which
	// unit failed. A failure wins over any pass of the same tree.
	failed bool
	// pass says the outcome is PASS, its invocation did not fail on its own and its command shows
	// nothing that left tests of the slice out.
	pass bool
	// reason says why a row that is not a pass does not count, or how it failed.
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
	defaults, err := s.defaultReceipts()
	if err != nil {
		return err
	}
	if len(defaults) > maxReviewReceipts {
		s.input(reviewcheck.InputReceipts, reviewcheck.StateNotObserved, "too-many-receipts")
		return nil
	}
	files, named := defaults, len(s.in.Receipts) != 0
	if named {
		files = []reviewReceiptFile{}
		for _, name := range s.in.Receipts {
			files = append(files, reviewReceiptFile{s.in.file(name), name})
		}
	}
	counted, latest := 0, time.Time{}
	for _, f := range files {
		state, reason := reviewcheck.StateNotObserved, "unreadable"
		receipt, err := sessiontest.ReadReceipt(f.name)
		if err != nil {
			if named {
				// The name the caller gave, in place of the file opened for it.
				return reviewInputError("--receipt", f.shown, strings.ReplaceAll(err.Error(), f.name, f.shown))
			}
		} else {
			state, reason = s.evidence.add(receipt, f.shown, s.source)
			if completed, err := time.Parse(time.RFC3339, receipt.CompletedAt); err == nil && completed.After(latest) {
				latest = completed
			}
		}
		if state == reviewcheck.StateObserved {
			counted++
		}
		s.inputs = append(s.inputs, reviewcheck.Input{Kind: reviewcheck.InputReceipt, Path: f.shown, State: state, Reason: reason})
	}
	if named {
		s.leftOutReceipts(defaults, latest)
	}
	unplanned := s.evidence.unplannedFailures(s.manifest.Units)
	switch {
	case len(files) == 0:
		s.input(reviewcheck.InputReceipts, reviewcheck.StateNotObserved, "no-receipt")
	case counted == 0:
		s.input(reviewcheck.InputReceipts, reviewcheck.StateNotObserved, "no-counted-receipt")
	case len(unplanned) != 0:
		s.input(reviewcheck.InputReceipts, reviewcheck.StateNotObserved, "unplanned-unit-failed: "+firstReason(unplanned))
	default:
		ignored, err := s.ignoredFiles()
		if err != nil {
			return err
		}
		s.input(reviewcheck.InputReceipts, reviewcheck.StateObserved, ignored)
	}
	return nil
}

// reviewReceiptFile is one receipt file and the name the body gives it.
type reviewReceiptFile struct{ name, shown string }

// defaultReceipts are the receipts `corvint test` keeps in the Git directory.
func (s *reviewState) defaultReceipts() ([]reviewReceiptFile, error) {
	gitDir, err := testGitDir(s.ctx, s.git, s.in.Root)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(filepath.Join(gitDir, "corvint"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	files := []reviewReceiptFile{}
	for _, entry := range entries {
		if testDefaultReceiptName.MatchString(entry.Name()) {
			files = append(files, reviewReceiptFile{filepath.Join(gitDir, "corvint", entry.Name()), path.Join("GIT_DIR", "corvint", entry.Name())})
		}
	}
	return files, nil
}

// leftOutReceipts names each default receipt of the head tree that --receipt leaves out and that
// could change the answer: one that failed or cannot be read leaves the answer open, and a newer one
// is named only. latest is when the last named receipt completed.
func (s *reviewState) leftOutReceipts(defaults []reviewReceiptFile, latest time.Time) {
	for _, file := range defaults {
		if s.namesReceipt(file.name) {
			continue
		}
		left := func(state, reason string) {
			s.inputs = append(s.inputs, reviewcheck.Input{Kind: reviewcheck.InputReceipt, Path: file.shown, State: state, Reason: reason})
		}
		receipt, err := sessiontest.ReadReceipt(file.name)
		if err != nil {
			left(reviewcheck.StateNotObserved, "left-out-unreadable")
			continue
		}
		apart := &reviewEvidence{partition: s.evidence.partition, rows: map[string][]reviewRow{}, goPackageDir: s.evidence.goPackageDir, root: s.evidence.root}
		state, reason := apart.add(receipt, file.shown, s.source)
		failed := receipt.Result == sessiontest.ResultFail || reason == "failure-not-shown"
		for _, rows := range apart.rows {
			failed = failed || slices.ContainsFunc(rows, func(row reviewRow) bool { return row.failed })
		}
		completed, err := time.Parse(time.RFC3339, receipt.CompletedAt)
		switch {
		case state == reviewcheck.StateNotCounted:
		case reason == "source-digest-mismatch":
			left(reviewcheck.StateNotObserved, "left-out-unreadable")
		case failed:
			left(reviewcheck.StateNotObserved, "left-out-failing")
		case err != nil || completed.After(latest):
			left(reviewcheck.StateNotCounted, "left-out-newer")
		}
	}
}

// namesReceipt reports whether a --receipt is this file.
func (s *reviewState) namesReceipt(name string) bool {
	info, err := os.Stat(name)
	if err != nil {
		return false
	}
	return slices.ContainsFunc(s.in.Receipts, func(named string) bool {
		other, err := os.Stat(s.in.file(named)) //nolint:gosec // G703: the caller's own --receipt path; only its identity is read
		return err == nil && os.SameFile(info, other)
	})
}

// ignoredFiles is what the body says about files Git ignores (the owner's item C): a receipt names
// no such file, so a run that read one still counts, and the answer says it was not checked.
func (s *reviewState) ignoredFiles() (string, error) {
	raw, err := hermeticGitCommand(s.ctx, s.git, s.in.Root, "ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--directory", "--no-empty-directory").Output()
	if err != nil {
		return "", err
	}
	names := []string{}
	for name := range strings.SplitSeq(string(raw), "\x00") {
		if name != "" {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return "ignored-files-not-checked: none is present now", nil
	}
	slices.Sort(names)
	return "ignored-files-not-checked: " + firstReason(names), nil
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
	explained, hidden := receipt.Result != sessiontest.ResultFail, false
	for i := range receipt.Invocations {
		invocation := &receipt.Invocations[i]
		manifest, known := registered[invocation.Adapter]
		if !known || invocation.AdapterManifest != manifest.Profile {
			state, reason = reviewcheck.StateNotObserved, "adapter-unregistered"
		}
		if invocation.Exit != 0 {
			explained = true
			if len(invocation.Outcomes) == 0 {
				hidden = true
			}
		}
		for _, outcome := range invocation.Outcomes {
			if failedOutcome(outcome.Outcome) {
				explained = true
			}
		}
	}
	if !explained || hidden {
		// The receipt says FAIL and shows no failure, or a command failed and names no unit, so what
		// failed is unknown.
		state, reason = reviewcheck.StateNotObserved, "failure-not-shown"
	}
	for i := range receipt.Invocations {
		invocation := &receipt.Invocations[i]
		ownFailure := invocation.Exit != 0 && !slices.ContainsFunc(invocation.Outcomes, func(o sessiontest.Outcome) bool { return failedOutcome(o.Outcome) })
		for _, outcome := range invocation.Outcomes {
			row := reviewRow{outcome: outcome, invocation: invocation, partition: receipt.PartitionDigest, receipt: shown, profile: receipt.RunnerProfile}
			switch {
			case failedOutcome(outcome.Outcome):
				row.failed, row.reason = true, "failed"
			case state != reviewcheck.StateObserved:
				continue
			case ownFailure:
				row.failed, row.reason = true, "exit-nonzero"
			case outcome.Outcome == sessiontest.OutcomePass:
				if row.reason = undeclaredSetting(invocation); row.reason != "" {
				} else if row.pass = e.ranItsSlice(row); !row.pass {
					row.reason = "narrower-run"
				} else if slices.Contains(invocation.Untested, outcome.Unit) {
					if row.pass = e.hasNoTests(outcome); !row.pass {
						row.reason = "no-tests-ran"
					}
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

// undeclaredSetting is why the caller's environment may have narrowed a passing run, "" when the
// receipt shows that it did not (STR-V0-010). Every difference from the runner's defaults must be
// one the recorded command itself sets, which the narrowing checks read, or a go flag that cannot
// change which tests run. A receipt that does not record its settings cannot show that.
func undeclaredSetting(invocation *sessiontest.Invocation) string {
	if invocation.Settings == nil {
		return "settings-not-recorded"
	}
	declared := declaredEnv(invocation)
	for _, entry := range invocation.Settings.Changed {
		name, value, _ := strings.Cut(entry, "=")
		if slices.Contains(declared, entry) || (name == "GOFLAGS" && harmlessGoFlags(value)) {
			continue
		}
		return "settings-not-declared: " + name
	}
	return ""
}

// declaredEnv is the environment the recorded command sets itself: its declaration's entries and the
// assignments of an env prefix.
func declaredEnv(invocation *sessiontest.Invocation) []string {
	declared := slices.Clone(invocation.Env)
	if len(invocation.Argv) != 0 && invocation.Argv[0] == "env" {
		for _, word := range invocation.Argv[1:] {
			if strings.HasPrefix(word, "-") || !strings.Contains(word, "=") {
				break
			}
			declared = append(declared, word)
		}
	}
	return declared
}

// harmlessGoFlags reports flags that change how the go command works and never which tests run.
// Any flag it does not name is taken to narrow the run.
func harmlessGoFlags(flags string) bool {
	for _, flag := range strings.Fields(flags) {
		name, value, _ := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(flag, "-"), "-"), "=")
		switch {
		case strings.ContainsAny(flag, `"'`):
			return false
		case slices.Contains([]string{"mod", "modcacherw", "buildvcs", "p", "v", "timeout"}, strings.TrimPrefix(name, "test.")):
		case strings.TrimPrefix(name, "test.") == "count":
			if count, err := strconv.Atoi(value); err != nil || count < 1 {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// ranItsSlice refuses a pass whose own record shows that only part of the unit ran.
func (e *reviewEvidence) ranItsSlice(row reviewRow) bool {
	if row.invocation.Adapter == sessiontest.AdapterContract {
		return contractTestsRan(row)
	}
	// The go entry of a FULL plan is a declared suite that runs go test with the declaration's flags.
	if row.invocation.Adapter != sessiontest.AdapterGo && row.outcome.Unit != "declared:go" {
		return !strings.HasPrefix(row.outcome.Unit, "go:")
	}
	run, skip, narrowed := goTestNarrowing(row.invocation, row.profile)
	if row.outcome.Slice == sessiontest.SliceWhole {
		return run == "" && !skip && !narrowed
	}
	// The planner gives every numbered slice its -run pattern, and the last one a -skip of the others.
	index, count, ok := numberedSlice(row.outcome.Slice)
	if ok && index == count-1 {
		return run == "" && !narrowed
	}
	return !skip && !narrowed
}

// contractTestsRan refuses a passing file whose own test results do not show it: one that is neither
// a pass nor a skip, or no pass at all.
func contractTestsRan(row reviewRow) bool {
	passed := false
	for _, test := range row.invocation.Tests {
		if test.ID != row.outcome.Unit && !testid.Matches(row.outcome.Unit, test.ID) {
			continue
		}
		switch test.Outcome {
		case "pass":
			passed = true
		case "skip":
		default:
			return false
		}
	}
	return passed
}

// goTestNarrowing reads the -run pattern of a recorded go test command, whether it has a -skip
// pattern (the last numbered slice of a package has one) and whether another flag of it, or of its
// GOFLAGS, makes the command run less than its packages' tests. A -skip of its GOFLAGS or a second
// one is not the slice's own. A program named by -exec need not run
// the test binary; only the CI profile's own confinement is known to.
func goTestNarrowing(invocation *sessiontest.Invocation, profile string) (run string, skip, narrowed bool) {
	arguments := slices.Clone(invocation.Argv)
	own := len(arguments)
	for _, entry := range declaredEnv(invocation) {
		if flags, ok := strings.CutPrefix(entry, "GOFLAGS="); ok {
			arguments = append(arguments, strings.Fields(flags)...)
			// The go command removes quotes and obeys the flag inside them, which the words here hide.
			narrowed = narrowed || strings.ContainsAny(flags, `"'`)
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
			// The go command reads the number as an integer literal, so 00 and 0x0 are zero too.
			count, err := strconv.ParseInt(value, 0, 64)
			narrowed = narrowed || err == nil && count == 0
		case "short", "c", "n":
			narrowed = narrowed || !equals || value != "false"
		case "skip":
			narrowed = narrowed || skip || i >= own
			skip = true
		case "list", "args":
			narrowed = true
		case "exec":
			narrowed = narrowed || profile != sessiontest.ProfileCI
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
			if row.invocation.Adapter == sessiontest.AdapterContract && row.outcome.Slice == key && row.failed {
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
		if row.failed {
			return row.reason, row.receipt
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

// unplannedFailures are the units that failed on the head tree and that no planned unit's coverage
// reads, sorted. Such a unit may hold a selected test under another name (declared:go holds every Go
// package), so its failure is never passed over.
func (e *reviewEvidence) unplannedFailures(planned []sessiontest.Unit) []string {
	read := map[string]bool{}
	for _, unit := range planned {
		read[unit.Unit] = true
		if unit.Adapter == sessiontest.AdapterContract {
			read[instanceUnit(unit)] = true
		}
	}
	failed := []string{}
	for _, name := range slices.Sorted(maps.Keys(e.rows)) {
		if slices.ContainsFunc(e.rows[name], func(row reviewRow) bool {
			return row.failed && !read[name] && !(row.invocation.Adapter == sessiontest.AdapterContract && read["declared:"+row.outcome.Slice])
		}) {
			failed = append(failed, name)
		}
	}
	return failed
}

// sameSlice says a pass with the unit's slice name ran the unit's tests: the same pattern for a
// narrowed Go package, the same partition for a numbered slice, the same instance for a contract
// unit.
func (e *reviewEvidence) sameSlice(unit sessiontest.Unit, row reviewRow) bool {
	if unit.Slice == sessiontest.SliceSelected {
		if row.invocation.Adapter != sessiontest.AdapterGo || unit.Flag != "-run" || unit.Pattern == "" {
			return false
		}
		run, skip, _ := goTestNarrowing(row.invocation, row.profile)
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

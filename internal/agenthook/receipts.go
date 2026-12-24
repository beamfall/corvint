// SPDX-License-Identifier: Apache-2.0

package agenthook

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/Beamfall/corvint/internal/runevidence"
	"github.com/Beamfall/corvint/internal/sessiontest"
)

// Record is one stored run of the tests, in write order.
type Record struct {
	Receipt sessiontest.Receipt
	// SameTool says that the running binary wrote the receipt. Only then can the receipt prove a
	// pass, because another build may have selected or recorded less (AGT-V1-014).
	SameTool bool
	// Damaged marks a record that cannot be read. It may hold a failure that is newer than every
	// record before it (RVD-V1-010).
	Damaged bool
	// Tree is the HEAD tree of a damaged record, or empty when it is not known.
	Tree string
	// Holds reports whether a damaged record may hold a result of unit. Nil holds every unit.
	Holds func(unit string) bool
}

// DecodeRecords returns the corvint-test-run/0 receipts of a run evidence snapshot and the
// records that cannot be read, in write order. log is the store's log, read before the snapshot;
// it has the place of a record that the snapshot could not read. goDir is GoUnitDir of the root,
// and tool is what a receipt of the running binary names.
//
// Ingested reports are left out: they name single tests, and one passing test does not say that
// the unit a plan selected passed.
func DecodeRecords(log []byte, snapshot runevidence.Snapshot, goDir func(string) (string, bool), tool string) []Record {
	var records []Record
	lose := func(tree string, tests []string) {
		records = append(records, Record{Damaged: true, Tree: tree, Holds: holder(tests, goDir)})
	}
	read := func(stored runevidence.Record) {
		if stored.Entry.Profile != runevidence.ProfileReceipt {
			return
		}
		var record Record
		if json.Unmarshal(stored.Data, &record.Receipt) != nil {
			lose(stored.Entry.Tree, stored.Entry.Tests)
			return
		}
		record.SameTool = tool != "" && record.Receipt.Tool == tool
		records = append(records, record)
	}
	stored := map[string]runevidence.Record{}
	for _, record := range snapshot.Records {
		stored[record.Entry.ID] = record
	}
	entries, torn := logEntries(log)
	listed := map[string]bool{}
	for _, entry := range entries {
		listed[entry.ID] = true
		if record, ok := stored[entry.ID]; ok {
			read(record)
		} else if entry.Profile == runevidence.ProfileReceipt {
			// Damaged, gone, or past the bounds of one read.
			lose(entry.Tree, entry.Tests)
		}
	}
	if torn {
		// A writer died or is still in its last line, so the run it lists is not known.
		lose("", nil)
	}
	for _, record := range snapshot.Records {
		if !listed[record.Entry.ID] {
			read(record)
		}
	}
	for _, corrupt := range snapshot.Corrupt {
		if !listed[corrupt.ID] {
			lose("", corrupt.Tests)
		}
	}
	if snapshot.LogUnreadable {
		// The order and the tests of the records are lost until the next run rebuilds the log.
		lose("", nil)
	}
	return records
}

// logEntries decodes the lines of a run evidence log. torn reports a last line without its end. A
// line that does not decode makes the whole log unreadable, which the snapshot says.
func logEntries(log []byte) (entries []runevidence.Entry, torn bool) {
	for line := range bytes.Lines(log) {
		if !bytes.HasSuffix(line, []byte("\n")) {
			return entries, true
		}
		var entry runevidence.Entry
		if json.Unmarshal(line, &entry) == nil && entry.ID != "" {
			entries = append(entries, entry)
		}
	}
	return entries, false
}

// holder reports whether a record with the retention keys tests may hold a result of a unit. It is
// nil, which holds every unit, when the record names no test (RVD-V1-010).
func holder(tests []string, goDir func(string) (string, bool)) func(unit string) bool {
	if len(tests) == 0 {
		return nil
	}
	return func(unit string) bool {
		if goDir == nil && strings.HasPrefix(unit, "go:") {
			return true
		}
		id := sessiontest.UnitTestID(unit, goDir)
		return slices.ContainsFunc(tests, func(key string) bool {
			outcome := sessiontest.Outcome{Unit: key}
			return id != "" && key == id || outcome.Covers(unit) != sessiontest.CoversNothing
		})
	}
}

// mayHold reports whether a damaged record may hold a result of unit on the current tree. Which
// uncommitted bytes it ran on is lost with it.
func (r Record) mayHold(unit string, current sessiontest.SourceIdentity) bool {
	return r.mayBeOf(current) && sessiontest.RunsUnit(unit) && (r.Holds == nil || r.Holds(unit))
}

func (r Record) mayBeOf(current sessiontest.SourceIdentity) bool {
	return r.Damaged && (r.Tree == "" || r.Tree == current.Tree)
}

// sameSource reports whether a receipt was made from exactly the current tree:
// the same HEAD tree and the same dirty bytes (AGT-V1-014).
func sameSource(receipt, current sessiontest.SourceIdentity) bool {
	order := func(paths []sessiontest.PathDigest) []sessiontest.PathDigest {
		return slices.SortedFunc(slices.Values(paths), func(a, b sessiontest.PathDigest) int { return strings.Compare(a.Path, b.Path) })
	}
	return receipt.Tree != "" && receipt.Tree == current.Tree && slices.Equal(order(receipt.Paths), order(current.Paths))
}

// passedWhole reports whether a receipt is one complete passing run of the full
// selection or of the selection against base. It proves no unit by itself: such a run also passes
// when it did not run a selected unit, as for a make target.
func passedWhole(receipt sessiontest.Receipt, base string) bool {
	return receipt.Result == sessiontest.ResultPass && receipt.ShardCount <= 1 && len(receipt.Incomplete) == 0 &&
		(receipt.Scope == sessiontest.ScopeFull || receipt.Scope == sessiontest.ScopeNarrowed && receipt.Base == base)
}

// passedFull reports whether the newest receipts hold a complete passing full run of
// `corvint test` on the current tree. fullRunText says what such a run leaves out. damaged reports
// that a record which may be newer than such a run cannot be read, and foreign that such a run
// does not count because another tool made it.
func passedFull(records []Record, current sessiontest.SourceIdentity) (passed, damaged, foreign bool) {
	for _, record := range slices.Backward(records) {
		if record.mayBeOf(current) {
			return false, true, foreign
		}
		receipt := record.Receipt
		if record.Damaged || !sameSource(receipt.Source, current) {
			continue
		}
		if receipt.Scope == sessiontest.ScopeFull {
			if passedWhole(receipt, "") && !record.SameTool {
				foreign = true
				continue
			}
			return passedWhole(receipt, ""), false, foreign
		}
		if receipt.Result != sessiontest.ResultPass {
			return false, false, foreign
		}
	}
	return false, false, foreign
}

// invocationOutcomes returns the outcomes of one invocation. An exit code that reports a failure
// no outcome names, such as a runner that fails after its last test file, may belong to every
// unit of the invocation, so none of them passed. `go test` also fails for a package it could not
// run, which its NOT_RUN outcome names.
func invocationOutcomes(invocation sessiontest.Invocation) []sessiontest.Outcome {
	explained := slices.ContainsFunc(invocation.Outcomes, func(outcome sessiontest.Outcome) bool {
		switch outcome.Outcome {
		case sessiontest.OutcomePass, sessiontest.OutcomeNoTests, sessiontest.OutcomeExcluded:
			return false
		case sessiontest.OutcomeNotRun:
			return invocation.Adapter == sessiontest.AdapterGo
		}
		return true
	})
	if invocation.Exit == 0 || explained {
		return invocation.Outcomes
	}
	outcomes := slices.Clone(invocation.Outcomes)
	for index := range outcomes {
		outcomes[index].Outcome = sessiontest.OutcomeFail
	}
	return outcomes
}

// lost reports whether a receipt no longer says what its run found: it was too large to store with
// its outcomes, or one of its invocations has none.
func lost(receipt sessiontest.Receipt) bool {
	return sessiontest.OutcomesDropped(receipt.Incomplete) || receipt.Result != sessiontest.ResultPass &&
		slices.ContainsFunc(receipt.Invocations, func(invocation sessiontest.Invocation) bool { return len(invocation.Outcomes) == 0 })
}

// lists reports whether entries, each a unit and a reason, has one for unit.
func lists(entries []string, unit string) bool {
	return slices.ContainsFunc(entries, func(entry string) bool { return strings.HasPrefix(entry+": ", unit+": ") })
}

// proof is what the passing runs of a unit show about its tests (AGT-V1-013). A higher value shows more.
type proof int

const (
	// proofBuilt is a run in which no test of the unit ran.
	proofBuilt proof = iota
	// proofUnrecorded is a go run that does not say whether a test ran.
	proofUnrecorded
	proofRan
)

// proofOf returns what a passing outcome of an invocation shows. The receipt says of each go
// package whether a test ran. Where it does not, only the arguments are left to tell.
func proofOf(invocation sessiontest.Invocation, outcome sessiontest.Outcome) proof {
	switch {
	case outcome.Outcome == sessiontest.OutcomeNoTests || slices.Contains(invocation.Untested, outcome.Unit):
		return proofBuilt
	case invocation.Untested != nil:
		return proofRan
	case matchesNoTest(invocation.Argv):
		return proofBuilt
	case invocation.Adapter == sessiontest.AdapterGo:
		return proofUnrecorded
	}
	return proofRan
}

// matchesNoTest reports whether the arguments of a go run match no test, which is how a selection
// without a test that reaches the change runs (`-run ^$`). The last -run decides.
func matchesNoTest(argv []string) bool {
	pattern := ""
	for index, argument := range argv {
		name, value, joined := strings.Cut(argument, "=")
		if name != "-run" && name != "--run" {
			continue
		}
		if joined {
			pattern = value
		} else if index+1 < len(argv) {
			pattern = argv[index+1]
		}
	}
	return pattern == "^$"
}

// standing is what the records say about the selected units on the current tree.
type standing struct {
	// pending has every unit, true when no passing receipt covers it.
	pending map[string]bool
	// unrun are the units `corvint test` does not run.
	unrun map[string]bool
	// proof is what the runs of the units that are not pending show.
	proof map[string]proof
	// damaged says that a record which cannot be read holds a unit open.
	damaged bool
	// foreign says that a unit is open although a run of another tool passed it.
	foreign bool
	// onlyBuilt says that a unit is open although a later run passed it, because no test ran in it.
	onlyBuilt bool
}

// pendingUnits returns the standing of units. The newest record that says anything about a unit
// decides. A unit passes only on an outcome that covers it, in a receipt of the running binary
// (AGT-V1-014). A run in which no test ran does not clear a failure or a lost result.
func pendingUnits(units []string, base string, records []Record, current *sessiontest.SourceIdentity) standing {
	pending, unrun, shown := map[string]bool{}, map[string]bool{}, map[string]proof{}
	for _, unit := range units {
		pending[unit], unrun[unit] = true, !sessiontest.RunsUnit(unit)
	}
	if current == nil {
		return standing{pending: pending, unrun: unrun, proof: shown}
	}
	held, foreign := map[string]bool{}, map[string]bool{}
	// broken are the units with a failure or a lost result that no later test cleared.
	broken, onlyBuilt := map[string]bool{}, map[string]bool{}
	for _, record := range records {
		if record.Damaged {
			for unit := range pending {
				if record.mayHold(unit, *current) {
					pending[unit], held[unit], broken[unit] = true, true, true
				}
			}
			continue
		}
		receipt := record.Receipt
		if !sameSource(receipt.Source, *current) {
			continue
		}
		// The outcomes that show at least each proof.
		var outcomes [proofRan + 1][]sessiontest.Outcome
		for _, invocation := range receipt.Invocations {
			for _, outcome := range invocationOutcomes(invocation) {
				for level := range proofOf(invocation, outcome) + 1 {
					outcomes[level] = append(outcomes[level], outcome) //nolint:gosec // G602: proofOf returns at most proofRan, the last index
				}
			}
		}
		complete := passedWhole(receipt, base)
		sameBase := receipt.Base == base
		drifted, dropped := sessiontest.SourceDrifted(receipt.Incomplete), lost(receipt)
		for unit := range pending {
			said := unitVerdict(unit, outcomes[proofBuilt], sameBase, complete)
			switch {
			case lists(receipt.Excluded, unit) || said != verdictFailed && lists(receipt.LineNarrowed, unit):
				pending[unit], unrun[unit] = true, true
			case said == verdictFailed:
				pending[unit], unrun[unit], broken[unit] = true, false, true
			case dropped:
				// A failure may be among what is lost, so an older pass no longer counts.
				pending[unit], broken[unit] = true, true
			case said == verdictPassed && !drifted && !record.SameTool:
				foreign[unit] = true
				continue
			case said == verdictPassed && !drifted:
				level := proofRan
				for level > proofBuilt && unitVerdict(unit, outcomes[level], sameBase, complete) != verdictPassed {
					level--
				}
				if level == proofBuilt && broken[unit] {
					onlyBuilt[unit] = true
					continue
				}
				// An older run of its tests on this tree still counts beside a run that only built.
				if pending[unit] || level > shown[unit] {
					shown[unit] = level
				}
				pending[unit], unrun[unit], broken[unit] = false, false, false
			case said == verdictAbsent && complete && record.SameTool:
				// The ci profile runs Go only and names the rest as checks (STR-V0-012).
				unrun[unit] = unrun[unit] || receipt.RunnerProfile != sessiontest.ProfileCI
			default:
				continue
			}
			delete(held, unit)
			delete(foreign, unit)
		}
	}
	closed := func(unit string, _ bool) bool { return !pending[unit] }
	maps.DeleteFunc(foreign, closed)
	maps.DeleteFunc(onlyBuilt, closed)
	return standing{pending: pending, unrun: unrun, proof: shown, damaged: len(held) != 0, foreign: len(foreign) != 0, onlyBuilt: len(onlyBuilt) != 0}
}

// allPassed reports whether pending holds at least one unit and none is open. Only then does
// the end of a turn not hold the turn open (AGT-V1-013).
func allPassed(pending map[string]bool) bool {
	return anyPassed(pending) && !slices.Contains(slices.Collect(maps.Values(pending)), true)
}

// anyPassed reports whether a receipt counted for some unit of pending.
func anyPassed(pending map[string]bool) bool {
	return slices.Contains(slices.Collect(maps.Values(pending)), false)
}

// verdict is what one receipt says about one unit.
type verdict int

const (
	// verdictOpen is a receipt that may have run the unit and proves neither a pass nor a failure.
	verdictOpen verdict = iota
	// verdictAbsent is a receipt without any outcome for the unit.
	verdictAbsent
	verdictPassed
	verdictFailed
)

// unitVerdict reads the outcomes of one receipt that cover unit. A partial run that passed is
// open. sameBase says that the receipt has the base of the plan, and complete that it is one
// complete passing run of the plan.
func unitVerdict(unit string, outcomes []sessiontest.Outcome, sameBase, complete bool) verdict {
	parts, count := map[int]bool{}, 0
	result, whole, doubt := verdictAbsent, false, false
	for _, outcome := range outcomes {
		covers := outcome.Covers(unit)
		if covers == sessiontest.CoversNothing {
			continue
		}
		result = verdictOpen
		failed := outcome.Outcome != sessiontest.OutcomePass && outcome.Outcome != sessiontest.OutcomeNoTests
		if covers == sessiontest.CoversUnknown {
			doubt = doubt || failed
			continue
		}
		if failed {
			return verdictFailed
		}
		switch {
		case covers == sessiontest.CoversInstance:
			whole = whole || complete
		case outcome.Slice == sessiontest.SliceWhole:
			whole = true
		case outcome.Slice == sessiontest.SliceSelected:
			whole = whole || sameBase
		default:
			index, total, found := strings.Cut(outcome.Slice, "/")
			at, indexErr := strconv.Atoi(index)
			of, totalErr := strconv.Atoi(total)
			if found && indexErr == nil && totalErr == nil {
				parts[at], count = true, of
			}
		}
	}
	if whole || count > 0 && len(parts) == count {
		return verdictPassed
	}
	if doubt {
		// The failure may be the unit's, so an older pass no longer counts.
		return verdictFailed
	}
	return result
}

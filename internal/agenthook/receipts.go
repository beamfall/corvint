// SPDX-License-Identifier: Apache-2.0

package agenthook

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/Beamfall/corvint/internal/runevidence"
	"github.com/Beamfall/corvint/internal/sessiontest"
)

// DecodeReceipts returns the corvint-test-run/0 receipts of a run evidence
// snapshot in write order. Ingested reports are left out: they name single
// tests, and one passing test does not say that the unit a plan selected passed.
func DecodeReceipts(snapshot runevidence.Snapshot) []sessiontest.Receipt {
	var receipts []sessiontest.Receipt
	for _, record := range snapshot.Records {
		var receipt sessiontest.Receipt
		if record.Entry.Profile == runevidence.ProfileReceipt && json.Unmarshal(record.Data, &receipt) == nil {
			receipts = append(receipts, receipt)
		}
	}
	return receipts
}

// sameSource reports whether a receipt was made from exactly the current tree:
// the same HEAD tree and the same dirty bytes (AGT-V1-014).
func sameSource(receipt, current sessiontest.SourceIdentity) bool {
	order := func(paths []sessiontest.PathDigest) []sessiontest.PathDigest {
		return slices.SortedFunc(slices.Values(paths), func(a, b sessiontest.PathDigest) int { return strings.Compare(a.Path, b.Path) })
	}
	return receipt.Tree != "" && receipt.Tree == current.Tree && slices.Equal(order(receipt.Paths), order(current.Paths))
}

// passedWhole reports whether a receipt is one complete passing `corvint test` run of the full
// selection or of the selection against base. It proves no unit by itself: such a run also passes
// when it did not run a selected unit, as for a make target.
func passedWhole(receipt sessiontest.Receipt, base string) bool {
	return receipt.Result == sessiontest.ResultPass && receipt.Tool != sessiontest.ToolWatch && receipt.ShardCount <= 1 && len(receipt.Incomplete) == 0 &&
		(receipt.Scope == sessiontest.ScopeFull || receipt.Scope == sessiontest.ScopeNarrowed && receipt.Base == base)
}

// passedFull reports whether the newest receipts hold a complete passing full run of
// `corvint test` on the current tree. fullRunText says what such a run leaves out.
func passedFull(receipts []sessiontest.Receipt, current sessiontest.SourceIdentity) bool {
	for _, receipt := range slices.Backward(receipts) {
		if !sameSource(receipt.Source, current) {
			continue
		}
		if receipt.Scope == sessiontest.ScopeFull {
			return passedWhole(receipt, "")
		}
		if receipt.Result != sessiontest.ResultPass {
			return false
		}
	}
	return false
}

// pendingUnits returns, for each unit, whether no passing receipt covers it on the current tree,
// and which units `corvint test` does not run. The newest receipt that says anything about a unit
// decides. A unit passes only on an outcome that covers it (AGT-V1-014).
func pendingUnits(units []string, base string, receipts []sessiontest.Receipt, current *sessiontest.SourceIdentity) (pending, unrun map[string]bool) {
	pending, unrun = map[string]bool{}, map[string]bool{}
	for _, unit := range units {
		pending[unit], unrun[unit] = true, !sessiontest.RunsUnit(unit)
	}
	if current == nil {
		return pending, unrun
	}
	for _, receipt := range receipts {
		if !sameSource(receipt.Source, *current) {
			continue
		}
		var outcomes []sessiontest.Outcome
		for _, invocation := range receipt.Invocations {
			outcomes = append(outcomes, invocation.Outcomes...)
		}
		complete := passedWhole(receipt, base)
		sameBase := receipt.Base == base && receipt.Tool != sessiontest.ToolWatch
		for unit := range pending {
			// An entry of Excluded is the unit and the reason.
			if slices.ContainsFunc(receipt.Excluded, func(entry string) bool { return strings.HasPrefix(entry+": ", unit+": ") }) {
				pending[unit], unrun[unit] = true, true
				continue
			}
			switch unitVerdict(unit, outcomes, sameBase, complete) {
			case verdictFailed:
				pending[unit], unrun[unit] = true, false
			case verdictPassed:
				pending[unit], unrun[unit] = false, false
			case verdictAbsent:
				// The ci profile runs Go only and names the rest as checks (STR-V0-012).
				unrun[unit] = unrun[unit] || complete && receipt.RunnerProfile != sessiontest.ProfileCI
			}
		}
	}
	return pending, unrun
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

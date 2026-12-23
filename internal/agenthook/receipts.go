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

// passedWhole reports whether a receipt is one complete passing run of the full
// selection or of the selection against base.
func passedWhole(receipt sessiontest.Receipt, base string) bool {
	return receipt.Result == sessiontest.ResultPass && receipt.ShardCount <= 1 && len(receipt.Incomplete) == 0 &&
		(receipt.Scope == sessiontest.ScopeFull || receipt.Scope == sessiontest.ScopeNarrowed && receipt.Base == base)
}

// passedFull reports whether some receipt is a complete passing run of every
// test on the current tree, which leaves nothing pending even without a plan.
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

// pendingUnits returns the units with no passing receipt covering the current
// tree. The newest receipt that says anything about a unit decides.
func pendingUnits(units []string, base string, receipts []sessiontest.Receipt, current *sessiontest.SourceIdentity) map[string]bool {
	pending := map[string]bool{}
	for _, unit := range units {
		pending[unit] = true
	}
	if current == nil {
		return pending
	}
	for _, receipt := range receipts {
		if !sameSource(receipt.Source, *current) {
			continue
		}
		outcomes := map[string][]sessiontest.Outcome{}
		for _, invocation := range receipt.Invocations {
			for _, outcome := range invocation.Outcomes {
				outcomes[outcome.Unit] = append(outcomes[outcome.Unit], outcome)
			}
		}
		whole := passedWhole(receipt, base)
		for unit := range pending {
			switch passed, failed := unitVerdict(outcomes[unit], receipt.Base == base, whole); {
			case failed || slices.Contains(receipt.Excluded, unit):
				pending[unit] = true
			case passed:
				pending[unit] = false
			}
		}
	}
	return pending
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

// unitVerdict reads the outcomes one receipt holds for one unit. A partial run
// that passed is neither passed nor failed.
func unitVerdict(outcomes []sessiontest.Outcome, sameBase, whole bool) (passed, failed bool) {
	parts, count := map[int]bool{}, 0
	complete := false
	for _, outcome := range outcomes {
		if outcome.Outcome != sessiontest.OutcomePass && outcome.Outcome != sessiontest.OutcomeNoTests {
			return false, true
		}
		switch outcome.Slice {
		case sessiontest.SliceWhole:
			complete = true
		case sessiontest.SliceSelected:
			complete = complete || sameBase
		default:
			index, total, found := strings.Cut(outcome.Slice, "/")
			at, indexErr := strconv.Atoi(index)
			of, totalErr := strconv.Atoi(total)
			if found && indexErr == nil && totalErr == nil {
				parts[at], count = true, of
			}
		}
	}
	return whole || complete || count > 0 && len(parts) == count, false
}

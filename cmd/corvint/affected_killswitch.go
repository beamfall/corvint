// SPDX-License-Identifier: Apache-2.0
package main

import (
	"fmt"
	"io"
	"maps"
	"os"
	"slices"

	"github.com/Beamfall/corvint/internal/extevidence"
	"github.com/Beamfall/corvint/internal/gokernel"
	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/typescript"
	"github.com/Beamfall/corvint/internal/testid"
	"github.com/Beamfall/corvint/internal/testrunner/killswitch"
)

// affectedSelectionSwitch reads CORVINT_SELECTION for a command that plans a
// selection. A value outside the grammar is a refusal, so no plan exists to be
// taken for a narrowed one (NMS-V1-008, GHA-V1-009).
func affectedSelectionSwitch() (killswitch.Switch, error) {
	selectionSwitch, err := killswitch.FromEnv(os.Getenv)
	if err != nil {
		return killswitch.Switch{}, &gokernel.Error{Code: killswitch.CodeUnknown, Message: err.Error()}
	}
	return selectionSwitch, nil
}

// affectedPlans reports whether the invocation plans a selection. The other
// forms convert a listing, read the cache, or audit declarations.
func affectedPlans(invocation affectedInvocation) bool {
	return invocation.PlaywrightList == "" && !invocation.CacheStatus && !invocation.OwnershipAudit && invocation.ProposeDataMap == ""
}

// writeAffectedSwitch prints the active switch on stderr. `full` widens the
// plan itself; a runner list changes that runner's tier in the verdict, and the
// unit list is what it would be without it.
func writeAffectedSwitch(stderr io.Writer, selectionSwitch killswitch.Switch) {
	effect := "this plan is not widened by it, corvint test applies it"
	if selectionSwitch.All {
		effect = "this plan selects every test"
	}
	_, _ = fmt.Fprintf(stderr, "corvint affected: KILL-SWITCH %s; %s\n", selectionSwitch.Describe(), effect)
}

// applyAffectedSwitch records the active switch in a planned receipt and
// widens it (NMS-V1-008). With `full` the plan's scope is UNKNOWN with the
// unknown `kill-switch`, the state in which every plan consumer already runs
// everything; the compact verdict says full. A runner list is recorded, and
// drops the narrowing that runner's plan carries beside its units.
func applyAffectedSwitch(receipt any, selectionSwitch killswitch.Switch) any {
	if !selectionSwitch.Active() {
		return receipt
	}
	switch planned := receipt.(type) {
	case affectedReceipt:
		planned.Degradations = append(slices.Clone(planned.Degradations), killswitch.Reason)
		planned.DegradationDetails = affectedSwitchDetails(planned.DegradationDetails, selectionSwitch)
		if selectionSwitch.All {
			planned.Plan.Scope = affected.ScopeUnknown
			planned.Plan.Unknown = affectedSwitchUnknown(planned.Plan.Unknown, selectionSwitch)
		}
		if selectionSwitch.Full(testid.Go) {
			planned.LineSelection = nil
		}
		if selectionSwitch.Full(testid.Playwright) && planned.Advice.TestSelection != nil {
			selection := maps.Clone(planned.Advice.TestSelection)
			selection["state"], selection["state_reason"], selection["selected"] = extevidence.SelectionUnknown, killswitch.Reason, []any{}
			planned.Advice.TestSelection = selection
		}
		return planned
	case playwrightAffectedReceipt:
		if selectionSwitch.Full(testid.Playwright) {
			planned.Plan.Scope = affected.ScopeUnknown
			planned.Plan.Fallback = typescript.PlaywrightFallbackFullSuite
			planned.Plan.Unknown = append(slices.Clone(planned.Plan.Unknown), typescript.PlaywrightUnknown{
				Axis: typescript.PlaywrightAxisSelection, Detail: selectionSwitch.Describe(), Reason: killswitch.Reason,
			})
		}
		return planned
	}
	return receipt
}

func affectedSwitchUnknown(unknown []affected.Unknown, selectionSwitch killswitch.Switch) []affected.Unknown {
	return append(slices.Clone(unknown), affected.Unknown{Reason: killswitch.Reason, Detail: selectionSwitch.Describe()})
}

func affectedSwitchDetails(details map[string]string, selectionSwitch killswitch.Switch) map[string]string {
	merged := map[string]string{killswitch.Reason: selectionSwitch.Describe()}
	maps.Copy(merged, details)
	return merged
}

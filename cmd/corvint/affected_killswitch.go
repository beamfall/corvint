// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Beamfall/corvint/internal/extevidence"
	"github.com/Beamfall/corvint/internal/gokernel"
	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/typescript"
	"github.com/Beamfall/corvint/internal/plansnapshot"
	"github.com/Beamfall/corvint/internal/selectionpolicy"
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

// withConfirmedMisses is selectionSwitch with each runner the committed
// selection policy blocks also sent to its full command: a confirmed miss
// turns its runner's narrowing off through the switch every surface already
// honours (RSP-V0-037). The policy is read at each revision and, when worktree
// is set, in root's working tree; a change can add a block, never remove one
// that its base still holds. Without a policy the switch is returned as it is.
//
// A revision Git says names no commit is left to the planner, which refuses it
// or runs every test, with its own code and text. Any other Git failure blocks
// every runner.
func withConfirmedMisses(ctx context.Context, root string, selectionSwitch killswitch.Switch, worktree bool, revisions ...string) killswitch.Switch {
	gitExecutable, lookErr := exec.LookPath("git")
	git := func(arguments ...string) ([]byte, error) {
		if lookErr != nil {
			return nil, lookErr
		}
		return hermeticGitCommand(ctx, gitExecutable, root, arguments...).Output()
	}
	blocks := selectionpolicy.Read(git, root, worktree, revisions...)
	if blocks.Unreadable != "" {
		held := slices.DeleteFunc(slices.Clone(revisions), func(revision string) bool {
			if revision == "" {
				return true
			}
			_, err := git("rev-parse", "--verify", "--quiet", "--end-of-options", revision+"^{commit}")
			var exit *exec.ExitError
			return errors.As(err, &exit) && exit.ExitCode() == 1
		})
		blocks = selectionpolicy.Read(git, root, worktree, held...)
	}
	return blocks.Apply(selectionSwitch)
}

// affectedConfirmedMisses is withConfirmedMisses for the commits the
// invocation compares. The root's checkout is not what --head plans, and a
// snapshot pins its own commits; one that cannot be read is refused by the
// plan.
func affectedConfirmedMisses(ctx context.Context, invocation affectedInvocation, selectionSwitch killswitch.Switch) killswitch.Switch {
	revisions := []string{invocation.Base, "HEAD"}
	switch {
	case invocation.Head != "":
		revisions[1] = invocation.Head
	case invocation.Snapshot != "":
		name := invocation.Snapshot
		if !filepath.IsAbs(name) {
			name = filepath.Join(invocation.Root, name)
		}
		if snapshot, err := plansnapshot.ReadFile(name); err == nil {
			revisions = append(revisions, snapshot.Base, snapshot.Commit)
		}
	}
	return withConfirmedMisses(ctx, invocation.Root, selectionSwitch, invocation.Head == "", revisions...)
}

// affectedPlans reports whether the invocation plans a selection. The other
// forms convert a listing, read the cache, or audit declarations.
func affectedPlans(invocation affectedInvocation) bool {
	return invocation.PlaywrightList == "" && !invocation.CacheStatus && !invocation.OwnershipAudit && invocation.ProposeDataMap == ""
}

// writeAffectedMiss prints the switch when the policy alone turned it on. It is
// called once there is a plan, so a refusal stays the one document on stderr.
func writeAffectedMiss(stderr io.Writer, selectionSwitch killswitch.Switch) {
	if selectionSwitch.Raw == "" && selectionSwitch.Active() {
		writeAffectedSwitch(stderr, selectionSwitch)
	}
}

// writeAffectedSwitch prints the active switch on stderr. It says what must
// run and that the units the plan lists are not that set.
func writeAffectedSwitch(stderr io.Writer, selectionSwitch killswitch.Switch) {
	effect := "run every test of " + strings.Join(selectionSwitch.Runners, ", ") + "; the units this plan lists are not a complete selection of them"
	if selectionSwitch.All {
		effect = "this plan selects every test; the units it lists are not a complete selection"
	}
	_, _ = fmt.Fprintf(stderr, "corvint affected: KILL-SWITCH %s; %s\n", selectionSwitch.Describe(), effect)
}

// applyAffectedSwitch records the active switch in a planned receipt and
// widens it (NMS-V1-008). The plan's scope is UNKNOWN with the unknown
// `kill-switch`, the state in which every plan consumer already runs
// everything: a plan has one scope for all its runners, so a runner list
// widens it too. Each named runner also loses the narrowing its part of the
// plan carries beside the units; the other runners keep theirs, because their
// own selection is still sound. Jest, Vitest and Minitest have no such part.
// The planned receipt is not edited.
func applyAffectedSwitch(receipt any, selectionSwitch killswitch.Switch) any {
	if !selectionSwitch.Active() {
		return receipt
	}
	switch planned := receipt.(type) {
	case affectedReceipt:
		planned.Degradations = append(slices.Clone(planned.Degradations), killswitch.Reason)
		planned.DegradationDetails = affectedSwitchDetails(planned.DegradationDetails, selectionSwitch)
		planned.Plan.Scope = affected.ScopeUnknown
		planned.Plan.Unknown = affectedSwitchUnknown(planned.Plan.Unknown, selectionSwitch)
		if selectionSwitch.Full(testid.Go) {
			planned.LineSelection = nil
			planned.Advice, planned.Provider.Go = affectedGoInFull(planned.Advice, planned.Provider.Go, affectedInFullReason(selectionSwitch, testid.Go))
		}
		if selectionSwitch.Full(testid.RSpec) {
			planned.Advice.Checks = affectedCommandInFull(planned.Advice.Checks, adviceAdvisoryRSpec, affectedInFullReason(selectionSwitch, testid.RSpec))
		}
		if selectionSwitch.Full(testid.Pytest) {
			planned.Advice.Checks = affectedCommandInFull(planned.Advice.Checks, adviceAdvisoryPytest, affectedInFullReason(selectionSwitch, testid.Pytest))
		}
		if selectionSwitch.Full(testid.Playwright) {
			if planned.Advice.TestSelection != nil {
				selection := maps.Clone(planned.Advice.TestSelection)
				selection["state"], selection["state_reason"], selection["selected"] = extevidence.SelectionUnknown, killswitch.Reason, []any{}
				planned.Advice.TestSelection = selection
			}
			if planned.Plan.E2E != nil {
				e2e := *planned.Plan.E2E
				e2e.Scope, e2e.Unknown = affected.E2EScopeUnknown, affectedSwitchUnknown(e2e.Unknown, selectionSwitch)
				planned.Plan.E2E = &e2e
			}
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

// affectedInFullReason names what turned runner's selection off: the variable
// when its own value does, otherwise the committed selection policy.
func affectedInFullReason(selectionSwitch killswitch.Switch, runner string) string {
	source := selectionpolicy.Path
	if selectionSwitch.Raw == "full" || slices.Contains(selectionSwitch.Named, runner) {
		source = killswitch.Env
	}
	return "runs every test of this runner: " + source + " turns its selection off"
}

// affectedGoInFull makes the Go projection and its advisory command name every
// package with tests. A projection with no module path, or a graph with no Go
// test, stays as it is. More packages than one bundle holds leave no list and
// no command, as they do for a selection.
func affectedGoInFull(advice affectedAdvice, provider affectedGoProvider, reason string) (affectedAdvice, affectedGoProvider) {
	if provider.State == providerStateModuleUnknown || len(provider.all) == 0 {
		return advice, provider
	}
	const missing = "NO_ADVISORY_GO_COMMAND: provider.go.state is "
	narrowed := adviceAdvisoryGoTest + " " + shellQuoteJoin(provider.Packages)
	at := slices.IndexFunc(advice.Checks, func(check affectedCheck) bool {
		return check.Source == adviceSourcePlan && check.Command == narrowed
	})
	advice.Checks = slices.Clone(advice.Checks)
	if at >= 0 {
		advice.Checks = slices.Delete(advice.Checks, at, at+1)
	} else {
		at = len(advice.Checks)
	}
	stale := missing + provider.State
	advice.Unknown = slices.DeleteFunc(slices.Clone(advice.Unknown), func(line string) bool { return line == stale })
	if len(provider.all) > providerMaxPackagePatterns {
		provider.Packages, provider.State = []string{}, providerStateBoundExceeded
		advice.Unknown = sortedUniqueStrings(append(advice.Unknown, missing+provider.State))
		return advice, provider
	}
	provider.Packages, provider.State = provider.all, providerStateRunnable
	advice.Checks = slices.Insert(advice.Checks, at, affectedCheck{
		Command: adviceAdvisoryGoTest + " " + shellQuoteJoin(provider.all), Kind: adviceKindAdvisory, Reason: reason, Source: adviceSourcePlan,
	})
	return advice, provider
}

// affectedCommandInFull drops the file operands of a runner's advisory
// command. The operands are quoted repository paths that start with "./".
func affectedCommandInFull(checks []affectedCheck, runner, reason string) []affectedCheck {
	checks = slices.Clone(checks)
	for index, check := range checks {
		if check.Source != adviceSourcePlan {
			continue
		}
		if prefix, _, found := strings.Cut(check.Command, runner+" './"); found {
			checks[index].Command, checks[index].Reason = prefix+runner, reason
		}
	}
	return checks
}

func affectedSwitchUnknown(unknown []affected.Unknown, selectionSwitch killswitch.Switch) []affected.Unknown {
	return append(slices.Clone(unknown), affected.Unknown{Reason: killswitch.Reason, Detail: selectionSwitch.Describe()})
}

func affectedSwitchDetails(details map[string]string, selectionSwitch killswitch.Switch) map[string]string {
	merged := map[string]string{killswitch.Reason: selectionSwitch.Describe()}
	maps.Copy(merged, details)
	return merged
}

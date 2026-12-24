// SPDX-License-Identifier: Apache-2.0

package main

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Beamfall/corvint/internal/runevidence"
	"github.com/Beamfall/corvint/internal/sessiontest"
	"github.com/Beamfall/corvint/internal/testid"
	"github.com/Beamfall/corvint/internal/testrunner/contract"
	"github.com/Beamfall/corvint/internal/testrunner/killswitch"
)

// Reasons that evidence is not usable. Each one leaves a runner NOT_RUN.
const (
	reasonStoreMissing     = "run-evidence-missing"
	reasonStoreDamaged     = "run-evidence-corrupt"
	reasonSelfReported     = "run-evidence-self-reported"
	reasonManifestMissing  = "manifest-missing"
	reasonOrphan           = "receipt-without-manifest"
	reasonSuperseded       = "run-evidence-superseded"
	reasonManifestDamaged  = "manifest-unreadable"
	reasonRunPartial       = "run-partial"
	reasonBuildStale       = "build-not-the-measured-commit"
	reasonSourceModified   = "source-modified"
	reasonPlanMissing      = "plan-run-missing"
	reasonPlanStale        = "plan-run-stale"
	reasonPlanRepeated     = "plan-run-repeated"
	reasonBaselineMissing  = "baseline-run-missing"
	reasonBaselineRepeated = "baseline-run-repeated"
)

// maxManifests bounds one manifest directory.
const maxManifests = 4096

// recordedRun is one manifest with every stored receipt that binds it.
type recordedRun struct {
	manifest sessiontest.Manifest
	receipts []sessiontest.Receipt
	// result is Verify's own answer over the receipts, never a receipt's word.
	result string
	// reportDir is where replay.sh keeps what the run's command reported.
	reportDir string
	// unusable says why the run cannot be read as evidence; empty when it can.
	unusable string
}

type evidence struct {
	// byHead holds the runs of each commit in manifest digest order.
	byHead map[string][]recordedRun
	// problems are the damaged or missing inputs, each "reason: detail".
	problems []string
	// damaged is set when an input could not be read whole, so what it held
	// is unknown and no runner can pass on the rest.
	damaged bool
}

// loadEvidence reads the run evidence stores and the plan manifests. commit is
// the Corvint commit under measurement: a run another build produced is stale.
func loadEvidence(stores, manifests []string, commit string) (evidence, error) {
	found := evidence{byHead: map[string][]recordedRun{}}
	plans, names, err := found.loadManifests(manifests)
	if err != nil {
		return found, err
	}
	receipts, orphans := map[string][]sessiontest.Receipt{}, 0
	for _, dir := range stores {
		snapshot, err := runevidence.Store{Dir: dir}.Read()
		if err != nil {
			found.problem(reasonStoreMissing, "%s: %v", dir, err)
			continue
		}
		if !snapshot.Present() {
			found.problem(reasonStoreMissing, "%s holds no run evidence", dir)
			continue
		}
		if len(snapshot.Corrupt) != 0 || snapshot.LogUnreadable {
			found.problem(reasonStoreDamaged, "%s: %d damaged records, log unreadable: %t", dir, len(snapshot.Corrupt), snapshot.LogUnreadable)
		}
		for _, record := range snapshot.Records {
			if record.Entry.Profile != runevidence.ProfileReceipt {
				// Another tool's report, ingested: nothing Corvint observed.
				found.problem(reasonSelfReported, "%s: record %s is %s", dir, record.Entry.ID, record.Entry.Profile)
				continue
			}
			receipt, err := sessiontest.ReadReceipt(filepath.Join(dir, "records", record.Entry.ID+".json"))
			if err != nil {
				found.problem(reasonStoreDamaged, "%s: %v", dir, err)
				continue
			}
			if _, ok := plans[receipt.ManifestDigest]; !ok {
				orphans++
				continue
			}
			receipts[receipt.ManifestDigest] = append(receipts[receipt.ManifestDigest], receipt)
		}
	}
	if orphans != 0 {
		found.problem(reasonOrphan, "%d receipts bind a manifest %s does not hold", orphans, strings.Join(manifests, ", "))
	}
	digests := make([]string, 0, len(plans))
	for id := range plans {
		digests = append(digests, id)
	}
	slices.Sort(digests)
	for _, id := range digests {
		run := recordedRun{manifest: plans[id], reportDir: strings.TrimSuffix(names[id], ".json") + ".report"}
		var superseded int
		run.receipts, superseded = dropSuperseded(receipts[id])
		if superseded != 0 {
			found.problem(reasonSuperseded, "%d INCOMPLETE receipts of manifest %s, which another run completed", superseded, id)
		}
		var reasons []string
		run.result, reasons = sessiontest.Verify(run.manifest, id, run.receipts, nil)
		producer := run.manifest.Producer
		switch {
		case producer == nil || producer.CommitState != "clean" || producer.Commit != commit:
			run.unusable = reasonBuildStale
		case len(run.manifest.Source.Paths) != 0:
			run.unusable = reasonSourceModified
		case run.result != sessiontest.ResultPass && run.result != sessiontest.ResultFail:
			run.unusable = reasonRunPartial + ": " + strings.Join(reasons[:min(len(reasons), 1)], "")
		}
		head := run.manifest.Source.Head
		found.byHead[head] = append(found.byHead[head], run)
	}
	return found, nil
}

// dropSuperseded leaves out an INCOMPLETE receipt when another run of the same
// shard ended with a result, so that a rerun can repair a run the host cut
// off. A test or build that failed before the cut must fail in the other run
// too: otherwise both receipts stay, and the run is refused as recorded twice.
func dropSuperseded(receipts []sessiontest.Receipt) (kept []sessiontest.Receipt, superseded int) {
	for _, receipt := range receipts {
		repaired := receipt.Result == sessiontest.ResultIncomplete && slices.ContainsFunc(receipts, func(other sessiontest.Receipt) bool {
			return other.ShardIndex == receipt.ShardIndex && other.Result != sessiontest.ResultIncomplete && containsAll(failures(other), failures(receipt))
		})
		if repaired {
			superseded++
			continue
		}
		kept = append(kept, receipt)
	}
	return kept, superseded
}

// failures are the units of the receipt with an observed failure.
func failures(receipt sessiontest.Receipt) map[string]bool {
	failed := map[string]bool{}
	for _, invocation := range receipt.Invocations {
		for _, outcome := range invocation.Outcomes {
			if slices.Contains([]string{sessiontest.OutcomeFail, sessiontest.OutcomeBuildFailed, sessiontest.OutcomeTimedOut}, outcome.Outcome) {
				failed[outcome.Unit+" "+outcome.Slice] = true
			}
		}
	}
	return failed
}

func containsAll(set, wanted map[string]bool) bool {
	for name := range wanted {
		if !set[name] {
			return false
		}
	}
	return true
}

func (e *evidence) problem(reason, format string, args ...any) {
	if !slices.Contains([]string{reasonSelfReported, reasonOrphan, reasonSuperseded}, reason) {
		e.damaged = true
	}
	e.problems = append(e.problems, reason+": "+fmt.Sprintf(format, args...))
}

// loadManifests reads the plans of every clone and the file each came from. One plan under two names is
// refused: its run would be counted twice or paired with itself.
func (e *evidence) loadManifests(dirs []string) (plans map[string]sessiontest.Manifest, names map[string]string, err error) {
	plans, names = map[string]sessiontest.Manifest{}, map[string]string{}
	held := 0
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			e.problem(reasonManifestMissing, "%v", err)
			continue
		}
		if held += len(entries); held > maxManifests {
			return nil, nil, refuse("too-many-manifests", "%s brings the entries to %d, the limit is %d", dir, held, maxManifests)
		}
		for _, entry := range entries {
			if filepath.Ext(entry.Name()) != ".json" {
				continue
			}
			name := filepath.Join(dir, entry.Name())
			manifest, id, err := sessiontest.ReadManifest(name)
			if err != nil {
				e.problem(reasonManifestDamaged, "%v", err)
				continue
			}
			if first, ok := names[id]; ok {
				return nil, nil, refuse("manifest-repeated", "%s and %s are the same manifest %s", first, name, id)
			}
			plans[id], names[id] = manifest, name
		}
	}
	return plans, names, nil
}

// planRun is the one usable run of the PR's own plan. A run under the kill
// switch is never one: its plan was forced.
func (e evidence) planRun(pull pullRequest) (recordedRun, string) {
	var match []recordedRun
	stale := ""
	for _, run := range e.byHead[pull.HeadSHA] {
		switch {
		case run.manifest.KillSwitch != "" || run.manifest.Base == "":
		case run.manifest.Base != pull.BaseSHA:
			stale = reasonPlanStale
		case run.unusable != "":
			stale = run.unusable
		default:
			match = append(match, run)
		}
	}
	return only(match, stale, reasonPlanMissing, reasonPlanRepeated)
}

// baselineRun is the one usable full run of the runner at the PR's head: a run
// the kill switch forced, else a FULL plan run.
func (e evidence) baselineRun(runner string, pull pullRequest) (recordedRun, string) {
	forced, unusable := e.usable(pull.HeadSHA, forcedFor(runner))
	if len(forced) != 0 {
		return only(forced, "", "", reasonBaselineRepeated)
	}
	full, stale := e.usable(pull.HeadSHA, func(manifest sessiontest.Manifest) bool { return manifest.Scope == sessiontest.ScopeFull })
	return only(full, cmp.Or(stale, unusable), reasonBaselineMissing, reasonBaselineRepeated)
}

// forcedRun is the one usable run the kill switch forced to the runner's full
// command. The PR's own plan is never one, even when it ran in full: comparing
// a run with itself always agrees (NMS-V1-011).
func (e evidence) forcedRun(runner string, pull pullRequest) (recordedRun, string) {
	forced, unusable := e.usable(pull.HeadSHA, forcedFor(runner))
	return only(forced, unusable, reasonBaselineMissing, reasonBaselineRepeated)
}

// usable returns the runs at head that match, and why a matching run was left
// out.
func (e evidence) usable(head string, match func(sessiontest.Manifest) bool) (runs []recordedRun, unusable string) {
	for _, run := range e.byHead[head] {
		switch {
		case !match(run.manifest):
		case run.unusable != "":
			unusable = run.unusable
		default:
			runs = append(runs, run)
		}
	}
	return runs, unusable
}

func forcedFor(runner string) func(sessiontest.Manifest) bool {
	return func(manifest sessiontest.Manifest) bool { return forcedFull(manifest.KillSwitch, runner) }
}

// forcedFull reports whether the kill switch a manifest states forced runner
// to its full command. The manifest holds the sentence of Switch.Describe,
// which carries the raw value; one that does not parse forced nothing.
func forcedFull(described, runner string) bool {
	_, rest, _ := strings.Cut(described, killswitch.Env+"=")
	raw, _, _ := strings.Cut(rest, " ")
	selection, err := killswitch.Parse(raw)
	return err == nil && selection.Full(runner)
}

// only refuses to choose between two runs: picking one could pick the better.
func only(runs []recordedRun, stale, missing, repeated string) (recordedRun, string) {
	switch {
	case len(runs) == 1:
		return runs[0], ""
	case len(runs) > 1:
		return recordedRun{}, repeated
	case stale != "":
		return recordedRun{}, stale
	}
	return recordedRun{}, missing
}

// runnerUnit is one unit of a run that belongs to the measured runner.
type runnerUnit struct {
	// id is the comparable unit: a Go package or a test file.
	id      string
	tier    string
	reason  string
	outcome string
	// durationMs is nil when nothing measured the unit's own time.
	durationMs *int64
	// slice marks a Go package narrowed to some of its tests.
	slice bool
}

// languages maps a runner to the language whose declared full command runs it.
var languages = map[string]string{
	testid.Go: "go", testid.Vitest: "typescript", testid.Jest: "typescript", testid.Playwright: "typescript",
	testid.Pytest: "python", testid.RSpec: "ruby", testid.Minitest: "ruby",
}

// ownedBy reports whether a unit belongs to runner. A declared command belongs
// to every runner of its language, because it runs them together.
func ownedBy(runner, adapter, unit, slice string) bool {
	switch adapter {
	case sessiontest.AdapterGo:
		return runner == testid.Go
	case sessiontest.AdapterContract:
		owner, _, _ := strings.Cut(slice, "@")
		return owner == runner
	case sessiontest.AdapterProvider:
		parts := strings.SplitN(unit, ":", 3)
		return len(parts) == 3 && parts[1] == runner
	case sessiontest.AdapterDeclared:
		name := strings.TrimPrefix(unit, "declared:")
		owner, _, _ := strings.Cut(name, "@")
		return owner == runner || name == languages[runner]
	}
	return false
}

// ownResult is the pass or fail of the runner's own part of the run. The run's
// result covers every runner in it, so it is not this runner's. ran is false
// when the run held nothing for the runner.
func (r recordedRun) ownResult(runner string) (result string, ran bool) {
	result = sessiontest.ResultPass
	for _, receipt := range r.receipts {
		for _, invocation := range receipt.Invocations {
			owned := false
			for _, outcome := range invocation.Outcomes {
				if !ownedBy(runner, invocation.Adapter, outcome.Unit, outcome.Slice) {
					continue
				}
				owned = true
				switch outcome.Outcome {
				case sessiontest.OutcomePass, sessiontest.OutcomeNoTests, sessiontest.OutcomeExcluded:
				default:
					result = sessiontest.ResultFail
				}
			}
			if owned && invocation.Exit != 0 {
				result = sessiontest.ResultFail
			}
			ran = ran || owned
		}
	}
	return result, ran
}

// units lists what the run executed for runner, with the tier it ran at.
func (r recordedRun) units(runner string) []runnerUnit {
	outcomes, tiers := map[string]sessiontest.Outcome{}, map[string][2]string{}
	reported := map[string]string{}
	for _, receipt := range r.receipts {
		for _, invocation := range receipt.Invocations {
			for _, outcome := range invocation.Outcomes {
				outcomes[outcome.Unit+" "+outcome.Slice] = outcome
			}
			if invocation.Instance == "" {
				continue
			}
			tiers[invocation.Instance] = [2]string{invocation.Tier, invocation.ExactReason}
			if owner, _, _ := strings.Cut(invocation.Instance, "@"); owner == runner {
				for _, result := range invocation.Tests {
					if id, err := testid.Parse(result.ID); err == nil {
						reported[id.FileLevel().String()] = result.Outcome
					}
				}
			}
		}
	}
	full := r.manifest.Scope == sessiontest.ScopeFull
	units := []runnerUnit{}
	for _, unit := range r.manifest.Units {
		outcome := outcomes[unit.Key()]
		entry := runnerUnit{id: unit.Unit, reason: unit.Reason, outcome: outcome.Outcome, durationMs: outcome.DurationMs, slice: unit.Slice == sessiontest.SliceSelected}
		if !ownedBy(runner, unit.Adapter, unit.Unit, unit.Slice) {
			continue
		}
		switch unit.Adapter {
		case sessiontest.AdapterGo:
			if outcome.Outcome == sessiontest.OutcomeNoTests || outcome.Outcome == sessiontest.OutcomeExcluded {
				continue
			}
			entry.tier = contract.TierFile
			if strings.HasPrefix(r.manifest.LineIndex, "NARROWED ") {
				entry.tier = contract.TierLine
			}
		case sessiontest.AdapterContract:
			entry.tier = tiers[unit.Slice][0]
			entry.reason = tiers[unit.Slice][1]
			delete(reported, unit.Unit)
		case sessiontest.AdapterProvider:
			entry.tier, entry.reason = contract.TierFull, "provider-runs-the-whole-suite"
			if runner == testid.Playwright {
				entry.tier = contract.TierFlow
			}
		case sessiontest.AdapterDeclared:
			entry.tier = contract.TierFull
			if entry.reason == "" {
				entry.reason = "declared-full-command"
			}
		}
		if full {
			entry.tier, entry.reason = contract.TierFull, r.manifest.Reason
		}
		units = append(units, entry)
	}
	// A test file the runner reported and no unit covers belongs to the suite,
	// and nothing recorded its time.
	for id, outcome := range reported {
		units = append(units, runnerUnit{id: id, tier: contract.TierFull, outcome: outcome})
	}
	return units
}

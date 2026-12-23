// SPDX-License-Identifier: Apache-2.0

package main

import (
	"cmp"
	"math"
	"slices"

	"github.com/Beamfall/corvint/internal/sessiontest"
	"github.com/Beamfall/corvint/internal/testduration"
	"github.com/Beamfall/corvint/internal/testrunner/contract"
)

const (
	reportProfile = "narrowing-measurement/0"

	statusPass        = "PASS"
	statusFail        = "FAIL"
	statusPublishOnly = "PUBLISH-ONLY"
	statusInvalid     = "INVALID"
	statusNotRun      = "NOT_RUN"

	costMeasured    = "MEASURED"
	costNotMeasured = "NOT_MEASURED"

	reasonRateLow        = "narrowing-rate-below-bar"
	reasonCostHigh       = "cost-ratio-above-bar"
	reasonCostMissing    = "cost-ratio-not-measured"
	reasonExcludedShare  = "excluded-share-over-cap"
	reasonEvidenceAbsent = "evidence-incomplete"

	excludedNoSelection = "no-selection-for-runner"
	excludedUnbuilt     = "baseline-did-not-build"

	// barLink is the statement NMS-V1-002 requires in every report.
	barLink = "The two bars are linked: at exactly 60 percent narrowed, a median cost ratio of 50 percent or less " +
		"needs more than 83 percent of the narrowed PRs at 50 percent or less, because a PR that is not narrowed counts as 100 percent."
)

// pullResult is one measured PR.
type pullResult struct {
	Number   int    `json:"number"`
	HeadSHA  string `json:"headSha"`
	Tier     string `json:"tier"`
	Narrowed bool   `json:"narrowed"`
	// FullReason is why the runner did not narrow.
	FullReason string `json:"fullReason,omitempty"`
	// SelectedUnits of SuiteUnits is the selection size in packages or files.
	SelectedUnits int `json:"selectedUnits"`
	SuiteUnits    int `json:"suiteUnits"`
	// SlicesChargedWhole counts Go packages narrowed to some of their tests
	// and charged at the whole package's time, which overstates their cost.
	SlicesChargedWhole int                 `json:"slicesChargedWhole"`
	Cost               testduration.Figure `json:"cost"`
	// CostReason is why a command-report gave no ratio; ReportSHA256 names the
	// report a ratio came from (NMS-V1-002).
	CostReason   string `json:"costReason,omitempty"`
	ReportSHA256 string `json:"reportSha256,omitempty"`
	// unitsOutsideSuite counts selected units the full run does not name.
	unitsOutsideSuite int
}

// pullReason names a PR that was not measured.
type pullReason struct {
	Number int    `json:"number"`
	Reason string `json:"reason"`
}

// fallback lists the PRs that ran the runner's full suite for one reason.
type fallback struct {
	Reason       string `json:"reason"`
	PullRequests []int  `json:"pullRequests"`
}

// runnerReport is the measurement of one runner at one Corvint commit.
type runnerReport struct {
	Profile    string   `json:"profile"`
	Runner     string   `json:"runner"`
	Status     string   `json:"status"`
	Reasons    []string `json:"reasons"`
	Commit     string   `json:"commit"`
	Repository string   `json:"repository"`
	PinSHA     string   `json:"pinSha"`

	BarSHA256       string     `json:"barSha256"`
	BarFreezeCommit string     `json:"barFreezeCommit"`
	Thresholds      thresholds `json:"thresholds"`
	BarLink         string     `json:"barLink"`

	// FaultProof is evaluated before any number below it (NMS-V1-004).
	FaultProof faultProof `json:"faultProof"`
	// ExcludedTestShare is null when no baseline states it.
	ExcludedTestShare *float64 `json:"excludedTestShare"`

	ListedPullRequests   int      `json:"listedPullRequests"`
	MeasuredPullRequests int      `json:"measuredPullRequests"`
	NarrowedPullRequests int      `json:"narrowedPullRequests"`
	NarrowingRate        *float64 `json:"narrowingRate"`
	// NarrowingRateWilson95 is the 95 percent Wilson interval of the rate.
	NarrowingRateWilson95 []float64 `json:"narrowingRateWilson95"`
	CostStatus            string    `json:"costStatus"`
	CostRatioMedian       *float64  `json:"costRatioMedian"`
	CostNotMeasured       int       `json:"costNotMeasured"`

	Fallbacks            []fallback   `json:"fallbacks"`
	ExcludedPullRequests []pullReason `json:"excludedPullRequests"`
	NotRunPullRequests   []pullReason `json:"notRunPullRequests"`
	InputProblems        []string     `json:"inputProblems"`
	PullRequests         []pullResult `json:"pullRequests"`
}

// measureRunner measures one runner over its frozen list. It judges in this
// order: the miss proof (NMS-V1-004), the excluded-test share, whether every
// input is there, the sample size, and only then the two bars. A PASS needs
// all of them.
func measureRunner(bar loadedBar, entry barRunner, list replayList, found evidence, proof faultProof, commit string) runnerReport {
	report := runnerReport{
		Profile: reportProfile, Runner: entry.Runner, Reasons: []string{}, Commit: commit, Repository: entry.Repository, PinSHA: entry.PinSHA,
		BarSHA256: bar.SHA256, BarFreezeCommit: bar.FreezeCommit, Thresholds: bar.Thresholds, BarLink: barLink, FaultProof: proof,
		ListedPullRequests: len(list.PullRequests), NarrowingRateWilson95: []float64{}, CostStatus: costNotMeasured, Fallbacks: []fallback{},
		ExcludedPullRequests: []pullReason{}, NotRunPullRequests: []pullReason{}, InputProblems: append([]string{}, found.problems...), PullRequests: []pullResult{},
	}
	for _, pull := range list.PullRequests {
		result, excluded, missing := measureEntry(entry, pull, found)
		switch {
		case missing != "":
			report.NotRunPullRequests = append(report.NotRunPullRequests, pullReason{pull.Number, missing})
		case excluded != "":
			report.ExcludedPullRequests = append(report.ExcludedPullRequests, pullReason{pull.Number, excluded})
		default:
			report.PullRequests = append(report.PullRequests, result)
		}
	}
	report.summarize()
	report.Status, report.Reasons = judge(bar.Thresholds, list, found, report)
	return report
}

// summarize computes every figure that follows from the measured PRs and from
// the fault proof. `release` computes them again from a report it reads.
func (r *runnerReport) summarize() {
	r.MeasuredPullRequests, r.NarrowedPullRequests, r.CostNotMeasured = len(r.PullRequests), 0, 0
	r.Fallbacks, r.NarrowingRate, r.NarrowingRateWilson95 = []fallback{}, nil, []float64{}
	r.CostStatus, r.CostRatioMedian, r.ExcludedTestShare = costNotMeasured, nil, nil
	figures := make([]testduration.Figure, 0, len(r.PullRequests))
	for _, result := range r.PullRequests {
		figures = append(figures, result.Cost)
		if result.Cost.Ratio == nil {
			r.CostNotMeasured++
		}
		if result.Narrowed {
			r.NarrowedPullRequests++
			continue
		}
		at := slices.IndexFunc(r.Fallbacks, func(f fallback) bool { return f.Reason == result.FullReason })
		if at < 0 {
			at = len(r.Fallbacks)
			r.Fallbacks = append(r.Fallbacks, fallback{Reason: result.FullReason})
		}
		r.Fallbacks[at].PullRequests = append(r.Fallbacks[at].PullRequests, result.Number)
	}
	if n := r.MeasuredPullRequests; n != 0 {
		rate := float64(r.NarrowedPullRequests) / float64(n)
		r.NarrowingRate = &rate
		lower, upper := wilson(r.NarrowedPullRequests, n)
		r.NarrowingRateWilson95 = []float64{lower, upper}
	}
	if median, ok := testduration.Median(figures); ok {
		r.CostStatus, r.CostRatioMedian = costMeasured, median
	}
	if proof := r.FaultProof; proof.SuiteTests > 0 {
		share := float64(proof.ExcludedTests) / float64(proof.SuiteTests)
		r.ExcludedTestShare = &share
	}
}

func judge(bar thresholds, list replayList, found evidence, report runnerReport) (string, []string) {
	proof := report.FaultProof
	switch {
	case proof.Reason == reasonMiss:
		return statusFail, []string{reasonMiss}
	case proof.ExcludedTests*100 > bar.ExcludedPercent*proof.SuiteTests:
		return statusInvalid, []string{reasonExcludedShare}
	case proof.Reason == reasonProofUnbound || proof.Reason == reasonProofStale:
		// The verdict is zero-miss, for a build nobody can name or for
		// another one: evidence is missing, not a miss.
		return statusNotRun, []string{proof.Reason}
	case proof.Reason != "":
		return statusFail, []string{proof.Reason}
	case proof.Status != proofZeroMiss || proof.SuiteTests == 0:
		return statusFail, []string{reasonProofMissing}
	case found.damaged || len(report.NotRunPullRequests) != 0:
		return statusNotRun, []string{reasonEvidenceAbsent}
	case list.Status != "OK" || report.MeasuredPullRequests < bar.MinimumPullRequests:
		return statusInvalid, []string{reasonTooSmall}
	case !slices.Contains(blocking, report.Runner):
		return statusPublishOnly, []string{}
	}
	reasons := []string{}
	if report.NarrowedPullRequests*100 < bar.NarrowedPercent*report.MeasuredPullRequests {
		reasons = append(reasons, reasonRateLow)
	}
	switch {
	case report.CostRatioMedian == nil:
		reasons = append(reasons, reasonCostMissing)
	case *report.CostRatioMedian*100 > float64(bar.CostRatioPercent):
		reasons = append(reasons, reasonCostHigh)
	}
	if len(reasons) != 0 {
		return statusFail, reasons
	}
	return statusPass, reasons
}

// measurePull compares the PR's plan run with the full run at the same head by
// the times in the run evidence.
func measurePull(runner string, pull pullRequest, found evidence) (result pullResult, excluded, missing string) {
	return measureEntry(barRunner{Runner: runner, BaselineForm: formTestDurations}, pull, found)
}

// measureEntry is measurePull with the times the bar's baseline form names.
func measureEntry(entry barRunner, pull pullRequest, found evidence) (result pullResult, excluded, missing string) {
	runner := entry.Runner
	full, missing := found.baselineRun(runner, pull)
	if missing != "" {
		return result, "", missing
	}
	plan, missing := found.planRun(pull)
	if missing != "" {
		return result, "", missing
	}
	suite := map[string]*int64{}
	for _, unit := range full.units(runner) {
		if unit.outcome == sessiontest.OutcomeBuildFailed || unit.outcome == sessiontest.OutcomeTimedOut {
			return result, excludedUnbuilt, ""
		}
		if unit.slice {
			return result, "", reasonBaselineMissing
		}
		// A package placed as several slices has one time per slice.
		sum, ok := suite[unit.id]
		switch {
		case !ok:
			suite[unit.id] = unit.durationMs
		case sum == nil || unit.durationMs == nil:
			suite[unit.id] = nil
		default:
			total := *sum + *unit.durationMs
			suite[unit.id] = &total
		}
	}
	if len(suite) == 0 {
		return result, "", reasonBaselineMissing
	}
	units := plan.units(runner)
	if len(units) == 0 {
		return result, excludedNoSelection, ""
	}
	result = pullResult{Number: pull.Number, HeadSHA: pull.HeadSHA, SuiteUnits: len(suite)}
	result.Tier, result.FullReason = widest(units)
	selected, seen := []*int64{}, map[string]bool{}
	for _, unit := range units {
		if unit.slice {
			result.SlicesChargedWhole++
		}
		if !seen[unit.id] {
			seen[unit.id] = true
			// A unit the baseline does not hold has no baseline time.
			duration, held := suite[unit.id]
			if !held {
				result.unitsOutsideSuite++
			}
			selected = append(selected, duration)
		}
	}
	result.SelectedUnits = len(selected)
	result.Narrowed = narrowedTier(result.Tier)
	if result.Narrowed {
		result.FullReason = ""
		if entry.BaselineForm == formCommandReport {
			result.chargeReport(entry, pull, full, units)
			return result, "", ""
		}
		durations := make([]*int64, 0, len(suite))
		for _, duration := range suite {
			durations = append(durations, duration)
		}
		result.Cost = testduration.Cost(selected, durations)
		return result, "", ""
	}
	if result.FullReason == "" {
		result.FullReason = "tier " + cmp.Or(result.Tier, "not recorded")
	}
	one := 1.0
	result.Cost = testduration.Figure{Ratio: &one, Label: "not narrowed: counted as 100 percent"}
	return result, "", ""
}

// widest is the tier a run counts at, with the reason of the unit that set it.
func widest(units []runnerUnit) (tier, reason string) {
	tier = contract.TierLine
	for _, unit := range units {
		if tierRank(unit.tier) > tierRank(tier) {
			tier, reason = unit.tier, unit.reason
		}
	}
	return tier, reason
}

func narrowedTier(tier string) bool {
	return tier == contract.TierLine || tier == contract.TierFile
}

// tierRank orders the tiers from narrowest to widest; an unknown one is full.
func tierRank(tier string) int {
	if at := slices.Index([]string{contract.TierLine, contract.TierFile, contract.TierFlow}, tier); at >= 0 {
		return at
	}
	return 3
}

// wilson returns the 95 percent Wilson score interval for k events in n.
func wilson(k, n int) (lower, upper float64) {
	const z = 1.959963984540054
	p, nn := float64(k)/float64(n), float64(n)
	denominator := 1 + z*z/nn
	center := p + z*z/(2*nn)
	margin := z * math.Sqrt(p*(1-p)/nn+z*z/(4*nn*nn))
	round := func(x float64) float64 { return math.Round(x*1e6) / 1e6 }
	return round(math.Max(0, (center-margin)/denominator)), round(math.Min(1, (center+margin)/denominator))
}

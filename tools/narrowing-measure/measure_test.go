// SPDX-License-Identifier: Apache-2.0

package main

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/sessiontest"
	"github.com/Beamfall/corvint/internal/testid"
	"github.com/Beamfall/corvint/internal/testrunner/contract"
)

func wantStatus(t *testing.T, report runnerReport, status string, reasons ...string) {
	t.Helper()
	if report.Status != status || !slices.Equal(report.Reasons, reasons) {
		t.Fatalf("status %s %v, want %s %v; NOT_RUN %v", report.Status, report.Reasons, status, reasons, report.NotRunPullRequests)
	}
}

func TestNMSV1001NarrowingRate(t *testing.T) {
	list := fixtureList(100)
	for _, runner := range blocking {
		wantStatus(t, measureFixture(runner, list, inMemory(t, runner, list, 60, 3, nil), goodProof()), statusPass)
	}
	report := measureFixture(testid.Pytest, list, inMemory(t, testid.Pytest, list, 55, 3, nil), goodProof())
	wantStatus(t, report, statusFail, reasonRateLow)
	if *report.NarrowingRate != 0.55 {
		t.Fatalf("rate is %v", *report.NarrowingRate)
	}
}

func TestNMSV1001FlowAndFullTiersAreNotNarrowed(t *testing.T) {
	list := fixtureList(100)
	for _, tier := range []string{contract.TierFlow, contract.TierFull, "UNKNOWN"} {
		found := inMemory(t, testid.Playwright, list, 100, 3, func(plan, _ []fixtureUnit) {
			for at := range plan {
				plan[at].tier = tier
			}
		})
		report := measureFixture(testid.Playwright, list, found, goodProof())
		if report.NarrowedPullRequests != 0 || report.MeasuredPullRequests != 100 || *report.CostRatioMedian != 1 {
			t.Fatalf("tier %s: %d of %d narrowed, median %v", tier, report.NarrowedPullRequests, report.MeasuredPullRequests, *report.CostRatioMedian)
		}
	}
}

func TestNMSV1002CostRatio(t *testing.T) {
	list := fixtureList(100)
	report := measureFixture(testid.Go, list, inMemory(t, testid.Go, list, 60, 3, nil), goodProof())
	if got := *report.PullRequests[0].Cost.Ratio; math.Abs(got-0.30) > 1e-9 {
		t.Fatalf("cost ratio is %v, want 0.30", got)
	}
	if got := *report.PullRequests[99].Cost.Ratio; got != 1 {
		t.Fatalf("a PR that is not narrowed costs %v, want 1", got)
	}
	if !strings.Contains(report.BarLink, "60 percent") || !strings.Contains(report.BarLink, "83 percent") {
		t.Fatalf("the report does not state the link: %q", report.BarLink)
	}
	wantStatus(t, measureFixture(testid.Go, list, inMemory(t, testid.Go, list, 100, 6, nil), goodProof()), statusFail, reasonCostHigh)
}

func TestNMSV1002MissingDurationsNeverPass(t *testing.T) {
	list := fixtureList(100)
	// One file without a time makes the whole figure unknown, not smaller.
	found := inMemory(t, testid.Jest, list, 100, 3, func(_, full []fixtureUnit) { full[9].time = nil })
	report := measureFixture(testid.Jest, list, found, goodProof())
	wantStatus(t, report, statusFail, reasonCostMissing)
	if report.CostStatus != costNotMeasured || report.CostRatioMedian != nil || report.CostNotMeasured != 100 {
		t.Fatalf("cost %s, median %v, %d not measured", report.CostStatus, report.CostRatioMedian, report.CostNotMeasured)
	}
}

func TestNMSV1003PublishOnlyRunners(t *testing.T) {
	list := fixtureList(100)
	for _, runner := range []string{testid.Playwright, testid.RSpec, testid.Minitest} {
		report := measureFixture(runner, list, inMemory(t, runner, list, 10, 9, nil), goodProof())
		wantStatus(t, report, statusPublishOnly)
		if report.NarrowingRate == nil || report.CostRatioMedian == nil || len(report.NarrowingRateWilson95) != 2 {
			t.Fatalf("%s publishes no numbers: %+v", runner, report)
		}
	}
}

func TestNMSV1004MissesAreJudgedFirst(t *testing.T) {
	list := fixtureList(100)
	found := inMemory(t, testid.Jest, list, 80, 3, nil)
	for reason, status := range map[string]string{
		reasonMiss: statusFail, reasonProofMissing: statusFail, reasonProofRefused: statusFail, reasonProofNotZeroMiss: statusFail,
		reasonProofOther: statusFail, reasonProofUnbound: statusNotRun, reasonProofStale: statusNotRun,
	} {
		proof := goodProof()
		proof.Reason = reason
		wantStatus(t, measureFixture(testid.Jest, list, found, proof), status, reason)
		wantStatus(t, measureFixture(testid.RSpec, list, inMemory(t, testid.RSpec, list, 80, 3, nil), proof), status, reason)
	}
	wantStatus(t, measureFixture(testid.Jest, list, found, faultProof{}), statusFail, reasonProofMissing)
	// A miss outranks every later reason, too many excluded tests included.
	proof := goodProof()
	proof.Reason, proof.ExcludedTests = reasonMiss, 50
	wantStatus(t, measureFixture(testid.Jest, list, evidence{}, proof), statusFail, reasonMiss)
}

func TestNMSV1006SampleAndUncertainty(t *testing.T) {
	list := fixtureList(100)
	report := measureFixture(testid.Go, list, inMemory(t, testid.Go, list, 60, 3, nil), goodProof())
	lower, upper := report.NarrowingRateWilson95[0], report.NarrowingRateWilson95[1]
	if math.Abs(lower-0.502) > 0.002 || math.Abs(upper-0.691) > 0.002 {
		t.Fatalf("interval is %v to %v", lower, upper)
	}
	if report.Commit != measuredCommit || report.Repository != list.Repository || report.ListedPullRequests != 100 || *report.ExcludedTestShare != 0.01 {
		t.Fatalf("the report does not state its sample: %+v", report)
	}
	proof := goodProof()
	proof.ExcludedTests = 5
	wantStatus(t, measureFixture(testid.Go, list, inMemory(t, testid.Go, list, 60, 3, nil), proof), statusPass)
	proof.ExcludedTests = 7
	wantStatus(t, measureFixture(testid.Go, list, inMemory(t, testid.Go, list, 60, 3, nil), proof), statusInvalid, reasonExcludedShare)
}

func TestNMSV1006ExcludedPRsAreCountedAndShrinkTheSample(t *testing.T) {
	list := fixtureList(101)
	found := inMemory(t, testid.Go, list, 101, 3, nil)
	// This PR's plan selected no Go test.
	runs := found.byHead[list.PullRequests[0].HeadSHA]
	runs[1].manifest.Units = nil
	report := measureFixture(testid.Go, list, found, goodProof())
	wantStatus(t, report, statusPass)
	if !slices.Equal(report.ExcludedPullRequests, []pullReason{{1, excludedNoSelection}}) || report.MeasuredPullRequests != 100 {
		t.Fatalf("excluded %v, measured %d", report.ExcludedPullRequests, report.MeasuredPullRequests)
	}
	runs = found.byHead[list.PullRequests[1].HeadSHA]
	runs[0].receipts[0].Invocations[0].Outcomes[4].Outcome = sessiontest.OutcomeBuildFailed
	report = measureFixture(testid.Go, list, found, goodProof())
	wantStatus(t, report, statusInvalid, reasonTooSmall)
	if !slices.Contains(report.ExcludedPullRequests, pullReason{2, excludedUnbuilt}) {
		t.Fatalf("excluded %v", report.ExcludedPullRequests)
	}
}

func TestNMSV1009FallbacksAreListedWithTheirReason(t *testing.T) {
	list := fixtureList(100)
	report := measureFixture(testid.Go, list, inMemory(t, testid.Go, list, 98, 3, nil), goodProof())
	if len(report.Fallbacks) != 1 || report.Fallbacks[0].Reason != "fixture-full" || !slices.Equal(report.Fallbacks[0].PullRequests, []int{99, 100}) {
		t.Fatalf("fallbacks are %+v", report.Fallbacks)
	}
	var printed strings.Builder
	printSummary(&printed, report)
	if !strings.Contains(printed.String(), "go ran in full on 2 PRs: fixture-full") {
		t.Fatalf("the fallback is not printed: %s", printed.String())
	}
}

func TestNMSV1002SlicesAreChargedAtTheWholePackage(t *testing.T) {
	list := fixtureList(100)
	found := inMemory(t, testid.Go, list, 100, 3, nil)
	for _, pull := range list.PullRequests {
		runs := found.byHead[pull.HeadSHA]
		// The plan ran some tests of its first package in 1 ms; the full run
		// ran that package in two parts of 60 and 40 ms.
		plan, full := runs[1], runs[0]
		plan.manifest.Units[0].Slice = sessiontest.SliceSelected
		plan.receipts[0].Invocations[0].Outcomes[0].Slice, plan.receipts[0].Invocations[0].Outcomes[0].DurationMs = sessiontest.SliceSelected, ms(1)
		unit, outcome := full.manifest.Units[0], full.receipts[0].Invocations[0].Outcomes[0]
		unit.Slice, outcome.Slice, outcome.DurationMs = "2/2", "2/2", ms(40)
		full.manifest.Units[0].Slice = "1/2"
		full.receipts[0].Invocations[0].Outcomes[0].Slice, full.receipts[0].Invocations[0].Outcomes[0].DurationMs = "1/2", ms(60)
		runs[0].manifest.Units = append(full.manifest.Units, unit)
		full.receipts[0].Invocations[0].Outcomes = append(full.receipts[0].Invocations[0].Outcomes, outcome)
	}
	report := measureFixture(testid.Go, list, found, goodProof())
	wantStatus(t, report, statusPass)
	if first := report.PullRequests[0]; first.Cost.SelectedMs != 300 || first.Cost.FullMs != 1000 || first.SlicesChargedWhole != 1 {
		t.Fatalf("cost is %+v, %d slices", first.Cost, first.SlicesChargedWhole)
	}
}

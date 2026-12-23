// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/sessiontest"
	"github.com/Beamfall/corvint/internal/testduration"
	"github.com/Beamfall/corvint/internal/testid"
	"github.com/Beamfall/corvint/internal/testrunner/contract"
)

func TestNMSV1010ReplayReportsSelectionSizeOnly(t *testing.T) {
	list := fixtureList(5)
	found := inMemory(t, testid.Go, list, 3, 2, nil)
	delete(found.byHead, list.PullRequests[4].HeadSHA)
	report := buildReplayReport(testid.Go, measuredCommit, list, found)
	if report.MeasuredPullRequests != 4 || report.SelectionShareMedian == nil || *report.SelectionShareMedian != 0.2 {
		t.Fatalf("measured %d, median %v", report.MeasuredPullRequests, report.SelectionShareMedian)
	}
	if first := report.PullRequests[0]; first.SelectedUnits != 2 || first.SuiteUnits != 10 {
		t.Fatalf("first PR %+v", first)
	}
	if len(report.NotRunPullRequests) != 1 || report.NotRunPullRequests[0].Number != 5 {
		t.Fatalf("NOT_RUN %+v", report.NotRunPullRequests)
	}
	if !strings.Contains(report.Statement, "not miss evidence") || !strings.Contains(report.Statement, "over-selection and misses are measured for each runner by its fault-injection set") {
		t.Fatalf("statement %q", report.Statement)
	}
	members := map[string]any{}
	if err := json.Unmarshal([]byte(encoded(t, report)), &members); err != nil {
		t.Fatal(err)
	}
	for member := range members {
		if strings.Contains(strings.ToLower(member), "overselection") {
			t.Fatalf("the replay report has a member %q", member)
		}
	}
}

func TestNMSV1011OneDisagreement(t *testing.T) {
	list := fixtureList(122)
	found := inMemory(t, testid.Go, list, 122, 2, nil)
	delete(found.byHead, list.PullRequests[120].HeadSHA)
	delete(found.byHead, list.PullRequests[121].HeadSHA)
	runs := found.byHead[list.PullRequests[6].HeadSHA]
	for at := range runs {
		if runs[at].manifest.Scope == sessiontest.ScopeFull {
			runs[at].result = sessiontest.ResultFail
			runs[at].receipts[0].Invocations[0].Outcomes[0].Outcome = sessiontest.OutcomeFail
		}
	}
	report := buildAgreement(testid.Go, measuredCommit, list, found)
	if report.ComparedPRs != 120 || report.AgreeingPRs != 119 || len(report.Excluded) != 2 {
		t.Fatalf("%d of %d agree, %d excluded", report.AgreeingPRs, report.ComparedPRs, len(report.Excluded))
	}
	if len(report.Disagreeing) != 1 || report.Disagreeing[0].Number != 7 {
		t.Fatalf("disagreeing %+v", report.Disagreeing)
	}
	if w := report.AgreementWilson95; len(w) != 2 || !(w[0] < 119.0/120 && 119.0/120 < w[1]) {
		t.Fatalf("interval %v", w)
	}
}

const rcCommit = "dddddddddddddddddddddddddddddddddddddddd"

// releaseOf judges the reports against the two commits the fixtures use.
func releaseOf(candidate, rc map[string]runnerReport, reasons map[string]string) (releaseReport, error) {
	return judgeRelease(releaseRequest{Candidate: candidate, RC: rc, CandidateCommit: measuredCommit, RCCommit: rcCommit, Reasons: reasons})
}

// releaseReports is one zero-miss report for each runner at commit; the named
// runners fail.
func releaseReports(commit string, failing ...string) map[string]runnerReport {
	reports := map[string]runnerReport{}
	for _, name := range allRunners {
		whole := 1.0
		report := runnerReport{Profile: reportProfile, Runner: name, Commit: commit, BarSHA256: fixtureBarHash, Thresholds: fixtureThresholds(), Status: statusPublishOnly,
			Reasons: []string{}, FaultProof: goodProof(), ListedPullRequests: 100}
		narrowed := 100
		if slices.Contains(blocking, name) {
			report.Status = statusPass
		}
		if slices.Contains(failing, name) {
			report.Status, report.Reasons, narrowed = statusFail, []string{reasonRateLow}, 59
		}
		for at, pull := range fixtureList(100).PullRequests {
			result := pullResult{Number: pull.Number, HeadSHA: pull.HeadSHA, Tier: contract.TierLine, Narrowed: true, SelectedUnits: 1, SuiteUnits: 10, Cost: testduration.Cost([]*int64{ms(100)}, []*int64{ms(100), ms(900)})}
			if at >= narrowed {
				result.Tier, result.Narrowed, result.FullReason, result.Cost = contract.TierFull, false, "wide", testduration.Figure{Ratio: &whole}
			}
			report.PullRequests = append(report.PullRequests, result)
		}
		report.summarize()
		reports[name] = report
	}
	return reports
}

func releaseState(t *testing.T, report releaseReport, runner string) releaseRunner {
	t.Helper()
	for _, entry := range report.Runners {
		if entry.Runner == runner {
			return entry
		}
	}
	t.Fatalf("no entry for %s", runner)
	return releaseRunner{}
}

func TestNMSV1007ReleaseVerdict(t *testing.T) {
	missed := releaseReports(measuredCommit)
	report := missed[testid.RSpec]
	report.FaultProof.Status = "MISS"
	missed[testid.RSpec] = report
	reason := func(names ...string) map[string]string {
		reasons := map[string]string{}
		for _, name := range names {
			reasons[name] = "owner: ships with the full suite"
		}
		return reasons
	}
	four := []string{testid.Go, testid.Jest, testid.Pytest, testid.Minitest}
	for _, test := range []struct {
		name          string
		candidate, rc map[string]runnerReport
		reasons       map[string]string
		verdict       string
		selective     int
	}{
		{"all selective", releaseReports(measuredCommit), releaseReports(rcCommit), nil, releaseShip, 7},
		{"no RC yet", releaseReports(measuredCommit), nil, nil, releaseIncomplete, 7},
		{"three demoted", releaseReports(measuredCommit, four[:3]...), releaseReports(rcCommit, four[:3]...), reason(four[:3]...), releaseShip, 4},
		{"four demoted", releaseReports(measuredCommit, four...), releaseReports(rcCommit, four...), reason(four...), releaseSlip, 3},
		{"four demoted before the RC", releaseReports(measuredCommit, four...), nil, reason(four...), releaseSlip, 3},
		{"no owner reason", releaseReports(measuredCommit, testid.Go), releaseReports(rcCommit, testid.Go), nil, releaseIncomplete, 6},
		{"publish-only with a miss", missed, releaseReports(rcCommit), nil, releaseIncomplete, 6},
		{"regression", releaseReports(measuredCommit), releaseReports(rcCommit, testid.Jest), nil, releaseMiss, 6},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := releaseOf(test.candidate, test.rc, test.reasons)
			if err != nil {
				t.Fatal(err)
			}
			if got.Verdict != test.verdict || got.Selective != test.selective {
				t.Fatalf("%s with %d selective, want %s with %d", got.Verdict, got.Selective, test.verdict, test.selective)
			}
		})
	}
}

func TestNMSV1007RegressionIsNeverADemotion(t *testing.T) {
	candidate, rc := releaseReports(measuredCommit), releaseReports(rcCommit, testid.Jest)
	report, err := releaseOf(candidate, rc, nil)
	if err != nil {
		t.Fatal(err)
	}
	entry := releaseState(t, report, testid.Jest)
	if entry.State != runnerRegressed || !strings.Contains(entry.Reason, measuredCommit) || !strings.Contains(entry.Reason, rcCommit) {
		t.Fatalf("entry %+v", entry)
	}
	if _, err := releaseOf(candidate, rc, map[string]string{testid.Jest: "too slow"}); refusalCode(err) != "demotion-after-regression" {
		t.Fatalf("a regression was demoted: %v", err)
	}
	delete(rc, testid.Jest)
	if report, err = releaseOf(candidate, rc, nil); err != nil || report.Verdict != releaseIncomplete {
		t.Fatalf("a runner with no RC report gave %s, %v", report.Verdict, err)
	}
}

func TestNMSV1007ReleaseRefusesMixedInputs(t *testing.T) {
	mixed := releaseReports(measuredCommit)
	other := mixed[testid.Go]
	other.Commit = rcCommit
	mixed[testid.Go] = other
	if _, err := releaseOf(mixed, nil, nil); refusalCode(err) != "release-commit-mixed" {
		t.Fatalf("mixed commits: %v", err)
	}
	rebarred := releaseReports(rcCommit)
	for name, report := range rebarred {
		report.BarSHA256 = "other"
		rebarred[name] = report
	}
	if _, err := releaseOf(releaseReports(measuredCommit), rebarred, nil); refusalCode(err) != "release-bar-differs" {
		t.Fatalf("another bar: %v", err)
	}
	if _, err := releaseOf(releaseReports(measuredCommit), nil, map[string]string{"cypress": "x"}); refusalCode(err) != "demotion-invalid" {
		t.Fatalf("unknown runner: %v", err)
	}
}

func TestNMSV1007And010And011Commands(t *testing.T) {
	dir := t.TempDir()
	args := []string{"release", "--candidate-commit", measuredCommit, "--out", filepath.Join(dir, "release.json")}
	for name, report := range releaseReports(measuredCommit, testid.Go) {
		data, err := json.Marshal(report)
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(dir, name+".json"), data)
		args = append(args, "--candidate", filepath.Join(dir, name+".json"))
	}
	writeFile(t, filepath.Join(dir, "demotions.json"), []byte(`{"profile":"narrowing-demotions/0","reasons":{"go":"owner: full suite"}}`))
	if code, _, stderr := tool(append(args, "--demotions", filepath.Join(dir, "demotions.json"))...); code != 1 || !strings.Contains(stderr, "release NOT_RUN, 6 of 7") || !strings.Contains(stderr, "go DEMOTED owner: full suite") {
		t.Fatalf("release: exit %d %s", code, stderr)
	}
	if code, _, stderr := tool(append(args, "--candidate", filepath.Join(dir, "go.json"))...); code != 1 || !strings.Contains(stderr, "release-report-repeated") {
		t.Fatalf("repeated report: exit %d %s", code, stderr)
	}

	list := fixtureList(100)
	data, err := json.Marshal(list)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "list.json"), data)
	store := newEvidenceDir(t)
	for _, pull := range list.PullRequests {
		store.add(t, pair(fixtureRun(t, testid.Go, pull, sessiontest.ScopeFull, "full", suiteUnits(testid.Go))))
		store.add(t, pair(fixtureRun(t, testid.Go, pull, sessiontest.ScopeNarrowed, "", suiteUnits(testid.Go)[:1])))
	}
	for name, want := range map[string]string{"replay": `"selectionShareMedian": 0.1`, "agreement": `"agreeingPullRequests": 100`} {
		code, stdout, stderr := tool(name, "--list", filepath.Join(dir, "list.json"), "--list-sha256", digest(data), "--runner", "go", "--commit", measuredCommit, "--evidence", store.store.Dir, "--manifests", store.manifests)
		if code != 0 || !strings.Contains(stdout, want) {
			t.Fatalf("%s: exit %d\n%s%s", name, code, stdout, stderr)
		}
	}
}

func without(reports map[string]runnerReport, runner string) map[string]runnerReport {
	delete(reports, runner)
	return reports
}

// with changes one runner's report.
func with(reports map[string]runnerReport, runner string, change func(*runnerReport)) map[string]runnerReport {
	report := reports[runner]
	change(&report)
	reports[runner] = report
	return reports
}

func notRun(report *runnerReport) {
	report.Status, report.Reasons = statusNotRun, []string{reasonEvidenceAbsent}
}

// A report left out hides a regression, so a demotion never stands in for it.
func TestNMSV1007MissingReportNeverShips(t *testing.T) {
	demoted := map[string]string{testid.Jest: "owner: ships with the full suite"}
	for _, test := range []struct {
		name          string
		candidate, rc map[string]runnerReport
	}{
		{"no RC report", releaseReports(measuredCommit), without(releaseReports(rcCommit), testid.Jest)},
		{"no candidate report", without(releaseReports(measuredCommit), testid.Jest), releaseReports(rcCommit, testid.Jest)},
		{"RC NOT_RUN", releaseReports(measuredCommit), with(releaseReports(rcCommit), testid.Jest, notRun)},
		{"candidate NOT_RUN", with(releaseReports(measuredCommit), testid.Jest, notRun), releaseReports(rcCommit, testid.Jest)},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := releaseOf(test.candidate, test.rc, demoted)
			if err != nil {
				t.Fatal(err)
			}
			if entry := releaseState(t, got, testid.Jest); got.Verdict != releaseIncomplete || entry.State != runnerNotRun {
				t.Fatalf("%s, jest %s", got.Verdict, entry.State)
			}
		})
	}
}

func TestNMSV1007ReportsAreBoundToTheNamedCommits(t *testing.T) {
	other := strings.Repeat("e", 40)
	request := func(rcReports, rcNamed string, carried *carryForward) releaseRequest {
		return releaseRequest{Candidate: releaseReports(measuredCommit), RC: releaseReports(rcReports), CandidateCommit: measuredCommit, RCCommit: rcNamed, Carried: carried}
	}
	record := func(measured, rc, diff string) *carryForward {
		return &carryForward{Profile: carryForwardProfile, MeasuredCommit: measured, RCCommit: rc, Diff: diff}
	}
	for _, test := range []struct {
		name    string
		request releaseRequest
		want    string
	}{
		{"candidate reports given again as the RC", request(measuredCommit, rcCommit, nil), "release-commit-mixed"},
		{"RC reports of another commit", request(other, rcCommit, nil), "release-commit-mixed"},
		{"equal commits", request(measuredCommit, measuredCommit, nil), "release-commit-equal"},
		{"equal commits with a carry-forward", request(measuredCommit, measuredCommit, record(measuredCommit, measuredCommit, "docs only")), "release-commit-equal"},
		{"carry-forward from another commit", request(measuredCommit, rcCommit, record(other, rcCommit, "docs only")), "carry-forward-invalid"},
		{"carry-forward to another commit", request(measuredCommit, rcCommit, record(measuredCommit, other, "docs only")), "carry-forward-invalid"},
		{"carry-forward without a diff", request(measuredCommit, rcCommit, record(measuredCommit, rcCommit, " ")), "carry-forward-invalid"},
		{"candidate of another commit", releaseRequest{Candidate: releaseReports(other), CandidateCommit: measuredCommit}, "release-commit-mixed"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got, err := judgeRelease(test.request); refusalCode(err) != test.want {
				t.Fatalf("verdict %s, %v; want %s", got.Verdict, err, test.want)
			}
		})
	}
	got, err := judgeRelease(request(measuredCommit, rcCommit, record(measuredCommit, rcCommit, "docs only")))
	if err != nil || got.Verdict != releaseShip || got.RCCommit != rcCommit {
		t.Fatalf("carried forward: %+v, %v", got, err)
	}
	if text := encoded(t, got); strings.Count(text, `"carriedForward":true`) != len(allRunners) || !strings.Contains(text, `"diff":"docs only"`) {
		t.Fatalf("the carried results are not listed: %s", text)
	}
}

func encoded(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestNMSV1007FaultSetIsTheSameAtBothCommits(t *testing.T) {
	for name, change := range map[string]func(*runnerReport){
		"another fault set":        func(r *runnerReport) { r.FaultProof.FaultSetSHA256 = "smaller" },
		"another pre-registration": func(r *runnerReport) { r.FaultProof.PreregistrationSHA256 = "later" },
	} {
		if got, err := releaseOf(releaseReports(measuredCommit), with(releaseReports(rcCommit), testid.Jest, change), nil); refusalCode(err) != "release-fault-set-differs" {
			t.Fatalf("%s: %s, %v", name, got.Verdict, err)
		}
	}
	unnamed := func(r *runnerReport) { r.FaultProof.FaultSetSHA256 = "" }
	if got, err := releaseOf(releaseReports(measuredCommit), with(releaseReports(rcCommit), testid.Jest, unnamed), nil); refusalCode(err) != "release-report-invalid" {
		t.Fatalf("a proof that names no fault set: %s, %v", got.Verdict, err)
	}
}

// A demoted runner whose own fault proof breaks at the RC regressed too.
func TestNMSV1007LostFaultProofIsARegression(t *testing.T) {
	rc := with(releaseReports(rcCommit, testid.Jest), testid.Jest, func(r *runnerReport) {
		r.FaultProof.Status, r.FaultProof.Reason = "MISS", reasonMiss
	})
	got, err := releaseOf(releaseReports(measuredCommit, testid.Jest), rc, map[string]string{testid.Jest: "owner: too slow"})
	if err != nil {
		t.Fatal(err)
	}
	if entry := releaseState(t, got, testid.Jest); got.Verdict != releaseMiss || entry.State != runnerRegressed {
		t.Fatalf("%s, jest %s", got.Verdict, entry.State)
	}
}

func TestNMSV1007PublishOnlyIsForThePublishOnlyRunners(t *testing.T) {
	published := func(r *runnerReport) { r.Status = statusPublishOnly }
	got, err := releaseOf(with(releaseReports(measuredCommit), testid.Go, published), with(releaseReports(rcCommit), testid.Go, published), nil)
	if err != nil || got.Verdict == releaseShip || got.Selective != 6 {
		t.Fatalf("go reported as PUBLISH-ONLY: %s with %d, %v", got.Verdict, got.Selective, err)
	}
}

func TestNMSV1007SlipIsStatedBesideABlockingMiss(t *testing.T) {
	failing := []string{testid.Go, testid.Vitest, testid.Jest, testid.Pytest}
	got, err := releaseOf(releaseReports(measuredCommit), releaseReports(rcCommit, failing...), nil)
	if err != nil || got.Verdict != releaseMiss {
		t.Fatalf("%s, %v", got.Verdict, err)
	}
	if text := encoded(t, got); !strings.Contains(text, `"findings":["blocking-miss","release-slip"]`) {
		t.Fatalf("release-slip is not stated: %s", text)
	}
	// Three confirmed runners are a slip even while other reports are missing.
	few := releaseReports(rcCommit)
	for _, name := range failing {
		delete(few, name)
	}
	if got, err = releaseOf(releaseReports(measuredCommit), few, nil); err != nil || got.Verdict != releaseSlip {
		t.Fatalf("three selective runners: %s, %v", got.Verdict, err)
	}
}

func TestNMSV1007ReleaseCommandNeedsBothCommits(t *testing.T) {
	dir := t.TempDir()
	named := func(flag, commit string) []string {
		args := []string{}
		for name, report := range releaseReports(commit) {
			args = append(args, flag, writeJSON(t, filepath.Join(dir, commit, name+".json"), report))
		}
		return args
	}
	reports := append(named("--candidate", measuredCommit), named("--rc", rcCommit)...)
	command := func(extra ...string) (int, string) {
		code, stdout, stderr := tool(append(append([]string{"release"}, reports...), extra...)...)
		return code, stdout + stderr
	}
	if code, out := command("--candidate-commit", measuredCommit, "--rc-commit", rcCommit); code != 0 || !strings.Contains(out, "release SHIP, 7 of 7") {
		t.Fatalf("exit %d %s", code, out)
	}
	for _, extra := range [][]string{{}, {"--candidate-commit", measuredCommit}, {"--rc-commit", rcCommit}, {"--candidate-commit", "HEAD", "--rc-commit", rcCommit}} {
		if code, out := command(extra...); code != 2 || strings.Contains(out, "SHIP,") {
			t.Fatalf("%q: exit %d %s", extra, code, out)
		}
	}
	record := writeJSON(t, filepath.Join(dir, "carry.json"), map[string]string{"profile": "narrowing-carry-forward/0", "measuredCommit": measuredCommit, "rcCommit": rcCommit, "diff": "docs only"})
	again := append([]string{"release", "--candidate-commit", measuredCommit, "--rc-commit", rcCommit, "--carry-forward", record}, named("--candidate", measuredCommit)...)
	if code, stdout, stderr := tool(append(again, named("--rc", measuredCommit)...)...); code != 0 || !strings.Contains(stdout, `"carriedForward": true`) {
		t.Fatalf("carried forward: exit %d %s%s", code, stdout, stderr)
	}
	odd := writeJSON(t, filepath.Join(dir, "odd.json"), with(releaseReports(measuredCommit), testid.Go, func(r *runnerReport) { r.Status = "GREAT" })[testid.Go])
	if code, _, stderr := tool("release", "--candidate-commit", measuredCommit, "--candidate", odd); code != 1 || !strings.Contains(stderr, "release-report-invalid") {
		t.Fatalf("unknown status: exit %d %s", code, stderr)
	}
}

// release reads files a person can edit. It takes only what measure writes.
func TestNMSV1007ReportMustAgreeWithItself(t *testing.T) {
	encodedReport := func(t *testing.T, runner string, change func(*runnerReport)) string {
		return encoded(t, with(releaseReports(measuredCommit), runner, change)[runner])
	}
	release := func(t *testing.T, body string) (int, string) {
		name := writeFile(t, filepath.Join(t.TempDir(), "report.json"), []byte(body))
		code, stdout, stderr := tool("release", "--candidate-commit", measuredCommit, "--candidate", name)
		return code, stdout + stderr
	}
	same := func(*runnerReport) {}
	if _, out := release(t, encodedReport(t, testid.Go, same)); strings.Contains(out, "release-report-invalid") {
		t.Fatalf("the unchanged report is refused: %s", out)
	}
	for name, change := range map[string]func(*runnerReport){
		"no bar hash":                 func(r *runnerReport) { r.BarSHA256 = "" },
		"a bar hash that is not one":  func(r *runnerReport) { r.BarSHA256 = "bar" },
		"a fault set that is no hash": func(r *runnerReport) { r.FaultProof.FaultSetSHA256 = "faults" },
		"no pre-registration":         func(r *runnerReport) { r.FaultProof.PreregistrationSHA256 = "" },
		"PASS with a miss":            func(r *runnerReport) { r.FaultProof.Misses = []string{"c1 f1 go:p0::TestA"} },
		"PASS with a reason":          func(r *runnerReport) { r.Reasons = []string{reasonRateLow} },
		"PASS without a proof":        func(r *runnerReport) { r.FaultProof.Reason = reasonProofMissing },
		"PASS with no suite":          func(r *runnerReport) { r.FaultProof.SuiteTests = 0; r.summarize() },
		"PASS over the excluded cap":  func(r *runnerReport) { r.FaultProof.ExcludedTests = 6; r.summarize() },
		"a negative test count":       func(r *runnerReport) { r.FaultProof.ExcludedTests = -1; r.summarize() },
		"a negative PR count":         func(r *runnerReport) { r.MeasuredPullRequests = -1 },
		"no measured PRs": func(r *runnerReport) {
			r.PullRequests, r.ListedPullRequests = nil, 0
			r.summarize()
		},
		"99 measured PRs": func(r *runnerReport) {
			r.PullRequests, r.ListedPullRequests = r.PullRequests[:99], 99
			r.summarize()
		},
		"a cost that is not its times": func(r *runnerReport) { r.PullRequests[0].Cost.SelectedMs = 999 },
		"PASS over the cost bar": func(r *runnerReport) {
			for at := range r.PullRequests {
				r.PullRequests[at].Cost = testduration.Cost([]*int64{ms(600)}, []*int64{ms(600), ms(400)})
			}
			r.summarize()
		},
		"a looser bar":            func(r *runnerReport) { r.Thresholds.MinimumPullRequests = 10 },
		"a PR measured twice":     func(r *runnerReport) { r.PullRequests[1].HeadSHA = r.PullRequests[0].HeadSHA },
		"a listed PR unaccounted": func(r *runnerReport) { r.ListedPullRequests = 101 },
		"PASS with a NOT_RUN PR": func(r *runnerReport) {
			r.ListedPullRequests, r.NotRunPullRequests = 101, []pullReason{{101, reasonRunPartial}}
		},
		"a cost reason beside a ratio":  func(r *runnerReport) { r.PullRequests[0].CostReason = reasonReportMissing },
		"a report hash that is not one": func(r *runnerReport) { r.PullRequests[0].ReportSHA256 = "report" },
		"another narrowed count":        func(r *runnerReport) { r.PullRequests[0].Narrowed = false },
		"another median":                func(r *runnerReport) { r.PullRequests[0].Cost.Ratio = nil },
		"PASS under the rate": func(r *runnerReport) {
			*r = releaseReports(measuredCommit, testid.Go)[testid.Go]
			r.Status, r.Reasons = statusPass, []string{}
		},
		"FAIL that hides its miss": func(r *runnerReport) { r.Status, r.Reasons = statusFail, []string{reasonMiss} },
		"PUBLISH-ONLY for Go":      func(r *runnerReport) { r.Status = statusPublishOnly },
	} {
		if code, out := release(t, encodedReport(t, testid.Go, change)); code != 1 || !strings.Contains(out, "release-report-invalid") {
			t.Errorf("%s: exit %d %s", name, code, out)
		}
	}
	whole := encodedReport(t, testid.Go, same)
	for name, body := range map[string]string{
		"an unknown member":     strings.Replace(whole, `{`, `{"extra":1,`, 1),
		"a second status":       strings.TrimSuffix(encoded(t, releaseReports(measuredCommit, testid.Go)[testid.Go]), "}") + `,"status":"PASS"}`,
		"a status in capitals":  strings.TrimSuffix(whole, "}") + `,"STATUS":"PASS"}`,
		"a member left out":     strings.Replace(whole, `"costNotMeasured":0,`, ``, 1),
		"a second document":     whole + whole,
		"another status member": strings.Replace(whole, `"status":"PASS"`, `"Status":"PASS"`, 1),
	} {
		if code, out := release(t, body); code != 1 || !strings.Contains(out, "release-report-invalid") {
			t.Errorf("%s: exit %d %s", name, code, out)
		}
	}
}

// Every status measure writes is a report release reads.
func TestNMSV1007ReportsOfMeasureAreRead(t *testing.T) {
	list := fixtureList(100)
	good := func(narrowed int) evidence { return inMemory(t, testid.Go, list, narrowed, 3, nil) }
	broken := func(status, reason string) faultProof {
		return faultProof{Status: status, Reason: reason, Detail: "a & b < c", Misses: []string{}}
	}
	missed := goodProof()
	missed.Status, missed.Reason, missed.Misses = proofMiss, reasonMiss, []string{"c1 f1 go:p0::TestA"}
	stale := goodProof()
	stale.Reason = reasonProofStale
	damaged := good(100)
	damaged.damaged, damaged.problems = true, []string{reasonStoreDamaged + ": x"}
	unmeasured := inMemory(t, testid.Go, list, 100, 3, func(plan, _ []fixtureUnit) { plan[0].time = nil })
	partial := good(100)
	delete(partial.byHead, list.PullRequests[0].HeadSHA)
	noTimes := inMemory(t, testid.Go, list, 100, 3, func(_, full []fixtureUnit) { full[0].time = nil })
	for name, test := range map[string]struct {
		runner string
		list   replayList
		found  evidence
		proof  faultProof
		want   string
	}{
		"PASS":           {testid.Go, list, good(100), goodProof(), statusPass},
		"publish-only":   {testid.RSpec, list, inMemory(t, testid.RSpec, list, 10, 3, nil), goodProof(), statusPublishOnly},
		"below the bar":  {testid.Go, list, good(10), goodProof(), statusFail},
		"no times":       {testid.Go, list, noTimes, goodProof(), statusFail},
		"plan times":     {testid.Go, list, unmeasured, goodProof(), statusPass},
		"small list":     {testid.Go, fixtureList(3), good(100), goodProof(), statusInvalid},
		"miss":           {testid.Go, list, good(100), missed, statusFail},
		"stale proof":    {testid.Go, list, good(100), stale, statusNotRun},
		"no proof":       {testid.Go, list, good(100), broken(statusNotRun, reasonProofMissing), statusFail},
		"damaged store":  {testid.Go, list, damaged, goodProof(), statusNotRun},
		"a PR not run":   {testid.Go, list, partial, goodProof(), statusNotRun},
		"nothing at all": {testid.Go, list, evidence{}, broken(statusNotRun, reasonProofMissing), statusFail},
	} {
		report := measureFixture(test.runner, test.list, test.found, test.proof)
		if report.Status != test.want {
			t.Fatalf("%s: measure gives %s %v, want %s", name, report.Status, report.Reasons, test.want)
		}
		file := filepath.Join(t.TempDir(), "report.json")
		if err := writeReport(nil, file, report); err != nil {
			t.Fatal(err)
		}
		if _, err := readReports([]string{file}); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

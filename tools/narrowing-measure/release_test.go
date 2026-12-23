// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/sessiontest"
	"github.com/Beamfall/corvint/internal/testid"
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
	if report.OverSelection != costNotMeasured || !strings.Contains(report.Statement, "not miss evidence") {
		t.Fatalf("over-selection %q, statement %q", report.OverSelection, report.Statement)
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
		report := runnerReport{Profile: reportProfile, Runner: name, Commit: commit, BarSHA256: "bar", Status: statusPublishOnly, Reasons: []string{}, FaultProof: goodProof()}
		if slices.Contains(blocking, name) {
			report.Status = statusPass
		}
		if slices.Contains(failing, name) {
			report.Status, report.Reasons = statusFail, []string{reasonRateLow}
		}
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
		code, stdout, stderr := tool(name, "--list", filepath.Join(dir, "list.json"), "--runner", "go", "--commit", measuredCommit, "--evidence", store.store.Dir, "--manifests", store.manifests)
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

// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/Beamfall/corvint/internal/sessiontest"
	"github.com/Beamfall/corvint/internal/testid"
)

const (
	replayReportProfile = "narrowing-replay-report/0"
	agreementProfile    = "narrowing-agreement/0"
	releaseProfile      = "narrowing-release/0"

	// replayRole is the statement NMS-V1-010 requires in every replay report.
	replayRole = "This replay reports how much was selected. It is not miss evidence: over-selection and misses are measured for each runner by its fault-injection set."

	releaseShip       = "SHIP"
	releaseSlip       = "release-slip"
	releaseMiss       = "blocking-miss"
	releaseIncomplete = "NOT_RUN"

	runnerSelective = "SELECTIVE"
	runnerDemoted   = "DEMOTED"
	runnerDemote    = "DEMOTION-REASON-MISSING"
	runnerRegressed = "BLOCKING-MISS"
	runnerNotRun    = "NOT_RUN"

	// minimumSelective is the number of selective runners NMS-V1-007 needs.
	minimumSelective = 4
)

// listFacts binds a report to the list it read and to the count that list needs.
type listFacts struct {
	ListSHA256 string `json:"listSha256"`
	// ListBinding is how the list was shown to be the frozen one: `committed`
	// in its repository, or by the `sha256` the caller named.
	ListBinding string `json:"listBinding"`
	ListMode    string `json:"listMode"`
	// CountStatus is OK, or says that fewer than RequiredPRs were usable.
	RequiredPRs int    `json:"requiredPullRequests"`
	CountStatus string `json:"countStatus"`
}

// check records the list and returns why its count failed.
func (f *listFacts) check(raw []byte, binding string, list replayList, usable int) string {
	*f = listFacts{digest(raw), binding, list.Mode, requiredPulls(list), "OK"}
	if usable >= f.RequiredPRs {
		return ""
	}
	f.CountStatus = reasonTooSmall
	return fmt.Sprintf("%s: %s (%s) has %d PRs, needs %d", reasonTooSmall, list.Repository, list.Mode, usable, f.RequiredPRs)
}

var allRunners = []string{testid.Go, testid.Vitest, testid.Jest, testid.Playwright, testid.Pytest, testid.RSpec, testid.Minitest}

// replayReport is the plain replay of one list (NMS-V1-010).
type replayReport struct {
	Profile    string `json:"profile"`
	Runner     string `json:"runner"`
	Commit     string `json:"commit"`
	Repository string `json:"repository"`
	PinSHA     string `json:"pinSha"`
	Statement  string `json:"statement"`
	listFacts

	ListedPullRequests   int `json:"listedPullRequests"`
	MeasuredPullRequests int `json:"measuredPullRequests"`
	// SelectionStatus is NOT_MEASURED, and the median null, when a PR's plan
	// selected a unit its full run does not name: the two were counted in
	// different units. SelectionNotMeasured counts those PRs.
	SelectionStatus      string `json:"selectionStatus"`
	SelectionNotMeasured int    `json:"selectionNotMeasured"`
	// SelectionShareMedian is the median of selected units over suite units.
	SelectionShareMedian *float64 `json:"selectionShareMedian"`

	ExcludedPullRequests []pullReason   `json:"excludedPullRequests"`
	NotRunPullRequests   []pullReason   `json:"notRunPullRequests"`
	InputProblems        []string       `json:"inputProblems"`
	PullRequests         []replayedPull `json:"pullRequests"`
}

type replayedPull struct {
	Number        int    `json:"number"`
	HeadSHA       string `json:"headSha"`
	SelectedUnits int    `json:"selectedUnits"`
	SuiteUnits    int    `json:"suiteUnits"`
	// SelectionStatus is NOT_MEASURED when the two counts have different units.
	SelectionStatus string `json:"selectionStatus"`
}

func buildReplayReport(runner, commit string, list replayList, found evidence) replayReport {
	report := replayReport{
		Profile: replayReportProfile, Runner: runner, Commit: commit, Repository: list.Repository, PinSHA: list.PinSHA, Statement: replayRole,
		ListedPullRequests: len(list.PullRequests), SelectionStatus: costNotMeasured, ExcludedPullRequests: []pullReason{},
		NotRunPullRequests: []pullReason{}, InputProblems: append([]string{}, found.problems...), PullRequests: []replayedPull{},
	}
	shares := []float64{}
	for _, pull := range list.PullRequests {
		result, excluded, missing := measurePull(runner, pull, found)
		switch {
		case missing != "":
			report.NotRunPullRequests = append(report.NotRunPullRequests, pullReason{pull.Number, missing})
		case excluded != "":
			report.ExcludedPullRequests = append(report.ExcludedPullRequests, pullReason{pull.Number, excluded})
		default:
			replayed := replayedPull{pull.Number, pull.HeadSHA, result.SelectedUnits, result.SuiteUnits, costMeasured}
			if result.unitsOutsideSuite != 0 {
				replayed.SelectionStatus = costNotMeasured
				report.SelectionNotMeasured++
			}
			report.PullRequests = append(report.PullRequests, replayed)
			shares = append(shares, float64(result.SelectedUnits)/float64(result.SuiteUnits))
		}
	}
	report.MeasuredPullRequests = len(report.PullRequests)
	if n := len(shares); n != 0 && report.SelectionNotMeasured == 0 {
		slices.Sort(shares)
		middle := (shares[(n-1)/2] + shares[n/2]) / 2
		report.SelectionShareMedian, report.SelectionStatus = &middle, costMeasured
	}
	return report
}

// agreementReport is the share of PRs where the runner ends the same way in the
// PR's own plan and in a forced-full run on one commit (NMS-V1-011).
type agreementReport struct {
	Profile    string `json:"profile"`
	Runner     string `json:"runner"`
	Commit     string `json:"commit"`
	Repository string `json:"repository"`
	listFacts

	ListedPullRequests int `json:"listedPullRequests"`
	ComparedPRs        int `json:"comparedPullRequests"`
	AgreeingPRs        int `json:"agreeingPullRequests"`
	// AgreeingByFailing of the agreeing PRs failed in both runs. A host that
	// cannot run the suite agrees on every PR this way.
	AgreeingByFailing int       `json:"agreeingByFailingPullRequests"`
	Agreement         *float64  `json:"agreement"`
	AgreementWilson95 []float64 `json:"agreementWilson95"`
	// NarrowedPRs of the compared PRs had a narrowed plan for the runner; a
	// plan that ran in full agrees by construction. NoSelectionPRs had no unit
	// for the runner, which counts as a pass: a full run that fails disagrees.
	NarrowedPRs    int `json:"narrowedPullRequests"`
	NoSelectionPRs int `json:"noSelectionPullRequests"`
	// Disagreeing PRs carry `narrowed OUTCOME, full OUTCOME`.
	Disagreeing   []pullReason `json:"disagreeingPullRequests"`
	Excluded      []pullReason `json:"excludedPullRequests"`
	InputProblems []string     `json:"inputProblems"`
}

func buildAgreement(runner, commit string, list replayList, found evidence) agreementReport {
	report := agreementReport{
		Profile: agreementProfile, Runner: runner, Commit: commit, Repository: list.Repository, ListedPullRequests: len(list.PullRequests),
		AgreementWilson95: []float64{}, Disagreeing: []pullReason{}, Excluded: []pullReason{}, InputProblems: append([]string{}, found.problems...),
	}
	for _, pull := range list.PullRequests {
		full, missing := found.forcedRun(runner, pull)
		fullResult, ran := full.ownResult(runner)
		if missing == "" && !ran {
			missing = reasonBaselineMissing
		}
		plan := recordedRun{}
		if missing == "" {
			plan, missing = found.planRun(pull)
		}
		if missing != "" {
			report.Excluded = append(report.Excluded, pullReason{pull.Number, missing})
			continue
		}
		report.ComparedPRs++
		planResult, ran := plan.ownResult(runner)
		if !ran {
			report.NoSelectionPRs++
		} else if tier, _ := widest(plan.units(runner)); narrowedTier(tier) {
			report.NarrowedPRs++
		}
		if planResult == fullResult {
			report.AgreeingPRs++
			if planResult == sessiontest.ResultFail {
				report.AgreeingByFailing++
			}
			continue
		}
		report.Disagreeing = append(report.Disagreeing, pullReason{pull.Number, "narrowed " + planResult + ", full " + fullResult})
	}
	if report.ComparedPRs != 0 {
		share := float64(report.AgreeingPRs) / float64(report.ComparedPRs)
		lower, upper := wilson(report.AgreeingPRs, report.ComparedPRs)
		report.Agreement, report.AgreementWilson95 = &share, []float64{lower, upper}
	}
	return report
}

// demotions is the owner's part of the release decision: a reason for every
// runner that runs its full suite in the release.
type demotions struct {
	Profile string            `json:"profile"`
	Reasons map[string]string `json:"reasons"`
}

const demotionsProfile = "narrowing-demotions/0"

const carryForwardProfile = "narrowing-carry-forward/0"

// carryForward is the record REL-V1-014 asks for when results measured at one
// commit stand for the release candidate. This tool checks that the record
// names the two commits and a diff. It does not read the diff.
type carryForward struct {
	Profile        string `json:"profile"`
	MeasuredCommit string `json:"measuredCommit"`
	RCCommit       string `json:"rcCommit"`
	Diff           string `json:"diff"`
}

type releaseRequest struct {
	Candidate, RC             map[string]runnerReport
	CandidateCommit, RCCommit string
	Reasons                   map[string]string
	Carried                   *carryForward
}

type releaseReport struct {
	Profile string `json:"profile"`
	Verdict string `json:"verdict"`
	// Findings names everything that holds the release; Verdict is the first.
	Findings        []string        `json:"findings"`
	CandidateCommit string          `json:"candidateCommit"`
	RCCommit        string          `json:"rcCommit,omitempty"`
	BarSHA256       string          `json:"barSha256"`
	Selective       int             `json:"selectiveRunners"`
	CarryForward    *carryForward   `json:"carryForward,omitempty"`
	Runners         []releaseRunner `json:"runners"`
}

type releaseRunner struct {
	Runner          string   `json:"runner"`
	State           string   `json:"state"`
	Reason          string   `json:"reason,omitempty"`
	CandidateStatus string   `json:"candidateStatus"`
	RCStatus        string   `json:"rcStatus,omitempty"`
	RCReasons       []string `json:"rcReasons,omitempty"`
	// CarriedForward marks an RC result measured at the candidate commit.
	CarriedForward bool `json:"carriedForward,omitempty"`
}

// selective is the state NMS-V1-007 asks of a runner that may narrow.
// PUBLISH-ONLY is the outcome of the runners without a blocking bar only.
func (r runnerReport) selective() bool {
	want := statusPublishOnly
	if slices.Contains(blocking, r.Runner) {
		want = statusPass
	}
	return r.Status == want && r.FaultProof.stands()
}

func (p faultProof) stands() bool { return p.Status == proofZeroMiss && p.Reason == "" }

// measured reports whether the report holds a measurement.
func (r runnerReport) measured() bool { return r.Status != "" && r.Status != statusNotRun }

// judgeRelease judges the seven runners at the qualification candidate and,
// when RC is not nil, at the release candidate (NMS-V1-007). A regression is a
// blocking miss and never a demotion, and an absent report is never a
// demotion either: it could hide a regression.
func judgeRelease(request releaseRequest) (releaseReport, error) {
	report := releaseReport{Profile: releaseProfile, Findings: []string{}, CandidateCommit: request.CandidateCommit, Runners: []releaseRunner{}}
	var err error
	if report.BarSHA256, err = oneMeasurement(request.Candidate, request.CandidateCommit); err != nil {
		return report, err
	}
	if request.RC != nil {
		if err := request.checkRC(report.BarSHA256); err != nil {
			return report, err
		}
		report.RCCommit, report.CarryForward = request.RCCommit, request.Carried
	}
	for name := range request.Reasons {
		if !slices.Contains(allRunners, name) {
			return report, refuse("demotion-invalid", "%q is not a runner", name)
		}
	}
	states := map[string]int{}
	for _, name := range allRunners {
		entry, err := request.judgeRunner(name)
		if err != nil {
			return report, err
		}
		states[entry.State]++
		report.Runners = append(report.Runners, entry)
	}
	report.Selective = states[runnerSelective]
	if states[runnerRegressed] != 0 {
		report.Findings = append(report.Findings, releaseMiss)
	}
	if report.Selective < minimumSelective {
		report.Findings = append(report.Findings, releaseSlip)
	}
	if states[runnerNotRun] != 0 || states[runnerDemote] != 0 || request.RC == nil {
		report.Findings = append(report.Findings, releaseIncomplete)
	}
	report.Verdict = releaseShip
	if len(report.Findings) != 0 {
		report.Verdict = report.Findings[0]
	}
	return report, nil
}

// checkRC binds the RC reports to the named RC commit, to the candidate's bar
// and to the candidate's fault sets.
func (r releaseRequest) checkRC(bar string) error {
	if r.RCCommit == r.CandidateCommit {
		return refuse("release-commit-equal", "the candidate and the RC are both %s; name the RC's own commit, and give a %s record when it was not measured (REL-V1-014)", r.RCCommit, carryForwardProfile)
	}
	commits := []string{r.RCCommit}
	if c := r.Carried; c != nil {
		if c.Profile != carryForwardProfile || c.MeasuredCommit != r.CandidateCommit || c.RCCommit != r.RCCommit || strings.TrimSpace(c.Diff) == "" {
			return refuse("carry-forward-invalid", "the record must be a %s from %s to %s that names the diff", carryForwardProfile, r.CandidateCommit, r.RCCommit)
		}
		commits = append(commits, c.MeasuredCommit)
	}
	rcBar, err := oneMeasurement(r.RC, commits...)
	if err != nil {
		return err
	}
	if rcBar != bar {
		return refuse("release-bar-differs", "the release candidate was measured against another bar file")
	}
	for _, name := range allRunners {
		before, after := r.Candidate[name].FaultProof, r.RC[name].FaultProof
		if differ(before.FaultSetSHA256, after.FaultSetSHA256) || differ(before.PreregistrationSHA256, after.PreregistrationSHA256) {
			return refuse("release-fault-set-differs", "%s was proven on fault set %s (pre-registration %s) at the candidate and on %s (%s) at the RC",
				name, before.FaultSetSHA256, before.PreregistrationSHA256, after.FaultSetSHA256, after.PreregistrationSHA256)
		}
	}
	return nil
}

// differ compares two hashes when both are stated. A proof that did not run
// states none, and one that stands always does.
func differ(a, b string) bool { return a != "" && b != "" && a != b }

func (r releaseRequest) judgeRunner(name string) (releaseRunner, error) {
	before, after := r.Candidate[name], r.RC[name]
	entry := releaseRunner{Runner: name, CandidateStatus: statusNotRun, RCStatus: after.Status, RCReasons: after.Reasons}
	if before.Status != "" {
		entry.CandidateStatus = before.Status
	}
	entry.CarriedForward = after.Commit != "" && after.Commit == r.CandidateCommit
	reason := strings.TrimSpace(r.Reasons[name])
	regressed := before.measured() && after.measured() &&
		(before.selective() && !after.selective() || before.FaultProof.stands() && !after.FaultProof.stands())
	switch {
	case regressed && reason != "" && before.selective():
		return entry, refuse("demotion-after-regression", "%s regressed from %s to %s, which holds the release and cannot be demoted", name, r.CandidateCommit, r.RCCommit)
	case regressed:
		entry.State = runnerRegressed
		entry.Reason = fmt.Sprintf("%s at %s, %s at %s", describe(before), r.CandidateCommit, describe(after), r.RCCommit)
	case !before.measured() || r.RC != nil && !after.measured():
		entry.State = runnerNotRun
	case reason != "" && r.RC == nil && before.selective():
		// Only an RC report shows that the runner did not regress.
		entry.State, entry.Reason = runnerNotRun, "a demotion needs the RC report"
	case reason != "":
		entry.State, entry.Reason = runnerDemoted, reason
	case !before.selective():
		entry.State = runnerDemote
	default:
		entry.State = runnerSelective
	}
	return entry, nil
}

func describe(report runnerReport) string {
	return report.Status + " with fault proof " + report.FaultProof.Status
}

// oneMeasurement returns the bar every report shares. Each report must be for
// one of the commits.
func oneMeasurement(reports map[string]runnerReport, commits ...string) (bar string, err error) {
	first := true
	for _, name := range allRunners {
		report, ok := reports[name]
		switch {
		case !ok:
			continue
		case !slices.Contains(commits, report.Commit):
			return "", refuse("release-commit-mixed", "the %s report is for commit %s, want %s", name, report.Commit, strings.Join(commits, " or "))
		case !first && report.BarSHA256 != bar:
			return "", refuse("release-commit-mixed", "the %s report was measured against another bar than the reports before it", name)
		case report.FaultProof.stands() && (report.FaultProof.FaultSetSHA256 == "" || report.FaultProof.PreregistrationSHA256 == ""):
			return "", refuse("release-report-invalid", "the %s report has a fault proof that names no fault set or pre-registration", name)
		}
		first, bar = false, report.BarSHA256
	}
	if first {
		return "", refuse("release-report-missing", "no runner report was given")
	}
	return bar, nil
}

var reportStatuses = []string{statusPass, statusPublishOnly, statusFail, statusInvalid, statusNotRun}

// writtenByMeasure reports whether raw holds the report's members and nothing
// else. A second member of one name, or one in other letters, would win over
// the first when it is read.
func writtenByMeasure(raw []byte, report runnerReport) bool {
	again, err := json.Marshal(report)
	var compact bytes.Buffer
	if err != nil || json.Compact(&compact, raw) != nil {
		return false
	}
	// The encoder writes the replacement character for a bad byte as an
	// escape, and one it has read as itself.
	plain := func(data []byte) []byte { return bytes.ReplaceAll(data, []byte(`\ufffd`), []byte("\uFFFD")) }
	return bytes.Equal(plain(compact.Bytes()), plain(again))
}

// contradiction says where the report does not agree with itself, or nothing:
// every figure and the outcome follow from the PRs and the proof it lists.
func (r runnerReport) contradiction() string {
	proof := r.FaultProof
	if !hexSHA256.MatchString(r.BarSHA256) {
		return "names no bar file by its SHA-256"
	}
	for _, hash := range []string{proof.FaultSetSHA256, proof.PreregistrationSHA256} {
		if !hexSHA256.MatchString(hash) && (hash != "" || proof.stands()) {
			return "has a fault proof that does not name its fault set and pre-registration by SHA-256"
		}
	}
	if problem := r.Thresholds.problem(); problem != "" {
		return "has no usable bar: " + problem
	}
	if proof.ExcludedTests < 0 || proof.SuiteTests < 0 {
		return "has a negative test count"
	}
	if proof.stands() && len(proof.Misses) != 0 {
		return "lists misses under a zero-miss proof"
	}
	numbers, heads := map[int]bool{}, map[string]bool{}
	for _, pull := range r.PullRequests {
		if !hexSHA1.MatchString(pull.HeadSHA) || heads[pull.HeadSHA] {
			return fmt.Sprintf("measures the head of PR %d twice or names none", pull.Number)
		}
		heads[pull.HeadSHA], numbers[pull.Number] = true, true
		if pull.Narrowed != narrowedTier(pull.Tier) || !pull.costAgrees() {
			return fmt.Sprintf("has a tier or cost for PR %d that does not follow from its own figures", pull.Number)
		}
	}
	for _, pull := range slices.Concat(r.ExcludedPullRequests, r.NotRunPullRequests) {
		numbers[pull.Number] = true
	}
	if rows := len(r.PullRequests) + len(r.ExcludedPullRequests) + len(r.NotRunPullRequests); r.ListedPullRequests != rows || len(numbers) != rows {
		return "does not account for each listed PR once"
	}
	again := r
	again.summarize()
	stated, _ := json.Marshal(r)
	computed, err := json.Marshal(again)
	if err != nil || !bytes.Equal(stated, computed) {
		return "has totals that do not follow from its PRs"
	}
	// A report does not carry two of measure's inputs: whether a store was
	// damaged and whether the list was full. Either one only blocks.
	usable := replayList{Status: "OK"}
	for _, input := range []struct {
		list  replayList
		found evidence
	}{{usable, evidence{}}, {usable, evidence{damaged: true}}, {replayList{}, evidence{}}} {
		if status, reasons := judge(r.Thresholds, input.list, input.found, r); status == r.Status && slices.Equal(reasons, r.Reasons) {
			return ""
		}
	}
	return fmt.Sprintf("states %s %v, which does not follow from its figures", r.Status, r.Reasons)
}

// costAgrees checks the PR's cost ratio against its own times.
func (p pullResult) costAgrees() bool {
	cost := p.Cost
	if p.CostReason != "" && (!slices.Contains(costReasons, p.CostReason) || !p.Narrowed || cost.Ratio != nil || p.ReportSHA256 != "") {
		return false
	}
	if p.ReportSHA256 != "" && (!hexSHA256.MatchString(p.ReportSHA256) || !p.Narrowed || cost.Ratio == nil) {
		return false
	}
	switch {
	case !p.Narrowed:
		return cost.Ratio != nil && *cost.Ratio == 1
	case cost.Ratio == nil:
		return cost.Incomplete
	}
	return !cost.Incomplete && cost.SelectedMs >= 0 && cost.FullMs > 0 && *cost.Ratio == float64(cost.SelectedMs)/float64(cost.FullMs)
}

func readReports(names []string) (map[string]runnerReport, error) {
	reports := map[string]runnerReport{}
	for _, name := range names {
		raw, err := readInput(name)
		if err != nil {
			return nil, err
		}
		var report runnerReport
		if err := decodeStrict(raw, &report); err != nil || report.Profile != reportProfile || !slices.Contains(allRunners, report.Runner) || !hexSHA1.MatchString(report.Commit) || !slices.Contains(reportStatuses, report.Status) {
			return nil, refuse("release-report-invalid", "%s is not a %s report of one runner with a known status", name, reportProfile)
		}
		if !writtenByMeasure(raw, report) {
			return nil, refuse("release-report-invalid", "%s holds other members than the ones measure writes", name)
		}
		if problem := report.contradiction(); problem != "" {
			return nil, refuse("release-report-invalid", "%s %s", name, problem)
		}
		if _, ok := reports[report.Runner]; ok {
			return nil, refuse("release-report-repeated", "two reports are for %s", report.Runner)
		}
		reports[report.Runner] = report
	}
	return reports, nil
}

func runRelease(args []string, stdout, stderr io.Writer) int {
	fs := flags("release", "--candidate-commit FULL_SHA --candidate REPORT... [--rc-commit FULL_SHA --rc REPORT... [--carry-forward FILE]] [--demotions FILE] [--out FILE]",
		"--candidate-commit 0123456789012345678901234567890123456789 --candidate go.candidate.json --candidate jest.candidate.json"+
			" --rc-commit 1123456789012345678901234567890123456789 --rc go.rc.json --rc jest.rc.json --demotions demotions.json --out release.json", stderr)
	var candidates, confirmed repeated
	fs.Var(&candidates, "candidate", "measure report at the qualification candidate commit (repeatable, one for each runner)")
	fs.Var(&confirmed, "rc", "measure report at the release candidate commit (repeatable, one for each runner)")
	candidateCommit := fs.String("candidate-commit", "", "qualification candidate commit every --candidate report must be for, a full SHA")
	rcCommit := fs.String("rc-commit", "", "release candidate commit every --rc report must be for, a full SHA")
	carried := fs.String("carry-forward", "", carryForwardProfile+" record (REL-V1-014) that lets --rc reports be the ones measured at the candidate commit")
	owner := fs.String("demotions", "", demotionsProfile+" file holding the owner's reason for each demoted runner")
	out := fs.String("out", "", "write the report to this file (default stdout)")
	if code := parse(fs, args, stdout, candidateCommit); code >= 0 {
		return code
	}
	if len(candidates) == 0 || !hexSHA1.MatchString(*candidateCommit) || (len(confirmed) != 0) != (*rcCommit != "") ||
		*rcCommit != "" && !hexSHA1.MatchString(*rcCommit) || *carried != "" && *rcCommit == "" {
		fs.Usage()
		return 2
	}
	request := releaseRequest{CandidateCommit: *candidateCommit, RCCommit: *rcCommit}
	var err error
	if request.Candidate, err = readReports(candidates); err != nil {
		return failed(stderr, err)
	}
	if len(confirmed) != 0 {
		if request.RC, err = readReports(confirmed); err != nil {
			return failed(stderr, err)
		}
	}
	if *carried != "" {
		raw, err := readInput(*carried)
		if err != nil {
			return failed(stderr, err)
		}
		request.Carried = &carryForward{}
		if err := decodeStrict(raw, request.Carried); err != nil {
			return failed(stderr, refuse("carry-forward-invalid", "%s: %v", *carried, err))
		}
	}
	demoted := demotions{Profile: demotionsProfile}
	if *owner != "" {
		raw, err := readInput(*owner)
		if err != nil {
			return failed(stderr, err)
		}
		if json.Unmarshal(raw, &demoted) != nil || demoted.Profile != demotionsProfile {
			return failed(stderr, refuse("demotion-invalid", "%s is not a %s file", *owner, demotionsProfile))
		}
	}
	request.Reasons = demoted.Reasons
	report, err := judgeRelease(request)
	if err != nil {
		return failed(stderr, err)
	}
	if err := writeReport(stdout, *out, report); err != nil {
		return failed(stderr, err)
	}
	fmt.Fprintf(stderr, "narrowing-measure: release %s, %d of %d runners selective\n", report.Verdict, report.Selective, len(allRunners))
	for _, finding := range report.Findings[min(1, len(report.Findings)):] {
		fmt.Fprintf(stderr, "narrowing-measure: also %s\n", finding)
	}
	for _, entry := range report.Runners {
		if entry.State != runnerSelective {
			fmt.Fprintf(stderr, "narrowing-measure: %s %s %s\n", entry.Runner, entry.State, entry.Reason)
		}
	}
	if report.Verdict != releaseShip {
		return 1
	}
	return 0
}

// runReplay writes the plain replay report or, for agreement, the agreement
// figure. Both read one list and its run evidence, and neither needs a bar.
// bindList refuses a PR list that somebody may have edited after the runs. It
// is the one HEAD holds, or the one with the hash the caller names, such as
// the hash in the frozen bar.
func bindList(ctx context.Context, name, hash string, raw []byte) (string, error) {
	if hash == "" {
		return "committed", committed(ctx, name, raw)
	}
	if got := digest(raw); got != hash {
		return "", refuse("replay-list-hash-differs", "%s has SHA-256 %s, want %s", name, got, hash)
	}
	return "sha256", nil
}

func runReplay(ctx context.Context, name string, args []string, stdout, stderr io.Writer) int {
	fs := flags(name, "--list FILE [--list-sha256 HASH] --runner NAME --commit FULL_SHA --evidence DIR... --manifests DIR... [--out FILE]",
		"--list go.pulls.json --runner go --commit 0123456789012345678901234567890123456789 --evidence repo/.git/corvint/evidence --manifests manifests", stderr)
	listName := fs.String("list", "", "PR list written by `narrowing-measure list`, committed as it is unless --list-sha256 is given")
	listHash := fs.String("list-sha256", "", "SHA-256 the list must have, such as the one in the frozen bar")
	runner := fs.String("runner", "", "runner to report")
	commit := fs.String("commit", "", "Corvint commit that made the runs, a full SHA")
	var stores, manifests repeated
	fs.Var(&manifests, "manifests", "directory of the runs' corvint test --manifest files (repeatable)")
	fs.Var(&stores, "evidence", "run evidence store, <git-dir>/corvint/evidence (repeatable)")
	out := fs.String("out", "", "write the report to this file (default stdout)")
	if code := parse(fs, args, stdout, listName, runner, commit); code >= 0 {
		return code
	}
	if !hexSHA1.MatchString(*commit) || *listHash != "" && !hexSHA256.MatchString(*listHash) || len(stores) == 0 || len(manifests) == 0 || !slices.Contains(allRunners, *runner) {
		fs.Usage()
		return 2
	}
	raw, err := readInput(*listName)
	if err != nil {
		return failed(stderr, err)
	}
	list, err := decodeList(raw)
	if err != nil {
		return failed(stderr, err)
	}
	if list.Status != "OK" || len(list.PullRequests) == 0 {
		return failed(stderr, refuse("replay-list-invalid", "%s has status %q and %d PRs %s", *listName, list.Status, len(list.PullRequests), list.Reason))
	}
	binding, err := bindList(ctx, *listName, *listHash, raw)
	if err != nil {
		return failed(stderr, err)
	}
	found, err := loadEvidence(stores, manifests, *commit)
	if err != nil {
		return failed(stderr, err)
	}
	var report any
	incomplete, short := found.damaged, ""
	if name == "agreement" {
		figure := buildAgreement(*runner, *commit, list, found)
		short = figure.check(raw, binding, list, figure.ComparedPRs)
		fmt.Fprintf(stderr, "narrowing-measure: %s %d of %d PRs agree (%d by failing), %d excluded; %d plans were narrowed, %d selected nothing for the runner\n",
			*runner, figure.AgreeingPRs, figure.ComparedPRs, figure.AgreeingByFailing, len(figure.Excluded), figure.NarrowedPRs, figure.NoSelectionPRs)
		report = figure
	} else {
		replay := buildReplayReport(*runner, *commit, list, found)
		short = replay.check(raw, binding, list, replay.ListedPullRequests-len(replay.NotRunPullRequests))
		incomplete = incomplete || len(replay.NotRunPullRequests) != 0 || replay.SelectionStatus != costMeasured
		fmt.Fprintf(stderr, "narrowing-measure: %s replayed %d of %d PRs, %d excluded, %d NOT_RUN. %s\n", *runner, replay.MeasuredPullRequests, replay.ListedPullRequests,
			len(replay.ExcludedPullRequests), len(replay.NotRunPullRequests), replayRole)
		if replay.SelectionNotMeasured != 0 {
			fmt.Fprintf(stderr, "narrowing-measure: selection share NOT_MEASURED: %d PRs selected units their full run does not name\n", replay.SelectionNotMeasured)
		}
		report = replay
	}
	if short != "" {
		fmt.Fprintf(stderr, "narrowing-measure: %s\n", short)
	}
	if err := writeReport(stdout, *out, report); err != nil {
		return failed(stderr, err)
	}
	if incomplete || short != "" {
		return 1
	}
	return 0
}

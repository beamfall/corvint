// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/Beamfall/corvint/internal/testid"
)

const (
	replayReportProfile = "narrowing-replay-report/0"
	agreementProfile    = "narrowing-agreement/0"
	releaseProfile      = "narrowing-release/0"

	// replayRole is the statement NMS-V1-010 requires in every replay report.
	replayRole = "This replay reports how much was selected. It is not miss evidence: misses are measured by the fault-injection set."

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

var allRunners = []string{testid.Go, testid.Vitest, testid.Jest, testid.Playwright, testid.Pytest, testid.RSpec, testid.Minitest}

// replayReport is the plain replay of one list (NMS-V1-010).
type replayReport struct {
	Profile    string `json:"profile"`
	Runner     string `json:"runner"`
	Commit     string `json:"commit"`
	Repository string `json:"repository"`
	PinSHA     string `json:"pinSha"`
	Statement  string `json:"statement"`

	ListedPullRequests   int `json:"listedPullRequests"`
	MeasuredPullRequests int `json:"measuredPullRequests"`
	// SelectionShareMedian is the median of selected units over suite units.
	SelectionShareMedian *float64 `json:"selectionShareMedian"`
	// OverSelection stays NOT_MEASURED: NMS-V1-010 asks for it and no
	// requirement says which selected unit was not needed.
	OverSelection string `json:"overSelection"`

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
}

func buildReplayReport(runner, commit string, list replayList, found evidence) replayReport {
	report := replayReport{
		Profile: replayReportProfile, Runner: runner, Commit: commit, Repository: list.Repository, PinSHA: list.PinSHA, Statement: replayRole,
		ListedPullRequests: len(list.PullRequests), OverSelection: costNotMeasured, ExcludedPullRequests: []pullReason{},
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
			report.PullRequests = append(report.PullRequests, replayedPull{pull.Number, pull.HeadSHA, result.SelectedUnits, result.SuiteUnits})
			shares = append(shares, float64(result.SelectedUnits)/float64(result.SuiteUnits))
		}
	}
	report.MeasuredPullRequests = len(report.PullRequests)
	if n := len(shares); n != 0 {
		slices.Sort(shares)
		middle := (shares[(n-1)/2] + shares[n/2]) / 2
		report.SelectionShareMedian = &middle
	}
	return report
}

// agreementReport is the share of PRs whose narrowed run and full run end the
// same way on one commit (NMS-V1-011).
type agreementReport struct {
	Profile    string `json:"profile"`
	Runner     string `json:"runner"`
	Commit     string `json:"commit"`
	Repository string `json:"repository"`

	ListedPullRequests int       `json:"listedPullRequests"`
	ComparedPRs        int       `json:"comparedPullRequests"`
	AgreeingPRs        int       `json:"agreeingPullRequests"`
	Agreement          *float64  `json:"agreement"`
	AgreementWilson95  []float64 `json:"agreementWilson95"`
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
		full, missing := found.baselineRun(runner, pull)
		narrowed := recordedRun{}
		if missing == "" {
			narrowed, missing = found.planRun(pull)
		}
		if missing != "" {
			report.Excluded = append(report.Excluded, pullReason{pull.Number, missing})
			continue
		}
		report.ComparedPRs++
		if narrowed.result == full.result {
			report.AgreeingPRs++
			continue
		}
		report.Disagreeing = append(report.Disagreeing, pullReason{pull.Number, "narrowed " + narrowed.result + ", full " + full.result})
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

type releaseReport struct {
	Profile         string          `json:"profile"`
	Verdict         string          `json:"verdict"`
	CandidateCommit string          `json:"candidateCommit"`
	RCCommit        string          `json:"rcCommit,omitempty"`
	BarSHA256       string          `json:"barSha256"`
	Selective       int             `json:"selectiveRunners"`
	Runners         []releaseRunner `json:"runners"`
}

type releaseRunner struct {
	Runner          string   `json:"runner"`
	State           string   `json:"state"`
	Reason          string   `json:"reason,omitempty"`
	CandidateStatus string   `json:"candidateStatus"`
	RCStatus        string   `json:"rcStatus,omitempty"`
	RCReasons       []string `json:"rcReasons,omitempty"`
}

// selective is the state NMS-V1-007 asks of a runner that may narrow.
func (r runnerReport) selective() bool {
	return (r.Status == statusPass || r.Status == statusPublishOnly) && r.FaultProof.Status == proofZeroMiss && r.FaultProof.Reason == ""
}

// buildRelease judges the seven runners at the qualification candidate and,
// when rc is not nil, at the release candidate (NMS-V1-007). A regression is a
// blocking miss and never a demotion.
func buildRelease(candidate, rc map[string]runnerReport, reasons map[string]string) (releaseReport, error) {
	report := releaseReport{Profile: releaseProfile, Runners: []releaseRunner{}}
	var err error
	if report.CandidateCommit, report.BarSHA256, err = oneMeasurement(candidate); err != nil {
		return report, err
	}
	if rc != nil {
		var bar string
		if report.RCCommit, bar, err = oneMeasurement(rc); err != nil {
			return report, err
		}
		if bar != report.BarSHA256 {
			return report, refuse("release-bar-differs", "the release candidate was measured against another bar file")
		}
	}
	for name := range reasons {
		if !slices.Contains(allRunners, name) {
			return report, refuse("demotion-invalid", "%q is not a runner", name)
		}
	}
	states := map[string]int{}
	for _, name := range allRunners {
		before, measured := candidate[name]
		entry := releaseRunner{Runner: name, CandidateStatus: statusNotRun}
		if measured {
			entry.CandidateStatus = before.Status
		}
		after, confirmed := rc[name]
		if confirmed {
			entry.RCStatus, entry.RCReasons = after.Status, after.Reasons
		}
		reason := strings.TrimSpace(reasons[name])
		switch {
		case reason != "" && before.selective() && confirmed && after.Status != statusNotRun && !after.selective():
			return report, refuse("demotion-after-regression", "%s regressed from %s to %s, which holds the release and cannot be demoted", name, report.CandidateCommit, report.RCCommit)
		case reason != "":
			entry.State, entry.Reason = runnerDemoted, reason
		case !before.selective():
			entry.State = runnerDemote
		case rc == nil:
			entry.State = runnerSelective
		case !confirmed || after.Status == statusNotRun:
			entry.State = runnerNotRun
		case after.selective():
			entry.State = runnerSelective
		default:
			entry.State = runnerRegressed
			entry.Reason = fmt.Sprintf("%s at %s, %s at %s", before.Status, report.CandidateCommit, after.Status, report.RCCommit)
		}
		states[entry.State]++
		report.Runners = append(report.Runners, entry)
	}
	report.Selective = states[runnerSelective]
	switch {
	case states[runnerRegressed] != 0:
		report.Verdict = releaseMiss
	case states[runnerNotRun] != 0:
		report.Verdict = releaseIncomplete
	case report.Selective < minimumSelective:
		report.Verdict = releaseSlip
	case states[runnerDemote] != 0 || rc == nil:
		report.Verdict = releaseIncomplete
	default:
		report.Verdict = releaseShip
	}
	return report, nil
}

// oneMeasurement returns the commit and bar every report shares.
func oneMeasurement(reports map[string]runnerReport) (commit, bar string, err error) {
	for _, name := range allRunners {
		report, ok := reports[name]
		switch {
		case !ok:
		case commit == "":
			commit, bar = report.Commit, report.BarSHA256
		case report.Commit != commit || report.BarSHA256 != bar:
			return "", "", refuse("release-commit-mixed", "the %s report is for commit %s and another report is for %s, or their bars differ", name, report.Commit, commit)
		}
	}
	if commit == "" {
		return "", "", refuse("release-report-missing", "no runner report was given")
	}
	return commit, bar, nil
}

func readReports(names []string) (map[string]runnerReport, error) {
	reports := map[string]runnerReport{}
	for _, name := range names {
		raw, err := readInput(name)
		if err != nil {
			return nil, err
		}
		var report runnerReport
		if err := json.Unmarshal(raw, &report); err != nil || report.Profile != reportProfile || !slices.Contains(allRunners, report.Runner) || !hexSHA1.MatchString(report.Commit) {
			return nil, refuse("release-report-invalid", "%s is not a %s report of one runner", name, reportProfile)
		}
		if _, ok := reports[report.Runner]; ok {
			return nil, refuse("release-report-repeated", "two reports are for %s", report.Runner)
		}
		reports[report.Runner] = report
	}
	return reports, nil
}

func runRelease(args []string, stdout, stderr io.Writer) int {
	fs := flags("release", "--candidate REPORT... [--rc REPORT...] [--demotions FILE] [--out FILE]",
		"--candidate go.candidate.json --candidate jest.candidate.json --rc go.rc.json --rc jest.rc.json --demotions demotions.json --out release.json", stderr)
	var candidates, confirmed repeated
	fs.Var(&candidates, "candidate", "measure report at the qualification candidate commit (repeatable, one for each runner)")
	fs.Var(&confirmed, "rc", "measure report at the release candidate commit (repeatable)")
	owner := fs.String("demotions", "", demotionsProfile+" file holding the owner's reason for each demoted runner")
	out := fs.String("out", "", "write the report to this file (default stdout)")
	if code := parse(fs, args, stdout); code >= 0 {
		return code
	}
	if len(candidates) == 0 {
		fs.Usage()
		return 2
	}
	candidate, err := readReports(candidates)
	if err != nil {
		return failed(stderr, err)
	}
	var rc map[string]runnerReport
	if len(confirmed) != 0 {
		if rc, err = readReports(confirmed); err != nil {
			return failed(stderr, err)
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
	report, err := buildRelease(candidate, rc, demoted.Reasons)
	if err != nil {
		return failed(stderr, err)
	}
	if err := writeReport(stdout, *out, report); err != nil {
		return failed(stderr, err)
	}
	fmt.Fprintf(stderr, "narrowing-measure: release %s, %d of %d runners selective\n", report.Verdict, report.Selective, len(allRunners))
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
func runReplay(name string, args []string, stdout, stderr io.Writer) int {
	fs := flags(name, "--list FILE --runner NAME --commit FULL_SHA --evidence DIR... --manifests DIR [--out FILE]",
		"--list go.pulls.json --runner go --commit 0123456789012345678901234567890123456789 --evidence repo/.git/corvint/evidence --manifests manifests", stderr)
	listName := fs.String("list", "", "PR list written by `narrowing-measure list`")
	runner := fs.String("runner", "", "runner to report")
	commit := fs.String("commit", "", "Corvint commit that made the runs, a full SHA")
	manifests := fs.String("manifests", "", "directory of the runs' corvint test --manifest files")
	var stores repeated
	fs.Var(&stores, "evidence", "run evidence store, <git-dir>/corvint/evidence (repeatable)")
	out := fs.String("out", "", "write the report to this file (default stdout)")
	if code := parse(fs, args, stdout, listName, runner, commit, manifests); code >= 0 {
		return code
	}
	if !hexSHA1.MatchString(*commit) || len(stores) == 0 || !slices.Contains(allRunners, *runner) {
		fs.Usage()
		return 2
	}
	raw, err := readInput(*listName)
	if err != nil {
		return failed(stderr, err)
	}
	var list replayList
	if json.Unmarshal(raw, &list) != nil || list.Profile != listProfile || len(list.PullRequests) == 0 {
		return failed(stderr, refuse("replay-list-invalid", "%s is not a %s list with PRs", *listName, listProfile))
	}
	found, err := loadEvidence(stores, *manifests, *commit)
	if err != nil {
		return failed(stderr, err)
	}
	var report any
	incomplete := found.damaged
	if name == "agreement" {
		figure := buildAgreement(*runner, *commit, list, found)
		incomplete = incomplete || figure.ComparedPRs == 0
		fmt.Fprintf(stderr, "narrowing-measure: %s %d of %d PRs agree, %d excluded\n", *runner, figure.AgreeingPRs, figure.ComparedPRs, len(figure.Excluded))
		report = figure
	} else {
		replay := buildReplayReport(*runner, *commit, list, found)
		incomplete = incomplete || len(replay.NotRunPullRequests) != 0
		fmt.Fprintf(stderr, "narrowing-measure: %s replayed %d of %d PRs, %d excluded, %d NOT_RUN. %s\n", *runner, replay.MeasuredPullRequests, replay.ListedPullRequests,
			len(replay.ExcludedPullRequests), len(replay.NotRunPullRequests), replayRole)
		report = replay
	}
	if err := writeReport(stdout, *out, report); err != nil {
		return failed(stderr, err)
	}
	if incomplete {
		return 1
	}
	return 0
}

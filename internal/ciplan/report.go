// SPDX-License-Identifier: Apache-2.0

package ciplan

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Beamfall/corvint/internal/langplugin"
	"github.com/Beamfall/corvint/internal/sessiontest"
)

const (
	// NotObserved states a figure nothing recorded.
	NotObserved = "NOT_OBSERVED"
	// SummaryBytes bounds a job summary (GHA-V1-011); GitHub accepts 1 MiB
	// per step and shows one job's summaries together.
	SummaryBytes = 64 << 10
	// summaryTail is kept free for the truncation marker and the totals.
	summaryTail = 512

	// ShadowProfile is the would-be-miss report's schema (GHA-V1-020).
	ShadowProfile = "corvint-ci-shadow-report/0"
	// ShadowComplete and ShadowIncomplete say whether the full run left every
	// receipt it owed and named what failed. An incomplete report never states
	// that nothing was missed.
	ShadowComplete   = "COMPLETE"
	ShadowIncomplete = "INCOMPLETE"
)

// Summary renders the job summary (GHA-V1-011) in at most limit bytes.
// archive is the release archive's digest, empty when the caller has none.
func Summary(plan Plan, archive string, limit int) string {
	var b strings.Builder
	mode := "narrowed"
	switch {
	case plan.Full:
		mode = "full"
	case len(plan.Runners) == 0:
		mode = "nothing to run"
	}
	if plan.Reason != "" {
		mode += ", " + cell(plan.Reason)
	}
	kill := "off"
	if plan.KillSwitch != "" {
		kill = "active, " + cell(plan.KillSwitch)
	}
	if archive == "" {
		archive = NotObserved
	}
	fmt.Fprintf(&b, "## Corvint test plan\n\n- Range: %s..%s\n- Selection: %s\n- Kill switch: %s\n- Corvint: %s, archive digest %s\n- Time saved: %s\n",
		cell(plan.Base), cell(plan.Head), mode, kill, cell(plan.Version), cell(archive), saved(plan))
	selected := 0
	rows := make([]string, 0, len(plan.Runners)+len(plan.Reasons))
	for _, runner := range plan.Runners {
		selected += runner.Selected
		total, run := NotObserved, "narrowed"
		if runner.Total != nil {
			total = strconv.Itoa(*runner.Total)
		}
		if runner.Full {
			run = "full"
		}
		rows = append(rows, fmt.Sprintf("| %s | %d | %s | %s | %d | %s |\n", cell(runner.Runner), runner.Selected, total, run, runner.Manifest.ShardCount, cell(runner.Reason)))
	}
	if len(plan.Runners) != 0 {
		rows[0] = "\n| Runner | Selected units | Total units | Run | Shards | Why |\n|---|---|---|---|---|---|\n" + rows[0]
	}
	for i, check := range plan.Checks {
		row := fmt.Sprintf("- %s\n", cell(check))
		if i == 0 {
			row = "\nChecks the plan names and no Corvint shard runs:\n\n" + row
		}
		rows = append(rows, row)
	}
	for i, reason := range plan.Reasons {
		row := fmt.Sprintf("- %s: %s\n", cell(reason.Code), cell(reason.Text))
		if i == 0 {
			row = "\nReasons:\n\n" + row
		}
		rows = append(rows, row)
	}
	shown := 0
	for _, row := range rows {
		if b.Len()+len(row) > limit-summaryTail {
			break
		}
		_, _ = b.WriteString(row)
		shown++
	}
	if shown != len(rows) {
		fmt.Fprintf(&b, "\n(truncated: %d of %d lines shown)\n", shown, len(rows))
	}
	fmt.Fprintf(&b, "\nTotals: %d runners, %d selected units, %d jobs, %d reasons.\n", len(plan.Runners), selected, len(plan.Matrix.Include), len(plan.Reasons))
	return b.String()
}

func saved(plan Plan) string {
	if plan.EstimatedSavedMilliseconds == nil {
		return NotObserved
	}
	return fmt.Sprintf("%.1f s (estimate, from the recorded durations of the Go packages left out)", float64(*plan.EstimatedSavedMilliseconds)/1000)
}

// cell keeps repository text on one line and inert in GitHub Markdown.
func cell(text string) string {
	const most = 400
	var b strings.Builder
	text = strings.Join(strings.Fields(text), " ")
	for i, r := range text {
		if i >= most {
			_, _ = b.WriteString("...")
			break
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			// A bidirectional or zero-width character could show another
			// text than the one the repository holds.
			_, _ = fmt.Fprintf(&b, "(U+%04X)", r)
			continue
		}
		if strings.ContainsRune("\\`*_[]<>|#!&~", r) {
			_ = b.WriteByte('\\')
		}
		_, _ = b.WriteRune(r)
		if linksAfter(text[:i+utf8.RuneLen(r)], text[i+utf8.RuneLen(r):]) {
			_, _ = b.WriteString("<!-- -->")
		}
	}
	return b.String()
}

// linksAfter reports whether GitHub could make a link of the text around this
// point: a bare URL, a host that starts with www, a mention, an e-mail address
// or an issue reference. It links those without any Markdown character that a
// backslash could escape, so an empty comment parts them instead.
func linksAfter(before, after string) bool {
	switch before[len(before)-1] {
	case ':':
		return strings.HasPrefix(after, "//")
	case 'w', 'W':
		return strings.HasPrefix(after, ".") && len(before) >= 3 && strings.EqualFold(before[len(before)-3:], "www")
	case '@', '#':
		return after != "" && (after[0] >= '0' && after[0] <= '9' || after[0]|0x20 >= 'a' && after[0]|0x20 <= 'z')
	}
	return false
}

// Miss is one unit that failed in the full run and that the plan left out,
// with the plan's reason (GHA-V1-020).
type Miss struct {
	Outcome string `json:"outcome"`
	Reason  string `json:"reason"`
	Runner  string `json:"runner"`
	Slice   string `json:"slice"`
	Unit    string `json:"unit"`
}

// ShadowReport compares one plan with a full run of the same tree.
// Undetermined lists each failure the full run reports at a coarser grain
// than the plan selected at, or without naming a test (Unit is then empty), so
// it can be neither a hit nor a miss.
type ShadowReport struct {
	Base           string   `json:"base"`
	Full           int      `json:"full"`
	FullPlanDigest string   `json:"fullPlanDigest"`
	Head           string   `json:"head"`
	Incomplete     []string `json:"incomplete"`
	Misses         []Miss   `json:"misses"`
	PlanDigest     string   `json:"planDigest"`
	Profile        string   `json:"profile"`
	Selected       int      `json:"selected"`
	State          string   `json:"state"`
	Undetermined   []Miss   `json:"undetermined"`
}

// Shadow reports what plan would have missed of the full run that full's
// receipts record. Every receipt the full plan owes must verify and every
// failed invocation must name a failing test; otherwise the report is
// INCOMPLETE and still lists the failures it can see. An invocation has one
// exit code, so one that names a test cannot show a second, unnamed failure.
func Shadow(plan, full Plan, receipts []sessiontest.Receipt, unreadable []string) (ShadowReport, error) {
	report := ShadowReport{Base: plan.Base, Head: plan.Head, Incomplete: slices.Clone(unreadable), Misses: []Miss{}, Profile: ShadowProfile, State: ShadowComplete, Undetermined: []Miss{}}
	if report.Incomplete == nil {
		report.Incomplete = []string{}
	}
	var err error
	if report.PlanDigest, err = sessiontest.Digest(plan); err != nil {
		return report, err
	}
	if report.FullPlanDigest, err = sessiontest.Digest(full); err != nil {
		return report, err
	}
	if !full.Full {
		return report, refusal(CodeInvalid, "the full run's plan is not a full plan; plan it with the kill switch set to full")
	}
	if plan.Base != full.Base || plan.Head != full.Head || plan.SourceDigest != full.SourceDigest {
		return report, refusal(CodeInvalid, "the plan and the full run are not for the same commits and tree")
	}
	for _, runner := range plan.Runners {
		report.Selected += runner.Selected
	}
	claimed := 0
	for _, runner := range full.Runners {
		report.Full += runner.Selected
		own := []sessiontest.Receipt{}
		for _, receipt := range receipts {
			if receipt.ManifestDigest == runner.ManifestDigest {
				own = append(own, receipt)
			}
		}
		claimed += len(own)
		result, reasons := sessiontest.Verify(runner.Manifest, runner.ManifestDigest, own, nil)
		if result == sessiontest.ResultIncomplete {
			for _, reason := range reasons {
				report.Incomplete = append(report.Incomplete, runner.Runner+": "+reason)
			}
			if len(reasons) == 0 {
				report.Incomplete = append(report.Incomplete, runner.Runner+": the full run is incomplete")
			}
		}
		selection, planned := plan.Find(runner.Runner)
		named, unnamed := false, 0
		for _, receipt := range own {
			for _, invocation := range receipt.Invocations {
				found := false
				for _, outcome := range invocation.Outcomes {
					switch outcome.Outcome {
					case sessiontest.OutcomeFail, sessiontest.OutcomeBuildFailed, sessiontest.OutcomeTimedOut:
						found = true
						report.judge(plan, runner.Runner, selection, planned, outcome)
					}
				}
				named = named || found
				if invocation.Exit != 0 && !found {
					unnamed++
				}
			}
		}
		if unnamed == 0 && result == sessiontest.ResultFail && !named {
			unnamed = 1
		}
		if unnamed != 0 && !(planned && selection.Full) {
			// The run failed and no receipt says which test did, so the
			// plan may have left that test out.
			report.Incomplete = append(report.Incomplete, runner.Runner+": the full run failed without naming a failing test")
			report.Undetermined = append(report.Undetermined, Miss{Outcome: sessiontest.OutcomeFail, Runner: runner.Runner, Reason: fmt.Sprintf("the full run failed %d times without naming a failing test, so whether the plan selects it is not known", unnamed)})
		}
	}
	if claimed != len(receipts) {
		report.Incomplete = append(report.Incomplete, fmt.Sprintf("%d receipts are not of this full run", len(receipts)-claimed))
	}
	if len(report.Incomplete) != 0 {
		report.State = ShadowIncomplete
	}
	return report, nil
}

// judge records one unit that failed in the full run, unless the plan
// ran all of it.
func (r *ShadowReport) judge(plan Plan, name string, selection RunnerPlan, planned bool, outcome sessiontest.Outcome) {
	miss := Miss{Outcome: outcome.Outcome, Runner: name, Slice: outcome.Slice, Unit: outcome.Unit, Reason: "the plan selects no " + name + " test: " + plan.Reason}
	if !planned {
		// A full run may name a language command where the plan names one of
		// the language's runners.
		if slices.ContainsFunc(plan.Runners, func(runner RunnerPlan) bool {
			language, ok := langplugin.RunnerLanguage(runner.Runner)
			return ok && language == name
		}) {
			miss.Reason = "the plan runs part of the " + name + " tests and the full run does not name the one that failed: " + plan.Reason
			r.Undetermined = append(r.Undetermined, miss)
			return
		}
		r.Misses = append(r.Misses, miss)
		return
	}
	if selection.Full {
		return
	}
	partial := strings.HasPrefix(outcome.Unit, "declared:")
	for _, unit := range selection.Manifest.Units {
		if unit.Unit != outcome.Unit {
			continue
		}
		if unit.Slice != sessiontest.SliceSelected {
			return
		}
		partial = true
	}
	if partial {
		miss.Reason = "the plan runs part of these tests and the full run does not name the one that failed: " + selection.Reason
		r.Undetermined = append(r.Undetermined, miss)
		return
	}
	miss.Reason = "no selected change reaches it: " + selection.Reason
	r.Misses = append(r.Misses, miss)
}

// Section renders the report as a job summary section in at most limit
// bytes.
func (r ShadowReport) Section(limit int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## Corvint shadow report\n\n- State: %s\n- Selected units: %d of %d in the full run\n- Would-be misses: %d\n- Undetermined failures: %d\n",
		r.State, r.Selected, r.Full, len(r.Misses), len(r.Undetermined))
	rows := []string{}
	for _, reason := range r.Incomplete {
		rows = append(rows, "- Incomplete: "+cell(reason)+"\n")
	}
	for _, miss := range r.Misses {
		rows = append(rows, fmt.Sprintf("- Would-be miss: %s %s (%s). %s\n", cell(miss.Unit), cell(miss.Slice), miss.Outcome, cell(miss.Reason)))
	}
	for _, miss := range r.Undetermined {
		unit := miss.Unit
		if unit == "" {
			unit = "a " + miss.Runner + " run"
		}
		rows = append(rows, fmt.Sprintf("- Undetermined: %s (%s). %s\n", cell(unit), miss.Outcome, cell(miss.Reason)))
	}
	if len(rows) != 0 {
		_ = b.WriteByte('\n')
	}
	for shown, row := range rows {
		if b.Len()+len(row) > limit-summaryTail {
			fmt.Fprintf(&b, "\n(truncated: %d of %d lines shown)\n", shown, len(rows))
			break
		}
		_, _ = b.WriteString(row)
	}
	return b.String()
}

// SPDX-License-Identifier: Apache-2.0

package agenthook

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Beamfall/corvint/internal/secretscreen"
	"github.com/Beamfall/corvint/internal/selectionswitch"
)

// The report bounds (AGT-V1-016).
const (
	maxListed    = 20
	maxItemBytes = 300
	maxCodes     = 5
)

// item makes one identifier safe to print: one line, bounded, screened. A name that could
// read as prose, markup or a code span to the agent is quoted, so it stands as a name.
func item(text string) string {
	if printable(text) && strings.ContainsAny(text, " `\"'<>") {
		return bounded(strconv.Quote(text))
	}
	return sentence(text)
}

// sentence is item for text that is meant as prose, such as the planner's reason.
func sentence(text string) string {
	if !printable(text) {
		text = strconv.QuoteToASCII(text)
	}
	return bounded(text)
}

func printable(text string) bool {
	return utf8.ValidString(text) && !strings.ContainsFunc(text, func(r rune) bool { return !unicode.IsPrint(r) })
}

// bounded cuts and screens text that is already one line.
func bounded(text string) string {
	if screened, hit := secretscreen.Screen(text); hit {
		text = screened
	}
	if len(text) > maxItemBytes {
		text = strings.ToValidUTF8(text[:maxItemBytes], "") + "...[truncated]"
	}
	return text
}

// list writes at most maxListed items and, when it cut any, a line with the total.
func list(lines *strings.Builder, items []string, format func(string) string) {
	for index, entry := range items {
		if index == maxListed {
			fmt.Fprintf(lines, "- ...[truncated] %d more, %d in total\n", len(items)-maxListed, len(items))
			return
		}
		fmt.Fprintf(lines, "- %s\n", format(entry))
	}
}

func plural(count int, noun string) string {
	if count == 1 {
		return "1 " + noun
	}
	return strconv.Itoa(count) + " " + noun + "s"
}

// unknownText is the one form of a report that does not trust the plan
// (AGT-V1-013). base is the session's start commit, or empty when there is none
// to name.
func unknownText(reason, detail, base string) string {
	var text strings.Builder
	fmt.Fprintf(&text, "corvint: UNKNOWN, run all (reason: %s", sentence(reason))
	if detail != "" {
		fmt.Fprintf(&text, ": %s", detail)
	}
	text.WriteString(")")
	if base != "" {
		fmt.Fprintf(&text, "\nrun: %s=full corvint test --base %s", selectionswitch.Variable, base)
	}
	return text.String()
}

// unknownSelection names an unknown CORVINT_SELECTION value. It is the one
// environment value a report may hold (AGT-V1-013), so it is bounded and screened.
func unknownSelection(value string) string {
	if len(value) > 64 {
		value = strings.ToValidUTF8(value[:64], "") + "..."
	}
	return selectionswitch.Variable + "=" + bounded(strconv.QuoteToASCII(value))
}

// codes joins the distinct reason codes of a plan that is trusted but not complete.
func codes(all []string) string {
	all = slices.Compact(slices.Sorted(slices.Values(all)))
	if len(all) > maxCodes {
		all = append(all[:maxCodes:maxCodes], "...")
	}
	for index := range all {
		all[index] = item(all[index])
	}
	return strings.Join(all, ", ")
}

// uncountedText says why no receipt counts for the tree (AGT-V1-014). A report that only said
// "no receipt" would send the agent to run tests that already passed.
func uncountedText(code string) string {
	return "no receipt counts for this tree: " + meaning(code) + " (reason: " + sentence(code) + ")"
}

// rerunText says that a passing run leaves the flag as it is, so that the command of the report
// does not read as the way to clear it. It is empty where a run can clear the flag, as for
// receipts this one event could not read.
func rerunText(uncounted string) string {
	switch uncounted {
	case "", ReasonReceiptsUnreadable, ReasonTimeout:
		return ""
	}
	return "a passing run of the tests does not clear this\n"
}

// ignoredText stands in every report that counts a receipt. A receipt records what Git reports, so
// an ignored file can appear, change or go after the run unseen, and neither the receipt nor the
// tree at the end of the turn tells whether there was one (AGT-V1-014).
const ignoredText = "Git-ignored files were not checked for changes since the run"

// unrunMark stands behind a selected test that a run of `corvint test` leaves out: a make target, a
// CI job, a language declared without a command, or an excluded unit. No receipt can show that it
// passed (AGT-V1-013).
const unrunMark = " (not run by corvint test)"

// fullRunText is what a passing full run proves when there is no plan to compare it with. It does
// not say that every test passed, because `corvint test` does not run every one (AGT-V1-013).
const fullRunText = "a full run of corvint test passed for this tree\n" +
	"not run by corvint test: make targets, CI jobs, excluded tests, languages declared without a command, and the checks a run names as still required\n" +
	ignoredText

// damagedText says why tests are open although an older receipt may show that they passed
// (AGT-V1-014, RVD-V1-010).
const damagedText = "a stored run record for this tree cannot be read, so the tests it may hold count as open (reason: " + ReasonRunEvidenceCorrupt + ")"

// foreignText says why tests are open although a run on this tree passed them (AGT-V1-014).
const foreignText = "a passing run for this tree names another corvint build or command, or none, so it does not count (reason: " + ReasonReceiptOtherTool + ")"

// builtMark stands behind a selected package that only had to build (AGT-V1-013). It does not hold
// the turn, and no report with one says that every selected test passed.
const builtMark = " (built only, no test reaches the change)"

// causes are the lines that say why records of this tree do not count.
func causes(damaged, foreign bool) string {
	text := ""
	if damaged {
		text += damagedText + "\n"
	}
	if foreign {
		text += foreignText + "\n"
	}
	return text
}

// openNames returns the open tests by name and whether `corvint test` runs none of a name's open
// units.
func openNames(plan Plan, found standing) map[string]bool {
	open := map[string]bool{}
	for _, test := range plan.Tests {
		if found.pending[test.Unit] {
			before, seen := open[test.Name]
			open[test.Name] = found.unrun[test.Unit] && (before || !seen)
		}
	}
	return open
}

// reportText is the end-of-turn report of a trusted plan: every selected test,
// those without a receipt marked, the changed paths they leave open, and one
// command (AGT-V1-013, AGT-V1-014). uncounted is the reason when no receipt can count.
func reportText(plan Plan, changed int, found standing, flagged []string, uncounted string) string {
	mark, heading := " (no receipt)", "no receipt for this tree"
	if uncounted != "" {
		mark, heading = " (no receipt counts)", uncountedText(uncounted)
	}
	var text strings.Builder
	fmt.Fprintf(&text, "corvint: %s selected for %s since %.12s\n", plural(len(plan.Tests), "test"), plural(changed, "changed path"), plan.Base)
	names := make([]string, 0, len(plan.Tests))
	for _, test := range plan.Tests {
		if !slices.Contains(names, test.Name) {
			names = append(names, test.Name)
		}
	}
	open, built := openNames(plan, found), map[string]bool{}
	for _, test := range plan.Tests {
		built[test.Name] = built[test.Name] || found.built[test.Unit]
	}
	// The open tests come first and the tested ones last, so truncation hides those.
	rank := func(name string) int {
		if _, isOpen := open[name]; isOpen {
			return 0
		}
		if built[name] {
			return 1
		}
		return 2
	}
	slices.SortStableFunc(names, func(a, b string) int { return rank(a) - rank(b) })
	list(&text, names, func(name string) string {
		switch never, isOpen := open[name]; {
		case never:
			return item(name) + unrunMark
		case isOpen:
			return item(name) + mark
		case built[name]:
			return item(name) + builtMark
		}
		return item(name)
	})
	if len(plan.Unknown) != 0 {
		fmt.Fprintf(&text, "partly unknown: %s\n", codes(plan.Unknown))
	}
	if len(flagged) != 0 {
		fmt.Fprintf(&text, "%s:\n", heading)
		list(&text, flagged, item)
		text.WriteString(rerunText(uncounted))
	} else if len(plan.Tests) != 0 && !slices.Contains(slices.Collect(maps.Values(found.built)), true) {
		text.WriteString("every selected test has a passing receipt for this tree")
		if len(plan.Unknown) != 0 {
			text.WriteString(", but the selection is partly unknown")
		}
		text.WriteString("\n")
	}
	text.WriteString(causes(found.damaged, found.foreign))
	if anyPassed(found.pending) {
		text.WriteString(ignoredText + "\n")
	}
	fmt.Fprintf(&text, "run: corvint test --base %s", plan.Base)
	return text.String()
}

// pendingText restates only the tests without a receipt, and that a plan is partly unknown
// (AGT-V1-018). uncounted is that of reportText.
func pendingText(plan Plan, found standing, uncounted string) string {
	var names []string
	for _, test := range plan.Tests {
		if found.pending[test.Unit] && !slices.Contains(names, test.Name) {
			names = append(names, test.Name)
		}
	}
	if len(names) == 0 && len(plan.Unknown) == 0 {
		return ""
	}
	var text strings.Builder
	heading := "no receipt for this tree"
	if uncounted != "" {
		heading = uncountedText(uncounted)
	}
	if len(names) == 0 {
		text.WriteString("corvint: no selected test pending, but the selection is partly unknown\n")
	} else {
		fmt.Fprintf(&text, "corvint: %s pending, %s\n", plural(len(names), "selected test"), heading)
	}
	open := openNames(plan, found)
	list(&text, names, func(name string) string {
		if open[name] {
			return item(name) + unrunMark
		}
		return item(name)
	})
	if len(plan.Unknown) != 0 {
		fmt.Fprintf(&text, "partly unknown: %s\n", codes(plan.Unknown))
	}
	text.WriteString(causes(found.damaged, found.foreign))
	if anyPassed(found.pending) {
		text.WriteString(ignoredText + "\n")
	}
	if len(names) != 0 {
		text.WriteString(rerunText(uncounted))
		fmt.Fprintf(&text, "run: corvint test --base %s", plan.Base)
	}
	return strings.TrimSuffix(text.String(), "\n")
}

// screened is the last check on a whole reply (AGT-V1-016). Items are screened one by
// one, so a match here is a shape that only the joined text has.
func screened(text string) string {
	if secretscreen.MatchString(text) {
		return unknownText(ReasonOutputWithheld, "", "")
	}
	return text
}

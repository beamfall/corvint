// SPDX-License-Identifier: Apache-2.0

package agenthook

import (
	"fmt"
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

// ignoredText stands in every report that counts a receipt while the tree has ignored files.
// A receipt records what Git reports, so such a file can change after the run unseen
// (AGT-V1-014).
const ignoredText = "Git-ignored files were not checked for changes since the run"

// reportText is the end-of-turn report of a trusted plan: every selected test,
// those without a receipt marked, the changed paths they leave open, and one
// command (AGT-V1-013, AGT-V1-014). uncounted is the reason when no receipt can count, and
// ignored says that the tree has ignored files.
func reportText(plan Plan, changed int, pending map[string]bool, flagged []string, uncounted string, ignored bool) string {
	mark, heading := " (no receipt)", "no receipt for this tree"
	if uncounted != "" {
		mark, heading = " (no receipt counts)", uncountedText(uncounted)
	}
	var text strings.Builder
	fmt.Fprintf(&text, "corvint: %s selected for %s since %.12s\n", plural(len(plan.Tests), "test"), plural(changed, "changed path"), plan.Base)
	names := make([]string, 0, len(plan.Tests))
	open := map[string]bool{}
	for _, test := range plan.Tests {
		if !slices.Contains(names, test.Name) {
			names = append(names, test.Name)
		}
		if pending[test.Unit] {
			open[test.Name] = true
		}
	}
	// The open tests come first, so truncation hides the finished ones.
	slices.SortStableFunc(names, func(a, b string) int {
		switch {
		case open[a] == open[b]:
			return 0
		case open[a]:
			return -1
		}
		return 1
	})
	list(&text, names, func(name string) string {
		if open[name] {
			return item(name) + mark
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
	} else if len(plan.Tests) != 0 {
		text.WriteString("every selected test has a passing receipt for this tree\n")
	}
	if ignored && anyPassed(pending) {
		text.WriteString(ignoredText + "\n")
	}
	fmt.Fprintf(&text, "run: corvint test --base %s", plan.Base)
	return text.String()
}

// pendingText restates only the tests without a receipt (AGT-V1-018). uncounted is the reason
// when no receipt can count, and ignored says that the tree has ignored files.
func pendingText(plan Plan, pending map[string]bool, uncounted string, ignored bool) string {
	var names []string
	for _, test := range plan.Tests {
		if pending[test.Unit] && !slices.Contains(names, test.Name) {
			names = append(names, test.Name)
		}
	}
	if len(names) == 0 {
		return ""
	}
	var text strings.Builder
	heading := "no receipt for this tree"
	if uncounted != "" {
		heading = uncountedText(uncounted)
	}
	fmt.Fprintf(&text, "corvint: %s pending, %s\n", plural(len(names), "selected test"), heading)
	list(&text, names, item)
	text.WriteString(rerunText(uncounted))
	if ignored && anyPassed(pending) {
		text.WriteString(ignoredText + "\n")
	}
	fmt.Fprintf(&text, "run: corvint test --base %s", plan.Base)
	return text.String()
}

// screened is the last check on a whole reply (AGT-V1-016). Items are screened one by
// one, so a match here is a shape that only the joined text has.
func screened(text string) string {
	if secretscreen.MatchString(text) {
		return unknownText(ReasonOutputWithheld, "", "")
	}
	return text
}

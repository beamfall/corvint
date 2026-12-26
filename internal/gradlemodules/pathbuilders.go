// SPDX-License-Identifier: Apache-2.0

package gradlemodules

import (
	"regexp"
	"slices"
	"strings"
)

var (
	// siblingPath makes a path beside its receiver, never below it.
	siblingPath = regexp.MustCompile(`\bresolveSibling\b`)
	// childPath makes a path below its receiver.
	childPath = regexp.MustCompile("\\??\\.\\s*`?(resolve|file|files|fileTree|dir)`?\\s*\\(")
	// childInfix is resolve written between its operands.
	childInfix = regexp.MustCompile("[\\w)\\]}\"'`!][ \\t]+`?resolve`?[ \\t]+[\\w(\"'$]")
	// projectReceiver names a receiver whose paths are the project's own: the
	// project, its layout or a task's inputs and outputs.
	projectReceiver = regexp.MustCompile(`^(?:(?:\w+\s*\??\.\s*)*(?:inputs|outputs|layout|buildDirectory|buildDir)(?:\s*\.\s*(?:asFile|get\(\s*\)))*|project|rootProject)$`)
	// scopeChild is resolve on the receiver of the block around it.
	scopeChild = regexp.MustCompile("(?:^|[^\\w.`\\s]|\\bthis\\s*\\.|[^\\w.`\\s]\\s+|\\n\\s*)\\s*(`?resolve`?\\s*)\\(")
	// joinedTemplate is a template in a string, and joinedFormat an argument in
	// a format string. Text before either makes no difference.
	joinedTemplate = regexp.MustCompile(`(\$(?:\{|([A-Za-z_]\w*)))`)
	joinedFormat   = regexp.MustCompile(`(%(?:\d+(?:\$|\$\{'\$'\}))?[-#+ 0,(]*\d*(?:\.\d+)?[sS])`)
	// inURL is text up to a place in the host or the path of an http or https
	// URL. Any other scheme can name a file, and after a character that ends
	// the path, such as "?", "|" or ":", the text can be another argument. A
	// port has digits.
	inURL = regexp.MustCompile(`(?:^|[\s=("'])https?://[^\s"',;|<>\[\]()&?=@:#]*(?::\d+(?:/[^\s"',;|<>\[\]()&?=@:#]*)?)?$`)
	// joinedPath is the rest of a word that goes on as a path: a separator, or
	// a name and one. A scheme's "://" makes a URL.
	joinedPath = regexp.MustCompile(`^(?:(?:[^\s"':;,/\\]|:[^/])+/[^\s"'/]|/|\\\\)`)
	// joinCall puts text between path segments.
	joinCall = regexp.MustCompile(`\.\s*(?:joinToString|joinTo|join)\s*\(`)
	// literalList is a list written out where it is joined.
	literalList = regexp.MustCompile(`^(?:listOf|arrayOf|setOf|sequenceOf)?\s*[(\[][\s"',]*[)\]]$`)
	// plusCall is + written as a call.
	plusCall = regexp.MustCompile(`\.\s*plus\s*\(\s*$`)
	// nameMember ends an expression for a name or a version, which is no
	// directory.
	nameMember = regexp.MustCompile(`(^|\.\s*)(name|version|group|extension|nameWithoutExtension)$`)
)

// builtPaths returns the calls that build a path from one this reader does not
// place, and every resolveSibling. The literal such a call takes names a path
// that is not under the module, and what uses it, systemProperty("d", b) or a
// test of its own, need not be a read this reader sees. So the call itself is
// refused, whatever becomes of its result (GMS-V0-004, GMS-V0-020). No entry
// for the receiver vouches for the path; one for the whole call does.
func builtPaths(build string, vouched []string, valid func(string) bool, literals *literalScan, uses *coverage) []read {
	var found []read
	refuse := func(at, start, end int) {
		if uses.covers(at, vouched) {
			return
		}
		text, whole := lineFrom(build, at), []string(nil)
		if start >= 0 && end >= 0 {
			text = uses.text(start, end)
			whole = []string{text}
		}
		entry := advise("it", whole, valid, func(entry string) bool { return uses.covers(at, []string{entry}) })
		found = append(found, read{at: at, text: text, entry: entry})
		vouched = withEntry(vouched, entry)
	}
	// callEnd is where the call whose name ends at i ends, -1 without a list.
	callEnd := func(i int) int {
		i += leading(build[i:], "` \t")
		if !strings.HasPrefix(build[i:], "(") {
			return -1
		}
		size := closerOf(build[i+1:])
		if size < 0 {
			return -1
		}
		return i + 1 + size + 1
	}
	inText := func(i int) bool {
		_, ok := spanAt(literals.quoted().words, i)
		return ok
	}
	// named reports whether expression is a name or a version, and not a value
	// that the build itself calls so.
	named := func(expression string) bool {
		m := nameMember.FindStringSubmatch(expression)
		return m != nil && (m[1] != "" || !literals.boundAnywhere(m[2]))
	}
	separators := separatorNames(literals)
	// goesOn reports whether rest, what follows a value in a string, goes on
	// as a path below it.
	goesOn := func(rest string) bool {
		if joinedPath.MatchString(rest) {
			return true
		}
		m := templateName.FindStringSubmatch(strings.TrimLeft(rest, nameCharacters))
		return m != nil && (m[1] == "" || separators[m[1]])
	}
	// endsURL reports whether the value at i, in the string that starts at
	// start, is a later part of a web address. Any other text before the value, "-I",
	// "@", "lib" or a directory, leaves the value to say what the path is: an
	// absolute one or one with .. in it leaves the text behind.
	endsURL := func(start, i int) bool {
		return inURL.MatchString(build[start:i])
	}

	for _, m := range siblingPath.FindAllStringIndex(build, -1) {
		if inText(m[0]) {
			continue
		}
		refuse(m[0], calledOn(build, m[0], literals), callEnd(m[1]))
	}
	for _, m := range childInfix.FindAllStringIndex(build, -1) {
		if !inText(m[0] + 1) {
			refuse(m[0]+1, -1, -1)
		}
	}
	placed := resolver{build, nil, literals, map[string]bool{}, map[string]bool{}, uses}
	for _, m := range childPath.FindAllStringSubmatchIndex(build, -1) {
		if inText(m[0]) {
			continue
		}
		start := calledOn(build, m[0], literals)
		if start < 0 {
			refuse(m[0], -1, -1)
			continue
		}
		receiver := strings.TrimSpace(build[start:m[0]])
		if projectReceiver.MatchString(receiver) || wholeModuleDir().MatchString(receiver) || placed.value(receiver, start) {
			continue
		}
		refuse(m[2], start, callEnd(m[3]))
	}
	for _, m := range scopeChild.FindAllStringSubmatchIndex(build, -1) {
		if !inText(m[2]) && len(literals.helperDeclarations("resolve")) == 0 {
			refuse(m[2], m[2], callEnd(m[3]))
		}
	}
	// "$p/core/a.txt" is under the directory that p names, not the module.
	for _, m := range joinedTemplate.FindAllStringSubmatchIndex(build, -1) {
		span, ok := spanAt(literals.quoted().outer, m[2])
		if !ok || !inText(m[2]) || build[span[0]] == '\'' || endsURL(span[0], m[2]) ||
			escapedAt(build, m[2]) && !strings.HasPrefix(build[span[0]:], `"""`) {
			continue
		}
		from, end := m[2]+1, m[3]
		expression := build[from:end]
		if m[4] < 0 {
			from, end = m[3], templateEnd(build, m[3])+1
			expression = build[from:min(end-1, len(build))]
		}
		if end > span[1] || !goesOn(build[end:span[1]]) || named(strings.TrimSpace(expression)) ||
			slices.Contains(vouched, build[span[0]:span[1]]) || placed.value(expression, from) || messageText(build, span[0], span[1], literals) {
			continue
		}
		refuse(m[2], span[0], span[1])
	}
	for _, m := range joinedFormat.FindAllStringSubmatchIndex(build, -1) {
		if span, ok := spanAt(literals.quoted().outer, m[2]); ok && inText(m[2]) && goesOn(build[m[3]:span[1]]) && !endsURL(span[0], m[2]) {
			if start, end := formatted(build, span[0], span[1], literals); !messageText(build, start, end, literals) {
				refuse(m[2], span[0], span[1])
			}
		}
	}
	// p + "/core" is the same path without a template, and so is
	// p + File.separator + "core".
	added := func(at, end int) {
		before := strings.TrimRight(build[:at], " \t\r\n")
		operand := len(before) - 1
		if call := plusCall.FindStringIndex(build[:at]); call != nil {
			operand = call[0]
		} else if !strings.HasSuffix(before, "+") {
			return
		}
		left := strings.TrimRight(build[:max(operand, 0)], " \t\r\n")
		if text, ok := spanAt(literals.quoted().outer, len(left)-1); ok && endsWord(build[text[0]:text[1]]) {
			return
		}
		start := calledOn(left+".", len(left), literals)
		if start >= 0 && start < len(left) {
			if expression := strings.TrimSpace(left[start:]); named(expression) || placed.value(expression, start) {
				return
			}
		}
		if !messageText(build, at, end, literals) {
			refuse(at, start, end)
		}
	}
	for _, span := range literals.quoted().outer {
		quote := build[span[0]]
		first := span[0] + leading(build[span[0]:], string(quote))
		if first < span[1] && goesOn(build[first:span[1]]) {
			added(span[0], span[1])
		}
	}
	for _, m := range separatorWord.FindAllStringSubmatchIndex(build, -1) {
		if !inText(m[2]) && (m[4] < 0 || separators[build[m[4]:m[5]]]) {
			added(m[2], m[3])
		}
	}
	for _, m := range joinCall.FindAllStringIndex(build, -1) {
		if inText(m[0]) {
			continue
		}
		start, end := calledOn(build, m[0], literals), callEnd(m[1]-1)
		if start < 0 || end < 0 {
			refuse(m[0], start, end)
			continue
		}
		// What joins the segments, and what a block makes of each one.
		if between := build[m[1]:end-1] + blockAfter(build, end); !holdsSeparator(between, separators, literals) {
			continue
		}
		receiver := strings.TrimSpace(build[start:m[0]])
		if literalList.MatchString(codeOnly(receiver)) && !strings.ContainsAny(quotedPart(build, start, m[0], literals), "/\\$") {
			continue
		}
		if !messageText(build, start, end, literals) {
			refuse(m[0], start, end)
		}
	}
	for _, t := range textCalls(build, literals, separators, callEnd) {
		if !inText(t[0]) && !messageText(build, t[1], t[2], literals) {
			refuse(t[0], t[1], t[2])
		}
	}
	slices.SortStableFunc(found, func(a, b read) int { return a.at - b.at })
	return found
}

// nameCharacters can stand in a name before a separator held in a template.
const nameCharacters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-."

// endsWord reports whether a string literal ends in a space or a line end, so
// that text joined to it starts a word of its own.
func endsWord(literal string) bool {
	text := strings.TrimRight(literal, `"`)
	return strings.TrimRight(text, " \t\r\n") != text || strings.HasSuffix(text, `\n`) || strings.HasSuffix(text, `\t`)
}

// quotedPart is the text of the string literals between start and end.
func quotedPart(build string, start, end int, literals *literalScan) string {
	var text strings.Builder
	for _, span := range literals.quoted().words {
		if span[0] >= start && span[1] <= end {
			text.WriteString(build[span[0]:span[1]])
		}
	}
	return text.String()
}

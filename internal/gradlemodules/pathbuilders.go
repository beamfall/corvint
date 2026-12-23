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
	// joinedTemplate starts a word of a string with a template.
	joinedTemplate = regexp.MustCompile(`[\s="'(\[:,;](\$(?:\{|([A-Za-z_]\w*)))`)
	// joinedFormat starts a word of a format string with an argument.
	joinedFormat = regexp.MustCompile(`[\s="'(\[:,;](%(?:\d+\$)?s)`)
	// joinedPath is the rest of a word that goes on as a path: two names with
	// a separator between them, or a file name or a template after one. One bare name after
	// a separator is as often part of a message. A scheme's "://" makes a URL.
	joinedPath = regexp.MustCompile(`^(?:(?:[^\s"':;,/]|:[^/])+/[^\s"'/]|/+[^\s"'/]+/[^\s"'/]|/+(?:[^\s"'/]*\.\w|\$))`)
	// joinCall puts a separator between path segments.
	joinCall = regexp.MustCompile(`\.\s*joinToString\s*\(\s*(?:separator\s*=\s*)?(?:"/"|'/'|(?:java\.io\.)?File\.separator)`)
	// plusCall is + written as a call.
	plusCall = regexp.MustCompile(`\.\s*plus\s*\(\s*$`)
	// nameMember ends an expression for a name or a version, which is no
	// directory.
	nameMember = regexp.MustCompile(`(?:^|\.\s*)(?:name|version|group|extension|nameWithoutExtension)$`)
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
		if projectReceiver.MatchString(receiver) || wholeModuleDir.MatchString(receiver) || placed.value(receiver, start) {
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
		if !ok || !inText(m[2]) || build[span[0]] == '\'' {
			continue
		}
		from, end := m[2]+1, m[3]
		expression := build[from:end]
		if m[4] < 0 {
			from, end = m[3], templateEnd(build, m[3])+1
			expression = build[from:min(end-1, len(build))]
		}
		if end > span[1] || !joinedPath.MatchString(build[end:span[1]]) || nameMember.MatchString(strings.TrimSpace(expression)) ||
			slices.Contains(vouched, build[span[0]:span[1]]) || placed.value(expression, from) {
			continue
		}
		refuse(m[2], span[0], span[1])
	}
	for _, m := range joinedFormat.FindAllStringSubmatchIndex(build, -1) {
		if span, ok := spanAt(literals.quoted().outer, m[2]); ok && inText(m[2]) && joinedPath.MatchString(build[m[3]:span[1]]) {
			refuse(m[2], span[0], span[1])
		}
	}
	// p + "core/a.txt" is the same path without a template.
	for _, span := range literals.quoted().outer {
		first := span[0] + leading(build[span[0]:], `"`)
		if build[span[0]] != '"' || first >= span[1] || !joinedPath.MatchString(build[first:span[1]]) {
			continue
		}
		before := strings.TrimRight(build[:span[0]], " \t\r\n")
		operand := len(before) - 1
		if call := plusCall.FindStringIndex(build[:span[0]]); call != nil {
			operand = call[0]
		} else if !strings.HasSuffix(before, "+") {
			continue
		}
		left := strings.TrimRight(build[:max(operand, 0)], " \t\r\n")
		if text, ok := spanAt(literals.quoted().outer, len(left)-1); ok && endsWord(build[text[0]:text[1]]) {
			continue
		}
		start := calledOn(left+".", len(left), literals)
		if start >= 0 && start < len(left) {
			if expression := strings.TrimSpace(left[start:]); nameMember.MatchString(expression) || placed.value(expression, start) {
				continue
			}
		}
		refuse(span[0], start, span[1])
	}
	for _, m := range joinCall.FindAllStringIndex(build, -1) {
		if inText(m[0]) {
			continue
		}
		start := calledOn(build, m[0], literals)
		if start < 0 || strings.Contains(quotedPart(build, start, m[0], literals), "/") {
			refuse(m[0], start, callEnd(m[0]+strings.IndexByte(build[m[0]:], '(')))
		}
	}
	slices.SortStableFunc(found, func(a, b read) int { return a.at - b.at })
	return found
}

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

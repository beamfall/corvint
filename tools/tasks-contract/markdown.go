// SPDX-License-Identifier: Apache-2.0
package main

import (
	"regexp"
	"slices"
	"strings"
)

var (
	fenceLine   = regexp.MustCompile("^\\s*(`{3,}|~{3,})(.*)$")
	quoteMark   = regexp.MustCompile(`^\s*>\s?`)
	listItem    = regexp.MustCompile(`^(\s*(?:[-*+]|\d{1,9}[.)]))(\s+|$)`)
	headingLine = regexp.MustCompile(`^\s*#{1,6}(?:\s|$)`)
	ruleLine    = regexp.MustCompile(`^\s*(?:(?:-\s*)+|(?:\*\s*){3,}|(?:_\s*){3,}|=+\s*)$`)

	// commandFirst is a line that begins with the name as a command does, behind a prompt or not.
	commandFirst = regexp.MustCompile(`^\s*(?:[$#%]\s+)?(?:\w+=\S*\s+)*\S*` + tasksBinary + `\s`)
	// rootPrompt is a "#" that may be the prompt of a root shell, alone or after a directory: a command
	// that starts with the name, assignments or sudo follows it at once.
	rootPrompt = regexp.MustCompile(`(?m)^([ \t]*(?:[/~]\S*[ \t]+)?)#([ \t]*(?:\w+=\S*[ \t]+)*(?:sudo[ \t]+)?\S*` + tasksBinary + `(?:[ \t]|$))`)
	// commentMark is a "#" that shell code would read as the start of a comment.
	commentMark = regexp.MustCompile(`(^|\s)#+`)

	codeTag   = regexp.MustCompile(`(?i)<(code|pre|kbd|samp|tt)(?:\s[^>]*)?>`)
	markupTag = regexp.MustCompile(`</?[A-Za-z][^<>]*>`)

	// productOnly is what follows the name when it names a version or an issue of the product, or asks
	// the program for its own version or help. Any word more makes it a call.
	productOnly  = regexp.MustCompile("^(?:#\\d+|@(?:latest|v?\\d[\\w.+-]*)|\\s+v?\\d+(?:\\.(?:\\d+|[xz]))+(?:[-+][\\w.+-]+)?|\\s+(?:--version|--help|-h))[\\s)\"'`]*$")
	versionBound = regexp.MustCompile("^\\s+[<>]=?\\s*v?\\d+(?:\\.\\d+)+[\\s)\"'`]*$")
)

// namesProduct reports whether what follows the name in Markdown code only names or asks for a version.
func namesProduct(after string) bool {
	return productOnly.MatchString(ownArguments(after)) || versionBound.MatchString(after)
}

// markdownCalls reads a YAML header, fenced blocks, indented blocks, code spans and the HTML code
// elements. Prose about corvint-tasks is no call, and neither is a span that holds only the name or a
// path to it. Where the text does not show whether the name stands in code, it is read as code, so it
// can only fail.
func markdownCalls(text string) []call {
	lines := markdownLines(strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n"))
	code, prose := make([]string, len(lines)), make([]string, len(lines))
	for i, l := range lines {
		code[i] = l.code
	}
	calls := lineCalls(strings.Join(code, "\n"), 1)
	for start := 0; start < len(lines); {
		end := start + 1
		for end < len(lines) && !lines[end].fresh {
			end++
		}
		var block []string
		for _, l := range lines[start:end] {
			block = append(block, l.prose)
		}
		found, rest := spanCalls(strings.Join(block, "\n"), start+1)
		calls = append(calls, found...)
		copy(prose[start:end], strings.Split(rest, "\n"))
		start = end
	}
	return append(calls, elementCalls(strings.Join(prose, "\n"))...)
}

// lineCalls reads text as lines of shell code, the first of them with the given number.
func lineCalls(text string, first int) []call {
	text = rootPrompt.ReplaceAllString(text, "$1$2")
	calls := callsIn(codeLines(text, hashComments, false), func(_, after string) bool { return namesProduct(after) })
	for i := range calls {
		calls[i].line += first - 1
	}
	return calls
}

// markdownLine holds the text of one line as code or as prose, without its quote and list marks. A
// fresh line begins a block, and no code span reaches from one block into the next.
type markdownLine struct {
	code, prose string
	fresh       bool
}

// markdownLines tells code lines from prose by the block rules of CommonMark.
func markdownLines(raw []string) []markdownLine {
	lines := make([]markdownLine, len(raw))
	var (
		quotes    int    // the depth of the quote
		items     []int  // the text columns of the open list items
		paragraph bool   // the line before is paragraph text, which an indented line continues
		fence     string // the mark that opened the fenced block
		broken    bool   // the quote or item around a fenced block ended before the block did
		comment   bool   // an HTML comment is open

		description bool // the line belongs to the description in the YAML header, which is prose
	)
	column := func() int {
		if len(items) == 0 {
			return 0
		}
		return items[len(items)-1]
	}
	leaveItems := func(line string) {
		for len(items) > 0 && indent(line) < column() {
			items = items[:len(items)-1]
		}
	}
	for i := range raw {
		line, l := expandTabs(raw[i]), &lines[i]
		l.fresh = !paragraph
		if comment {
			_, after, closed := strings.Cut(line, "-->")
			comment, l.prose = !closed, after
			continue
		}
		if fence != "" {
			rest, depth := unquote(line, quotes)
			if depth == quotes && (blankLine(rest) || indent(rest) >= column()) {
				mark := fenceLine.FindStringSubmatch(rest)
				if mark != nil && indent(rest) < column()+4 && strings.HasPrefix(mark[1], fence) && blankLine(mark[2]) {
					fence = ""
				} else {
					l.code = rest
				}
				continue
			}
			fence, broken = "", !blankLine(rest)
		}

		rest, depth := line, 0
		if quotes > 0 || indent(line) < column()+4 {
			rest, depth = unquote(line, -1)
		}
		if depth != quotes {
			quotes, items, paragraph, l.fresh = depth, nil, false, true
		}
		if blankLine(rest) {
			paragraph, broken, l.fresh = false, false, true
			continue
		}
		if !paragraph || interrupts(rest) {
			leaveItems(rest)
		}
		marked := false
		for !ruleLine.MatchString(rest) || strings.TrimSpace(rest) == "-" && !paragraph {
			item := listItem.FindStringSubmatch(rest)
			if item != nil {
				leaveItems(rest)
			}
			if item == nil || indent(rest) >= column()+4 {
				break
			}
			at := len(item[1]) + len(item[2])
			if len(item[2]) > 4 || at == len(rest) {
				at = len(item[1]) + 1
			}
			items, marked, paragraph, l.fresh = append(items, at), true, false, true
			rest = strings.Repeat(" ", at) + rest[min(at, len(rest)):]
			if inner, deeper := unquote(rest, -1); deeper > 0 && indent(rest) < at+4 {
				rest, quotes, items = inner, quotes+deeper, nil
			}
		}
		if blankLine(rest) {
			continue
		}

		text, inside := strings.TrimSpace(rest), indent(rest)-column()
		mark := fenceLine.FindStringSubmatch(rest)
		// An indented line that begins with the name is prose by the rules, but looks like a command.
		doubtful := !marked && indent(rest) >= 4 && (inside >= 4 || !paragraph) && commandFirst.MatchString(rest)
		switch {
		case !paragraph && inside >= 4:
			l.code = rest
		case mark != nil && inside < 4 && !(mark[1][0] == '`' && strings.Contains(mark[2], "`")):
			fence, broken, paragraph, l.code, l.fresh = mark[1], false, false, mark[2], true
		case broken && (!headingLine.MatchString(rest) || rootPrompt.MatchString(rest)):
			l.code = commentMark.ReplaceAllString(rest, "$1 ") // it may be prose, which has no comments
		case doubtful:
			l.code = rest
		case strings.HasPrefix(text, "<!--") && !strings.Contains(text, "-->") &&
			slices.ContainsFunc(raw[i+1:], func(s string) bool { return strings.Contains(s, "-->") }):
			comment, paragraph = true, false
		default:
			l.prose = rest
			alone := headingLine.MatchString(rest) || ruleLine.MatchString(rest) || strings.HasPrefix(text, "|")
			l.fresh = l.fresh || alone
			paragraph = !alone && !strings.HasPrefix(text, "<")
		}
	}
	for i := range headerEnd(raw) {
		if strings.TrimLeft(raw[i], " \t") == raw[i] && raw[i] != "" { // a key that is not indented
			description = strings.HasPrefix(raw[i], "description:")
		}
		if !description {
			lines[i].code, lines[i].prose = commentMark.ReplaceAllString(raw[i], "$1 "), ""
		}
	}
	return lines
}

// headerEnd returns the line that closes a YAML header, or 0 if there is none.
func headerEnd(raw []string) int {
	if strings.TrimRight(raw[0], " \t") != "---" {
		return 0
	}
	return 1 + slices.IndexFunc(raw[1:], func(s string) bool {
		s = strings.TrimRight(s, " \t")
		return s == "---" || s == "..."
	})
}

// interrupts reports whether a line begins a block that ends the paragraph before it, and with it each
// list item the line is not indented into: a fence, a heading, a rule or an HTML block.
func interrupts(line string) bool {
	text := strings.TrimSpace(line)
	return fenceLine.MatchString(line) || headingLine.MatchString(line) || strings.HasPrefix(text, "<") ||
		ruleLine.MatchString(line) && text[0] != '='
}

// unquote removes the quote marks, but no more than limit if that is not negative.
func unquote(line string, limit int) (rest string, depth int) {
	for depth != limit {
		mark := quoteMark.FindString(line)
		if mark == "" {
			break
		}
		line, depth = line[len(mark):], depth+1
	}
	return line, depth
}

func blankLine(line string) bool { return strings.TrimSpace(line) == "" }

func indent(line string) int { return len(line) - len(strings.TrimLeft(line, " ")) }

// expandTabs puts spaces for tabs, with a stop at every fourth column.
func expandTabs(line string) string {
	var out strings.Builder
	column := 0
	for _, r := range line {
		if r != '\t' {
			out.WriteRune(r)
			column++
			continue
		}
		n := 4 - column%4
		out.WriteString(strings.Repeat(" ", n))
		column += n
	}
	return out.String()
}

// spanCalls reads the code spans of one block that begins on line first. rest is the block with each
// span blanked. In a block with a backtick that nothing closes, a name outside the spans may stand in
// code, so it is a use without a readable command.
func spanCalls(block string, first int) (calls []call, rest string) {
	plain := []byte(block)
	open := false
	for at := 0; at < len(block); {
		if block[at] == '\\' {
			at += 2
			continue
		}
		n := backticks(block[at:])
		if n == 0 {
			at++
			continue
		}
		end := at + n
		for end < len(block) && backticks(block[end:]) != n {
			end += max(1, backticks(block[end:]))
		}
		if end == len(block) {
			open = true
			at += n
			continue
		}
		calls = append(calls, codeText(block[at+n:end], lineAt(block, at, first))...)
		for i := at; i < end+n; i++ {
			if plain[i] != '\n' {
				plain[i] = ' '
			}
		}
		at = end + n
	}
	rest = string(plain)
	if open {
		eachName(rest, func(before, after string) {
			if !repository(before, after) {
				calls = append(calls, call{lineAt(block, len(before), first), unread})
			}
		})
	}
	return calls, rest
}

// backticks counts the backticks that text begins with.
func backticks(text string) int { return len(text) - len(strings.TrimLeft(text, "`")) }

func lineAt(text string, at, first int) int { return first + strings.Count(text[:at], "\n") }

// elementCalls reads the HTML code elements in prose. An element that is not closed runs to the end.
func elementCalls(prose string) []call {
	var calls []call
	for at := 0; ; {
		m := codeTag.FindStringSubmatchIndex(prose[at:])
		if m == nil {
			return calls
		}
		name, start := prose[at+m[2]:at+m[3]], at+m[1]
		end := len(prose)
		if closing := regexp.MustCompile(`(?i)</` + name + `\s*>`).FindStringIndex(prose[start:]); closing != nil {
			end = start + closing[0]
		}
		text, line := markupTag.ReplaceAllString(prose[start:end], ""), lineAt(prose, start, 1)
		if strings.EqualFold(name, "pre") {
			calls = append(calls, lineCalls(text, line)...)
		} else {
			calls = append(calls, codeText(text, line)...)
		}
		at = end
	}
}

// codeText reads one code span or element, which may wrap over lines.
func codeText(text string, line int) []call {
	var calls []call
	eachName(strings.Join(strings.Fields(text), " "), func(before, after string) {
		if (after != "" || strings.ContainsAny(before, " =$")) && !repository(before, after) &&
			!argumentOnly(openSigns("", before), before, after) && !namesProduct(after) {
			calls = append(calls, call{line, commandName(after)})
		}
	})
	return calls
}

// SPDX-License-Identifier: Apache-2.0

package gradlemodules

import (
	"regexp"
	"slices"
	"strings"
)

// Text given straight to a message is printed and names no file, so a path
// joined together there is no read. These are the uses that count as one; text
// that reaches a message through a name does not (GMS-V0-024).
var (
	// messageCall is a call whose arguments are words for a reader.
	messageCall = regexp.MustCompile(`(?:^|[^\w.\s]|[^.\s]\s+)(?:(?:System\s*\.\s*(?:out|err)\s*\.\s*)?(println|print)|(error|because|description|group)|logger\s*\.\s*(?:lifecycle|info|warn|quiet|debug|error|trace)|(?:description|group)\s*\.\s*set|(?:[a-z]\w*\s*\.\s*)*([A-Z]\w*(?:Exception|Error)))$`)
	// messageBlock is a call whose block gives a message.
	messageBlock = regexp.MustCompile(`(?:^|[^\w.\s]|[^.\s]\s+)(?:(require|check|requireNotNull|checkNotNull)\s*\(\s*\)|logger\s*\.\s*(?:lifecycle|info|warn|quiet|debug|error|trace))$`)
	// messageSetting assigns a task's or an option's words. Groovy writes one,
	// and a call, without = or parentheses.
	messageSetting  = regexp.MustCompile(`(?:^|[\n;{])\s*(?:this\s*\.\s*)?(?:(description|group)\s*=\s*|(description|group|println|print)[ \t]+|logger\s*\.\s*(?:lifecycle|info|warn|quiet|debug|error)[ \t]+)(?:[^\n;{}()=]*\+\s*)?$`)
	messageArgument = regexp.MustCompile(`(?:^|,)\s*[A-Za-z_]\w*\s*=$`)
	formatAfter     = regexp.MustCompile(`^\s*\.\s*(?:format|formatted)\s*\(`)
	formatBefore    = regexp.MustCompile(`\bString\s*\.\s*format\s*$`)
)

// messageText reports whether the expression from start to end is directly
// the text of a message, alone or joined to other text by +.
func messageText(build string, start, end int, literals *literalScan) bool {
	if start < 0 {
		return false
	}
	if l := literalAt(literals, start); l >= 0 && literals.spans[l][0] != start {
		return false // a string inside a template
	}
	opener := enclosingOpener(literals, start)
	before := strings.TrimRight(build[opener+1:start], " \t\r\n")
	line := strings.TrimLeft(build[end:], " \t\r")
	after := strings.TrimLeft(line, "\n \t\r")
	declared := func(names ...string) bool {
		return slices.ContainsFunc(names, func(name string) bool {
			return name != "" && (len(literals.helperDeclarations(name)) > 0 || compiled(`\b(?:class|typealias|as)\s+`+regexp.QuoteMeta(name)+`\b`).MatchString(literals.code()))
		})
	}
	if opener >= 0 && build[opener] == '(' {
		if after == "" || strings.IndexByte(",)+", after[0]) < 0 ||
			before != "" && strings.IndexByte(",+", before[len(before)-1]) < 0 && !messageArgument.MatchString(before) {
			return false
		}
		head := strings.TrimRight(build[:opener], " \t")
		if m := messageCall.FindStringSubmatch(head[max(0, len(head)-256):]); m != nil {
			return !declared(m[1:]...) && !(m[1] != "" && !strings.Contains(m[0], "System") && ownPrinter(literals, opener))
		}
		if head == "" || strings.IndexByte("(,+", head[len(head)-1]) >= 0 {
			size := closerOf(build[opener+1:])
			return size >= 0 && messageText(build, opener, opener+1+size+1, literals)
		}
		return false
	}
	if after != "" && after[0] != '+' && after[0] != '}' && after[0] != ';' && line[0] != '\n' {
		return false
	}
	if opener >= 0 && build[opener] == '{' && after != "" && strings.IndexByte("+}", after[0]) >= 0 &&
		(before == "" || strings.HasSuffix(before, "+") && !strings.ContainsAny(before, "\n;=")) {
		head := emptied(strings.TrimRight(literals.code()[:opener], " \t"))
		if m := messageBlock.FindStringSubmatch(regexp.MustCompile(`\(\s+\)$`).ReplaceAllString(head, "()")); m != nil {
			return !declared(m[1])
		}
	}
	m := messageSetting.FindStringSubmatch(literals.code()[opener+1 : start])
	if m == nil && opener >= 0 {
		m = messageSetting.FindStringSubmatch(literals.code()[opener:start])
	}
	if m == nil || declared(m[2]) || strings.HasPrefix(m[2], "print") && ownPrinter(literals, start) {
		return false
	}
	// description = "$p/core" is a message until the build reads it back.
	name := m[1]
	if name == "" {
		name = m[2]
	}
	if name != "description" && name != "group" {
		return true
	}
	uses := compiled(`\b`+name+`\b`).FindAllStringIndex(literals.code(), -1)
	set := compiled(`\b`+name+`\s*(?:=(?:[^=]|$)|\(|\.\s*set\s*\(|[ \t]+["'])`).FindAllStringIndex(literals.code(), -1)
	bound := compiled(`\b(?:val|var|def|fun)\s+` + name + `\b`).MatchString(literals.code())
	asked := compiled(`["']` + name + `["']|\bget` + strings.ToUpper(name[:1]) + name[1:] + `\b`).MatchString(build)
	return !bound && !asked && len(uses) == len(set)
}

// ownPrinter reports whether at lies in a block whose receiver can have a
// println of its own, which writes to a file: file.printWriter().run { ... }.
func ownPrinter(literals *literalScan, at int) bool {
	for at = enclosingOpener(literals, at); at >= 0; at = enclosingOpener(literals, at) {
		if literals.text[at] == '{' && receiverBlock.MatchString(emptied(strings.TrimRight(literals.code()[:at], " \t"))) {
			return true
		}
	}
	return false
}

// receiverBlock ends before a block that takes any value as its receiver.
var receiverBlock = regexp.MustCompile(`\b(?:run|apply|with\s*\(\s*\))$`)

// formatted widens a format string from start to end to the call that fills
// it in.
func formatted(build string, start, end int, literals *literalScan) (int, int) {
	if m := formatAfter.FindStringIndex(build[end:]); m != nil {
		if size := closerOf(build[end+m[1]:]); size >= 0 {
			return start, end + m[1] + size + 1
		}
		return start, end
	}
	opener := enclosingOpener(literals, start)
	if opener < 0 || build[opener] != '(' {
		return start, end
	}
	if m := formatBefore.FindStringIndex(build[:opener]); m != nil {
		if size := closerOf(build[opener+1:]); size >= 0 {
			return m[0], opener + 1 + size + 1
		}
	}
	return start, end
}

// boundText is expression and, one after the other, what each name in it is
// declared as: the text its value is made from, as far as names tell.
func boundText(expression string, literals *literalScan) string {
	build, code := literals.text, literals.code()
	var text strings.Builder
	seen := map[string]bool{}
	for queue := []string{expression}; len(queue) > 0; queue = queue[1:] {
		text.WriteString(queue[0])
		text.WriteByte('\n')
		for _, name := range wordPattern().FindAllString(queue[0], -1) {
			if seen[name] || kotlinWords[name] {
				continue
			}
			seen[name] = true
			// ui = rootDir gives a var its value later, and a call gives what
			// its function returns.
			for _, m := range compiled(`(?:^|[\n;{}]|->)\s*`+regexp.QuoteMeta(name)+`\s*=`).FindAllStringIndex(code, -1) {
				if m[1] < len(code) && code[m[1]] != '=' {
					queue = append(queue, build[m[1]:expressionEnd(build, m[1])])
				}
			}
			for _, m := range compiled(`\bfun\s+(?:<[^>\n]*>\s*)?(?:[\w<>?]+\.)*`+regexp.QuoteMeta(name)+`\s*\(`).FindAllStringIndex(code, -1) {
				queue = append(queue, build[m[0]:expressionEnd(build, m[0])])
			}
			declared := compiled(`\b(?:val|var|def|String)\s+` + regexp.QuoteMeta(name) + `\s*(?::\s*[\w.<>?, ]+?)?\s*(?:=|\bby\b)`)
			for _, m := range declared.FindAllStringIndex(code, -1) {
				queue = append(queue, build[m[1]:expressionEnd(build, m[1])])
			}
		}
	}
	return text.String()
}

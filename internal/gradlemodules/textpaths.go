// SPDX-License-Identifier: Apache-2.0

package gradlemodules

import (
	"regexp"
	"slices"
	"strings"
)

// A parser takes a File, a stream or a string that names a URI, and a
// repository's url takes a string that names a directory. The string forms
// read a path no path call shows, so each argument has to show its kind.
var (
	// parserUse is a use of a parser's parse, called with parentheses or, in
	// Groovy, without.
	parserUse    = regexp.MustCompile(`\bparse\b`)
	leadingTypes = regexp.MustCompile(`^\s*<[\w\s.,<>?*]*>`)
	// textUse is a whole use a vouch may name, parse(report).
	textUse = regexp.MustCompile(`^(?:parse|url|maven)\b.*\)$`)
	// urlUse is a repository's url: url(p), url = p and Groovy's url p.
	urlUse = regexp.MustCompile(`\burl\s*(?:\(|=)|\burl[ \t]+["'A-Za-z_]`)
	// mavenUse is the shorthand that takes the url itself: maven(p).
	mavenUse = regexp.MustCompile(`\bmaven\s*\(`)
	// declares ends the text before a name the build declares.
	declares = regexp.MustCompile(`\b(?:val|var|def|fun|String)\s+$`)
	// infixUse is url as a value on the left of a word: url to p.
	infixUse = regexp.MustCompile(`^(?:to|in|is|as)\b`)
	// fileCall opens a call that makes a file or a stream, whose own
	// argument unresolvedRead checks.
	fileCall = regexp.MustCompile(`^(?:(?:project|rootProject)\.)?(?:layout\.(?:projectDirectory|buildDirectory)\.)?(?:java\.io\.)?(?:file|File|FileInputStream|ByteArrayInputStream)\s*\(`)
	// fileMember is a member that keeps a file a file, or opens it.
	fileMember = regexp.MustCompile(`^\s*\.\s*(?:asFile\b|(?:get|inputStream|buffered|absoluteFile)\s*\(\s*\)|absoluteFile\b)`)
	// uriCall opens a call whose argument unresolvedRead checks as a path.
	uriCall  = regexp.MustCompile(`^(?:(?:project|rootProject)\.)?(?:uri|(?:java\.net\.)?URI(?:\.create)?)\s*\(`)
	webURL   = regexp.MustCompile(`^(?:"https?://[^"\n]*"|'https?://[^'\n]*')$`)
	ifOpener = regexp.MustCompile(`^if\s*\(`)
	urlLabel = regexp.MustCompile(`^url\s*=\s*`)
)

// textPath returns the first parser or repository url in build whose
// argument may be text that names a path, or "". Text inside a string is a
// message and not a use; the code of its templates is. A vouch names the
// whole use, parse(report), so it covers no other read of the same value.
func textPath(build string, vouched []string) string {
	code := blankStrings(build)
	for _, m := range parserUse.FindAllStringIndex(code, -1) {
		if declares.MatchString(code[:m[0]]) {
			continue
		}
		rest := code[m[1]:]
		rest = strings.TrimLeft(rest[len(leadingTypes.FindString(rest)):], " \t\r\n")
		open := len(code) - len(rest)
		if !strings.HasPrefix(rest, "(") {
			return lineFrom(build, m[0])
		}
		end := closerOf(build[open+1:])
		if end < 0 {
			return lineFrom(build, m[0])
		}
		use := build[m[0] : open+1+end+1]
		if !slices.Contains(vouched, use) && !fileArgument(build, code, strings.TrimSpace(build[open+1:open+1+end])) {
			return use
		}
	}
	for _, m := range urlUse.FindAllStringIndex(code, -1) {
		if declares.MatchString(code[:m[0]]) {
			continue
		}
		var start, end int
		switch code[m[1]-1] {
		case '(':
			start, end = m[1], closerOf(build[m[1]:])
			if end < 0 {
				return lineFrom(build, m[0])
			}
			end += start
		case '=':
			if strings.HasPrefix(code[m[1]:], "=") {
				continue
			}
			start = m[1] + len(code[m[1]:]) - len(strings.TrimLeft(code[m[1]:], " \t\r\n"))
			end = expressionEnd(build, start)
		default:
			if infixUse.MatchString(code[m[1]-1:]) {
				continue
			}
			start, end = m[1]-1, expressionEnd(build, m[1]-1)
		}
		use := strings.TrimSpace(build[m[0]:end])
		if code[m[1]-1] == '(' {
			use = build[m[0] : end+1]
		}
		if !slices.Contains(vouched, use) && !urlArgument(build[start:end]) {
			return use
		}
	}
	for _, m := range mavenUse.FindAllStringIndex(code, -1) {
		end := closerOf(build[m[1]:])
		if end < 0 {
			return lineFrom(build, m[0])
		}
		if strings.TrimSpace(build[m[1]:m[1]+end]) == "" {
			// maven() { url = p } takes its url in the block, checked above.
			continue
		}
		argument := urlLabel.ReplaceAllString(strings.TrimSpace(splitArguments(build[m[1] : m[1]+end])[0]), "")
		if use := build[m[0] : m[1]+end+1]; !slices.Contains(vouched, use) && !urlArgument(argument) {
			return use
		}
	}
	for _, expression := range templateCode(build) {
		if slices.Contains(vouched, expression) {
			continue
		}
		if found := textPath(expression, vouched); found != "" {
			return found
		}
	}
	return ""
}

// lineFrom returns the rest of the line at i, to name a use by.
func lineFrom(text string, i int) string {
	line, _, _ := strings.Cut(text[i:], "\n")
	return strings.TrimSpace(line)
}

// fileArgument reports whether argument is a file or a stream: a call that
// makes one, or a name whose only binding in the build is a val of one.
func fileArgument(build, code, argument string) bool {
	if fileExpression(argument) {
		return true
	}
	if !identifier.MatchString(argument) {
		return false
	}
	name := regexp.QuoteMeta(argument)
	declared := regexp.MustCompile(`\bval\s+`+name+`\s*(?::\s*File\s*)?=`).FindAllStringIndex(code, -1)
	if len(declared) != 1 || !fileExpression(build[declared[0][1]:expressionEnd(build, declared[0][1])]) {
		return false
	}
	// A parameter, a loop variable or a second declaration can hide the val.
	rest := code[:declared[0][0]] + strings.Repeat(" ", declared[0][1]-declared[0][0]) + code[declared[0][1]:]
	if regexp.MustCompile(`\b(?:val|var|def|fun)\s+` + name + `\b|\b` + name + `\s*:(?:[^:]|$)`).MatchString(rest) {
		return false
	}
	for _, m := range declaredGroup.FindAllStringSubmatch(rest, -1) {
		if slices.Contains(nameToken.FindAllString(strings.Join(m[1:], " "), -1), argument) {
			return false
		}
	}
	return true
}

// fileExpression reports whether text is one call that makes a file or a
// stream, with only members after it that keep it one.
func fileExpression(text string) bool {
	text = strings.TrimSpace(text)
	return wholeCall(text, fileCall, fileMember)
}

// urlArgument reports whether text is a web address or a uri call, or an if
// whose every branch is one.
func urlArgument(text string) bool {
	text = strings.TrimSpace(text)
	if webURL.MatchString(text) || wholeCall(text, uriCall, nil) {
		return true
	}
	m := ifOpener.FindStringIndex(text)
	if m == nil {
		return false
	}
	end := closerOf(text[m[1]:])
	if end < 0 {
		return false
	}
	text = strings.TrimSpace(text[m[1]+end+1:])
	if !strings.HasPrefix(text, "{") {
		return false
	}
	if end = closerOf(text[1:]); end < 0 {
		return false
	}
	other, ok := strings.CutPrefix(strings.TrimSpace(text[end+2:]), "else")
	other = strings.TrimSpace(other)
	if inner, block := strings.CutPrefix(other, "{"); block {
		if closerOf(inner) != len(inner)-1 {
			return false
		}
		other = inner[:len(inner)-1]
	}
	return ok && urlArgument(text[1:end+1]) && urlArgument(other)
}

// wholeCall reports whether text is one call that opener starts, followed
// only by members.
func wholeCall(text string, opener, members *regexp.Regexp) bool {
	m := opener.FindStringIndex(text)
	if m == nil {
		return false
	}
	end := closerOf(text[m[1]:])
	if end < 0 {
		return false
	}
	text = text[m[1]+end+1:]
	for members != nil {
		link := members.FindStringIndex(text)
		if link == nil {
			break
		}
		text = text[link[1]:]
	}
	return strings.TrimSpace(text) == ""
}

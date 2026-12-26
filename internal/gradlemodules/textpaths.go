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
	uriCall    = regexp.MustCompile(`^(?:(?:project|rootProject)\.)?(?:uri|(?:java\.net\.)?URI(?:\.create)?)\s*\(`)
	webURL     = regexp.MustCompile(`^(?:"https?://[^"\n]*"|'https?://[^'\n]*')$`)
	ifOpener   = regexp.MustCompile(`^if\s*\(`)
	whenOpener = regexp.MustCompile(`^when\s*[({]`)
	urlLabel   = regexp.MustCompile(`^url\s*=\s*`)
)

// textPaths returns each parser or repository url in build whose argument may
// be text that names a path. Text inside a string is a message and not a use;
// the code of its templates is. A vouch names the whole use, parse(report), so
// it covers no other read of the same value.
func textPaths(build string, vouched []string, valid func(string) bool) []read {
	var found []read
	refuse := func(at int, use string) {
		if names(vouched, use) {
			return
		}
		entry := ""
		if flat := flatten(use); valid(flat) {
			entry = flat
		}
		found = append(found, read{at: at, text: use, entry: entry})
		vouched = withEntry(vouched, entry)
	}
	code := blankStrings(build)
	for _, m := range parserUse.FindAllStringIndex(code, -1) {
		if declares.MatchString(code[:m[0]]) {
			continue
		}
		rest := code[m[1]:]
		rest = strings.TrimLeft(rest[len(leadingTypes.FindString(rest)):], " \t\r\n")
		open := len(code) - len(rest)
		if !strings.HasPrefix(rest, "(") {
			found = append(found, read{at: m[0], text: lineFrom(build, m[0])})
			continue
		}
		end := closerOf(build[open+1:])
		if end < 0 {
			found = append(found, read{at: m[0], text: lineFrom(build, m[0])})
			continue
		}
		use := build[m[0] : open+1+end+1]
		if !fileArgument(build, code, strings.TrimSpace(build[open+1:open+1+end]), m[0]) {
			refuse(m[0], use)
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
				found = append(found, read{at: m[0], text: lineFrom(build, m[0])})
				continue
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
		if !urlArgument(build[start:end]) {
			refuse(m[0], use)
		}
	}
	for _, m := range mavenUse.FindAllStringIndex(code, -1) {
		end := closerOf(build[m[1]:])
		if end < 0 {
			found = append(found, read{at: m[0], text: lineFrom(build, m[0])})
			continue
		}
		if strings.TrimSpace(build[m[1]:m[1]+end]) == "" {
			// maven() { url = p } takes its url in the block, checked above.
			continue
		}
		argument := urlLabel.ReplaceAllString(strings.TrimSpace(splitArguments(build[m[1] : m[1]+end])[0]), "")
		if use := build[m[0] : m[1]+end+1]; !urlArgument(argument) {
			refuse(m[0], use)
		}
	}
	for _, expression := range templateCode(build) {
		if names(vouched, expression) {
			continue
		}
		at := max(0, strings.Index(build, expression))
		for _, use := range textPaths(expression, vouched, valid) {
			found = append(found, read{at: at + use.at, text: use.text, entry: use.entry})
			vouched = withEntry(vouched, use.entry)
		}
	}
	return found
}

// lineFrom returns the rest of the line at i, to name a use by.
func lineFrom(text string, i int) string {
	line, _, _ := strings.Cut(text[i:], "\n")
	return strings.TrimSpace(line)
}

// fileArgument reports whether argument, used at the index at, is a file or a
// stream: a call that makes one, or a name whose only binding in the build is
// a val of one, declared before the use in the same block. A block in between
// can bind the name again, as it or as a member of its receiver.
func fileArgument(build, code, argument string, at int) bool {
	if fileExpression(argument) {
		return true
	}
	if !identifier().MatchString(argument) || kotlinWords[argument] {
		return false
	}
	declared := compiled(`\bval\s+`+regexp.QuoteMeta(argument)+`\s*(?::\s*File\s*)?=`).FindAllStringIndex(code, -1)
	if len(declared) != 1 {
		return false
	}
	start, value := declared[0][0], declared[0][1]
	return start < at && slices.Equal(openBlocks(code, start), openBlocks(code, at)) &&
		fileExpression(build[value:expressionEnd(build, value)]) && !boundElsewhere(code, argument, map[int]bool{start: true})
}

// fileExpression reports whether text is one call that makes a file or a
// stream, with only members after it that keep it one.
func fileExpression(text string) bool {
	text = strings.TrimSpace(text)
	return wholeCall(text, fileCall, fileMember)
}

// urlArgument reports whether text is a web address or a uri call, or an if or
// a when whose every branch is one.
func urlArgument(text string) bool {
	text = strings.TrimSpace(text)
	if webURL.MatchString(text) || wholeCall(text, uriCall, nil) {
		return true
	}
	if m := whenOpener.FindStringIndex(text); m != nil {
		return urlBranches(text, m[1])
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
		other := topMatch(blankStrings(text), elseWord)
		return other != nil && urlArgument(text[:other[0]]) && urlArgument(branchValue(text[other[1]:]))
	}
	if end = closerOf(text[1:]); end < 0 {
		return false
	}
	other, ok := strings.CutPrefix(strings.TrimSpace(text[end+2:]), "else")
	return ok && urlArgument(text[1:end+1]) && urlArgument(branchValue(other))
}

// urlBranches reports whether text is a when, whose subject or block opens
// just before from, with a url in every branch.
func urlBranches(text string, from int) bool {
	if text[from-1] == '(' {
		end := closerOf(text[from:])
		if end < 0 {
			return false
		}
		rest := strings.TrimLeft(text[from+end+1:], " \t\r\n")
		if !strings.HasPrefix(rest, "{") {
			return false
		}
		from = len(text) - len(rest) + 1
	}
	if closerOf(text[from:]) != len(text)-from-1 {
		return false
	}
	body := text[from : len(text)-1]
	code := blankStrings(body)
	arrow := topMatch(code, branchArrow)
	if arrow == nil {
		return false
	}
	for arrow != nil {
		start, end := arrow[1], len(body)
		if arrow = topMatch(code[start:], branchArrow); arrow != nil {
			// The next condition starts its line, or follows a semicolon.
			// One over more lines leaves text here that is no url.
			arrow[0], arrow[1] = arrow[0]+start, arrow[1]+start
			end = start + strings.LastIndexAny(code[start:arrow[0]], "\n;") + 1
		}
		if !urlArgument(branchValue(strings.TrimRight(body[start:end], " \t\r\n;"))) {
			return false
		}
	}
	return true
}

// branchValue returns the value of a branch, without the block around it.
func branchValue(text string) string {
	text = strings.TrimSpace(text)
	if inner, block := strings.CutPrefix(text, "{"); block && closerOf(inner) == len(inner)-1 {
		return inner[:len(inner)-1]
	}
	return text
}

var (
	branchArrow = regexp.MustCompile(`->`)
	elseWord    = regexp.MustCompile(`\belse\b`)
)

// topMatch returns the first match of pattern in code outside its brackets.
func topMatch(code string, pattern *regexp.Regexp) []int {
	for _, m := range pattern.FindAllStringIndex(code, -1) {
		if depth := strings.Count(code[:m[0]], "(") + strings.Count(code[:m[0]], "[") + strings.Count(code[:m[0]], "{") -
			strings.Count(code[:m[0]], ")") - strings.Count(code[:m[0]], "]") - strings.Count(code[:m[0]], "}"); depth == 0 {
			return m
		}
	}
	return nil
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

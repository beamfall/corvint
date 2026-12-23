// SPDX-License-Identifier: Apache-2.0

package gradlemodules

import (
	"regexp"
	"slices"
	"strings"
)

// An entry of the declaration vouches for the path that its own text names
// (GMS-V0-020). file(p).resolveSibling("core/x") names another path, which no
// entry for file(p) or p vouches for, and its literal is recorded as if it
// were under the module. chains follows the value of a read that only an entry
// places and reports whether a path is built on it.
type chains struct {
	build    string
	vouched  []string
	literals *literalScan
	uses     *coverage
	seen     map[chainStep]bool
}

// chainStep is a value already followed: an expression, or a name in a body.
type chainStep struct {
	start, end int
	name       string
}

var (
	// buildsPath names a member that turns a path into another one.
	buildsPath = regexp.MustCompile(`^(?:resolve\w*|parent\w*|getParent\w*|sibling\w*|relativ\w*|toRelativeString|normalize|canonical\w*|getCanonical\w*|toPath|subpath|div|plus|file|dir|getFile|fileProvider|projectDirectory)$`)
	// bareBuildsPath finds one in a block whose receiver is the path:
	// run { resolveSibling("x") }.
	bareBuildsPath = regexp.MustCompile(`(?:^|[^\w.]|\bthis\s*\??\.\s*)(?:resolve\w*|parent(?:File|Path)?|getParent\w*|relativ\w*|toRelativeString|canonical\w*|getCanonical\w*|toPath)\b`)
	// samePath names a member that gives the same path, or one below it.
	samePath = regexp.MustCompile(`^(?:get|getOrNull|orNull|getAsFile|asFile|asPath|asFileTree|path|absolutePath|invariantSeparatorsPath|absoluteFile|toString|toFile|toURI|toURL|toList|toSet|filterNotNull|first|firstOrNull|last|lastOrNull|single|singleOrNull|files|walk|walkTopDown|walkBottomUp|listFiles|optional|withPropertyName|withPathSensitivity|withNormalizer|ignoreEmptyDirectories|skipWhenEmpty)$`)
	// blockCall names a call whose block takes the value or gives one back.
	blockCall = regexp.MustCompile(`^(?:let|also|apply|run|use|takeIf|takeUnless|map|mapNotNull|flatMap|filter|filterNot|forEach|onEach|any|all|none|find|count|first|firstOrNull|sumOf|associateWith)$`)
	// endsPath names a member whose result is no path: a question about the
	// file, its name or its text.
	endsPath = regexp.MustCompile(`^(?:name|getName|nameWithoutExtension|extension|exists|isFile|isDirectory|isHidden|canRead|canExecute|isPresent|isEmpty|isNotEmpty|isBlank|isNotBlank|length|lastModified|delete|deleteRecursively|deleteOnExit|mkdir|mkdirs|createNewFile|setExecutable|readText|readLines|readBytes|writeText|writeBytes|appendText|forEachLine|useLines|eachLine|text|getText|inputStream|outputStream|bufferedReader|bufferedWriter|reader|writer|newReader|newInputStream|withReader|startsWith|endsWith|equals|hashCode|size|width|height)$`)
	// parentMade creates the folder that holds the file and reads nothing.
	parentMade = regexp.MustCompile(`^\s*\??\.\s*parentFile\s*(?:\??\.|!!\.)\s*mkdirs\s*\(\s*\)`)
	memberName = regexp.MustCompile("^\\s*(?:\\?\\.|\\.|::)\\s*(`?[A-Za-z_]\\w*`?)")
	infixName  = regexp.MustCompile(`^\s+([A-Za-z_]\w*)\b`)
	// contentCall reads or asks about the file its argument names, and gives
	// back no path.
	contentCall = regexp.MustCompile(`^(?:Files\.(?:read(?:String|AllLines|AllBytes|Attributes)|lines|exists|notExists|size|is\w+|delete\w*|new(?:Buffered\w+|InputStream|OutputStream|ByteChannel)|getLastModifiedTime|mismatch)|(?:javax\.imageio\.)?ImageIO\.read|FileInputStream|FileReader|RandomAccessFile|ZipFile|JarFile|Scanner)$`)
	// condition takes a value and gives none back.
	condition = regexp.MustCompile(`\b(?:if|while|when|catch|switch)\s*$`)
	forLoop   = regexp.MustCompile(`\bfor\s*$`)
	forName   = regexp.MustCompile(`^\s*(?:(?:val|def|final|String|File|Object|var)\s+)?([A-Za-z_]\w*)(?:\s*:\s*[\w.<>?]+)?\s+(?:in|:)\s`)
	// bindsSeveral binds several names, and getter gives a property's value;
	// neither is a name this reader follows.
	bindsSeveral = regexp.MustCompile(`^\s*(?:val|var|def)\s*\(`)
	getter       = regexp.MustCompile(`(?:^|\s)get\s*\(\s*\)`)
	returned     = regexp.MustCompile(`^\s*return\b|->`)
	branchAfter  = regexp.MustCompile(`^\s*(?:else|catch|finally)\b`)
	lastWord     = regexp.MustCompile("([A-Za-z_]\\w*)(?:\\s*<[^<>()]*>)?\\s*$")
	lastName     = regexp.MustCompile(`\w*$`)
	aliasName    = regexp.MustCompile(`^(?:import\s.*\bas|typealias)\s+(\w+)$`)
	wordPattern  = regexp.MustCompile(`[A-Za-z_]\w*`)
)

func newChains(build string, vouched []string, literals *literalScan, uses *coverage) *chains {
	return &chains{build, vouched, literals, uses, map[chainStep]bool{}}
}

// readLeaves reports whether a path is built on the read whose name starts at
// at, the part before its argument.
func (c *chains) readLeaves(call string, at, argument int) bool {
	if contentCall.MatchString(call) {
		return false
	}
	end := closerOf(c.build[argument:])
	start := calledOn(c.build, at, c.literals)
	return end < 0 || start < 0 || c.leaves(start, argument+end+1, true)
}

// referenceLeaves is readLeaves for a vouched reference, a name in backticks
// or a renamed import: hidden is its text and at where it starts.
func (c *chains) referenceLeaves(hidden string, at int) bool {
	end := at + len(hidden)
	switch {
	case strings.HasPrefix(hidden, "::"):
		return c.leaves(at, end, true)
	case strings.HasPrefix(hidden, "`"):
		open := end + len(c.build[end:]) - len(strings.TrimLeft(c.build[end:], " \t"))
		return strings.HasPrefix(c.build[open:], "(") && c.readLeaves("", at, open+1)
	}
	var called []string
	if m := aliasName.FindStringSubmatch(hidden); m != nil {
		called = []string{m[1]}
	} else if strings.HasSuffix(hidden, "*") {
		called = []string{"get", "of"}
	} else {
		called = []string{lastWord.FindString(hidden)}
	}
	for _, m := range wordPattern.FindAllStringIndex(c.build, -1) {
		if !slices.Contains(called, c.build[m[0]:m[1]]) || at <= m[0] && m[0] < end || literalAt(c.literals, m[0]) >= 0 {
			continue
		}
		open := m[1] + len(c.build[m[1]:]) - len(strings.TrimLeft(c.build[m[1]:], " \t"))
		if strings.HasPrefix(c.build[open:], "(") && c.readLeaves("", m[0], open+1) {
			return true
		}
	}
	return false
}

// chained returns the read whose name starts at at with the members called on
// it, as an entry writes it: the entry that vouches for the whole chain.
func (c *chains) chained(at, argument int) string {
	end := closerOf(c.build[argument:])
	start := calledOn(c.build, at, c.literals)
	if end < 0 || start < 0 {
		return ""
	}
	end += argument + 1
	for {
		rest := strings.TrimPrefix(c.build[end:], "!!")
		m := memberName.FindString(rest)
		if m == "" {
			return c.uses.text(start, end)
		}
		end = c.skipCall(len(c.build) - len(rest) + len(m))
		if end < 0 {
			return ""
		}
	}
}

// skipCall returns the end of the arguments and block that follow a name
// ending at i, or -1.
func (c *chains) skipCall(i int) int {
	for _, open := range []byte("({") {
		at := i + len(c.build[i:]) - len(strings.TrimLeft(c.build[i:], " \t"))
		if at < len(c.build) && c.build[at] == open {
			end := closerOf(c.build[at+1:])
			if end < 0 {
				return -1
			}
			i = at + 1 + end + 1
		}
	}
	return i
}

// leaves reports whether a path is built on the value of the expression from
// start to end. Under strict that expression is the path itself, so whatever
// follows must be known to keep it; otherwise the path is only somewhere in the
// value, and a member that builds a path is what counts.
func (c *chains) leaves(start, end int, strict bool) bool {
	for _, s := range c.uses.spans(c.vouched) {
		from, _ := slices.BinarySearch(c.uses.offsets, s[0])
		to, _ := slices.BinarySearch(c.uses.offsets, s[1])
		if from <= start && end <= to {
			start, end = from, to
		}
	}
	step := chainStep{start: start, end: end}
	if c.seen[step] {
		return false
	}
	c.seen[step] = true
	i := end
	for {
		rest := c.build[i:]
		if trimmed := strings.TrimLeft(rest, " \t"); strings.HasPrefix(trimmed, "!!") {
			i = len(c.build) - len(trimmed) + 2
			continue
		}
		if m := parentMade.FindString(rest); m != "" {
			return false
		}
		if strings.HasPrefix(strings.TrimLeft(rest, " \t"), "{") {
			open := i + strings.IndexByte(rest, '{')
			if c.blockLeaves(open) {
				return true
			}
			if i = c.skipCall(i); i < 0 {
				return true
			}
			continue
		}
		m := memberName.FindStringSubmatch(rest)
		if m == nil {
			break
		}
		member := m[1]
		if buildsPath.MatchString(member) || c.declares(member) {
			return true
		}
		if endsPath.MatchString(member) {
			return false
		}
		if strict && !samePath.MatchString(member) && !blockCall.MatchString(member) {
			return true
		}
		i += len(m[0])
		after := strings.TrimLeft(c.build[i:], " \t")
		if strings.HasPrefix(after, "(") {
			open := len(c.build) - len(after)
			end := closerOf(after[1:])
			if end < 0 || c.passesHelper(after[1:1+end]) || strict && blockCall.MatchString(member) && strings.TrimSpace(after[1:1+end]) != "" {
				return true
			}
			i = open + 1 + end + 1
		}
	}
	return c.operatorLeaves(i, strict) || c.outward(start, i, strict)
}

// passesHelper reports whether arguments hand a function of the build, whose
// body is then unread, to the call: ::helper.
func (c *chains) passesHelper(arguments string) bool {
	for _, m := range functionReference.FindAllStringSubmatch(codeOnly(arguments), -1) {
		if c.declares(m[1]) || isPathCall(m[1]) {
			return true
		}
	}
	return false
}

var functionReference = regexp.MustCompile("::\\s*`?(\\w+)`?")

func (c *chains) declares(name string) bool {
	return len(c.literals.helperDeclarations(strings.Trim(name, "`"))) > 0
}

// operatorLeaves reports whether what follows the value at i is an operator
// or infix call that builds a path from it.
func (c *chains) operatorLeaves(i int, strict bool) bool {
	rest := c.build[i:]
	line := strings.TrimLeft(rest, " \t")
	if m := infixName.FindStringSubmatch(rest); m != nil && !strings.ContainsAny(m[0], "\r\n") {
		switch m[1] {
		case "else", "in", "is", "as":
			return false
		}
		return strict || buildsPath.MatchString(m[1]) || c.declares(m[1])
	}
	next := strings.TrimLeft(line, "\r\n \t")
	if next == "" || strings.HasPrefix(next, "?:") {
		return false
	}
	if next[0] == '/' || next[0] == '+' && !strings.HasPrefix(next, "++") && !strings.HasPrefix(next, "+=") {
		return true
	}
	if line == "" || line[0] == '\n' || line[0] == '\r' {
		return false
	}
	return strict && strings.IndexByte(",;)]}=!<>&|-:", line[0]) < 0
}

// outward follows the value from start to end out of the call, group, block
// and declaration that hold it.
func (c *chains) outward(start, end int, strict bool) bool {
	opener := enclosingOpener(c.literals, start)
	first := opener + 1
	if opener >= 0 && c.build[opener] == '(' {
		// ImageIO.read(file(p)) gives the content, not a path.
		before := strings.TrimRight(c.build[:opener], " \t")
		if from := calledOn(c.build, len(before)-len(lastName.FindString(before)), c.literals); from >= 0 && contentCall.MatchString(before[from:]) && !c.declares(lastName.FindString(before)) {
			return false
		}
	}
	if name := declared(c.build, start); name != "" && c.nameLeaves(name, 0, len(c.build)) {
		return true
	}
	statement := c.statement(start, first)
	if bindsSeveral.MatchString(statement) || getter.MatchString(statement) {
		return true
	}
	if opener < 0 {
		return false
	}
	closer := closerOf(c.build[first:])
	if closer < 0 {
		return true
	}
	closer += first
	before := strings.TrimRight(c.build[:opener], " \t")
	switch c.build[opener] {
	case '[':
		return c.leaves(opener, closer+1, false)
	case '{':
		if !returned.MatchString(statement) && !c.lastStatement(end, closer) {
			return false
		}
		if branchAfter.MatchString(c.build[closer+1:]) {
			return c.outward(opener, closer+1, strict)
		}
		from := opener
		if strings.HasSuffix(before, ")") {
			if open := openerOf(before[:len(before)-1]); open >= 0 {
				from = open
			}
		}
		if m := lastWord.FindStringIndex(nameTail(c.build[:from])); m != nil {
			from -= len(nameTail(c.build[:from])) - m[0]
		}
		if at := calledOn(c.build, from, c.literals); at >= 0 {
			from = at
		}
		return c.leaves(from, closer+1, false)
	}
	switch {
	case forLoop.MatchString(before):
		m := forName.FindStringSubmatch(c.build[first:closer])
		if m == nil {
			return true
		}
		body := closer + 1 + len(c.build[closer+1:]) - len(strings.TrimLeft(c.build[closer+1:], " \t\r\n"))
		if strings.HasPrefix(c.build[body:], "{") {
			end := closerOf(c.build[body+1:])
			return end < 0 || c.nameLeaves(m[1], body+1, body+1+end)
		}
		return c.nameLeaves(m[1], body, expressionEnd(c.build, body))
	case condition.MatchString(before):
		return false
	}
	name := lastWord.FindStringSubmatchIndex(before)
	if name == nil || name[1] != len(before) {
		return c.leaves(opener, closer+1, strict)
	}
	called := before[name[2]:name[3]]
	from := calledOn(c.build, name[2], c.literals)
	if from < 0 {
		return true
	}
	if isPathCall(called) || sinkCall.MatchString(called+"(") {
		// File(file(p), "core/x") is a path below file(p); files(file(p),
		// q) only lists it.
		if joinsArguments.MatchString(called) && len(splitArguments(c.build[first:closer])) > 1 {
			if !c.covered(from, closer+1) {
				return true
			}
		}
		return c.leaves(from, closer+1, strict)
	}
	for _, body := range c.helperBodies(called, opener) {
		for _, param := range body.params {
			if c.nameLeaves(param, body.body[0], body.body[1]) {
				return true
			}
		}
	}
	// list.add(file(p)) puts the path in list.
	if receiver := wordPattern.FindString(c.build[from:name[2]]); receiver != "" && c.literals.boundAnywhere(receiver) &&
		c.nameLeaves(receiver, 0, len(c.build)) {
		return true
	}
	return c.leaves(from, closer+1, false)
}

// joinsArguments names a call that resolves its later arguments against the
// first.
var joinsArguments = regexp.MustCompile(`^(?:File|get|of|Path|getPath|resolve\w*|URI|URL|file)$`)

// covered reports whether a whole use that vouched names holds start to end.
func (c *chains) covered(start, end int) bool {
	return slices.ContainsFunc(c.uses.spans(c.vouched), func(s [2]int) bool {
		return s[0] <= c.uses.offsets[start] && c.uses.offsets[end] <= s[1]
	})
}

// statement returns the text before start of its statement, from no earlier
// than first.
func (c *chains) statement(start, first int) string {
	text := c.build[first:start]
	for i := len(text) - 1; i >= 0; i-- {
		if text[i] != '\n' && text[i] != ';' && text[i] != '}' {
			continue
		}
		if text[i] == '\n' {
			line := strings.TrimRight(text[:i], " \t\r")
			if continuedBefore.MatchString(line[strings.LastIndexByte(line, '\n')+1:]) {
				continue
			}
		}
		return text[i+1:]
	}
	return text
}

// lastStatement reports whether the statement that holds end is the last in
// the block that closes at closer.
func (c *chains) lastStatement(end, closer int) bool {
	at := expressionEnd(c.build, end)
	return at >= closer || strings.Trim(c.build[at:closer], " \t\r\n;") == ""
}

// blockLeaves reports whether the block opened at open builds a path from the
// value it is given, as its parameter or as its receiver.
func (c *chains) blockLeaves(open int) bool {
	end := closerOf(c.build[open+1:])
	if end < 0 {
		return true
	}
	from, to := open+1, open+1+end
	if bareBuildsPath.MatchString(blankStrings(c.build[from:to])) {
		return true
	}
	params := []string{"it"}
	if p := lambdaParams.FindStringSubmatch(c.build[from:to]); p != nil {
		params = nil
		for _, name := range strings.Split(p[1], ",") {
			params = append(params, strings.TrimSpace(strings.SplitN(name, ":", 2)[0]))
		}
	}
	for _, param := range params {
		if c.nameLeaves(param, from, to) {
			return true
		}
	}
	return false
}

// helperBodies returns the bodies of the functions called name, with their
// parameters; opener is the call, which declares none.
func (c *chains) helperBodies(name string, opener int) []valueBlock {
	var out []valueBlock
	for _, d := range c.literals.helperDeclarations(name) {
		if d[1]-1 == opener {
			continue
		}
		end := closerOf(c.build[d[1]:])
		if end < 0 {
			continue
		}
		params, rest := helperParams(c.build[d[1]:d[1]+end]), d[1]+end+1
		// A body this reader cannot bound is the rest of the build.
		body := [2]int{rest, len(c.build)}
		if ret := helperReturn.FindStringSubmatchIndex(c.build[rest:]); ret != nil {
			body[0] = rest + ret[3]
			if c.build[body[0]-1] != '{' {
				body[1] = expressionEnd(c.build, body[0])
			} else if end := closerOf(c.build[body[0]:]); end >= 0 {
				body[1] = body[0] + end
			}
		}
		out = append(out, valueBlock{params, body})
	}
	return out
}

// nameLeaves reports whether a path is built on name, which holds the value,
// between from and to.
func (c *chains) nameLeaves(name string, from, to int) bool {
	step := chainStep{from, to, name}
	if c.seen[step] {
		return false
	}
	c.seen[step] = true
	places := c.literals.words()[name]
	first, _ := slices.BinarySearch(places, from)
	for _, start := range places[first:] {
		end := start + len(name)
		if end > to {
			break
		}
		if l := literalAt(c.literals, start); l >= 0 {
			if c.templateLeaves(name, start, c.literals.spans[l]) {
				return true
			}
			continue
		}
		if functionDeclaration.MatchString(c.statement(start, 0)+name+"(") && strings.HasPrefix(c.build[end:], "(") {
			continue // where the function itself is declared
		}
		rest := strings.TrimLeft(c.build[end:], " \t")
		if assigned.MatchString(rest) {
			continue // where the name is bound
		}
		if strings.HasPrefix(c.build[end:], "(") {
			if end = c.skipCall(end); end < 0 {
				return true
			}
		}
		at := calledOn(c.build, start, c.literals)
		if at < 0 {
			at = start
		}
		if c.leaves(at, end, false) {
			return true
		}
	}
	return false
}

var (
	assigned = regexp.MustCompile(`^(?::\s*[\w.<>?,* ]+)?\s*(?:[+-]?=(?:[^=]|$)|\bby\b)|^:\s*\w|^->`)
	// templateChain is a member of the name just before it, in a template.
	templateChain = regexp.MustCompile(`^\s*(?:!!)?\s*\??\.\s*([A-Za-z_]\w*)(?:\([^()]*\))?(\s*\})?`)
)

// templateLeaves reports whether the string that spans literal builds a path
// from name, used in it at at: "${name.resolveSibling("x")}". The text
// "${name.relativeTo(rootDir)}" alone is no path, and a call that took the
// string for one is checked on its own.
func (c *chains) templateLeaves(name string, at int, literal []int) bool {
	code := c.build[literal[0]:at]
	if open := strings.LastIndex(code, "${"); open < 0 || strings.Contains(code[open:], "}") {
		return false
	}
	m := templateChain.FindStringSubmatch(c.build[at+len(name) : literal[1]])
	if m == nil {
		return false
	}
	return buildsPath.MatchString(m[1]) && !(strings.HasPrefix(m[1], "relativeTo") && m[2] != "") || c.declares(m[1])
}

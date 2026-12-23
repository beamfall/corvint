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
// places through every use of it.
//
// A use is accepted only when it is one listed here that builds no path. Any
// other use, and any the reader cannot follow, is lost: the read stays
// unproven, and place is where that happened.
type chains struct {
	build    string
	code     string // build with its strings blanked
	vouched  []string
	marks    [][2]int // the whole uses that vouched names
	literals *literalScan
	uses     *coverage
	seen     map[chainStep]bool
	place    int
	// origin is the read that is followed, and read and wrote whether a use
	// so far reads its file or writes it.
	origin      [2]int
	read, wrote bool
}

// chainStep is a value already followed: an expression, or a name in a body.
type chainStep struct {
	start, end int
	name       string
	function   bool
}

var (
	// samePath names a member that gives the same path, or one below it, when
	// it is called without arguments.
	samePath = regexp.MustCompile(`^(?:get|getOrNull|orNull|getAsFile|asFile|asPath|asFileTree|path|absolutePath|invariantSeparatorsPath|absoluteFile|toString|toFile|toURI|toURL|toList|toSet|filterNotNull|first|firstOrNull|last|lastOrNull|single|singleOrNull|values|files|walk|walkTopDown|walkBottomUp|listFiles)$`)
	// describesInput names a member of a task input, which gives no path.
	describesInput = regexp.MustCompile(`^(?:optional|withPropertyName|withPathSensitivity|withNormalizer|ignoreEmptyDirectories|skipWhenEmpty)$`)
	// blockCall names a call whose block takes the value and which gives back
	// the value, a part of it or what the block gives.
	blockCall = regexp.MustCompile(`^(?:let|also|takeIf|takeUnless|map|mapNotNull|flatMap|filter|filterNot|onEach|find|first|firstOrNull|last|lastOrNull|single|singleOrNull)$`)
	// askCall names a call whose block takes the value and which gives back
	// none of it.
	askCall = regexp.MustCompile(`^(?:forEach|any|all|none|count)$`)
	// givesBlock names a call that gives back what its block gives, and
	// dropsBlock one that does not.
	givesBlock = regexp.MustCompile(`^(?:let|run|with|map|mapNotNull|flatMap|provider|lazy)$`)
	dropsBlock = regexp.MustCompile(`^(?:forEach|onEach|also|apply|doFirst|doLast|configureEach)$`)
	// endsPath names a member whose result is no path: a question about the
	// file, its name or its text.
	endsPath = regexp.MustCompile(`^(?:name|getName|nameWithoutExtension|extension|exists|isFile|isDirectory|isHidden|canRead|canExecute|isPresent|isEmpty|isNotEmpty|isBlank|isNotBlank|length|lastModified|delete|deleteRecursively|deleteOnExit|mkdir|mkdirs|createNewFile|setExecutable|readText|readLines|readBytes|writeText|writeBytes|appendText|forEachLine|useLines|eachLine|text|getText|inputStream|outputStream|bufferedReader|bufferedWriter|reader|writer|newReader|newInputStream|withReader|startsWith|endsWith|equals|hashCode|size|width|height)$`)
	// parentMade creates the folder that holds the file and reads nothing.
	parentMade = regexp.MustCompile(`^\s*\??\.\s*parentFile\s*(?:\??\.|!!\.)\s*mkdirs\s*\(\s*\)`)
	memberName = regexp.MustCompile("^\\s*(?:\\?\\.|\\.)\\s*(`?[A-Za-z_]\\w*`?)")
	castTo     = regexp.MustCompile(`^as\??[ \t]+[\w.]+(?:<[\w\s.,<>?*]*>)?\??`)
	// contentCall reads or asks about the file its argument names, and gives
	// back no path.
	contentCall = regexp.MustCompile(`^(?:(?:java\.nio\.file\.)?Files\.(?:read(?:String|AllLines|AllBytes|Attributes)|lines|exists|notExists|size|is\w+|delete\w*|new(?:Buffered\w+|InputStream|OutputStream|ByteChannel)|getLastModifiedTime|mismatch)|(?:javax\.imageio\.)?ImageIO\.read|(?:java\.\w+\.(?:\w+\.)?)?(?:FileInputStream|FileReader|RandomAccessFile|ZipFile|JarFile|Scanner))$`)
	// takesPath names a call that takes the path as it is and gives none back:
	// a message, a process setting, a source set or a copy.
	takesPath = regexp.MustCompile(`^(?:println|print|error|check|require|GradleException|lifecycle|info|warn|quiet|debug|systemProperty|systemProperties|environment|args|jvmArgs|commandLine|executable|srcDirs?|srcFile|setSrcDirs|from|into|buildConfigField|resValue)$`)
	// keepsPath names those that give back what they are called on, which now
	// holds the path.
	keepsPath = regexp.MustCompile(`^(?:srcDirs?|srcFile|setSrcDirs|from|into)$`)
	// taskFiles is a task's inputs or outputs, which take a path the same way.
	taskFiles = regexp.MustCompile(`\b(?:inputs|outputs)\s*\.\s*(?:file|files|dir|dirs|property|properties)$`)
	// makesPath names a call that gives back the path its argument names.
	makesPath = regexp.MustCompile(`(?:^|\.)\s*(?:file|files|fileTree|zipTree|tarTree|fromFile|uri|getPath|dir|dirs|resolve|resolveSibling|File|Paths\.get|Path\.of|Path|URL|URI|URI\.create|fileContents|fileProvider)$`)
	// joinsArguments names one that resolves its later arguments against the
	// first.
	joinsArguments = regexp.MustCompile(`(?:^|\.)\s*(?:File|Paths\.get|Path\.of|Path|getPath|URI|URL)$`)
	// holdsValue names a call that gives back its arguments, in a collection or
	// alone.
	holdsValue = regexp.MustCompile(`^(?:listOf|setOf|mapOf|sequenceOf|arrayOf|listOfNotNull|setOfNotNull|mutableListOf|mutableSetOf|mutableMapOf|linkedMapOf|hashMapOf|arrayListOf|Pair|Triple|requireNotNull|checkNotNull)$`)
	// storesValue names a call that keeps its arguments in what it is called
	// on.
	storesValue = regexp.MustCompile(`^(?:add|addAll|put|putAll|set|from)$`)
	// settingName names a property of a task or an extension that takes a path.
	settingName = regexp.MustCompile(`^(?:storeFile|workingDir|destinationDir|srcDirs|srcDir|srcFile)$`)
	// condition takes a value and gives none back.
	condition = regexp.MustCompile(`^(?:if|while|when|switch)$`)
	// groupWord comes before a group and calls nothing.
	groupWord = regexp.MustCompile(`^(?:return|in|else|to|is|and|or)$`)
	forLoop   = regexp.MustCompile(`\bfor\s*$`)
	forName   = regexp.MustCompile(`^\s*([A-Za-z_]\w*)(?:\s*:\s*[\w.<>?]+)?\s+in$`)
	lastWord  = regexp.MustCompile(`([A-Za-z_]\w*)\s*$`)
	aliasName = regexp.MustCompile(`^(?:import\s.*\bas|typealias)\s+(\w+)$`)

	wordPattern       = regexp.MustCompile(`[A-Za-z_]\w*`)
	functionReference = regexp.MustCompile("::\\s*`?(\\w+)`?")

	// What stands before a value: a declaration, a function with an
	// expression as its body, a parameter with a default, a name, a place in a
	// collection or a property. Brackets are empty in the text these read.
	valTarget       = regexp.MustCompile(`^\s*(?:(?:private|internal|public|override|final|const|lateinit)\s+)*(?:val|var)\s+([A-Za-z_]\w*)\s*(?::\s*[\w.<>?,* ]+?)?\s*$`)
	functionTarget  = regexp.MustCompile(`^\s*(?:(?:private|internal|public|override|inline|infix|operator)\s+)*fun\s+(?:<[^>]*>\s*)?(?:[\w.<>?]+\.)?([A-Za-z_]\w*)\s*\(\s*\)\s*(?::\s*[\w.<>?,* ]+?)?\s*$`)
	parameterTarget = regexp.MustCompile(`^\s*([A-Za-z_]\w*)\s*:\s*[\w.<>?,* ]+$`)
	nameTarget      = regexp.MustCompile(`^\s*(?:this\s*\.\s*)?([A-Za-z_]\w*)\s*$`)
	placeTarget     = regexp.MustCompile(`^\s*([A-Za-z_]\w*)\s*\[\s*\]\s*$`)
	memberTarget    = regexp.MustCompile(`^[\w.\s?!()]*\.\s*([A-Za-z_]\w*)\s*$`)
	lazyTarget      = regexp.MustCompile(`^(.*)\bby\s*$`)
	ifBefore        = regexp.MustCompile(`\bif\s*\(\s*\)$`)
	ifWord          = regexp.MustCompile(`\bif\b`)
	whenBefore      = regexp.MustCompile(`\bwhen\s*(?:\(\s*\))?$`)
	loopBefore      = regexp.MustCompile(`\b(?:for|while)\s*\(\s*\)$`)
	operandBefore   = regexp.MustCompile(`(?:->|\?:|\b(?:return|else|to))$`)
	comparedBefore  = regexp.MustCompile(`(?:[=!]=|[<>]=?|&&|\|\||!|\bin)$`)
	wordBefore      = regexp.MustCompile(`(?:^|[^\w@])(return|else|to|by|try)$`)
	blockHeader     = regexp.MustCompile(`^[\w\s,:.<>?()*]*->`)
	headerName      = regexp.MustCompile(`^\s*\(?[\w\s,:.<>?]*\)?\s*->$`)
	// comparedAfter follows a value that a question is asked about.
	comparedAfter = regexp.MustCompile(`^(?:[=!]=|[<>]|&&|\|\||!?(?:in|is)\b)`)
	continuesTo   = regexp.MustCompile(`^(?:\?:|(?:else|to)\b)`)

	// What stands around a name that is bound there, not used.
	declaredHere = regexp.MustCompile(`\b(?:val|var|fun|class|object|interface)\s+$`)
	boundAfter   = regexp.MustCompile(`^\s*(?::(?:[^:]|$)|\+?=(?:[^=]|$)|(?:,\s*\w+\s*(?::\s*[\w.<>?]+)?\s*)*->)`)
	loopedAfter  = regexp.MustCompile(`^\s*(?::\s*[\w.<>?]+\s*)?\s+in\b`)
	loopedBefore = regexp.MustCompile(`\bfor\s*\(\s*$`)
	storedAt     = regexp.MustCompile(`^\s*\+?=(?:[^=]|$)`)
)

func newChains(build string, vouched []string, literals *literalScan, uses *coverage) *chains {
	c := &chains{build: build, code: literals.code(), vouched: vouched, literals: literals, uses: uses, seen: map[chainStep]bool{}, place: -1}
	for _, s := range uses.spans(vouched) {
		from, _ := slices.BinarySearch(uses.offsets, s[0])
		to, _ := slices.BinarySearch(uses.offsets, s[1])
		c.marks = append(c.marks, [2]int{from, to})
	}
	return c
}

// reads records a use that reads the file at at, which is lost when the build
// writes the file too.
func (c *chains) reads(at int) bool {
	c.read = true
	return c.wrote && c.lose(at)
}

// lose records the first place where the value is lost.
func (c *chains) lose(at int) bool {
	if c.place < 0 {
		c.place = max(0, at)
	}
	return true
}

// lost returns the statement where the value was lost, to name the place by.
func (c *chains) lost() string {
	if c.place < 0 {
		return ""
	}
	return lineFrom(c.build, strings.LastIndexByte(c.build[:c.place], '\n')+1)
}

// readLeaves reports whether the read that opens just before argument has a
// use that may build a path. at is where its name starts.
func (c *chains) readLeaves(at, argument int) bool {
	end := closerOf(c.build[argument:])
	if end < 0 {
		return c.lose(at)
	}
	c.origin = [2]int{at, argument + end + 1}
	return c.argument(argument-1, argument+end, argument)
}

// aliasLeaves is readLeaves for a path call under another name.
func (c *chains) aliasLeaves(at, argument int) bool {
	end := closerOf(c.build[argument:])
	start := calledOn(c.build, at, c.literals)
	if end < 0 || start < 0 {
		return c.lose(at)
	}
	return c.makes(start, argument, argument+end, true)
}

// referenceLeaves is readLeaves for a vouched reference, a name in backticks
// or a renamed import: hidden is its text and at where it starts.
func (c *chains) referenceLeaves(hidden string, at int) bool {
	end := at + len(hidden)
	switch {
	case strings.HasPrefix(hidden, "::"):
		if strings.Trim(hidden[2:], " \t`") == "project" {
			return false // not a path; one built on the project is refused itself
		}
		// others.map(::file) gives the paths.
		opener := enclosingOpener(c.literals, at)
		if start, _ := c.widen(at, end); start == at && opener >= 0 && c.code[opener] == '(' {
			size := closerOf(c.build[opener+1:])
			name := lastWord.FindString(c.build[:opener])
			if size < 0 || strings.TrimSpace(c.build[opener+1:opener+1+size]) != hidden || !givesBlock.MatchString(name) {
				return c.lose(at)
			}
			from := calledOn(c.build, opener-len(name), c.literals)
			return from < 0 && c.lose(at) || c.escapes(from, opener+1+size+1)
		}
		return c.escapes(at, end)
	case strings.HasPrefix(hidden, "`"):
		open := end + leading(c.build[end:], " \t")
		return !strings.HasPrefix(c.build[open:], "(") || c.aliasLeaves(at, open+1)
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
		if !slices.Contains(called, c.build[m[0]:m[1]]) || at <= m[0] && m[0] < end {
			continue
		}
		if _, text := spanAt(c.literals.quoted().words, m[0]); text {
			continue
		}
		if literalAt(c.literals, m[0]) >= 0 {
			return c.lose(m[0])
		}
		open := m[1] + leading(c.build[m[1]:], " \t")
		if strings.HasPrefix(c.build[open:], "(") && c.aliasLeaves(m[0], open+1) {
			return true
		}
	}
	return false
}

// leading is the length of the characters of set that text starts with.
func leading(text, set string) int { return len(text) - len(strings.TrimLeft(text, set)) }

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
		_, _, end = c.callAfter(len(c.build) - len(rest) + len(m))
		if end < 0 {
			return ""
		}
	}
}

// callAfter returns where the argument list and the block after a name that
// ends at i open, -1 for one that is absent, and where the call ends, -1 when
// that is not found.
func (c *chains) callAfter(i int) (list, block, end int) {
	list, block = -1, -1
	for _, open := range []byte("({") {
		at := i + leading(c.build[i:], " \t")
		if at >= len(c.build) || c.build[at] != open {
			continue
		}
		size := closerOf(c.build[at+1:])
		if size < 0 {
			return list, block, -1
		}
		if open == '(' {
			list = at
		} else {
			block = at
		}
		i = at + 1 + size + 1
	}
	return list, block, i
}

// widen returns the longest whole use that vouched names and that holds start
// to end, or start and end themselves.
func (c *chains) widen(start, end int) (int, int) {
	for _, s := range c.marks {
		if s[0] <= start && end <= s[1] {
			start, end = s[0], s[1]
		}
	}
	return start, end
}

// escapes reports whether the value of the expression from start to end, a
// path or something that holds one, has a use that may build a path.
func (c *chains) escapes(start, end int) bool {
	start, end = c.widen(start, end)
	step := chainStep{start: start, end: end}
	if c.seen[step] {
		return false
	}
	c.seen[step] = true
	i := end
	for {
		at := i + leading(c.build[i:], " \t")
		rest := c.build[at:]
		switch {
		case strings.HasPrefix(rest, "!!"):
			i = at + 2
			continue
		case strings.HasPrefix(rest, "["):
			size := closerOf(rest[1:])
			if size < 0 {
				return c.lose(at)
			}
			i = at + 1 + size + 1
			continue
		case parentMade.MatchString(rest):
			return false
		}
		if m := castTo.FindString(rest); m != "" {
			i = at + len(m)
			continue
		}
		m := memberName.FindStringSubmatch(rest)
		if m == nil {
			break
		}
		member := m[1]
		list, block, after := c.callAfter(at + len(m[0]))
		if after < 0 || c.declares(member) {
			return c.lose(at)
		}
		empty := list < 0 || strings.TrimSpace(c.build[list+1:list+1+closerOf(c.build[list+1:])]) == ""
		switch {
		case endsPath.MatchString(member), describesInput.MatchString(member):
			return readingMember.MatchString(member) && c.reads(at)
		case storesValue.MatchString(member) && block < 0:
			// What is stored is followed on its own.
		case !empty && block < 0 && otherwise.MatchString(member) && !holdsText(c.build[list+1:after-1]):
			// The fallback is another value, which needs an entry of its own
			// where it is read. The result is followed as the path.
		case !empty:
			return c.lose(at)
		case block < 0 && (samePath.MatchString(member) || trims.MatchString(member)):
		case block >= 0 && askCall.MatchString(member):
			return c.blockEscapes(block)
		case block >= 0 && blockCall.MatchString(member):
			if c.blockEscapes(block) {
				return true
			}
		default:
			return c.lose(at)
		}
		i = after
	}
	line := strings.TrimLeft(c.build[i:], " \t")
	next := strings.TrimLeft(line, " \t\r\n")
	switch {
	case next == "" || strings.IndexByte(",;)]}", next[0]) >= 0 || continuesTo.MatchString(next):
	case comparedAfter.MatchString(next) && (next[0] != '<' && next[0] != '>' || line == next):
		return false
	case line != next && strings.IndexByte("+-*/%", next[0]) < 0 && !c.grouped(start):
	default:
		return c.lose(i)
	}
	return c.outward(start, end)
}

// grouped reports whether the innermost bracket around at is one inside which
// a new line ends no expression.
func (c *chains) grouped(at int) bool {
	opener := enclosingOpener(c.literals, at)
	return opener >= 0 && c.code[opener] != '{'
}

// declares reports whether the build declares a function called name.
func (c *chains) declares(name string) bool {
	return len(c.literals.helperDeclarations(strings.Trim(name, "`"))) > 0
}

// blockEscapes follows the value into the block that opens at open, which
// takes it as its parameter.
func (c *chains) blockEscapes(open int) bool {
	size := closerOf(c.build[open+1:])
	if size < 0 {
		return c.lose(open)
	}
	from, to := open+1, open+1+size
	params := []string{"it"}
	if p := lambdaParams.FindStringSubmatch(c.build[from:to]); p != nil {
		params = nil
		for _, name := range strings.Split(p[1], ",") {
			params = append(params, strings.TrimSpace(strings.SplitN(name, ":", 2)[0]))
		}
	} else if blockHeader.MatchString(c.code[from:to]) {
		return c.lose(open) // parameters this reader does not split
	}
	return slices.ContainsFunc(params, func(param string) bool { return c.nameEscapes(param, from, to, false) })
}

// before returns the text between start and the start of its argument or
// statement in the bracket at opener, with strings and nested brackets
// emptied. Its offsets are those of the build, from the returned one.
func (c *chains) before(start, opener int) (int, string) {
	text := []byte(c.code[opener+1 : start])
	list := opener >= 0 && c.code[opener] != '{'
	depth := 0
	for i := len(text) - 1; i >= 0; i-- {
		switch b := text[i]; {
		case b == ')' || b == ']' || b == '}':
			if depth > 0 {
				text[i] = ' '
			}
			depth++
		case b == '(' || b == '[' || b == '{':
			depth--
			if depth > 0 {
				text[i] = ' '
			}
		case depth > 0:
			text[i] = ' '
		case b == ';' || list && b == ',':
			return opener + 1 + i + 1, string(text[i+1:])
		case b == '\n' && !list:
			line := strings.TrimRight(string(text[:i]), " \t\r")
			if !continuedBefore.MatchString(line[strings.LastIndexByte(line, '\n')+1:]) {
				return opener + 1 + i + 1, string(text[i+1:])
			}
		}
	}
	// The header of a lambda is no part of its first statement.
	if !list && opener >= 0 && !whenBefore.MatchString(emptied(strings.TrimRight(c.code[:opener], " \t"))) {
		if header := blockParams.FindString(string(text)); header != "" {
			return opener + 1 + len(header), string(text[len(header):])
		}
	}
	return opener + 1, string(text)
}

// outward follows the value from start to end into what holds it: the
// declaration, argument, group, branch or block that it is the value of.
func (c *chains) outward(start, end int) bool {
	opener := enclosingOpener(c.literals, start)
	first, text := c.before(start, opener)
	for {
		text = strings.TrimRight(text, " \t\r\n")
		if text == "" || strings.TrimSpace(text) == "" {
			return c.whole(start, end, opener)
		}
		word := ""
		if m := wordBefore.FindStringSubmatch(text); m != nil {
			word = m[1]
		}
		switch {
		case strings.HasSuffix(text, "?:") || word == "to":
			// What the left side holds does not change the value.
			text = text[:operand(text[:len(text)-2])]
		case word == "else", ifBefore.MatchString(text):
			found := ifWord.FindAllStringIndex(text, -1)
			if found == nil {
				return c.lose(start)
			}
			text = text[:found[len(found)-1][0]]
			start = first + len(text)
		case word == "try":
			text = text[:len(text)-len(word)]
			start = first + len(text)
		case loopBefore.MatchString(text):
			return false
		case strings.HasSuffix(text, "->"):
			head := strings.TrimRight(c.code[:max(0, opener)], " \t")
			if m := whenBefore.FindStringIndex(emptied(head)); m != nil {
				size := closerOf(c.build[opener+1:])
				if size < 0 {
					return c.lose(start)
				}
				return c.escapes(m[0], opener+1+size+1)
			}
			if first != opener+1 || opener < 0 || c.code[opener] != '{' || !headerName.MatchString(text) {
				return c.lose(start)
			}
			text = ""
		case word == "return":
			return strings.TrimSpace(text) != word && c.lose(start) || c.returned(start)
		case word == "by":
			m := lazyTarget.FindStringSubmatch(text)
			if t := valTarget.FindStringSubmatch(m[1]); t != nil && strings.HasPrefix(c.build[start:], "lazy") {
				return c.nameEscapes(t[1], 0, len(c.build), false)
			}
			return c.lose(start)
		case strings.HasSuffix(text, " in") && opener >= 0 && forLoop.MatchString(c.code[:opener]):
			return c.loop(text, opener)
		case comparedBefore.MatchString(text):
			return false
		case strings.HasSuffix(text, "="):
			return c.assigned(strings.TrimSuffix(strings.TrimSuffix(text, "="), "+"), start, opener)
		default:
			return c.lose(start)
		}
	}
}

// emptied returns text, which ends in the condition of a when or a call's
// arguments, with that last bracket emptied. Offsets are kept.
func emptied(text string) string {
	if !strings.HasSuffix(text, ")") {
		return text
	}
	open := openerOf(text[:len(text)-1])
	if open < 0 {
		return text
	}
	return text[:open+1] + strings.Repeat(" ", len(text)-open-2) + ")"
}

// operand returns where the left operand that ends text starts: after the =,
// arrow, return, else, to or ?: before it.
func operand(text string) int {
	for i := len(text); i > 0; i-- {
		if text[i-1] == '=' && (i == len(text) || text[i] != '=') && (i < 2 || strings.IndexByte("=!<>", text[i-2]) < 0) {
			return i
		}
		if (i == len(text) || !wordByte(text[i]) || !wordByte(text[i-1])) && operandBefore.MatchString(text[max(0, i-8):i]) {
			return i
		}
	}
	return 0
}

// loop follows the value into the body of the for loop over it.
func (c *chains) loop(text string, opener int) bool {
	m := forName.FindStringSubmatch(text)
	size := closerOf(c.build[opener+1:])
	if m == nil || size < 0 {
		return c.lose(opener)
	}
	body := opener + 1 + size + 1
	body += leading(c.build[body:], " \t\r\n")
	if !strings.HasPrefix(c.build[body:], "{") {
		return c.nameEscapes(m[1], body, expressionEnd(c.build, body), false)
	}
	size = closerOf(c.build[body+1:])
	return size < 0 && c.lose(body) || c.nameEscapes(m[1], body+1, body+1+size, false)
}

// returned follows the value to the calls of the function that returns it.
func (c *chains) returned(start int) bool {
	for opener := enclosingOpener(c.literals, start); opener >= 0; opener = enclosingOpener(c.literals, opener) {
		if c.code[opener] != '{' {
			return c.lose(start)
		}
		_, text := c.before(opener, enclosingOpener(c.literals, opener))
		if m := functionTarget.FindStringSubmatch(text); m != nil {
			return c.nameEscapes(m[1], 0, len(c.build), true)
		}
		if !ifBefore.MatchString(strings.TrimSpace(text)) && !wordBefore.MatchString(strings.TrimSpace(text)) {
			return c.lose(start)
		}
	}
	return c.lose(start)
}

// assigned follows the value into what target, the text before its =, names.
func (c *chains) assigned(target string, start, opener int) bool {
	if m := functionTarget.FindStringSubmatch(target); m != nil {
		return c.nameEscapes(m[1], 0, len(c.build), true)
	}
	if m := valTarget.FindStringSubmatch(target); m != nil {
		return c.nameEscapes(m[1], 0, len(c.build), false)
	}
	if opener >= 0 && c.code[opener] == '(' {
		for _, f := range c.functionBodies() {
			if m := parameterTarget.FindStringSubmatch(target); m != nil && f.opener == opener && f.end >= 0 {
				return c.nameEscapes(m[1], opener+1, f.end, false)
			}
		}
		size := closerOf(c.build[opener+1:])
		if size >= 0 && identifier.MatchString(strings.TrimSpace(target)) {
			return c.argument(opener, opener+1+size, -1)
		}
		return c.lose(start)
	}
	if m := nameTarget.FindStringSubmatch(target); m != nil && (c.local(m[1]) || settingName.MatchString(m[1]) || m[1] == "url" && c.inRepository(opener)) {
		return c.nameEscapes(m[1], 0, len(c.build), false)
	}
	if m := placeTarget.FindStringSubmatch(target); m != nil && c.local(m[1]) {
		return c.nameEscapes(m[1], 0, len(c.build), false)
	}
	if m := memberTarget.FindStringSubmatch(target); m != nil && settingName.MatchString(m[1]) {
		return c.nameEscapes(m[1], 0, len(c.build), false)
	}
	return c.lose(start)
}

// local reports whether the build declares name as a value.
func (c *chains) local(name string) bool {
	return compiled(`\b(?:val|var)\s+` + regexp.QuoteMeta(name) + `\b`).MatchString(c.code)
}

// whole follows a value that is all of an argument, group or statement in the
// bracket at opener.
func (c *chains) whole(start, end, opener int) bool {
	if opener < 0 {
		return false // a statement of the script, whose value is dropped
	}
	size := closerOf(c.build[opener+1:])
	if size < 0 {
		return c.lose(start)
	}
	closer := opener + 1 + size
	switch c.build[opener] {
	case '(':
		return c.argument(opener, closer, start)
	case '[':
		return c.lose(start)
	}
	if last := expressionEnd(c.build, end); last < closer && strings.Trim(c.build[last:closer], " \t\r\n;") != "" {
		return false // not the last statement, so its value is dropped
	}
	holder := enclosingOpener(c.literals, opener)
	_, text := c.before(opener, holder)
	text = strings.TrimSpace(text)
	if holder >= 0 && c.code[holder] == '{' && strings.HasSuffix(text, "->") && whenBefore.MatchString(emptied(strings.TrimRight(c.code[:holder], " \t"))) {
		return c.outward(opener, closer+1) // the block of a branch
	}
	if functionTarget.MatchString(text) {
		return false // only return gives the value of such a body
	}
	if m := wordBefore.FindStringSubmatch(text); m != nil && (m[1] == "else" || m[1] == "try") || ifBefore.MatchString(text) {
		return c.outward(opener, closer+1)
	}
	head := strings.TrimRight(c.code[:opener], " \t")
	if strings.HasSuffix(head, ")") {
		open := openerOf(head[:len(head)-1])
		if open < 0 {
			return c.lose(start)
		}
		head = strings.TrimRight(head[:open], " \t")
	}
	name := lastWord.FindStringSubmatchIndex(nameTail(head))
	if name == nil {
		return c.lose(start)
	}
	at := len(head) - len(nameTail(head)) + name[2]
	from := calledOn(c.build, at, c.literals)
	switch called := head[at:]; {
	case from < 0 || c.declares(called):
		return c.lose(start)
	case dropsBlock.MatchString(called):
		return false
	case givesBlock.MatchString(called):
		return c.escapes(from, closer+1)
	}
	return c.lose(start)
}

// argument follows a value that is an argument of the call, or the whole of
// the group, between opener and closer. value is where it starts, -1 when that
// is not known.
func (c *chains) argument(opener, closer, value int) bool {
	head := strings.TrimRight(withoutTypeArguments(c.build[:opener]), " \t")
	if head == "" || strings.IndexByte("(,{[=;:>&|!\n", head[len(head)-1]) >= 0 {
		return c.escapes(opener, closer+1)
	}
	name := lastWord.FindStringSubmatchIndex(nameTail(head))
	if name == nil {
		return c.lose(opener)
	}
	at := len(head) - len(nameTail(head)) + name[2]
	called := head[at:]
	if condition.MatchString(called) {
		return false
	}
	if groupWord.MatchString(called) {
		return c.escapes(opener, closer+1)
	}
	from := calledOn(c.build, at, c.literals)
	if from < 0 {
		return c.lose(at)
	}
	if c.declares(called) {
		return c.passed(called, opener, argumentAt(c.build[opener+1:closer], value-opener-1))
	}
	text := head[from:]
	receiver := strings.TrimRight(head[from:at], " \t\r\n?.")
	switch {
	case contentCall.MatchString(text), taskFiles.MatchString(text):
		return !unreadCall.MatchString(text) && c.reads(at)
	case writeCall.MatchString(text) && c.written(text, opener, closer, value):
		return false
	case called == "includeBuild" && c.uses.settings && (receiver == "" || receiver == "settings"):
		// The build takes the directory whole and gives no path back.
		return namesCheckout(c.build[opener+1:closer], c.literals) && c.lose(at)
	case otherwise.MatchString(called) && receiver != "" && !holdsText(head[from:at]):
		return c.escapes(from, closer+1)
	case storesValue.MatchString(called) && identifier.MatchString(receiver) && c.local(receiver):
		return c.nameEscapes(receiver, 0, len(c.build), false)
	case storesValue.MatchString(called) && strings.HasSuffix(receiver, "directories"):
		return false
	case keepsPath.MatchString(called) && !c.dropped(from, closer+1):
		return c.reads(at) || c.escapes(from, closer+1)
	case takesPath.MatchString(called):
		return !unreadCall.MatchString(called) && c.reads(at)
	case makesPath.MatchString(text):
		return c.makes(from, opener+1, closer, joinsArguments.MatchString(text))
	case holdsValue.MatchString(called) && receiver == "":
		return c.escapes(from, closer+1)
	}
	return c.lose(at)
}

// dropped reports whether the call from start to end is a statement of its
// own in a block that gives nothing back.
func (c *chains) dropped(start, end int) bool {
	opener := enclosingOpener(c.literals, start)
	_, text := c.before(start, opener)
	if memberName.MatchString(c.build[end:]) || strings.TrimSpace(text) != "" {
		return false
	}
	if opener < 0 {
		return true
	}
	head := strings.TrimRight(c.code[:opener], " \t")
	if strings.HasSuffix(head, ")") {
		head = strings.TrimRight(head[:max(0, openerOf(head[:len(head)-1]))], " \t")
	}
	return c.code[opener] == '{' && !givesBlock.MatchString(lastWord.FindString(head))
}

// makes follows the path that the call from start to closer gives back. One
// that joins its arguments names a path below the first, so only an entry with
// all of them vouches for it.
func (c *chains) makes(start, arguments, closer int, joins bool) bool {
	if list := c.build[arguments:closer]; joins && len(splitArguments(list)) > 1 && !names(c.vouched, strings.TrimSpace(list)) {
		if from, to := c.widen(start, closer+1); from == start && to == closer+1 && !slices.Contains(c.marks, [2]int{from, to}) {
			return c.lose(start)
		}
	}
	return c.escapes(start, closer+1)
}

// functionBody is a function the build declares: where its parameter list
// opens and where its body starts and ends, -1 when that is not found.
type functionBody struct {
	opener, start, end int
	params             []string
}

// functionBodies returns the functions called one of called, or every one.
func (c *chains) functionBodies(called ...string) []functionBody {
	if len(called) == 0 {
		for _, m := range functionNames.FindAllStringSubmatch(c.code, -1) {
			called = append(called, m[1])
		}
		slices.Sort(called)
		called = slices.Compact(called)
	}
	var out []functionBody
	for _, name := range called {
		for _, d := range c.literals.helperDeclarations(name) {
			f := functionBody{opener: d[1] - 1, start: -1, end: -1}
			if size := closerOf(c.build[d[1]:]); size >= 0 {
				f.params = helperParams(c.build[d[1] : d[1]+size])
				rest := d[1] + size + 1
				if m := helperReturn.FindStringSubmatchIndex(c.build[rest:]); m != nil {
					f.start = rest + m[3]
					if c.build[f.start-1] != '{' {
						f.end = expressionEnd(c.build, f.start)
					} else if size := closerOf(c.build[f.start:]); size >= 0 {
						f.end = f.start + size
					}
				}
			}
			out = append(out, f)
		}
	}
	return out
}

var functionNames = regexp.MustCompile(`\bfun\s+(?:<[^>]*>\s*)?(?:[\w.<>?]+\.)?([A-Za-z_]\w*)\s*\(`)

// passed follows the value into the functions called name, as the parameter at
// index, or as each one when that is not the one it is passed to for certain.
// What they give back is followed from their bodies.
func (c *chains) passed(name string, opener, index int) bool {
	bodies := c.functionBodies(name)
	for _, f := range bodies {
		if f.opener == opener || f.end < 0 {
			return c.lose(opener)
		}
		params := f.params
		if list := c.build[f.opener+1 : f.opener+1+max(0, closerOf(c.build[f.opener+1:]))]; len(bodies) == 1 && index >= 0 && index < len(params) &&
			len(splitArguments(strings.TrimRight(list, " \t\r\n,"))) == len(params) && !strings.Contains(list, "vararg") {
			params = params[index : index+1]
		}
		for _, param := range params {
			if c.nameEscapes(param, f.opener+1, f.end, false) {
				return true
			}
		}
	}
	return false
}

// nameEscapes reports whether name, which holds the value between from and to,
// has a use there that may build a path. Under function it is a function that
// gives the value back.
func (c *chains) nameEscapes(name string, from, to int, function bool) bool {
	step := chainStep{from, to, name, function}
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
		l := literalAt(c.literals, start)
		if whole, ok := spanAt(c.literals.quoted().outer, start); ok {
			if _, text := spanAt(c.literals.quoted().words, start); text && c.build[start-1] != '$' {
				continue
			}
			if l < 0 || !slices.Equal(c.literals.spans[l], whole[:]) {
				return c.lose(start) // a string inside a template
			}
		}
		if l >= 0 {
			if c.templateEscapes(name, start, c.literals.spans[l], function) {
				return true
			}
			continue
		}
		before, after := c.code[max(0, start-64):start], c.code[end:]
		if strings.HasSuffix(strings.TrimRight(before, " \t`"), "::") || strings.HasSuffix(before, "`") {
			return c.lose(start)
		}
		if strings.HasSuffix(before, "@") || strings.HasPrefix(after, "@") || declaredHere.MatchString(before) {
			continue
		}
		called := strings.HasPrefix(strings.TrimLeft(after, " \t"), "(")
		if function {
			if !called || slices.ContainsFunc(c.functionBodies(name), func(f functionBody) bool { return start < f.opener && f.opener < end+4 }) {
				continue
			}
			open := end + leading(after, " \t")
			size := closerOf(c.build[open+1:])
			if size < 0 {
				return c.lose(start)
			}
			end = open + 1 + size + 1
		} else {
			if boundAfter.MatchString(after) || loopedBefore.MatchString(before) && loopedAfter.MatchString(after) {
				continue
			}
			if called {
				if c.declares(name) {
					continue
				}
				return c.lose(start)
			}
			if strings.HasPrefix(after, "[") {
				if size := closerOf(c.build[end+1:]); size >= 0 && storedAt.MatchString(c.code[end+1+size+1:]) {
					continue
				}
			}
		}
		at := calledOn(c.build, start, c.literals)
		if at < 0 {
			return c.lose(start)
		}
		if c.escapes(at, end) {
			return true
		}
	}
	return false
}

var (
	// templateMembers are the members of a name in a template, all of it.
	templateMembers = regexp.MustCompile(`^\s*((?:\??\.\s*[A-Za-z_]\w*(?:\(\s*\))?)*)\s*$`)
	// partBefore and partAfter are the text around a template that joins none
	// to it: a space, a quote or a mark that ends a word.
	partBefore = regexp.MustCompile(`[\s="'(\[:,;]$`)
	partAfter  = regexp.MustCompile(`^(?:[\s"',;:)\]]|\.(?:[\s"']|$))`)
	// message is text beside the template with a space in it: words about a
	// path, not a path.
	message        = regexp.MustCompile(`\w\s|\s\w`)
	templateMember = regexp.MustCompile(`[A-Za-z_]\w*`)
)

// templateEscapes reports whether the string that spans literal may build a
// path from name, used in it at at. "$name" alone, or as a word of the text,
// is the same path in a string, which is followed like the path.
func (c *chains) templateEscapes(name string, at int, literal []int, function bool) bool {
	start, end := at-1, at+len(name)
	if c.build[start] != '$' {
		open := -1
		for i := literal[0]; i < at; {
			if !strings.HasPrefix(c.build[i:], "${") {
				i++
				continue
			}
			size := closerOf(c.build[i+2 : literal[1]])
			if size < 0 || i+2+size >= at {
				open = i
				break
			}
			i += 2 + size + 1
		}
		if open < 0 {
			return false // the word is text
		}
		size := closerOf(c.build[open+2 : literal[1]])
		if size < 0 || function || strings.TrimSpace(c.build[open+2:at]) != "" {
			return c.lose(at)
		}
		m := templateMembers.FindStringSubmatch(c.build[end : open+2+size])
		if m == nil {
			return c.lose(at)
		}
		for _, member := range templateMember.FindAllString(m[1], -1) {
			if endsPath.MatchString(member) {
				return false
			}
			if !samePath.MatchString(member) {
				return c.lose(at)
			}
		}
		start, end = open, open+2+size+1
	} else if function {
		return false
	}
	return c.partEscapes(start, end, literal)
}

// partEscapes is escapes for the template from start to end of the string that
// spans literal. It stands for the path only when no text is joined to it.
func (c *chains) partEscapes(start, end int, literal []int) bool {
	before, after := c.build[literal[0]:start], c.build[end:literal[1]]
	if !partBefore.MatchString(before) || !partAfter.MatchString(after) {
		return c.lose(start)
	}
	if message.MatchString(before) || message.MatchString(after) {
		return false
	}
	return c.escapes(literal[0], literal[1])
}

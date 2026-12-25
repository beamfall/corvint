package shell

import (
	"bytes"
	"regexp"
	"slices"
	"strings"
)

// command is one simple command: its raw words, quoting kept, with a
// redirection operator kept as the redirect marker before its target.
// inFunction reports a command inside a function body; substituted, one
// inside a command or process substitution. block identifies the innermost
// function body, brace group, subshell or compound-command arm (an if, elif or
// else branch, a loop body, a case arm) holding the command: 0 is the file's
// top level and -1 a substitution's own commands, so two commands with one
// block id >= 0 run in that order in one straight-line list. lead and trail
// are the operators before and after it ("" at a list's start or end, "\n",
// ";", ";;", "&&", "||", "|", "&", "(" or ")"). appends reports that a kept
// redirect marker may be an output operator (`>>`, `>&`), and errors that an
// output operator names descriptor 2.
type command struct {
	words       []string
	inFunction  bool
	substituted bool
	block       int
	lead, trail string
	appends     bool
	errors      bool
	// piped reports a command that reads a pipe. here and outputs hold the indexes
	// in words of the operands of `<<<`, and of `>>`, `>&` and their kin. numbered
	// reports a reading redirection of a descriptor other than 0, or from one.
	piped    bool
	here     []int
	outputs  []int
	numbered bool
}

// document is one here-document body and the index of the command that reads
// it, or -1. expands marks an unquoted delimiter (AFP-V0-780).
type document struct {
	text    string
	expands bool
	owner   int
}

// script is what one lexing pass over a file yields: its commands in source
// order, its heredoc bodies, which are data rather than commands, and the
// functions it defines, each mapped to the number of commands before its
// first definition. definitions counts each name's definitions, and bodies
// holds the brace body of a name's first definition (TSP-V0-004). cases and
// arithmetic count the `case` statements and `((` arithmetic commands, which
// the lexer folds away without a command of their own (a case header and its
// patterns are dropped, an arithmetic command reads as nested subshells), so
// the name-listing gate can refuse them (AFP-V0-9961).
type script struct {
	commands    []command
	data        []string
	documents   []document
	functions   map[string]int
	definitions map[string]int
	bodies      map[string]body
	blocks      int
	naming      string
	cases       int
	arithmetic  int
	// incomplete reports a here-document that no delimiter line ended: one
	// that reached the end of the text, one cut by the `)` closing its
	// command substitution, or one whose operator line never ended. Shells
	// disagree on such a body (bash ends an empty-delimited body inside `$(`
	// at the `)`; dash refuses the file). It also reports a shift that may
	// open a here-document, a delimiter whose spelling is uncertain and a
	// bracket or brace that nothing closes. A file holding any of these is
	// held as a dynamic source (AFP-V0-9971).
	incomplete bool
	// splitANSI reports a `$'...'` with an escaped quote and an operator after
	// it. A shell without that quoting, such as dash, ends the string at the
	// escaped quote and runs what follows (NSA-V0-827).
	splitANSI bool
	// work counts the bytes read, read again and copied (AFP-V0-9971).
	work int
}

// body is a function's brace body: its block id and the block id holding
// the definition.
type body struct {
	block, parent int
}

// define records a function's first definition.
func (s *script) define(name string) {
	if _, seen := s.functions[name]; !seen {
		s.functions[name] = len(s.commands)
	}
	s.definitions[name]++
	s.naming = name
}

// redirect marks a redirection operator; the word after it is its target.
// writeRedirect marks one that only truncates and writes its target (`>`,
// `>|`), whose target no dirty path can reach (NSA-V0-016); every other
// operator, appending and `<>` included, keeps the read marker.
const (
	redirect      = "\x00redirect"
	writeRedirect = "\x00write"
)

// plainWords drops redirections and their targets.
func plainWords(words []string) []string {
	plain := make([]string, 0, len(words))
	for index := 0; index < len(words); index++ {
		if words[index] == redirect || words[index] == writeRedirect {
			index++
			continue
		}
		plain = append(plain, words[index])
	}
	return plain
}

func newScript() script {
	return script{functions: map[string]int{}, definitions: map[string]int{}, bodies: map[string]body{}}
}

// parse lexes shell text into commands. It is a deliberately small lexer:
// quoting, comments, line continuations, heredocs, command and process
// substitutions, subshells, brace groups and function bodies are recognised,
// and anything else is kept as word text. A misreading can add or drop an
// edge in either direction only for constructs it does not model.
//
// A bracket that nothing closes is only known at the end of the text. The
// first one ends the reading, and the text is read once more with every such
// opening taken as plain text, so unclosed nesting costs two readings and not
// one for each level. The script is then incomplete (AFP-V0-9971).
func parse(text string) script {
	out, stopped := read(text, false)
	if stopped {
		first := out.work
		out, _ = read(text, true)
		out.incomplete = true
		out.work += first
	}
	return out
}

// read lexes text once and reports whether it stopped early.
func read(text string, flat bool) (script, bool) {
	out := newScript()
	meter := &meter{limit: workPerByte*len(text) + workFloor, flat: flat}
	lexer := &lexer{src: []byte(text), out: &out, meter: meter}
	lexer.parse(0, false, false)
	out.work = meter.work
	return out, meter.stopped
}

// workPerByte and workFloor bound one reading of a text by its size, and
// maxNesting the constructs open at once. The 5,791 real scripts measured
// needed under a tenth of the first; a text that passes a bound holds.
const (
	workPerByte = 64
	workFloor   = 4096
	maxNesting  = 1000
)

// meter is the cost of one reading, shared by the lexers of its inner texts.
type meter struct {
	work, limit, nesting int
	// flat takes every bracket enclosed would read as plain text.
	flat bool
	// stopped ends the reading: every loop over the text checks it.
	stopped bool
}

type lexer struct {
	src   []byte
	pos   int
	out   *script
	meter *meter
	// depth counts the arithmetic expansions being read, bounding how often
	// one text is read again as a command substitution.
	depth int
	// commands holds the offsets of the `$((` openings read as arithmetic
	// once and found to be command substitutions.
	commands map[int]bool
	// body marks here-document text, where no quote character quotes.
	body bool
	// textual marks an arithmetic expression or a subscript, where a single
	// quote may be text.
	textual bool
}

// inner returns a lexer for text taken out of the source.
func (l *lexer) inner(text string) *lexer {
	l.charge(len(text))
	return &lexer{src: []byte(text), out: l.out, meter: l.meter, depth: l.depth}
}

// charge adds n bytes of work and stops the reading past its limit.
func (l *lexer) charge(n int) {
	l.meter.work += n
	if l.meter.work > l.meter.limit {
		l.stop()
	}
}

// stop ends the reading and holds the file.
func (l *lexer) stop() {
	l.meter.stopped = true
	l.out.incomplete = true
}

// enter opens one more nested construct; the caller defers leave.
func (l *lexer) enter() {
	l.meter.nesting++
	if l.meter.nesting > maxNesting {
		l.stop()
	}
}

func (l *lexer) leave() { l.meter.nesting-- }

// more reports text left to read, and charges the step that reads it.
func (l *lexer) more() bool {
	l.charge(1)
	return l.pos < len(l.src) && !l.meter.stopped
}

// skip moves to the offset end.
func (l *lexer) skip(end int) {
	l.charge(end - l.pos)
	l.pos = end
}

// text returns the source from start to pos without its line continuations,
// or nothing once the reading stopped: each construct still open asks for its
// own text while it ends.
func (l *lexer) text(start int) string {
	if l.meter.stopped {
		return ""
	}
	l.charge(l.pos - start)
	return joinedLines(string(l.src[start:l.pos]))
}

// at reports whether the source continues with prefix.
func (l *lexer) at(prefix string) bool {
	return bytes.HasPrefix(l.src[l.pos:], []byte(prefix))
}

type heredoc struct {
	delimiter string
	dash      bool
	// expands reports an unquoted delimiter, whose body's command
	// substitutions run.
	expands bool
	// owner is the index of the command that holds the operator, or -1.
	owner int
}

// frame is one open construct: a function body or brace group, a subshell
// (paren) or a compound command (keyword), with its block id. A frame inside
// a function or an arithmetic one is one as well.
type frame struct {
	function, paren, keyword, arithmetic bool
	id                                   int
}

// parse reads commands until EOF or, when closer is ')', the parenthesis that
// closes the substitution it was called for, leaving pos past it.
func (l *lexer) parse(closer byte, inherited, substituted bool) {
	l.enter()
	defer l.leave()
	defer func(body, textual bool) { l.body, l.textual = body, textual }(l.body, l.textual)
	l.body, l.textual = false, false
	var (
		words       []string
		start       = -1
		pending     []heredoc
		stack       []frame
		pendingFunc bool
		// cases counts open case statements; pattern is set while a case
		// pattern list, whose words and `|` are not commands, is being read.
		cases   int
		pattern bool
	)
	block := func() int {
		if substituted {
			return -1
		}
		if len(stack) == 0 {
			return 0
		}
		return stack[len(stack)-1].id
	}
	push := func(entry frame) {
		l.out.blocks++
		entry.id = l.out.blocks
		if name := l.out.naming; entry.function && name != "" {
			if _, seen := l.out.bodies[name]; !seen {
				l.out.bodies[name] = body{block: entry.id, parent: block()}
			}
		}
		l.out.naming = ""
		if len(stack) > 0 {
			top := stack[len(stack)-1]
			entry.function = entry.function || top.function
			entry.arithmetic = entry.arithmetic || top.arithmetic
		}
		stack = append(stack, entry)
	}
	// arm starts a compound command's next arm, a new block.
	arm := func() {
		if len(stack) > 0 && stack[len(stack)-1].keyword {
			l.out.blocks++
			stack[len(stack)-1].id = l.out.blocks
			return
		}
		push(frame{keyword: true})
	}
	popKeyword := func() {
		if len(stack) > 0 && stack[len(stack)-1].keyword {
			stack = stack[:len(stack)-1]
		}
	}
	var lead, trail string
	appends, errors := false, false
	var here, outputs []int
	numbered, piped := false, false
	inFunction := func() bool {
		return inherited || len(stack) > 0 && stack[len(stack)-1].function
	}
	pop := func() {
		if len(stack) > 0 {
			stack = stack[:len(stack)-1]
		}
	}
	var endCommand func()
	endWord := func() {
		if start < 0 {
			return
		}
		word := l.text(start)
		start = -1
		switch {
		case cases > 0 && len(words) == 0 && word == "esac":
			cases--
			pattern = false
			popKeyword()
		case pattern:
		case len(words) == 2 && words[0] == "case" && word == "in":
			words = nil
			cases++
			l.out.cases++
			pattern = true
			push(frame{keyword: true})
		case len(words) == 0 && word == "{":
			push(frame{function: pendingFunc})
			pendingFunc = false
		case len(words) == 0 && word == "}":
			pop()
		case word == "{" && len(words) != 0 && len(words) <= 2 && words[0] == "coproc":
			// `coproc { ...; }` and `coproc NAME { ...; }`.
			words = nil
			push(frame{})
		case word == "{" && len(words) != 0 && !slices.ContainsFunc(words, func(word string) bool { return !testLeaders[word] }):
			// `! { ...; }` and `if { ...; }`: a group follows the reserved words.
			endCommand()
			push(frame{})
		case len(words) == 2 && words[0] == "coproc" && compoundWords[word]:
			// `coproc NAME while ...`: only a compound command takes a name.
			words = []string{word}
		case word == "{" && len(words) == 2 && words[0] == "function":
			l.out.define(words[1])
			words = nil
			push(frame{function: true})
			pendingFunc = false
		default:
			words = append(words, word)
		}
	}
	endCommand = func() {
		endWord()
		if len(words) == 0 {
			// An operator after a compound command's closing `}`, `)` or
			// `esac` ends no simple command, but it still joins the
			// compound to the next one (`{ :; } || tmp=...`), so it is the
			// next command's lead. Only an operator that makes the next
			// command conditional or a subshell replaces the lead, so the
			// lead never loses a refusal it had.
			switch trail {
			case "&&", "||", "|", "&":
				lead = trail
			}
			return
		}
		if words[0] == "function" {
			if len(words) > 1 {
				l.out.define(words[1])
			}
			pendingFunc = true
		} else {
			switch words[0] {
			case "then", "else", "elif", "do":
				arm()
			}
			l.out.commands = append(l.out.commands, command{words: words, inFunction: inFunction(), substituted: substituted, block: block(), lead: lead, trail: trail, appends: appends, errors: errors, piped: piped, here: here, outputs: outputs, numbered: numbered})
			appends, errors, piped, here, outputs, numbered = false, false, false, nil, nil, false
			for index := len(pending) - 1; index >= 0 && pending[index].owner < 0; index-- {
				pending[index].owner = len(l.out.commands) - 1
			}
			lead = trail
			switch words[0] {
			case "if", "while", "until", "for", "select":
				push(frame{keyword: true})
			case "fi", "done":
				popKeyword()
			}
		}
		words = nil
	}
	// endAt ends a command at the operator op.
	endAt := func(op string) {
		trail = op
		endCommand()
		trail = ""
	}
	begin := func() {
		if start < 0 {
			start = l.pos
		}
	}
	arithmetic := func() bool {
		return len(stack) > 0 && stack[len(stack)-1].arithmetic
	}
	// textual reports a place where a single quote may be text: a `((`
	// command, or a subscript outside an assignment.
	textual := func() bool {
		return arithmetic() || start >= 0 && l.indexed(start) && openSubscript(l.text(start))
	}
	for l.more() {
		c := l.src[l.pos]
		if strings.IndexByte("<>&|;($", c) >= 0 {
			l.joinOperator()
		}
		if pattern && (c == '|' || c == '(' || c == ')') {
			endWord()
			if c == ')' {
				words = nil
				pattern = false
				arm()
			}
			l.pos++
			continue
		}
		// Inside [[ ]], `|`, `&`, `<` and `>` belong to the conditional
		// expression (a `=~` regex, a `||` or `&&` between tests), not to the
		// command list, whether the test opens the command or follows a
		// control word such as `if`, `while` or `!` in it; a `[[` that is an
		// argument opens no test (openTest, AFP-V0-3145). An operator right
		// after `]]` follows the test. A process substitution is one there too.
		process := (c == '<' || c == '>') && l.peek(1) == '('
		if strings.IndexByte("()|&<>", c) >= 0 && !process && l.openTest(words) && !l.closesTest(start) {
			if l.at("<<") || (l.pos == 0 || l.src[l.pos-1] != c) && foreignTest.Match(l.src[l.pos:min(l.pos+128, len(l.src))]) {
				// No test holds this operator, so where the test ends is unsure.
				// A shell without `[[` reads a list of commands here (NSA-V0-827).
				l.out.incomplete = true
			}
			begin()
			l.pos++
			continue
		}
		switch {
		case c == '\n':
			endAt("\n")
			l.pos++
			for _, body := range pending {
				if l.heredoc(body, inFunction(), substituted && closer == ')') {
					// The substitution closed inside this body: the
					// later bodies of the line were never read.
					l.out.incomplete = true
					break
				}
			}
			pending = nil
		case c == ' ' || c == '\t':
			// Only space and tab are blanks. A carriage return is word text
			// in bash, dash, zsh and POSIX sh, so `a\r#` is one word and its
			// `#` starts no comment that could hide what follows
			// (AFP-V0-9970).
			endWord()
			l.pos++
		case c == '#' && start < 0:
			l.comment()
		case c == '\\':
			// A line continuation joins the words around it.
			if l.pos+1 < len(l.src) && l.src[l.pos+1] == '\n' {
				l.pos += 2
				continue
			}
			if l.pos+1 == len(l.src) {
				// bash 3.2 drops a backslash that ends the text; later shells
				// keep it as part of the word (NSA-V0-827).
				l.out.incomplete = true
			}
			begin()
			l.pos = min(l.pos+2, len(l.src))
		case c == '\'':
			begin()
			l.textual = textual()
			l.singleQuoted()
			l.textual = false
		case c == '"':
			begin()
			l.doubleQuoted(inFunction())
		case c == '`':
			begin()
			l.backtick(inFunction())
		case c == '$':
			begin()
			from, braced := l.pos, l.peek(1) == '{'
			l.textual = textual()
			l.dollar(inFunction())
			l.textual = false
			if braced && !pattern && l.assignmentPosition(words) && !assignment.MatchString(l.text(start)) && sourcing(l.text(from), true) {
				l.out.incomplete = true
			}
		case c == ';' && cases > 0 && (l.peek(1) == ';' || l.peek(1) == '&'):
			endAt(";;")
			arm()
			l.pos += 2
			if l.peek(0) == '&' {
				l.pos++
			}
			pattern = true
		case c == ';' || c == '&' || c == '|':
			op := string(c)
			if (c == '&' || c == '|') && l.peek(1) == c {
				op += op
			}
			endAt(op)
			// `|&` pipes standard error too.
			piped = op == "|" || op == "&" && piped && l.pos > 0 && l.src[l.pos-1] == '|'
			// Past the whole operator: a second `&` or `|` read again
			// would end an empty command and turn the next command's
			// `&&` or `||` lead into `&` or `|`.
			l.pos += len(op)
		case process:
			begin()
			l.pos += 2
			before := len(l.out.commands)
			l.parse(')', inFunction(), true)
			if len(l.out.commands) == before {
				// bash drops an empty one, so the word after it, or joined
				// to it, may be the command.
				l.out.incomplete = true
			}
		case l.at("<<<"):
			if start >= 0 && descriptor(l.text(start)) {
				numbered = numbered || l.text(start) != "0"
				start = -1
			}
			endWord()
			l.pos += 3
			words = append(words, redirect)
			here = append(here, len(words))
		case c == '<' && l.peek(1) == '<':
			if arithmetic() {
				// Adjacent subshells and arithmetic share this opening.
				// Keep parsing commands and hold either interpretation.
				l.out.incomplete = true
				begin()
				l.pos += 2
				continue
			}
			if start >= 0 && openSubscript(l.text(start)) {
				// bash reads `name[1<<2]=` as one word in command position
				// and a here-document elsewhere. Hold both readings.
				l.out.incomplete = true
				l.pos += 2
				continue
			}
			endWord()
			l.charge(len(words))
			if cmd, _ := commandWord(words); cmd == "let" {
				// A bare << after let may redirect the builtin. A quoted
				// shift was already consumed as part of its argument.
				l.out.incomplete = true
			}
			l.pos += 2
			if body, ok := l.heredocOperator(); ok {
				pending = append(pending, body)
			}
		case c == '<' || c == '>':
			errors = errors || c == '>' && start >= 0 && l.text(start) == "2"
			if start >= 0 && descriptor(l.text(start)) {
				numbered = numbered || c == '<' && l.text(start) != "0"
				start = -1
			}
			endWord()
			operator := l.pos
			for l.pos < len(l.src) && strings.IndexByte("<>&|", l.src[l.pos]) >= 0 {
				l.pos++
			}
			if op := string(l.src[operator:l.pos]); op == ">" || op == ">|" {
				words = append(words, writeRedirect)
			} else {
				words = append(words, redirect)
				appends = appends || strings.Contains(op, ">")
				numbered = numbered || op == "<&"
				if op[0] != '<' {
					outputs = append(outputs, len(words))
				}
			}
		case c == '[' && start >= 0 && !pattern && l.nameSince(start) && l.assignmentPosition(words):
			// bash reads a subscript whole, its blanks and operators included.
			// A shell that opens none here ends a command at a newline.
			if text, ok := l.enclosed(subscript, inFunction()); !ok || strings.Contains(text, "<<") || strings.Contains(text, "\n") {
				l.out.incomplete = true
			}
			// An assignment that the word pattern does not match would hide
			// the command after it.
			l.pos = l.skipContinuations(l.pos)
			if (l.peek(0) == '=' || l.peek(0) == '+') && !assignment.MatchString(l.text(start)+"=") {
				l.out.incomplete = true
			}
		case c == '(':
			if start >= 0 && l.src[l.wordEnd(start)] == '=' {
				if text, ok := l.enclosed(array, inFunction()); !ok || strings.Contains(text, "<<") {
					l.out.incomplete = true
				}
				continue
			}
			if l.peek(1) == '(' {
				l.out.arithmetic++
			}
			endWord()
			if l.functionParens(words) {
				words = nil
				pendingFunc = true
				continue
			}
			endAt("(")
			push(frame{paren: true, arithmetic: l.peek(1) == '('})
			l.pos++
		case c == ')':
			endAt(")")
			l.pos++
			if len(stack) > 0 && stack[len(stack)-1].paren {
				pop()
				continue
			}
			if closer == ')' {
				if len(pending) != 0 {
					// `$(cat <<EOF)`: the body follows the closing line,
					// where shells disagree on how to read it.
					l.out.incomplete = true
				}
				return
			}
		default:
			begin()
			l.pos++
		}
	}
	endCommand()
	if len(pending) != 0 {
		// An operator on the last line, or one inside a substitution
		// that closed on its own line, has no body read.
		l.out.incomplete = true
	}
	if closer != 0 {
		// No `)` closed the substitution, so bash refuses it and reads on
		// from a line this reading took as part of it.
		l.out.incomplete = true
	}
}

func (l *lexer) peek(offset int) byte {
	if l.pos+offset < len(l.src) {
		return l.src[l.pos+offset]
	}
	return 0
}

// foreignTest matches an operator that no `[[` test of bash holds: a lone `&`, or
// one before the name of a command that sources or runs text, with an operand.
var foreignTest = regexp.MustCompile(`^(?:&(?:[^&]|$)|(?:&&|\|\|?|\()[ \t]*["'\\]?(?:\.|source|eval|trap|command|builtin|exec|env|(?:[^ \t"'()|&;]*/)?(?:ba|da|k|z)?sh)["']?[ \t]+[^ \t=!<>\]&|)-])`)

// compoundWords open a compound command that is no group.
var compoundWords = map[string]bool{"if": true, "while": true, "until": true, "for": true, "case": true, "select": true, "[[": true}

// descriptor reports the number before a redirection operator, or nothing.
func descriptor(word string) bool { return strings.Trim(word, "0123456789") == "" }

// functionParens consumes the `()` of a function definition `name ()` or
// `function name ()` and reports whether it did.
func (l *lexer) functionParens(words []string) bool {
	if !(len(words) == 1 && name(words[0])) && !(len(words) == 2 && words[0] == "function") {
		return false
	}
	next := l.pos + 1
	for next < len(l.src) && (l.src[next] == ' ' || l.src[next] == '\t') {
		next++
	}
	if next >= len(l.src) || l.src[next] != ')' {
		return false
	}
	l.out.define(words[len(words)-1])
	l.pos = next + 1
	return true
}

func name(word string) bool {
	if word == "" {
		return false
	}
	for _, c := range word {
		if !(c == '_' || c == '-' || c == ':' || c == '.' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

func (l *lexer) singleQuoted() {
	from := l.pos + 1
	end := bytes.IndexByte(l.src[from:], '\'')
	if end < 0 {
		l.skip(len(l.src))
		return
	}
	l.skip(from + end + 1)
	l.holdText(from)
}

// holdText holds the file when the quoted text from from to pos could run a
// command, or end the construct around it, where its quote is text instead.
func (l *lexer) holdText(from int) {
	if l.textual && bytes.ContainsAny(l.src[from:l.pos], "$`\\\"()[]{}") {
		l.out.incomplete = true
	}
}

// comment moves to the end of the line.
func (l *lexer) comment() {
	end := bytes.IndexByte(l.src[l.pos:], '\n')
	if end < 0 {
		l.skip(len(l.src))
		return
	}
	l.skip(l.pos + end)
}

func (l *lexer) doubleQuoted(inFunction bool) {
	l.pos++
	for l.more() {
		switch l.src[l.pos] {
		case '\\':
			l.pos = min(l.pos+2, len(l.src))
		case '"':
			l.pos++
			return
		case '$':
			l.quotedDollar(inFunction)
		case '`':
			l.backtick(inFunction)
		default:
			l.pos++
		}
	}
}

// quotedDollar lexes one `$` inside double quotes, where `$'` and `$"` open
// no string.
func (l *lexer) quotedDollar(inFunction bool) {
	l.joinOperator()
	switch l.peek(1) {
	case '\'', '"':
		l.pos++
	case '{':
		l.parameter(true, inFunction)
	default:
		l.dollar(inFunction)
	}
}

// backtick lexes a backquoted command substitution as commands of its own.
func (l *lexer) backtick(inFunction bool) {
	end := l.pos + 1
	for end < len(l.src) && l.src[end] != '`' {
		if l.src[end] == '\\' {
			end++
		}
		end++
	}
	end = min(end, len(l.src))
	sub := l.inner(strings.ReplaceAll(string(l.src[l.pos+1:end]), "\\`", "`"))
	sub.parse(0, inFunction, true)
	l.skip(min(end+1, len(l.src)))
}

// maxArithmeticDepth bounds nested `$((` expansions. A deeper one is read once,
// as a command substitution, and holds the file.
const maxArithmeticDepth = 8

// dollar lexes one `$` expansion: a command substitution is lexed as commands
// of its own, and so are those inside an arithmetic or parameter expansion.
func (l *lexer) dollar(inFunction bool) {
	l.joinOperator()
	switch {
	case l.at("$(("):
		l.depth++
		if !l.arithmetic(inFunction) {
			l.pos += 2
			l.parse(')', inFunction, true)
		}
		l.depth--
	case l.peek(1) == '(':
		l.pos += 2
		l.parse(')', inFunction, true)
	case l.peek(1) == '[':
		// The old arithmetic form. A shell without it reads the text as a
		// word, where `<<` opens a here-document and a quote opens a string.
		start := l.pos
		l.pos++
		if text, ok := l.enclosed(subscript, inFunction); !ok || strings.Contains(text, "<<") || strings.ContainsAny(text, "'\"\n") {
			l.out.incomplete = true
			l.pos = max(l.pos, start+1)
		}
	case l.peek(1) == '{':
		l.parameter(false, inFunction)
	case l.peek(1) == '$':
		l.pos += 2
	case l.peek(1) == '\'':
		from := l.pos + 2
		end := from
		for ; end < len(l.src) && l.src[end] != '\''; end++ {
			if l.src[end] == '\\' {
				end++
			}
		}
		if text := l.src[from:min(end, len(l.src))]; !l.body {
			if at := bytes.Index(text, []byte("\\'")); at >= 0 && bytes.ContainsAny(text[at:], "\n;|&(`$") {
				l.out.splitANSI = true
			}
		}
		l.skip(min(end+1, len(l.src)))
		l.holdText(min(from, l.pos))
	default:
		l.pos++
	}
}

// sourceWord matches a source command that word splitting can make out of an
// expansion's operand, and sourceName one that is the whole operand.
var (
	sourceWord = regexp.MustCompile(`[-=+/?\s](\.|source)\s`)
	sourceName = regexp.MustCompile(`[-=+/?\s](\.|source)$`)
)

// sourcing reports whether the unquoted parameter expansion text may run a
// source command, as `${x:-. ./a.sh}` does in command position. Quotes are
// removed and nested expansions taken as empty. command marks an expansion
// that starts a command, which can also be the source command's name alone.
func sourcing(text string, command bool) bool {
	value, _, _, certain := quoteRemoved(text, false)
	value = expansion.ReplaceAllString(strings.TrimSuffix(strings.TrimPrefix(value, "${"), "}"), "")
	return !certain || sourceWord.MatchString(value) || command && sourceName.MatchString(value)
}

// parameter reads a `${` expansion, inside double quotes when quoted.
func (l *lexer) parameter(quoted, inFunction bool) {
	l.pos++
	// A quote is one for certain in a pattern, and in the word of a default
	// that nothing quotes. Elsewhere a shell may read it as text.
	context := quotedBraces
	switch l.operator() {
	case '#', '%', '/':
		if !l.body {
			context = braces
		}
	case '-', '=', '+', '?':
		if !quoted {
			context = braces
		}
	}
	// `${ command; }` and `${| command; }` run commands in recent shells.
	if first := l.skipContinuations(l.pos + 1); first < len(l.src) && strings.IndexByte(" \t\n|(", l.src[first]) >= 0 {
		l.out.incomplete = true
	}
	if text, ok := l.enclosed(context, inFunction); !ok || !quoted && sourcing(text, false) {
		l.out.incomplete = true
	}
}

// operator returns the operator of the `${` expansion whose brace is at pos,
// without the colon of a default, or 0 when it is not certain which one it is.
func (l *lexer) operator() byte {
	at := l.pos
	next := func() byte {
		l.charge(1)
		if at = l.skipContinuations(at + 1); at < len(l.src) {
			return l.src[at]
		}
		return 0
	}
	c := next()
	if c == '!' {
		c = next()
	}
	first := at
	if c == '@' || c == '*' {
		c = next()
	} else {
		for c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			c = next()
		}
	}
	if at == first {
		return 0
	}
	if c == '[' {
		for depth := 1; depth > 0; {
			switch c = next(); c {
			case '[':
				depth++
			case ']':
				depth--
			case 0, '\'', '"', '\\', '`', '(', '{', '}':
				return 0
			}
		}
		c = next()
	}
	if c == ':' {
		if c = next(); strings.IndexByte("-=+?", c) < 0 {
			return ':'
		}
	}
	return c
}

// arithmetic reads a `$((` expansion and reports whether it is one. As in
// bash it is arithmetic only when its inner parenthesis closes right before
// the outer one; `$((cmd) )` is a command substitution that opens with a
// subshell, and arithmetic then leaves pos where it was. A shift inside a
// command substitution, and one in text that is not arithmetic, may be a
// here-document, so it holds the file; a shift in arithmetic opens nothing.
func (l *lexer) arithmetic(inFunction bool) bool {
	if l.meter.flat || l.commands[l.pos] {
		return false
	}
	if l.depth > maxArithmeticDepth {
		l.out.incomplete = true
		return false
	}
	start, before := l.pos, *l.out
	l.pos += 2
	expression, ok := l.enclosed(parentheses, inFunction)
	if closed := l.skipContinuations(l.pos); ok && closed < len(l.src) && l.src[closed] == ')' {
		l.pos = closed + 1
		if strings.Contains(expression, "<<") && strings.ContainsAny(expression, "'\n") {
			l.out.incomplete = true
		}
		return true
	}
	// The text is read again as commands, so drop what this reading recorded.
	before.incomplete = l.out.incomplete || !ok || strings.Contains(expression, "<<")
	*l.out = before
	l.pos = start
	if l.commands == nil {
		l.commands = map[int]bool{}
	}
	l.commands[start] = true
	return false
}

// enclosure is a bracketed text that enclosed reads, by the way bash reads
// what is inside it.
type enclosure int

const (
	// parentheses holds an arithmetic expression.
	parentheses enclosure = iota
	// subscript holds an array index or a `$[` expression.
	subscript
	// array holds the words of `name=(`, comments included.
	array
	// braces holds a parameter expansion.
	braces
	// quotedBraces holds one where a shell may read a single quote as text.
	quotedBraces
)

// enclosed reads from the opening bracket at pos past its match, following
// quotes and nested expansions as bash does, and returns the text between
// them with here-strings blanked. Commands substituted inside it are
// recorded. Without a match it stops the reading, or, in a flat one, returns
// false with pos past the opening bracket alone.
func (l *lexer) enclosed(context enclosure, inFunction bool) (string, bool) {
	open, close := byte('('), byte(')')
	switch context {
	case subscript:
		open, close = '[', ']'
	case braces, quotedBraces:
		// A brace inside a parameter expansion does not nest.
		open, close = 0, '}'
	}
	l.enter()
	defer l.leave()
	defer func(textual bool) { l.textual = textual }(l.textual)
	if context == parentheses || context == subscript {
		l.textual = true
	}
	start := l.pos
	l.pos++
	if l.meter.flat {
		return "", false
	}
	// opening marks the start of an array word.
	opening := true
	for depth := 1; l.more(); {
		c, starts := l.src[l.pos], opening
		opening = strings.IndexByte(" \t\n(", c) >= 0
		switch {
		case c == '\\':
			opening = starts && l.at("\\\n")
			l.pos = min(l.pos+2, len(l.src))
			continue
		case context == quotedBraces && (c == '\'' || c == '$' && l.peek(1) == '\''):
			// Read the quote as bash does, and hold the file when a shell
			// that reads it as text would end the expansion elsewhere.
			from := l.pos
			if c == '$' {
				l.dollar(inFunction)
			} else {
				l.singleQuoted()
			}
			if l.pos == len(l.src) || bytes.ContainsAny(l.src[from+1:l.pos], "}\"$`\\") {
				l.out.incomplete = true
			}
			continue
		case c == '\'':
			l.singleQuoted()
			continue
		case c == '"':
			l.doubleQuoted(inFunction)
			continue
		case c == '`':
			l.backtick(inFunction)
			continue
		case c == '$' && context == quotedBraces:
			l.quotedDollar(inFunction)
			continue
		case c == '$':
			l.dollar(inFunction)
			continue
		case context == array && c == '#' && starts:
			l.comment()
			continue
		case context == array && c == '[' && starts:
			// An element's own subscript, where `#` starts no comment.
			l.enclosed(subscript, inFunction)
			continue
		case context == array && strings.IndexByte("(;&|<>", c) >= 0:
			// No array word holds an operator: bash refuses the assignment
			// and reads on, a process substitution apart.
			l.out.incomplete = true
			if c == '(' {
				depth++
			}
		case context == subscript && (strings.IndexByte("\n;&|", c) >= 0 || (c == '<' || c == '>') && l.peek(1) == '('):
			// Where a shell reads no subscript, a command ends here.
			l.out.incomplete = true
		case c == open:
			depth++
		case c == close:
			depth--
		}
		l.pos++
		if depth == 0 {
			text := l.text(start + 1)
			return strings.ReplaceAll(strings.TrimSuffix(text, string(close)), "<<<", " "), true
		}
	}
	l.stop()
	return "", false
}

// skipContinuations returns the first offset at or after at that starts no
// backslash-newline.
func (l *lexer) skipContinuations(at int) int {
	from := at
	for at+1 < len(l.src) && l.src[at] == '\\' && l.src[at+1] == '\n' {
		at += 2
	}
	l.charge(at - from)
	return at
}

// joinOperator moves the backslash-newlines inside the operator or expansion
// opening at pos in front of it, since every shell removes them before it
// recognises a token: `<\` and `<` on the next line are the one operator
// `<<`. The source keeps its length, so no offset changes. No operator is
// longer than three bytes.
func (l *lexer) joinOperator() {
	for size := 1; size < 3 && l.pos+size < len(l.src); size++ {
		at := l.pos + size
		if next := l.skipContinuations(at); next != at {
			if next >= len(l.src) || strings.IndexByte("<>&|;()-[{'\"$", l.src[next]) < 0 {
				return
			}
			operator := string(l.src[l.pos:at])
			copy(l.src[l.pos:], l.src[at:next])
			l.skip(next - size)
			copy(l.src[l.pos:], operator)
		}
		if strings.IndexByte("<>&|;($", l.src[l.pos+size]) < 0 {
			return
		}
	}
}

// joinedLines removes the backslash-newlines of shell text. Inside single
// quotes, `$'...'` included, both bytes are text.
func joinedLines(text string) string {
	if !strings.Contains(text, "\\\n") {
		return text
	}
	var out strings.Builder
	var quote byte
	ansi, dollar := false, false
	for i := 0; i < len(text); i++ {
		c := text[i]
		opensANSI := dollar
		dollar = false
		switch {
		case c == '\\' && (quote != '\'' || ansi) && i+1 < len(text):
			i++
			if text[i] == '\n' && !ansi {
				dollar = opensANSI
				continue
			}
			out.WriteByte(c)
			c = text[i]
		case quote != 0 && c == quote:
			quote, ansi = 0, false
		case quote == 0 && (c == '\'' || c == '"'):
			quote = c
			ansi = c == '\'' && opensANSI
		case quote == 0 && c == '$':
			dollar = true
		}
		out.WriteByte(c)
	}
	return out.String()
}

// identifier reports whether text is a shell variable name.
func identifier(text string) bool {
	return assignment.MatchString(text+"=") && !strings.ContainsAny(text, "=+[")
}

// nameSince reports whether the word from start to pos is a variable name.
func (l *lexer) nameSince(start int) bool {
	at := l.skipContinuations(start)
	first := at
	for at < l.pos {
		c := l.src[at]
		if c != '_' && (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (at == first || c < '0' || c > '9') {
			return false
		}
		l.charge(1)
		at = l.skipContinuations(at + 1)
	}
	return first < l.pos
}

// indexed reports whether the word from start opens with a name and a bracket.
func (l *lexer) indexed(start int) bool {
	at := l.skipContinuations(start)
	for at < l.pos && (l.src[at] == '_' || l.src[at] >= '0' && l.src[at] <= '9' || l.src[at]|0x20 >= 'a' && l.src[at]|0x20 <= 'z') {
		l.charge(1)
		at = l.skipContinuations(at + 1)
	}
	return at < l.pos && l.src[at] == '['
}

// wordEnd returns the offset of the last byte before pos of the word from
// start, its line continuations aside.
func (l *lexer) wordEnd(start int) int {
	end := l.pos
	for end-2 > start && l.src[end-2] == '\\' && l.src[end-1] == '\n' {
		end -= 2
	}
	l.charge(l.pos - end)
	return end - 1
}

// assignmentPosition reports whether bash reads the word after words as an
// assignment: only other assignments, redirections and the reserved words a
// command may follow come first. The operand of a redirection is a plain
// word, whatever comes before it.
func (l *lexer) assignmentPosition(words []string) bool {
	for index := 0; index < len(words); index++ {
		l.charge(1)
		switch word := words[index]; {
		case word == redirect || word == writeRedirect:
			index++
			if index == len(words) {
				return false
			}
		case word == "coproc" || word == "-p" && index > 0 && words[index-1] == "time":
		case !testLeaders[word] && !assignment.MatchString(word):
			return false
		}
	}
	return true
}

// openSubscript reports whether word is a name and a subscript that no `]`
// has closed.
func openSubscript(word string) bool {
	open := strings.IndexByte(word, '[')
	return open > 0 && identifier(word[:open]) && strings.Count(word, "[") > strings.Count(word, "]")
}

// heredocOperator reads the delimiter after `<<`.
func (l *lexer) heredocOperator() (heredoc, bool) {
	body := heredoc{owner: -1}
	if l.peek(0) == '-' {
		body.dash = true
		l.pos++
	}
	for l.pos = l.skipContinuations(l.pos); l.peek(0) == ' ' || l.peek(0) == '\t'; {
		l.pos = l.skipContinuations(l.pos + 1)
	}
	value, quoted, certain, found := l.delimiter()
	body.delimiter = value
	body.expands = !quoted
	if !certain {
		l.out.incomplete = true
	}
	// A quoted empty delimiter (`<<''`, `<<""`) is a here-document whose
	// body ends at the first empty line, as in bash and dash; its body is
	// data, never commands (AFP-V0-9971). Only a missing delimiter word is
	// no here-document.
	return body, found
}

// delimiter reads the here-document delimiter at pos. It looks at a window of
// the source that grows until the word ends inside it.
func (l *lexer) delimiter() (value string, quoted, certain, found bool) {
	for size := 64; ; size *= 2 {
		end := min(l.pos+size, len(l.src))
		l.charge(end - l.pos)
		value, consumed, quoted, certain := quoteRemoved(string(l.src[l.pos:end]), true)
		if l.pos+consumed < end || end == len(l.src) {
			l.pos += consumed
			return value, quoted, certain, consumed != 0
		}
	}
}

// heredoc consumes one heredoc body, from pos to its delimiter line, as data.
// An expanding body's command substitutions are lexed as commands.
// substitution marks a body inside a `$(...)` or `<(...)`: there a line that
// starts with the delimiter and whose rest holds the unbalanced `)` ends the
// body, the rest being shell text that closes the substitution, as bash reads
// `EOF)` or, for an empty delimiter, any line holding the `)`,
// and heredoc reports that it stopped there, leaving pos at that rest. A body
// that no delimiter line ends marks the script incomplete (AFP-V0-9971).
func (l *lexer) heredoc(body heredoc, inFunction, substitution bool) bool {
	var lines []string
	closed, cut := false, false
	for l.more() {
		start := l.pos
		line := l.bodyLine()
		joins := body.expands && continues(line)
		if joins {
			// An expanding body's backslash-newline joins the next line
			// before the shell looks for the delimiter.
			var joined strings.Builder
			for continues(line) && l.pos < len(l.src) {
				joined.WriteString(line[:len(line)-1])
				line = l.bodyLine()
			}
			joined.WriteString(line)
			line = joined.String()
		}
		// The delimiter line must match byte for byte: a shell does not
		// trim a trailing carriage return, so `EOF\r` does not end a body
		// delimited by `EOF` (AFP-V0-9970).
		check := line
		if body.dash {
			check = strings.TrimLeft(check, "\t")
		}
		if check == body.delimiter {
			closed = true
			break
		}
		if substitution && strings.HasPrefix(check, body.delimiter) {
			// bash ends the body at a line that starts with the delimiter
			// and whose rest closes the substitution (`EOF)`, `EOF )`, or
			// for an empty delimiter any line holding the `)`), and reads
			// that rest as shell text.
			rest := len(line) - len(check) + len(body.delimiter)
			if unbalancedParen(line[rest:]) >= 0 {
				if joins {
					// Put the joined line where its last part ends.
					start = l.pos - len(line)
					if l.src[l.pos-1] == '\n' {
						start--
					}
					copy(l.src[start:], line)
				}
				l.pos = start + rest
				cut = true
				break
			}
		}
		lines = append(lines, line)
	}
	if !closed {
		l.out.incomplete = true
	}
	text := strings.Join(lines, "\n")
	l.out.data = append(l.out.data, text)
	l.out.documents = append(l.out.documents, document{text: text, expands: body.expands, owner: body.owner})
	if body.expands {
		l.substitutions(text, inFunction)
	}
	return cut
}

// bodyLine returns the physical line at pos and moves pos past it.
func (l *lexer) bodyLine() string {
	line, rest, _ := bytes.Cut(l.src[l.pos:], []byte("\n"))
	l.skip(len(l.src) - len(rest))
	return string(line)
}

// continues reports a line whose last backslash no other backslash escapes.
func continues(line string) bool {
	return (len(line)-len(strings.TrimRight(line, "\\")))%2 == 1
}

// unbalancedParen returns the offset of the first `)` in line that no
// earlier `(` of the line opens, or -1.
func unbalancedParen(line string) int {
	depth := 0
	for at := 0; at < len(line); at++ {
		switch line[at] {
		case '(':
			depth++
		case ')':
			if depth == 0 {
				return at
			}
			depth--
		}
	}
	return -1
}

// substitutions lexes the command substitutions of double-quote-like text.
func (l *lexer) substitutions(text string, inFunction bool) {
	sub := l.inner(text)
	sub.body = true
	for sub.more() {
		switch sub.src[sub.pos] {
		case '\\':
			sub.pos += 2
		case '`':
			sub.backtick(inFunction)
		case '$':
			sub.quotedDollar(inFunction)
		default:
			sub.pos++
		}
	}
}

// openTest reports words that open a conditional expression the lexer is
// still inside: their first word that is not a testLeaders control word is
// `[[`, in command position, and no `]]` follows it (AFP-V0-3145). A `[[`
// that is an argument (`echo [[ marker`) opens nothing, so the `&&`, `||`,
// `|` or `;` after it still ends the command.
func (l *lexer) openTest(words []string) bool {
	at := 0
	for at < len(words) && testLeaders[words[at]] {
		at++
	}
	l.charge(at)
	if at < len(words) && words[at] == "[[" {
		l.charge(len(words))
	}
	return at < len(words) && words[at] == "[[" && !slices.Contains(words[at+1:], "]]")
}

// closesTest reports whether the word from start to pos, if any, is `]]`.
func (l *lexer) closesTest(start int) bool {
	if start < 0 {
		return false
	}
	at := l.skipContinuations(start)
	return at < l.pos && l.src[at] == ']' && l.text(at) == "]]"
}

// testLeaders are the reserved words after which a command, and so a `[[`,
// may start within the words the lexer has gathered for one command: a
// separator (`;`, `&&`, `||`, `|`, a newline), a `{`, a `(`, a case arm's `)`
// or a command substitution already starts a new word list (AFP-V0-3145).
var testLeaders = map[string]bool{
	"if": true, "while": true, "until": true, "!": true, "time": true,
	"then": true, "do": true, "else": true, "elif": true,
}

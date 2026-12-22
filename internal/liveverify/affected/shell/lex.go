package shell

import (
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
// ";", ";;", "&&", "||", "|", "&", "(" or ")").
type command struct {
	words       []string
	inFunction  bool
	substituted bool
	block       int
	lead, trail string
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
func parse(text string) script {
	out := newScript()
	lexer := &lexer{src: text, out: &out}
	lexer.parse(0, false, false)
	return out
}

type lexer struct {
	src string
	pos int
	out *script
	// depth counts the arithmetic expansions being read, bounding how often
	// one text is read again as a command substitution.
	depth int
}

type heredoc struct {
	delimiter string
	dash      bool
	// expands reports an unquoted delimiter, whose body's command
	// substitutions run.
	expands bool
}

// frame is one open construct: a function body or brace group, a subshell
// (paren) or a compound command (keyword), with its block id.
type frame struct {
	function, paren, keyword, arithmetic bool
	id                                   int
}

// parse reads commands until EOF or, when closer is ')', the parenthesis that
// closes the substitution it was called for, leaving pos past it.
func (l *lexer) parse(closer byte, inherited, substituted bool) {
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
	inFunction := func() bool {
		if inherited {
			return true
		}
		for _, entry := range stack {
			if entry.function {
				return true
			}
		}
		return false
	}
	pop := func() {
		if len(stack) > 0 {
			stack = stack[:len(stack)-1]
		}
	}
	endWord := func() {
		if start < 0 {
			return
		}
		word := joinedLines(l.src[start:l.pos])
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
		case word == "{" && len(words) == 2 && words[0] == "function":
			l.out.define(words[1])
			words = nil
			push(frame{function: true})
			pendingFunc = false
		default:
			words = append(words, word)
		}
	}
	endCommand := func() {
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
			l.out.commands = append(l.out.commands, command{words: words, inFunction: inFunction(), substituted: substituted, block: block(), lead: lead, trail: trail})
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
	for l.pos < len(l.src) {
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
		// after `]]` follows the test.
		if openTest(words) && (start < 0 || joinedLines(l.src[start:l.pos]) != "]]") && strings.IndexByte("()|&<>", c) >= 0 {
			if strings.HasPrefix(l.src[l.pos:], "<<") {
				// No test holds this operator, so where the test ends is unsure.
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
			for l.pos < len(l.src) && l.src[l.pos] != '\n' {
				l.pos++
			}
		case c == '\\':
			// A line continuation joins the words around it.
			if l.pos+1 < len(l.src) && l.src[l.pos+1] == '\n' {
				l.pos += 2
				continue
			}
			begin()
			l.pos = min(l.pos+2, len(l.src))
		case c == '\'':
			begin()
			l.singleQuoted()
		case c == '"':
			begin()
			l.doubleQuoted(inFunction())
		case c == '`':
			begin()
			l.backtick(inFunction())
		case c == '$':
			begin()
			l.dollar(inFunction())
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
			// Past the whole operator: a second `&` or `|` read again
			// would end an empty command and turn the next command's
			// `&&` or `||` lead into `&` or `|`.
			l.pos += len(op)
		case (c == '<' || c == '>') && l.peek(1) == '(':
			begin()
			l.pos += 2
			l.parse(')', inFunction(), true)
		case c == '<' && strings.HasPrefix(l.src[l.pos:], "<<<"):
			endWord()
			l.pos += 3
			words = append(words, redirect)
		case c == '<' && l.peek(1) == '<':
			if slices.ContainsFunc(stack, func(f frame) bool { return f.arithmetic }) {
				// Adjacent subshells and arithmetic share this opening.
				// Keep parsing commands and hold either interpretation.
				l.out.incomplete = true
				begin()
				l.pos += 2
				continue
			}
			if start >= 0 && openSubscript(l.src[start:l.pos]) {
				// bash reads `name[1<<2]=` as one word in command position
				// and a here-document elsewhere. Hold both readings.
				l.out.incomplete = true
				l.pos += 2
				continue
			}
			endWord()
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
			if start >= 0 && strings.Trim(l.src[start:l.pos], "0123456789") == "" {
				start = -1
			}
			endWord()
			operator := l.pos
			for l.pos < len(l.src) && strings.IndexByte("<>&|", l.src[l.pos]) >= 0 {
				l.pos++
			}
			if op := l.src[operator:l.pos]; op == ">" || op == ">|" {
				words = append(words, writeRedirect)
			} else {
				words = append(words, redirect)
			}
		case c == '[' && start >= 0 && !pattern && identifier(joinedLines(l.src[start:l.pos])) && assignmentPosition(words):
			// bash reads a subscript whole, its blanks and operators included.
			if text, ok := l.enclosed(subscript, inFunction()); !ok || strings.Contains(text, "<<") {
				l.out.incomplete = true
			}
		case c == '(':
			if start >= 0 && strings.HasSuffix(joinedLines(l.src[start:l.pos]), "=") {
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
	end := strings.IndexByte(l.src[l.pos+1:], '\'')
	if end < 0 {
		l.pos = len(l.src)
		return
	}
	l.pos += end + 2
}

func (l *lexer) doubleQuoted(inFunction bool) {
	l.pos++
	for l.pos < len(l.src) {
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
	inner := strings.ReplaceAll(l.src[l.pos+1:end], "\\`", "`")
	sub := &lexer{src: inner, out: l.out, depth: l.depth}
	sub.parse(0, inFunction, true)
	l.pos = min(end+1, len(l.src))
}

// maxArithmeticDepth bounds nested `$((` expansions. A deeper one is read once,
// as a command substitution, and holds the file.
const maxArithmeticDepth = 8

// dollar lexes one `$` expansion: a command substitution is lexed as commands
// of its own, and so are those inside an arithmetic or parameter expansion.
func (l *lexer) dollar(inFunction bool) {
	l.joinOperator()
	switch {
	case strings.HasPrefix(l.src[l.pos:], "$(("):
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
		l.pos++
		for l.pos++; l.pos < len(l.src) && l.src[l.pos] != '\''; l.pos++ {
			if l.src[l.pos] == '\\' {
				l.pos++
			}
		}
		l.pos = min(l.pos+1, len(l.src))
	default:
		l.pos++
	}
}

// quotedDefault matches a parameter expansion whose operand double quotes
// around it still quote, so that a single quote in it is text to a POSIX
// shell. bash reads it as a quote unless it runs in POSIX mode.
var quotedDefault = regexp.MustCompile(`^\{[!#]?([A-Za-z0-9_]+|[@*#?$!-])(\[[^]]*\])?:?[-=+?]`)

// sourcingDefault matches an unquoted parameter expansion whose operand
// starts with a source command: `${x:-. ./a.sh}` in command position runs it.
var sourcingDefault = regexp.MustCompile(`^[^-+=]*[-+=]\s*(\.|source)\s`)

// parameter reads a `${` expansion, inside double quotes when quoted.
func (l *lexer) parameter(quoted, inFunction bool) {
	l.pos++
	context := braces
	if quoted && quotedDefault.MatchString(l.src[l.pos:min(l.pos+256, len(l.src))]) {
		context = quotedBraces
	}
	// `${ command; }` and `${| command; }` run commands in recent shells.
	if strings.IndexByte(" \t\n|(", l.peek(1)) >= 0 {
		l.out.incomplete = true
	}
	if text, ok := l.enclosed(context, inFunction); !ok || !quoted && sourcingDefault.MatchString(text) {
		l.out.incomplete = true
	}
}

// arithmetic reads a `$((` expansion and reports whether it is one. As in
// bash it is arithmetic only when its inner parenthesis closes right before
// the outer one; `$((cmd) )` is a command substitution that opens with a
// subshell, and arithmetic then leaves pos where it was. A shift inside a
// command substitution, and one in text that is not arithmetic, may be a
// here-document, so it holds the file; a shift in arithmetic opens nothing.
func (l *lexer) arithmetic(inFunction bool) bool {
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
	// quotedBraces holds one whose operand is still double quoted.
	quotedBraces
)

// enclosed reads from the opening bracket at pos past its match, following
// quotes and nested expansions as bash does, and returns the text between
// them with here-strings blanked. Commands substituted inside it are
// recorded. Without a match it returns false and leaves pos past the opening
// bracket alone.
func (l *lexer) enclosed(context enclosure, inFunction bool) (string, bool) {
	open, close := byte('('), byte(')')
	switch context {
	case subscript:
		open, close = '[', ']'
	case braces, quotedBraces:
		// A brace inside a parameter expansion does not nest.
		open, close = 0, '}'
	}
	start := l.pos
	l.pos++
	for depth := 1; l.pos < len(l.src); {
		switch c := l.src[l.pos]; {
		case c == '\\':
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
			if l.pos == len(l.src) || strings.ContainsAny(l.src[from+1:l.pos], "}\"$`\\") {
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
		case context == array && c == '#' && strings.IndexByte(" \t\n(", l.src[l.pos-1]) >= 0:
			for l.pos < len(l.src) && l.src[l.pos] != '\n' {
				l.pos++
			}
			continue
		case context == array && strings.IndexByte("(;&|<>", c) >= 0:
			// No array word holds an operator: bash refuses the assignment
			// and reads on, a process substitution apart.
			l.out.incomplete = true
			if c == '(' {
				depth++
			}
		case c == open:
			depth++
		case c == close:
			depth--
		}
		l.pos++
		if depth == 0 {
			return strings.ReplaceAll(joinedLines(l.src[start+1:l.pos-1]), "<<<", " "), true
		}
	}
	l.pos = start + 1
	return "", false
}

// skipContinuations returns the first offset at or after at that starts no
// backslash-newline.
func (l *lexer) skipContinuations(at int) int {
	for strings.HasPrefix(l.src[min(at, len(l.src)):], "\\\n") {
		at += 2
	}
	return at
}

// joinOperator removes the backslash-newlines inside the operator or
// expansion opening at pos, as every shell does before it recognises a token,
// so `<\` and `<` on the next line are the one operator `<<`.
func (l *lexer) joinOperator() {
	for at := l.pos + 1; at < len(l.src); at++ {
		if next := l.skipContinuations(at); next != at {
			if next >= len(l.src) || strings.IndexByte("<>&|;()-[{'\"$", l.src[next]) < 0 {
				return
			}
			l.src = l.src[:at] + l.src[next:]
		}
		if strings.IndexByte("<>&|;($", l.src[at]) < 0 {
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

// assignmentPosition reports whether an assignment may follow words: only
// other assignments and the reserved words a command may follow come first.
func assignmentPosition(words []string) bool {
	for _, word := range plainWords(words) {
		if !testLeaders[word] && !assignment.MatchString(word) {
			return false
		}
	}
	return true
}

// openSubscript reports whether word is a name and a subscript that no `]`
// has closed.
func openSubscript(word string) bool {
	word = joinedLines(word)
	open := strings.IndexByte(word, '[')
	return open > 0 && identifier(word[:open]) && strings.Count(word, "[") > strings.Count(word, "]")
}

// heredocOperator reads the delimiter after `<<`.
func (l *lexer) heredocOperator() (heredoc, bool) {
	var body heredoc
	if l.peek(0) == '-' {
		body.dash = true
		l.pos++
	}
	for l.pos = l.skipContinuations(l.pos); l.peek(0) == ' ' || l.peek(0) == '\t'; {
		l.pos = l.skipContinuations(l.pos + 1)
	}
	value, consumed, quoted, certain := quoteRemoved(l.src[l.pos:], true)
	l.pos += consumed
	body.delimiter = value
	body.expands = !quoted
	if !certain {
		l.out.incomplete = true
	}
	// A quoted empty delimiter (`<<''`, `<<""`) is a here-document whose
	// body ends at the first empty line, as in bash and dash; its body is
	// data, never commands (AFP-V0-9971). Only a missing delimiter word is
	// no here-document.
	return body, consumed != 0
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
	for l.pos < len(l.src) {
		start := l.pos
		line := l.bodyLine()
		if body.expands && continues(line) {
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
				if !strings.HasPrefix(l.src[start:], line) {
					l.src = l.src[:start] + line + "\n" + l.src[l.pos:]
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
	if body.expands {
		l.substitutions(text, inFunction)
	}
	return cut
}

// bodyLine returns the physical line at pos and moves pos past it.
func (l *lexer) bodyLine() string {
	line, rest, _ := strings.Cut(l.src[l.pos:], "\n")
	l.pos = len(l.src) - len(rest)
	return line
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
	sub := &lexer{src: text, out: l.out, depth: l.depth}
	for sub.pos < len(sub.src) {
		switch sub.src[sub.pos] {
		case '\\':
			sub.pos += 2
		case '`':
			sub.backtick(inFunction)
		case '$':
			sub.dollar(inFunction)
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
func openTest(words []string) bool {
	at := 0
	for at < len(words) && testLeaders[words[at]] {
		at++
	}
	return at < len(words) && words[at] == "[[" && !slices.Contains(words[at+1:], "]]")
}

// testLeaders are the reserved words after which a command, and so a `[[`,
// may start within the words the lexer has gathered for one command: a
// separator (`;`, `&&`, `||`, `|`, a newline), a `{`, a `(`, a case arm's `)`
// or a command substitution already starts a new word list (AFP-V0-3145).
var testLeaders = map[string]bool{
	"if": true, "while": true, "until": true, "!": true, "time": true,
	"then": true, "do": true, "else": true, "elif": true,
}

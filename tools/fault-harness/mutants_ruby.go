// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

type rubyTokenKind int

const (
	rubyTokEOF rubyTokenKind = iota
	rubyTokNewline
	rubyTokSemi
	rubyTokIdent
	rubyTokKeyword
	rubyTokInt
	rubyTokFloat
	rubyTokString
	rubyTokSymbol
	rubyTokLabel // `a:` of a hash entry, keyword argument or keyword parameter
	rubyTokRegexp
	rubyTokOp
	rubyTokPunct
	rubyTokComment
)

type rubyToken struct {
	Kind        rubyTokenKind
	Text        string
	Offset      int
	End         int
	Line        int
	EndLine     int
	SpaceBefore bool
	SpaceAfter  bool
	AfterDot    bool
	AfterDef    bool
	AfterClass  bool
}

type rubyHeredoc struct {
	ident    string
	squiggly bool
	dashed   bool
	quote    byte // 0, '\'', '"', '`'
}

var rubyKeywords = map[string]bool{
	"BEGIN": true, "END": true, "__ENCODING__": true, "__FILE__": true, "__LINE__": true,
	"alias": true, "and": true, "begin": true, "break": true, "case": true, "class": true,
	"def": true, "defined?": true, "do": true, "else": true, "elsif": true, "end": true,
	"ensure": true, "false": true, "for": true, "if": true, "in": true, "module": true,
	"next": true, "nil": true, "not": true, "or": true, "redo": true, "rescue": true,
	"retry": true, "return": true, "self": true, "super": true, "then": true, "true": true,
	"undef": true, "unless": true, "until": true, "when": true, "while": true, "yield": true,
}

// rubySites lists every operator site of the named families in one Ruby file
// whose line is in changed; a site outside the PR's changed lines is skipped
// (FIH-V1-003).
func rubySites(name string, src []byte, changed lineSet, families []string) ([]fault, error) {
	tokens, err := rubyLex(src)
	if err != nil {
		return nil, err
	}
	var sites []fault
	add := func(line, offset int, before, after, family string) {
		if !slices.Contains(families, family) || !changed[line] {
			return
		}
		if before == "" || before == after || offset < 0 || offset+len(before) > len(src) {
			return
		}
		if string(src[offset:offset+len(before)]) != before {
			return
		}
		sites = append(sites, fault{
			Path:     name,
			Line:     line,
			Offset:   offset,
			Before:   before,
			After:    after,
			Operator: family,
		})
	}

	rubyCollectTokenSites(src, tokens, add)
	rubyCollectStatementSites(src, tokens, add)

	slices.SortFunc(sites, func(a, b fault) int {
		if a.Offset != b.Offset {
			return a.Offset - b.Offset
		}
		return strings.Compare(a.Operator, b.Operator)
	})
	sites = slices.CompactFunc(sites, func(a, b fault) bool {
		return a.Offset == b.Offset && a.Operator == b.Operator && a.Before == b.Before && a.After == b.After
	})
	return sites, nil
}

func rubyLex(src []byte) ([]rubyToken, error) {
	l := &rubyLexer{src: src, line: 1, lineStart: true, vars: map[string]bool{}}
	if bytes.HasPrefix(src, rubyBOM) {
		l.pos = len(rubyBOM)
	}
	if err := l.run(); err != nil {
		return nil, err
	}
	for i := range l.tokens {
		t := &l.tokens[i]
		if t.End < len(src) {
			b := src[t.End]
			t.SpaceAfter = b == ' ' || b == '\t' || b == '\r' || b == '\f' || b == '\v'
		}
	}
	return l.tokens, nil
}

var rubyBOM = []byte("\ufeff")

// rubyMaxNesting bounds string interpolations inside each other. Each level
// takes stack, and a stack overflow ends the process.
const rubyMaxNesting = 100

type rubyBracket struct {
	close       string
	ternaryOpen int  // open ternaries around the bracket
	defParams   bool // the parameter list of a def
}

type rubyLexer struct {
	src         []byte
	pos         int
	line        int
	lineStart   bool
	space       bool
	tokens      []rubyToken
	heredocs    []rubyHeredoc
	brackets    []rubyBracket
	ternaryOpen int
	afterDot    bool
	afterDef    bool
	afterClass  bool
	afterParams bool            // the parameter list of a def has just closed
	methodNames int             // names an alias or undef still expects
	undefList   bool            // a comma adds another name to an undef
	vars        map[string]bool // names that may be local variables
	nesting     int
	// outerHeredoc is set in an interpolation when the line around it has
	// opened a heredoc, whose body would start at the next line break.
	outerHeredoc bool
}

func (l *rubyLexer) emit(kind rubyTokenKind, start, startLine int) {
	text := string(l.src[start:l.pos])
	l.noteVariable(kind, text)
	l.tokens = append(l.tokens, rubyToken{
		Kind:        kind,
		Text:        text,
		Offset:      start,
		End:         l.pos,
		Line:        startLine,
		EndLine:     l.line,
		SpaceBefore: l.space,
		AfterDot:    l.afterDot,
		AfterDef:    l.afterDef,
		AfterClass:  l.afterClass,
	})
	l.space = false
	l.lineStart = kind == rubyTokNewline
	l.afterParams = false
}

// noteVariable records the last identifier as a possible local variable when
// the token after it is one that follows a name being assigned or bound. A
// method called in such a place is recorded too, which costs only a refusal.
func (l *rubyLexer) noteVariable(kind rubyTokenKind, text string) {
	n := len(l.tokens)
	if n == 0 || l.tokens[n-1].Kind != rubyTokIdent || l.tokens[n-1].AfterDot || l.tokens[n-1].AfterDef {
		return
	}
	bound := false
	switch kind {
	case rubyTokOp:
		bound = text == "|" || rubyIsAssignment(text)
	case rubyTokPunct:
		bound = text == "," || text == ")" || text == "]" || text == "}"
	case rubyTokKeyword:
		bound = text == "in" || text == "then"
	case rubyTokNewline, rubyTokSemi:
		// A name alone on its line is a call, such as `private`.
		if n > 1 {
			before := l.tokens[n-2]
			bound = before.AfterDef || before.Kind == rubyTokOp || before.Kind == rubyTokPunct
		}
	}
	if bound {
		l.vars[l.tokens[n-1].Text] = true
	}
}

func rubyIsAssignment(op string) bool {
	switch op {
	case "==", "!=", "<=", ">=", "===":
		return false
	}
	return strings.HasSuffix(op, "=")
}

// afterVariable reports whether the last token may name a local variable, so
// that `x %w(1)` and `x <<"A"` can be operators.
func (l *rubyLexer) afterVariable() bool {
	prev, ok := l.prevSignificant()
	return ok && prev.Kind == rubyTokIdent && !prev.AfterDot && l.vars[prev.Text]
}

func (l *rubyLexer) prevSignificant() (rubyToken, bool) {
	for i := len(l.tokens) - 1; i >= 0; i-- {
		k := l.tokens[i].Kind
		if k != rubyTokComment {
			return l.tokens[i], true
		}
	}
	return rubyToken{}, false
}

// exprEndState reports whether the token stream ends an operand:
// 1 = definitely ends an operand (value), -1 = definitely expects an expression,
// 0 = ambiguous (bare method identifier that could take command arguments).
func (l *rubyLexer) exprEndState() int {
	if l.afterDot || l.afterDef || l.afterParams {
		return -1
	}
	prev, ok := l.prevSignificant()
	if !ok {
		return -1
	}
	switch prev.Kind {
	case rubyTokNewline, rubyTokSemi:
		return -1
	case rubyTokInt, rubyTokFloat, rubyTokString, rubyTokSymbol, rubyTokRegexp:
		return 1
	case rubyTokPunct:
		if prev.Text == ")" || prev.Text == "]" || prev.Text == "}" {
			return 1
		}
		return -1
	case rubyTokOp:
		return -1
	case rubyTokKeyword:
		if prev.Text == "self" || prev.Text == "true" || prev.Text == "false" || prev.Text == "nil" || prev.Text == "end" || prev.Text == "__FILE__" || prev.Text == "__LINE__" || prev.Text == "__ENCODING__" {
			return 1
		}
		if prev.Text == "super" || prev.Text == "defined?" || prev.Text == "yield" {
			return 0
		}
		return -1
	case rubyTokIdent:
		// A constant can also be a method that takes an argument (`Array %w[a]`).
		if prev.Text[0] == '@' || prev.Text[0] == '$' {
			return 1
		}
		return 0
	}
	return -1
}

func rubyIsIdentStart(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_' || b >= 0x80
}

func rubyIsValidUTF8At(src []byte, pos int) bool {
	if pos >= len(src) {
		return false
	}
	if src[pos] < 0x80 {
		return true
	}
	r, w := utf8.DecodeRune(src[pos:])
	return !(r == utf8.RuneError && w == 1)
}

func rubyIsIdentCont(b byte) bool {
	return rubyIsIdentStart(b) || (b >= '0' && b <= '9')
}

func (l *rubyLexer) advanceChar() {
	if l.pos >= len(l.src) {
		return
	}
	if l.src[l.pos] == '\n' {
		l.line++
		l.pos++
		return
	}
	if l.src[l.pos] < 0x80 {
		l.pos++
		return
	}
	_, w := utf8.DecodeRune(l.src[l.pos:])
	if w <= 0 {
		w = 1
	}
	l.pos += w
}

func (l *rubyLexer) skipEscape() error {
	if l.pos >= len(l.src) {
		return errors.New("unterminated escape")
	}
	if l.src[l.pos] == '\r' && l.pos+1 < len(l.src) && l.src[l.pos+1] == '\n' {
		l.pos++
		return l.newline()
	}
	if l.src[l.pos] == '\n' {
		return l.newline()
	}
	l.advanceChar()
	return nil
}

// newline consumes a line break and the heredoc bodies that start after it.
func (l *rubyLexer) newline() error {
	l.pos++
	l.line++
	if l.outerHeredoc {
		return errors.New("line break in an interpolation before a heredoc body")
	}
	return l.consumeHeredocs()
}

func rubyMatchingClose(open byte) (byte, bool) {
	switch open {
	case '(':
		return ')', true
	case '[':
		return ']', true
	case '{':
		return '}', true
	case '<':
		return '>', true
	}
	return open, false
}

// rubyInterpolatedVarLen returns the length of the variable that follows `#` in
// a string. It is 0 when Ruby reads the sigil as text, as in `%r{a#$}`.
func rubyInterpolatedVarLen(s []byte) int {
	n := 1
	if s[0] == '@' {
		if len(s) > 1 && s[1] == '@' {
			n = 2
		}
	} else if len(s) > 1 && (s[1] >= '0' && s[1] <= '9' || strings.IndexByte("~*$?!@/\\;,.=:<>\"&`'+", s[1]) >= 0) {
		return 2
	} else if len(s) > 1 && s[1] == '-' {
		n = 2
	}
	if n >= len(s) || !rubyIsIdentStart(s[n]) {
		return 0
	}
	if s[0] == '$' && n == 2 {
		return 3
	}
	for n < len(s) && rubyIsIdentCont(s[n]) {
		n++
	}
	return n
}

// skipInterpolation scans #{...}, #@var, or #$var inside a double-quoted
// string, regexp, backtick, or percent literal. l.pos sits right after '#'.
func (l *rubyLexer) skipInterpolation() error {
	if l.pos >= len(l.src) {
		return nil
	}
	b := l.src[l.pos]
	if b == '@' || b == '$' {
		l.pos += rubyInterpolatedVarLen(l.src[l.pos:])
		return nil
	}
	if b != '{' {
		return nil
	}
	l.pos++ // consume '{'
	if l.nesting >= rubyMaxNesting {
		return errors.New("string interpolation nested too deeply")
	}
	sub := &rubyLexer{
		src: l.src, pos: l.pos, line: l.line, vars: l.vars, nesting: l.nesting + 1,
		outerHeredoc: l.outerHeredoc || len(l.heredocs) > 0,
	}
	if err := sub.runUntilBrace(); err != nil {
		return err
	}
	l.pos = sub.pos
	l.line = sub.line
	l.heredocs = append(l.heredocs, sub.heredocs...)
	return nil
}

// scanDelimited scans a string, backtick, regexp, or percent literal body up
// to the closing delimiter. l.pos starts at the first byte inside the literal.
func (l *rubyLexer) scanDelimited(open, close byte, nested, interp, fullEscape bool) error {
	depth := 1
	for l.pos < len(l.src) {
		b := l.src[l.pos]
		if b == '\\' {
			l.pos++
			if fullEscape {
				if err := l.skipEscape(); err != nil {
					return err
				}
			} else {
				if l.pos >= len(l.src) {
					return errors.New("unterminated delimited literal")
				}
				if l.src[l.pos] != '\n' {
					l.advanceChar()
				} else if err := l.newline(); err != nil {
					return err
				}
			}
			continue
		}
		if interp && b == '#' && l.pos+1 < len(l.src) {
			next := l.src[l.pos+1]
			if next == '{' || next == '@' || next == '$' {
				l.pos++
				if err := l.skipInterpolation(); err != nil {
					return err
				}
				continue
			}
		}
		if nested && b == open {
			depth++
			l.pos++
			continue
		}
		if b == close {
			depth--
			l.pos++
			if depth == 0 {
				return nil
			}
			continue
		}
		if b == '\n' {
			if err := l.newline(); err != nil {
				return err
			}
			continue
		}
		l.advanceChar()
	}
	return errors.New("unterminated delimited literal")
}

func (l *rubyLexer) scanRegexpFlags() {
	for l.pos < len(l.src) {
		b := l.src[l.pos]
		if (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') {
			l.pos++
		} else {
			break
		}
	}
}

func (l *rubyLexer) tryPercentLiteral() (rubyTokenKind, bool, error) {
	save := l.pos
	l.pos++ // after '%'
	if l.pos >= len(l.src) {
		l.pos = save
		return 0, false, nil
	}
	kind := rubyTokString
	interp := true
	b := l.src[l.pos]
	hasType := false
	switch b {
	case 'q', 'w', 'i', 's':
		hasType = true
		interp = false
		if b == 's' {
			kind = rubyTokSymbol
		}
		l.pos++
	case 'Q', 'W', 'I', 'x', 'r':
		hasType = true
		interp = true
		if b == 'r' {
			kind = rubyTokRegexp
		}
		l.pos++
	}
	if l.pos >= len(l.src) {
		l.pos = save
		if hasType {
			return 0, false, errors.New("unterminated percent literal")
		}
		return 0, false, nil
	}
	delim := l.src[l.pos]
	if delim < 0x21 || delim >= 0x7f || rubyIsIdentCont(delim) {
		l.pos = save
		return 0, false, nil
	}
	if !hasType && delim == '=' {
		l.pos = save
		return 0, false, nil
	}
	l.pos++ // consume opening delimiter
	closeDelim, paired := rubyMatchingClose(delim)
	if err := l.scanDelimited(delim, closeDelim, paired, interp, interp); err != nil {
		return 0, false, err
	}
	if kind == rubyTokRegexp {
		l.scanRegexpFlags()
	}
	return kind, true, nil
}

func (l *rubyLexer) parseHeredocHeader() (rubyHeredoc, bool, error) {
	// l.pos is at the first '<' of '<<'
	p := l.pos + 2
	if p >= len(l.src) {
		return rubyHeredoc{}, false, nil
	}
	var hd rubyHeredoc
	if l.src[p] == '-' {
		hd.dashed = true
		p++
	} else if l.src[p] == '~' {
		hd.squiggly = true
		hd.dashed = true
		p++
	}
	if p >= len(l.src) {
		return rubyHeredoc{}, false, nil
	}
	c := l.src[p]
	if c == '\'' || c == '"' || c == '`' {
		hd.quote = c
		p++
		start := p
		for p < len(l.src) && l.src[p] != c && l.src[p] != '\n' && l.src[p] != '\r' {
			p++
		}
		if p >= len(l.src) || l.src[p] != c {
			return rubyHeredoc{}, false, errors.New("unterminated heredoc delimiter")
		}
		hd.ident = string(l.src[start:p])
		p++
		l.pos = p
		return hd, true, nil
	}
	if rubyIsIdentStart(c) {
		start := p
		for p < len(l.src) && rubyIsIdentCont(l.src[p]) {
			if l.src[p] < 0x80 {
				p++
			} else {
				_, w := utf8.DecodeRune(l.src[p:])
				if w <= 0 {
					w = 1
				}
				p += w
			}
		}
		hd.ident = string(l.src[start:p])
		l.pos = p
		return hd, true, nil
	}
	return rubyHeredoc{}, false, nil
}

func (l *rubyLexer) consumeHeredocs() error {
	queue := l.heredocs
	l.heredocs = nil
	for len(queue) > 0 {
		hd := queue[0]
		queue = queue[1:]
		if err := l.scanOneHeredoc(hd); err != nil {
			return err
		}
	}
	return nil
}

func (l *rubyLexer) scanOneHeredoc(hd rubyHeredoc) error {
	interp := hd.quote != '\''
	for l.pos < len(l.src) {
		lineStart := l.pos
		// Check whether this line is the terminator.
		p := lineStart
		if hd.dashed {
			for p < len(l.src) && (l.src[p] == ' ' || l.src[p] == '\t') {
				p++
			}
		}
		if p+len(hd.ident) <= len(l.src) && string(l.src[p:p+len(hd.ident)]) == hd.ident {
			end := p + len(hd.ident)
			if end == len(l.src) || l.src[end] == '\n' || (l.src[end] == '\r' && end+1 < len(l.src) && l.src[end+1] == '\n') {
				l.pos = end
				if l.pos < len(l.src) && l.src[l.pos] == '\r' {
					l.pos++
				}
				if l.pos < len(l.src) && l.src[l.pos] == '\n' {
					l.pos++
					l.line++
				}
				return nil
			}
		}
		// Scan body line with optional interpolation.
		for l.pos < len(l.src) {
			b := l.src[l.pos]
			if b == '\n' {
				l.pos++
				l.line++
				break
			}
			if interp && b == '\\' {
				l.pos++
				if err := l.skipEscape(); err != nil {
					return err
				}
				continue
			}
			if interp && b == '#' && l.pos+1 < len(l.src) {
				next := l.src[l.pos+1]
				if next == '{' || next == '@' || next == '$' {
					l.pos++
					if err := l.skipInterpolation(); err != nil {
						return err
					}
					if len(l.heredocs) > 0 {
						return errors.New("heredoc opened inside a heredoc")
					}
					continue
				}
			}
			l.advanceChar()
		}
	}
	return errors.New("unterminated heredoc")
}

func (l *rubyLexer) scanNumber(start, startLine int) {
	kind := rubyTokInt
	if l.src[l.pos] == '0' && l.pos+1 < len(l.src) {
		switch l.src[l.pos+1] {
		case 'x', 'X':
			l.pos += 2
			for l.pos < len(l.src) && (rubyIsHex(l.src[l.pos]) || l.src[l.pos] == '_') {
				l.pos++
			}
			l.scanNumberSuffix(&kind)
			l.emit(kind, start, startLine)
			return
		case 'b', 'B':
			l.pos += 2
			for l.pos < len(l.src) && (l.src[l.pos] == '0' || l.src[l.pos] == '1' || l.src[l.pos] == '_') {
				l.pos++
			}
			l.scanNumberSuffix(&kind)
			l.emit(kind, start, startLine)
			return
		case 'o', 'O':
			l.pos += 2
			for l.pos < len(l.src) && ((l.src[l.pos] >= '0' && l.src[l.pos] <= '7') || l.src[l.pos] == '_') {
				l.pos++
			}
			l.scanNumberSuffix(&kind)
			l.emit(kind, start, startLine)
			return
		case 'd', 'D':
			l.pos += 2
			for l.pos < len(l.src) && ((l.src[l.pos] >= '0' && l.src[l.pos] <= '9') || l.src[l.pos] == '_') {
				l.pos++
			}
			l.scanNumberSuffix(&kind)
			l.emit(kind, start, startLine)
			return
		}
	}
	for l.pos < len(l.src) && ((l.src[l.pos] >= '0' && l.src[l.pos] <= '9') || l.src[l.pos] == '_') {
		l.pos++
	}
	if l.pos+1 < len(l.src) && l.src[l.pos] == '.' && l.src[l.pos+1] >= '0' && l.src[l.pos+1] <= '9' {
		kind = rubyTokFloat
		l.pos++
		for l.pos < len(l.src) && ((l.src[l.pos] >= '0' && l.src[l.pos] <= '9') || l.src[l.pos] == '_') {
			l.pos++
		}
	}
	if l.pos < len(l.src) && (l.src[l.pos] == 'e' || l.src[l.pos] == 'E') {
		next := l.pos + 1
		if next < len(l.src) && (l.src[next] == '+' || l.src[next] == '-') {
			next++
		}
		if next < len(l.src) && l.src[next] >= '0' && l.src[next] <= '9' {
			kind = rubyTokFloat
			l.pos = next
			for l.pos < len(l.src) && ((l.src[l.pos] >= '0' && l.src[l.pos] <= '9') || l.src[l.pos] == '_') {
				l.pos++
			}
		}
	}
	l.scanNumberSuffix(&kind)
	l.emit(kind, start, startLine)
}

func (l *rubyLexer) scanNumberSuffix(kind *rubyTokenKind) {
	if l.pos < len(l.src) && l.src[l.pos] == 'r' {
		*kind = rubyTokFloat
		l.pos++
	}
	if l.pos < len(l.src) && l.src[l.pos] == 'i' {
		*kind = rubyTokFloat
		l.pos++
	}
}

func rubyIsHex(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

func (l *rubyLexer) scanCharLiteral() error {
	// l.pos is right after '?'
	if l.pos >= len(l.src) {
		return errors.New("unterminated character literal")
	}
	if l.src[l.pos] == '\\' {
		l.pos++
		for l.pos < len(l.src) {
			if bytes.HasPrefix(l.src[l.pos:], []byte("C-")) || bytes.HasPrefix(l.src[l.pos:], []byte("M-")) {
				l.pos += 2
				if l.pos < len(l.src) && l.src[l.pos] == '\\' {
					l.pos++
					continue
				}
			}
			break
		}
		if l.pos >= len(l.src) {
			return errors.New("unterminated character literal")
		}
		if l.src[l.pos] == 'u' {
			l.pos++
			if l.pos < len(l.src) && l.src[l.pos] == '{' {
				l.pos++
				for l.pos < len(l.src) && l.src[l.pos] != '}' && l.src[l.pos] != '\n' {
					l.pos++
				}
				if l.pos >= len(l.src) || l.src[l.pos] != '}' {
					return errors.New("unterminated unicode character literal")
				}
				l.pos++
				return nil
			}
			for i := 0; i < 4 && l.pos < len(l.src) && rubyIsHex(l.src[l.pos]); i++ {
				l.pos++
			}
			return nil
		}
		if l.src[l.pos] == 'x' {
			l.pos++
			for i := 0; i < 2 && l.pos < len(l.src) && rubyIsHex(l.src[l.pos]); i++ {
				l.pos++
			}
			return nil
		}
		if l.src[l.pos] >= '0' && l.src[l.pos] <= '7' {
			for i := 0; i < 3 && l.pos < len(l.src) && l.src[l.pos] >= '0' && l.src[l.pos] <= '7'; i++ {
				l.pos++
			}
			return nil
		}
		if l.src[l.pos] == 'c' && l.pos+1 < len(l.src) {
			l.pos++
			if l.src[l.pos] == '\\' {
				l.pos++
			}
		}
		return l.skipEscape()
	}
	l.advanceChar()
	return nil
}

func rubyOperatorMethodLen(s []byte) int {
	for _, op := range []string{"<=>", "===", "[]=", "!=", "!~", "==", "=~", "<=", ">=", "<<", ">>", "**", "+@", "-@", "!@", "~@", "[]", "+", "-", "*", "/", "%", "&", "|", "^", "~", "<", ">", "`", "!"} {
		if bytes.HasPrefix(s, []byte(op)) {
			return len(op)
		}
	}
	return 0
}

func (l *rubyLexer) scanGlobalVar(start, startLine int) {
	l.pos++ // '$'
	if l.pos >= len(l.src) {
		l.emit(rubyTokPunct, start, startLine)
		return
	}
	b := l.src[l.pos]
	if b == '-' && l.pos+1 < len(l.src) && rubyIsIdentCont(l.src[l.pos+1]) {
		l.pos += 2
		l.emit(rubyTokIdent, start, startLine)
		return
	}
	if rubyIsIdentStart(b) {
		for l.pos < len(l.src) && rubyIsIdentCont(l.src[l.pos]) {
			l.advanceChar()
		}
		l.emit(rubyTokIdent, start, startLine)
		return
	}
	if b >= '0' && b <= '9' {
		for l.pos < len(l.src) && l.src[l.pos] >= '0' && l.src[l.pos] <= '9' {
			l.pos++
		}
		l.emit(rubyTokIdent, start, startLine)
		return
	}
	l.advanceChar()
	l.emit(rubyTokIdent, start, startLine)
}

func (l *rubyLexer) scanAtVar(start, startLine int) {
	l.pos++ // '@'
	if l.pos < len(l.src) && l.src[l.pos] == '@' {
		l.pos++
	}
	for l.pos < len(l.src) && rubyIsIdentCont(l.src[l.pos]) {
		l.advanceChar()
	}
	l.emit(rubyTokIdent, start, startLine)
}

func (l *rubyLexer) scanSymbolAfterColon(start, startLine int) error {
	b := l.src[l.pos]
	if b == '"' || b == '\'' {
		l.pos++
		if err := l.scanDelimited(b, b, false, b == '"', b == '"'); err != nil {
			return err
		}
		l.emit(rubyTokSymbol, start, startLine)
		return nil
	}
	if b == '@' {
		l.pos++
		if l.pos < len(l.src) && l.src[l.pos] == '@' {
			l.pos++
		}
		for l.pos < len(l.src) && rubyIsIdentCont(l.src[l.pos]) {
			l.advanceChar()
		}
		l.emit(rubyTokSymbol, start, startLine)
		return nil
	}
	if b == '$' {
		l.pos++
		if l.pos < len(l.src) {
			l.advanceChar()
			for l.pos < len(l.src) && rubyIsIdentCont(l.src[l.pos]) {
				l.advanceChar()
			}
		}
		l.emit(rubyTokSymbol, start, startLine)
		return nil
	}
	if rubyIsIdentStart(b) {
		for l.pos < len(l.src) && rubyIsIdentCont(l.src[l.pos]) {
			l.advanceChar()
		}
		if l.pos < len(l.src) && (l.src[l.pos] == '?' || l.src[l.pos] == '!') {
			if l.pos+1 >= len(l.src) || l.src[l.pos+1] != '=' {
				l.pos++
			}
		} else if l.pos < len(l.src) && l.src[l.pos] == '=' && (l.pos+1 >= len(l.src) || (l.src[l.pos+1] != '>' && l.src[l.pos+1] != '=' && l.src[l.pos+1] != '~')) {
			l.pos++
		}
		l.emit(rubyTokSymbol, start, startLine)
		return nil
	}
	if n := rubyOperatorMethodLen(l.src[l.pos:]); n > 0 {
		l.pos += n
		l.emit(rubyTokSymbol, start, startLine)
		return nil
	}
	return nil
}

func rubyAtLinePrefix(src []byte, pos int, word string) bool {
	if pos+len(word) > len(src) || string(src[pos:pos+len(word)]) != word {
		return false
	}
	end := pos + len(word)
	return end == len(src) || src[end] == '\n' || src[end] == '\r' || src[end] == ' ' || src[end] == '\t'
}

func rubyAtExactLine(src []byte, pos int, word string) bool {
	if pos+len(word) > len(src) || string(src[pos:pos+len(word)]) != word {
		return false
	}
	end := pos + len(word)
	return end == len(src) || src[end] == '\n' || (src[end] == '\r' && (end+1 == len(src) || src[end+1] == '\n'))
}

func (l *rubyLexer) run() error {
	return l.loop(false)
}

func (l *rubyLexer) runUntilBrace() error {
	return l.loop(true)
}

func (l *rubyLexer) loop(stopAtBrace bool) error {
	for l.pos < len(l.src) {
		if l.lineStart && !stopAtBrace {
			if rubyAtExactLine(l.src, l.pos, "__END__") {
				l.pos = len(l.src)
				break
			}
			if rubyAtLinePrefix(l.src, l.pos, "=begin") {
				start, startLine := l.pos, l.line
				found := false
				for l.pos < len(l.src) {
					if l.src[l.pos] == '\n' {
						l.pos++
						l.line++
						if rubyAtLinePrefix(l.src, l.pos, "=end") {
							for l.pos < len(l.src) && l.src[l.pos] != '\n' {
								l.pos++
							}
							found = true
							break
						}
					} else {
						l.pos++
					}
				}
				if !found {
					return errors.New("unterminated =begin/=end comment")
				}
				l.emit(rubyTokComment, start, startLine)
				continue
			}
		}

		b := l.src[l.pos]
		if b == '\n' {
			start, startLine := l.pos, l.line
			if err := l.newline(); err != nil {
				return err
			}
			l.emit(rubyTokNewline, start, startLine)
			// Preserve afterDot across a newline so multi-line chains (`a.\ntrue` or `a\n.foo`) stay method calls.
			continue
		}
		l.lineStart = false

		if b == ' ' || b == '\t' || b == '\r' || b == '\f' || b == '\v' {
			l.space = true
			l.pos++
			continue
		}
		if b == '\\' && l.pos+1 < len(l.src) {
			if l.src[l.pos+1] == '\n' {
				l.space = true
				l.pos++
				if err := l.newline(); err != nil {
					return err
				}
				continue
			}
			if l.src[l.pos+1] == '\r' && l.pos+2 < len(l.src) && l.src[l.pos+2] == '\n' {
				l.space = true
				l.pos += 2
				if err := l.newline(); err != nil {
					return err
				}
				continue
			}
		}

		if b == '#' {
			start, startLine := l.pos, l.line
			for l.pos < len(l.src) && l.src[l.pos] != '\n' {
				l.pos++
			}
			l.emit(rubyTokComment, start, startLine)
			continue
		}

		if stopAtBrace && b == '}' && len(l.brackets) == 0 {
			l.pos++
			return nil
		}

		if err := l.stepToken(); err != nil {
			return err
		}
	}
	if len(l.heredocs) > 0 {
		return errors.New("unterminated heredoc at EOF")
	}
	if stopAtBrace {
		return errors.New("unterminated string interpolation")
	}
	if len(l.brackets) > 0 {
		return errors.New("unclosed bracket")
	}
	return nil
}

func (l *rubyLexer) stepToken() error {
	start, startLine := l.pos, l.line
	b := l.src[l.pos]

	if l.methodNames > 0 && b != ';' {
		return l.stepMethodName(start, startLine)
	}
	if b == ',' && l.undefList {
		l.methodNames = 1
	} else {
		l.undefList = false
	}

	// In `def` or `.` method-name position, consume operator method names (`def ==`, `def self.==`, `obj.==(x)`).
	if l.afterDef || l.afterDot {
		if b != '(' && b != ';' {
			if n := rubyOperatorMethodLen(l.src[l.pos:]); n > 0 {
				// Avoid swallowing `::` as anything else; `rubyOperatorMethodLen` does not match `:`.
				l.pos += n
				l.emit(rubyTokIdent, start, startLine)
				l.afterDot, l.afterDef = false, false
				return nil
			}
		}
	}

	switch b {
	case ';':
		l.pos++
		l.emit(rubyTokSemi, start, startLine)
		l.afterDot, l.afterDef, l.afterClass = false, false, false
		return nil

	case '(', '[', '{':
		prev, ok := l.prevSignificant()
		closer, _ := rubyMatchingClose(b)
		l.brackets = append(l.brackets, rubyBracket{
			close:       string(closer),
			ternaryOpen: l.ternaryOpen,
			defParams:   b == '(' && ok && prev.AfterDef && !l.afterDef,
		})
		l.ternaryOpen = 0
		l.pos++
		l.emit(rubyTokPunct, start, startLine)
		l.afterDot, l.afterDef, l.afterClass = false, false, false
		return nil

	case ')', ']', '}':
		n := len(l.brackets) - 1
		if n < 0 || l.brackets[n].close != string(b) {
			return errors.New("unbalanced bracket")
		}
		opened := l.brackets[n]
		l.brackets = l.brackets[:n]
		l.ternaryOpen = opened.ternaryOpen
		l.pos++
		l.emit(rubyTokPunct, start, startLine)
		l.afterDot, l.afterDef, l.afterClass = false, false, false
		l.afterParams = opened.defParams
		return nil

	case ',':
		l.pos++
		l.emit(rubyTokPunct, start, startLine)
		l.afterDot, l.afterDef, l.afterClass = false, false, false
		return nil

	case '\'', '"', '`':
		if b == '`' && (l.afterDef || l.afterDot) {
			l.pos++
			l.emit(rubyTokIdent, start, startLine)
			l.afterDot, l.afterDef = false, false
			return nil
		}
		l.pos++
		interp := b != '\''
		if err := l.scanDelimited(b, b, false, interp, interp); err != nil {
			return err
		}
		l.emit(rubyTokString, start, startLine)
		l.afterDot, l.afterDef, l.afterClass = false, false, false
		return nil

	case '$':
		l.scanGlobalVar(start, startLine)
		l.afterDot, l.afterClass = false, false
		if l.afterDef {
			p := l.pos
			for p < len(l.src) && (l.src[p] == ' ' || l.src[p] == '\t') {
				p++
			}
			if p >= len(l.src) || l.src[p] != '.' {
				l.afterDef = false
			}
		}
		return nil

	case '@':
		l.scanAtVar(start, startLine)
		l.afterDot, l.afterClass = false, false
		if l.afterDef {
			p := l.pos
			for p < len(l.src) && (l.src[p] == ' ' || l.src[p] == '\t') {
				p++
			}
			if p >= len(l.src) || l.src[p] != '.' {
				l.afterDef = false
			}
		}
		return nil

	case ':':
		if l.pos+1 < len(l.src) && l.src[l.pos+1] == ':' {
			l.pos += 2
			l.emit(rubyTokOp, start, startLine)
			if !l.afterClass {
				l.afterDot = true
			}
			return nil
		}
		return l.stepColon(start, startLine)
	}

	if b >= '0' && b <= '9' {
		l.scanNumber(start, startLine)
		l.afterDot, l.afterDef, l.afterClass = false, false, false
		return nil
	}

	if rubyIsIdentStart(b) && rubyIsValidUTF8At(l.src, l.pos) {
		return l.stepIdent(start, startLine)
	}

	return l.stepOperator(start, startLine)
}

// stepMethodName scans one name after `alias` or `undef`. It is marked like the
// name after `def`, because `==` or `true` is not an operator or a value there.
func (l *rubyLexer) stepMethodName(start, startLine int) error {
	l.methodNames--
	l.afterDef = true
	before := len(l.tokens)
	var err error
	switch b := l.src[l.pos]; {
	case b == '$':
		l.scanGlobalVar(start, startLine)
	case b == ':' && l.pos+1 < len(l.src):
		l.pos++
		err = l.scanSymbolAfterColon(start, startLine)
	case rubyIsIdentStart(b) && rubyIsValidUTF8At(l.src, l.pos):
		err = l.stepIdent(start, startLine)
	default:
		if n := rubyOperatorMethodLen(l.src[l.pos:]); n > 0 {
			l.pos += n
			l.emit(rubyTokIdent, start, startLine)
		}
	}
	l.afterDef = false
	if err == nil && len(l.tokens) == before {
		return errors.New("unexpected method name after alias or undef")
	}
	return err
}

func (l *rubyLexer) stepColon(start, startLine int) error {
	state := l.exprEndState()
	l.pos++ // consume ':'
	hasNext := l.pos < len(l.src) && l.src[l.pos] != ' ' && l.src[l.pos] != '\t' && l.src[l.pos] != '\n' && l.src[l.pos] != '\r'
	if hasNext {
		// Inside an open ternary `cond ? x : y` or `cond ? x :y`, ':' after a value
		// closes the ternary branch; otherwise `:name` / `:"str"` / `:+` is a symbol.
		isTernarySep := l.ternaryOpen > 0 && state >= 0
		if !isTernarySep && (state == -1 || l.space) {
			before := len(l.tokens)
			if err := l.scanSymbolAfterColon(start, startLine); err != nil {
				return err
			}
			if len(l.tokens) > before {
				l.afterDot, l.afterDef, l.afterClass = false, false, false
				return nil
			}
		}
	}
	if l.ternaryOpen > 0 {
		l.ternaryOpen--
	}
	l.emit(rubyTokPunct, start, startLine)
	l.afterDot, l.afterDef, l.afterClass = false, false, false
	return nil
}

// canBeLabel reports whether a word with a colon right after it is a label. In
// `x ? a:b` and `x ? a.b:c` the colon belongs to the ternary.
func (l *rubyLexer) canBeLabel() bool {
	if l.afterDef || l.afterDot {
		return false
	}
	prev, ok := l.prevSignificant()
	return l.ternaryOpen == 0 || !ok || prev.Kind != rubyTokOp || prev.Text == "|" || prev.Text == "=>"
}

func (l *rubyLexer) stepIdent(start, startLine int) error {
	for l.pos < len(l.src) && rubyIsIdentCont(l.src[l.pos]) && rubyIsValidUTF8At(l.src, l.pos) {
		l.advanceChar()
	}
	// Trailing '?' or '!' is part of a method/predicate name unless followed by '=' (e.g. `a!=b`).
	if l.pos < len(l.src) && (l.src[l.pos] == '?' || l.src[l.pos] == '!') {
		if l.pos+1 >= len(l.src) || l.src[l.pos+1] != '=' {
			l.pos++
		}
	} else if l.afterDef && !l.afterDot && l.pos < len(l.src) && l.src[l.pos] == '=' {
		if l.pos+1 >= len(l.src) || (l.src[l.pos+1] != '=' && l.src[l.pos+1] != '>' && l.src[l.pos+1] != '~') {
			l.pos++
		}
	}
	word := string(l.src[start:l.pos])

	// Hash label `foo:` or `true:` (not `foo::`).
	if l.canBeLabel() && l.pos < len(l.src) && l.src[l.pos] == ':' && (l.pos+1 >= len(l.src) || l.src[l.pos+1] != ':') {
		l.pos++
		l.vars[word] = true
		l.emit(rubyTokLabel, start, startLine)
		l.afterClass = false
		return nil
	}

	if l.afterDot {
		l.emit(rubyTokIdent, start, startLine)
		l.afterDot = false
		if l.afterDef {
			p := l.pos
			for p < len(l.src) && (l.src[p] == ' ' || l.src[p] == '\t') {
				p++
			}
			if p >= len(l.src) || l.src[p] != '.' {
				l.afterDef = false
			}
		}
		return nil
	}

	if l.afterDef {
		l.emit(rubyTokIdent, start, startLine)
		p := l.pos
		for p < len(l.src) && (l.src[p] == ' ' || l.src[p] == '\t') {
			p++
		}
		// Only `self.foo`, `var.foo`, or `Const::foo` keeps afterDef alive for the method name.
		if p < len(l.src) && l.src[p] == '.' {
			return nil
		}
		if p+1 < len(l.src) && l.src[p] == ':' && l.src[p+1] == ':' && start < len(l.src) && l.src[start] >= 'A' && l.src[start] <= 'Z' {
			return nil
		}
		l.afterDef = false
		return nil
	}

	if rubyKeywords[word] {
		l.emit(rubyTokKeyword, start, startLine)
		l.afterClass = word == "class"
		if word == "def" {
			l.afterDef = true
		}
		if word == "end" {
			l.ternaryOpen = 0
		}
		if word == "alias" {
			l.methodNames = 2
		}
		if word == "undef" {
			l.methodNames, l.undefList = 1, true
		}
		return nil
	}

	l.emit(rubyTokIdent, start, startLine)
	if l.afterClass {
		p := l.pos
		for p < len(l.src) && (l.src[p] == ' ' || l.src[p] == '\t') {
			p++
		}
		if p+1 >= len(l.src) || l.src[p] != ':' || l.src[p+1] != ':' {
			l.afterClass = false
		}
	}
	return nil
}

func (l *rubyLexer) stepOperator(start, startLine int) error {
	b := l.src[l.pos]
	state := l.exprEndState()

	switch b {
	case '.':
		if l.pos+2 < len(l.src) && l.src[l.pos+1] == '.' && l.src[l.pos+2] == '.' {
			l.pos += 3
			l.emit(rubyTokOp, start, startLine)
			l.afterDot, l.afterDef, l.afterClass = false, false, false
			return nil
		}
		if l.pos+1 < len(l.src) && l.src[l.pos+1] == '.' {
			l.pos += 2
			l.emit(rubyTokOp, start, startLine)
			l.afterDot, l.afterDef, l.afterClass = false, false, false
			return nil
		}
		l.pos++
		l.emit(rubyTokPunct, start, startLine)
		l.afterDot = true
		return nil

	case '&':
		if l.pos+1 < len(l.src) && l.src[l.pos+1] == '.' {
			l.pos += 2
			l.emit(rubyTokPunct, start, startLine)
			l.afterDot = true
			return nil
		}
		if l.pos+2 < len(l.src) && l.src[l.pos+1] == '&' && l.src[l.pos+2] == '=' {
			l.pos += 3
			l.emit(rubyTokOp, start, startLine)
			l.afterDot, l.afterDef, l.afterClass = false, false, false
			return nil
		}
		if l.pos+1 < len(l.src) && l.src[l.pos+1] == '&' {
			l.pos += 2
			l.emit(rubyTokOp, start, startLine)
			l.afterDot, l.afterDef, l.afterClass = false, false, false
			return nil
		}
		if l.pos+1 < len(l.src) && l.src[l.pos+1] == '=' {
			l.pos += 2
		} else {
			l.pos++
		}
		l.emit(rubyTokOp, start, startLine)
		l.afterDot, l.afterDef, l.afterClass = false, false, false
		return nil

	case '|':
		if l.pos+2 < len(l.src) && l.src[l.pos+1] == '|' && l.src[l.pos+2] == '=' {
			l.pos += 3
			l.emit(rubyTokOp, start, startLine)
			l.afterDot, l.afterDef, l.afterClass = false, false, false
			return nil
		}
		if l.pos+1 < len(l.src) && l.src[l.pos+1] == '|' {
			l.pos += 2
			l.emit(rubyTokOp, start, startLine)
			l.afterDot, l.afterDef, l.afterClass = false, false, false
			return nil
		}
		if l.pos+1 < len(l.src) && l.src[l.pos+1] == '=' {
			l.pos += 2
		} else {
			l.pos++
		}
		l.emit(rubyTokOp, start, startLine)
		l.afterDot, l.afterDef, l.afterClass = false, false, false
		return nil

	case '/':
		return l.stepSlash(start, startLine, state)

	case '%':
		return l.stepPercent(start, startLine, state)

	case '?':
		return l.stepQuestion(start, startLine, state)

	case '<':
		if l.pos+1 < len(l.src) && l.src[l.pos+1] == '<' {
			return l.stepHeredocOrShift(start, startLine, state)
		}
		if l.pos+2 < len(l.src) && l.src[l.pos+1] == '=' && l.src[l.pos+2] == '>' {
			l.pos += 3
		} else if l.pos+1 < len(l.src) && l.src[l.pos+1] == '=' {
			l.pos += 2
		} else {
			l.pos++
		}
		l.emit(rubyTokOp, start, startLine)
		l.afterDot, l.afterDef, l.afterClass = false, false, false
		return nil
	}

	return l.stepSimpleOp(start, startLine)
}

func (l *rubyLexer) stepSlash(start, startLine, state int) error {
	if l.pos+1 < len(l.src) && l.src[l.pos+1] == '=' {
		// `/=` is compound assignment after a variable or identifier, or a regexp starting with `=` at expression start.
		if state >= 0 {
			l.pos += 2
			l.emit(rubyTokOp, start, startLine)
			l.afterDot, l.afterDef, l.afterClass = false, false, false
			return nil
		}
	}
	nextSpace := l.pos+1 >= len(l.src) || l.src[l.pos+1] == ' ' || l.src[l.pos+1] == '\t' || l.src[l.pos+1] == '\n' || l.src[l.pos+1] == '\r'
	isRegexp := false
	if state == -1 {
		isRegexp = true
	} else if state == 1 {
		isRegexp = false
	} else {
		// state == 0 (after bare method identifier `foo`):
		// `foo/x` or `foo / x` is division; `foo /x/` is ambiguous between regexp argument and division.
		if l.space && !nextSpace {
			return errors.New("ambiguous '/' after identifier")
		}
		isRegexp = false
	}
	if isRegexp {
		l.pos++ // consume '/'
		if err := l.scanDelimited('/', '/', false, true, true); err != nil {
			return err
		}
		l.scanRegexpFlags()
		l.emit(rubyTokRegexp, start, startLine)
		l.afterDot, l.afterDef, l.afterClass = false, false, false
		return nil
	}
	l.pos++
	l.emit(rubyTokOp, start, startLine)
	l.afterDot, l.afterDef, l.afterClass = false, false, false
	return nil
}

func (l *rubyLexer) stepPercent(start, startLine, state int) error {
	if state >= 0 && l.pos+1 < len(l.src) && l.src[l.pos+1] == '=' {
		l.pos += 2
		l.emit(rubyTokOp, start, startLine)
		l.afterDot, l.afterDef, l.afterClass = false, false, false
		return nil
	}
	nextSpace := l.pos+1 >= len(l.src) || l.src[l.pos+1] == ' ' || l.src[l.pos+1] == '\t' || l.src[l.pos+1] == '\n' || l.src[l.pos+1] == '\r'
	if state == 1 {
		l.pos++
		l.emit(rubyTokOp, start, startLine)
		l.afterDot, l.afterDef, l.afterClass = false, false, false
		return nil
	}
	if state == 0 {
		// `foo%x` or `foo % x` is modulo; `foo %w[a]` or `foo %(a)` is percent literal or ambiguous.
		if !l.space || nextSpace {
			l.pos++
			l.emit(rubyTokOp, start, startLine)
			l.afterDot, l.afterDef, l.afterClass = false, false, false
			return nil
		}
		// `foo %...` with space before and non-space after: unambiguous for `%q/%Q/%w/%W/%i/%I/%r/%x/%s` + non-alnum, ambiguous otherwise.
		if l.pos+2 < len(l.src) {
			t := l.src[l.pos+1]
			d := l.src[l.pos+2]
			isTyped := (t == 'q' || t == 'Q' || t == 'w' || t == 'W' || t == 'i' || t == 'I' || t == 'r' || t == 'x' || t == 's') && d >= 0x21 && d < 0x7f && !rubyIsIdentCont(d)
			if !isTyped || l.afterVariable() {
				return errors.New("ambiguous '%' after identifier")
			}
		} else {
			return errors.New("ambiguous '%' after identifier")
		}
	}
	kind, ok, err := l.tryPercentLiteral()
	if err != nil {
		return err
	}
	if ok {
		l.emit(kind, start, startLine)
		l.afterDot, l.afterDef, l.afterClass = false, false, false
		return nil
	}
	l.pos++
	l.emit(rubyTokOp, start, startLine)
	l.afterDot, l.afterDef, l.afterClass = false, false, false
	return nil
}

func (l *rubyLexer) stepQuestion(start, startLine, state int) error {
	nextSpace := l.pos+1 >= len(l.src) || l.src[l.pos+1] == ' ' || l.src[l.pos+1] == '\t' || l.src[l.pos+1] == '\n' || l.src[l.pos+1] == '\r'
	if nextSpace || state == 1 {
		l.pos++
		l.ternaryOpen++
		l.emit(rubyTokOp, start, startLine)
		l.afterDot, l.afterDef, l.afterClass = false, false, false
		return nil
	}
	// If `?` is followed by a multi-character identifier (`?foo`), Ruby treats `?` as ternary, not a char literal,
	// unless it's an escape `?\...` or single character followed by non-ident char.
	isSingleChar := true
	if l.src[l.pos+1] != '\\' {
		p := l.pos + 1
		if l.src[p] < 0x80 {
			p++
		} else {
			_, w := utf8.DecodeRune(l.src[p:])
			if w <= 0 {
				w = 1
			}
			p += w
		}
		if p < len(l.src) && rubyIsIdentCont(l.src[p]) {
			isSingleChar = false
		}
	}
	if !isSingleChar {
		if state == -1 {
			return errors.New("invalid character literal")
		}
		l.pos++
		l.ternaryOpen++
		l.emit(rubyTokOp, start, startLine)
		l.afterDot, l.afterDef, l.afterClass = false, false, false
		return nil
	}
	if state == 0 && l.space {
		return errors.New("ambiguous '?' after identifier")
	}
	if state == 0 && !l.space {
		l.pos++
		l.ternaryOpen++
		l.emit(rubyTokOp, start, startLine)
		l.afterDot, l.afterDef, l.afterClass = false, false, false
		return nil
	}
	l.pos++ // consume '?'
	if err := l.scanCharLiteral(); err != nil {
		return err
	}
	l.emit(rubyTokString, start, startLine)
	l.afterDot, l.afterDef, l.afterClass = false, false, false
	return nil
}

func (l *rubyLexer) stepHeredocOrShift(start, startLine, state int) error {
	if l.pos+2 < len(l.src) && l.src[l.pos+2] == '=' {
		l.pos += 3
		l.emit(rubyTokOp, start, startLine)
		l.afterDot, l.afterDef, l.afterClass = false, false, false
		return nil
	}
	if l.afterClass {
		l.pos += 2
		l.emit(rubyTokOp, start, startLine)
		l.afterDot, l.afterDef, l.afterClass = false, false, false
		return nil
	}
	if state == 1 {
		l.pos += 2
		l.emit(rubyTokOp, start, startLine)
		l.afterDot, l.afterDef, l.afterClass = false, false, false
		return nil
	}
	if state == 0 {
		// `foo<<x` or `foo << x` is shift; `foo <<A` / `foo <<-A` / `foo <<~A` / `foo <<'A'` is ambiguous or heredoc.
		nextSpace := l.pos+2 >= len(l.src) || l.src[l.pos+2] == ' ' || l.src[l.pos+2] == '\t' || l.src[l.pos+2] == '\n' || l.src[l.pos+2] == '\r'
		if !l.space || nextSpace {
			l.pos += 2
			l.emit(rubyTokOp, start, startLine)
			l.afterDot, l.afterDef, l.afterClass = false, false, false
			return nil
		}
		// `foo <<~A` or `foo <<'A'` / `foo <<"A"` / `foo <<`A`` is unambiguously a heredoc;
		// `foo <<A` and `foo <<-A` could be command argument with heredoc or shift/unary minus.
		c2 := l.src[l.pos+2]
		if (c2 != '~' && c2 != '\'' && c2 != '"' && c2 != '`') || l.afterVariable() {
			return errors.New("ambiguous '<<' after identifier")
		}
	}
	hd, ok, err := l.parseHeredocHeader()
	if err != nil {
		return err
	}
	if ok {
		l.heredocs = append(l.heredocs, hd)
		l.emit(rubyTokString, start, startLine)
		l.afterDot, l.afterDef, l.afterClass = false, false, false
		return nil
	}
	l.pos += 2
	l.emit(rubyTokOp, start, startLine)
	l.afterDot, l.afterDef, l.afterClass = false, false, false
	return nil
}

func (l *rubyLexer) stepSimpleOp(start, startLine int) error {
	for _, op := range []string{
		"===", "**=", ">>=", "=>", "->", "==", "!=", "=~", "!~", ">=", "**", ">>",
		"+=", "-=", "*=", "^=",
	} {
		if bytes.HasPrefix(l.src[l.pos:], []byte(op)) {
			l.pos += len(op)
			l.emit(rubyTokOp, start, startLine)
			l.afterDot, l.afterDef, l.afterClass = false, false, false
			return nil
		}
	}
	b := l.src[l.pos]
	switch b {
	case '+', '-', '*', '>', '=', '!', '~', '^':
		l.pos++
		l.emit(rubyTokOp, start, startLine)
		l.afterDot, l.afterDef, l.afterClass = false, false, false
		return nil
	}
	// Any unrecognized byte (or UTF-8 character outside identifiers) fails closed so we do not invent sites on garbage bytes.
	return errors.New("unexpected character in Ruby source")
}

func rubyPrevNonComment(tokens []rubyToken, idx int) (rubyToken, int, bool) {
	for i := idx - 1; i >= 0; i-- {
		if tokens[i].Kind != rubyTokComment {
			return tokens[i], i, true
		}
	}
	return rubyToken{}, -1, false
}

func rubyNextNonComment(tokens []rubyToken, idx int) (rubyToken, int, bool) {
	for i := idx + 1; i < len(tokens); i++ {
		if tokens[i].Kind != rubyTokComment {
			return tokens[i], i, true
		}
	}
	return rubyToken{}, -1, false
}

// rubyNextExprToken returns the next token ignoring comments and newlines (since Ruby allows line breaks after binary operators).
func rubyNextExprToken(tokens []rubyToken, idx int) (rubyToken, int, bool) {
	for i := idx + 1; i < len(tokens); i++ {
		k := tokens[i].Kind
		if k != rubyTokComment && k != rubyTokNewline {
			return tokens[i], i, true
		}
	}
	return rubyToken{}, -1, false
}

// rubyOperandEndState classifies whether a token ends a value operand:
// 1 = definitely a value operand, 0 = bare identifier or ambiguous keyword, -1 = not an operand.
func rubyOperandEndState(tok rubyToken) int {
	if tok.AfterDef {
		return -1
	}
	switch tok.Kind {
	case rubyTokInt, rubyTokFloat, rubyTokString, rubyTokSymbol, rubyTokRegexp:
		return 1
	case rubyTokPunct:
		if tok.Text == ")" || tok.Text == "]" || tok.Text == "}" {
			return 1
		}
		return -1
	case rubyTokKeyword:
		switch tok.Text {
		case "self", "true", "false", "nil", "end", "__FILE__", "__LINE__", "__ENCODING__":
			return 1
		case "super", "defined?", "yield":
			return 0
		}
		return -1
	case rubyTokIdent:
		if tok.AfterDot {
			return 0
		}
		if len(tok.Text) > 0 && (tok.Text[0] == '@' || tok.Text[0] == '$' || (tok.Text[0] >= 'A' && tok.Text[0] <= 'Z')) {
			return 1
		}
		return 0
	}
	return -1
}

func rubyCanStartOperand(tok rubyToken) bool {
	switch tok.Kind {
	case rubyTokInt, rubyTokFloat, rubyTokString, rubyTokSymbol, rubyTokRegexp, rubyTokIdent:
		return true
	case rubyTokPunct:
		return tok.Text == "(" || tok.Text == "[" || tok.Text == "{"
	case rubyTokOp:
		return tok.Text == "!" || tok.Text == "~" || tok.Text == "+" || tok.Text == "-" || tok.Text == "::"
	case rubyTokKeyword:
		switch tok.Text {
		case "self", "true", "false", "nil", "super", "yield", "defined?", "not", "if", "unless", "case", "begin", "__FILE__", "__LINE__", "__ENCODING__":
			return true
		}
	}
	return false
}

// rubyIsClearlyBinary checks that op sits between two operands with unambiguous spacing:
// either whitespace on both sides, or no whitespace on either side with a definite or identifier operand directly before.
func rubyIsClearlyBinary(tokens []rubyToken, idx int, blockPipe []bool) bool {
	tok := tokens[idx]
	if tok.AfterDot || tok.AfterDef || tok.AfterClass {
		return false
	}
	prev, prevIdx, ok := rubyPrevNonComment(tokens, idx)
	if !ok || blockPipe[prevIdx] || rubyOperandEndState(prev) < 0 {
		return false
	}
	next, nextIdx, ok := rubyNextExprToken(tokens, idx)
	if !ok || blockPipe[nextIdx] || !rubyCanStartOperand(next) {
		return false
	}
	// If the preceding operand is a bare identifier/command-capable keyword (state 0) and there is
	// whitespace before the operator, `foo *x`, `foo -1`, `foo +1`, `foo /x/` are ambiguous unless
	// there is also whitespace after the operator.
	spaceAfter := tok.SpaceAfter || nextIdx > idx+1
	if tok.SpaceBefore && spaceAfter {
		return true
	}
	if !tok.SpaceBefore && !spaceAfter {
		// Reject `return+1`, `else-1` etc. (already excluded because rubyOperandEndState < 0).
		return true
	}
	return false
}

func rubyIsBlockOpener(tokens []rubyToken, idx int) bool {
	prev, _, ok := rubyPrevNonComment(tokens, idx)
	if !ok {
		return false
	}
	if prev.Kind == rubyTokKeyword && prev.Text == "do" {
		return true
	}
	if prev.Kind == rubyTokPunct && prev.Text == "{" {
		return true
	}
	if prev.Kind == rubyTokOp && prev.Text == "->" {
		return true
	}
	return false
}

// rubyTrackBlockParams returns two boolean slices:
// blockPipe marks `|` tokens that open or close block parameter lists,
// and inParamHead marks tokens at parenDepth 0 inside `|...|` (parameter names/splats, not default-value expressions).
func rubyTrackBlockParams(tokens []rubyToken) (blockPipe []bool, inParamHead []bool) {
	blockPipe = make([]bool, len(tokens))
	inParamHead = make([]bool, len(tokens))
	inParams := false
	afterAssign := false
	parenDepth := 0
	for i, tok := range tokens {
		if inParams {
			if tok.Kind == rubyTokPunct {
				switch tok.Text {
				case "(", "[", "{":
					parenDepth++
				case ")", "]", "}":
					if parenDepth > 0 {
						parenDepth--
					} else {
						inParams = false
					}
				case ",":
					if parenDepth == 0 {
						afterAssign = false
						inParamHead[i] = true
					}
				}
			} else if tok.Kind == rubyTokOp && tok.Text == "|" && parenDepth == 0 {
				blockPipe[i] = true
				inParams = false
				afterAssign = false
			} else if tok.Kind == rubyTokOp && tok.Text == "=" && parenDepth == 0 {
				afterAssign = true
			} else if tok.Kind == rubyTokSemi && parenDepth == 0 {
				afterAssign = false
				inParamHead[i] = true
			} else if parenDepth == 0 && !afterAssign {
				inParamHead[i] = true
			}
			continue
		}
		if tok.Kind == rubyTokOp && tok.Text == "|" && rubyIsBlockOpener(tokens, i) {
			blockPipe[i] = true
			inParams = true
			afterAssign = false
			parenDepth = 0
		}
	}
	return blockPipe, inParamHead
}

// rubyTrackSigs marks the tokens of Sorbet signatures (`sig { ... }`), which
// say nothing about what the program does.
func rubyTrackSigs(tokens []rubyToken) []bool {
	closer := make([]int, len(tokens))
	var open []int
	for i, tok := range tokens {
		if tok.Kind != rubyTokPunct {
			continue
		}
		switch tok.Text {
		case "(", "[", "{":
			open = append(open, i)
		case ")", "]", "}":
			if n := len(open) - 1; n >= 0 {
				closer[open[n]] = i
				open = open[:n]
			}
		}
	}
	marks := make([]bool, len(tokens))
	for i := 0; i < len(tokens); i++ {
		if tokens[i].Kind != rubyTokIdent || tokens[i].Text != "sig" || tokens[i].AfterDef {
			continue
		}
		next, j, ok := rubyNextNonComment(tokens, i)
		if ok && next.Kind == rubyTokPunct && next.Text == "(" {
			next, j, ok = rubyNextNonComment(tokens, closer[j])
		}
		if !ok {
			continue
		}
		end := -1
		if next.Kind == rubyTokPunct && next.Text == "{" {
			end = closer[j]
		} else if next.Kind == rubyTokKeyword && next.Text == "do" {
			end = rubyMatchingEnd(tokens, j)
		}
		for ; i <= end; i++ {
			marks[i] = true
		}
		if end >= 0 {
			i = end
		}
	}
	return marks
}

// rubyMatchingEnd returns the `end` of the `do` at idx, or the last token when
// there is none.
func rubyMatchingEnd(tokens []rubyToken, idx int) int {
	depth := 0
	for i := idx; i < len(tokens); i++ {
		if tokens[i].Kind != rubyTokKeyword {
			continue
		}
		switch tokens[i].Text {
		case "do", "begin", "case":
			depth++
		case "end":
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return len(tokens) - 1
}

func rubyTrackSuperclassLessThan(tokens []rubyToken) []bool {
	skip := make([]bool, len(tokens))
	for i := 0; i < len(tokens); i++ {
		if tokens[i].Kind != rubyTokKeyword || tokens[i].Text != "class" || tokens[i].AfterDot || tokens[i].AfterDef {
			continue
		}
		// If followed by `<<`, this is `class << expr`, not `class Name < Base`.
		next, j, ok := rubyNextNonComment(tokens, i)
		if !ok || (next.Kind == rubyTokOp && next.Text == "<<") {
			continue
		}
		// Walk over constant path (`A`, `::A`, `A::B`, `self::A` etc.) on the class header.
		k := j
		for k < len(tokens) {
			tk := tokens[k]
			if tk.Kind == rubyTokComment {
				k++
				continue
			}
			if tk.Kind == rubyTokIdent || (tk.Kind == rubyTokOp && tk.Text == "::") || (tk.Kind == rubyTokKeyword && tk.Text == "self") {
				k++
				continue
			}
			if tk.Kind == rubyTokOp && tk.Text == "<" {
				skip[k] = true
			}
			break
		}
	}
	return skip
}

var rubyRelSwaps = map[string]string{
	"<":  ">=",
	">=": "<",
	">":  "<=",
	"<=": ">",
	"==": "!=",
	"!=": "==",
}

var rubyArithSwaps = map[string]string{
	"+": "-",
	"-": "+",
	"*": "/",
	"/": "*",
}

func rubyParseIntLiteral(raw string) (int64, bool) {
	if raw == "" || raw[0] == '_' || raw[len(raw)-1] == '_' {
		return 0, false
	}
	// Skip legacy 0-prefixed octal literals (e.g. 0755, 0_7). Plain "0" is decimal 0.
	if len(raw) > 1 && raw[0] == '0' {
		c := raw[1]
		if (c >= '0' && c <= '9') || c == '_' {
			return 0, false
		}
	}
	base := 10
	digits := raw
	if len(raw) >= 2 && raw[0] == '0' {
		switch raw[1] {
		case 'x', 'X':
			base = 16
			digits = raw[2:]
		case 'b', 'B':
			base = 2
			digits = raw[2:]
		case 'o', 'O':
			base = 8
			digits = raw[2:]
		case 'd', 'D':
			base = 10
			digits = raw[2:]
		}
	}
	if digits == "" || digits[0] == '_' || strings.Contains(digits, "__") {
		return 0, false
	}
	clean := strings.ReplaceAll(digits, "_", "")
	if clean == "" {
		return 0, false
	}
	v, err := strconv.ParseInt(clean, base, 64)
	if err != nil || v == math.MaxInt64 {
		return 0, false
	}
	return v, true
}

func rubyCollectTokenSites(src []byte, tokens []rubyToken, add func(line, offset int, before, after, family string)) {
	blockPipe, inParamHead := rubyTrackBlockParams(tokens)
	superLT := rubyTrackSuperclassLessThan(tokens)
	sigs := rubyTrackSigs(tokens)
	for i, tok := range tokens {
		if inParamHead[i] || superLT[i] || sigs[i] {
			continue
		}
		switch tok.Kind {
		case rubyTokOp:
			if after, ok := rubyRelSwaps[tok.Text]; ok {
				if rubyIsClearlyBinary(tokens, i, blockPipe) {
					add(tok.Line, tok.Offset, tok.Text, after, "relational-swap")
				}
				continue
			}
			if after, ok := rubyArithSwaps[tok.Text]; ok {
				if rubyIsClearlyBinary(tokens, i, blockPipe) {
					prev, _, _ := rubyPrevNonComment(tokens, i)
					next, _, _ := rubyNextExprToken(tokens, i)
					if prev.Kind != rubyTokString && next.Kind != rubyTokString {
						add(tok.Line, tok.Offset, tok.Text, after, "arithmetic-swap")
					}
				}
				continue
			}
			if tok.Text == "&&" || tok.Text == "||" {
				if tok.Text == "||" && rubyIsBlockOpener(tokens, i) {
					continue
				}
				if tok.AfterDot || tok.AfterDef {
					continue
				}
				prev, prevIdx, ok1 := rubyPrevNonComment(tokens, i)
				next, _, ok2 := rubyNextExprToken(tokens, i)
				if ok1 && ok2 && !blockPipe[prevIdx] && rubyOperandEndState(prev) >= 0 && rubyCanStartOperand(next) {
					after := "||"
					if tok.Text == "||" {
						after = "&&"
					}
					add(tok.Line, tok.Offset, tok.Text, after, "boolean-negation")
				}
				continue
			}
			if tok.Text == "!" {
				if tok.AfterDot || tok.AfterDef {
					continue
				}
				// Never touch !! (skip both).
				if prev, _, ok := rubyPrevNonComment(tokens, i); ok && prev.Kind == rubyTokOp && prev.Text == "!" {
					continue
				}
				if next, _, ok := rubyNextNonComment(tokens, i); ok {
					if next.Kind == rubyTokOp && next.Text == "!" {
						continue
					}
					if rubyCanStartOperand(next) && !rubyIsOpenBrace(next) && rubyCanDropBang(tokens, i) {
						add(tok.Line, tok.Offset, "!", "", "boolean-negation")
					}
				}
				continue
			}

		case rubyTokKeyword:
			if tok.AfterDot || tok.AfterDef {
				continue
			}
			switch tok.Text {
			case "and", "or":
				prev, prevIdx, ok1 := rubyPrevNonComment(tokens, i)
				next, _, ok2 := rubyNextExprToken(tokens, i)
				if ok1 && ok2 && !blockPipe[prevIdx] && rubyOperandEndState(prev) >= 0 && rubyCanStartOperand(next) {
					after := "or"
					if tok.Text == "or" {
						after = "and"
					}
					add(tok.Line, tok.Offset, tok.Text, after, "boolean-negation")
				}
			case "not":
				// `not X` removes "not ". `not(x)` without a space after `not` is skipped.
				if tok.End < len(src) && src[tok.End] == ' ' {
					if next, _, ok := rubyNextNonComment(tokens, i); ok && next.Line == tok.Line && rubyCanStartOperand(next) && !rubyIsOpenBrace(next) {
						add(tok.Line, tok.Offset, "not ", "", "boolean-negation")
					}
				}
			case "true", "false":
				if rubyIsEmptyLoopBody(tokens, i, blockPipe) {
					continue
				}
				after := "true"
				if tok.Text == "true" {
					after = "false"
				}
				add(tok.Line, tok.Offset, tok.Text, after, "constant-replacement")
			}

		case rubyTokInt:
			if v, ok := rubyParseIntLiteral(tok.Text); ok && !rubyIsEmptyLoopBody(tokens, i, blockPipe) {
				add(tok.Line, tok.Offset, tok.Text, strconv.FormatInt(v+1, 10), "constant-replacement")
			}
		}
	}
}

func rubyIsOpenBrace(tok rubyToken) bool {
	return tok.Kind == rubyTokPunct && tok.Text == "{"
}

// rubyCanDropBang reports whether the tokens around the `!` at idx stay apart
// without it. In `x ?!y : z` and `a:!:b` they would join into other tokens.
func rubyCanDropBang(tokens []rubyToken, idx int) bool {
	prev, _, ok := rubyPrevNonComment(tokens, idx)
	if !ok || prev.End < tokens[idx].Offset || prev.Kind == rubyTokNewline || prev.Kind == rubyTokSemi {
		return true
	}
	switch prev.Text {
	case "(", "[", "{", ",", "&&", "||", "=", "|":
		return true
	}
	return false
}

// rubyIsEmptyLoopBody reports whether the literal at idx is the whole body of a
// modifier loop (`1 while x.sub!(a, b)`), where its value is never used.
func rubyIsEmptyLoopBody(tokens []rubyToken, idx int, blockPipe []bool) bool {
	next, _, ok := rubyNextNonComment(tokens, idx)
	if !ok || next.Kind != rubyTokKeyword || (next.Text != "while" && next.Text != "until") {
		return false
	}
	prev, prevIdx, ok := rubyPrevNonComment(tokens, idx)
	if !ok || blockPipe[prevIdx] {
		return true
	}
	switch prev.Kind {
	case rubyTokNewline, rubyTokSemi:
		return true
	case rubyTokPunct:
		return prev.Text == "(" || prev.Text == "{"
	case rubyTokKeyword:
		switch prev.Text {
		case "do", "then", "else", "begin", "ensure":
			return true
		}
	}
	return false
}

var rubySkippedCallHeads = map[string]bool{
	"super":            true,
	"yield":            true,
	"raise":            true,
	"require":          true,
	"require_relative": true,
	"def":              true,
	"class":            true,
	"module":           true,
	"alias":            true,
	"undef":            true,
	"defined?":         true,
}

func rubyLineHasBackslashContinuation(src []byte, lineEnd int) bool {
	// lineEnd sits at '\n' or len(src). Walk back over '\r' and spaces/tabs?
	// In Ruby, a backslash continuation is '\' immediately before '\n' or '\r\n'.
	p := lineEnd
	if p > 0 && p <= len(src) && src[p-1] == '\r' {
		p--
	}
	return p > 0 && src[p-1] == '\\'
}

func rubyPrevLineContinuesInto(src []byte, stmtOffset int) bool {
	// Walk backward from stmtOffset over horizontal whitespace to the preceding '\n'.
	p := stmtOffset
	for p > 0 && (src[p-1] == ' ' || src[p-1] == '\t' || src[p-1] == '\f' || src[p-1] == '\v') {
		p--
	}
	if p == 0 || (p == len(rubyBOM) && bytes.HasPrefix(src, rubyBOM)) {
		return false
	}
	if src[p-1] != '\n' {
		return true // another token or ';' was on the same physical line
	}
	return rubyLineHasBackslashContinuation(src, p-1)
}

func rubyCollectStatementSites(src []byte, tokens []rubyToken, add func(line, offset int, before, after, family string)) {
	defParamHead := rubyTrackDefParamLines(tokens)
	sigs := rubyTrackSigs(tokens)
	// Track bracket depth across the entire token stream and examine physical lines.
	depth := 0
	i := 0
	for i < len(tokens) {
		// Skip leading newlines and comments between lines.
		if tokens[i].Kind == rubyTokNewline || tokens[i].Kind == rubyTokComment {
			i++
			continue
		}
		lineStartDepth := depth
		lineNum := tokens[i].Line
		startIdx := i
		// Advance to the end of this physical line (up to rubyTokNewline or EOF), updating depth.
		for i < len(tokens) && tokens[i].Kind != rubyTokNewline {
			if tokens[i].Kind == rubyTokPunct {
				switch tokens[i].Text {
				case "(", "[", "{":
					depth++
				case ")", "]", "}":
					if depth > 0 {
						depth--
					}
				}
			}
			// If a multi-line token (e.g. multi-line string or heredoc) spans past lineNum,
			// consume through the end of whatever line it finishes on so we stay aligned to physical lines.
			if tokens[i].EndLine > lineNum {
				lineNum = tokens[i].EndLine
			}
			i++
		}
		endIdx := i // points to rubyTokNewline or len(tokens)
		if lineStartDepth != 0 || depth != 0 || defParamHead[startIdx] || sigs[startIdx] {
			continue
		}
		rubyCheckSingleLineCall(src, tokens, startIdx, endIdx, add)
	}
}

func rubyTrackDefParamLines(tokens []rubyToken) []bool {
	marks := make([]bool, len(tokens))
	inDef := false
	for i, tok := range tokens {
		if tok.Kind == rubyTokNewline || tok.Kind == rubyTokSemi {
			inDef = false
		} else if tok.Kind == rubyTokKeyword && tok.Text == "def" && !tok.AfterDot && !tok.AfterDef {
			inDef = true
		}
		marks[i] = inDef
	}
	return marks
}

func rubyCheckSingleLineCall(src []byte, tokens []rubyToken, startIdx, endIdx int, add func(line, offset int, before, after, family string)) {
	// Collect non-comment tokens on this physical line.
	var lineToks []rubyToken
	for k := startIdx; k < endIdx; k++ {
		if tokens[k].Kind == rubyTokComment {
			continue
		}
		if tokens[k].Kind == rubyTokSemi {
			return
		}
		lineToks = append(lineToks, tokens[k])
	}
	if len(lineToks) < 3 {
		return
	}
	first := lineToks[0]
	last := lineToks[len(lineToks)-1]
	if first.Line != last.EndLine {
		return
	}
	// Ensure the statement truly starts its physical line (not after ';', and not after a backslash-continued line)
	// and ends its physical line without a backslash continuation.
	if rubyPrevLineContinuesInto(src, first.Offset) {
		return
	}
	lineEnd := len(src)
	if endIdx < len(tokens) && tokens[endIdx].Kind == rubyTokNewline {
		// The line break also covers the bodies of the heredocs the line opens,
		// which would be left behind as code.
		if tokens[endIdx].End > tokens[endIdx].Offset+1 {
			return
		}
		lineEnd = tokens[endIdx].Offset
	} else {
		for p := last.End; p < len(src); p++ {
			if src[p] == '\n' {
				lineEnd = p
				break
			}
		}
	}
	if rubyLineHasBackslashContinuation(src, lineEnd) {
		return
	}
	// Check previous non-blank, non-comment token does not continue an expression into this line (e.g. trailing '.', '+', '=', 'and', 'return').
	for p := startIdx - 1; p >= 0; p-- {
		pk := tokens[p].Kind
		if pk == rubyTokNewline || pk == rubyTokComment {
			continue
		}
		if (pk == rubyTokPunct && (tokens[p].Text == "." || tokens[p].Text == "&." || tokens[p].Text == "," || tokens[p].Text == ":")) || pk == rubyTokOp || pk == rubyTokLabel {
			return
		}
		if pk == rubyTokKeyword {
			switch tokens[p].Text {
			case "and", "or", "not", "return", "break", "next", "if", "unless", "elsif", "while", "until", "when", "in", "rescue":
				return
			}
		}
		break
	}
	// Check the next non-blank line does not start with `.` or `&.`, or with a
	// logical operator, which continues the line above from Ruby 4.0 on.
	for n := endIdx; n < len(tokens); n++ {
		nk := tokens[n].Kind
		if nk == rubyTokNewline || nk == rubyTokComment {
			continue
		}
		if nk == rubyTokPunct && (tokens[n].Text == "." || tokens[n].Text == "&.") {
			return
		}
		if (nk == rubyTokOp || nk == rubyTokKeyword) && slices.Contains([]string{"&&", "||", "and", "or"}, tokens[n].Text) {
			return
		}
		break
	}

	// Match `name(.name)*(...)`:
	// First token must be a plain identifier (not @ivar, $gvar, keyword, or skipped call head).
	if first.Kind != rubyTokIdent || first.AfterDef || first.AfterClass || first.AfterDot {
		return
	}
	if first.Text == "" || first.Text[0] == '@' || first.Text[0] == '$' || strings.HasSuffix(first.Text, "=") {
		return
	}
	if rubySkippedCallHeads[first.Text] && lineToks[1].Kind == rubyTokPunct && lineToks[1].Text == "(" {
		return
	}

	// Sorbet assertions (`T.let(x, A)`) are for the type checker.
	if first.Text == "T" && lineToks[1].Text == "." {
		return
	}
	// Without its assignment a name later in the method can read as a call.
	for _, tk := range lineToks {
		if tk.Kind == rubyTokOp && rubyIsAssignment(tk.Text) {
			return
		}
	}

	pos := 1
	for pos+1 < len(lineToks) && lineToks[pos].Kind == rubyTokPunct && lineToks[pos].Text == "." {
		member := lineToks[pos+1]
		if member.Kind != rubyTokIdent && member.Kind != rubyTokKeyword {
			return
		}
		if strings.HasSuffix(member.Text, "=") || rubyOperatorMethodLen([]byte(member.Text)) > 0 {
			return
		}
		pos += 2
	}
	// Next token must be explicit `(` attached directly to the callee (`foo(x)`, not `foo (x)`).
	if pos >= len(lineToks) || lineToks[pos].Kind != rubyTokPunct || lineToks[pos].Text != "(" || lineToks[pos].SpaceBefore {
		return
	}
	// Match balanced parentheses and require the matching `)` to be the very last token on the line.
	parenDepth := 0
	innerDepth := 0
	for k := pos; k < len(lineToks); k++ {
		tk := lineToks[k]
		if tk.Kind == rubyTokPunct {
			switch tk.Text {
			case "(":
				if k == pos {
					parenDepth = 1
				} else {
					parenDepth++
				}
			case ")":
				parenDepth--
				if parenDepth == 0 {
					if k != len(lineToks)-1 || innerDepth != 0 {
						return
					}
					before := string(src[first.Offset:last.End])
					add(first.Line, first.Offset, before, "nil", "statement-removal")
					return
				}
			case "[", "{":
				innerDepth++
			case "]", "}":
				innerDepth--
				if innerDepth < 0 {
					return
				}
			}
		}
	}
}

// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type jsDialect int

const (
	jsDialectJS jsDialect = iota
	jsDialectTS
	jsDialectTSX
)

func jsDialectFor(name string) jsDialect {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".ts", ".mts", ".cts":
		return jsDialectTS
	case ".tsx":
		return jsDialectTSX
	default:
		return jsDialectJS
	}
}

// jsDeclarationsOnly reports whether the path names type declarations, which
// have no runtime code: TypeScript .d.ts files and Flow's flow-typed directory.
func jsDeclarationsOnly(name string, dialect jsDialect) bool {
	parts := strings.Split(filepath.ToSlash(name), "/")
	if slices.Contains(parts[:len(parts)-1], "flow-typed") {
		return true
	}
	return dialect == jsDialectTS && strings.Contains(strings.ToLower(parts[len(parts)-1]), ".d.")
}

type jsTokKind int

const (
	jsTokIdent jsTokKind = iota
	jsTokNumber
	jsTokString
	jsTokTemplate
	jsTokRegex
	jsTokJSX
	jsTokPrivate
	jsTokPunct
	jsTokUnknown
)

type jsToken struct {
	kind          jsTokKind
	text          string
	offset        int
	end           int
	line          int
	newlineBefore bool
	spaceBefore   bool
	spaceAfter    bool
	postfix       bool // '!', '++' or '--' after its operand
	match         int  // index of the partner bracket, or -1

	// Set by jsMarkContexts.
	inType    bool // a type, a declaration without runtime code, or doubtful
	noValue   bool // in an object literal or class body, before the ':' or '=' of the member
	stmtStart bool // first token of a statement
	bodyEnd   bool // '}' of a block or class body, not of an object literal
	castEnd   bool // '>' of a type assertion `<T>x`: an operand follows
	concat    bool // a string literal comes earlier in the same chain of operands
}

func (t jsToken) is(text string) bool {
	return t.kind == jsTokPunct && t.text == text
}

func (t jsToken) isIdent(text string) bool {
	return t.kind == jsTokIdent && t.text == text
}

// jsSites lists every operator site of the named families in one JavaScript or
// TypeScript file whose line is in changed (FIH-V1-003).
func jsSites(name string, src []byte, changed lineSet, families []string) ([]fault, error) {
	dialect := jsDialectFor(name)
	if jsDeclarationsOnly(name, dialect) {
		return nil, nil
	}
	tokens, err := jsLex(src, dialect)
	if err != nil {
		return nil, err
	}
	// Flow types are not parsed, so a literal in such a file may be a type.
	constants := jsMarkContexts(tokens, dialect) && (dialect != jsDialectJS || !bytes.Contains(src, []byte("@flow")))

	var sites []fault
	add := func(tok jsToken, before, after, family string) {
		if changed[tok.line] && slices.Contains(families, family) {
			sites = append(sites, fault{
				Path:     name,
				Line:     tok.line,
				Offset:   tok.offset,
				Before:   before,
				After:    after,
				Operator: family,
			})
		}
	}
	for i, tok := range tokens {
		if tok.inType || tok.noValue {
			continue
		}
		if end, ok := jsCallStmtEnd(tokens, i); ok {
			add(tok, string(src[tok.offset:tokens[end].end]), ";", "statement-removal")
		}
		if after, family := jsTokenEdit(tokens, i); family != "" &&
			(constants || family != "constant-replacement") && !jsEditJoins(src, tokens, i, after) {
			add(tok, tok.text, after, family)
		}
	}
	return sites, nil
}

// jsTokenEdit returns the replacement for one token and its operator family,
// or an empty family when the token is not a site.
func jsTokenEdit(tokens []jsToken, i int) (after, family string) {
	tok := tokens[i]
	switch tok.kind {
	case jsTokIdent:
		if jsIsMemberName(tokens, i) {
			return "", ""
		}
		switch tok.text {
		case "true":
			return "false", "constant-replacement"
		case "false":
			return "true", "constant-replacement"
		}
	case jsTokNumber:
		if after, ok := jsNextIntLiteral(tok.text); ok && !jsValueIgnored(tokens, i, after) {
			return after, "constant-replacement"
		}
	case jsTokPunct:
		switch tok.text {
		case "===":
			return "!==", "relational-swap"
		case "!==":
			return "===", "relational-swap"
		case "==":
			return "!=", "relational-swap"
		case "!=":
			return "==", "relational-swap"
		case "<=":
			return ">", "relational-swap"
		case ">=":
			if tokens[i-min(i, 1)].inType {
				return "", "" // `x as T < y` opens type arguments
			}
			return "<", "relational-swap"
		case "<", ">":
			// Without a space on both sides it may be a type argument list.
			if tok.spaceBefore && tok.spaceAfter && jsIsBinary(tokens, i) {
				if tok.text == "<" {
					return ">=", "relational-swap"
				}
				return "<=", "relational-swap"
			}
		case "&&":
			return "||", "boolean-negation"
		case "||":
			return "&&", "boolean-negation"
		case "!":
			if jsIsRemovableNot(tokens, i) {
				return "", "boolean-negation"
			}
		case "+", "-", "*", "/":
			if jsIsArithmetic(tokens, i) {
				return map[string]string{"+": "-", "-": "+", "*": "/", "/": "*"}[tok.text], "arithmetic-swap"
			}
		}
	}
	return "", ""
}

// jsEditJoins reports whether replacing token i with after would merge it with
// the neighbouring bytes into another token or a comment.
func jsEditJoins(src []byte, tokens []jsToken, i int, after string) bool {
	tok := tokens[i]
	left := ""
	if i > 0 && tokens[i-1].end == tok.offset {
		left = tokens[i-1].text
	}
	right := string(src[tok.end:min(tok.end+4, len(src))])
	if after == "" {
		return jsJoins(left, right)
	}
	return jsJoins(left, after) || jsJoins(after, right)
}

func jsJoins(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	last, _ := utf8.DecodeLastRuneInString(a)
	first, _ := utf8.DecodeRuneInString(b)
	if jsIsIdentPart(last) && jsIsIdentPart(first) {
		return true
	}
	if last == '/' && (first == '/' || first == '*') {
		return true
	}
	// `<!--` starts a comment in scripts, and `</` a JSX closing tag.
	if a == "<" && (first == '!' || first == '/') {
		return true
	}
	return len(a) <= 3 && len(jsPunctAt([]byte(a+b))) > len(a)
}

// jsMaxDepth bounds the nesting of template and JSX expressions and of types,
// so hostile input cannot exhaust the stack.
const jsMaxDepth = 500

type jsLexer struct {
	src     []byte
	pos     int
	line    int
	dialect jsDialect
	depth   int
	tokens  []jsToken
	open    []int // unclosed brackets
}

var errJSUTF8 = errors.New("invalid UTF-8")

func jsLex(src []byte, dialect jsDialect) ([]jsToken, error) {
	l := &jsLexer{src: src, line: 1, dialect: dialect}
	if bytes.HasPrefix(src, []byte("#!")) {
		if err := l.skipLine(); err != nil {
			return nil, err
		}
	}
	if err := l.lexUntil(false); err != nil {
		return nil, err
	}
	for i := range l.tokens {
		if r, w := utf8.DecodeRune(src[l.tokens[i].end:]); w > 0 {
			l.tokens[i].spaceAfter = unicode.IsSpace(r) || jsIsLineEnd(r) || r == '\ufeff'
		}
	}
	return l.tokens, nil
}

func (l *jsLexer) emit(kind jsTokKind, start jsToken) {
	start.kind = kind
	start.text = string(l.src[start.offset:l.pos])
	start.end = l.pos
	if n := len(l.tokens); n > 0 && (start.is("!") || start.is("++") || start.is("--")) {
		start.postfix = !start.newlineBefore && jsEndsOperand(l.tokens, n-1)
	}
	l.tokens = append(l.tokens, start)
}

// next consumes one character, a CR LF pair counting as one, and reports
// whether it ends a line. Only LF counts in line, as in git and applyFault.
func (l *jsLexer) next() (bool, error) {
	r, w := utf8.DecodeRune(l.src[l.pos:])
	if r == utf8.RuneError && w <= 1 {
		return false, errJSUTF8
	}
	l.pos += w
	if r == '\r' && l.pos < len(l.src) && l.src[l.pos] == '\n' {
		r = '\n'
		l.pos++
	}
	if r == '\n' {
		l.line++
	}
	return jsIsLineEnd(r), nil
}

// skipLine stops before the character that ends the line.
func (l *jsLexer) skipLine() error {
	for l.pos < len(l.src) {
		if r, _ := utf8.DecodeRune(l.src[l.pos:]); jsIsLineEnd(r) {
			return nil
		}
		if _, err := l.next(); err != nil {
			return err
		}
	}
	return nil
}

func (l *jsLexer) skipTrivia() (nl, sp bool, err error) {
	for l.pos < len(l.src) {
		if bytes.HasPrefix(l.src[l.pos:], []byte("//")) {
			sp = true
			if err := l.skipLine(); err != nil {
				return nl, sp, err
			}
			continue
		}
		if bytes.HasPrefix(l.src[l.pos:], []byte("/*")) {
			sp = true
			l.pos += 2
			for !bytes.HasPrefix(l.src[l.pos:], []byte("*/")) {
				if l.pos >= len(l.src) {
					return nl, sp, errors.New("unterminated block comment")
				}
				end, err := l.next()
				if err != nil {
					return nl, sp, err
				}
				nl = nl || end
			}
			l.pos += 2
			continue
		}
		r, _ := utf8.DecodeRune(l.src[l.pos:])
		if !unicode.IsSpace(r) && !jsIsLineEnd(r) && r != '\ufeff' {
			break
		}
		end, err := l.next()
		if err != nil {
			return nl, sp, err
		}
		sp = true
		nl = nl || end
	}
	return nl, sp, nil
}

// lexUntil reads tokens to the end of the source or, with stopAtBrace, to the
// '}' that closes the enclosing template or JSX expression.
func (l *jsLexer) lexUntil(stopAtBrace bool) error {
	for {
		nl, sp, err := l.skipTrivia()
		if err != nil {
			return err
		}
		if l.pos >= len(l.src) {
			if stopAtBrace || len(l.open) > 0 {
				return errors.New("unclosed bracket")
			}
			return nil
		}
		start := jsToken{offset: l.pos, line: l.line, newlineBefore: nl, spaceBefore: sp, match: -1}
		b := l.src[l.pos]
		kind := jsTokPunct
		switch {
		case b == '}' && stopAtBrace && len(l.open) == 0:
			return nil
		case b == '\'' || b == '"':
			kind, err = jsTokString, l.scanString(b)
		case b == '`':
			kind, err = jsTokTemplate, l.scanTemplate()
		case b == '#' && l.isIdentStartAt(l.pos+1):
			l.pos++
			kind, err = jsTokPrivate, l.scanIdent()
		case jsIsDigit(b) || b == '.' && l.pos+1 < len(l.src) && jsIsDigit(l.src[l.pos+1]):
			kind = jsTokNumber
			l.scanNumber()
		case l.isIdentStartAt(l.pos):
			kind, err = jsTokIdent, l.scanIdent()
		case b == '/':
			kind, err = l.scanSlash()
		case b == '<' && l.dialect != jsDialectTS && l.operandNext(nl) && l.looksLikeJSXStart():
			kind, err = jsTokJSX, l.scanJSX()
		case strings.IndexByte("([{", b) >= 0:
			l.pos++
			l.open = append(l.open, len(l.tokens))
		case strings.IndexByte(")]}", b) >= 0:
			l.pos++
			if len(l.open) == 0 {
				return errors.New("unbalanced bracket")
			}
			start.match = l.open[len(l.open)-1]
			l.open = l.open[:len(l.open)-1]
			if strings.IndexByte("([{", l.src[l.tokens[start.match].offset]) != strings.IndexByte(")]}", b) {
				return errors.New("unbalanced bracket")
			}
			l.tokens[start.match].match = len(l.tokens)
		default:
			if punct := jsPunctAt(l.src[l.pos:]); punct != "" {
				l.pos += len(punct)
			} else {
				kind = jsTokUnknown
				_, err = l.next()
			}
		}
		if err != nil {
			return err
		}
		l.emit(kind, start)
	}
}

// scanBraced skips a `{...}` expression inside a template or JSX element, from
// just after its '{' to just after its '}'.
func (l *jsLexer) scanBraced() error {
	if l.depth >= jsMaxDepth {
		return errors.New("expressions nested too deeply")
	}
	sub := &jsLexer{src: l.src, pos: l.pos, line: l.line, dialect: l.dialect, depth: l.depth + 1}
	if err := sub.lexUntil(true); err != nil {
		return err
	}
	l.pos = sub.pos + 1
	l.line = sub.line
	return nil
}

func (l *jsLexer) scanString(quote byte) error {
	l.pos++
	for l.pos < len(l.src) {
		switch b := l.src[l.pos]; b {
		case quote:
			l.pos++
			return nil
		case '\n', '\r':
			return errors.New("unterminated string literal")
		case '\\':
			l.pos++
		}
		if _, err := l.next(); err != nil {
			return err
		}
	}
	return errors.New("unterminated string literal")
}

func (l *jsLexer) scanTemplate() error {
	l.pos++
	for l.pos < len(l.src) {
		if l.src[l.pos] == '`' {
			l.pos++
			return nil
		}
		if bytes.HasPrefix(l.src[l.pos:], []byte("${")) {
			l.pos += 2
			if err := l.scanBraced(); err != nil {
				return err
			}
			continue
		}
		if l.src[l.pos] == '\\' {
			l.pos++
		}
		if _, err := l.next(); err != nil {
			return err
		}
	}
	return errors.New("unterminated template literal")
}

func (l *jsLexer) scanRegex() error {
	l.pos++
	inClass := false
	for l.pos < len(l.src) {
		switch b := l.src[l.pos]; {
		case b == '/' && !inClass:
			l.pos++
			l.scanIdentPart()
			return nil
		case b == '[':
			inClass = true
		case b == ']':
			inClass = false
		case b == '\\':
			l.pos++
		}
		if end, err := l.next(); err != nil {
			return err
		} else if end {
			break
		}
	}
	return errors.New("unterminated regex literal")
}

func (l *jsLexer) scanNumber() {
	digits := func() {
		for l.pos < len(l.src) && (jsIsDigit(l.src[l.pos]) || l.src[l.pos] == '_') {
			l.pos++
		}
	}
	if !(l.src[l.pos] == '0' && l.pos+1 < len(l.src) && strings.IndexByte("xXoObB", l.src[l.pos+1]) >= 0) {
		digits()
		if l.pos < len(l.src) && l.src[l.pos] == '.' {
			l.pos++
			digits()
		}
		if l.pos < len(l.src) && (l.src[l.pos] == 'e' || l.src[l.pos] == 'E') {
			l.pos++
			if l.pos < len(l.src) && (l.src[l.pos] == '+' || l.src[l.pos] == '-') {
				l.pos++
			}
		}
	}
	// The rest of an exponent or of a prefixed number, and any suffix.
	l.scanIdentPart()
}

func (l *jsLexer) scanIdentPart() {
	for l.pos < len(l.src) {
		r, w := utf8.DecodeRune(l.src[l.pos:])
		if !jsIsIdentPart(r) {
			return
		}
		l.pos += w
	}
}

func (l *jsLexer) isIdentStartAt(pos int) bool {
	if pos >= len(l.src) {
		return false
	}
	if l.src[pos] == '\\' {
		return pos+1 < len(l.src) && l.src[pos+1] == 'u'
	}
	r, _ := utf8.DecodeRune(l.src[pos:])
	return r == '_' || r == '$' || unicode.IsLetter(r)
}

func (l *jsLexer) scanIdent() error {
	for {
		l.scanIdentPart()
		if l.pos >= len(l.src) || l.src[l.pos] != '\\' {
			return nil
		}
		if err := l.scanUnicodeEscape(); err != nil {
			return err
		}
	}
}

func (l *jsLexer) scanUnicodeEscape() error {
	if l.pos+1 >= len(l.src) || l.src[l.pos+1] != 'u' {
		return errors.New("invalid identifier escape")
	}
	l.pos += 2
	if l.pos < len(l.src) && l.src[l.pos] == '{' {
		l.pos++
		digits := 0
		for l.pos < len(l.src) && l.src[l.pos] != '}' {
			if !jsIsHexDigit(l.src[l.pos]) {
				return errors.New("invalid unicode escape")
			}
			l.pos++
			digits++
		}
		if digits == 0 || l.pos >= len(l.src) || l.src[l.pos] != '}' {
			return errors.New("unterminated unicode escape")
		}
		l.pos++
		return nil
	}
	if l.pos+4 > len(l.src) {
		return errors.New("unterminated unicode escape")
	}
	for range 4 {
		if !jsIsHexDigit(l.src[l.pos]) {
			return errors.New("invalid unicode escape")
		}
		l.pos++
	}
	return nil
}

// jsPunctAt returns the operator or separator at the start of rem, brackets excepted.
func jsPunctAt(rem []byte) string {
	if len(rem) >= 4 && string(rem[:4]) == ">>>=" {
		return ">>>="
	}
	if len(rem) >= 3 {
		s3 := string(rem[:3])
		switch s3 {
		case "===", "!==", ">>>", "<<=", ">>=", "**=", "&&=", "||=", "??=", "...":
			return s3
		}
	}
	if len(rem) >= 2 {
		if rem[0] == '?' && rem[1] == '.' {
			if len(rem) < 3 || rem[2] < '0' || rem[2] > '9' {
				return "?."
			}
		}
		s2 := string(rem[:2])
		switch s2 {
		case "==", "!=", "<=", ">=", "&&", "||", "??", "++", "--", "**", "<<", ">>",
			"+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=", "=>":
			return s2
		}
	}
	switch rem[0] {
	case '<', '>', '+', '-', '*', '/', '%', '&', '|', '^', '~', '!', '?', ':', '=',
		';', ',', '.', '@':
		return string(rem[:1])
	}
	return ""
}

// scanSlash reads a division, `/=` or a regular expression. After ')' the slash
// divides, unless the parentheses belong to a condition, but it stays unknown
// and so gives no site. After '}', '++' and '--' it can be either, so the file
// is refused when the wrong guess could change how the line is read.
func (l *jsLexer) scanSlash() (jsTokKind, error) {
	n := len(l.tokens)
	kind := jsTokPunct
	if n > 0 && l.tokens[n-1].kind == jsTokPunct {
		switch prev := l.tokens[n-1]; prev.text {
		case ")":
			if !jsClosesCondition(l.tokens, n-1) {
				kind = jsTokUnknown
			}
		case "}", "++", "--":
			if l.slashRisky() {
				return kind, errors.New("ambiguous slash after " + prev.text)
			}
			kind = jsTokUnknown
		}
	}
	if kind == jsTokPunct && l.operandNext(false) {
		return jsTokRegex, l.scanRegex()
	}
	l.pos++
	if l.pos < len(l.src) && l.src[l.pos] == '=' {
		l.pos++
	}
	return kind, nil
}

// slashRisky reports whether the rest of the line holds a character that means
// something else inside a regular expression.
func (l *jsLexer) slashRisky() bool {
	rest := l.src[l.pos+1:]
	if end := bytes.IndexAny(rest, "\n\r\u2028\u2029"); end >= 0 {
		rest = rest[:end]
	}
	return bytes.ContainsAny(rest, "/'\"`\\[")
}

// operandNext reports whether the next token starts an operand rather than
// following one. newline tells whether it is on a new line.
func (l *jsLexer) operandNext(newline bool) bool {
	n := len(l.tokens)
	if n == 0 {
		return true
	}
	prev := l.tokens[n-1]
	switch prev.kind {
	case jsTokIdent:
		return !jsIsMemberName(l.tokens, n-1) && jsPrecedesOperand(prev.text)
	case jsTokPunct:
		switch prev.text {
		case ")":
			return jsClosesCondition(l.tokens, n-1)
		case "]", "++", "--":
			return false
		case "}":
			return newline
		case "!":
			return !prev.postfix
		}
		return true
	}
	return false
}

func (l *jsLexer) looksLikeJSXStart() bool {
	rest := l.src[l.pos+1:]
	if len(rest) == 0 {
		return false
	}
	if rest[0] != '>' && !jsIsTagStart(rest[0]) {
		return false
	}
	if l.dialect == jsDialectTSX {
		// `<T,>(x) =>` and `<T extends U>(x) =>` are generic arrow functions.
		p := 0
		for p < len(rest) && jsIsTagPart(rest[p]) {
			p++
		}
		rest = bytes.TrimLeft(rest[p:], " \t\r\n")
		if bytes.HasPrefix(rest, []byte(",")) {
			return false
		}
		if after, ok := bytes.CutPrefix(rest, []byte("extends")); ok && len(after) > 0 && strings.IndexByte(" \t\r\n", after[0]) >= 0 {
			return bytes.HasPrefix(bytes.TrimLeft(after, " \t\r\n"), []byte("="))
		}
	}
	return true
}

func (l *jsLexer) scanJSX() error {
	depth := 0
	for {
		if l.pos >= len(l.src) || l.src[l.pos] != '<' {
			return errors.New("expected JSX opening '<'")
		}
		l.pos++
		if l.pos >= len(l.src) {
			return errors.New("unterminated JSX tag")
		}
		closing := false
		if l.src[l.pos] == '/' {
			closing = true
			l.pos++
		}
		if _, _, err := l.skipTrivia(); err != nil {
			return err
		}
		if l.pos < len(l.src) && l.src[l.pos] == '>' {
			// Fragment `<>` or `</>`.
			l.pos++
			if closing {
				depth--
				if depth < 0 {
					return errors.New("mismatched JSX closing fragment")
				}
			} else {
				depth++
			}
		} else {
			if !l.scanJSXTagName() {
				return errors.New("invalid JSX tag name")
			}
			selfClosing, err := l.scanJSXTagRest(closing)
			if err != nil {
				return err
			}
			if closing {
				depth--
				if depth < 0 {
					return errors.New("mismatched JSX closing tag")
				}
			} else if !selfClosing {
				depth++
			}
		}
		if depth == 0 {
			return nil
		}
		// Scan JSX children until the next `<`.
		for {
			if l.pos >= len(l.src) {
				return errors.New("unterminated JSX element")
			}
			b := l.src[l.pos]
			if b == '<' {
				break
			}
			if b == '{' {
				l.pos++
				if err := l.scanBraced(); err != nil {
					return err
				}
				continue
			}
			if b == '>' || b == '}' {
				return errors.New("unexpected JSX delimiter in text")
			}
			if _, err := l.next(); err != nil {
				return err
			}
		}
	}
}

func jsIsTagStart(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b == '_' || b == '$'
}

func jsIsTagPart(b byte) bool {
	return jsIsTagStart(b) || jsIsDigit(b) || b == '-' || b == '.' || b == ':'
}

func (l *jsLexer) scanJSXTagName() bool {
	if l.pos >= len(l.src) || !jsIsTagStart(l.src[l.pos]) {
		return false
	}
	for l.pos < len(l.src) && jsIsTagPart(l.src[l.pos]) {
		l.pos++
	}
	return true
}

func (l *jsLexer) scanJSXTagRest(closing bool) (bool, error) {
	angleDepth := 0
	for l.pos < len(l.src) {
		if _, _, err := l.skipTrivia(); err != nil {
			return false, err
		}
		if l.pos >= len(l.src) {
			return false, errors.New("unterminated JSX tag")
		}
		b := l.src[l.pos]
		if b == '<' && !closing {
			angleDepth++
			l.pos++
			continue
		}
		if b == '>' {
			if angleDepth > 0 {
				angleDepth--
				l.pos++
				continue
			}
			l.pos++
			return false, nil
		}
		if b == '/' && angleDepth == 0 && l.pos+1 < len(l.src) && l.src[l.pos+1] == '>' {
			if closing {
				return false, errors.New("invalid JSX closing tag")
			}
			l.pos += 2
			return true, nil
		}
		if closing {
			return false, errors.New("unexpected attribute in JSX closing tag")
		}
		if b == '{' {
			l.pos++
			if err := l.scanBraced(); err != nil {
				return false, err
			}
			continue
		}
		if b == '\'' || b == '"' {
			if err := l.scanJSXAttrString(b); err != nil {
				return false, err
			}
			continue
		}
		if b == '=' {
			l.pos++
			continue
		}
		if l.scanJSXTagName() {
			continue
		}
		return false, errors.New("invalid token in JSX tag")
	}
	return false, errors.New("unterminated JSX tag")
}

func (l *jsLexer) scanJSXAttrString(quote byte) error {
	l.pos++
	for l.pos < len(l.src) {
		if l.src[l.pos] == quote {
			l.pos++
			return nil
		}
		if _, err := l.next(); err != nil {
			return err
		}
	}
	return errors.New("unterminated JSX attribute string")
}

type jsFrameKind int

const (
	jsFrameBlock jsFrameKind = iota
	jsFrameClass
	jsFrameObject // object literal or destructuring pattern
	jsFrameGroup  // (...) or [...]
)

// jsFrame is what jsMarkContexts knows about one unclosed bracket.
type jsFrame struct {
	kind      jsFrameKind
	open      int  // index of the bracket, or -1 for the whole file
	fresh     bool // the next token starts a statement or class member
	value     bool // after the ':' or '=' of an object or class member
	caseLabel bool // between `case` or `default` and its ':'
	concat    bool // after a string literal in the current chain of operands
	ternaries int  // '?' still waiting for their ':'
	classes   int  // `class` heads still waiting for their '{'
}

type jsMarker struct {
	tokens    []jsToken
	ts        bool
	constants bool // no Flow type seen
	frames    []jsFrame
	namespace int // index of the '{' of a namespace, or -1
	angles    int // '>' characters already used of the current `>>` or `>>>`

	// constraints holds the parsed constraints by start and angles, because
	// `infer A extends B ? x : y` reads B twice, at every level of nesting.
	constraints map[[2]int][2]int
}

// jsMarkContexts classifies every token in one forward pass. Where TypeScript
// source cannot be proven to be a value, the rest of the enclosing bracket is
// marked as a type, so no site comes from it. It returns false when JavaScript
// source holds type annotations, whose literals are not all recognized.
func jsMarkContexts(tokens []jsToken, dialect jsDialect) bool {
	m := &jsMarker{
		tokens:    tokens,
		ts:        dialect != jsDialectJS,
		constants: true,
		frames:    []jsFrame{{open: -1, fresh: true}},
		namespace: -1,

		constraints: map[[2]int][2]int{},
	}
	for i := 0; i < len(tokens); {
		i = m.step(i)
	}
	return m.constants
}

func (m *jsMarker) at(i int, texts ...string) bool {
	return i >= 0 && i < len(m.tokens) && m.tokens[i].kind == jsTokPunct && slices.Contains(texts, m.tokens[i].text)
}

func (m *jsMarker) word(i int, texts ...string) bool {
	return i >= 0 && i < len(m.tokens) && m.tokens[i].kind == jsTokIdent && slices.Contains(texts, m.tokens[i].text)
}

// wordOnLine reports whether token i is a name on the same line as token i-1.
func (m *jsMarker) wordOnLine(i int) bool {
	return i < len(m.tokens) && m.tokens[i].kind == jsTokIdent && !m.tokens[i].newlineBefore
}

func (m *jsMarker) lineStart(i int) bool {
	return i >= len(m.tokens) || m.tokens[i].newlineBefore
}

// markType marks tokens from start to end as a type. With an end below zero the
// type was not understood, and everything up to the enclosing bracket is marked.
func (m *jsMarker) markType(start, end int) int {
	if !m.ts {
		m.constants = false
		if end < 0 {
			return start + 1
		}
	}
	if end < 0 {
		end = len(m.tokens)
		if open := m.frames[len(m.frames)-1].open; open >= 0 {
			end = m.tokens[open].match
		}
	}
	for i := start; i < end; i++ {
		m.tokens[i].inType = true
	}
	return max(end, start+1)
}

// step classifies token i and returns the index of the next one to classify.
func (m *jsMarker) step(i int) int {
	tok := &m.tokens[i]
	f := &m.frames[len(m.frames)-1]
	if tok.match >= 0 && tok.match < i {
		tok.bodyEnd = f.open == tok.match && (f.kind == jsFrameBlock || f.kind == jsFrameClass)
		// In malformed source a skip can pass one bracket of a pair, so the
		// innermost frame need not be the one this token closes.
		for len(m.frames) > 1 && m.frames[len(m.frames)-1].open >= tok.match {
			m.frames = m.frames[:len(m.frames)-1]
		}
		return i + 1
	}
	if m.startsStatement(i, f) {
		*f = jsFrame{kind: f.kind, open: f.open}
		tok.stmtStart = f.kind == jsFrameBlock
	}
	tok.noValue = !f.value && (f.kind == jsFrameObject || f.kind == jsFrameClass)
	tok.concat = f.concat
	if tok.stmtStart {
		if next := m.declaration(i, f); next > i {
			return next
		}
	}
	switch tok.kind {
	case jsTokString, jsTokTemplate:
		f.concat = true
	case jsTokIdent:
		if !tok.noValue && !jsIsMemberName(m.tokens, i) {
			return m.keyword(i, f)
		}
	case jsTokPunct:
		return m.punct(i, f)
	}
	return i + 1
}

// startsStatement reports whether token i starts a statement or class member.
func (m *jsMarker) startsStatement(i int, f *jsFrame) bool {
	if f.kind != jsFrameBlock && f.kind != jsFrameClass || f.classes > 0 {
		return false
	}
	if f.fresh {
		return true
	}
	tok, prev := m.tokens[i], m.tokens[i-1]
	if jsContinues(tok) {
		return false
	}
	if !tok.newlineBefore {
		return prev.bodyEnd
	}
	return prev.inType && !prev.castEnd || prev.match >= 0 || jsEndsOperand(m.tokens, i-1) ||
		m.word(i-1, "break", "continue", "return", "debugger")
}

// jsContinues reports whether a token after a complete operand belongs to the
// same expression, even on a new line.
func jsContinues(tok jsToken) bool {
	switch tok.kind {
	case jsTokTemplate, jsTokUnknown:
		return true
	case jsTokIdent:
		return tok.text == "in" || tok.text == "instanceof" ||
			!tok.newlineBefore && (tok.text == "as" || tok.text == "satisfies")
	case jsTokPunct:
		return !slices.Contains([]string{"{", "@", "!", "~", "++", "--"}, tok.text)
	}
	return false
}

// declaration handles statements that hold no runtime code, or whose code is
// not mutated. It returns i when token i starts no such statement.
func (m *jsMarker) declaration(i int, f *jsFrame) int {
	switch {
	case m.word(i, "import"):
		if !m.at(i+1, "(", ".") {
			return m.skip(i, m.statementEnd(i))
		}
	case m.word(i, "export"):
		if m.at(i+1, "*", "{", "=") || m.word(i+1, "as", "import") || m.word(i+1, "type") && m.at(i+2, "*", "{") {
			return m.skip(i, m.statementEnd(i))
		}
		f.fresh = !m.word(i+1, "default") || m.word(i+2, "interface")
		if m.word(i+1, "default") && f.fresh {
			return i + 2
		}
	case !m.wordOnLine(i+1) && !(m.word(i, "module", "declare") && i+1 < len(m.tokens) && m.tokens[i+1].kind == jsTokString):
	case m.word(i, "declare", "opaque"):
		return m.markType(i, m.statementEnd(i))
	case m.word(i, "enum"), m.word(i, "const") && m.word(i+1, "enum"):
		return m.markType(i, m.statementEnd(i))
	case m.word(i, "type"):
		end := i + 2
		if m.at(end, "<") {
			end = m.typeArgs(end, 0)
		}
		if !m.at(end, "=") {
			if end < 0 {
				return m.markType(i, -1)
			}
			break
		}
		end = m.typeEnd(end+1, jsTypeFull, 0)
		if end >= 0 && !m.lineStart(end) && !m.at(end, ";", "}") {
			end = -1
		}
		return m.markType(i, end)
	case m.word(i, "interface"):
		end := i + 2
		if m.at(end, "<") {
			end = m.typeArgs(end, 0)
		}
		if m.word(end, "extends") {
			end = m.typeList(end + 1)
		}
		if !m.at(end, "{") {
			return m.markType(i, -1)
		}
		return m.markType(i, m.tokens[end].match+1)
	case m.word(i, "namespace", "module"):
		open := i + 2
		for m.at(open, ".") {
			open += 2
		}
		if m.at(open, "{") {
			m.namespace = open
		}
	}
	return i
}

// skip marks a statement that is not mutated though it is no type.
func (m *jsMarker) skip(start, end int) int {
	for i := start; i < end; i++ {
		m.tokens[i].inType = true
	}
	return end
}

// statementEnd returns the end of a declaration that may hold no further
// statement on its last line.
func (m *jsMarker) statementEnd(i int) int {
	for j := i + 1; j < len(m.tokens); j++ {
		tok := m.tokens[j]
		if tok.is(";") {
			return j + 1
		}
		if tok.match >= 0 && tok.match < j {
			return j
		}
		if tok.newlineBefore && !jsContinues(tok) && !tok.is("{") && !m.word(j, "from", "as", "with", "extends", "implements") &&
			(jsEndsOperand(m.tokens, j-1) || m.word(j-1, "void")) {
			return j
		}
		if tok.match > j {
			j = tok.match
		}
	}
	return len(m.tokens)
}

// keyword classifies a name that is neither a member name nor a key.
func (m *jsMarker) keyword(i int, f *jsFrame) int {
	tok := m.tokens[i]
	switch tok.text {
	case "class":
		if !m.at(i+1, ":", "(", ")", ",", "}", "=", ";") {
			f.classes++
		}
	case "implements":
		if f.classes > 0 {
			return m.markType(i, m.typeList(i+1))
		}
	case "case", "default":
		f.caseLabel = f.caseLabel || tok.stmtStart
	case "as", "satisfies":
		prev := m.tokens[i-min(i, 1)]
		if !m.ts || tok.newlineBefore || !jsEndsOperand(m.tokens, i-1) && (!prev.inType || prev.castEnd) {
			break
		}
		if m.word(i+1, "const") {
			return m.markType(i, i+2)
		}
		return m.markType(i, m.typeWhole(i+1))
	}
	return i + 1
}

func (m *jsMarker) punct(i int, f *jsFrame) int {
	tok := &m.tokens[i]
	switch tok.text {
	case "(", "[":
		m.frames = append(m.frames, jsFrame{kind: jsFrameGroup, open: i})
		return i + 1
	case "{":
		return m.brace(i, f)
	case "<":
		return m.angle(i, f)
	case "@":
		end := i + 1
		if !m.at(end, "(") {
			for end++; m.at(end, "."); {
				end += 2
			}
			if m.at(end, "<") {
				end = m.typeArgs(end, 0)
			}
		}
		if m.at(end, "(") {
			end = m.tokens[end].match + 1
		}
		if end < 0 || end > len(m.tokens) {
			return m.markType(i, -1)
		}
		f.fresh = tok.stmtStart || f.kind == jsFrameClass
		return m.skip(i, end)
	case "+", "-", "*", "/", "%", "**", ".", "?.", "!":
		return i + 1
	case ";":
		*f = jsFrame{kind: f.kind, open: f.open, fresh: true}
	case ",":
		f.ternaries = 0
		if f.kind == jsFrameObject {
			f.value = false
		}
	case "=", "...":
		f.value = true
	case "?":
		if !m.at(i+1, ":", ")", ",", ";", "=", "}") && !tok.noValue {
			f.ternaries++
		}
	case ":":
		f.concat = false
		return m.colon(i, f)
	}
	f.concat = false
	return i + 1
}

// isFunctionHead reports whether the '(' at i opens the parameters of a
// function expression without type parameters.
func (m *jsMarker) isFunctionHead(i int) bool {
	i--
	if i > 0 && m.tokens[i].kind == jsTokIdent && !m.tokens[i].isIdent("function") {
		i--
	}
	if i > 0 && m.tokens[i].is("*") {
		i--
	}
	return i >= 0 && m.tokens[i].isIdent("function") && !jsIsMemberName(m.tokens, i)
}

// colon tells the ':' of a value, key or label from that of a type.
func (m *jsMarker) colon(i int, f *jsFrame) int {
	afterParams := m.at(i-1, ")")
	if f.ternaries > 0 {
		// `c ? function (x): T {} : y`
		if m.ts && afterParams && m.isFunctionHead(m.tokens[i-1].match) {
			if end := m.typeWhole(i + 1); end > 0 && m.at(end, "{") {
				return m.markType(i, end)
			}
		}
		// `c ? (x): T => y : z`, unless the parentheses are a call.
		if m.ts && afterParams && !jsEndsOperand(m.tokens, m.tokens[i-1].match-1) {
			if end := m.typeWhole(i + 1); end > 0 && m.at(end, "=>") {
				return m.markType(i, end)
			}
		}
		f.ternaries--
		return i + 1
	}
	switch {
	case f.kind == jsFrameObject && !f.value && !afterParams:
		f.value = true
		return i + 1
	case f.kind == jsFrameBlock && (f.caseLabel || i > 0 && m.tokens[i-1].stmtStart):
		f.caseLabel = false
		f.fresh = true
		return i + 1
	}
	end := m.typeWhole(i + 1)
	if end >= 0 && !m.lineStart(end) && !m.at(end, "=", ",", ")", ";", "{", "}", "=>") && !m.word(end, "of", "in") {
		end = -1
	}
	return m.markType(i, end)
}

func (m *jsMarker) brace(i int, f *jsFrame) int {
	kind := jsFrameObject
	switch prev := i - 1; {
	case f.classes > 0:
		f.classes--
		kind = jsFrameClass
	case m.tokens[i].stmtStart, i == m.namespace, m.at(prev, ")", "=>"),
		m.tokens[prev].inType && !m.tokens[prev].castEnd,
		m.word(prev, "else", "do", "try", "finally", "catch", "static") && !jsIsMemberName(m.tokens, prev):
		kind = jsFrameBlock
	case m.at(prev, "]", "}") || m.tokens[prev].kind != jsTokPunct && !m.word(prev, "const", "let", "var", "default", "extends") &&
		(!jsPrecedesOperand(m.tokens[prev].text) || jsIsMemberName(m.tokens, prev)):
		// Not a brace of any known statement or expression.
		return m.markType(i, m.tokens[i].match+1)
	}
	m.frames = append(m.frames, jsFrame{kind: kind, open: i, fresh: true})
	return i + 1
}

// angle tells type parameters and arguments from a comparison.
func (m *jsMarker) angle(i int, f *jsFrame) int {
	declares := f.classes > 0 || m.tokens[i].noValue || m.word(i-2, "function") || m.at(i-2, "*") && m.word(i-3, "function")
	operand := i > 0 && jsEndsOperand(m.tokens, i-1)
	if !declares && !m.ts && (!operand || m.tokens[i].spaceBefore) {
		f.concat = false
		return i + 1
	}
	end := m.typeArgs(i, 0)
	if m.angles != 0 {
		end = -1
	}
	if !declares && operand && (end < 0 || !m.followsTypeArgs(end)) {
		f.concat = false
		return i + 1
	}
	next := m.markType(i, end)
	m.tokens[next-1].castEnd = !declares && !operand
	return next
}

// followsTypeArgs is TypeScript's rule for `f<T>` in an expression: the next
// token must not be able to continue a comparison.
func (m *jsMarker) followsTypeArgs(i int) bool {
	if m.lineStart(i) {
		return !m.at(i, "<", ">", "+", "-")
	}
	switch tok := m.tokens[i]; tok.kind {
	case jsTokTemplate:
		return true
	case jsTokPunct:
		return !slices.Contains([]string{"<", ">", "+", "-", "{", "[", "!", "~", "++", "--", "@"}, tok.text)
	case jsTokIdent:
		return slices.Contains([]string{"in", "instanceof", "as", "satisfies"}, tok.text)
	}
	return false
}

type jsTypeMode int

const (
	jsTypeFull      jsTypeMode = iota
	jsTypeCheck                // operand of `extends`: no conditional type
	jsTypeParameter            // `T extends U` may be a constraint
)

// typeWhole returns the end of the type at token i, or -1.
func (m *jsMarker) typeWhole(i int) int {
	end := m.typeEnd(i, jsTypeFull, 0)
	if m.angles != 0 {
		m.angles = 0
		return -1
	}
	return end
}

// typeList returns the end of a comma-separated list of types, or -1.
func (m *jsMarker) typeList(i int) int {
	for {
		i = m.typeEnd(i, jsTypeCheck, 0)
		if !m.at(i, ",") {
			return i
		}
		i++
	}
}

func (m *jsMarker) typeEnd(i int, mode jsTypeMode, depth int) int {
	if depth == 0 {
		m.angles = 0
	}
	if depth > jsMaxDepth {
		return -1
	}
	if m.at(i, "|", "&") {
		i++
	}
	i = m.typeOperand(i, mode, depth+1)
	for m.at(i, "|", "&") {
		i = m.typeOperand(i+1, mode, depth+1)
	}
	if mode == jsTypeCheck || !m.word(i, "extends") || m.lineStart(i) {
		return i
	}
	i = m.constraintEnd(i+1, depth+1)
	if !m.at(i, "?") {
		if mode == jsTypeParameter {
			return i
		}
		return -1
	}
	if i = m.typeEnd(i+1, jsTypeFull, depth+1); !m.at(i, ":") {
		return -1
	}
	return m.typeEnd(i+1, jsTypeFull, depth+1)
}

// constraintEnd returns the end of the type after `extends`, or -1.
func (m *jsMarker) constraintEnd(i, depth int) int {
	key := [2]int{i, m.angles}
	got, ok := m.constraints[key]
	if !ok {
		end := m.typeEnd(i, jsTypeCheck, depth)
		got = [2]int{end, m.angles}
		m.constraints[key] = got
	}
	m.angles = got[1]
	return got[0]
}

// typeOperand returns the end of one member of a union, or -1.
func (m *jsMarker) typeOperand(i int, mode jsTypeMode, depth int) int {
	for m.word(i, "keyof", "unique", "readonly", "typeof", "infer", "new", "abstract", "asserts") || m.at(i, "-", "?") {
		if !m.startsType(i+1) || m.word(i, "asserts", "abstract") && !m.wordOnLine(i+1) {
			break
		}
		if m.word(i, "infer") && m.word(i+2, "extends") {
			end := m.constraintEnd(i+3, depth+1)
			if mode == jsTypeCheck || !m.at(end, "?") {
				return end
			}
		}
		i++
	}
	if i < 0 || i >= len(m.tokens) {
		return -1
	}
	name := false
	switch tok := m.tokens[i]; {
	case tok.is("<"):
		if i = m.typeArgs(i, depth+1); !m.at(i, "(") || !m.at(m.tokens[i].match+1, "=>") {
			return -1
		}
		return m.typeEnd(m.tokens[i].match+2, min(mode, jsTypeCheck), depth+1)
	case tok.is("("):
		if m.at(tok.match+1, "=>") && m.isFunctionType(i) {
			return m.typeEnd(tok.match+2, min(mode, jsTypeCheck), depth+1)
		}
		i = tok.match + 1
	case tok.is("{"), tok.is("["):
		i = tok.match + 1
	case tok.is("*"), tok.kind == jsTokString, tok.kind == jsTokTemplate, tok.kind == jsTokNumber:
		i++
	case m.word(i, "import") && m.at(i+1, "("):
		i = m.tokens[i+1].match + 1
		name = true
	case m.startsType(i) && tok.kind == jsTokIdent:
		i++
		name = true
	default:
		return -1
	}
	if name {
		for m.at(i, ".") && i+1 < len(m.tokens) && m.tokens[i+1].kind == jsTokIdent {
			i += 2
		}
		if m.at(i, "<") && !m.lineStart(i) {
			i = m.typeArgs(i, depth+1)
		} else if m.word(i, "is") && !m.lineStart(i) {
			return m.typeEnd(i+1, min(mode, jsTypeCheck), depth+1)
		}
	}
	for m.angles == 0 && m.at(i, "[") && !m.lineStart(i) {
		i = m.tokens[i].match + 1
	}
	return i
}

func (m *jsMarker) startsType(i int) bool {
	if i >= len(m.tokens) {
		return false
	}
	switch tok := m.tokens[i]; tok.kind {
	case jsTokIdent:
		return !slices.Contains(jsReserved, tok.text) || slices.Contains([]string{"void", "typeof", "new", "import"}, tok.text)
	case jsTokString, jsTokTemplate, jsTokNumber:
		return true
	case jsTokPunct:
		return slices.Contains([]string{"(", "[", "{", "<", "-", "*", "?"}, tok.text)
	}
	return false
}

// isFunctionType tells `(a: T) => U` from the parenthesized type in
// `(x): (A | B) => body`, by TypeScript's rule.
func (m *jsMarker) isFunctionType(open int) bool {
	i := open + 1
	if m.at(i, ")", "...") {
		return true
	}
	if m.at(i, "{", "[") {
		i = m.tokens[i].match
	} else if m.tokens[i].kind != jsTokIdent {
		return false
	}
	return m.at(i+1, ":", ",", "?", "=", ")")
}

// typeArgs returns the end of the `<...>` list at token i, or -1. When the list
// ends inside a `>>`, the index stays on that token and angles counts the used part.
func (m *jsMarker) typeArgs(i, depth int) int {
	if depth == 0 {
		m.angles = 0
	}
	i++
	for i < len(m.tokens) && !strings.HasPrefix(m.tokens[i].text, ">") {
		for m.word(i, "const", "in", "out") && i+1 < len(m.tokens) && m.tokens[i+1].kind == jsTokIdent && !m.word(i+1, "extends") || m.at(i, "+", "-") && m.tokens[i].match < 0 && i+1 < len(m.tokens) && m.tokens[i+1].kind == jsTokIdent {
			i++
		}
		i = m.typeEnd(i, jsTypeParameter, depth+1)
		if !m.ts && m.at(i, ":") {
			i = m.typeEnd(i+1, jsTypeCheck, depth+1)
		}
		if m.at(i, "=") {
			i = m.typeEnd(i+1, jsTypeFull, depth+1)
		}
		if i < 0 {
			return -1
		}
		if !m.at(i, ",") {
			break
		}
		i++
	}
	if !m.at(i, ">", ">>", ">>>") {
		return -1
	}
	if m.angles++; m.angles < len(m.tokens[i].text) {
		return i
	}
	m.angles = 0
	return i + 1
}

// jsReserved lists the words that are never a variable. `of`, `await` and
// `yield` can be one in old scripts, but then their sites are only missed.
var jsReserved = []string{
	"await", "break", "case", "catch", "class", "const", "continue", "debugger", "default", "delete", "do", "else",
	"enum", "export", "extends", "finally", "for", "function", "if", "import", "in", "instanceof", "let", "new", "of",
	"return", "switch", "throw", "try", "typeof", "var", "void", "while", "with", "yield",
}

// jsPrecedesOperand reports whether an operand follows this keyword.
func jsPrecedesOperand(word string) bool {
	switch word {
	case "return", "throw", "case", "delete", "void", "typeof", "instanceof", "in", "of", "new", "yield", "await", "else", "do", "default":
		return true
	}
	return false
}

// jsValueIgnored reports whether the number at i can become after without
// effect: `void 0`, `typeof 1`, and `!1` or `while (1)`, where both are true.
func jsValueIgnored(tokens []jsToken, i int, after string) bool {
	if i == 0 {
		return false
	}
	prev := tokens[i-1]
	if (prev.isIdent("void") || prev.isIdent("typeof")) && !jsIsMemberName(tokens, i-1) {
		return true
	}
	if value, err := strconv.ParseInt(after, 0, 64); err == nil && value == 1 {
		return false
	}
	return prev.is("!") || prev.is("(") && prev.match == i+1 && jsClosesCondition(tokens, i+1)
}

func jsIsMemberName(tokens []jsToken, i int) bool {
	return i > 0 && (tokens[i-1].is(".") || tokens[i-1].is("?."))
}

// jsClosesCondition reports whether the ')' at i ends the head of an if, while,
// for or with statement, after which a statement and not an operator follows.
func jsClosesCondition(tokens []jsToken, i int) bool {
	head := tokens[i].match - 1
	if head > 0 && tokens[head].isIdent("await") && tokens[head-1].isIdent("for") {
		return true
	}
	if head < 0 || tokens[head].kind != jsTokIdent || jsIsMemberName(tokens, head) {
		return false
	}
	return slices.Contains([]string{"if", "while", "for", "with"}, tokens[head].text)
}

// jsEndsOperand reports whether an operator may follow token i.
func jsEndsOperand(tokens []jsToken, i int) bool {
	if i < 0 || tokens[i].inType {
		return false
	}
	switch tok := tokens[i]; tok.kind {
	case jsTokIdent:
		return jsIsMemberName(tokens, i) || !slices.Contains(jsReserved, tok.text)
	case jsTokUnknown:
		return false
	case jsTokPunct:
		switch tok.text {
		case ")":
			return !jsClosesCondition(tokens, i)
		case "]":
			return true
		case "}":
			return !tok.bodyEnd
		}
		return tok.postfix
	}
	return true
}

func jsStartsOperand(tok jsToken) bool {
	if tok.inType {
		return false
	}
	switch tok.kind {
	case jsTokIdent:
		return !slices.Contains(jsReserved, tok.text) ||
			slices.Contains([]string{"await", "class", "delete", "function", "new", "typeof", "void", "yield"}, tok.text)
	case jsTokPrivate, jsTokUnknown:
		return false
	case jsTokPunct:
		return slices.Contains([]string{"(", "[", "{", "+", "-", "!", "~", "++", "--"}, tok.text)
	}
	return true
}

func jsIsBinary(tokens []jsToken, i int) bool {
	return i+1 < len(tokens) && jsEndsOperand(tokens, i-1) && jsStartsOperand(tokens[i+1])
}

// jsIsRemovableNot reports whether the '!' at i negates an operand and can go.
// Without the '!' a statement could join the line before, or become a
// declaration or block.
func jsIsRemovableNot(tokens []jsToken, i int) bool {
	if i == 0 || i+1 >= len(tokens) || tokens[i].postfix || tokens[i-1].is("!") {
		return false
	}
	if tokens[i].stmtStart && !tokens[i-1].is(";") && !tokens[i-1].is("{") && !tokens[i-1].is(":") {
		return false
	}
	next := tokens[i+1]
	if next.isIdent("async") && i+2 < len(tokens) && tokens[i+2].isIdent("function") {
		return false
	}
	return jsStartsOperand(next) && !next.is("!") && !next.is("{") && !next.isIdent("function") && !next.isIdent("class")
}

// jsIsArithmetic reports whether swapping the operator at i can change a
// number: not for string concatenation, `x * 1` or `x + 0`.
func jsIsArithmetic(tokens []jsToken, i int) bool {
	if !jsIsBinary(tokens, i) || tokens[i].text == "+" && tokens[i].concat {
		return false
	}
	for _, tok := range []jsToken{tokens[i-1], tokens[i+1]} {
		if tok.kind == jsTokString || tok.kind == jsTokTemplate {
			return false
		}
	}
	right := tokens[i+1]
	if (right.is("-") || right.is("+")) && i+2 < len(tokens) {
		right = tokens[i+2]
	}
	if right.kind != jsTokNumber {
		return true
	}
	same := "0"
	if tokens[i].text == "*" || tokens[i].text == "/" {
		same = "1"
	}
	return strings.TrimSuffix(right.text, "n") != same
}

// jsNextIntLiteral returns the literal for N+1 in base 10. From 2^53 on, N+1
// can be the same number as N.
func jsNextIntLiteral(raw string) (string, bool) {
	digits := strings.ReplaceAll(raw, "_", "")
	base := 10
	if len(digits) > 1 && digits[0] == '0' {
		switch digits[1] {
		case 'x', 'X':
			base = 16
		case 'o', 'O':
			base = 8
		case 'b', 'B':
			base = 2
		default:
			return "", false // legacy octal, or a fraction
		}
		digits = digits[2:]
	}
	// Fractions, exponents and BigInt fail to parse.
	v, err := strconv.ParseUint(digits, base, 53)
	if err != nil {
		return "", false
	}
	return strconv.FormatUint(v+1, 10), true
}

// jsCallStmtEnd returns the index of the ';' that ends the call statement at
// start, when the call is `name(...)` or `a.b(...)` alone on its line.
func jsCallStmtEnd(tokens []jsToken, start int) (int, bool) {
	tok := tokens[start]
	if start == 0 || !tok.stmtStart || !tok.newlineBefore || tok.kind != jsTokIdent ||
		tok.text == "super" || slices.Contains(jsReserved, tok.text) {
		return 0, false
	}
	if prev := tokens[start-1]; !prev.is(";") && !prev.is("{") && !prev.is("}") {
		return 0, false
	}
	i := start + 1
	for i+1 < len(tokens) && tokens[i].is(".") && tokens[i+1].kind == jsTokIdent {
		i += 2
	}
	if i >= len(tokens) || !tokens[i].is("(") {
		return 0, false
	}
	end := tokens[i].match + 1
	if end >= len(tokens) || !tokens[end].is(";") || tokens[end].line != tok.line ||
		end+1 < len(tokens) && tokens[end+1].line == tok.line {
		return 0, false
	}
	return end, true
}

func jsIsDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func jsIsHexDigit(b byte) bool {
	return jsIsDigit(b) || b >= 'a' && b <= 'f' || b >= 'A' && b <= 'F'
}

func jsIsIdentPart(r rune) bool {
	return r == '_' || r == '$' || unicode.IsLetter(r) || unicode.IsDigit(r) ||
		unicode.In(r, unicode.Mn, unicode.Mc, unicode.Pc) || r == '\u200c' || r == '\u200d'
}

func jsIsLineEnd(r rune) bool {
	return r == '\n' || r == '\r' || r == '\u2028' || r == '\u2029'
}

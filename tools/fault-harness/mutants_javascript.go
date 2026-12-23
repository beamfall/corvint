// SPDX-License-Identifier: Apache-2.0
package main

import (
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
	kind           jsTokKind
	text           string
	offset         int
	end            int
	line           int
	endLine        int
	newlineBefore  bool
	spaceBefore    bool
	spaceAfter     bool
	parenCloseFor  int // index of matching '(' for a ')' token, or -1
	braceIsBlock   bool
	braceIsObjType bool
	braceIsClass   bool
	inType         bool
}

type jsParenKind int

const (
	jsParenExpr jsParenKind = iota
	jsParenCond             // if (...), while (...), for (...), switch (...), catch (...), with (...)
	jsParenParams
)

type jsBraceKind int

const (
	jsBraceBlock jsBraceKind = iota
	jsBraceObjectOrPattern
	jsBraceClass
	jsBraceEnum
	jsBraceType
	jsBraceImportExport
)

type jsParenFrame struct {
	openIdx int
	kind    jsParenKind
}

type jsBraceFrame struct {
	openIdx int
	kind    jsBraceKind
}

// jsSites lists every operator site of the named families in one JavaScript or
// TypeScript file whose line is in changed (FIH-V1-003).
func jsSites(name string, src []byte, changed lineSet, families []string) ([]fault, error) {
	dialect := jsDialectFor(name)
	tokens, err := jsLex(src, dialect)
	if err != nil {
		return nil, err
	}
	if len(changed) == 0 || len(families) == 0 || len(tokens) == 0 {
		return nil, nil
	}

	jsMarkContexts(tokens, dialect)

	wantFam := make(map[string]bool, len(families))
	for _, f := range families {
		wantFam[f] = true
	}

	type siteKey struct {
		offset int
		op     string
	}
	seen := make(map[siteKey]bool)
	var sites []fault

	add := func(line, offset int, before, after, family string) {
		if !wantFam[family] || !changed[line] {
			return
		}
		if before == "" || before == after || offset < 0 || offset+len(before) > len(src) {
			return
		}
		if string(src[offset:offset+len(before)]) != before {
			return
		}
		k := siteKey{offset: offset, op: family}
		if seen[k] {
			return
		}
		seen[k] = true
		sites = append(sites, fault{
			Path:     name,
			Line:     line,
			Offset:   offset,
			Before:   before,
			After:    after,
			Operator: family,
		})
	}

	for i := range tokens {
		tok := tokens[i]
		if tok.inType || tok.kind == jsTokUnknown {
			continue
		}

		switch tok.kind {
		case jsTokPunct:
			switch tok.text {
			case "===":
				add(tok.line, tok.offset, "===", "!==", "relational-swap")
			case "!==":
				add(tok.line, tok.offset, "!==", "===", "relational-swap")
			case "==":
				add(tok.line, tok.offset, "==", "!=", "relational-swap")
			case "!=":
				add(tok.line, tok.offset, "!=", "==", "relational-swap")
			case "<=":
				add(tok.line, tok.offset, "<=", ">", "relational-swap")
			case ">=":
				add(tok.line, tok.offset, ">=", "<", "relational-swap")
			case "<", ">":
				if jsIsRelationalAngle(tokens, i) {
					after := ">="
					if tok.text == ">" {
						after = "<="
					}
					add(tok.line, tok.offset, tok.text, after, "relational-swap")
				}
			case "&&":
				add(tok.line, tok.offset, "&&", "||", "boolean-negation")
			case "||":
				add(tok.line, tok.offset, "||", "&&", "boolean-negation")
			case "!":
				if jsIsPrefixNot(tokens, i) {
					add(tok.line, tok.offset, "!", "", "boolean-negation")
				}
			case "+", "-", "*", "/":
				if after, ok := jsBinaryArithSwap(tokens, i); ok {
					add(tok.line, tok.offset, tok.text, after, "arithmetic-swap")
				}
			}

		case jsTokIdent:
			if (tok.text == "true" || tok.text == "false") && jsIsBooleanLiteralValue(tokens, i) {
				after := "false"
				if tok.text == "false" {
					after = "true"
				}
				add(tok.line, tok.offset, tok.text, after, "constant-replacement")
			}

		case jsTokNumber:
			if jsIsNumericLiteralValue(tokens, i) {
				if after, ok := jsNextIntLiteral(tok.text); ok {
					add(tok.line, tok.offset, tok.text, after, "constant-replacement")
				}
			}
		}
	}

	if wantFam["statement-removal"] {
		for i := range tokens {
			if endIdx, ok := jsCallStmtEnd(tokens, i); ok {
				startTok := tokens[i]
				endTok := tokens[endIdx]
				if startTok.line == endTok.endLine {
					before := string(src[startTok.offset:endTok.end])
					add(startTok.line, startTok.offset, before, ";", "statement-removal")
				}
			}
		}
	}

	slices.SortFunc(sites, func(a, b fault) int {
		if a.Offset != b.Offset {
			return a.Offset - b.Offset
		}
		return strings.Compare(a.Operator, b.Operator)
	})
	return sites, nil
}

type jsLexer struct {
	src     []byte
	pos     int
	line    int
	dialect jsDialect
	tokens  []jsToken
	parens  []jsParenFrame
	braces  []jsBraceFrame
}

func jsLex(src []byte, dialect jsDialect) ([]jsToken, error) {
	l := &jsLexer{
		src:     src,
		pos:     0,
		line:    1,
		dialect: dialect,
	}
	if len(src) >= 2 && src[0] == '#' && src[1] == '!' {
		for l.pos < len(src) && src[l.pos] != '\n' && src[l.pos] != '\r' {
			r, w := utf8.DecodeRune(src[l.pos:])
			if r == utf8.RuneError && w == 1 {
				return nil, errors.New("invalid UTF-8")
			}
			if r == '\u2028' || r == '\u2029' {
				break
			}
			l.pos += w
		}
	}
	if err := l.lexUntil(false); err != nil {
		return nil, err
	}
	l.markTrailingSpaces()
	return l.tokens, nil
}

func (l *jsLexer) markTrailingSpaces() {
	for i := range l.tokens {
		end := l.tokens[i].end
		if end < len(l.src) {
			r, _ := utf8.DecodeRune(l.src[end:])
			if jsIsSpaceOrLineTerm(r) {
				l.tokens[i].spaceAfter = true
			}
		}
	}
}

func (l *jsLexer) emit(kind jsTokKind, start, startLine int, nlBefore, spBefore bool) int {
	idx := len(l.tokens)
	l.tokens = append(l.tokens, jsToken{
		kind:          kind,
		text:          string(l.src[start:l.pos]),
		offset:        start,
		end:           l.pos,
		line:          startLine,
		endLine:       l.line,
		newlineBefore: nlBefore,
		spaceBefore:   spBefore,
		parenCloseFor: -1,
	})
	return idx
}

func (l *jsLexer) skipTrivia() (nl, sp bool, err error) {
	for l.pos < len(l.src) {
		b := l.src[l.pos]
		if b == ' ' || b == '\t' || b == '\v' || b == '\f' {
			sp = true
			l.pos++
			continue
		}
		if b == '\n' {
			nl = true
			sp = true
			l.line++
			l.pos++
			continue
		}
		if b == '\r' {
			nl = true
			sp = true
			l.line++
			l.pos++
			if l.pos < len(l.src) && l.src[l.pos] == '\n' {
				l.pos++
			}
			continue
		}
		if b == '/' && l.pos+1 < len(l.src) {
			if l.src[l.pos+1] == '/' {
				sp = true
				l.pos += 2
				for l.pos < len(l.src) {
					r, w := utf8.DecodeRune(l.src[l.pos:])
					if r == utf8.RuneError && w == 1 {
						return nl, sp, errors.New("invalid UTF-8")
					}
					if r == '\n' || r == '\r' || r == '\u2028' || r == '\u2029' {
						break
					}
					l.pos += w
				}
				continue
			}
			if l.src[l.pos+1] == '*' {
				sp = true
				l.pos += 2
				closed := false
				for l.pos < len(l.src) {
					if l.src[l.pos] == '*' && l.pos+1 < len(l.src) && l.src[l.pos+1] == '/' {
						l.pos += 2
						closed = true
						break
					}
					nlHere, errHere := l.consumeLineOrRune()
					if errHere != nil {
						return nl, sp, errHere
					}
					if nlHere {
						nl = true
					}
				}
				if !closed {
					return nl, sp, errors.New("unterminated block comment")
				}
				continue
			}
		}
		if b >= 0x80 {
			r, w := utf8.DecodeRune(l.src[l.pos:])
			if r == utf8.RuneError && w == 1 {
				return nl, sp, errors.New("invalid UTF-8")
			}
			if r == '\u2028' || r == '\u2029' {
				nl = true
				sp = true
				l.line++
				l.pos += w
				continue
			}
			if r == '\ufeff' || unicode.IsSpace(r) {
				sp = true
				l.pos += w
				continue
			}
		}
		break
	}
	return nl, sp, nil
}

func (l *jsLexer) consumeLineOrRune() (bool, error) {
	b := l.src[l.pos]
	if b == '\n' {
		l.line++
		l.pos++
		return true, nil
	}
	if b == '\r' {
		l.line++
		l.pos++
		if l.pos < len(l.src) && l.src[l.pos] == '\n' {
			l.pos++
		}
		return true, nil
	}
	r, w := utf8.DecodeRune(l.src[l.pos:])
	if r == utf8.RuneError && w == 1 {
		return false, errors.New("invalid UTF-8")
	}
	if r == '\u2028' || r == '\u2029' {
		l.line++
		l.pos += w
		return true, nil
	}
	l.pos += w
	return false, nil
}

func (l *jsLexer) lexUntil(stopAtTemplateBrace bool) error {
	baseBraceDepth := len(l.braces)
	for {
		nl, sp, err := l.skipTrivia()
		if err != nil {
			return err
		}
		if l.pos >= len(l.src) {
			if stopAtTemplateBrace {
				return errors.New("unterminated template expression")
			}
			return nil
		}

		start := l.pos
		startLine := l.line
		b := l.src[l.pos]

		if stopAtTemplateBrace && b == '}' && len(l.braces) == baseBraceDepth {
			return nil
		}

		if b == '\'' || b == '"' {
			if err := l.scanString(b); err != nil {
				return err
			}
			l.emit(jsTokString, start, startLine, nl, sp)
			continue
		}

		if b == '`' {
			if err := l.scanTemplate(); err != nil {
				return err
			}
			l.emit(jsTokTemplate, start, startLine, nl, sp)
			continue
		}

		if b == '#' {
			l.pos++
			if l.pos < len(l.src) && l.isIdentStartAt(l.pos) {
				if err := l.scanIdent(); err != nil {
					return err
				}
				l.emit(jsTokPrivate, start, startLine, nl, sp)
			} else {
				l.emit(jsTokUnknown, start, startLine, nl, sp)
			}
			continue
		}

		if (b >= '0' && b <= '9') || (b == '.' && l.pos+1 < len(l.src) && l.src[l.pos+1] >= '0' && l.src[l.pos+1] <= '9') {
			l.scanNumber()
			l.emit(jsTokNumber, start, startLine, nl, sp)
			continue
		}

		if l.isIdentStartAt(l.pos) {
			if err := l.scanIdent(); err != nil {
				return err
			}
			l.emit(jsTokIdent, start, startLine, nl, sp)
			continue
		}

		if b == '/' {
			if l.pos+1 < len(l.src) && l.src[l.pos+1] == '=' {
				if l.slashMode() == jsSlashAmbiguous && l.ambiguousSlashRisky(l.pos) {
					return errors.New("ambiguous /= after closing delimiter")
				}
				if l.slashMode() == jsSlashRegex {
					if err := l.scanRegex(); err != nil {
						return err
					}
					l.emit(jsTokRegex, start, startLine, nl, sp)
					continue
				}
				l.pos += 2
				l.emit(jsTokPunct, start, startLine, nl, sp)
				continue
			}
			switch l.slashMode() {
			case jsSlashRegex:
				if err := l.scanRegex(); err != nil {
					return err
				}
				l.emit(jsTokRegex, start, startLine, nl, sp)
			case jsSlashDiv:
				l.pos++
				l.emit(jsTokPunct, start, startLine, nl, sp)
			case jsSlashAmbiguous:
				if l.ambiguousSlashRisky(l.pos) {
					return errors.New("ambiguous slash after closing delimiter")
				}
				l.pos++
				l.emit(jsTokUnknown, start, startLine, nl, sp)
			}
			continue
		}

		if b == '<' && l.dialect != jsDialectTS && l.inOperandPosition() && l.looksLikeJSXStart() {
			if err := l.scanJSX(); err != nil {
				return err
			}
			l.emit(jsTokJSX, start, startLine, nl, sp)
			continue
		}

		if b == '(' {
			pKind := l.classifyOpenParen()
			l.pos++
			idx := l.emit(jsTokPunct, start, startLine, nl, sp)
			l.parens = append(l.parens, jsParenFrame{openIdx: idx, kind: pKind})
			continue
		}

		if b == ')' {
			l.pos++
			idx := l.emit(jsTokPunct, start, startLine, nl, sp)
			if len(l.parens) > 0 {
				top := l.parens[len(l.parens)-1]
				l.parens = l.parens[:len(l.parens)-1]
				l.tokens[idx].parenCloseFor = top.openIdx
			}
			continue
		}

		if b == '{' {
			bKind := l.classifyOpenBrace()
			l.pos++
			idx := l.emit(jsTokPunct, start, startLine, nl, sp)
			l.braces = append(l.braces, jsBraceFrame{openIdx: idx, kind: bKind})
			l.tokens[idx].braceIsBlock = bKind == jsBraceBlock
			l.tokens[idx].braceIsObjType = bKind == jsBraceType
			l.tokens[idx].braceIsClass = bKind == jsBraceClass
			continue
		}

		if b == '}' {
			l.pos++
			idx := l.emit(jsTokPunct, start, startLine, nl, sp)
			if len(l.braces) > 0 {
				top := l.braces[len(l.braces)-1]
				l.braces = l.braces[:len(l.braces)-1]
				l.tokens[idx].braceIsBlock = top.kind == jsBraceBlock
				l.tokens[idx].braceIsObjType = top.kind == jsBraceType
				l.tokens[idx].braceIsClass = top.kind == jsBraceClass
			}
			continue
		}

		if punct := l.matchPunct(); punct != "" {
			l.pos += len(punct)
			l.emit(jsTokPunct, start, startLine, nl, sp)
			continue
		}

		r, w := utf8.DecodeRune(l.src[l.pos:])
		if r == utf8.RuneError && w == 1 {
			return errors.New("invalid UTF-8")
		}
		l.pos += w
		l.emit(jsTokUnknown, start, startLine, nl, sp)
	}
}

func (l *jsLexer) scanString(quote byte) error {
	l.pos++ // opening quote
	for l.pos < len(l.src) {
		b := l.src[l.pos]
		if b == quote {
			l.pos++
			return nil
		}
		if b == '\\' {
			l.pos++
			if l.pos >= len(l.src) {
				return errors.New("unterminated string escape")
			}
			if _, err := l.consumeLineOrRune(); err != nil {
				return err
			}
			continue
		}
		if b == '\n' || b == '\r' {
			return errors.New("unterminated string literal")
		}
		r, w := utf8.DecodeRune(l.src[l.pos:])
		if r == utf8.RuneError && w == 1 {
			return errors.New("invalid UTF-8")
		}
		if r == '\u2028' || r == '\u2029' {
			l.line++
		}
		l.pos += w
	}
	return errors.New("unterminated string literal")
}

func (l *jsLexer) scanTemplate() error {
	l.pos++ // opening `
	for l.pos < len(l.src) {
		b := l.src[l.pos]
		if b == '`' {
			l.pos++
			return nil
		}
		if b == '\\' {
			l.pos++
			if l.pos >= len(l.src) {
				return errors.New("unterminated template escape")
			}
			if _, err := l.consumeLineOrRune(); err != nil {
				return err
			}
			continue
		}
		if b == '$' && l.pos+1 < len(l.src) && l.src[l.pos+1] == '{' {
			l.pos += 2
			sub := &jsLexer{
				src:     l.src,
				pos:     l.pos,
				line:    l.line,
				dialect: l.dialect,
			}
			if err := sub.lexUntil(true); err != nil {
				return err
			}
			if sub.pos >= len(l.src) || l.src[sub.pos] != '}' {
				return errors.New("unterminated template substitution")
			}
			l.pos = sub.pos + 1
			l.line = sub.line
			continue
		}
		if _, err := l.consumeLineOrRune(); err != nil {
			return err
		}
	}
	return errors.New("unterminated template literal")
}

func (l *jsLexer) scanRegex() error {
	l.pos++ // opening /
	inClass := false
	if l.pos >= len(l.src) {
		return errors.New("unterminated regex literal")
	}
	for l.pos < len(l.src) {
		b := l.src[l.pos]
		if b == '\n' || b == '\r' {
			return errors.New("unterminated regex literal")
		}
		if b == '\\' {
			l.pos++
			if l.pos >= len(l.src) {
				return errors.New("unterminated regex escape")
			}
			r, w := utf8.DecodeRune(l.src[l.pos:])
			if r == utf8.RuneError && w == 1 {
				return errors.New("invalid UTF-8")
			}
			if r == '\n' || r == '\r' || r == '\u2028' || r == '\u2029' {
				return errors.New("unterminated regex escape")
			}
			l.pos += w
			continue
		}
		if b == '[' {
			inClass = true
			l.pos++
			continue
		}
		if b == ']' && inClass {
			inClass = false
			l.pos++
			continue
		}
		if b == '/' && !inClass {
			l.pos++
			for l.pos < len(l.src) {
				r, w := utf8.DecodeRune(l.src[l.pos:])
				if jsIsIdentPart(r) {
					l.pos += w
				} else {
					break
				}
			}
			return nil
		}
		r, w := utf8.DecodeRune(l.src[l.pos:])
		if r == utf8.RuneError && w == 1 {
			return errors.New("invalid UTF-8")
		}
		if r == '\u2028' || r == '\u2029' {
			return errors.New("unterminated regex literal")
		}
		l.pos += w
	}
	return errors.New("unterminated regex literal")
}

func (l *jsLexer) scanNumber() {
	n := len(l.src)
	if l.src[l.pos] == '0' && l.pos+1 < n {
		c := l.src[l.pos+1]
		if c == 'x' || c == 'X' {
			l.pos += 2
			for l.pos < n && (jsIsHexDigit(l.src[l.pos]) || l.src[l.pos] == '_') {
				l.pos++
			}
			l.scanNumberSuffix()
			return
		}
		if c == 'o' || c == 'O' {
			l.pos += 2
			for l.pos < n && ((l.src[l.pos] >= '0' && l.src[l.pos] <= '7') || l.src[l.pos] == '_') {
				l.pos++
			}
			l.scanNumberSuffix()
			return
		}
		if c == 'b' || c == 'B' {
			l.pos += 2
			for l.pos < n && (l.src[l.pos] == '0' || l.src[l.pos] == '1' || l.src[l.pos] == '_') {
				l.pos++
			}
			l.scanNumberSuffix()
			return
		}
	}
	for l.pos < n && ((l.src[l.pos] >= '0' && l.src[l.pos] <= '9') || l.src[l.pos] == '_') {
		l.pos++
	}
	if l.pos < n && l.src[l.pos] == '.' {
		l.pos++
		for l.pos < n && ((l.src[l.pos] >= '0' && l.src[l.pos] <= '9') || l.src[l.pos] == '_') {
			l.pos++
		}
	}
	if l.pos < n && (l.src[l.pos] == 'e' || l.src[l.pos] == 'E') {
		l.pos++
		if l.pos < n && (l.src[l.pos] == '+' || l.src[l.pos] == '-') {
			l.pos++
		}
		for l.pos < n && ((l.src[l.pos] >= '0' && l.src[l.pos] <= '9') || l.src[l.pos] == '_') {
			l.pos++
		}
	}
	l.scanNumberSuffix()
}

func (l *jsLexer) scanNumberSuffix() {
	for l.pos < len(l.src) {
		r, w := utf8.DecodeRune(l.src[l.pos:])
		if jsIsIdentPart(r) {
			l.pos += w
		} else {
			break
		}
	}
}

func (l *jsLexer) isIdentStartAt(pos int) bool {
	if pos >= len(l.src) {
		return false
	}
	b := l.src[pos]
	if (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_' || b == '$' {
		return true
	}
	if b == '\\' && pos+1 < len(l.src) && l.src[pos+1] == 'u' {
		return true
	}
	if b >= 0x80 {
		r, _ := utf8.DecodeRune(l.src[pos:])
		return unicode.IsLetter(r)
	}
	return false
}

func (l *jsLexer) scanIdent() error {
	for l.pos < len(l.src) {
		b := l.src[l.pos]
		if (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' || b == '$' {
			l.pos++
			continue
		}
		if b == '\\' {
			if err := l.scanUnicodeEscape(); err != nil {
				return err
			}
			continue
		}
		if b >= 0x80 {
			r, w := utf8.DecodeRune(l.src[l.pos:])
			if jsIsIdentPart(r) {
				l.pos += w
				continue
			}
		}
		break
	}
	return nil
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

func (l *jsLexer) matchPunct() string {
	rem := l.src[l.pos:]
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
		';', ',', '.', '[', ']', '@':
		return string(rem[:1])
	}
	return ""
}

type jsSlashKind int

const (
	jsSlashRegex jsSlashKind = iota
	jsSlashDiv
	jsSlashAmbiguous
)

func (l *jsLexer) slashMode() jsSlashKind {
	n := len(l.tokens)
	if n == 0 {
		return jsSlashRegex
	}
	prev := l.tokens[n-1]
	switch prev.kind {
	case jsTokNumber, jsTokString, jsTokTemplate, jsTokRegex, jsTokJSX, jsTokPrivate:
		return jsSlashDiv
	case jsTokIdent:
		if n >= 2 && l.tokens[n-2].kind == jsTokPunct && (l.tokens[n-2].text == "." || l.tokens[n-2].text == "?.") {
			return jsSlashDiv
		}
		switch prev.text {
		case "return", "throw", "case", "delete", "void", "typeof", "instanceof", "in", "of", "new", "yield", "await", "else", "do":
			return jsSlashRegex
		}
		return jsSlashDiv
	case jsTokPunct:
		switch prev.text {
		case "]":
			return jsSlashDiv
		case "++", "--":
			return jsSlashAmbiguous
		case ")":
			return l.slashAfterCloseParen(prev)
		case "}":
			return l.slashAfterCloseBrace(prev)
		case "!":
			if l.dialect != jsDialectJS && n >= 2 && !prev.newlineBefore && jsTokenEndsPrimary(l.tokens[n-2]) {
				return jsSlashDiv
			}
			return jsSlashRegex
		default:
			return jsSlashRegex
		}
	}
	return jsSlashAmbiguous
}

func (l *jsLexer) slashAfterCloseParen(closeTok jsToken) jsSlashKind {
	openIdx := closeTok.parenCloseFor
	if openIdx < 0 || openIdx >= len(l.tokens) {
		return jsSlashAmbiguous
	}
	if openIdx == 0 {
		return jsSlashDiv
	}
	before := l.tokens[openIdx-1]
	if before.kind == jsTokIdent && (openIdx < 2 || l.tokens[openIdx-2].text != ".") {
		switch before.text {
		case "if", "while", "for", "with", "switch":
			return jsSlashRegex
		case "catch":
			return jsSlashRegex
		}
	}
	return jsSlashAmbiguous
}

func (l *jsLexer) slashAfterCloseBrace(closeTok jsToken) jsSlashKind {
	if closeTok.braceIsBlock {
		return jsSlashAmbiguous
	}
	return jsSlashAmbiguous
}

// ambiguousSlashRisky reports whether treating the slash at slashPos as
// division versus a regex start could alter how subsequent lines or delimiters
// are lexed (for example if the same line has another unescaped slash, a quote,
// a template backtick or a comment starter).
func (l *jsLexer) ambiguousSlashRisky(slashPos int) bool {
	p := slashPos + 1
	if p < len(l.src) && l.src[p] == '=' {
		p++
	}
	for p < len(l.src) {
		b := l.src[p]
		if b == '\n' || b == '\r' {
			return false
		}
		if b == '/' || b == '\'' || b == '"' || b == '`' || b == '\\' || b == '[' {
			return true
		}
		r, w := utf8.DecodeRune(l.src[p:])
		if r == '\u2028' || r == '\u2029' {
			return false
		}
		p += w
	}
	return false
}

func (l *jsLexer) classifyOpenParen() jsParenKind {
	n := len(l.tokens)
	if n == 0 {
		return jsParenExpr
	}
	prev := l.tokens[n-1]
	if prev.kind == jsTokIdent && (n < 2 || l.tokens[n-2].text != ".") {
		switch prev.text {
		case "if", "while", "for", "switch", "with", "catch":
			return jsParenCond
		case "function":
			return jsParenParams
		}
	}
	if prev.kind == jsTokPunct && prev.text == "*" && n >= 2 && l.tokens[n-2].kind == jsTokIdent && l.tokens[n-2].text == "function" {
		return jsParenParams
	}
	if prev.kind == jsTokIdent && n >= 2 {
		prev2 := l.tokens[n-2]
		if prev2.kind == jsTokIdent && prev2.text == "function" {
			return jsParenParams
		}
		if prev2.kind == jsTokPunct && prev2.text == "*" && n >= 3 && l.tokens[n-3].kind == jsTokIdent && l.tokens[n-3].text == "function" {
			return jsParenParams
		}
	}
	return jsParenExpr
}

func (l *jsLexer) classifyOpenBrace() jsBraceKind {
	n := len(l.tokens)
	if n == 0 {
		return jsBraceBlock
	}
	prev := l.tokens[n-1]
	if prev.kind == jsTokIdent {
		switch prev.text {
		case "import", "export", "type":
			return jsBraceImportExport
		case "interface", "namespace", "module":
			return jsBraceType
		case "enum":
			return jsBraceEnum
		case "class":
			return jsBraceClass
		case "try", "finally", "else", "do":
			return jsBraceBlock
		case "return", "throw", "yield", "await", "case", "of", "in":
			return jsBraceObjectOrPattern
		}
		for k := n - 1; k >= 0 && n-k <= 12; k-- {
			tk := l.tokens[k]
			if tk.kind == jsTokPunct && (tk.text == ";" || tk.text == "{" || tk.text == "}") {
				break
			}
			if tk.kind == jsTokIdent {
				switch tk.text {
				case "interface":
					return jsBraceType
				case "enum":
					return jsBraceEnum
				case "class":
					return jsBraceClass
				case "import", "export":
					return jsBraceImportExport
				}
			}
		}
	}
	if prev.kind == jsTokPunct {
		switch prev.text {
		case "=>", ";", "{", "}", ")":
			return jsBraceBlock
		case ":":
			for k := n - 2; k >= 0 && n-k <= 24; k-- {
				tk := l.tokens[k]
				if tk.kind == jsTokPunct && (tk.text == ";" || tk.text == "{" || tk.text == "}") {
					break
				}
				if tk.kind == jsTokPunct && tk.text == ")" {
					// Return type annotation `function f(): { a: number } {`
					return jsBraceType
				}
				if tk.kind == jsTokIdent && (tk.text == "type" || tk.text == "const" || tk.text == "let" || tk.text == "var" || tk.text == "public" || tk.text == "private" || tk.text == "protected" || tk.text == "readonly") {
					return jsBraceType
				}
			}
			return jsBraceObjectOrPattern
		case "=":
			for k := n - 2; k >= 0 && n-k <= 16; k-- {
				tk := l.tokens[k]
				if tk.kind == jsTokPunct && (tk.text == ";" || tk.text == "{" || tk.text == "}") {
					break
				}
				if tk.kind == jsTokIdent && tk.text == "type" {
					return jsBraceType
				}
			}
			return jsBraceObjectOrPattern
		case ",", "(", "[", "?", "&&", "||", "??":
			return jsBraceObjectOrPattern
		}
	}
	return jsBraceBlock
}

func (l *jsLexer) inOperandPosition() bool {
	n := len(l.tokens)
	if n == 0 {
		return true
	}
	prev := l.tokens[n-1]
	if prev.kind == jsTokIdent {
		if n >= 2 && l.tokens[n-2].kind == jsTokPunct && (l.tokens[n-2].text == "." || l.tokens[n-2].text == "?.") {
			return false
		}
		switch prev.text {
		case "return", "throw", "case", "delete", "void", "typeof", "instanceof", "in", "of", "new", "yield", "await", "else", "do":
			return true
		}
		return false
	}
	if prev.kind == jsTokPunct {
		switch prev.text {
		case ")", "]", "++", "--":
			return false
		case "}":
			return prev.braceIsBlock
		default:
			return true
		}
	}
	return false
}

func (l *jsLexer) looksLikeJSXStart() bool {
	if l.pos+1 >= len(l.src) {
		return false
	}
	if len(l.tokens) > 0 {
		prev := l.tokens[len(l.tokens)-1]
		if prev.kind == jsTokIdent {
			switch prev.text {
			case "function", "class", "interface", "type", "async":
				return false
			}
		}
	}
	next := l.src[l.pos+1]
	if next == '>' {
		return true
	}
	if !((next >= 'a' && next <= 'z') || (next >= 'A' && next <= 'Z') || next == '_' || next == '$') {
		return false
	}
	if l.dialect == jsDialectTSX {
		// In TSX, `<T,>(x) =>` or `<T extends U>(x) =>` is a generic arrow;
		// `<Tag>` or `<Tag attr=...>` or `<Tag/>` is JSX.
		p := l.pos + 1
		for p < len(l.src) {
			b := l.src[p]
			if (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' || b == '$' || b == '.' || b == '-' || b == ':' {
				p++
				continue
			}
			break
		}
		if p < len(l.src) && l.src[p] == ',' {
			return false
		}
		for p < len(l.src) && (l.src[p] == ' ' || l.src[p] == '\t') {
			p++
		}
		if p+7 <= len(l.src) && string(l.src[p:p+7]) == "extends" {
			afterExt := p + 7
			if afterExt < len(l.src) && (l.src[afterExt] == ' ' || l.src[afterExt] == '\t' || l.src[afterExt] == '\n' || l.src[afterExt] == '\r') {
				// In JSX an attribute `extends=...` has `=` after whitespace/nothing; a constraint `extends T` does not start with `=`.
				q := afterExt
				for q < len(l.src) && (l.src[q] == ' ' || l.src[q] == '\t') {
					q++
				}
				if q >= len(l.src) || l.src[q] != '=' {
					return false
				}
			}
		}
		if p < len(l.src) && l.src[p] == '>' {
			// `<T>(x) =>` in TSX is invalid syntax anyway unless `<T,>`, except `<T>(x)` type assertion is forbidden in TSX!
			// TypeScript forbids `<Type>expr` assertions in .tsx files.
			return true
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
		if err := l.skipJSXSpace(); err != nil {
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
				if err := l.scanJSXExpr(); err != nil {
					return err
				}
				continue
			}
			if b == '>' || b == '}' {
				return errors.New("unexpected JSX delimiter in text")
			}
			if _, err := l.consumeLineOrRune(); err != nil {
				return err
			}
		}
	}
}

func (l *jsLexer) skipJSXSpace() error {
	for l.pos < len(l.src) {
		b := l.src[l.pos]
		if b == ' ' || b == '\t' || b == '\v' || b == '\f' {
			l.pos++
			continue
		}
		if b == '\n' || b == '\r' {
			if _, err := l.consumeLineOrRune(); err != nil {
				return err
			}
			continue
		}
		break
	}
	return nil
}

func (l *jsLexer) scanJSXTagName() bool {
	if l.pos >= len(l.src) {
		return false
	}
	b := l.src[l.pos]
	if !((b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_' || b == '$') {
		return false
	}
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '$' || c == '-' || c == '.' || c == ':' {
			l.pos++
			continue
		}
		break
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
			if err := l.scanJSXExpr(); err != nil {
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
		if _, err := l.consumeLineOrRune(); err != nil {
			return err
		}
	}
	return errors.New("unterminated JSX attribute string")
}

func (l *jsLexer) scanJSXExpr() error {
	l.pos++ // consume '{'
	sub := &jsLexer{
		src:     l.src,
		pos:     l.pos,
		line:    l.line,
		dialect: l.dialect,
	}
	if err := sub.lexUntil(true); err != nil {
		return err
	}
	if sub.pos >= len(l.src) || l.src[sub.pos] != '}' {
		return errors.New("unterminated JSX expression")
	}
	l.pos = sub.pos + 1
	l.line = sub.line
	return nil
}

// jsMarkContexts sets inType=true on tokens that belong to TypeScript type
// declarations, type annotations, type assertions (`as T`, `satisfies T`,
// `<T>x` in .ts), type parameter lists, heritage clauses (`extends`/`implements`),
// decorators, and `import`/`export ... from` declarations.
func jsMarkContexts(tokens []jsToken, dialect jsDialect) {
	n := len(tokens)
	i := 0
	for i < n {
		tok := tokens[i]

		// Decorator `@expr`.
		if tok.kind == jsTokPunct && tok.text == "@" {
			end := jsDecoratorEnd(tokens, i)
			jsMarkRange(tokens, i, end)
			i = end
			continue
		}

		// `import` statement (not `import(...)` dynamic call or `import.meta`).
		if tok.kind == jsTokIdent && tok.text == "import" && !jsIsMemberName(tokens, i) {
			if i+1 < n && tokens[i+1].kind == jsTokPunct && (tokens[i+1].text == "(" || tokens[i+1].text == ".") {
				i++
				continue
			}
			end := jsImportExportStmtEnd(tokens, i, true)
			jsMarkRange(tokens, i, end)
			i = end
			continue
		}

		// `export ... from '...'`, `export type ...`, `export * ...`, `export { ... }`.
		if tok.kind == jsTokIdent && tok.text == "export" && !jsIsMemberName(tokens, i) {
			if end, ok := jsExportSpecEnd(tokens, i); ok {
				jsMarkRange(tokens, i, end)
				i = end
				continue
			}
		}

		// `declare ...` ambient declaration.
		if dialect != jsDialectJS && tok.kind == jsTokIdent && tok.text == "declare" && !jsIsMemberName(tokens, i) && jsStartsStmtOrDecl(tokens, i) {
			if i+1 < n && !tokens[i+1].newlineBefore && tokens[i+1].kind == jsTokIdent {
				end := jsAmbientDeclEnd(tokens, i)
				jsMarkRange(tokens, i, end)
				i = end
				continue
			}
		}

		// `interface Name ... { ... }`
		if dialect != jsDialectJS && tok.kind == jsTokIdent && tok.text == "interface" && !jsIsMemberName(tokens, i) && jsStartsStmtOrDecl(tokens, i) {
			if i+1 < n && !tokens[i+1].newlineBefore && tokens[i+1].kind == jsTokIdent {
				end := jsInterfaceEnd(tokens, i)
				jsMarkRange(tokens, i, end)
				i = end
				continue
			}
		}

		// `type Name<...> = ...`
		if dialect != jsDialectJS && tok.kind == jsTokIdent && tok.text == "type" && !jsIsMemberName(tokens, i) && jsStartsStmtOrDecl(tokens, i) {
			if i+1 < n && !tokens[i+1].newlineBefore && tokens[i+1].kind == jsTokIdent {
				end := jsTypeAliasEnd(tokens, i)
				jsMarkRange(tokens, i, end)
				i = end
				continue
			}
		}

		// `enum Name { ... }` or `const enum Name { ... }`
		if dialect != jsDialectJS && tok.kind == jsTokIdent && tok.text == "enum" && !jsIsMemberName(tokens, i) {
			if i+1 < n && tokens[i+1].kind == jsTokIdent {
				end := jsInterfaceEnd(tokens, i)
				jsMarkRange(tokens, i, end)
				i = end
				continue
			}
		}

		// Class `extends` / `implements` heritage clause up to `{`.
		if tok.kind == jsTokIdent && (tok.text == "extends" || (dialect != jsDialectJS && tok.text == "implements")) && !jsIsMemberName(tokens, i) {
			end := jsHeritageEnd(tokens, i)
			jsMarkRange(tokens, i, end)
			i = end
			continue
		}

		if dialect != jsDialectJS {
			// Generic parameter or type argument list `<...>` when clearly attached to a declaration, call or type assertion.
			if tok.kind == jsTokPunct && tok.text == "<" {
				if end, ok := jsTypeAngleSpan(tokens, i, dialect); ok {
					jsMarkRange(tokens, i, end)
					i = end
					continue
				}
			}

			// `as Type` or `satisfies Type`.
			if tok.kind == jsTokIdent && (tok.text == "as" || tok.text == "satisfies") && !tok.newlineBefore && i > 0 && jsTokenCanEndOperand(tokens[i-1]) {
				end := jsScanTypeExpr(tokens, i+1, false)
				jsMarkRange(tokens, i, end)
				i = end
				continue
			}

			// Type annotation `: Type` (excluding ternary `? expr : expr`, object literal `{ key: val }`, `case x:`, and labels).
			if tok.kind == jsTokPunct && tok.text == ":" && jsIsTypeAnnotationColon(tokens, i) {
				allowArrow := jsColonAllowsFunctionTypeArrow(tokens, i)
				end := jsScanTypeExpr(tokens, i+1, allowArrow)
				jsMarkRange(tokens, i, end)
				i = end
				continue
			}
		}

		i++
	}
}

func jsMarkRange(tokens []jsToken, start, end int) {
	if start < 0 {
		start = 0
	}
	if end > len(tokens) {
		end = len(tokens)
	}
	for k := start; k < end; k++ {
		tokens[k].inType = true
	}
}

func jsStartsStmtOrDecl(tokens []jsToken, i int) bool {
	if i == 0 {
		return true
	}
	prev := tokens[i-1]
	if prev.kind == jsTokIdent && (prev.text == "export" || prev.text == "declare" || prev.text == "const" || prev.text == "abstract") {
		return true
	}
	if prev.kind == jsTokPunct {
		switch prev.text {
		case ";", "{", "}":
			return true
		}
	}
	return tokens[i].newlineBefore && !jsPrevContinuesExpr(prev)
}

func jsPrevContinuesExpr(prev jsToken) bool {
	if prev.kind == jsTokPunct {
		switch prev.text {
		case ".", "?.", "(", "[", ",", "=", "+", "-", "*", "/", "%", "&&", "||", "??", "?", ":":
			return true
		}
	}
	return false
}

func jsIsMemberName(tokens []jsToken, i int) bool {
	return i > 0 && tokens[i-1].kind == jsTokPunct && (tokens[i-1].text == "." || tokens[i-1].text == "?.")
}

func jsDecoratorEnd(tokens []jsToken, start int) int {
	n := len(tokens)
	i := start + 1
	if i < n && tokens[i].kind == jsTokPunct && tokens[i].text == "(" {
		return jsSkipBalanced(tokens, i, "(", ")")
	}
	for i < n {
		if tokens[i].kind == jsTokIdent {
			i++
			if i < n && tokens[i].kind == jsTokPunct && tokens[i].text == "." {
				i++
				continue
			}
			if i < n && tokens[i].kind == jsTokPunct && tokens[i].text == "<" {
				if end, ok := jsTryMatchTypeAngle(tokens, i); ok {
					i = end
				}
			}
			if i < n && tokens[i].kind == jsTokPunct && tokens[i].text == "(" {
				i = jsSkipBalanced(tokens, i, "(", ")")
			}
			break
		}
		break
	}
	return i
}

func jsImportExportStmtEnd(tokens []jsToken, start int, isImport bool) int {
	n := len(tokens)
	i := start + 1
	braceDepth := 0
	parenDepth := 0
	for i < n {
		tok := tokens[i]
		if braceDepth == 0 && parenDepth == 0 {
			if tok.kind == jsTokPunct && tok.text == ";" {
				return i + 1
			}
			if tok.kind == jsTokString && i > start {
				// `import 'x'` or `... from 'x'`, optionally followed by `with { ... }` / `assert { ... }` and `;`.
				j := i + 1
				if j < n && !tokens[j].newlineBefore && tokens[j].kind == jsTokIdent && (tokens[j].text == "with" || tokens[j].text == "assert") {
					j++
					if j < n && tokens[j].kind == jsTokPunct && tokens[j].text == "{" {
						j = jsSkipBalanced(tokens, j, "{", "}")
					}
				}
				if j < n && tokens[j].kind == jsTokPunct && tokens[j].text == ";" {
					return j + 1
				}
				return j
			}
			if !isImport && tok.newlineBefore && i > start+1 {
				prev := tokens[i-1]
				if prev.kind == jsTokPunct && prev.text == "}" {
					if tok.kind != jsTokIdent || tok.text != "from" {
						return i
					}
				}
			}
		}
		if tok.kind == jsTokPunct {
			switch tok.text {
			case "{":
				braceDepth++
			case "}":
				if braceDepth > 0 {
					braceDepth--
				}
			case "(":
				parenDepth++
			case ")":
				if parenDepth > 0 {
					parenDepth--
				}
			}
		}
		i++
	}
	return n
}

func jsExportSpecEnd(tokens []jsToken, start int) (int, bool) {
	n := len(tokens)
	if start+1 >= n {
		return start + 1, false
	}
	next := tokens[start+1]
	if next.kind == jsTokIdent && next.text == "type" {
		// `export type { ... } [from '...']` or `export type Foo = ...`
		if start+2 < n && tokens[start+2].kind == jsTokPunct && (tokens[start+2].text == "{" || tokens[start+2].text == "*") {
			return jsImportExportStmtEnd(tokens, start, false), true
		}
		if start+2 < n && tokens[start+2].kind == jsTokIdent {
			return jsTypeAliasEnd(tokens, start+1), true
		}
	}
	if next.kind == jsTokIdent && next.text == "interface" {
		return jsInterfaceEnd(tokens, start+1), true
	}
	if next.kind == jsTokIdent && next.text == "enum" {
		return jsInterfaceEnd(tokens, start+1), true
	}
	if next.kind == jsTokPunct && (next.text == "*" || next.text == "{") {
		return jsImportExportStmtEnd(tokens, start, false), true
	}
	return 0, false
}

func jsAmbientDeclEnd(tokens []jsToken, start int) int {
	n := len(tokens)
	i := start + 1
	for i < n {
		tok := tokens[i]
		if tok.kind == jsTokPunct && tok.text == ";" {
			return i + 1
		}
		if tok.kind == jsTokPunct && tok.text == "{" {
			end := jsSkipBalanced(tokens, i, "{", "}")
			if end < n && tokens[end].kind == jsTokPunct && tokens[end].text == ";" {
				return end + 1
			}
			return end
		}
		if tok.newlineBefore && i > start+2 && !jsPrevContinuesExpr(tokens[i-1]) && tokens[i-1].kind != jsTokIdent {
			return i
		}
		i++
	}
	return n
}

func jsInterfaceEnd(tokens []jsToken, start int) int {
	n := len(tokens)
	i := start + 1
	angleDepth := 0
	for i < n {
		tok := tokens[i]
		if tok.kind == jsTokPunct {
			if tok.text == "<" {
				angleDepth++
			} else if tok.text == ">" && angleDepth > 0 {
				angleDepth--
			} else if tok.text == "{" && angleDepth == 0 {
				return jsSkipBalanced(tokens, i, "{", "}")
			} else if tok.text == ";" && angleDepth == 0 {
				return i + 1
			}
		}
		i++
	}
	return n
}

func jsTypeAliasEnd(tokens []jsToken, start int) int {
	n := len(tokens)
	i := start + 1 // identifier after `type`
	if i < n && tokens[i].kind == jsTokIdent {
		i++
	}
	if i < n && tokens[i].kind == jsTokPunct && tokens[i].text == "<" {
		if end, ok := jsTryMatchTypeAngle(tokens, i); ok {
			i = end
		}
	}
	if i < n && tokens[i].kind == jsTokPunct && tokens[i].text == "=" {
		i++
	}
	end := jsScanTypeExpr(tokens, i, true)
	if end < n && tokens[end].kind == jsTokPunct && tokens[end].text == ";" {
		end++
	}
	return end
}

func jsHeritageEnd(tokens []jsToken, start int) int {
	n := len(tokens)
	i := start + 1
	angleDepth := 0
	parenDepth := 0
	bracketDepth := 0
	for i < n {
		tok := tokens[i]
		if tok.kind == jsTokPunct {
			switch tok.text {
			case "<":
				angleDepth++
			case ">":
				if angleDepth > 0 {
					angleDepth--
				}
			case ">>":
				angleDepth = max(0, angleDepth-2)
			case ">>>":
				angleDepth = max(0, angleDepth-3)
			case "(":
				parenDepth++
			case ")":
				if parenDepth > 0 {
					parenDepth--
				}
			case "[":
				bracketDepth++
			case "]":
				if bracketDepth > 0 {
					bracketDepth--
				}
			case "{":
				if angleDepth == 0 && parenDepth == 0 && bracketDepth == 0 {
					return i
				}
			case ";":
				if angleDepth == 0 && parenDepth == 0 && bracketDepth == 0 {
					return i
				}
			}
		}
		i++
	}
	return n
}

func jsSkipBalanced(tokens []jsToken, start int, open, close string) int {
	depth := 0
	for i := start; i < len(tokens); i++ {
		if tokens[i].kind == jsTokPunct {
			if tokens[i].text == open {
				depth++
			} else if tokens[i].text == close {
				depth--
				if depth == 0 {
					return i + 1
				}
			}
		}
	}
	return len(tokens)
}

func jsTypeAngleSpan(tokens []jsToken, start int, dialect jsDialect) (int, bool) {
	// 1. In .ts/.mts/.cts (not .tsx), a `<` in operand position is a type assertion `<Type>expr` or generic arrow `<T>(x) =>`.
	if dialect == jsDialectTS && jsAtOperandPosition(tokens, start) {
		if end, ok := jsTryMatchTypeAngle(tokens, start); ok {
			return end, true
		}
	}
	// 2. Generic arrow in TSX `<T,>(...) =>` or `<T extends U>(...) =>` or generic function `function foo<T>(...)` / `function<T>(...)` / `class C<T>`.
	if end, ok := jsTryMatchTypeAngle(tokens, start); ok {
		if end < len(tokens) && tokens[end].kind == jsTokPunct && tokens[end].text == "(" {
			// Generic call `fn<T>(x)`, generic function `function f<T>(x)`, or generic arrow `<T>(x) =>`.
			if start > 0 && (tokens[start-1].kind == jsTokIdent || (tokens[start-1].kind == jsTokPunct && (tokens[start-1].text == "]" || tokens[start-1].text == ")"))) {
				return end, true
			}
			afterParen := jsSkipBalanced(tokens, end, "(", ")")
			if afterParen < len(tokens) && tokens[afterParen].kind == jsTokPunct && (tokens[afterParen].text == "=>" || tokens[afterParen].text == ":") {
				return end, true
			}
		}
		if end < len(tokens) && tokens[end].kind == jsTokTemplate && start > 0 && tokens[start-1].kind == jsTokIdent {
			// Tagged template with type args: `tag<T>`...``
			return end, true
		}
		if start > 0 && tokens[start-1].kind == jsTokIdent {
			if start >= 2 && tokens[start-2].kind == jsTokIdent {
				switch tokens[start-2].text {
				case "class", "interface", "type", "function":
					return end, true
				}
			}
			if tokens[start-1].text == "function" {
				return end, true
			}
		}
	}
	return 0, false
}

func jsTryMatchTypeAngle(tokens []jsToken, start int) (int, bool) {
	n := len(tokens)
	if start >= n || tokens[start].kind != jsTokPunct || tokens[start].text != "<" {
		return 0, false
	}
	angleDepth := 1
	parenDepth := 0
	braceDepth := 0
	bracketDepth := 0
	for i := start + 1; i < n; i++ {
		tok := tokens[i]
		if tok.kind == jsTokPunct {
			switch tok.text {
			case "<":
				angleDepth++
			case ">":
				if parenDepth == 0 && braceDepth == 0 && bracketDepth == 0 {
					angleDepth--
					if angleDepth == 0 {
						return i + 1, true
					}
				}
			case ">>":
				if parenDepth == 0 && braceDepth == 0 && bracketDepth == 0 && angleDepth == 1 {
					return 0, false
				}
				if parenDepth == 0 && braceDepth == 0 && bracketDepth == 0 && angleDepth >= 2 {
					angleDepth -= 2
					if angleDepth == 0 {
						return i + 1, true
					}
				}
			case "(":
				parenDepth++
			case ")":
				if parenDepth == 0 {
					return 0, false
				}
				parenDepth--
			case "{":
				braceDepth++
			case "}":
				if braceDepth == 0 {
					return 0, false
				}
				braceDepth--
			case "[":
				bracketDepth++
			case "]":
				if bracketDepth == 0 {
					return 0, false
				}
				bracketDepth--
			case ";":
				if braceDepth == 0 {
					return 0, false
				}
			case "&&", "||", "==", "===", "!=", "!==", "+=", "-=", "*=", "/=":
				if parenDepth == 0 && braceDepth == 0 && bracketDepth == 0 {
					return 0, false
				}
			}
		}
	}
	return 0, false
}

func jsAtOperandPosition(tokens []jsToken, idx int) bool {
	if idx == 0 {
		return true
	}
	prev := tokens[idx-1]
	if prev.kind == jsTokIdent {
		if jsIsMemberName(tokens, idx-1) {
			return false
		}
		switch prev.text {
		case "return", "throw", "case", "delete", "void", "typeof", "instanceof", "in", "of", "new", "yield", "await", "else", "do":
			return true
		}
		return false
	}
	if prev.kind == jsTokPunct {
		switch prev.text {
		case ")", "]", "++", "--":
			return false
		case "}":
			return prev.braceIsBlock
		default:
			return true
		}
	}
	return false
}

func jsIsTypeAnnotationColon(tokens []jsToken, idx int) bool {
	if idx == 0 {
		return false
	}
	// Find enclosing delimiter `(`, `{`, `[`, or statement boundary, while tracking `?` at depth 0 for ternaries.
	parenDepth := 0
	braceDepth := 0
	bracketDepth := 0
	for k := idx - 1; k >= 0; k-- {
		tk := tokens[k]
		if tk.kind == jsTokPunct {
			switch tk.text {
			case ")":
				parenDepth++
			case "(":
				if parenDepth > 0 {
					parenDepth--
					continue
				}
				// Inside `(...)`: parameter list or grouped expression.
				// We already had no unmatched `?`, so inside `(...)` a `:` is a parameter type annotation `(x: T)`!
				return true
			case "}":
				braceDepth++
			case "{":
				if braceDepth > 0 {
					braceDepth--
					continue
				}
				// Directly inside `{ ... }`.
				if tk.braceIsObjType {
					return true
				}
				if tk.braceIsClass {
					return true
				}
				if !tk.braceIsBlock {
					// Object literal or destructuring pattern `{ a: 1 }`: `:` is property value / binding rename, NOT a type!
					return false
				}
				// Inside a block `{ ... }`: check statement start after `{`.
				return jsColonInBlockOrStmt(tokens, k+1, idx, false)
			case "]":
				bracketDepth++
			case "[":
				if bracketDepth > 0 {
					bracketDepth--
					continue
				}
				return false
			case ";":
				if parenDepth == 0 && braceDepth == 0 && bracketDepth == 0 {
					return jsColonInBlockOrStmt(tokens, k+1, idx, jsEnclosedInClass(tokens, k))
				}
			case "?":
				if parenDepth == 0 && braceDepth == 0 && bracketDepth == 0 {
					// Optional param/property `x?: T` has `?` immediately before `:`, whereas ternary `c ? a : b` has an expression between `?` and `:`.
					return k == idx-1
				}
			}
		}
	}
	return jsColonInBlockOrStmt(tokens, 0, idx, false)
}

func jsEnclosedInClass(tokens []jsToken, idx int) bool {
	braceDepth := 0
	for k := idx; k >= 0; k-- {
		tk := tokens[k]
		if tk.kind == jsTokPunct {
			if tk.text == "}" {
				braceDepth++
			} else if tk.text == "{" {
				if braceDepth > 0 {
					braceDepth--
					continue
				}
				return tk.braceIsClass
			}
		}
	}
	return false
}

func jsColonInBlockOrStmt(tokens []jsToken, stmtStart, colonIdx int, inClass bool) bool {
	if stmtStart >= colonIdx {
		return false
	}
	first := tokens[stmtStart]
	// `case expr:` or `default:`
	if first.kind == jsTokIdent && (first.text == "case" || first.text == "default") {
		return false
	}
	if inClass {
		return true
	}
	// Label `label: stmt` at statement start: single identifier followed immediately by `:`.
	if colonIdx == stmtStart+1 && first.kind == jsTokIdent {
		return false
	}
	// Return type annotation `function f(): T` or `): T =>` or method `m(): T {`.
	prev := tokens[colonIdx-1]
	if prev.kind == jsTokPunct && prev.text == ")" {
		return true
	}
	// Variable or class field declaration `const x: T`, `let {a}: T`, `public x: T`, `readonly x?: T`.
	for k := stmtStart; k < colonIdx; k++ {
		tk := tokens[k]
		if tk.kind == jsTokPunct && tk.text == "=" {
			return prev.kind == jsTokPunct && prev.text == ")"
		}
		if tk.kind == jsTokIdent {
			switch tk.text {
			case "const", "let", "var", "public", "private", "protected", "readonly", "static", "abstract", "override", "accessor":
				return true
			}
		}
	}
	return false
}

func jsColonAllowsFunctionTypeArrow(tokens []jsToken, colonIdx int) bool {
	// `: (a: number) => boolean` uses `=>` inside the type unless `:` is itself the return-type colon of an arrow function `(x): T => body`.
	if colonIdx > 0 && tokens[colonIdx-1].kind == jsTokPunct && tokens[colonIdx-1].text == ")" {
		return false
	}
	return true
}

func jsScanTypeExpr(tokens []jsToken, start int, allowTopArrow bool) int {
	n := len(tokens)
	i := start
	parenDepth := 0
	braceDepth := 0
	bracketDepth := 0
	angleDepth := 0

	for i < n {
		tok := tokens[i]
		atTop := parenDepth == 0 && braceDepth == 0 && bracketDepth == 0 && angleDepth == 0

		if atTop {
			if tok.kind == jsTokPunct {
				switch tok.text {
				case ";", ",", ")", "]", "}":
					return i
				case "=":
					return i
				case "=>":
					if !allowTopArrow {
						return i
					}
				case "{":
					// If we already consumed a return type (e.g. `function f(): T {`), `{` starts the function body, not an object type!
					if i > start {
						prev := tokens[i-1]
						if !(prev.kind == jsTokPunct && (prev.text == "|" || prev.text == "&" || prev.text == "=>" || prev.text == ":")) &&
							!(prev.kind == jsTokIdent && (prev.text == "extends" || prev.text == "is")) {
							return i
						}
					}
				}
			}
			// Automatic semicolon insertion boundary after a complete type token.
			if i > start && tok.newlineBefore {
				prev := tokens[i-1]
				prevContinuesType := (prev.kind == jsTokPunct && (prev.text == "|" || prev.text == "&" || prev.text == "?" || prev.text == ":" || prev.text == "=>")) ||
					(prev.kind == jsTokIdent && (prev.text == "keyof" || prev.text == "typeof" || prev.text == "readonly" || prev.text == "infer" || prev.text == "extends" || prev.text == "unique" || prev.text == "asserts" || prev.text == "is"))
				nextContinuesType := (tok.kind == jsTokPunct && (tok.text == "|" || tok.text == "&" || tok.text == "?" || tok.text == ":" || tok.text == "[")) ||
					(tok.kind == jsTokIdent && (tok.text == "extends" || tok.text == "is"))
				if !prevContinuesType && !nextContinuesType {
					return i
				}
			}
			// Binary runtime operators after `as T` / `satisfies T` terminate the type expression (`x as number + 1`, `x as number < 2`, `a as boolean && b`).
			if i > start && tok.kind == jsTokPunct {
				switch tok.text {
				case "+", "-", "/", "%", "**", "&&", "||", "??", "==", "===", "!=", "!==", "<=", ">=",
					"+=", "-=", "*=", "/=", "%=", "&&=", "||=", "??=", "instanceof":
					return i
				case "*":
					return i
				case "<", ">":
					if tok.text == "<" {
						// `<` immediately after a type identifier starts type arguments `Foo<Bar>`, whereas `x as number < y` has space before `<` or follows a non-generic type.
						prev := tokens[i-1]
						if prev.kind == jsTokIdent && !tok.spaceBefore {
							angleDepth++
							i++
							continue
						}
						if prev.kind == jsTokIdent {
							if _, ok := jsTryMatchTypeAngle(tokens, i); ok && !jsPrimitiveTypeName(prev.text) {
								angleDepth++
								i++
								continue
							}
						}
					}
					return i
				}
			}
			if i > start && tok.kind == jsTokIdent && (tok.text == "instanceof" || tok.text == "in" || tok.text == "as" || tok.text == "satisfies") {
				return i
			}
		}

		if tok.kind == jsTokPunct {
			switch tok.text {
			case "(":
				parenDepth++
			case ")":
				if parenDepth > 0 {
					parenDepth--
				}
			case "{":
				braceDepth++
			case "}":
				if braceDepth > 0 {
					braceDepth--
				}
			case "[":
				bracketDepth++
			case "]":
				if bracketDepth > 0 {
					bracketDepth--
				}
			case "<":
				angleDepth++
			case ">":
				if angleDepth > 0 && parenDepth == 0 && braceDepth == 0 && bracketDepth == 0 {
					angleDepth--
				}
			case ">>":
				if angleDepth > 0 && parenDepth == 0 && braceDepth == 0 && bracketDepth == 0 {
					angleDepth = max(0, angleDepth-2)
				}
			case ">>>":
				if angleDepth > 0 && parenDepth == 0 && braceDepth == 0 && bracketDepth == 0 {
					angleDepth = max(0, angleDepth-3)
				}
			}
		}
		i++
	}
	return n
}

func jsPrimitiveTypeName(s string) bool {
	switch s {
	case "number", "string", "boolean", "bigint", "symbol", "void", "undefined", "null", "never", "unknown", "any", "object":
		return true
	}
	return false
}

func jsTokenEndsPrimary(tok jsToken) bool {
	switch tok.kind {
	case jsTokIdent:
		return !jsIsKeywordNotValue(tok.text)
	case jsTokNumber, jsTokString, jsTokTemplate, jsTokRegex, jsTokJSX, jsTokPrivate:
		return true
	case jsTokPunct:
		return tok.text == ")" || tok.text == "]" || (tok.text == "}" && !tok.braceIsBlock)
	}
	return false
}

func jsTokenCanEndOperand(tok jsToken) bool {
	if tok.inType || tok.kind == jsTokUnknown {
		return false
	}
	switch tok.kind {
	case jsTokIdent:
		return !jsIsKeywordNotValue(tok.text)
	case jsTokNumber, jsTokString, jsTokTemplate, jsTokRegex, jsTokJSX, jsTokPrivate:
		return true
	case jsTokPunct:
		switch tok.text {
		case ")", "]", "++", "--":
			return true
		case "!":
			return true
		case "}":
			return !tok.braceIsBlock
		}
	}
	return false
}

func jsTokenCanStartOperand(tok jsToken) bool {
	if tok.inType || tok.kind == jsTokUnknown {
		return false
	}
	switch tok.kind {
	case jsTokIdent:
		switch tok.text {
		case "true", "false", "null", "undefined", "this", "super", "new", "typeof", "void", "delete", "await", "yield", "function", "class", "async":
			return true
		}
		return !jsIsKeywordNotValue(tok.text)
	case jsTokNumber, jsTokString, jsTokTemplate, jsTokRegex, jsTokJSX:
		return true
	case jsTokPunct:
		switch tok.text {
		case "(", "[", "{", "+", "-", "!", "~", "++", "--":
			return true
		}
	}
	return false
}

func jsIsKeywordNotValue(s string) bool {
	switch s {
	case "break", "case", "catch", "class", "const", "continue", "debugger", "default",
		"delete", "do", "else", "enum", "export", "extends", "finally", "for", "function",
		"if", "import", "in", "instanceof", "let", "new", "return", "switch", "throw",
		"try", "typeof", "var", "void", "while", "with", "yield", "await", "interface",
		"implements", "package", "private", "protected", "public", "static", "as", "of":
		return true
	}
	return false
}

func jsIsRelationalAngle(tokens []jsToken, idx int) bool {
	if idx <= 0 || idx+1 >= len(tokens) {
		return false
	}
	tok := tokens[idx]
	if !tok.spaceBefore || !tok.spaceAfter {
		return false
	}
	prev := tokens[idx-1]
	next := tokens[idx+1]
	if !jsTokenCanEndOperand(prev) || !jsTokenCanStartOperand(next) {
		return false
	}
	// Extra guard against `f < T > (x)` spaced generic call when `>` has `(` or `=>` right after.
	if tok.text == "<" {
		if end, ok := jsTryMatchTypeAngle(tokens, idx); ok && end < len(tokens) {
			after := tokens[end]
			if after.kind == jsTokPunct && (after.text == "(" || after.text == "=>") {
				return false
			}
		}
	}
	if tok.text == ">" {
		if next.kind == jsTokPunct && (next.text == "=>" || next.text == "{" || next.text == ":") {
			return false
		}
	}
	return true
}

func jsIsPrefixNot(tokens []jsToken, idx int) bool {
	// Skip `!!` (both bangs).
	if idx > 0 && tokens[idx-1].kind == jsTokPunct && tokens[idx-1].text == "!" {
		return false
	}
	if idx+1 < len(tokens) && tokens[idx+1].kind == jsTokPunct && tokens[idx+1].text == "!" {
		return false
	}
	// Must have an operand after `!`.
	if idx+1 >= len(tokens) || !jsTokenCanStartOperand(tokens[idx+1]) {
		return false
	}
	// Distinguish prefix `!expr` from TypeScript postfix non-null `expr!` and definite assignment `let x!: T`.
	if idx > 0 && !tokens[idx].newlineBefore && jsTokenEndsPrimary(tokens[idx-1]) {
		return false
	}
	return true
}

func jsBinaryArithSwap(tokens []jsToken, idx int) (string, bool) {
	if idx <= 0 || idx+1 >= len(tokens) {
		return "", false
	}
	tok := tokens[idx]
	prev := tokens[idx-1]
	next := tokens[idx+1]

	// Generator `*` (`function*`, `*method()`, `yield*`) and `import * as` / `export * from`.
	if tok.text == "*" {
		if prev.kind == jsTokIdent && (prev.text == "function" || prev.text == "yield" || prev.text == "import" || prev.text == "export") {
			return "", false
		}
		if prev.kind == jsTokIdent && (prev.text == "async" || prev.text == "static" || prev.text == "public" || prev.text == "private" || prev.text == "protected") {
			return "", false
		}
		if prev.kind == jsTokPunct && (prev.text == "{" || prev.text == "}" || prev.text == ";") {
			return "", false
		}
	}

	// Unary `+` or `-`: if `prev` cannot end an operand, this is unary!
	// Also beware `a\n+b` where `prev` is `)` after `if (c) +b`!
	if prev.kind == jsTokPunct && prev.text == ")" && prev.parenCloseFor >= 0 && prev.parenCloseFor > 0 {
		beforeParen := tokens[prev.parenCloseFor-1]
		if beforeParen.kind == jsTokIdent && (beforeParen.openCondKeyword()) {
			return "", false
		}
	}

	if !jsTokenCanEndOperand(prev) || !jsTokenCanStartOperand(next) {
		return "", false
	}

	// Skip when either neighbouring token is a string or template literal, or ends a string concatenation.
	if prev.kind == jsTokString || prev.kind == jsTokTemplate || next.kind == jsTokString || next.kind == jsTokTemplate {
		return "", false
	}
	if tok.text == "+" && idx >= 3 && tokens[idx-2].kind == jsTokPunct && tokens[idx-2].text == "+" &&
		(tokens[idx-3].kind == jsTokString || tokens[idx-3].kind == jsTokTemplate) {
		return "", false
	}

	switch tok.text {
	case "+":
		return "-", true
	case "-":
		return "+", true
	case "*":
		return "/", true
	case "/":
		return "*", true
	}
	return "", false
}

func (t jsToken) openCondKeyword() bool {
	switch t.text {
	case "if", "while", "for", "with", "switch", "catch":
		return true
	}
	return false
}

func jsIsBooleanLiteralValue(tokens []jsToken, idx int) bool {
	// Not a member access `obj.true` or `obj?.true`.
	if jsIsMemberName(tokens, idx) {
		return false
	}
	// Not an object property key `{ true: 1 }` or method `{ true() {} }`.
	if idx+1 < len(tokens) && tokens[idx+1].kind == jsTokPunct && (tokens[idx+1].text == ":" || tokens[idx+1].text == "(") {
		if jsIsPropertyKeyPosition(tokens, idx) {
			return false
		}
	}
	return true
}

func jsIsNumericLiteralValue(tokens []jsToken, idx int) bool {
	if idx+1 < len(tokens) && tokens[idx+1].kind == jsTokPunct && tokens[idx+1].text == ":" {
		if jsIsPropertyKeyPosition(tokens, idx) {
			return false
		}
	}
	return true
}

func jsIsPropertyKeyPosition(tokens []jsToken, idx int) bool {
	if idx == 0 {
		return false
	}
	prev := tokens[idx-1]
	if prev.kind == jsTokPunct {
		if prev.text == "{" && !prev.braceIsBlock {
			return true
		}
		if prev.text == "," {
			// Walk back to see if enclosed in an object literal `{ ... }` rather than `? a : b` inside args.
			parenDepth := 0
			braceDepth := 0
			bracketDepth := 0
			for k := idx - 1; k >= 0; k-- {
				tk := tokens[k]
				if tk.kind == jsTokPunct {
					switch tk.text {
					case ")":
						parenDepth++
					case "(":
						if parenDepth > 0 {
							parenDepth--
						} else {
							return false
						}
					case "]":
						bracketDepth++
					case "[":
						if bracketDepth > 0 {
							bracketDepth--
						} else {
							return false
						}
					case "}":
						braceDepth++
					case "{":
						if braceDepth > 0 {
							braceDepth--
						} else {
							return !tk.braceIsBlock
						}
					}
				}
			}
		}
	}
	return false
}

func jsNextIntLiteral(raw string) (string, bool) {
	if raw == "" {
		return "", false
	}
	// Reject floats, exponents, BigInt (`1n`), or any trailing identifier suffix.
	if strings.ContainsAny(raw, ".eEnN") {
		return "", false
	}
	clean := strings.ReplaceAll(raw, "_", "")
	if clean == "" {
		return "", false
	}

	base := 10
	digits := clean
	if len(clean) >= 2 && clean[0] == '0' {
		switch clean[1] {
		case 'x', 'X':
			base = 16
			digits = clean[2:]
		case 'o', 'O':
			base = 8
			digits = clean[2:]
		case 'b', 'B':
			base = 2
			digits = clean[2:]
		default:
			// Legacy octal or leading-zero decimal such as `07` or `08`: skip.
			return "", false
		}
	}
	if digits == "" {
		return "", false
	}
	v, err := strconv.ParseInt(digits, base, 64)
	if err != nil {
		return "", false
	}
	const maxInt64 = 1<<63 - 1
	if v == maxInt64 {
		return "", false
	}
	return strconv.FormatInt(v+1, 10), true
}

func jsCallStmtEnd(tokens []jsToken, start int) (int, bool) {
	n := len(tokens)
	tok := tokens[start]
	if tok.inType {
		return 0, false
	}
	// Must start a line and follow `;`, `{` or `}`.
	if start == 0 || !tok.newlineBefore {
		return 0, false
	}
	prev := tokens[start-1]
	if prev.kind != jsTokPunct || (prev.text != ";" && prev.text != "{" && prev.text != "}") {
		return 0, false
	}
	if prev.text == "}" && !prev.braceIsBlock {
		return 0, false
	}
	if jsInClassOrObjectBody(tokens, start) {
		return 0, false
	}
	// Callee must be `name(.name)*`, skipping `super`, `import`, `await`, `return`, `throw`, `new`, `yield`.
	if tok.kind != jsTokIdent || jsForbiddenCallHead(tok.text) {
		return 0, false
	}
	i := start + 1
	for i+1 < n && tokens[i].kind == jsTokPunct && tokens[i].text == "." && tokens[i+1].kind == jsTokIdent {
		i += 2
	}
	if i >= n || tokens[i].kind != jsTokPunct || tokens[i].text != "(" {
		return 0, false
	}
	afterCall := jsSkipBalanced(tokens, i, "(", ")")
	if afterCall < i+2 || afterCall >= n {
		return 0, false
	}
	semi := tokens[afterCall]
	if semi.kind != jsTokPunct || semi.text != ";" {
		return 0, false
	}
	// Must end with `;` on the same line, with nothing after it on that line except comments.
	if semi.endLine != tok.line {
		return 0, false
	}
	if afterCall+1 < n && tokens[afterCall+1].line == semi.endLine {
		return 0, false
	}
	return afterCall, true
}

func jsForbiddenCallHead(s string) bool {
	switch s {
	case "super", "import", "await", "return", "throw", "new", "yield",
		"if", "while", "for", "switch", "catch", "with", "function", "class",
		"delete", "typeof", "void":
		return true
	}
	return false
}

func jsInClassOrObjectBody(tokens []jsToken, idx int) bool {
	braceDepth := 0
	for k := idx - 1; k >= 0; k-- {
		tk := tokens[k]
		if tk.kind == jsTokPunct {
			if tk.text == "}" {
				braceDepth++
			} else if tk.text == "{" {
				if braceDepth > 0 {
					braceDepth--
					continue
				}
				return !tk.braceIsBlock
			}
		}
	}
	return false
}

func jsIsHexDigit(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

func jsIsIdentPart(r rune) bool {
	if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '$' {
		return true
	}
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.In(r, unicode.Mn, unicode.Mc, unicode.Pc) || r == '\u200c' || r == '\u200d'
}

func jsIsSpaceOrLineTerm(r rune) bool {
	switch r {
	case ' ', '\t', '\v', '\f', '\n', '\r', '\u2028', '\u2029', '\ufeff':
		return true
	}
	return unicode.IsSpace(r)
}

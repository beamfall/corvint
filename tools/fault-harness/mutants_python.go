// SPDX-License-Identifier: Apache-2.0
package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type pythonTokenKind int

const (
	pythonTokNewline pythonTokenKind = iota
	pythonTokName
	pythonTokInt
	pythonTokFloat
	pythonTokString
	pythonTokOp
	pythonTokComment
	pythonTokOther
)

type pythonToken struct {
	kind   pythonTokenKind
	text   string
	offset int
	line   int
	end    int
}

// pythonSites lists operator mutation sites in one Python source file on lines
// in changed and within the requested operator families (FIH-V1-003).
func pythonSites(name string, src []byte, changed lineSet, families []string) ([]fault, error) {
	rawTokens, err := pythonLex(src)
	if err != nil {
		return nil, err
	}
	var famSet [5]bool
	const (
		famRel = iota
		famArith
		famBool
		famConst
		famStmt
	)
	for _, f := range families {
		switch f {
		case "relational-swap":
			famSet[famRel] = true
		case "arithmetic-swap":
			famSet[famArith] = true
		case "boolean-negation":
			famSet[famBool] = true
		case "constant-replacement":
			famSet[famConst] = true
		case "statement-removal":
			famSet[famStmt] = true
		}
	}

	// Build logical tokens (comments stripped; newlines inside brackets stripped).
	var toks []pythonToken
	depth := 0
	for _, t := range rawTokens {
		if t.kind == pythonTokComment {
			continue
		}
		if t.kind == pythonTokOp {
			switch t.text {
			case "(", "[", "{":
				depth++
			case ")", "]", "}":
				if depth > 0 {
					depth--
				}
			}
		}
		if t.kind == pythonTokNewline && depth > 0 {
			continue
		}
		toks = append(toks, t)
	}

	var sites []fault
	add := func(line, offset int, before, after, family string) {
		if !changed[line] || before == "" || before == after {
			return
		}
		if offset < 0 || offset+len(before) > len(src) || string(src[offset:offset+len(before)]) != before {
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

	noArith := pythonMarkNoArithTokens(toks)
	pythonCollectTokenSites(src, toks, noArith, famSet, add)
	if famSet[famStmt] {
		pythonCollectStatementRemovalSites(src, rawTokens, toks, add)
	}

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

// pythonMarkNoArithTokens marks token indices in toks where arithmetic-swap
// sites must not be emitted: decorator lines, def parameter lists, lambda
// parameter lists, and `->` return annotations.
func pythonMarkNoArithTokens(toks []pythonToken) []bool {
	noArith := make([]bool, len(toks))

	// Decorator lines: logical lines whose first token is `@`.
	lineStart := true
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		if t.kind == pythonTokNewline {
			lineStart = true
			continue
		}
		if lineStart && t.kind == pythonTokOp && t.text == "@" {
			for j := i; j < len(toks) && toks[j].kind != pythonTokNewline; j++ {
				noArith[j] = true
				i = j
			}
		}
		lineStart = false
	}

	// def parameter lists, `->` return annotations, and lambda parameter lists.
	for i := 0; i < len(toks); i++ {
		if toks[i].kind != pythonTokName || toks[i].text != "def" {
			continue
		}
		j := i + 1
		if j >= len(toks) || toks[j].kind != pythonTokName {
			continue
		}
		j++
		// Optional PEP 695 generic type parameters `[...]`.
		if j < len(toks) && toks[j].kind == pythonTokOp && toks[j].text == "[" {
			end := pythonMatchingClose(toks, j, "[", "]")
			if end < 0 {
				continue
			}
			j = end + 1
		}
		if j >= len(toks) || toks[j].kind != pythonTokOp || toks[j].text != "(" {
			continue
		}
		closeParen := pythonMatchingClose(toks, j, "(", ")")
		if closeParen < 0 {
			for k := i; k < len(toks) && toks[k].kind != pythonTokNewline; k++ {
				noArith[k] = true
			}
			continue
		}
		if !pythonBracketsBalanced(toks[j+1 : closeParen]) {
			for k := i; k <= closeParen; k++ {
				noArith[k] = true
			}
			continue
		}
		endNoArith := closeParen
		// Optional `->` return annotation up to the suite `:` at depth 0.
		if closeParen+1 < len(toks) && toks[closeParen+1].kind == pythonTokOp && toks[closeParen+1].text == "->" {
			d := 0
			for k := closeParen + 1; k < len(toks); k++ {
				if toks[k].kind == pythonTokNewline && d == 0 {
					endNoArith = k - 1
					break
				}
				if toks[k].kind == pythonTokOp {
					switch toks[k].text {
					case "(", "[", "{":
						d++
					case ")", "]", "}":
						if d > 0 {
							d--
						}
					case ":":
						if d == 0 {
							endNoArith = k
						}
					}
					if toks[k].text == ":" && d == 0 {
						break
					}
				}
				endNoArith = k
			}
		}
		for k := i; k <= endNoArith; k++ {
			noArith[k] = true
		}
	}

	// lambda parameter lists: from `lambda` up to the matching `:` at depth 0.
	for i := 0; i < len(toks); i++ {
		if toks[i].kind != pythonTokName || toks[i].text != "lambda" {
			continue
		}
		d := 0
		for k := i; k < len(toks); k++ {
			if toks[k].kind == pythonTokNewline && d == 0 {
				break
			}
			noArith[k] = true
			if toks[k].kind == pythonTokOp {
				switch toks[k].text {
				case "(", "[", "{":
					d++
				case ")", "]", "}":
					if d > 0 {
						d--
					}
				case ":":
					if d == 0 {
						k = len(toks)
					}
				}
			}
		}
	}

	return noArith
}

func pythonMatchingClose(toks []pythonToken, openIdx int, openText, closeText string) int {
	depth := 0
	for k := openIdx; k < len(toks); k++ {
		if toks[k].kind != pythonTokOp {
			continue
		}
		if toks[k].text == openText {
			depth++
		} else if toks[k].text == closeText {
			depth--
			if depth == 0 {
				return k
			}
		}
	}
	return -1
}

// pythonIsHardKeyword reports Python hard keywords that cannot act as ordinary
// expression variable names. Soft keywords (`match`, `case`, `type`) and `print`
// are allowed as ordinary names; literal keywords `True`, `False`, `None` are
// excluded here and handled explicitly as operand boundaries.
func pythonIsHardKeyword(s string) bool {
	switch s {
	case "False", "None", "True",
		"and", "as", "assert", "async", "await",
		"break", "class", "continue", "def", "del",
		"elif", "else", "except", "finally", "for",
		"from", "global", "if", "import", "in",
		"is", "lambda", "nonlocal", "not", "or",
		"pass", "raise", "return", "try", "while",
		"with", "yield":
		return true
	}
	return false
}

func pythonEndsOperand(t pythonToken) bool {
	switch t.kind {
	case pythonTokInt, pythonTokFloat, pythonTokString:
		return true
	case pythonTokName:
		if t.text == "True" || t.text == "False" || t.text == "None" {
			return true
		}
		return !pythonIsHardKeyword(t.text)
	case pythonTokOp:
		return t.text == ")" || t.text == "]" || t.text == "}" || t.text == "..."
	}
	return false
}

// pythonStartsOperandForPlusMinus reports whether t can begin the right-hand
// operand of binary `+` or `-` (where unary `+`, `-`, `~` are allowed).
func pythonStartsOperandForPlusMinus(t pythonToken) bool {
	switch t.kind {
	case pythonTokInt, pythonTokFloat, pythonTokString:
		return true
	case pythonTokName:
		if t.text == "True" || t.text == "False" || t.text == "None" || t.text == "not" || t.text == "await" || t.text == "lambda" {
			return true
		}
		return !pythonIsHardKeyword(t.text)
	case pythonTokOp:
		switch t.text {
		case "(", "[", "{", "+", "-", "~", "...":
			return true
		}
	}
	return false
}

// pythonStartsOperandForMulDiv reports whether t can begin the right-hand
// operand of binary `*` or `/`. We exclude `not` and `lambda` (lower precedence)
// and `*`/`/` directly after `(` or `,`.
func pythonStartsOperandForMulDiv(t pythonToken) bool {
	switch t.kind {
	case pythonTokInt, pythonTokFloat, pythonTokString:
		return true
	case pythonTokName:
		if t.text == "True" || t.text == "False" || t.text == "None" || t.text == "await" {
			return true
		}
		return !pythonIsHardKeyword(t.text)
	case pythonTokOp:
		switch t.text {
		case "(", "[", "{", "+", "-", "~", "...":
			return true
		}
	}
	return false
}

func pythonParseInt64(raw string) (int64, bool) {
	clean := strings.ReplaceAll(raw, "_", "")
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
		}
	}
	if digits == "" {
		return 0, false
	}
	v, err := strconv.ParseInt(digits, base, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func pythonCollectTokenSites(src []byte, toks []pythonToken, noArith []bool, famSet [5]bool, add func(line, offset int, before, after, family string)) {
	const (
		famRel = iota
		famArith
		famBool
		famConst
	)
	for i, t := range toks {
		switch t.kind {
		case pythonTokOp:
			if famSet[famRel] {
				if after, ok := pythonRelationalSwap(t.text); ok {
					// Require operand boundaries so stray or print >>-like constructs are safe.
					if i > 0 && i+1 < len(toks) && pythonEndsOperand(toks[i-1]) && pythonStartsOperandForPlusMinus(toks[i+1]) {
						add(t.line, t.offset, t.text, after, "relational-swap")
					}
				}
			}
			if famSet[famArith] && !noArith[i] {
				if after, ok := pythonArithmeticSwap(t.text); ok {
					if i > 0 && i+1 < len(toks) {
						prev, next := toks[i-1], toks[i+1]
						if prev.kind != pythonTokString && next.kind != pythonTokString {
							if pythonIsBinaryArith(t.text, prev, next) {
								add(t.line, t.offset, t.text, after, "arithmetic-swap")
							}
						}
					}
				}
			}

		case pythonTokName:
			if famSet[famBool] {
				switch t.text {
				case "and":
					if i > 0 && i+1 < len(toks) && pythonEndsOperand(toks[i-1]) && pythonStartsOperandForPlusMinus(toks[i+1]) {
						add(t.line, t.offset, "and", "or", "boolean-negation")
					}
				case "or":
					if i > 0 && i+1 < len(toks) && pythonEndsOperand(toks[i-1]) && pythonStartsOperandForPlusMinus(toks[i+1]) {
						add(t.line, t.offset, "or", "and", "boolean-negation")
					}
				case "not":
					isIsNot := i > 0 && toks[i-1].kind == pythonTokName && toks[i-1].text == "is"
					isNotIn := i+1 < len(toks) && toks[i+1].kind == pythonTokName && toks[i+1].text == "in"
					if !isIsNot && !isNotIn && i+1 < len(toks) && pythonStartsOperandForPlusMinus(toks[i+1]) {
						if before, ok := pythonNotPrefixBefore(src, t); ok {
							add(t.line, t.offset, before, "", "boolean-negation")
						}
					}
				}
			}
			if famSet[famConst] {
				if t.text == "True" {
					add(t.line, t.offset, "True", "False", "constant-replacement")
				} else if t.text == "False" {
					add(t.line, t.offset, "False", "True", "constant-replacement")
				}
			}

		case pythonTokInt:
			if famSet[famConst] {
				if i > 0 && toks[i-1].kind == pythonTokOp && toks[i-1].text == "." {
					break
				}
				if v, ok := pythonParseInt64(t.text); ok {
					var nextVal string
					if v == 1<<63-1 {
						nextVal = "9223372036854775808"
					} else {
						nextVal = strconv.FormatInt(v+1, 10)
					}
					add(t.line, t.offset, t.text, nextVal, "constant-replacement")
				}
			}
		}
	}
}

func pythonRelationalSwap(op string) (string, bool) {
	switch op {
	case "<":
		return ">=", true
	case ">=":
		return "<", true
	case ">":
		return "<=", true
	case "<=":
		return ">", true
	case "==":
		return "!=", true
	case "!=":
		return "==", true
	}
	return "", false
}

func pythonArithmeticSwap(op string) (string, bool) {
	switch op {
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

func pythonIsBinaryArith(op string, prev, next pythonToken) bool {
	if prev.kind == pythonTokOp && (prev.text == "(" || prev.text == ",") {
		return false
	}
	if !pythonEndsOperand(prev) {
		return false
	}
	if op == "+" || op == "-" {
		return pythonStartsOperandForPlusMinus(next)
	}
	return pythonStartsOperandForMulDiv(next)
}

// pythonNotPrefixBefore returns `not` plus any horizontal spaces following it
// on the same physical line (e.g. `"not "`). If `not` is followed by a tab or
// newline/continuation rather than spaces, we skip to avoid ambiguous slicing;
// if followed immediately by `(` with no space (e.g. `not(x)`), Before is `"not"`.
func pythonNotPrefixBefore(src []byte, notTok pythonToken) (string, bool) {
	p := notTok.end
	for p < len(src) && src[p] == ' ' {
		p++
	}
	if p > notTok.end {
		if p < len(src) && src[p] == '\t' {
			// Consume mixed spaces/tabs too so no leading tab remains if unusual spacing is used.
			for p < len(src) && (src[p] == ' ' || src[p] == '\t') {
				p++
			}
		}
		return string(src[notTok.offset:p]), true
	}
	if p < len(src) && src[p] == '\t' {
		for p < len(src) && (src[p] == ' ' || src[p] == '\t') {
			p++
		}
		return string(src[notTok.offset:p]), true
	}
	if p < len(src) && (src[p] == '(' || src[p] == '[' || src[p] == '{' || src[p] == '~' || src[p] == '+' || src[p] == '-') {
		return string(src[notTok.offset:notTok.end]), true
	}
	return "", false
}

func pythonCollectStatementRemovalSites(src []byte, rawTokens, toks []pythonToken, add func(line, offset int, before, after, family string)) {
	// Identify physical lines that contain `;` outside strings/comments or start/end inside brackets.
	semiOnLine := map[int]bool{}
	for _, t := range rawTokens {
		if t.kind == pythonTokOp && t.text == ";" {
			semiOnLine[t.line] = true
		}
	}

	// Track bracket depth across logical tokens; logical lines exist in toks as segments
	// separated by pythonTokNewline (which are only emitted at bracket depth 0).
	start := 0
	for start < len(toks) {
		if toks[start].kind == pythonTokNewline {
			start++
			continue
		}
		end := start
		for end < len(toks) && toks[end].kind != pythonTokNewline {
			end++
		}
		stmt := toks[start:end]
		start = end + 1

		if len(stmt) == 0 {
			continue
		}
		first := stmt[0]
		last := stmt[len(stmt)-1]
		// Must sit on one physical line, have no `;` on that physical line, and have no
		// backslash line continuation (checked by verifying no newline bytes inside src[first.offset:last.end]).
		if first.line != last.line || semiOnLine[first.line] {
			continue
		}
		if pythonBytesContainNewline(src[first.offset:last.end]) {
			continue
		}
		// Ensure first token really is the first token after horizontal indentation on its physical line.
		if !pythonIsFirstAfterIndent(src, first.offset) {
			continue
		}
		if !pythonIsStandaloneCallChain(stmt) {
			continue
		}
		before := string(src[first.offset:last.end])
		add(first.line, first.offset, before, "pass", "statement-removal")
	}
}

func pythonBytesContainNewline(b []byte) bool {
	for _, c := range b {
		if c == '\n' || c == '\r' {
			return true
		}
	}
	return false
}

func pythonIsFirstAfterIndent(src []byte, offset int) bool {
	i := offset
	for i > 0 && src[i-1] != '\n' && src[i-1] != '\r' {
		c := src[i-1]
		if c != ' ' && c != '\t' {
			return false
		}
		i--
	}
	return true
}

// pythonIsStandaloneCallChain reports whether stmt is a single call expression
// `name(.name)*(...)` possibly chained with `.name` and `(...)`, ending in a call `(...)`.
// Keywords such as `return`, `yield`, `await`, `raise`, `assert`, `del`, `if`, `while`
// are rejected because stmt[0] cannot be a hard keyword.
func pythonIsStandaloneCallChain(stmt []pythonToken) bool {
	if len(stmt) < 3 {
		return false
	}
	if stmt[0].kind != pythonTokName || pythonIsHardKeyword(stmt[0].text) {
		return false
	}
	i := 1
	for i < len(stmt) && stmt[i].kind == pythonTokOp && stmt[i].text == "." {
		if i+1 >= len(stmt) || stmt[i+1].kind != pythonTokName {
			return false
		}
		// Attribute names after `.` can be non-keywords (and in Python grammar only identifiers, not keywords).
		if pythonIsHardKeyword(stmt[i+1].text) {
			return false
		}
		i += 2
	}
	if i >= len(stmt) || stmt[i].kind != pythonTokOp || stmt[i].text != "(" {
		return false
	}
	sawCall := false
	for i < len(stmt) {
		if stmt[i].kind == pythonTokOp && stmt[i].text == "(" {
			closeIdx := pythonMatchingClose(stmt, i, "(", ")")
			if closeIdx < 0 || !pythonBracketsBalanced(stmt[i+1:closeIdx]) {
				return false
			}
			sawCall = true
			i = closeIdx + 1
			continue
		}
		if stmt[i].kind == pythonTokOp && stmt[i].text == "." {
			if i+1 >= len(stmt) || stmt[i+1].kind != pythonTokName || pythonIsHardKeyword(stmt[i+1].text) {
				return false
			}
			sawCall = false // trailing attribute access without final call is not a call expression
			i += 2
			continue
		}
		return false
	}
	return sawCall
}

func pythonBracketsBalanced(toks []pythonToken) bool {
	var stack []string
	for _, t := range toks {
		if t.kind != pythonTokOp {
			continue
		}
		switch t.text {
		case "(":
			stack = append(stack, ")")
		case "[":
			stack = append(stack, "]")
		case "{":
			stack = append(stack, "}")
		case ")", "]", "}":
			if len(stack) == 0 || stack[len(stack)-1] != t.text {
				return false
			}
			stack = stack[:len(stack)-1]
		}
	}
	return len(stack) == 0
}

func pythonLex(src []byte) ([]pythonToken, error) {
	var l pythonLexer
	l.src = src
	l.line = 1
	return l.lexAll()
}

type pythonLexer struct {
	src    []byte
	pos    int
	line   int
	tokens []pythonToken
}

func (l *pythonLexer) emit(kind pythonTokenKind, start, line, end int) {
	l.tokens = append(l.tokens, pythonToken{
		kind:   kind,
		text:   string(l.src[start:end]),
		offset: start,
		line:   line,
		end:    end,
	})
}

func (l *pythonLexer) lexAll() ([]pythonToken, error) {
	for l.pos < len(l.src) {
		if err := l.step(); err != nil {
			return nil, err
		}
	}
	return l.tokens, nil
}

func (l *pythonLexer) step() error {
	b := l.src[l.pos]
	switch b {
	case ' ', '\t', '\f', '\v':
		l.pos++
		return nil
	case '\r':
		start := l.pos
		line := l.line
		l.pos++
		if l.pos < len(l.src) && l.src[l.pos] == '\n' {
			l.pos++
		}
		l.line++
		l.emit(pythonTokNewline, start, line, l.pos)
		return nil
	case '\n':
		start := l.pos
		line := l.line
		l.pos++
		l.line++
		l.emit(pythonTokNewline, start, line, l.pos)
		return nil
	case '#':
		start := l.pos
		line := l.line
		for l.pos < len(l.src) && l.src[l.pos] != '\n' && l.src[l.pos] != '\r' {
			l.pos++
		}
		l.emit(pythonTokComment, start, line, l.pos)
		return nil
	case '\\':
		return l.lexBackslash()
	case '\'', '"':
		return l.lexString(l.pos, l.line, false, false)
	}
	if b >= '0' && b <= '9' {
		l.lexNumber()
		return nil
	}
	if b == '.' && l.pos+1 < len(l.src) && l.src[l.pos+1] >= '0' && l.src[l.pos+1] <= '9' {
		l.lexNumber()
		return nil
	}
	if pythonIsIdentStartASCII(b) {
		return l.lexIdentOrPrefixedString()
	}
	if b >= utf8.RuneSelf {
		r, w := utf8.DecodeRune(l.src[l.pos:])
		if r != utf8.RuneError && pythonIsIdentStartRune(r) {
			l.lexIdentFrom(l.pos, l.line, l.pos+w)
			return nil
		}
		start := l.pos
		line := l.line
		l.pos += w
		l.emit(pythonTokOther, start, line, l.pos)
		return nil
	}
	l.lexOperator()
	return nil
}

func pythonIsIdentStartASCII(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_'
}

func pythonIsIdentContASCII(b byte) bool {
	return pythonIsIdentStartASCII(b) || (b >= '0' && b <= '9')
}

func pythonIsIdentStartRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r)
}

func pythonIsIdentContRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Mc, r) || unicode.Is(unicode.Pc, r)
}

func (l *pythonLexer) lexBackslash() error {
	start := l.pos
	line := l.line
	l.pos++
	if l.pos < len(l.src) && l.src[l.pos] == '\r' {
		l.pos++
		if l.pos < len(l.src) && l.src[l.pos] == '\n' {
			l.pos++
		}
		l.line++
		return nil
	}
	if l.pos < len(l.src) && l.src[l.pos] == '\n' {
		l.pos++
		l.line++
		return nil
	}
	// Allow trailing horizontal whitespace before newline only as unknown other token;
	// Python rejects characters after line-joining backslash.
	l.emit(pythonTokOther, start, line, l.pos)
	return nil
}

func (l *pythonLexer) lexIdentOrPrefixedString() error {
	start := l.pos
	line := l.line
	for l.pos < len(l.src) {
		b := l.src[l.pos]
		if pythonIsIdentContASCII(b) {
			l.pos++
			continue
		}
		if b >= utf8.RuneSelf {
			r, w := utf8.DecodeRune(l.src[l.pos:])
			if r != utf8.RuneError && pythonIsIdentContRune(r) {
				l.pos += w
				continue
			}
		}
		break
	}
	if l.pos < len(l.src) && (l.src[l.pos] == '\'' || l.src[l.pos] == '"') {
		if isRaw, isFormatted, ok := pythonParseStringPrefix(l.src[start:l.pos]); ok {
			return l.lexString(start, line, isRaw, isFormatted)
		}
	}
	l.emit(pythonTokName, start, line, l.pos)
	return nil
}

func (l *pythonLexer) lexIdentFrom(start, line, next int) {
	l.pos = next
	for l.pos < len(l.src) {
		b := l.src[l.pos]
		if pythonIsIdentContASCII(b) {
			l.pos++
			continue
		}
		if b >= utf8.RuneSelf {
			r, w := utf8.DecodeRune(l.src[l.pos:])
			if r != utf8.RuneError && pythonIsIdentContRune(r) {
				l.pos += w
				continue
			}
		}
		break
	}
	l.emit(pythonTokName, start, line, l.pos)
}

// pythonParseStringPrefix recognizes every combination of r, b, u, f and t
// prefixes in any case (up to 3 letters with no duplicate letter, e.g. rf, br, rt).
func pythonParseStringPrefix(prefix []byte) (isRaw, isFormatted, ok bool) {
	if len(prefix) == 0 || len(prefix) > 3 {
		return false, false, false
	}
	var seen [26]bool
	for _, c := range prefix {
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		switch c {
		case 'r':
			isRaw = true
		case 'f', 't':
			isFormatted = true
		case 'b', 'u':
		default:
			return false, false, false
		}
		idx := c - 'a'
		if seen[idx] {
			return false, false, false
		}
		seen[idx] = true
	}
	return isRaw, isFormatted, true
}

var pythonThreeCharOps = []string{"...", "**=", "//=", "<<=", ">>="}

var pythonTwoCharOps = []string{
	"**", "//", "<<", ">>", "<=", ">=", "==", "!=", ":=", "->",
	"+=", "-=", "*=", "/=", "%=", "@=", "&=", "|=", "^=",
}

func (l *pythonLexer) lexOperator() {
	start := l.pos
	line := l.line
	rem := string(l.src[l.pos:])
	for _, op := range pythonThreeCharOps {
		if len(rem) >= 3 && rem[:3] == op {
			l.pos += 3
			l.emit(pythonTokOp, start, line, l.pos)
			return
		}
	}
	for _, op := range pythonTwoCharOps {
		if len(rem) >= 2 && rem[:2] == op {
			l.pos += 2
			l.emit(pythonTokOp, start, line, l.pos)
			return
		}
	}
	b := l.src[l.pos]
	l.pos++
	switch b {
	case '+', '-', '*', '/', '%', '@', '&', '|', '^', '~', '<', '>', '=',
		'(', ')', '[', ']', '{', '}', ',', ':', '.', ';':
		l.emit(pythonTokOp, start, line, l.pos)
	default:
		l.emit(pythonTokOther, start, line, l.pos)
	}
}

func (l *pythonLexer) lexNumber() {
	start := l.pos
	line := l.line
	kind := pythonTokInt

	if l.src[l.pos] == '.' {
		kind = pythonTokFloat
		l.pos++
		l.consumeDigits(10)
		l.consumeExponent(&kind)
		l.consumeNumberSuffix(&kind)
		l.emit(kind, start, line, l.pos)
		return
	}

	if l.src[l.pos] == '0' && l.pos+1 < len(l.src) {
		switch l.src[l.pos+1] {
		case 'x', 'X':
			l.pos += 2
			if !l.consumeDigits(16) {
				kind = pythonTokOther
			}
			l.consumeNumberSuffix(&kind)
			l.emit(kind, start, line, l.pos)
			return
		case 'o', 'O':
			l.pos += 2
			if !l.consumeDigits(8) {
				kind = pythonTokOther
			}
			l.consumeNumberSuffix(&kind)
			l.emit(kind, start, line, l.pos)
			return
		case 'b', 'B':
			l.pos += 2
			if !l.consumeDigits(2) {
				kind = pythonTokOther
			}
			l.consumeNumberSuffix(&kind)
			l.emit(kind, start, line, l.pos)
			return
		}
	}

	if !l.consumeDigits(10) {
		kind = pythonTokOther
	}
	if l.pos < len(l.src) && l.src[l.pos] == '.' {
		kind = pythonTokFloat
		l.pos++
		if l.pos < len(l.src) && (l.src[l.pos] >= '0' && l.src[l.pos] <= '9') {
			if !l.consumeDigits(10) {
				kind = pythonTokOther
			}
		} else if l.pos < len(l.src) && l.src[l.pos] == '_' {
			kind = pythonTokOther
		}
	}
	l.consumeExponent(&kind)
	if kind == pythonTokInt {
		for i := start + 1; i < l.pos; i++ {
			if l.src[start] == '0' && l.src[i] >= '1' && l.src[i] <= '9' {
				// Leading-zero non-zero decimal such as 0123 is invalid in Python 3.
				kind = pythonTokOther
				break
			}
		}
	}
	l.consumeNumberSuffix(&kind)
	l.emit(kind, start, line, l.pos)
}

func (l *pythonLexer) consumeDigits(base int) bool {
	valid := true
	sawDigit := false
	prevUnderscore := false
	for l.pos < len(l.src) {
		b := l.src[l.pos]
		if b == '_' {
			if prevUnderscore {
				valid = false
			}
			prevUnderscore = true
			l.pos++
			continue
		}
		if !pythonIsDigitInBase(b, base) {
			break
		}
		sawDigit = true
		prevUnderscore = false
		l.pos++
	}
	if !sawDigit || prevUnderscore {
		valid = false
	}
	return valid
}

func pythonIsDigitInBase(b byte, base int) bool {
	switch base {
	case 2:
		return b == '0' || b == '1'
	case 8:
		return b >= '0' && b <= '7'
	case 10:
		return b >= '0' && b <= '9'
	case 16:
		return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
	}
	return false
}

func (l *pythonLexer) consumeExponent(kind *pythonTokenKind) {
	if l.pos >= len(l.src) || (l.src[l.pos] != 'e' && l.src[l.pos] != 'E') {
		return
	}
	if *kind == pythonTokInt {
		*kind = pythonTokFloat
	}
	l.pos++
	if l.pos < len(l.src) && (l.src[l.pos] == '+' || l.src[l.pos] == '-') {
		l.pos++
	}
	if !l.consumeDigits(10) {
		*kind = pythonTokOther
	}
}

func (l *pythonLexer) consumeNumberSuffix(kind *pythonTokenKind) {
	start := l.pos
	for l.pos < len(l.src) && pythonIsIdentContASCII(l.src[l.pos]) {
		l.pos++
	}
	if l.pos > start {
		suffix := l.src[start:l.pos]
		if len(suffix) == 1 && (suffix[0] == 'j' || suffix[0] == 'J') {
			if *kind != pythonTokOther {
				*kind = pythonTokFloat
			}
		} else {
			*kind = pythonTokOther
		}
	}
}

func (l *pythonLexer) lexString(start, line int, isRaw, isFormatted bool) error {
	if err := l.scanStringBody(isRaw, isFormatted, 0); err != nil {
		return err
	}
	l.emit(pythonTokString, start, line, l.pos)
	return nil
}

func (l *pythonLexer) scanStringBody(isRaw, isFormatted bool, depth int) error {
	if depth > 128 {
		return fmt.Errorf("python string nesting too deep at line %d", l.line)
	}
	quote := l.src[l.pos]
	triple := false
	if l.pos+2 < len(l.src) && l.src[l.pos+1] == quote && l.src[l.pos+2] == quote {
		triple = true
		l.pos += 3
	} else {
		l.pos++
	}
	for l.pos < len(l.src) {
		b := l.src[l.pos]
		if b == quote {
			if triple {
				if l.pos+2 < len(l.src) && l.src[l.pos+1] == quote && l.src[l.pos+2] == quote {
					l.pos += 3
					return nil
				}
				l.pos++
				continue
			}
			l.pos++
			return nil
		}
		if b == '\\' {
			// Both normal and raw Python strings consume the byte after '\',
			// so \" and \' do not close the string and \\\n joins physical lines.
			l.pos++
			if l.pos >= len(l.src) {
				return fmt.Errorf("unterminated python string escape at line %d", l.line)
			}
			if l.src[l.pos] == '\r' {
				l.pos++
				if l.pos < len(l.src) && l.src[l.pos] == '\n' {
					l.pos++
				}
				l.line++
				continue
			}
			if l.src[l.pos] == '\n' {
				l.pos++
				l.line++
				continue
			}
			// In non-raw formatted strings, \N{name} uses braces that are part of
			// the character escape, not an interpolation field.
			if !isRaw && isFormatted && l.src[l.pos] == 'N' && l.pos+1 < len(l.src) && l.src[l.pos+1] == '{' {
				l.pos += 2
				closed := false
				for l.pos < len(l.src) {
					c := l.src[l.pos]
					if c == '\n' || c == '\r' {
						break
					}
					l.pos++
					if c == '}' {
						closed = true
						break
					}
				}
				if !closed {
					return fmt.Errorf("unterminated \\N escape in python f-string at line %d", l.line)
				}
				continue
			}
			l.pos++
			continue
		}
		if b == '\r' || b == '\n' {
			if !triple {
				return fmt.Errorf("unterminated single-line python string at line %d", l.line)
			}
			if b == '\r' {
				l.pos++
				if l.pos < len(l.src) && l.src[l.pos] == '\n' {
					l.pos++
				}
			} else {
				l.pos++
			}
			l.line++
			continue
		}
		if isFormatted && b == '{' {
			if l.pos+1 < len(l.src) && l.src[l.pos+1] == '{' {
				l.pos += 2
				continue
			}
			l.pos++
			if err := l.scanFStringField(isRaw, triple, quote, depth+1); err != nil {
				return err
			}
			continue
		}
		if isFormatted && b == '}' {
			if l.pos+1 < len(l.src) && l.src[l.pos+1] == '}' {
				l.pos += 2
				continue
			}
			return fmt.Errorf("unmatched '}' in python f-string at line %d", l.line)
		}
		l.pos++
	}
	return fmt.Errorf("unterminated python string at line %d", l.line)
}

func (l *pythonLexer) scanFStringField(outerRaw, outerTriple bool, outerQuote byte, depth int) error {
	if depth > 128 {
		return fmt.Errorf("python f-string nesting too deep at line %d", l.line)
	}
	var stack []byte
	for l.pos < len(l.src) {
		b := l.src[l.pos]
		if len(stack) == 0 {
			if b == '}' {
				l.pos++
				return nil
			}
			if b == ':' {
				l.pos++
				return l.scanFStringFormatSpec(outerRaw, outerTriple, outerQuote, depth+1)
			}
			if b == '!' && (l.pos+1 >= len(l.src) || l.src[l.pos+1] != '=') {
				l.pos++
				continue
			}
		}
		switch b {
		case '(', '[', '{':
			stack = append(stack, b)
			l.pos++
		case ')', ']', '}':
			if len(stack) == 0 {
				return fmt.Errorf("unmatched %q in python f-string expression at line %d", b, l.line)
			}
			top := stack[len(stack)-1]
			if (b == ')' && top != '(') || (b == ']' && top != '[') || (b == '}' && top != '{') {
				return fmt.Errorf("mismatched bracket %q in python f-string expression at line %d", b, l.line)
			}
			stack = stack[:len(stack)-1]
			l.pos++
		case '\'', '"':
			if err := l.scanStringBody(false, false, depth+1); err != nil {
				return err
			}
		case '#':
			// PEP 701 allows comments inside f-string expressions when followed by a newline.
			for l.pos < len(l.src) && l.src[l.pos] != '\n' && l.src[l.pos] != '\r' {
				l.pos++
			}
		case '\\':
			l.pos++
			if l.pos >= len(l.src) {
				return fmt.Errorf("unterminated backslash in python f-string at line %d", l.line)
			}
			if l.src[l.pos] == '\r' {
				l.pos++
				if l.pos < len(l.src) && l.src[l.pos] == '\n' {
					l.pos++
				}
				l.line++
				continue
			}
			if l.src[l.pos] == '\n' {
				l.pos++
				l.line++
				continue
			}
			l.pos++
		case '\r', '\n':
			if !outerTriple && len(stack) == 0 {
				return fmt.Errorf("newline in single-line python f-string field at line %d", l.line)
			}
			if b == '\r' {
				l.pos++
				if l.pos < len(l.src) && l.src[l.pos] == '\n' {
					l.pos++
				}
			} else {
				l.pos++
			}
			l.line++
		default:
			if !pythonIsIdentStartASCII(b) {
				r, w := utf8.DecodeRune(l.src[l.pos:])
				if r != utf8.RuneError && pythonIsIdentStartRune(r) {
					l.pos += w
					for l.pos < len(l.src) {
						nb := l.src[l.pos]
						if pythonIsIdentContASCII(nb) {
							l.pos++
							continue
						}
						if nb >= utf8.RuneSelf {
							nr, nw := utf8.DecodeRune(l.src[l.pos:])
							if nr != utf8.RuneError && pythonIsIdentContRune(nr) {
								l.pos += nw
								continue
							}
						}
						break
					}
					continue
				}
				l.pos++
				continue
			}
			start := l.pos
			for l.pos < len(l.src) {
				nb := l.src[l.pos]
				if pythonIsIdentContASCII(nb) {
					l.pos++
					continue
				}
				if nb >= utf8.RuneSelf {
					nr, nw := utf8.DecodeRune(l.src[l.pos:])
					if nr != utf8.RuneError && pythonIsIdentContRune(nr) {
						l.pos += nw
						continue
					}
				}
				break
			}
			if l.pos < len(l.src) && (l.src[l.pos] == '\'' || l.src[l.pos] == '"') {
				if raw, fmtStr, ok := pythonParseStringPrefix(l.src[start:l.pos]); ok {
					if err := l.scanStringBody(raw, fmtStr, depth+1); err != nil {
						return err
					}
				}
			}
			continue
		}
	}
	return fmt.Errorf("unterminated python f-string expression at line %d", l.line)
}

func (l *pythonLexer) scanFStringFormatSpec(outerRaw, outerTriple bool, outerQuote byte, depth int) error {
	if depth > 128 {
		return fmt.Errorf("python f-string format spec nesting too deep at line %d", l.line)
	}
	for l.pos < len(l.src) {
		b := l.src[l.pos]
		if b == '}' {
			l.pos++
			return nil
		}
		if b == outerQuote {
			if outerTriple {
				if l.pos+2 < len(l.src) && l.src[l.pos+1] == outerQuote && l.src[l.pos+2] == outerQuote {
					return fmt.Errorf("unclosed '{' before end of python f-string at line %d", l.line)
				}
			} else {
				return fmt.Errorf("unclosed '{' before end of python f-string at line %d", l.line)
			}
		}
		if b == '{' {
			l.pos++
			if err := l.scanFStringField(outerRaw, outerTriple, outerQuote, depth+1); err != nil {
				return err
			}
			continue
		}
		if b == '\\' {
			l.pos++
			if l.pos >= len(l.src) {
				return fmt.Errorf("unterminated escape in python f-string format spec at line %d", l.line)
			}
			if l.src[l.pos] == '\r' {
				l.pos++
				if l.pos < len(l.src) && l.src[l.pos] == '\n' {
					l.pos++
				}
				l.line++
				continue
			}
			if l.src[l.pos] == '\n' {
				l.pos++
				l.line++
				continue
			}
			if !outerRaw && l.src[l.pos] == 'N' && l.pos+1 < len(l.src) && l.src[l.pos+1] == '{' {
				l.pos += 2
				closed := false
				for l.pos < len(l.src) {
					c := l.src[l.pos]
					if c == '\n' || c == '\r' {
						break
					}
					l.pos++
					if c == '}' {
						closed = true
						break
					}
				}
				if !closed {
					return fmt.Errorf("unterminated \\N escape in python f-string format spec at line %d", l.line)
				}
				continue
			}
			l.pos++
			continue
		}
		if b == '\r' || b == '\n' {
			if !outerTriple {
				return fmt.Errorf("newline in single-line python f-string format spec at line %d", l.line)
			}
			if b == '\r' {
				l.pos++
				if l.pos < len(l.src) && l.src[l.pos] == '\n' {
					l.pos++
				}
			} else {
				l.pos++
			}
			l.line++
			continue
		}
		l.pos++
	}
	return fmt.Errorf("unterminated python f-string format spec at line %d", l.line)
}

// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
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

	toks, match, err := pythonLogicalTokens(rawTokens)
	if err != nil {
		return nil, err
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

	marks := pythonMarkTokens(src, toks, match)
	pythonCollectTokenSites(src, toks, marks, famSet, add)
	if famSet[famStmt] {
		pythonCollectStatementRemovalSites(src, toks, match, marks, add)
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

// pythonLogicalTokens drops comments and the newlines inside brackets. match
// holds, for each bracket, the index of its partner, and -1 for other tokens.
// Python rejects unbalanced brackets, so they refuse the file.
func pythonLogicalTokens(raw []pythonToken) (toks []pythonToken, match []int, err error) {
	var open []int
	for _, t := range raw {
		if t.kind == pythonTokComment || t.kind == pythonTokNewline && len(open) > 0 {
			continue
		}
		i := len(toks)
		toks = append(toks, t)
		match = append(match, -1)
		if t.kind != pythonTokOp {
			continue
		}
		switch t.text {
		case "(", "[", "{":
			open = append(open, i)
		case ")", "]", "}":
			if len(open) == 0 {
				return nil, nil, fmt.Errorf("unmatched %q in python source at line %d", t.text, t.line)
			}
			o := open[len(open)-1]
			if !strings.Contains("()[]{}", toks[o].text+t.text) {
				return nil, nil, fmt.Errorf("mismatched bracket %q in python source at line %d", t.text, t.line)
			}
			open = open[:len(open)-1]
			match[o], match[i] = i, o
		}
	}
	if len(open) > 0 {
		o := toks[open[len(open)-1]]
		return nil, nil, fmt.Errorf("unclosed %q in python source at line %d", o.text, o.line)
	}
	return toks, match, nil
}

func (t pythonToken) isOp(text string) bool   { return t.kind == pythonTokOp && t.text == text }
func (t pythonToken) isName(text string) bool { return t.kind == pythonTokName && t.text == text }

// pythonRanges is a set of token ranges. Adding one takes constant time, so
// nested ranges stay linear.
type pythonRanges []int

func (r pythonRanges) add(from, to int) {
	if from < to {
		r[from]++
		r[to]--
	}
}

func (r pythonRanges) flags() []bool {
	flags := make([]bool, len(r))
	n := 0
	for i, d := range r {
		n += d
		flags[i] = n > 0
	}
	return flags
}

type pythonMarks struct {
	// noSite marks tokens that get no site of any kind: a change there does not
	// compile (mapping pattern keys) or changes nothing a test could see.
	noSite []bool
	// noArith marks tokens where `+ - * /` may not be a binary operator.
	noArith []bool
}

type pythonMarker struct {
	src   []byte
	toks  []pythonToken
	match []int
	// lambdaColon holds, for each `lambda` token, the index of the `:` that ends
	// its parameters, and -1 for other tokens.
	lambdaColon     []int
	noSite, noArith pythonRanges
}

func pythonMarkTokens(src []byte, toks []pythonToken, match []int) pythonMarks {
	m := pythonMarker{
		src: src, toks: toks, match: match,
		lambdaColon: make([]int, len(toks)),
		noSite:      make(pythonRanges, len(toks)+1),
		noArith:     make(pythonRanges, len(toks)+1),
	}
	m.markLambdas()

	overload := false // a decorator of the coming definition is @overload
	skipColumn := -1  // lines indented deeper than this belong to a skipped suite
	for start := 0; start < len(toks); {
		if toks[start].kind == pythonTokNewline {
			start++
			continue
		}
		end := start
		for end < len(toks) && toks[end].kind != pythonTokNewline {
			end++
		}
		column := pythonColumn(src, toks[start].offset)
		if skipColumn >= 0 && column > skipColumn {
			m.noSite.add(start, end)
			start = end + 1
			continue
		}
		skipColumn = -1
		m.markLine(start, end)

		if toks[start].isOp("@") {
			m.noArith.add(start, end)
			overload = overload || pythonIsDottedName(toks[start+1:end], "overload")
		} else {
			skipFrom := -1
			if overload && m.defAt(start, end) >= 0 {
				skipFrom = start
			} else if body := pythonDeadBody(toks[start:end]); body > 0 {
				skipFrom = start + body
			}
			if skipFrom >= 0 {
				m.noSite.add(skipFrom, end)
				skipColumn = column
			}
			overload = false
		}
		start = end + 1
	}
	return pythonMarks{noSite: m.noSite.flags(), noArith: m.noArith.flags()}
}

// pythonColumn returns the indentation of the line that offset starts, with
// tabs filling to the next multiple of eight as Python counts them.
func pythonColumn(src []byte, offset int) int {
	from := offset
	for from > 0 && src[from-1] != '\n' && src[from-1] != '\r' {
		from--
	}
	column := 0
	for _, c := range src[from:offset] {
		switch c {
		case '\t':
			column = column/8*8 + 8
		case '\f':
			column = 0
		case ' ':
			column++
		}
	}
	return column
}

// pythonIsDottedName reports whether toks is exactly last or a.b.last.
func pythonIsDottedName(toks []pythonToken, last string) bool {
	if len(toks)%2 == 0 || !toks[len(toks)-1].isName(last) {
		return false
	}
	for i, t := range toks {
		if i%2 == 0 && t.kind != pythonTokName || i%2 == 1 && !t.isOp(".") {
			return false
		}
	}
	return true
}

// pythonDeadBody returns the index just after the `:` of a header whose suite
// never runs, such as `if TYPE_CHECKING:` or `while 0:`, or 0 for other lines.
func pythonDeadBody(line []pythonToken) int {
	isWhile := line[0].isName("while")
	if !isWhile && !line[0].isName("if") && !line[0].isName("elif") {
		return 0
	}
	colon := 1
	for colon < len(line) && !line[colon].isOp(":") {
		colon++
	}
	if colon == len(line) {
		return 0
	}
	cond := line[1:colon]
	if len(cond) == 1 && (cond[0].isName("False") || cond[0].isName("None") || cond[0].kind == pythonTokInt && cond[0].text == "0") {
		return colon + 1
	}
	if !isWhile && pythonIsDottedName(cond, "TYPE_CHECKING") {
		return colon + 1
	}
	return 0
}

// markLambdas marks lambda parameter lists and pairs each lambda with its `:`.
func (m *pythonMarker) markLambdas() {
	type pending struct{ at, depth int }
	var open []pending
	depth := 0
	drop := func(end, minDepth int) {
		for len(open) > 0 && open[len(open)-1].depth >= minDepth {
			m.noArith.add(open[len(open)-1].at, end)
			open = open[:len(open)-1]
		}
	}
	for i, t := range m.toks {
		m.lambdaColon[i] = -1
		switch {
		case t.kind == pythonTokNewline:
			drop(i, 0)
		case t.isName("lambda"):
			open = append(open, pending{i, depth})
		case t.isOp(":"):
			if n := len(open); n > 0 && open[n-1].depth == depth {
				m.lambdaColon[open[n-1].at] = i
				m.noArith.add(open[n-1].at, i+1)
				open = open[:n-1]
			}
		case m.match[i] > i:
			depth++
		case m.match[i] >= 0:
			drop(i, depth)
			depth--
		}
	}
	drop(len(m.toks), 0)
}

// next returns the index after i, jumping over a bracket pair and over the
// parameters of a lambda, whose commas and `=` belong to them.
func (m *pythonMarker) next(i int) int {
	if m.match[i] > i {
		return m.match[i] + 1
	}
	if m.lambdaColon[i] > i {
		return m.lambdaColon[i] + 1
	}
	return i + 1
}

// find returns the first index in [from, end) outside inner brackets and lambda
// parameters that holds one of ops, or end.
func (m *pythonMarker) find(from, end int, ops ...string) int {
	for i := from; i < end; i = m.next(i) {
		if m.toks[i].kind == pythonTokOp && slices.Contains(ops, m.toks[i].text) {
			return i
		}
	}
	return end
}

// markLine marks one logical line, toks[start:end].
func (m *pythonMarker) markLine(start, end int) {
	first := m.toks[start]
	if at := m.defAt(start, end); at >= 0 {
		m.markDef(at, end)
		return
	}
	switch {
	case first.isName("class"):
		if start+2 < end && m.toks[start+2].isOp("[") {
			m.noSite.add(start+2, m.match[start+2])
		}
		return
	case first.isName("match"), first.isName("case"):
		// A sign or star here starts the subject or pattern. In the rare
		// `match - 1` used as an expression it is binary, and gets no site.
		m.noArith.add(start+1, min(start+2, end))
		if first.text == "case" {
			m.markPatternKeys(start, end)
		}
	}
	for s := start; s < end; {
		e := m.find(s, end, ";")
		m.markStatement(s, e)
		s = e + 1
	}
}

// defAt returns the index of the `def` that starts the line, or -1.
func (m *pythonMarker) defAt(start, end int) int {
	if m.toks[start].isName("async") {
		start++
	}
	if start < end && m.toks[start].isName("def") {
		return start
	}
	return -1
}

// markDef marks the header that starts with the `def` at index def: signature
// annotations and type parameters get no site, and `*` and `/` may be markers.
func (m *pythonMarker) markDef(def, end int) {
	i := def + 2
	if i < end && m.toks[i].isOp("[") {
		m.noSite.add(i, m.match[i])
		i = m.match[i] + 1
	}
	if i >= end || !m.toks[i].isOp("(") {
		m.noArith.add(def, end)
		return
	}
	closing := m.match[i]
	for p := i + 1; p < closing; {
		comma := m.find(p, closing, ",")
		if colon := m.find(p, comma, ":", "="); colon < comma && m.toks[colon].text == ":" {
			m.noSite.add(colon+1, m.find(colon+1, comma, "="))
		}
		p = comma + 1
	}
	body := m.find(closing+1, end, ":")
	m.noSite.add(closing+1, body)
	m.noArith.add(def, body)
}

// markPatternKeys marks the keys of mapping patterns in a case header: two
// equal keys do not compile, and a changed key could equal another one.
func (m *pythonMarker) markPatternKeys(start, end int) {
	stop := start + 1
	for stop < end && !m.toks[stop].isOp(":") && !m.toks[stop].isName("if") {
		stop = m.next(stop)
	}
	if stop == start+1 || m.find(stop, end, ":") == end {
		return // case is an ordinary name here
	}
	for i := start + 1; i < stop; i++ {
		if !m.toks[i].isOp("{") {
			continue
		}
		for k := i + 1; k < m.match[i]; {
			comma := m.find(k, m.match[i], ",")
			m.noSite.add(k, m.find(k, comma, ":"))
			k = comma + 1
		}
	}
}

// markStatement marks the annotation of a variable and a type alias.
func (m *pythonMarker) markStatement(start, end int) {
	if start >= end {
		return
	}
	first := m.toks[start]
	i := start + 1
	switch {
	case first.isOp("("):
		i = m.match[start] + 1
	case first.kind != pythonTokName || pythonIsHardKeyword(first.text):
		return
	case first.text == "type" && i < end && m.toks[i].kind == pythonTokName && !pythonIsHardKeyword(m.toks[i].text):
		m.noSite.add(start, end)
		return
	case first.text == "match" || first.text == "case":
		// `match (x):` and `case [x]:` are headers, not annotations.
		if i >= end || !m.toks[i].isOp(":") && !m.toks[i].isOp(".") {
			return
		}
	}
	for i < end && (m.toks[i].isOp(".") || m.toks[i].isOp("[") || m.toks[i].isOp("(")) {
		if m.toks[i].isOp(".") {
			i += 2
		} else {
			i = m.match[i] + 1
		}
	}
	if i < end && m.toks[i].isOp(":") {
		m.noSite.add(i+1, m.find(i+1, end, "="))
	}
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

func pythonCollectTokenSites(src []byte, toks []pythonToken, marks pythonMarks, famSet [5]bool, add func(line, offset int, before, after, family string)) {
	const (
		famRel = iota
		famArith
		famBool
		famConst
	)
	for i, t := range toks {
		if marks.noSite[i] {
			continue
		}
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
			if famSet[famArith] && !marks.noArith[i] {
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
						before, ok := pythonNotPrefixBefore(src, t)
						// Without `not`, a line that starts with a joining backslash
						// takes its indentation from the next line.
						startsLine := i == 0 || toks[i-1].kind == pythonTokNewline
						if after := t.offset + len(before); startsLine && after < len(src) && src[after] == '\\' {
							ok = false
						}
						if ok {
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
				// 0xFF.real is valid and 256.real is not, so an integer that touches
				// an attribute access gets no decimal replacement.
				if i+1 < len(toks) && toks[i+1].kind == pythonTokOp && toks[i+1].text == "." &&
					toks[i+1].offset == t.offset+len(t.text) {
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

func pythonCollectStatementRemovalSites(src []byte, toks []pythonToken, match []int, marks pythonMarks, add func(line, offset int, before, after, family string)) {
	// Identify physical lines that contain `;` outside strings/comments or start/end inside brackets.
	semiOnLine := map[int]bool{}
	for _, t := range toks {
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
		from := start
		stmt := toks[start:end]
		start = end + 1

		if marks.noSite[from] {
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
		if !pythonIsStandaloneCallChain(toks[:end], match, from) {
			continue
		}
		// An inner nonlocal may need the name that a walrus binds here.
		if slices.ContainsFunc(stmt, func(t pythonToken) bool { return t.isOp(":=") }) {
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

// pythonIsStandaloneCallChain reports whether the statement toks[from:] is a single call expression
// `name(.name)*(...)` possibly chained with `.name` and `(...)`, ending in a call `(...)`.
// Keywords such as `return`, `yield`, `await`, `raise`, `assert`, `del`, `if`, `while`
// are rejected because its first token cannot be a hard keyword.
func pythonIsStandaloneCallChain(toks []pythonToken, match []int, from int) bool {
	if toks[from].kind != pythonTokName || pythonIsHardKeyword(toks[from].text) {
		return false
	}
	endsInCall := false
	for i := from + 1; i < len(toks); {
		switch {
		case toks[i].isOp("("):
			endsInCall = true
			i = match[i] + 1
		case toks[i].isOp(".") && i+1 < len(toks) && toks[i+1].kind == pythonTokName && !pythonIsHardKeyword(toks[i+1].text):
			endsInCall = false
			i += 2
		default:
			return false
		}
	}
	return endsInCall
}

func pythonLex(src []byte) ([]pythonToken, error) {
	var l pythonLexer
	l.src = src
	l.line = 1
	// A byte order mark is not a token, so the first line starts after it.
	if bytes.HasPrefix(src, []byte("\xef\xbb\xbf")) {
		l.pos = 3
	}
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
	case '\r', '\n':
		start := l.pos
		line := l.line
		l.consumeNewline()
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

// consumeNewline consumes one Python line end: \n, \r\n or a lone \r. Recorded
// lines are Git's, and Git ends a line at \n only.
func (l *pythonLexer) consumeNewline() bool {
	at := l.pos
	if l.pos < len(l.src) && l.src[l.pos] == '\r' {
		l.pos++
	}
	if l.pos < len(l.src) && l.src[l.pos] == '\n' {
		l.pos++
		l.line++
	}
	return l.pos > at
}

func (l *pythonLexer) lexBackslash() error {
	start := l.pos
	line := l.line
	l.pos++
	if l.consumeNewline() {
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
	rem := string(l.src[l.pos:min(l.pos+3, len(l.src))])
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
			if err := l.consumeStringEscape(isRaw, isFormatted); err != nil {
				return err
			}
			continue
		}
		if b == '\r' || b == '\n' {
			if !triple {
				return fmt.Errorf("unterminated single-line python string at line %d", l.line)
			}
			l.consumeNewline()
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
			if !l.consumeNewline() {
				l.pos++
			}
		case '\r', '\n':
			// Since Python 3.12 a field may span lines in any f-string.
			l.consumeNewline()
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
			if err := l.consumeStringEscape(outerRaw, true); err != nil {
				return err
			}
			continue
		}
		if l.consumeNewline() {
			if outerTriple {
				continue
			}
			// In a single-quoted f-string a newline ends the specification, and
			// Python 3.12 and 3.13 then accept only the closing brace.
			for l.pos < len(l.src) && strings.IndexByte(" \t\f\r\n", l.src[l.pos]) >= 0 {
				if !l.consumeNewline() {
					l.pos++
				}
			}
			if l.pos < len(l.src) && l.src[l.pos] == '}' {
				l.pos++
				return nil
			}
			return fmt.Errorf("newline in single-line python f-string format spec at line %d", l.line)
		}
		l.pos++
	}
	return fmt.Errorf("unterminated python f-string format spec at line %d", l.line)
}

// consumeStringEscape consumes a backslash and what it escapes. Raw strings also
// keep the byte after it, so a backslash and a quote do not close the string.
func (l *pythonLexer) consumeStringEscape(isRaw, isFormatted bool) error {
	l.pos++
	if l.pos >= len(l.src) {
		return fmt.Errorf("unterminated python string escape at line %d", l.line)
	}
	if l.consumeNewline() {
		return nil
	}
	c := l.src[l.pos]
	if isFormatted && (c == '{' || c == '}') {
		return nil // a backslash does not escape a brace, raw string or not
	}
	l.pos++
	// \N{name} uses braces that are part of the escape, not a field.
	if isRaw || !isFormatted || c != 'N' || l.pos >= len(l.src) || l.src[l.pos] != '{' {
		return nil
	}
	for l.pos++; l.pos < len(l.src) && l.src[l.pos] != '\n' && l.src[l.pos] != '\r'; {
		l.pos++
		if l.src[l.pos-1] == '}' {
			return nil
		}
	}
	return fmt.Errorf("unterminated \\N escape in python f-string at line %d", l.line)
}

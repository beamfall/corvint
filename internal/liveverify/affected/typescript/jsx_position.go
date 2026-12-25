// SPDX-License-Identifier: Apache-2.0
package typescript

import (
	"bytes"
	"regexp"
	"slices"
	"strings"
)

// jsxPosition follows the tags, type arguments and braces of a source that may hold JSX, to prove
// that a `>` ends type arguments or an arrow and so starts no JSX text (TJAA-V0-1191). It is no
// parser: it reads the code between the tokens of the comment scan, and the first thing it cannot
// place makes it lost for the rest of the source. Then no `>` is proven, and the rule of
// AFP-V0-905 stands alone.
type jsxPosition struct {
	body   string
	clean  []byte     // body as the comment scan leaves it, its comments blank
	open   []jsxFrame // innermost last
	lost   bool
	proven bool // the last of `<`, `>`, `{` and `}` read is a `>` that starts no JSX text
	after  int  // the end of the last token's content, which is not read
	resume int  // the offset after that token's own closing delimiter
}

type jsxFrame struct {
	kind  byte   // one of the frame constants
	name  string // the element name of a frameElement
	at    int    // the offset of the `<` of a frameTag
	begun bool   // a byte that is no white space was read after the `<`
	ended bool   // a frameTag has the slash of `/>`
}

const (
	frameBrace   = '{'
	frameTypes   = 't' // type arguments, or a less-than operator: no tag either way
	frameTag     = '<' // a tag, or a `<` that may open one
	frameElement = 'e' // an element whose closing tag is to come: JSX text and containers
)

// regexLineWindow bounds how far slash looks along a line, so that a line of many divisions takes
// time linear in its length.
const regexLineWindow = 1024

// typeParameterList is a `<` that opens the parameters of a generic arrow (`<T,>(x: T) => x`): a
// tag holds no comma after its name.
var typeParameterList = regexp.MustCompile(`^<[ \t]*[A-Za-z_$][\w$]*[ \t]*,`)

func (p *jsxPosition) lose() { p.lost, p.proven, p.open = true, false, nil }

func (p *jsxPosition) top() byte {
	if len(p.open) == 0 {
		return 0
	}
	return p.open[len(p.open)-1].kind
}

func (p *jsxPosition) push(frame jsxFrame) { p.open = append(p.open, frame) }

func (p *jsxPosition) pop() jsxFrame {
	frame := p.open[len(p.open)-1]
	p.open = p.open[:len(p.open)-1]
	return frame
}

// dropAngles closes the less-than operators that no `>` closed.
func (p *jsxPosition) dropAngles() {
	for p.top() == frameTypes || p.top() == frameTag {
		p.pop()
	}
}

// token records that the comment scan reads body[start:end] as the content of one token. Outside
// JSX text it is one. In JSX text it is text, which is the same thing unless it holds a tag, a
// container or a byte JSX text cannot hold. A regular expression stands in no tag,
// and after a member named like a keyword (`a. in / 2`) the scan reads division as one.
func (p *jsxPosition) token(start, end int) {
	regex := p.body[start-1] == '/' && (start == 1 || p.body[start-2] != '/')
	if !p.lost && (p.top() == frameElement && strings.ContainsAny(p.body[start:end], "<>{}") ||
		regex && (p.top() == frameTag || afterMemberName(p.clean[:start-1]))) {
		p.lose()
	}
	p.after, p.resume = end, end
	if strings.HasPrefix(p.body[end:], "*/") {
		p.resume += len("*/")
	} else if end < len(p.body) && p.body[end] != '$' {
		p.resume++ // a quote, a backtick or a slash; a `${` is read, and a line comment ends in no byte read here
	}
}

// read reads one byte of code or JSX text. next is where the content of the next token starts.
func (p *jsxPosition) read(at, next int) {
	if p.lost || at < p.after {
		return
	}
	c := p.body[at]
	if c == '<' || c == '>' || c == '{' || c == '}' {
		p.proven = false
	}
	switch c {
	case '<':
		p.less(at)
	case '>':
		p.greater(at)
	case '(', ')':
		if p.top() == frameTag {
			p.pop() // no tag holds one outside braces: its `<` compares
		}
	case '{':
		if p.top() == frameTag && !strings.HasSuffix(strings.TrimRight(p.body[:at], " \t\r\n"), "=") && !strings.HasPrefix(p.body[at:], "{...") {
			p.lose() // neither an attribute value nor a spread
			return
		}
		p.push(jsxFrame{kind: frameBrace})
	case '}':
		p.dropAngles()
		if p.top() != frameBrace {
			p.lose()
			return
		}
		p.pop()
	case ';':
		p.dropAngles() // no tag and no type argument holds one outside braces
	case '/':
		opener := next - 1
		if opener > 0 && opener < len(p.body) && (p.body[opener] == '*' || p.body[opener] == '/' && p.body[opener-1] == '/') {
			opener--
		}
		if at >= p.resume && at < opener {
			p.slash(at)
		}
	}
	if c > ' ' && c != '<' && at >= p.resume && p.top() == frameTag {
		p.open[len(p.open)-1].begun = true
	}
}

// placed reads the rest of the source, after its last token, and reports whether
// all of the source is placed.
func (p *jsxPosition) placed(from int) bool {
	for at := from; at < len(p.body); at++ {
		p.read(at, len(p.body)+2)
	}
	return !p.lost && !slices.ContainsFunc(p.open, func(frame jsxFrame) bool { return frame.kind != frameTypes })
}

func (p *jsxPosition) less(at int) {
	switch {
	case strings.HasPrefix(p.body[at:], "<!"):
		p.lose() // an HTML-like comment of a script
	case p.top() != frameElement && (operandBefore(p.body, at) || typeParameterList.MatchString(p.body[at:])):
		p.push(jsxFrame{kind: frameTypes})
	default:
		p.push(jsxFrame{kind: frameTag, at: at})
	}
}

func (p *jsxPosition) greater(at int) {
	if strings.HasSuffix(p.body[:at], "--") {
		p.lose() // an HTML-like comment of a script
		return
	}
	arrow := at > 0 && p.body[at-1] == '='
	switch p.top() {
	case frameElement:
		p.lose() // JSX text holds no `>`
	case frameTag:
		if arrow {
			p.lose()
			return
		}
		p.endTag(p.pop(), at)
	case frameTypes:
		if p.proven = true; !arrow {
			p.pop()
		}
	default:
		p.proven = arrow
	}
}

// endTag reads the `>` at the end of the tag that opened at tag.at.
func (p *jsxPosition) endTag(tag jsxFrame, at int) {
	head := strings.TrimLeft(p.body[tag.at+1:at], " \t\r\n")
	if name, closing := strings.CutPrefix(head, "/"); closing {
		if p.top() != frameElement || p.pop().name != strings.Trim(name, " \t\r\n") {
			p.lose()
		}
		return
	}
	if tag.ended {
		return
	}
	if end := strings.IndexAny(head, " \t\r\n/<{"); end >= 0 {
		head = head[:end]
	}
	p.push(jsxFrame{kind: frameElement, name: head})
}

// slash reads a slash that starts no token: division, a tag's own slash, or a regular expression
// the comment scan could not tell from division, whose braces and quotes are then not code.
func (p *jsxPosition) slash(at int) {
	switch p.top() {
	case frameElement:
		return
	case frameTag:
		tag := &p.open[len(p.open)-1]
		if !tag.begun {
			if len(p.open) < 2 || p.open[len(p.open)-2].kind != frameElement {
				p.lose() // a closing tag outside every element
			}
			return
		}
		before := strings.TrimRight(p.body[:at], " \t\r\n")
		if strings.HasPrefix(strings.TrimLeft(p.body[at+1:], " \t\r\n"), ">") && !strings.HasSuffix(before, ")") {
			tag.ended = true
			return
		}
	}
	if regex, ambiguous := regexStart(p.clean, at); !regex && !ambiguous {
		return
	}
	// The rest of the line reads the same as an expression and as division
	// when it holds no bracket, no quote and no start of a comment.
	line := p.body[at+1 : min(at+1+regexLineWindow, len(p.body))]
	if end := strings.IndexAny(line, "\r\n"); strings.Contains(line[:max(end, 0)], "/*") || end < 0 && strings.Contains(line, "/*") {
		p.lose()
		return
	}
	if found := strings.IndexAny(line, "\r\n<>{}'\"`"); found >= 0 && line[found] != '\r' && line[found] != '\n' || found < 0 && len(line) == regexLineWindow {
		p.lose()
	}
}

// afterMemberName reports whether text ends in the name of a member that is also a
// keyword a regular expression may follow, written `#in` or `. in`, where
// regexStart does not see the member.
func afterMemberName(text []byte) bool {
	text = bytes.TrimRight(text, " \t\r\n")
	start := len(text)
	for start > 0 && isIdentifier(text[start-1]) {
		start--
	}
	if !regexKeywords[string(text[start:])] {
		return false
	}
	before := bytes.TrimRight(text[:start], " \t\r\n")
	return len(before) != 0 && (before[len(before)-1] == '.' || before[len(before)-1] == '#')
}

// operandBefore reports whether the `<` at offset at follows, on its line, a word that ends an
// operand or names a type, or a `]`. No tag can start there: the `<` opens type arguments or
// compares. A keyword, and a line break where a statement may end, prove nothing.
func operandBefore(body string, at int) bool {
	prefix := strings.TrimRight(body[:at], " \t")
	if strings.HasSuffix(prefix, "]") {
		return true
	}
	start := len(prefix)
	for start > 0 && isIdentifier(prefix[start-1]) {
		start--
	}
	word := prefix[start:]
	return word != "" && !regexKeywords[word] && (operandWords[word] || !slashKeywords[word])
}

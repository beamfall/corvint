// SPDX-License-Identifier: Apache-2.0
package typescript

import (
	"maps"
	"path"
	"slices"
	"strings"
)

// mayHoldJSX reports whether a build may compile JSX in the source. TypeScript refuses it in every
// typed extension but `.tsx`; bundlers accept it in `.js` and its module variants.
func mayHoldJSX(relative string) bool {
	extension := strings.ToLower(path.Ext(relative))
	return jsxSource(relative) || extension == ".js" || extension == ".mjs" || extension == ".cjs"
}

// jsxTextRun tells the comment scan of a source that may hold JSX when a token it reads as a
// comment, string, template chunk or regular expression may be JSX text instead, where the
// language gives those delimiters no meaning (`<p>https://x.example {load('a.json')}</p>`). It is
// no JSX parser. It uses two facts of the grammar: a run of JSX text starts after a `>` or `}` and
// holds none of `<`, `>`, `{` and `}`, and it stands between the opening and the closing tag of
// one name. A token that fails either cannot start in JSX text (AFP-V0-905).
type jsxTextRun struct {
	body     string
	clean    []byte // body with the comments read so far blank
	at       int    // body[:at] is read
	last     byte
	elements [][2]int // merged ranges between the first `<name` and the last `</name`
	read     bool
	position jsxPosition // what a `>` ended (TJAA-V0-1191)
	excused  int         // the offset of the first token position excused, or 0
}

// inElement reports whether the token whose content starts at offset lies between an opening tag
// and a closing tag of its name. Its delimiter is before offset, so the content may start at the
// closing tag itself (`<i>//</i>`).
func (run *jsxTextRun) inElement(offset int) bool {
	if !run.read {
		run.read = true
		run.elements = jsxElements(run.body)
	}
	for _, element := range run.elements {
		if element[0] < offset && offset <= element[1] {
			return true
		}
	}
	return false
}

// jsxElements returns the merged ranges of body between the first `<name` and the last `</name`,
// for every name that has both. It reads the whole text, literals and comments included, so it can
// only find too many. The grammar allows white space and comments around the slash: every byte
// that is no printable ASCII is space here, and a comment there makes the whole text one range.
func jsxElements(body string) [][2]int {
	skip := func(index int) int {
		for index < len(body) && (body[index] <= ' ' || body[index] > '~') {
			index++
		}
		return index
	}
	comment := func(index int) bool {
		return strings.HasPrefix(body[index:], "//") || strings.HasPrefix(body[index:], "/*")
	}
	opened, ranges := map[string]int{}, map[string][2]int{}
	for index := range len(body) {
		if body[index] != '<' {
			continue
		}
		start := skip(index + 1)
		closing := start < len(body) && body[start] == '/' && !comment(start)
		if closing {
			start = skip(start + 1)
		}
		if comment(start) {
			return [][2]int{{-1, len(body) + 1}}
		}
		end := start
		for end < len(body) && (isIdentifier(body[end]) || body[end] == '-') {
			end++
		}
		name := body[start:end]
		if first, found := opened[name]; closing && found {
			ranges[name] = [2]int{first, index}
		} else if !closing && !found {
			opened[name] = index
		}
	}
	elements := slices.SortedFunc(maps.Values(ranges), func(a, b [2]int) int { return a[0] - b[0] })
	merged := elements[:0]
	for _, element := range elements {
		if last := len(merged) - 1; last >= 0 && element[0] <= merged[last][1] {
			merged[last][1] = max(merged[last][1], element[1])
		} else {
			merged = append(merged, element)
		}
	}
	return merged
}

// hidesCode reports whether body[start:end], the content of one token, may be JSX text that holds
// code. delimited says that a closing delimiter follows it, as it does after everything but a line
// comment. Tokens must be asked about in source order. A token after a `>` that ends type arguments
// or an arrow starts in code (TJAA-V0-1191). When it reports false, either the token
// cannot start in JSX text or both readings agree: nothing in it loads or names a file, and the
// lexer stands at the same place after it.
func (run *jsxTextRun) hidesCode(start, end int, delimited bool) bool {
	if run.position.body == "" {
		run.position.body = run.body
		if run.position.clean = run.clean; run.clean == nil {
			run.position.clean = []byte(run.body)
		}
	}
	for ; run.at < start; run.at++ {
		if c := run.body[run.at]; c == '<' || c == '>' || c == '{' || c == '}' {
			run.last = c
		}
		run.position.read(run.at, start)
	}
	proven := run.position.proven
	run.position.token(start, end)
	hides := (run.last == '>' || run.last == '}') && jsxTextHoldsCode(run.body[start:end], delimited) && run.inElement(start)
	if hides && proven && run.excused == 0 {
		run.excused = start
	}
	// What the position cannot place later may hide code too, so a source is
	// excused only when all of it is placed.
	return hides && !proven || run.excused != 0 && run.position.lost
}

// unplaced returns the offset of a token that hidesCode excused in a source whose rest,
// after its last token, position cannot place, and false when there is none.
func (run *jsxTextRun) unplaced() (int, bool) {
	return run.excused, run.excused != 0 && !run.position.placed(run.at)
}

// jsxTextHoldsCode reports whether text, which starts in JSX text, may hold code whose loss
// matters. All of it is text up to the first `<` or `{`. After that a tag or a container may hold
// anything, so only what is inert in every reading is accepted: balanced braces, the slashes of
// tags, and no quote, other slash or loading word.
func jsxTextHoldsCode(text string, delimited bool) bool {
	opened := strings.IndexAny(text, "<{")
	if opened < 0 {
		return false
	}
	text = text[opened:]
	if jsxTextLoader.MatchString(text) {
		return true
	}
	depth, tag := 0, false
	for index := range len(text) {
		switch text[index] {
		case '\'', '"', '`':
			return true
		case '{':
			depth++
		case '}':
			if depth--; depth < 0 {
				return true
			}
		case '<':
			tag = tag || depth == 0
		case '>':
			tag = tag && depth != 0
		case '/':
			// A closing tag may end the outermost element, and a delimiter after it is then code.
			if closes := index > 0 && text[index-1] == '<' || index+1 < len(text) && text[index+1] == '>'; !closes || delimited || depth > 0 {
				return true
			}
		}
	}
	return depth != 0 || delimited && tag
}

// jsxAttributeBackslash returns the offset of the first quote in a source that may hold JSX that
// may open an attribute value with a backslash directly before its first matching quote
// (`title="C:\"`), or -1. JSX ends the value there, but the comment scan reads an escaped quote and
// is out of phase after it, so nothing it says about the rest is proof (AFP-V0-905). The scan
// cannot place a tag in such a source, so this reads the raw text and leaves out only a quote that
// what stands before or after it proves to be no attribute value.
func jsxAttributeBackslash(relative, body string) int {
	first := strings.IndexByte(body, '<')
	if first < 0 || !mayHoldJSX(relative) {
		return -1
	}
	found, single, double := -1, 0, 0
	for index := len(body) - 1; index > first; index-- {
		next := &single
		switch body[index] {
		case '"':
			next = &double
		case '\'':
		default:
			continue
		}
		end := *next
		*next = index
		if end != 0 && body[end-1] == '\\' && mayContinueJSXTag(body[end+1:]) && mayFollowAttributeName(body[:index]) {
			found = index
		}
	}
	return found
}

// mayContinueJSXTag reports whether text may follow an attribute value: only attribute names and
// white space stand there before a `=`, the end of the tag, a comment or a spread.
func mayContinueJSXTag(text string) bool {
	for index := range len(text) {
		switch c := text[index]; {
		case c == '=' || c == '>' || c == '/' || c == '{':
			return true
		case !isIdentifier(c) && c != '-' && c != ':' && c > ' ' && c <= '~':
			return false
		}
	}
	return true
}

// mayFollowAttributeName reports whether a quote after text may open an attribute value: it stands
// after a `=` that ends no comparison. White space and comments may stand between them, and a
// comment there is not read, so it counts as one that follows a `=`.
func mayFollowAttributeName(text string) bool {
	at := len(text)
	for at > 0 && (text[at-1] <= ' ' || text[at-1] > '~') {
		at--
	}
	if strings.HasSuffix(text[:at], "*/") {
		return true
	}
	if strings.HasSuffix(text[:at], "=") && (at == 1 || text[at-2] != '=' && text[at-2] != '!') {
		return true
	}
	line := strings.LastIndexAny(text[:at], "\r\n") + 1
	return strings.Trim(text[at:], " \t") != "" && strings.Contains(text[line:at], "//")
}

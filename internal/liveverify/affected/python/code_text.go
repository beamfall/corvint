// SPDX-License-Identifier: Apache-2.0
package python

import (
	"regexp"
	"strings"
)

// textRunner matches code that can run a string as a program: the builtins
// exec, eval and compile under their own names, the builtins module, which can
// hand them out under another one, timeit, and the interactive interpreter
// classes. A method of the same name (`re.compile`, `frame.eval`) is none.
var textRunner = regexp.MustCompile(`(?:^|[^\w.])(?:exec|eval|compile|timeit)\b|\b(?:builtins|__builtins__|runsource|runcode)\b`)

// loaderNames are the texts that name a module loader. A string literal that
// is exactly one of them can fetch the loader by name
// (`getattr(builtins, "__import__")`), so it counts as code.
var loaderNames = map[string]bool{"importlib": true, "__import__": true}

// codeText is a file's text with everything Python cannot run blanked
// (readCode).
type codeText struct {
	text string
	code []byte
	// quoted holds the offset of every line that starts inside blanked
	// literal text.
	quoted map[int]bool
}

// readCode blanks the comments of text and the content of its string literals
// (AFP-V0-115). Every other byte and every line end keeps its place, so an
// offset or a line number holds in both texts.
//
// A literal can still be code, and when unsure it stays: a replacement field
// of an f-string or t-string runs, a doctest example is run by doctest, a
// literal that is just a loader's name can fetch the loader, and in a file
// that can run a string as a program (textRunner) every literal may be the
// program, whatever variable carries it. A file whose literals do not
// tokenize stays whole.
func readCode(text string) codeText {
	masked := codeText{text: text, code: []byte(text), quoted: map[int]bool{}}
	if !masked.blankCode(0, len(text), 0) {
		return codeText{text: text, code: []byte(text)}
	}
	if !textRunner.Match(masked.code) {
		return masked
	}
	runner := codeText{text: text, code: []byte(text)}
	for index := 0; index < len(text); index++ {
		switch text[index] {
		case '#':
			index = runner.blankComment(index)
		case '"', '\'':
			// blankCode proved that every literal closes.
			end, _ := literalEnd(text, index, 0)
			index = end - 1
		}
	}
	return runner
}

// lines returns the code line by line and, for each, whether it starts inside
// blanked literal text.
func (masked codeText) lines() ([]string, []bool) {
	lines := strings.Split(string(masked.code), "\n")
	quoted := make([]bool, len(lines))
	offset := 0
	for index, line := range lines {
		quoted[index] = masked.quoted[offset]
		offset += len(line) + 1
	}
	return lines, quoted
}

// blankComment blanks the comment that starts at start and returns the index
// of its last byte.
func (masked codeText) blankComment(start int) int {
	end := len(masked.text)
	if length := strings.IndexByte(masked.text[start:], '\n'); length >= 0 {
		end = start + length
	}
	masked.blank(start, end)
	return end - 1
}

// blankCode blanks the comments and literals of the code text[start:end] and
// reports whether every literal closes. A replacement field (nesting above 0)
// holds no comment: a `#` there belongs to its format specification.
func (masked codeText) blankCode(start, end, nesting int) bool {
	for index := start; index < end; index++ {
		switch masked.text[index] {
		case '#':
			if nesting == 0 {
				index = masked.blankComment(index)
			}
		case '"', '\'':
			stop, ok := literalEnd(masked.text, index, nesting)
			if !ok || stop > end || !masked.blankLiteral(index, stop, nesting) {
				return false
			}
			index = stop - 1
		}
	}
	return true
}

// blankLiteral blanks the content of the literal text[open:end], its quotes
// kept, unless the literal counts as code. The replacement fields of a
// formatted literal are code of their own.
func (masked codeText) blankLiteral(open, end, nesting int) bool {
	text, width := masked.text, delimiterWidth(masked.text, open)
	first, last := open+width, end-width
	content := text[first:last]
	if loaderNames[content] || strings.Contains(content, ">>>") {
		return true
	}
	if !strings.ContainsAny(literalPrefix(text, open), "fFtT") {
		masked.blank(first, last)
		return true
	}
	from := first
	for index := first; index < last; {
		switch c := text[index]; {
		case c == '\\' && !strings.HasPrefix(text[index+1:], "{"), c == '{' && strings.HasPrefix(text[index+1:], "{"):
			index += 2
		case c == '{':
			stop, ok := replacementEnd(text, index+1, nesting+1)
			if !ok || stop > last {
				return false
			}
			masked.blank(from, index)
			if !masked.blankCode(index+1, stop-1, nesting+1) {
				return false
			}
			from, index = stop, stop
		default:
			index++
		}
	}
	masked.blank(from, last)
	return true
}

// blank overwrites text[start:end] with spaces. Line ends stay, and the line
// after each is recorded as starting inside literal text.
func (masked codeText) blank(start, end int) {
	for index := start; index < end; index++ {
		if masked.code[index] == '\n' {
			masked.quoted[index+1] = true
			continue
		}
		masked.code[index] = ' '
	}
}

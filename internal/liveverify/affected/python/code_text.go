// SPDX-License-Identifier: Apache-2.0
package python

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// docstringReader matches names that can reach the text of a docstring at run
// time, or run text at all: `__doc__`, `getdoc`, `doctest`, `docopt`, `exec`,
// `eval`, `compile`, `builtins`, `co_consts` and `getsource` among them. It is
// a plain substring match, so `re.compile` counts too (AFP-V0-116).
var docstringReader = regexp.MustCompile(`(?i)doc|exec|eval|compile|builtins|co_consts|source`)

// encodingLine is the encoding declaration of PEP 263.
var encodingLine = regexp.MustCompile(`^[ \t\f]*#.*?coding[:=][ \t]*([-\w.]+)`)

// simpleFormatField is a replacement field up to a `#` that can only be the
// alternate-form flag of its format specification (`{value:#x}`).
var simpleFormatField = regexp.MustCompile(`^[\w.]+(?:![rsa])?:$`)

// codeText is a file's text with its comments and docstrings blanked
// (readCode).
type codeText struct {
	text string
	code []byte
	// quoted holds the offset of every line that starts inside a blanked
	// docstring.
	quoted map[int]bool
}

// readCode blanks the comments and the docstrings of text (AFP-V0-115). Every
// other byte and every line end keeps its place, so an offset or a line number
// holds in both texts.
//
// A docstring here is a plain string literal that is a whole statement on
// lines of its own. Any other string is a value some code may run or resolve,
// so it stays. A docstring stays too when it holds a doctest example, and all
// of them stay in a file whose other text can reach one (docstringReader).
//
// A file whose literals cannot be read with certainty comes back complete:
// the loss of precision is a reason too many, never one too few (AFP-V0-116).
func readCode(text string) codeText {
	whole := codeText{text: text, code: []byte(text)}
	reader := codeReader{text: text, code: []byte(text)}
	if uncertainText(text) != "" || reader.read() != "" {
		return whole
	}
	masked := codeText{text: text, code: append([]byte(nil), reader.code...), quoted: map[int]bool{}}
	for _, span := range reader.docstrings {
		masked.blankDocstring(span[0], span[1])
	}
	if docstringReader.Match(masked.code) {
		return codeText{text: text, code: reader.code}
	}
	return masked
}

// uncertainText names what makes the bytes of text unfit for the reader, or
// "": Python ends a line at a lone carriage return, and in an encoding other
// than UTF-8 a byte that looks like a quote or a backslash may be neither.
func uncertainText(text string) string {
	switch body := strings.TrimPrefix(text, "\ufeff"); {
	case strings.Contains(body, "\ufeff"):
		return "byte order mark inside the file"
	case strings.IndexByte(text, 0) >= 0:
		return "NUL byte"
	case strings.Count(text, "\r") != strings.Count(text, "\r\n"):
		return "lone carriage return"
	case !utf8.ValidString(text):
		return "invalid UTF-8"
	default:
		first, rest, _ := strings.Cut(body, "\n")
		second, _, _ := strings.Cut(rest, "\n")
		for _, line := range []string{first, second} {
			if match := encodingLine.FindStringSubmatch(line); match != nil {
				switch strings.ReplaceAll(strings.ToLower(match[1]), "_", "-") {
				case "utf-8", "utf8", "ascii", "us-ascii":
				default:
					return "encoding other than UTF-8"
				}
			}
		}
		return ""
	}
}

// codeReader reads one file from its first byte to its last, blanks the
// comments and collects the docstrings.
type codeReader struct {
	text       string
	code       []byte
	docstrings [][2]int
}

// read returns what it could not read with certainty, or "".
func (reader *codeReader) read() string {
	text := reader.text
	// first is the offset of the first byte of the line that is no space, or
	// -1; continued reports that an earlier line runs on into this one.
	depth, first, continued := 0, -1, false
	for index := len(text) - len(strings.TrimPrefix(text, "\ufeff")); index < len(text); {
		if first < 0 && strings.IndexByte(" \t\f\r\n", text[index]) < 0 {
			first = index
		}
		switch c := text[index]; c {
		case '\n':
			index++
			first, continued = -1, false
		case '#':
			end := index + lineLength(text[index:])
			blankText(reader.code, index, end)
			index = end
		case '\\':
			if index += 1 + strings.Count(text[index+1:min(index+2, len(text))], "\r"); index >= len(text) || text[index] != '\n' {
				return "backslash inside a line"
			}
			index++
			first, continued = -1, true
		case '(', '[', '{':
			depth++
			index++
		case ')', ']', '}':
			depth--
			index++
			if depth < 0 {
				return "unbalanced brackets"
			}
		case '"', '\'':
			end, prefix, problem := literalSpan(text, index)
			if problem != "" {
				return problem
			}
			alone := first == index-len(prefix) && loneTail(text[end:])
			if depth == 0 && !continued && alone && !strings.ContainsAny(prefix, "fFtT") && !strings.Contains(text[index:end], ">>>") {
				reader.docstrings = append(reader.docstrings, [2]int{index, end})
			}
			index = end
		default:
			index++
		}
	}
	if depth != 0 {
		return "unbalanced brackets"
	}
	return ""
}

// lineLength is the length of the first line of text without its line end.
func lineLength(text string) int {
	if end := strings.IndexByte(text, '\n'); end >= 0 {
		return end
	}
	return len(text)
}

// loneTail reports that nothing but a comment follows on the line.
func loneTail(tail string) bool {
	tail = strings.TrimLeft(tail, " \t\f\r")
	return tail == "" || tail[0] == '\n' || tail[0] == '#'
}

// literalSpan returns the index after the string literal that opens at
// text[open], its prefix, and what is uncertain about them, or "".
func literalSpan(text string, open int) (int, string, string) {
	start := open
	for start > 0 && (text[start-1] == '_' || text[start-1] >= 0x80 || isAlphanumeric(text[start-1])) {
		start--
	}
	prefix := text[start:open]
	switch strings.ToLower(prefix) {
	case "", "r", "u", "b", "br", "rb":
		if end, ok := literalEnd(text, open, 0); ok {
			return end, prefix, ""
		}
		return 0, prefix, "unterminated string"
	case "f", "fr", "rf", "t", "tr", "rt":
		if end, ok := formattedEnd(text, open); ok {
			return end, prefix, ""
		}
		return 0, prefix, "formatted string with a quote, brace or comment in a field"
	default:
		return 0, prefix, "word before a quote"
	}
}

// formattedEnd returns the index after the f-string or t-string that opens at
// text[open], and whether that end is certain. Python before 3.12 ends it at
// the first closing quote, Python 3.12 reads each replacement field as code,
// and a quote in a format specification is plain text in both. The end is
// certain only where every one of these readings gives the same: a field holds
// no closing quote, no backslash, no quoted text with a brace or a quote in
// it, and no `#` that can start a comment.
func formattedEnd(text string, open int) (int, bool) {
	width := delimiterWidth(text, open)
	delimiter := text[open : open+width]
	depth, field := 0, 0
	for index := open + width; index < len(text); {
		c := text[index]
		switch {
		case strings.HasPrefix(text[index:], delimiter):
			return index + width, depth == 0
		case depth == 0:
			switch {
			case c == '\n' && width == 1:
				return 0, false
			case c == '\\' && !strings.HasPrefix(text[index+1:], "{"):
				index++
			case c == '{' && strings.HasPrefix(text[index+1:], "{"):
				index++
			case c == '{':
				depth, field = 1, index+1
			}
		case c == '\\':
			return 0, false
		case c == '#' && (index-field > 200 || !simpleFormatField.MatchString(text[field:index])):
			return 0, false
		case c == '\'' || c == '"':
			length := strings.IndexAny(text[index+1:], "{}\\\n'\"")
			if length < 0 || text[index+1+length] != c || strings.HasPrefix(text[index+1+length:], delimiter) {
				return 0, false
			}
			index += 1 + length
		case c == '{':
			depth++
		case c == '}':
			depth--
		}
		index++
	}
	return 0, false
}

// blankText replaces every byte of text[start:end] but the line ends with a
// space.
func blankText(text []byte, start, end int) {
	for index := start; index < end; index++ {
		if text[index] != '\n' && text[index] != '\r' {
			text[index] = ' '
		}
	}
}

// blankDocstring blanks the literal at text[start:end] and marks the lines
// that start inside it.
func (masked *codeText) blankDocstring(start, end int) {
	blankText(masked.code, start, end)
	for index := start; index < end; index++ {
		if masked.text[index] == '\n' {
			masked.quoted[index+1] = true
		}
	}
}

// lines splits the code into lines and reports, for each, whether it starts
// inside a blanked docstring.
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

package ruby

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// readLoadText blanks the comments of a Ruby file and nothing else, byte for
// byte, so every offset and line end holds (AFP-V0-117). Text in a string,
// symbol, regex or heredoc stays, because code can run or resolve it.
//
// Where a comment starts depends on where every literal before it ends, and
// that can depend on what a name means. A file with any construct the reader
// is not certain about therefore comes back complete: the loss of precision is
// a reason too many, never one too few (AFP-V0-118).
func readLoadText(body string) string {
	reader := rubyReader{text: body, code: []byte(body)}
	if uncertainText(body) != "" || reader.read() != "" {
		return body
	}
	return string(reader.code)
}

// encodingComment is a magic comment that names the encoding of the source.
var encodingComment = regexp.MustCompile(`(?i)^#.*?coding\s*[:=]\s*["']?([-\w.]+)`)

// uncertainText names what makes the text of a file unfit for the reader, or
// "": its bytes, or a part of it that is data to the file itself.
func uncertainText(body string) string {
	text := strings.TrimPrefix(body, "\ufeff")
	first, rest, _ := strings.Cut(text, "\n")
	second, _, _ := strings.Cut(rest, "\n")
	switch {
	case strings.IndexByte(text, 0) >= 0 || !utf8.ValidString(text) || strings.Contains(text, "\ufeff"):
		return "bytes that are no plain UTF-8 text"
	case strings.Count(text, "\r") != strings.Count(text, "\r\n"):
		return "lone carriage return"
	case strings.HasPrefix(text, "=begin") || strings.Contains(text, "\n=begin"):
		return "=begin block"
	case strings.Contains(text, "__END__"):
		return "__END__"
	case strings.HasPrefix(first, "#!") && strings.Contains(first, " -"):
		return "interpreter line with options"
	}
	for _, line := range []string{first, second} {
		if match := encodingComment.FindStringSubmatch(strings.TrimSpace(line)); match != nil {
			switch strings.ToLower(match[1]) {
			case "utf-8", "ascii", "us-ascii":
			default:
				return "encoding other than UTF-8"
			}
		}
	}
	return ""
}

// maxInterpolationNesting bounds how deep strings nest inside interpolations.
const maxInterpolationNesting = 16

// reservedWords are the words after which `/`, `%` or `<<` need not be an
// operator.
var reservedWords = map[string]bool{
	"BEGIN": true, "END": true, "alias": true, "and": true, "begin": true, "break": true, "case": true,
	"class": true, "def": true, "defined": true, "do": true, "else": true, "elsif": true, "end": true,
	"ensure": true, "false": true, "for": true, "if": true, "in": true, "module": true, "next": true,
	"nil": true, "not": true, "or": true, "redo": true, "rescue": true, "retry": true, "return": true,
	"self": true, "super": true, "then": true, "true": true, "undef": true, "unless": true, "until": true,
	"when": true, "while": true, "yield": true,
}

// operandAhead matches the text before a position where only an operand can
// stand: after an opening bracket, a comma, or a spaced binary operator.
var operandAhead = regexp.MustCompile(`(?:[(\[,]| (?:=|==|=~|!~|=>|&&|\|\|))$`)

// plainHeredoc is a heredoc opener with an ordinary constant-like name.
var plainHeredoc = regexp.MustCompile(`^<<([-~]?)(?:([A-Z][A-Z0-9_]*)|'([A-Z][A-Z0-9_]*)'|"([A-Z][A-Z0-9_]*)")`)

type openHeredoc struct {
	id string
	// indented allows spaces before the terminator; raw has no interpolation.
	indented, raw bool
}

// rubyReader reads one file from its first byte to its last, never back, and
// blanks the comments. Each method returns what it could not read with
// certainty, or "", and the first such answer ends the reading.
type rubyReader struct {
	text    string
	code    []byte
	at      int
	pending []openHeredoc
	// floor is the offset before which no byte tells what stands at at: the
	// start of the line, of an interpolation, or the end of `$'`.
	floor int
	// aliased reports an `alias` on this line and undefined an `undef` before
	// it: both take operators as names.
	aliased, undefined bool
}

func (reader *rubyReader) read() string {
	reader.at = len(reader.text) - len(strings.TrimPrefix(reader.text, "\ufeff"))
	reader.floor = reader.at
	if problem := reader.scanCode(0); problem != "" {
		return problem
	}
	if len(reader.pending) != 0 {
		return "unterminated heredoc"
	}
	return ""
}

// scanCode reads code up to the end of the file or, in an interpolation, past
// the brace that closes it.
func (reader *rubyReader) scanCode(nesting int) string {
	if nesting > maxInterpolationNesting {
		return "deeply nested interpolation"
	}
	for depth := 0; reader.at < len(reader.text); {
		problem := ""
		switch c := reader.text[reader.at]; {
		case c == '\n':
			reader.at++
			reader.floor, reader.aliased = reader.at, false
			if len(reader.pending) != 0 {
				problem = reader.scanHeredocs(nesting)
			}
		case c == '#':
			problem = reader.scanComment(nesting)
		case c == '\\':
			if reader.at++; !strings.HasPrefix(strings.TrimPrefix(reader.text[reader.at:], "\r"), "\n") {
				problem = "backslash inside a line"
			}
		case c == '\'':
			problem = reader.scanString('\'', nesting)
		case c == '"':
			problem = reader.scanString('"', nesting)
		case c == '`':
			problem = "backquote"
		case c == '$':
			problem = reader.scanGlobal()
		case c == '?':
			problem = reader.scanQuestion()
		case c == '/':
			problem = reader.scanSlash(nesting)
		case c == '%':
			problem = reader.scanPercent()
		case c == '<' && strings.HasPrefix(reader.text[reader.at:], "<<"):
			problem = reader.scanShift(nesting)
		case c == '{':
			depth++
			reader.at++
		case c == '}':
			depth--
			reader.at++
			if depth < 0 {
				if nesting > 0 {
					return ""
				}
				problem = "unbalanced braces"
			}
		case isNameByte(c):
			start := reader.at
			for reader.at < len(reader.text) && isNameByte(reader.text[reader.at]) {
				reader.at++
			}
			word := reader.text[start:reader.at]
			reader.aliased = reader.aliased || word == "alias"
			reader.undefined = reader.undefined || word == "undef"
		default:
			reader.at++
		}
		if problem != "" {
			return problem
		}
	}
	if nesting > 0 {
		return "unterminated interpolation"
	}
	return ""
}

func isNameByte(c byte) bool {
	return c == '_' || c >= 0x80 || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// next is the byte offset bytes after the current one, or a line end at the
// end of the file.
func (reader *rubyReader) next(offset int) byte {
	if index := reader.at + offset; index < len(reader.text) {
		return reader.text[index]
	}
	return '\n'
}

func isSpaceByte(c byte) bool {
	return c == ' ' || c == '\t' || c == '\r' || c == '\n'
}

// scanComment blanks a comment. One that starts like an interpolation is taken
// as a sign that the reader is inside a literal it did not see.
func (reader *rubyReader) scanComment(nesting int) string {
	switch c := reader.next(1); {
	case nesting > 0:
		return "comment in an interpolation"
	case c == '{' || c == '$' || c == '@':
		return "comment that reads like an interpolation"
	}
	for ; reader.at < len(reader.text) && reader.text[reader.at] != '\n'; reader.at++ {
		if reader.text[reader.at] != '\r' {
			reader.code[reader.at] = ' '
		}
	}
	return ""
}

// scanString reads the literal that opens at the current byte up to the byte
// that closes it. Every literal but a single-quoted one has interpolations. A
// regex, and a string on the line of a heredoc opener, must end on its line.
func (reader *rubyReader) scanString(closing byte, nesting int) string {
	oneLine := closing == '/' || len(reader.pending) != 0
	for reader.at++; reader.at < len(reader.text); reader.at++ {
		switch c := reader.text[reader.at]; {
		case c == closing:
			reader.at++
			return ""
		case c == '\\':
			reader.at++
			c := reader.next(0)
			if closing != '\'' && takesNextByte(c) {
				return "control escape"
			}
			if oneLine && (c == '\n' || c == '\r') {
				return "literal over a line end"
			}
		case c == '\n' && oneLine:
			return "literal over a line end"
		case closing != '\'' && reader.showsSpecialVariable():
			return "special variable in a literal"
		case c == '#' && closing != '\'' && reader.next(1) == '{':
			if problem := reader.scanInterpolation(nesting); problem != "" {
				return problem
			}
			reader.at--
		}
	}
	return "unterminated literal"
}

// takesNextByte reports the letter of an escape that takes the byte after it as
// it is, so that `"\c""` is one string.
func takesNextByte(c byte) bool {
	return c == 'c' || c == 'C' || c == 'M'
}

// showsSpecialVariable reports `#$` before a mark at the current byte. The mark
// can be the closing quote and part of a variable's name at once.
func (reader *rubyReader) showsSpecialVariable() bool {
	return reader.next(0) == '#' && reader.next(1) == '$' && !isNameByte(reader.next(2))
}

// scanInterpolation reads `#{...}` from the current byte.
func (reader *rubyReader) scanInterpolation(nesting int) string {
	reader.at += 2
	reader.floor = reader.at
	return reader.scanCode(nesting + 1)
}

// scanGlobal steps over the `$` of a global variable, with the mark that names
// a special one (`$'`, `$/`).
func (reader *rubyReader) scanGlobal() string {
	switch c := reader.next(1); {
	case isNameByte(c):
		reader.at++
	case strings.IndexByte("~*$?!@/\\;,.=:<>\"&`'+-", c) >= 0:
		reader.at += 2
		reader.floor = reader.at
	default:
		return "dollar sign that names no variable"
	}
	return ""
}

// scanQuestion steps over the `?` that ends a method name or belongs to a
// conditional. Any other may be a character literal.
func (reader *rubyReader) scanQuestion() string {
	if reader.at > reader.floor && isNameByte(reader.text[reader.at-1]) || isSpaceByte(reader.next(1)) {
		reader.at++
		return ""
	}
	return "question mark that may open a character"
}

// afterValue reports that the `/` or `%` at the current byte is an operator:
// on the same line a name, number, string or `]` stands before it, and it has
// a space on both sides, none before it, or is an assignment (`x /= 2`). A
// space before it alone is not enough, since `a /b` can pass a regex to a.
func (reader *rubyReader) afterValue() bool {
	end := reader.at
	for end > reader.floor && (reader.text[end-1] == ' ' || reader.text[end-1] == '\t') {
		end--
	}
	if end == reader.floor || end != reader.at && !isSpaceByte(reader.next(1)) && reader.next(1) != '=' {
		return false
	}
	last := reader.text[end-1]
	if !isNameByte(last) {
		return last == ']' || last == '"' || last == '\''
	}
	start := end
	for start > reader.floor && isNameByte(reader.text[start-1]) {
		start--
	}
	return !reservedWords[reader.text[start:end]]
}

// beforeOperand reports that only an operand can stand at the current byte.
func (reader *rubyReader) beforeOperand() bool {
	end := reader.at
	for end > reader.floor && reader.text[end-1] == ' ' {
		end--
	}
	return !reader.aliased && !reader.undefined && operandAhead.MatchString(reader.text[max(reader.floor, end-3):end])
}

func (reader *rubyReader) scanSlash(nesting int) string {
	switch {
	case reader.afterValue():
		reader.at++
		return ""
	case reader.beforeOperand():
		return reader.scanString('/', nesting)
	default:
		return "slash that may open a regex"
	}
}

// scanPercent reads the operator, or a `%w` or `%i` list in brackets without a
// bracket or backslash in it.
func (reader *rubyReader) scanPercent() string {
	if reader.afterValue() && reader.next(1) != 's' {
		reader.at++
		return ""
	}
	open := strings.IndexByte("[(", reader.next(2))
	if kind := reader.next(1); kind != 'w' && kind != 'i' || open < 0 || !reader.beforeOperand() {
		return "percent sign that may open a literal"
	}
	reader.at += 3
	length := strings.IndexAny(reader.text[reader.at:], "[](){}\\")
	if length < 0 || reader.text[reader.at+length] != "])"[open] || len(reader.pending) != 0 && strings.Contains(reader.text[reader.at:reader.at+length], "\n") {
		return "percent list with a bracket or backslash"
	}
	reader.at += length + 1
	return ""
}

// scanShift reads `<<` as the operator when a byte follows that opens no
// heredoc, and as a heredoc where an operand must stand and the name is an
// ordinary one.
func (reader *rubyReader) scanShift(nesting int) string {
	if c := reader.next(2); isSpaceByte(c) || strings.IndexByte("=([:@$", c) >= 0 {
		reader.at += 2
		return ""
	}
	rest := reader.text[reader.at:]
	match := plainHeredoc.FindStringSubmatch(rest)
	if match == nil || nesting > 0 || !reader.beforeOperand() || isNameByte(reader.next(len(match[0]))) {
		return "shift that may open a heredoc"
	}
	reader.at += len(match[0])
	reader.pending = append(reader.pending, openHeredoc{id: match[2] + match[3] + match[4], indented: match[1] != "", raw: match[3] != ""})
	return ""
}

// scanHeredocs reads the bodies of the pending heredocs, which start at the
// current line. An interpolation or an escape that leaves its line is not
// followed, since it hides which line ends the body.
func (reader *rubyReader) scanHeredocs(nesting int) string {
	if nesting > 0 {
		return "heredoc interpolation over a line end"
	}
	pending := reader.pending
	reader.pending = nil
	for _, heredoc := range pending {
		for closed := false; !closed; {
			if reader.at >= len(reader.text) {
				return "unterminated heredoc"
			}
			end := len(reader.text)
			if length := strings.IndexByte(reader.text[reader.at:], '\n'); length >= 0 {
				end = reader.at + length
			}
			line := strings.TrimSuffix(reader.text[reader.at:end], "\r")
			if heredoc.indented {
				line = strings.TrimLeft(line, " \t")
			}
			closed = line == heredoc.id
			if !closed && strings.TrimSpace(line) == heredoc.id {
				return "heredoc end with a space"
			}
			for !closed && !heredoc.raw && reader.at < end {
				switch c := reader.text[reader.at]; {
				case c == '\\' && takesNextByte(reader.next(1)):
					return "control escape"
				case reader.showsSpecialVariable():
					return "special variable in a literal"
				case c == '\\':
					if reader.at += 2; reader.at > end || reader.text[reader.at-1] == '\r' {
						return "heredoc line that runs on"
					}
				case c == '#' && reader.next(1) == '{':
					if problem := reader.scanInterpolation(nesting); problem != "" {
						return problem
					}
					if reader.at > end {
						return "heredoc interpolation over a line end"
					}
				default:
					reader.at++
				}
			}
			reader.at = min(end+1, len(reader.text))
		}
	}
	reader.floor = reader.at
	return ""
}

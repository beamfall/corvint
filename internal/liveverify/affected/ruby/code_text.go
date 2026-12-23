package ruby

import (
	"regexp"
	"strings"
)

// textRunner finds a call that can run a string as Ruby code. A file that has
// one keeps the text of its literals (AFP-V0-118).
var textRunner = regexp.MustCompile(`\b(?:eval|class_eval|module_eval|instance_eval|ERB|Erubi|InstructionSequence|TOPLEVEL_BINDING)\b`)

// settingNames are the literals that name load configuration themselves, as
// in `config.send("autoload_paths")`: a literal that is exactly one of them
// stays code (AFP-V0-118).
var settingNames = map[string]bool{"autoload_paths": true, "$LOAD_PATH": true, "$:": true}

// loadText is one Ruby file with the text Ruby cannot run blanked, byte for
// byte: code without comments and literal text, plain without comments only.
type loadText struct{ code, plain string }

// readLoadText blanks the comments, `=begin` blocks, `__END__` data, string,
// symbol, regex and percent literals and heredoc bodies of body, keeping every
// offset and line end (AFP-V0-117). It fails toward keeping text (AFP-V0-118):
// interpolated code, the text of a shell command and of a quoted literal that
// spans lines stay, a file that can run a string keeps all its literals, and a
// file the scanner cannot follow keeps everything.
func readLoadText(body string) loadText {
	scanner := &literalScanner{body: body, code: []byte(body), plain: []byte(body)}
	if !scanner.scanCode(0) {
		return loadText{code: body, plain: body}
	}
	if textRunner.Match(scanner.code) {
		return loadText{code: string(scanner.plain), plain: string(scanner.plain)}
	}
	return loadText{code: string(scanner.code), plain: string(scanner.plain)}
}

type literalScanner struct {
	body        string
	at          int
	code, plain []byte
	pending     []openHeredoc
}

type openHeredoc struct {
	id string
	// indented allows spaces before the terminator; raw has no interpolation;
	// command is run by a shell, so its text stays.
	indented, raw, command bool
}

func blankText(text []byte, start, end int) {
	for index := start; index < end; index++ {
		if text[index] != '\n' && text[index] != '\r' {
			text[index] = ' '
		}
	}
}

func (scanner *literalScanner) blankComment(end int) {
	blankText(scanner.code, scanner.at, end)
	blankText(scanner.plain, scanner.at, end)
	scanner.at = end
}

func (scanner *literalScanner) lineEnd(from int) int {
	if cut := strings.IndexByte(scanner.body[from:], '\n'); cut >= 0 {
		return from + cut
	}
	return len(scanner.body)
}

func (scanner *literalScanner) byteAt(index int) byte {
	if index < 0 || index >= len(scanner.body) {
		return '\n'
	}
	return scanner.body[index]
}

// before returns the last byte before the scan position that is no space, its
// index, and whether space separates the two. A line start reads as '\n'.
func (scanner *literalScanner) before() (byte, int, bool) {
	index := scanner.at - 1
	for index >= 0 && (scanner.body[index] == ' ' || scanner.body[index] == '\t') {
		index--
	}
	return scanner.byteAt(index), index, index != scanner.at-1
}

// position is what a `/`, `%`, `?` or backquote means where it stands.
type position int

const (
	operandPosition  position = iota // a literal starts here
	operatorPosition                 // it follows a value
	commandPosition                  // `name /x`: Ruby itself needs the name's meaning
	namePosition                     // it is a method or symbol name
)

func (scanner *literalScanner) position() position {
	previous, index, spaced := scanner.before()
	switch {
	case previous == '.' && !spaced && scanner.byteAt(index-1) != '.':
		return namePosition
	case previous == ':' && !spaced && scanner.byteAt(index-1) != ':' && strings.IndexByte(" \t\r\n),]};", scanner.byteAt(scanner.at+1)) >= 0:
		return namePosition
	case strings.IndexByte(")]}\"'`", previous) >= 0:
		return operatorPosition
	case (previous == '?' || previous == '!') && isWordByte(scanner.byteAt(index-1)), isWordByte(previous), previous >= 0x80:
		start := index
		for start > 0 && (isWordByte(scanner.body[start-1]) || scanner.body[start-1] >= 0x80) {
			start--
		}
		word := scanner.body[start : index+1]
		qualified := strings.IndexByte(".@$", scanner.byteAt(start-1)) >= 0
		switch {
		case qualified && scanner.byteAt(start-1) != '.':
			return operatorPosition
		case word == "def" && !qualified:
			return namePosition
		case !qualified && (regexOperandKeywords[word] || openerKeywords[word]):
			return operandPosition
		case spaced && (word[0] < '0' || word[0] > '9') && strings.IndexByte(" \t\r\n=", scanner.byteAt(scanner.at+1)) < 0:
			return commandPosition
		}
		return operatorPosition
	}
	return operandPosition
}

// scanCode reads code from the scan position: a whole file at nesting 0, or
// the code of one interpolation up to its closing brace. It reports false for
// text it cannot follow.
func (scanner *literalScanner) scanCode(nesting int) bool {
	if nesting > 16 {
		return false
	}
	braces := 0
	for scanner.at < len(scanner.body) {
		if nesting == 0 && scanner.byteAt(scanner.at-1) == '\n' && scanner.skipBlock() {
			continue
		}
		switch current := scanner.body[scanner.at]; current {
		case '\n':
			scanner.at++
			if len(scanner.pending) != 0 && (nesting != 0 || !scanner.scanHeredocs()) {
				return false
			}
		case '#':
			scanner.blankComment(scanner.lineEnd(scanner.at))
		case '{':
			braces++
			scanner.at++
		case '}':
			if braces == 0 && nesting != 0 {
				return true
			}
			braces--
			scanner.at++
		case '$':
			// `$'`, `$"`, `$/` and the like are variables.
			scanner.at++
			if next := scanner.byteAt(scanner.at); next != '\n' && !isWordByte(next) {
				scanner.at++
			}
		case '\\':
			scanner.at++
			if scanner.byteAt(scanner.at) != '\n' {
				scanner.at++
			}
		case '\'', '"':
			if !scanner.scanLiteral(current, current, scanner.at+1, current == '"', false, nesting) {
				return false
			}
		case '`', '/', '%', '?':
			if !scanner.scanAmbiguous(current, nesting) {
				return false
			}
		case '<':
			if !scanner.openHeredoc() {
				return false
			}
		default:
			scanner.at++
		}
	}
	return nesting == 0 && len(scanner.pending) == 0
}

// skipBlock passes a `=begin` comment or the data after `__END__` that starts
// on this line.
func (scanner *literalScanner) skipBlock() bool {
	end := scanner.lineEnd(scanner.at)
	line := strings.TrimRight(scanner.body[scanner.at:end], "\r")
	if line == "__END__" {
		scanner.blankComment(len(scanner.body))
		return true
	}
	if !blockMarker(line, "=begin") {
		return false
	}
	for end < len(scanner.body) {
		start := end + 1
		end = scanner.lineEnd(start)
		if blockMarker(scanner.body[start:end], "=end") {
			break
		}
	}
	scanner.blankComment(end)
	return true
}

func blockMarker(line, marker string) bool {
	rest, ok := strings.CutPrefix(line, marker)
	return ok && (rest == "" || strings.IndexByte(" \t\r", rest[0]) >= 0)
}

// scanAmbiguous reads a byte that opens a literal in some positions and is an
// operator or a name in others.
func (scanner *literalScanner) scanAmbiguous(current byte, nesting int) bool {
	where := scanner.position()
	if where == namePosition {
		scanner.at++
		return true
	}
	next := scanner.byteAt(scanner.at + 1)
	switch current {
	case '`':
		return scanner.scanLiteral('`', '`', scanner.at+1, true, true, nesting)
	case '?':
		after := scanner.byteAt(scanner.at + 2)
		quote := strings.IndexByte("'\"`#/%", next) >= 0
		switch {
		case where == operandPosition && next == '\\':
			scanner.at += 3
		case where == operandPosition && next != '\n':
			scanner.at += 2
		case where == commandPosition && quote && !isWordByte(after):
			return false // `name ?"` is a character or a ternary
		default:
			scanner.at++
		}
		return true
	case '/':
		if where == operandPosition {
			return scanner.scanLiteral('/', '/', scanner.at+1, true, false, nesting)
		}
		// Read as a division, `name /x/` hides nothing unless its text would
		// open a literal or a comment.
		if where == commandPosition {
			rest := scanner.body[scanner.at+1 : scanner.lineEnd(scanner.at)]
			if cut := strings.LastIndexByte(rest, '/'); cut >= 0 && strings.ContainsAny(rest[:cut], "'\"`#%?<{}") {
				return false
			}
		}
		scanner.at++
		return true
	}
	if where == operatorPosition || next == '=' && where != operandPosition {
		scanner.at++
		return true
	}
	open, closing, delimiter, ok := rubyPercentLiteral([]byte(scanner.body), scanner.at)
	if !ok {
		scanner.at++
		return true
	}
	kind := scanner.body[scanner.at+1]
	return scanner.scanLiteral(open, closing, delimiter+1, strings.IndexByte("qwis", kind) < 0, kind == 'x', nesting)
}

// scanLiteral reads one literal whose text starts at from, and blanks that
// text unless it can be code (AFP-V0-118).
func (scanner *literalScanner) scanLiteral(open, closing byte, from int, interpolates, command bool, nesting int) bool {
	spans, end, ok := scanner.literalSpans(open, closing, from, len(scanner.body), interpolates, nesting)
	if !ok {
		return false
	}
	text := scanner.body[from:end]
	quoted := open == '\'' || open == '"'
	if !command && !settingNames[text] && !(quoted && strings.Contains(text, "\n")) {
		for _, span := range spans {
			blankText(scanner.code, span[0], span[1])
		}
	}
	scanner.at = end + 1
	return true
}

// literalSpans lists the text of a literal from start to its closing byte or,
// when closing is 0, to limit, without its interpolated code, which it scans.
func (scanner *literalScanner) literalSpans(open, closing byte, start, limit int, interpolates bool, nesting int) (spans [][2]int, end int, ok bool) {
	depth := 0
	for index := start; index < limit; index++ {
		current := scanner.body[index]
		switch {
		case current == '\\':
			index++
		case closing != 0 && current == closing && depth == 0:
			return append(spans, [2]int{start, index}), index, true
		case closing != 0 && current == closing:
			depth--
		case closing != 0 && current == open:
			depth++
		case current == '\n' && closing != 0 && len(scanner.pending) != 0:
			return nil, 0, false
		case current == '#' && interpolates && scanner.byteAt(index+1) == '{':
			spans = append(spans, [2]int{start, index})
			scanner.at = index + 2
			if !scanner.scanCode(nesting+1) || scanner.at >= limit {
				return nil, 0, false
			}
			index, start = scanner.at, scanner.at+1
		}
	}
	return append(spans, [2]int{start, limit}), limit, closing == 0
}

// openHeredoc notes a heredoc the line opens here. A `<<` with no terminator
// line below is a shift; one that has such a line but does not clearly open a
// heredoc cannot be followed.
func (scanner *literalScanner) openHeredoc() bool {
	start := scanner.at
	match := heredocOpener.FindStringSubmatchIndex(scanner.body[start:scanner.lineEnd(start)])
	if match == nil || match[0] != 0 {
		scanner.at++
		for scanner.byteAt(scanner.at) == '<' {
			scanner.at++
		}
		return true
	}
	doc := openHeredoc{indented: match[2] != match[3], raw: match[6] >= 0, command: match[8] >= 0}
	for group := 4; group < len(match); group += 2 {
		if match[group] >= 0 {
			doc.id = scanner.body[start+match[group] : start+match[group+1]]
		}
	}
	scanner.at = start + match[1]
	if _, _, found := scanner.terminator(doc, scanner.lineEnd(start)+1); !found {
		return true
	}
	previous := scanner.byteAt(start - 1)
	if isWordByte(previous) || strings.IndexByte(")]}", previous) >= 0 || match[10] >= 0 && scanner.body[start+2] != '~' && strings.ToUpper(doc.id) != doc.id {
		return false
	}
	scanner.pending = append(scanner.pending, doc)
	return true
}

// terminator finds the line that ends doc at or below the line start from.
func (scanner *literalScanner) terminator(doc openHeredoc, from int) (start, end int, found bool) {
	for from < len(scanner.body) {
		end = scanner.lineEnd(from)
		line := strings.TrimRight(scanner.body[from:end], "\r")
		if doc.indented {
			line = strings.TrimLeft(line, " \t")
		}
		if line == doc.id {
			return from, end, true
		}
		from = end + 1
	}
	return 0, 0, false
}

// scanHeredocs reads the bodies of the heredocs the line above opened.
func (scanner *literalScanner) scanHeredocs() bool {
	docs := scanner.pending
	scanner.pending = nil
	for _, doc := range docs {
		start, end, found := scanner.terminator(doc, scanner.at)
		if !found {
			return false
		}
		spans, _, ok := scanner.literalSpans(0, 0, scanner.at, start, !doc.raw, 0)
		if !ok || len(scanner.pending) != 0 {
			return false
		}
		if !doc.command {
			for _, span := range append(spans, [2]int{start, end}) {
				blankText(scanner.code, span[0], span[1])
			}
		}
		scanner.at = min(end+1, len(scanner.body))
	}
	return true
}

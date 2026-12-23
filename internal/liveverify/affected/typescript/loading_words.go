// SPDX-License-Identifier: Apache-2.0

package typescript

import (
	"path"
	"slices"
	"strings"
	"unicode/utf8"
)

// loadingWords reads each use of a word that can load a module and that the import scan does not
// follow, for the module's open imports only: it adds no edge and selects nothing. A use is a load
// of the specifier it names, or else of anything, unless it is one of the harmless forms listed
// here (AFL-V1-007).
type loadingWords struct {
	// text is the module less its comments; code is text less the contents of its strings, templates
	// and regular expressions, at the same offsets.
	text, code string
	loads      *openLoads
}

// harmlessMeta are the members of import.meta that load no module of the repository. resolve gives
// only a path. glob is not one: metaGlobAt reads the calls the import scan follows.
var harmlessMeta = strings.Fields(`url env hot dirname filename main resolve vitest client server dev browser
	webpack webpackHot prerender test`)

// harmlessRequire are the members of require that load no module.
var harmlessRequire = strings.Fields("main cache extensions paths resolve")

// operatorWords join an expression to the word beside them: any other word there makes prose, as
// in the text of a JSX element, or a declaration.
var operatorWords = strings.Fields(`return await void delete new in of instanceof case default yield throw else
	do typeof as satisfies extends`)

// readLoadingWords adds what the import scan does not follow in body, whose comment-stripped text
// is clean.
func readLoadingWords(body, clean string, loads *openLoads) {
	if !strings.Contains(clean, "import") && !strings.Contains(clean, "equire") && !strings.Contains(clean, "export") {
		return
	}
	words := loadingWords{text: clean, loads: loads}
	words.mask(strings.Contains(clean, "</") || strings.Contains(clean, "/>"))
	words.links(body)
	for index := 0; index < len(words.code); {
		if !isIdentifier(words.code[index]) {
			index++
			continue
		}
		end := words.wordEnd(index)
		switch words.code[index:end] {
		case "import":
			words.importWord(index, end)
		case "export":
			if !words.member(index) {
				words.clause(end)
			}
		case "require":
			words.requireWord(index, end)
		case "createRequire":
			words.createRequire(index, end)
		case "requireActual", "requireMock", "importActual", "importMock", "unstable_importActual":
			words.call(end)
		}
		index = end
	}
}

// mask sets code. With markup set, a quote that starts no string there, as an apostrophe in JSX
// text does, may hide code up to the next one.
func (w *loadingWords) mask(markup bool) {
	text, code := w.text, []byte(w.text)
	source := []byte(w.text)
	blank := func(start, end int) {
		for index := start; index < min(end, len(code)); index++ {
			if code[index] != '\n' {
				code[index] = ' '
			}
		}
	}
	// braces holds the open braces of each template substitution the walk is in.
	var braces []int
	template := func(start int) int {
		end, opened := templateChunkEnd(text, start)
		blank(start, end-1)
		if opened {
			braces = append(braces, 0)
		}
		return end
	}
	for index := 0; index < len(text); {
		top := len(braces) - 1
		switch character := text[index]; {
		case character == '\'' || character == '"':
			end := quotedEnd(text, index)
			if markup && loadingWord.MatchString(text[index:min(end, len(text))]) && !jsxQuoteStartsLiteral(source, index) {
				w.loads.computed = true
			}
			blank(index+1, end-1)
			index = end
		case character == '`':
			index = template(index + 1)
		case character == '}' && top >= 0 && braces[top] == 0:
			braces = braces[:top]
			index = template(index + 1)
		case character == '/':
			end, regex := regexEnd(text, index)
			if !regex {
				end = index + 1
			}
			blank(index+1, end)
			index = end
		default:
			if top >= 0 && character == '{' {
				braces[top]++
			} else if top >= 0 && character == '}' {
				braces[top]--
			}
			index++
		}
	}
	w.code = string(code)
}

// links marks loading after a `://` whose slashes were read as a comment, as those of a URL in JSX
// text are.
func (w *loadingWords) links(body string) {
	for at := 0; ; {
		found := strings.Index(body[at:], "://")
		if found < 0 {
			return
		}
		at += found + len("://")
		line, _, _ := strings.Cut(body[at:], "\n")
		if w.text[at-1] != '/' && loadingWord.MatchString(line) {
			w.loads.computed = true
		}
	}
}

func (w *loadingWords) wordEnd(index int) int {
	for index < len(w.code) && isIdentifier(w.code[index]) {
		index++
	}
	return index
}

// space returns the offset of the first byte from index on that is no ECMAScript space.
func (w *loadingWords) space(index int) int {
	for index < len(w.code) {
		character, width := utf8.DecodeRuneInString(w.code[index:])
		if !importSpace(character) {
			break
		}
		index += width
	}
	return index
}

// at is the byte at index, or 0 outside the text.
func (w *loadingWords) at(index int) byte {
	if index < 0 || index >= len(w.code) {
		return 0
	}
	return w.code[index]
}

// before returns the offset of the last byte before index that is no space, or -1.
func (w *loadingWords) before(index int) int {
	return len(strings.TrimRightFunc(w.code[:index], importSpace)) - 1
}

// wordBefore returns the word that ends at offset last, or "".
func (w *loadingWords) wordBefore(last int) string {
	start := last + 1
	for start > 0 && isIdentifier(w.code[start-1]) {
		start--
	}
	return w.code[start : last+1]
}

// member reports that the word at index is a member of an object rather than a name of its own.
func (w *loadingWords) member(index int) bool {
	previous := w.before(index)
	return w.at(previous) == '#' || memberAccess(w.code, previous+1)
}

// call reads the call that follows a callee ending at end, and takes the callee as computed
// loading when it is not called there.
func (w *loadingWords) call(end int) {
	at := w.space(end)
	if strings.HasPrefix(w.code[at:], "?.") {
		at = w.space(at + 2)
	}
	if w.at(at) == '<' {
		if closing := matchingClose(w.code, at, '<', '>'); closing >= 0 {
			at = w.space(closing + 1)
		}
	}
	var args []string
	if w.at(at) == '(' {
		args, _ = callArguments(w.text, at)
	}
	w.loads.argument(args)
}

// scanned reports that the import scan reads the call at next of a word that ends at end.
func (w *loadingWords) scanned(end, next int) bool {
	return w.at(next) == '(' && skipSpace(w.code, end) == next
}

// assigned reports an `=` at index that gives the name before it a value.
func (w *loadingWords) assigned(index int) bool {
	return w.at(index) == '=' && w.at(index+1) != '=' && w.at(index+1) != '>'
}

func (w *loadingWords) importWord(start, end int) {
	next := w.space(end)
	switch {
	case w.member(start):
		if !w.assigned(next) {
			w.call(end)
		}
	case w.at(next) == '(':
		if !w.scanned(end, next) {
			w.call(end)
		}
	case w.at(next) == '.':
		name := w.space(next + 1)
		after := w.wordEnd(name)
		if w.code[name:after] == "meta" {
			w.meta(start, after)
		} else {
			// import.defer() and import.source() load as import() does.
			w.call(after)
		}
	default:
		w.clause(end)
	}
}

// meta reads the use of an import.meta that starts at start and ends at end.
func (w *loadingWords) meta(start, end int) {
	if w.wordBefore(w.before(start)) == "typeof" {
		return
	}
	next := w.space(end)
	direct := w.at(next) == '.'
	if word := w.code[next:w.wordEnd(next)]; word == "as" || word == "satisfies" {
		// (import.meta as Typed).env
		for depth := 0; next < len(w.code) && depth >= 0; next++ {
			if strings.IndexByte("([{", w.code[next]) >= 0 {
				depth++
			} else if strings.IndexByte(")]}", w.code[next]) >= 0 {
				depth--
			}
		}
		next = w.space(next)
	}
	if strings.HasPrefix(w.code[next:], "?.") {
		next++
	}
	if w.at(next) == '.' {
		name := w.space(next + 1)
		if slices.Contains(harmlessMeta, w.code[name:w.wordEnd(name)]) {
			return
		}
		if _, glob := metaGlobAt(w.code, start); glob && direct {
			return
		}
	}
	w.loads.computed = true
}

// clause reads what follows an `import` or `export` that ends at end. Text that no import or
// re-export can hold, as in a declaration, a key or prose, loads nothing.
func (w *loadingWords) clause(end int) {
	last, braces := "import", false
	if w.wordBefore(end-1) == "export" {
		last = ""
	}
	// `import defer * as name from` holds the most words.
	for words := 0; words < 8; {
		at := w.space(end)
		switch character := w.at(at); {
		case character == '\'' || character == '"':
			if last == "import" || last == "from" {
				w.loads.argument([]string{w.text[at:min(quotedEnd(w.text, at), len(w.text))]})
			}
			return
		case character == '*' || character == ',':
			last, end = "", at+1
		case character == '{' && !braces:
			closing := matchingClose(w.code, at, '{', '}')
			if closing < 0 {
				return
			}
			last, end, braces = "", closing+1, true
		case isIdentifier(character) || character == '\\' || character >= utf8.RuneSelf:
			end = at
			for end < len(w.code) && (isIdentifier(w.code[end]) || w.code[end] == '\\' || w.code[end] >= utf8.RuneSelf) && w.space(end) == end {
				end++
			}
			last = w.code[at:end]
			if braces && last != "from" {
				return
			}
			words++
		default:
			return
		}
	}
}

func (w *loadingWords) requireWord(start, end int) {
	previous, next := w.before(start), w.space(end)
	if w.member(start) {
		if !w.assigned(next) {
			w.call(end)
		}
		return
	}
	before, after := w.wordBefore(previous), w.code[next:w.wordEnd(next)]
	declared := slices.Contains([]string{"typeof", "const", "let", "var", "function"}, before)
	prose := func(word, between string) bool {
		return word != "" && !strings.Contains(between, "\n") && !slices.Contains(operatorWords, word)
	}
	if w.scanned(end, next) || declared || w.assigned(next) || strings.HasPrefix(w.code[next:], "=>") ||
		w.key(previous, start, next) || prose(before, w.code[previous+1:start]) || prose(after, w.code[end:next]) {
		return
	}
	member := next
	if strings.HasPrefix(w.code[member:], "?.") {
		member++
	}
	if w.at(member) == '.' {
		name := w.space(member + 1)
		if slices.Contains(harmlessRequire, w.code[name:w.wordEnd(name)]) {
			return
		}
		if _, context := memberCallAt(w.code, start, "require", "context"); context {
			return
		}
	}
	w.call(end)
}

// key reports that the word from start to next is a key or a typed name: a colon follows it, and
// it begins a member, a parameter or a line.
func (w *loadingWords) key(previous, start, next int) bool {
	if w.at(next) == '?' {
		next = w.space(next + 1)
	}
	return w.at(next) == ':' && (previous < 0 || strings.IndexByte("{,(;", w.code[previous]) >= 0 ||
		strings.IndexByte("?:&|", w.code[previous]) < 0 && strings.Contains(w.code[previous+1:start], "\n"))
}

// createRequire reads a use of Node's createRequire. The import scan follows the require it makes
// only under that name, and resolves it as the module's own.
func (w *loadingWords) createRequire(start, end int) {
	previous, next := w.before(start), w.space(end)
	if strings.IndexByte(",}", w.at(next)) >= 0 && w.named(previous) {
		return
	}
	args, closing := []string(nil), -1
	if w.at(next) == '(' {
		args, _ = callArguments(w.text, next)
		closing = matchingClose(w.code, next, '(', ')')
	}
	if closing < 0 || len(args) != 1 || !slices.Contains([]string{"import.meta.url", "import.meta.filename", "__filename"}, args[0]) {
		w.loads.computed = true
		return
	}
	after := w.space(closing + 1)
	if w.at(after) == '(' || strings.HasPrefix(w.code[after:], "?.(") {
		w.call(closing + 1)
		return
	}
	if w.at(after) == '.' {
		name := w.space(after + 1)
		if slices.Contains(harmlessRequire, w.code[name:w.wordEnd(name)]) {
			return
		}
	}
	if w.at(previous) == '.' {
		previous = w.before(previous)
		if owner := w.wordBefore(previous); strings.EqualFold(owner, "module") {
			previous = w.before(previous + 1 - len(owner))
		}
	}
	if !w.assigned(previous) || w.wordBefore(w.before(previous)) != "require" {
		w.loads.computed = true
	}
}

// named reports that the byte at index opens or separates the names of a brace list.
func (w *loadingWords) named(index int) bool {
	for depth := 0; index >= 0; index-- {
		switch character := w.code[index]; {
		case strings.IndexByte(")]}", character) >= 0:
			depth++
		case strings.IndexByte("([{", character) >= 0:
			if depth == 0 {
				return character == '{'
			}
			depth--
		case depth == 0 && character == ';':
			return false
		}
	}
	return false
}

// argument reads the first argument of a loading call, or the specifier of an import.
func (loads *openLoads) argument(args []string) {
	if len(args) != 0 {
		if specifier, literal := stringLiteral(args[0]); literal {
			loads.specifiers = append(loads.specifiers, specifier)
			return
		}
		if pattern, ok := templatePattern(args[0]); ok {
			loads.patterns = append(loads.patterns, pattern)
			return
		}
	}
	loads.computed = true
}

// memberAccess reports a `.` that ends body[:index] and belongs to no spread `...`.
func memberAccess(body string, index int) bool {
	return index > 0 && body[index-1] == '.' && !spreadBefore(body, index)
}

// spreadBefore reports a `...` directly before index.
func spreadBefore(body string, index int) bool {
	return strings.HasSuffix(body[:index], "...")
}

// localDependency reports that a manifest around importer gives name a path outside the package
// protocols, as npm reads "./packages/ui": source, wherever it lies.
func (o *openImports) localDependency(importer, name string) bool {
	for _, scope := range o.scopes {
		if inside(importer, scope.directory) && o.localPaths[path.Join(scope.directory, "package.json")][name] {
			return true
		}
	}
	return false
}

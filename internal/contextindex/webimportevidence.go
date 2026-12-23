package contextindex

import "strings"

// WebImportStatements locates the import evidence of a JavaScript or
// TypeScript source (DCP-V1-863, DCP-V1-864, proposed). lines maps each
// specifier the index records to the line that holds its quoted text, which in
// a multi-line statement is the `from` line, in the first statement that
// carries it. The lexer places it, so a comment, a string or a longer
// specifier that contains the same text is never the evidence.
//
// unread counts the calls that import a module the index records no specifier
// for: each `require(` or `module.require(` call, each `import(` call whose
// argument is not one whole literal, and each `import(` call the index does not
// visit, as in a template substitution. A computed argument that starts with a
// literal, `import("./a/" + name)`, names no module, so its literal has no line
// even though the index records it.
func WebImportStatements(text string) (lines map[string]int, unread int) {
	type visited struct {
		specifier string
		offset    int
	}
	var visits []visited
	calls := &webCallReader{text: text, frame: &webCallFrame{}, arguments: map[int]bool{}}
	walkWebStatements(&webLexer{text: text, calls: calls}, func(specifier string, _ bool, offset int) {
		visits = append(visits, visited{specifier, offset})
	})
	calls.finish()
	lines, unread = map[string]int{}, calls.unread
	line, last := 1, 0
	for _, visit := range visits {
		line += strings.Count(text[last:visit.offset], "\n")
		last = visit.offset
		whole, argument := calls.arguments[visit.offset]
		delete(calls.arguments, visit.offset)
		if argument && !whole {
			continue
		}
		if _, seen := lines[visit.specifier]; !seen {
			lines[visit.specifier] = line
		}
	}
	for _, whole := range calls.arguments {
		if whole {
			unread++
		}
	}
	return lines, unread
}

// webCallReader finds the `require(` and `import(` calls among the tokens a lexer yields, those of
// template substitutions included, in one pass.
type webCallReader struct {
	text  string
	frame *webCallFrame
	// arguments maps the offset of each quoted first `import(` argument to whether it is one whole
	// literal of a real call.
	arguments map[int]bool
	// unread counts the other real calls.
	unread int
}

// webCallFrame is the state of one token sequence: the source, or one substitution body.
type webCallFrame struct {
	// window holds the last tokens, oldest first.
	window [5]webToken
	open   []webCall
	// closed is the call whose `)`, at closedAt, was the last token; what follows it tells a call
	// from a declaration.
	closed   *webCall
	closedAt int
}

// webCall is an open parenthesis. keyword is the `require` or `import` before it, empty for any
// other; imports is false when that word is a member of something else.
type webCall struct {
	keyword string
	imports bool
	// member is whether the keyword stands where a class or interface member may be declared.
	member bool
	// heritage is whether the call is a class's `extends` value, which the class body follows.
	heritage bool
	// quoted is the offset of a quoted first argument, or -1; whole is whether it is all of it.
	quoted   int
	whole    bool
	argument webCallArgument
}

// webCallArgument is how much of a call's first argument was read.
type webCallArgument int

const (
	webCallOpened webCallArgument = iota
	webCallQuoted
	webCallRead
)

// nest starts the frame of a substitution body and returns the function that ends it.
func (reader *webCallReader) nest() func() {
	outer := reader.frame
	reader.frame = &webCallFrame{}
	return func() {
		reader.finish()
		reader.frame = outer
	}
}

// finish settles the calls the current frame ended inside or directly after.
func (reader *webCallReader) finish() {
	reader.settle(webToken{}, len(reader.text))
	for _, call := range reader.frame.open {
		if call.keyword != "" {
			reader.record(call)
		}
	}
	reader.frame.open = nil
}

func (reader *webCallReader) read(token webToken, offset int) {
	frame := reader.frame
	reader.settle(token, offset)
	if last := len(frame.open) - 1; last >= 0 {
		frame.open[last].argue(token, offset)
	}
	switch {
	case webIsPunct(token, "("):
		frame.open = append(frame.open, frame.opened())
	case webIsPunct(token, ")") && len(frame.open) > 0:
		last := len(frame.open) - 1
		if closed := frame.open[last]; closed.keyword != "" {
			frame.closed, frame.closedAt = &closed, offset
		}
		frame.open = frame.open[:last]
	}
	copy(frame.window[:], frame.window[1:])
	frame.window[len(frame.window)-1] = token
}

// argue reads the token after an open parenthesis, and the one after that when the first is quoted.
func (call *webCall) argue(token webToken, offset int) {
	switch call.argument {
	case webCallOpened:
		call.argument = webCallRead
		if quotedSpecifier(token) != "" {
			call.argument, call.quoted = webCallQuoted, offset
		}
	case webCallQuoted:
		call.argument = webCallRead
		call.whole = webIsPunct(token, ")") || webIsPunct(token, ",")
	}
}

// settle decides the call whose `)` was the last token. Without a quoted argument, a body that opens
// on the same line makes it a method, `require(id) {`, and so does a type where a member may be
// declared, `require(id): string`; neither imports anything.
func (reader *webCallReader) settle(token webToken, offset int) {
	call := reader.frame.closed
	if call == nil {
		return
	}
	reader.frame.closed = nil
	body := !call.heritage && webIsPunct(token, "{") && !strings.Contains(reader.text[reader.frame.closedAt:offset], "\n")
	if call.quoted < 0 && (body || call.member && webIsPunct(token, ":")) {
		return
	}
	reader.record(*call)
}

func (reader *webCallReader) record(call webCall) {
	if call.keyword == "import" && call.quoted >= 0 {
		reader.arguments[call.quoted] = call.imports && call.whole
	}
	if call.imports && (call.keyword == "require" || !call.whole) {
		reader.unread++
	}
}

// opened is the parenthesis that follows the window. `module.require` is `require`, and a spread
// `...require` is no member access.
func (frame *webCallFrame) opened() webCall {
	call := webCall{quoted: -1}
	name, before := frame.window[4], frame.window[3]
	if !webIsWord(name, "require") && !webIsWord(name, "import") {
		return call
	}
	call.keyword, call.member = name.text, webStartsMember(before)
	call.imports = !webIsPunct(before, "#") && !webIsWord(before, "function")
	if webIsPunct(before, ".") {
		spread := webIsPunct(frame.window[2], ".") && webIsPunct(frame.window[1], ".")
		module := name.text == "require" && webIsWord(frame.window[2], "module") && !webIsPunct(frame.window[1], ".") && !webIsPunct(frame.window[1], "#")
		call.imports = spread || module
		before = frame.window[1]
	}
	call.heritage = webIsWord(before, "extends")
	return call
}

// webStartsMember reports whether a class or interface member's name may follow the token.
func webStartsMember(token webToken) bool {
	if token.kind == webWord {
		return webMemberModifiers[token.text]
	}
	return token.kind == webPunct && (token.text == "" || token.text == "{" || token.text == "}" || token.text == ";")
}

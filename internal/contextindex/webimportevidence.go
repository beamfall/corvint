package contextindex

import "strings"

// WebImportStatements locates the import evidence of a JavaScript or
// TypeScript source (DCP-V1-863, DCP-V1-864, proposed). lines maps each
// specifier the index records to the line that holds its quoted text, which in
// a multi-line statement is the `from` line, in the first statement that
// carries it. The lexer places it, so a comment, a string or a longer
// specifier that contains the same text is never the evidence.
//
// unrecorded counts the calls that import a module no specifier names: each
// `require(` call, a form the index does not read, and each `import(` call
// whose argument is not one whole literal. A computed argument that starts with
// a literal, `import("./a/" + name)`, names no module, so its literal has no
// line even though the index records it.
func WebImportStatements(text string) (lines map[string]int, unrecorded int) {
	unrecorded, computed := webUnrecordedImports(text)
	lines = map[string]int{}
	line, last := 1, 0
	walkWebImports(text, func(specifier string, _ bool, offset int) {
		line += strings.Count(text[last:offset], "\n")
		last = offset
		if _, seen := lines[specifier]; !seen && !computed[offset] {
			lines[specifier] = line
		}
	})
	return lines, unrecorded
}

// webUnrecordedImports counts the calls WebImportStatements reports as
// unrecorded and gives the offset of each computed `import(` argument.
func webUnrecordedImports(text string) (int, map[int]bool) {
	lexer := &webLexer{text: text}
	count, computed := 0, map[int]bool{}
	punct := func(token webToken, texts ...string) bool {
		if token.kind != webPunct {
			return false
		}
		for _, want := range texts {
			if token.text == want {
				return true
			}
		}
		return false
	}
	// The four tokens before the current one, oldest first.
	var window [4]webToken
	argument := 0
	for {
		token, ok := lexer.next()
		before, word, open, first := window[0], window[1], window[2], window[3]
		if word.kind == webWord && word.text == "import" && !punct(before, ".") && punct(open, "(") &&
			(quotedSpecifier(first) == "" || !ok || !punct(token, ")", ",")) {
			count++
			computed[argument] = true
		}
		if !ok {
			return count, computed
		}
		if punct(token, "(") && first.kind == webWord && first.text == "require" && !punct(open, ".") && !(open.kind == webWord && open.text == "function") {
			count++
		}
		window = [4]webToken{word, open, first, token}
		argument = lexer.start
	}
}

// SPDX-License-Identifier: Apache-2.0
package typescript

import (
	"errors"
	"path"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// declaredModule matches a triple-slash reference or AMD dependency, or a `declare module 'name'`
// augmentation with or without a comment before the name, which name a module the import scan does
// not report.
var declaredModule = regexp.MustCompile(`(?i)<(?:reference|amd-dependency)\b|\bmodule\s*(?:['"]|/[/*])`)

// importFreeDeclaration reports a `.d.mts` or `.d.cts` declaration file that names no module at
// all (AFP-V0-902). TJAA-V0-001 leaves `.mts` and `.cts` sources unowned because one may import
// an owned module with no edge recording it; a declaration file whose scan completes and finds no
// import, re-export, reference directive, module augmentation, computed load, glob or mock names
// no module in any of those forms. The file stays unowned, so a change to it is still an unowned
// dirty path.
func importFreeDeclaration(root *affected.Source, relative string) bool {
	lower := strings.ToLower(relative)
	if !strings.HasSuffix(lower, ".d.mts") && !strings.HasSuffix(lower, ".d.cts") {
		return false
	}
	body, err := root.Read(relative)
	if err != nil || !utf8.Valid(body) || declaredModule.Match(body) {
		return false
	}
	scan := scanImportSites(relative, string(body))
	return scan.err == nil && scan.dynamic < 0 && scan.unresolved < 0 &&
		len(scan.refs) == 0 && len(scan.mocks) == 0 && len(scan.globs) == 0
}

// maxJSXApostrophes bounds the JSX text apostrophes one source may hold before it is left as it
// is, because each one restarts the comment scan.
const maxJSXApostrophes = 256

// jsxTextLoader matches every word that begins module loading or module mocking.
var jsxTextLoader = regexp.MustCompile(`\b(?:import|require|createRequire|glob|[\w$]*[mM]ock[\w$]*|[a-z]+Actual)\b`)

// literalLeadWords are the words that may stand directly before a string literal in a JavaScript
// or TypeScript program, beside those slashKeywords and regexKeywords hold.
var literalLeadWords = map[string]bool{
	"abstract": true, "accessor": true, "as": true, "asserts": true, "declare": true, "from": true, "get": true,
	"global": true, "infer": true, "is": true, "keyof": true, "module": true, "namespace": true, "out": true,
	"override": true, "readonly": true, "satisfies": true, "set": true, "type": true, "unique": true,
}

// withoutJSXTextApostrophes returns the text of a `.jsx` or `.tsx` source with each apostrophe
// proven to be JSX text (`<p>the server's limit</p>`) blanked to a space, so every later lexer
// reads the literals after it where the language puts them (AFP-V0-903). Offsets are kept. Any
// other source, one with an attribute value the scan cannot place (AFP-V0-905), and one the comment
// scan refuses for another reason, is returned unchanged and so keeps its frontier.
func withoutJSXTextApostrophes(relative, body string) string {
	if !jsxSource(relative) || jsxAttributeBackslash(relative, body) >= 0 {
		return body
	}
	text := []byte(body)
	for range maxJSXApostrophes {
		clean, err := stripComments(string(text), true)
		var located sourceSyntaxError
		if !errors.As(err, &located) {
			if err != nil {
				return body
			}
			return string(text)
		}
		if !jsxTextApostrophe(clean, located.offset) {
			return body
		}
		text[located.offset] = ' '
	}
	return body
}

// jsxTextApostrophe reports whether the byte at offset is an apostrophe that can only be JSX
// text: it directly follows a word no string literal may follow, it lies in a run that a tag or
// an expression container closes on the left and opens on the right, and no loading or mocking
// word follows it anywhere, so no reading of the rest of the source can hide an edge.
func jsxTextApostrophe(clean string, offset int) bool {
	if offset <= 0 || offset >= len(clean) || clean[offset] != '\'' || !isIdentifier(clean[offset-1]) {
		return false
	}
	start := offset
	for start > 0 && isIdentifier(clean[start-1]) {
		start--
	}
	word := clean[start:offset]
	if literalLeadWords[word] || slashKeywords[word] || regexKeywords[word] {
		return false
	}
	left := strings.LastIndexAny(clean[:offset], "<>{}")
	right := strings.IndexAny(clean[offset:], "<>{}")
	if left < 0 || right < 0 || clean[left] != '>' && clean[left] != '}' {
		return false
	}
	if closer := clean[offset+right]; closer != '<' && closer != '{' {
		return false
	}
	return !jsxTextLoader.MatchString(clean[offset:])
}

// jsonModuleFiles lists, once and only when asked, the walked `.json` files of a source by their
// exact names, so a case-insensitive disk cannot make a misspelled import look present.
type jsonModuleFiles struct {
	root  *affected.Source
	names map[string]bool
}

// resolves reports whether the relative specifier ref in owner names exactly one walked `.json`
// file (AFP-V0-904). The importer already holds that path as a path token (TJAA-V0-126), which
// is the edge: a change to the file selects the importer and what reaches it. A file the walk
// does not list, one a hold excludes and one whose candidates are not certified do not resolve.
func (files *jsonModuleFiles) resolves(owner, ref string) bool {
	if strings.ContainsAny(ref, "?#") || path.Ext(ref) != ".json" {
		return false
	}
	candidate := path.Clean(path.Join(path.Dir(owner), ref))
	if !affected.ValidRelativePath(candidate) {
		return false
	}
	if files.names == nil {
		files.names = map[string]bool{}
		listed, err := files.root.Files(affected.ByName(func(name string) bool { return path.Ext(name) == ".json" }))
		if err != nil {
			return false
		}
		for _, name := range listed {
			files.names[name] = true
		}
	}
	if excluded := files.root.HeldIgnored(); !files.names[candidate] || excluded != nil && excluded(candidate) {
		return false
	}
	_, bounded := foreignModuleCandidates(files.root, candidate)
	return !bounded
}

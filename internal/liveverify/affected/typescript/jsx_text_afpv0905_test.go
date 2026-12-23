// SPDX-License-Identifier: Apache-2.0
package typescript

import (
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// jsxTextProject is a project whose test reaches `.tsx` source, a data file and a module.
func jsxTextProject(t *testing.T, name, body string) string {
	t.Helper()
	root := t.TempDir()
	write(t, root, "package.json", `{"name":"web","devDependencies":{"vitest":"3.0.0"}}`)
	write(t, root, "gen/g.go", "package gen\n")
	write(t, root, "src/load.ts", "export const load = (name: string) => name\n")
	write(t, root, "src/late.ts", "export const late = 1\n")
	write(t, root, "src/"+name, body)
	write(t, root, "src/S.test.tsx", "import { test } from 'vitest'\nimport { S } from './S'\ntest('s', () => S)\n")
	return root
}

func jsxTextSource(jsx string) string {
	return "import { load } from './load'\nexport function S() {\n  return " + jsx + "\n}\n"
}

// AFP-V0-905: a comment, string, template or regular expression delimiter in JSX text never drops
// the code after it silently. The source keeps its unparsed-source entry, and the path literal
// that delimiter hid still selects the dependent test.
func TestJSXTextDelimiterNeverHidesCode_AFPV0905(t *testing.T) {
	const call = "{load('gen/g.go')}"
	for name, jsx := range map[string]string{
		"URL after an apostrophe":            "<p>the server's docs https://x.example/y " + call + "</p>",
		"apostrophe on an earlier line":      "<div>\n    <p>the server's docs</p>\n    <p>see https://x.example/y " + call + "</p>\n  </div>",
		"apostrophe on a later line":         "<div>\n    <p>see https://x.example/y " + call + "</p>\n    <p>the server's docs</p>\n  </div>",
		"block delimiters and an apostrophe": "<p>the server's src/* " + call + " and lib/*/ files</p>",
		"URL":                                "<p>docs https://x.example/y " + call + "</p>",
		"line comment":                       "<p>a // b " + call + "</p>",
		"block delimiters":                   "<p>src/* " + call + " and lib/*/ files</p>",
		"block delimiters across elements":   "<div><p>src/*</p>" + call + "<p>lib/*/ files</p></div>",
		"URL after an expression":            "<p>{'a'} https://x.example/y " + call + "</p>",
		"URL in a nested expression":         "<p>{load && <b>https://x.example/y " + call + "</b>}</p>",
		"URL in a fragment":                  "<>https://x.example/y " + call + "</>",
		"URL in a member element":            "<Ui.Text size={1}>https://x.example/y " + call + "</Ui.Text>",
		"spaced closing tag":                 "<p>https://x.example/y " + call + "< / p >",
		"comment in the closing tag":         "<p>https://x.example/y " + call + "</*c*/p>",
		"template delimiters":                "<p>a ` b " + call + " c ` d</p>",
		"regular expression delimiters":      "<p>(/ " + call + " /)</p>",
		"double quotes":                      "<p>(\" " + call + " \")</p>",
	} {
		root := jsxTextProject(t, "S.tsx", jsxTextSource(jsx))
		if !frontierAt(unitsOf(t, root), FrontierUnparsedSource, "src/S.tsx") {
			t.Errorf("%s: the unparsed-source entry is dropped", name)
		}
		if plan := buildPlan(t, root, "gen/g.go"); !slices.Contains(plan.SelectedTests(), "src/S.test.tsx") {
			t.Errorf("%s: selected=%s unknown=%v", name, selected(plan), plan.Unknown)
		}
	}
}

// AFP-V0-905: a `${` in JSX text is a container in both readings, so its call is read in place and
// the source stays bounded.
func TestJSXTextTemplateOpeningKeepsItsCall_AFPV0905(t *testing.T) {
	root := jsxTextProject(t, "S.tsx", jsxTextSource("<p>a `${load('gen/g.go')} b` c</p>"))
	if plan := buildPlan(t, root, "gen/g.go"); !slices.Contains(plan.SelectedTests(), "src/S.test.tsx") {
		t.Errorf("selected=%s unknown=%v", selected(plan), plan.Unknown)
	}
}

// AFP-V0-905: module loading behind such a delimiter keeps the entry, before and after the
// apostrophe AFP-V0-903 would otherwise clear.
func TestJSXTextDelimiterHidingALoadKeepsTheEntry_AFPV0905(t *testing.T) {
	for name, jsx := range map[string]string{
		"before an apostrophe": "<div>\n    <p>https://x.example/y {import('./late')}</p>\n    <p>the server's docs</p>\n  </div>",
		"no apostrophe":        "<p>https://x.example/y {import('./late')}</p>",
		"block delimiters":     "<p>src/* {import('./late')} and lib/*/ files</p>",
	} {
		root := jsxTextProject(t, "S.tsx", jsxTextSource(jsx))
		if !frontierAt(unitsOf(t, root), FrontierUnparsedSource, "src/S.tsx") {
			t.Errorf("%s: the unparsed-source entry is dropped", name)
		}
	}
}

// AFP-V0-905: a delimiter directly before the last closing tag of its element's name lies in that
// element too. No other tag of the name encloses or follows it here, as that would hide the case.
func TestJSXTextDelimiterBeforeTheClosingTag_AFPV0905(t *testing.T) {
	const head = "import { load } from './load'\n"
	for name, test := range map[string]struct{ file, body, changed string }{
		"dynamic import":               {"S.tsx", "const a = <b>/*</b>\nimport('./late')\nexport const S = <i>*/</i>\n", "src/late.ts"},
		"require":                      {"S.tsx", "const a = <b>/*</b>\nrequire('./late')\nexport const S = <i>*/</i>\n", "src/late.ts"},
		"path literal, line comment":   {"S.tsx", head + "export const S = () => <i>//</i>, B = () => load('gen/g.go')\n", "gen/g.go"},
		"path literal, block comment":  {"S.tsx", head + "const a = <b>/*</b>\nload('gen/g.go')\nexport const S = <i>*/</i>\n", "gen/g.go"},
		"mock in .tsx":                 {"S.tsx", "export const S = <span>//</span>; vi.mock('./late')\n", "src/late.ts"},
		"mock in .jsx":                 {"S.jsx", "export const S = <span>//</span>; vi.mock('./late')\n", "src/late.ts"},
		"mock in .js":                  {"S.js", "export const S = <span>//</span>; vi.mock('./late')\n", "src/late.ts"},
		"dynamic import, template":     {"S.tsx", "const a = <b>`</b>\nimport('./late')\nexport const S = <i>`</i>\n", "src/late.ts"},
		"dynamic import, double quote": {"S.js", "const a = <b>\"</b>; import('./late'); export const S = <i>\"</i>\n", "src/late.ts"},
	} {
		root := jsxTextProject(t, test.file, test.body)
		if !frontierAt(unitsOf(t, root), FrontierUnparsedSource, "src/"+test.file) {
			t.Errorf("%s: the unparsed-source entry is dropped", name)
		}
		plan := buildPlan(t, root, test.changed)
		if found := slices.Contains(plan.SelectedTests(), "src/S.test.tsx"); !found && (test.changed == "gen/g.go" || len(plan.Unknown) == 0) {
			t.Errorf("%s: selected=%s unknown=%v", name, selected(plan), plan.Unknown)
		}
	}
}

// AFP-V0-905: an attribute value that ends in a backslash puts the comment scan out of phase, so the
// source keeps its entry, the apostrophe of AFP-V0-903 is not cleared and every path is still
// read. The same source without the backslash is read in full.
func TestAttributeEndingInABackslashKeepsTheEntry_AFPV0905(t *testing.T) {
	const comparison = "\nconst v2 = (x < y, z > w)\n"
	for name, test := range map[string]struct {
		file, body, changed string
		// always is the unknown the plan has for the changed file with or without the attribute.
		always string
	}{
		"mock":                 {file: "S.tsx", body: `export const S = <a t='C:\'>=</a>; vi.mock('./late');` + comparison, changed: "src/late.ts"},
		"dynamic import":       {file: "S.tsx", body: `export const S = <a t='C:\'>=</a>, q = import('./late');` + "\nconst v2 = (x < y)\n", changed: "src/late.ts", always: "src/late.ts"},
		"path literal":         {file: "S.tsx", body: "import { load } from './load'\n" + `export const S = <a t='C:\'>=</a>, q = load('gen/g.go');` + comparison, changed: "gen/g.go", always: "gen/g.go"},
		"double quotes":        {file: "S.js", body: `export const S = <a t="C:\" />; const q = require("./late"); // "` + "\n", changed: "src/late.ts"},
		"value over two lines": {file: "S.js", body: "export const S = <a t='C:\nD:" + `\' />; const q = require('./late'); // '` + "\n", changed: "src/late.ts"},
	} {
		root := jsxTextProject(t, test.file, test.body)
		if !frontierAt(unitsOf(t, root), FrontierUnparsedSource, "src/"+test.file) {
			t.Errorf("%s: the unparsed-source entry is dropped", name)
		}
		plan := buildPlan(t, root, test.changed)
		if len(plan.Unknown) == 0 {
			t.Errorf("%s: selected=%s and no unknown", name, selected(plan))
		}
		if test.changed == "gen/g.go" && !slices.Contains(plan.SelectedTests(), "src/S.test.tsx") {
			t.Errorf("%s: selected=%s, the path token is lost", name, selected(plan))
		}
		plan = buildPlan(t, jsxTextProject(t, test.file, strings.ReplaceAll(test.body, `\`, "")), test.changed)
		unknown := slices.DeleteFunc(plan.Unknown, func(entry affected.Unknown) bool {
			return test.always != "" && strings.HasSuffix(entry.Detail, test.always)
		})
		if !slices.Contains(plan.SelectedTests(), "src/S.test.tsx") || len(unknown) != 0 {
			t.Errorf("%s without the backslash: selected=%s unknown=%v", name, selected(plan), unknown)
		}
	}
}

// AFP-V0-905: jsxAttributeBackslash leaves out a quote only when the text before or after it
// proves that it opens no attribute value.
func TestJSXAttributeBackslash_AFPV0905(t *testing.T) {
	for body, want := range map[string]bool{
		`<a t='C:\'>x</a>`:                   true,
		`<a t="C:\" />`:                      true,
		"<a t\n=\n\"C:\\\"\n b />":           true,
		`<a t=/* c */'C:\' b='x' />`:         true,
		"<a t= // c ==\n'C:\\' {...rest} />": true,
		`<a t='x' data-b:c="C:\"d="x" />`:    true,
		`<a/>; const x = 'a\'b'`:             false,
		`<a/>; const x = 'can\'t do, a = b'`: false,
		`<a/>; const x = y === 'a\' b=c'`:    false,
		`<a/>; f('a\' b=c')`:                 false,
		`<a/>; const x = '\'' + "\""`:        false,
		`<a t='C:\x'>x</a>`:                  false,
		`const x = 'a\' b=c'`:                false,
	} {
		if got := jsxAttributeBackslash("S.tsx", body) >= 0; got != want {
			t.Errorf("%s: %t, want %t", body, got, want)
		}
		if jsxAttributeBackslash("S.ts", body) >= 0 {
			t.Errorf("%s: raised in a .ts source", body)
		}
	}
}

// AFP-V0-905: a build may compile JSX in a `.js` source as well.
func TestJSXTextDelimiterInAScript_AFPV0905(t *testing.T) {
	for _, name := range []string{"S.js", "S.jsx", "S.mjs", "S.cjs"} {
		root := jsxTextProject(t, name, jsxTextSource("<p>https://x.example/y {import('./late')}</p>"))
		if !frontierAt(unitsOf(t, root), FrontierUnparsedSource, "src/"+name) {
			t.Errorf("%s: the unparsed-source entry is dropped", name)
		}
	}
}

// AFP-V0-905: a token that cannot start in JSX text, or that holds no code in either reading,
// raises nothing.
func TestInertTokensStayBounded_AFPV0905(t *testing.T) {
	for name, body := range map[string]string{
		"URL alone in its run":           jsxTextSource("<p>https://x.example/y</p>"),
		"URL and an apostrophe":          jsxTextSource("<p>the server's docs https://x.example/y</p>"),
		"glob in text":                   jsxTextSource("<p>src/* and lib/*/ files</p>"),
		"documentation after the import": "import { load } from './load'\n// The header, <main id=\"main\"> and {load('x')}.\nexport const S = () => <p>{load('a')}</p>\n",
		"documentation with a link":      jsxTextSource("<p>x</p>") + "/** See {@link S}. */\nexport const T = 1\n",
		"documentation after the JSX":    jsxTextSource("<p>x</p>") + "// it renders <i id=\"a\"> {load('x')}\nexport const T = 1\n",
		"comment container":              jsxTextSource("<div>{/* the server's {load('x')} */}</div>"),
		"attribute":                      jsxTextSource("<a href=\"https://x.example/{id}\">x</a>"),
	} {
		root := jsxTextProject(t, "S.tsx", body)
		if frontierAt(unitsOf(t, root), FrontierUnparsedSource, "src/S.tsx") {
			t.Errorf("%s: an unparsed-source entry is raised", name)
		}
	}
}

// AFP-V0-905: jsxElements merges the ranges between the first opening and last closing tag of a
// name, and gives up on a comment inside a tag's head.
func TestJSXElements_AFPV0905(t *testing.T) {
	for body, want := range map[string]string{
		"a < b; c</re/":                    "",
		"<p>x</p>":                         "<p>x",
		"<>x</>":                           "<>x",
		"<Ui.A>x</ Ui.A><b>y</b>z<b>w</b>": "<Ui.A>x|<b>y</b>z<b>w",
		"<a><b></a></b>":                   "<a><b></a>",
	} {
		var got []string
		for _, element := range jsxElements(body) {
			got = append(got, body[element[0]:element[1]])
		}
		if strings.Join(got, "|") != want {
			t.Errorf("%q: %q, want %q", body, got, want)
		}
	}
	if got := jsxElements("x </*c*/p>"); len(got) != 1 || got[0][0] >= 0 {
		t.Errorf("a comment in a tag head: %v", got)
	}
}

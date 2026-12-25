// SPDX-License-Identifier: Apache-2.0
package typescript

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// TJAA-V0-1191: a comment or string after a `>` that ends type arguments or an arrow stands in code,
// so quoting a tag or braces there keeps the source bounded although it holds elements.
func TestTokenAfterTypeArgumentsOrArrow_TJAAV01191(t *testing.T) {
	const quoted = "'<b>{\"x\"}</b>'"
	for name, body := range map[string]string{
		"string after type arguments":   "export function S() {\n  const [a] = useState<string>(" + quoted + ")\n  return <b>{a}</b>\n}\nexport const T = () => <b>x</b>\n",
		"comment after type arguments":  "const a: Array<string> // \"<b>\" or {'x'}\n  = []\nexport const S = () => <b>{a}</b>\n",
		"nested type arguments":         "export function S() {\n  const a = f<Map<string, Set<number>>>(" + quoted + ")\n  return <b>{a}</b>\n}\n",
		"string after an arrow":         "export const S = () => <b onClick={() => f(" + quoted + ")}>x</b>\n",
		"arrow in a container":          "export const S = (xs) => <b>{xs.map((x) => f(" + quoted + "))}</b>\n",
		"comment after an arrow":        "export const S = (a) => // renders \"<b>\" and {'x'}\n  <b>{a}</b>\n",
		"after a function with JSX":     "function A() {\n  return <b>text{'a'}</b>\n}\nconst g = f<string>(" + quoted + ")\nexport const S = () => <b>{g}</b>\n",
		"after an element ends":         "const a = <b>text <i>x</i> <br /></b>\nconst g = f<string>(" + quoted + ")\nexport const S = () => <b>{g}</b>\n",
		"after URL text without a tag":  "const a = <b>see https://x.example/y\n</b>\nconst g = f<string>(" + quoted + ")\nexport const S = () => <b>{g}</b>\n",
		"after a comparison":            "const a = <b>x</b>, small = 1 < 2;\nconst g = f<string>(" + quoted + ")\nexport const S = () => <b>{g}</b>\n",
		"after type parameters":         "const id = <T,>(x: T) => f(" + quoted + ")\nexport const S = () => <b>{id}</b><b/>\n",
		"arrow type in type arguments":  "const a = <b/>, g = f<(x: string) => void>(" + quoted + ")\nexport const S = () => <b>{g}</b>\n",
		"after division and a template": "const a = <b/>, n = (1 + 2) / 3\nconst s = `${n}`\nconst g = f<string>(" + quoted + ")\nexport const S = () => <b>{g}</b>\n",
		"component with type arguments": "const a = <Ui.List<string> x={() => f(" + quoted + ")}>x</Ui.List>\nexport const S = () => <b>{a}</b><b/>\n",
		// TypeScript 6.0.3 reads both strings as code: the `>` in the first one ends no tag.
		"after a string that ends in >":   "const a = <b/>, g = () => f('>', " + quoted + ")\nexport const S = () => <b>{g}</b>\n",
		"several strings after the arrow": "const a = <b/>, g = () => f(" + quoted + ", " + quoted + ")\nexport const S = () => <b>{g}</b>\n",
	} {
		// The element before puts every quoted tag inside the range AFP-V0-905 reads.
		root := jsxTextProject(t, "S.tsx", "const first = <b>x</b>\n"+body)
		if frontierAt(unitsOf(t, root), FrontierUnparsedSource, "src/S.tsx") {
			t.Errorf("%s: an unparsed-source entry is raised", name)
		}
	}
}

// TJAA-V0-1191: JSX text beside type arguments, arrows and comparisons still hides nothing, and a
// source the reading cannot place keeps the rule of AFP-V0-905.
func TestJSXTextBesideTypeArgumentsKeepsTheEntry_TJAAV01191(t *testing.T) {
	const text = "https://x.example/y {load('gen/g.go')}"
	for name, jsx := range map[string]string{
		"component with type arguments":         "<Ui.List<string>>" + text + "</Ui.List>",
		"component with an arrow type":          "<List<() => void>>" + text + "</List>",
		"text that looks like type arguments":   "<p>hello<b>" + text + "</b></p>",
		"arrow in an attribute":                 "<p onClick={() => load('a')}>" + text + "</p>",
		"comparison in an attribute":            "<p a={1 < 2}>" + text + "</p>",
		"spaced comparison before the element":  "load.length < 2 && <p>" + text + "</p>",
		"comparison before the element":         "load.length<2 && <p>" + text + "</p>",
		"greater-than before the element":       "load.length<2 && 3>load.length && <p>" + text + "</p>",
		"comment with a bracket in the tag":     "load.length<2 && <p /* > */ >" + text + "</p>",
		"string with a bracket in the tag":      "load.length<2 && <p a=\"/>\">" + text + "</p>",
		"comment before the end of the tag":     "<p a='b' /* c */>" + text + "</p>",
		"container before the text":             "<p>{((x) => x)(1)}" + text + "</p>",
		"element after an arrow":                "[1].map((x) => <p>" + text + "</p>)",
		"after a child element":                 "<p><i>a</i>" + text + "</p>",
		"after an empty child element":          "<p><br/>" + text + "</p>",
		"after a child of the same name":        "<p><p>a</p>" + text + "</p>",
		"after inert text with a tag":           "<p><i>https://x.example/y</i>\n" + text + "</p>",
		"text that no JSX parser accepts":       "<p>a => " + text + "</p>",
		"unreadable regular expression":         "<p>{[1].map((x) => { if (x) /{x/.test('a'); return 1 })} " + text + "</p>",
		"regular expression with brackets":      "<p>{/[<{]/.test('a')} " + text + "</p>",
		"attribute named like a keyword":        "load ? <Fade in /> : <p>{1 / 2} hello<b>" + text + "</b></p>",
		"comment before a regular expression":   "<p>{[1].map((x) => { if (x) /* c */ /{x/.test('a'); return 1 })} hello<b>" + text + "</b></p>",
		"line comment before an expression":     "<p>{[1].map((x) => { if (x) // c\n /{x/.test('a'); return 1 })} hello<b>" + text + "</b></p>",
		"expression that starts like a tag end": "<p>{[1].map((x) => { if ((x) < 2) {} />{x/.test('a'); return 1 })} hello<b>" + text + "</b></p>",
		"tag end after a comment":               "<p>{[1].map((x) => { if ((x) < 2) /* c */ />{x/.test('a'); return 1 })} hello<b>" + text + "</b></p>",
		"block after a comparison":              "<p>{[1].map((x) => { (x) < 2\n{} />{x/.test('a'); return 1 })} hello<b>" + text + "</b></p>",
		"comment in a regular expression":       "((x) => { if (x) /[/*]/.test(x)\n return <p>/* */ hello<b>" + text + "</b></p> })(1)",
		"member named like a keyword":           "[load. in / 2, <p>{1 / 2} hello<b>" + text + "</b></p>]",
		"comment before a member name":          "[load./*c*/in / 2, <p>{1}/ hello<b>" + text + "</b></p>]",
		"comment after a member name":           "[load. in/*c*/ / 2, <p>{1}/ hello<b>" + text + "</b></p>]",
		"text that holds an inert tag":          "<p>https://x.example/y<i>\n</i>{1} hello<b>" + text + "</b></p>",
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

// TJAA-V0-1191: a `<` after an operand on one line opens no tag. Anything else may.
func TestOperandBefore_TJAAV01191(t *testing.T) {
	for prefix, want := range map[string]bool{
		"f": true, "x.f": true, "a[0]": true, "1 ": true, "this ": true, "": false, "f\n": false, "return ": false, "yield": false,
		"(a)": false, "=> ": false, "&& ": false, "/* c */": false, "import x from 'y' ": false, "é": false,
	} {
		if got := operandBefore(prefix+"<p>", len(prefix)); got != want {
			t.Errorf("%q: %t, want %t", prefix, got, want)
		}
	}
	if !strings.HasPrefix(typeParameterList.FindString("<T,>(x: T) => x"), "<T") || typeParameterList.MatchString("<p a='x,'>") {
		t.Error("type parameters of an arrow are not told from a tag")
	}
}

// TJAA-V0-1191: a source that needs a proof is placed to its end, also after its last token.
func TestReadingGoesToTheEnd_TJAAV01191(t *testing.T) {
	const body = "const first = <b>x</b>; const g = f<string>('<b>{\"x\"}</b>'); const last = <b>x</b>;"
	for rest, want := range map[string]bool{"": true, " const n = (a) / 2;": true, " }": false, " {": false, " <p>a": false, " </p>": false, " if (x) /{/": false} {
		if _, err := stripSource(body+rest, true, true); (err == nil) != want {
			t.Errorf("%q: error %v, want none %t", rest, err, want)
		}
	}
}

// proven reports whether the last token of body, a string, starts at a proven `>`.
func proven(t *testing.T, body string) bool {
	t.Helper()
	run := jsxTextRun{body: body}
	at := strings.LastIndex(body, "'@'")
	run.hidesCode(at+1, at+2, true)
	return run.position.proven
}

// TJAA-V0-1191: each thing the reading cannot place ends the proof, and the same
// source without it is proven.
func TestReadingEndsAtWhatItCannotPlace_TJAAV01191(t *testing.T) {
	const good = "x = 1;\nf<string>('@')"
	if !proven(t, good) {
		t.Fatalf("%q is not proven", good)
	}
	for name, before := range map[string]string{
		"HTML-like comment":              "<!-- {\n",
		"end of an HTML-like comment":    "\n--> {\n",
		"closing tag without an opening": "</p>\n",
		"closing brace":                  "}\n",
		"tag of another name":            "y = <p>a</b>\n",
		"greater-than in text":           "y = <p>a > b</p>\n",
		"long line after a slash":        "if (x) /a" + strings.Repeat(" ", regexLineWindow) + "{/\n",
		"bracket after a slash":          "if (x) /a{/\n",
	} {
		if proven(t, before+good) {
			t.Errorf("%s: %q is proven", name, before+good)
		}
	}
	for name, before := range map[string]string{
		"comparison before a statement": "(x) < y; ", "comparison of calls": "z = (x) < f(y)\n", "division": "y = (x) / 2\n",
	} {
		if !proven(t, before+good) {
			t.Errorf("%s: %q is not proven", name, before+good)
		}
	}
}

// TJAA-V0-1191: the reading takes time linear in the source.
func TestReadingIsLinear_TJAAV01191(t *testing.T) {
	const size = 1 << 20
	for name, body := range map[string]string{
		"blanks in an open tag": "<a>< " + strings.Repeat(" ", size) + strings.Repeat("/ ", size/2) + "'@'",
		"divisions on one line": "<a/>;" + strings.Repeat("(a) / 2 + ", size/8) + "'@'",
		"open tags":             strings.Repeat("<a ", size/2) + "'@'",
	} {
		start := time.Now()
		proven(t, body)
		if spent := time.Since(start); spent > 5*time.Second {
			t.Errorf("%s: %v for %d bytes", name, spent, len(body))
		}
	}
}

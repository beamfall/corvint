// SPDX-License-Identifier: Apache-2.0
package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func jsAllLines(src string) lineSet {
	n := strings.Count(src, "\n") + 1
	out := make(lineSet, n)
	for i := 1; i <= n; i++ {
		out[i] = true
	}
	return out
}

func jsLineAt(src string, offset int) int {
	return 1 + strings.Count(src[:offset], "\n")
}

func jsCheckInvariants(t testing.TB, src []byte, sites []fault) {
	t.Helper()
	for i, s := range sites {
		if s.ID != "" || s.Category != "" || s.Revert != nil || s.FlowReaching {
			t.Fatalf("unexpected non-empty extra fields on site: %+v", s)
		}
		if s.Offset < 0 || s.Offset+len(s.Before) > len(src) {
			t.Fatalf("site offset out of bounds: %+v (len=%d)", s, len(src))
		}
		if got := string(src[s.Offset : s.Offset+len(s.Before)]); got != s.Before {
			t.Fatalf("site Before mismatch at %d: got %q, want %q", s.Offset, got, s.Before)
		}
		if wantLine := 1 + strings.Count(string(src[:s.Offset]), "\n"); s.Line != wantLine {
			t.Fatalf("site Line mismatch at %d: got %d, want %d", s.Offset, s.Line, wantLine)
		}
		if i > 0 {
			prev := sites[i-1]
			if prev.Offset > s.Offset || (prev.Offset == s.Offset && prev.Operator >= s.Operator) {
				t.Fatalf("sites not strictly sorted/deduped: %+v then %+v", prev, s)
			}
		}
	}
}

func TestJSSites_FIH_V1_003(t *testing.T) {
	src := strings.Join([]string{
		"function check(a, b) {",
		"\tif (a < b && !ready(a)) {",
		"\t\tlogger.info(a + 1);",
		"\t}",
		"\treturn a === b || true;",
		"}",
		"",
	}, "\n")
	raw := []byte(src)
	all := jsAllLines(src)

	sites, err := jsSites("app.js", raw, all, operatorFamilies)
	if err != nil {
		t.Fatalf("jsSites error: %v", err)
	}
	jsCheckInvariants(t, raw, sites)

	findOff := func(needle string) int {
		idx := strings.Index(src, needle)
		if idx < 0 {
			t.Fatalf("missing needle %q", needle)
		}
		return idx
	}

	offLt := findOff("< b")
	offAnd := findOff("&&")
	offNot := findOff("!ready")
	offStmt := findOff("logger.info(a + 1);")
	offPlus := findOff("+ 1")
	offOne := findOff("1);")
	offEq := findOff("=== b")
	offOr := findOff("|| true")
	offTrue := findOff("true;")

	want := []fault{
		{Path: "app.js", Line: jsLineAt(src, offLt), Offset: offLt, Before: "<", After: ">=", Operator: "relational-swap"},
		{Path: "app.js", Line: jsLineAt(src, offAnd), Offset: offAnd, Before: "&&", After: "||", Operator: "boolean-negation"},
		{Path: "app.js", Line: jsLineAt(src, offNot), Offset: offNot, Before: "!", After: "", Operator: "boolean-negation"},
		{Path: "app.js", Line: jsLineAt(src, offStmt), Offset: offStmt, Before: "logger.info(a + 1);", After: ";", Operator: "statement-removal"},
		{Path: "app.js", Line: jsLineAt(src, offPlus), Offset: offPlus, Before: "+", After: "-", Operator: "arithmetic-swap"},
		{Path: "app.js", Line: jsLineAt(src, offOne), Offset: offOne, Before: "1", After: "2", Operator: "constant-replacement"},
		{Path: "app.js", Line: jsLineAt(src, offEq), Offset: offEq, Before: "===", After: "!==", Operator: "relational-swap"},
		{Path: "app.js", Line: jsLineAt(src, offOr), Offset: offOr, Before: "||", After: "&&", Operator: "boolean-negation"},
		{Path: "app.js", Line: jsLineAt(src, offTrue), Offset: offTrue, Before: "true", After: "false", Operator: "constant-replacement"},
	}
	if !reflect.DeepEqual(sites, want) {
		t.Fatalf("sites mismatch:\ngot:  %+v\nwant: %+v", sites, want)
	}

	// Changed-line filter: only line 5 (`return a === b || true;`).
	only5, err := jsSites("app.js", raw, lineSet{5: true}, operatorFamilies)
	if err != nil {
		t.Fatalf("changed-line filter error: %v", err)
	}
	jsCheckInvariants(t, raw, only5)
	if !reflect.DeepEqual(only5, want[6:]) {
		t.Fatalf("line 5 sites:\ngot:  %+v\nwant: %+v", only5, want[6:])
	}

	// Family filter: only relational-swap.
	onlyRel, err := jsSites("app.js", raw, all, []string{"relational-swap"})
	if err != nil {
		t.Fatalf("family filter error: %v", err)
	}
	jsCheckInvariants(t, raw, onlyRel)
	if !reflect.DeepEqual(onlyRel, []fault{want[0], want[6]}) {
		t.Fatalf("relational filter:\ngot:  %+v\nwant: %+v", onlyRel, []fault{want[0], want[6]})
	}
}

func TestJSSites_FIH_V1_003_Operators(t *testing.T) {
	cases := []struct {
		name   string
		file   string
		src    string
		needle string
		before string
		after  string
		op     string
	}{
		{"lt", "a.js", "const r = x < y;\n", "< y", "<", ">=", "relational-swap"},
		{"ge", "a.js", "const r = x >= y;\n", ">= y", ">=", "<", "relational-swap"},
		{"gt", "a.js", "const r = x > y;\n", "> y", ">", "<=", "relational-swap"},
		{"le", "a.js", "const r = x <= y;\n", "<= y", "<=", ">", "relational-swap"},
		{"strict-eq", "a.js", "const r = x === y;\n", "=== y", "===", "!==", "relational-swap"},
		{"strict-ne", "a.js", "const r = x !== y;\n", "!== y", "!==", "===", "relational-swap"},
		{"loose-eq", "a.js", "const r = x == y;\n", "== y", "==", "!=", "relational-swap"},
		{"loose-ne", "a.js", "const r = x != y;\n", "!= y", "!=", "==", "relational-swap"},
		{"add", "a.js", "const r = x + y;\n", "+ y", "+", "-", "arithmetic-swap"},
		{"sub", "a.js", "const r = x - y;\n", "- y", "-", "+", "arithmetic-swap"},
		{"mul", "a.js", "const r = x * y;\n", "* y", "*", "/", "arithmetic-swap"},
		{"div", "a.js", "const r = x / y;\n", "/ y", "/", "*", "arithmetic-swap"},
		{"and", "a.js", "const r = x && y;\n", "&& y", "&&", "||", "boolean-negation"},
		{"or", "a.js", "const r = x || y;\n", "|| y", "||", "&&", "boolean-negation"},
		{"not", "a.js", "const r = !x;\n", "!x", "!", "", "boolean-negation"},
		{"true", "a.js", "const r = true;\n", "true", "true", "false", "constant-replacement"},
		{"false", "a.js", "const r = false;\n", "false", "false", "true", "constant-replacement"},
		{"dec-int", "a.js", "const r = 41;\n", "41", "41", "42", "constant-replacement"},
		{"dec-underscore", "a.js", "const r = 1_000;\n", "1_000", "1_000", "1001", "constant-replacement"},
		{"hex-int", "a.js", "const r = 0x1f;\n", "0x1f", "0x1f", "32", "constant-replacement"},
		{"oct-int", "a.js", "const r = 0o17;\n", "0o17", "0o17", "16", "constant-replacement"},
		{"bin-int", "a.js", "const r = 0b10_10;\n", "0b10_10", "0b10_10", "11", "constant-replacement"},
		{"stmt-call", "a.js", "function f() {\n\ta.b.c(x); // trailing\n}\n", "a.b.c(x);", "a.b.c(x);", ";", "statement-removal"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := []byte(tc.src)
			sites, err := jsSites(tc.file, raw, jsAllLines(tc.src), []string{tc.op})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			jsCheckInvariants(t, raw, sites)
			off := strings.Index(tc.src, tc.needle)
			if off < 0 {
				t.Fatalf("missing needle %q", tc.needle)
			}
			want := []fault{{
				Path:     tc.file,
				Line:     jsLineAt(tc.src, off),
				Offset:   off,
				Before:   tc.before,
				After:    tc.after,
				Operator: tc.op,
			}}
			if !reflect.DeepEqual(sites, want) {
				t.Fatalf("got %+v, want %+v", sites, want)
			}
		})
	}
}

func TestJSSites_FIH_V1_003_SkippedConstructs(t *testing.T) {
	noSiteCases := []struct {
		name string
		file string
		src  string
	}{
		{"empty", "a.js", ""},
		{"shebang-and-comments", "a.js", "#!/usr/bin/env node\n// a < b && true + 1\n/* x === y || !z */\n"},
		{"strings", "a.js", "const s = 'a < b && 1 + 2 === true'; const d = \"x !== y || false\";\n"},
		{"template-with-nested", "a.js", "const t = `head ${a + 1 < b ? `inner ${2 * 3}` : 'str'} /* not */ tail`;\n"},
		{"regex-literals", "a.js", "const r = /a+b*c?===1[a-z/]+/gi;\nfunction g() { return /1 + 2 < 3/m; }\n"},
		{"string-concat", "a.js", "const a = 'hi' + name;\nconst b = name + 'hi';\nconst c = `x` + y;\n"},
		{"unary-and-update", "a.js", "const a = -x;\nconst b = +y;\nx++;\n--y;\nif (cond) -z;\n"},
		{"compound-and-shift-and-exp", "a.js", "x += y; x -= y; x *= y; x /= y; a &&= b; a ||= b; a ??= b; const p = a ** b; const s = a << b >> c >>> d;\n"},
		{"double-bang-and-nullish", "a.js", "const b = !!x;\nconst c = x?.y ?? z;\n"},
		{"ts-non-null", "a.ts", "const v = obj!.prop;\nconst w = arr[i]!;\n"},
		{"booleans-as-keys-or-props", "a.js", "const o = { true: 'yes', false: 'no' };\nconst p = o.true;\nconst q = o?.false;\n"},
		{"skipped-numbers", "a.js", "const a = 1.5; const b = 1e5; const c = 10n; const d = 077; const big = 9223372036854775807; const huge = 999999999999999999999;\n"},
		{"private-fields", "a.js", "class C { #count; get() { return this.#count; } }\n"},
		{"generators", "a.js", "function* gen(x) { yield* other(x); }\nclass G { *run() {} }\n"},
		{"imports-and-exports", "a.ts", "import * as ns from './m';\nimport { a, type B } from './b';\nexport * from './c';\nexport { ns } from './d';\n"},
		{"decorators", "a.ts", "@dec(1 + 2, true)\n@ns.tag<number>(3 < 4)\nclass S {}\n"},
		{"ts-types-and-generics", "a.ts", strings.Join([]string{
			"type Flag = 1 | 2 | true | false;",
			"interface Box<T extends Foo<1>> { ok: true; count: 0; cmp: A < B ? 1 : 2; }",
			"enum Mode { Fast = 1 + 2, Safe = 0 }",
			"class Sub<T> extends Base<T> implements Box<T> { flag: true; }",
			"function id<T extends Bar>(x: T | true): Array<T> { return <Array<T>>x; }",
			"const fn = <T>(x: T): boolean => x as boolean;",
			"const ok = val satisfies true;",
			"const tight = a<b;",
		}, "\n") + "\n"},
		{"jsx-elements", "a.tsx", "const view = <Card title=\"a < b\" count={1 + 2} active={true}><span>{x === y && !z}</span><>text 1 + 1</></Card>;\n"},
		{"jsx-in-js", "a.js", "function View() { return <div data-x=\"1 + 2\">{a < b ? 'y' : 'n'}</div>; }\n"},
		{"stmt-removal-exclusions", "a.js", strings.Join([]string{
			"foo();", // token 0 has no preceding ; { }
			"function f() {",
			"\tfoo(); bar();",
			"\tbaz(",
			"\t);",
			"\tnoSemi()",
			"\treturn call();",
			"\tthrow err();",
			"\tawait work();",
			"\tnew Thing();",
			"\timport('./dyn');",
			"}",
			"class D extends B { constructor() { super(); } method() {} }",
		}, "\n") + "\n"},
	}

	for _, tc := range noSiteCases {
		t.Run(tc.name, func(t *testing.T) {
			raw := []byte(tc.src)
			sites, err := jsSites(tc.file, raw, jsAllLines(tc.src), operatorFamilies)
			if err != nil {
				t.Fatalf("unexpected error for %s: %v", tc.name, err)
			}
			jsCheckInvariants(t, raw, sites)
			if len(sites) != 0 {
				t.Fatalf("expected no sites for %s, got %+v", tc.name, sites)
			}
		})
	}
}

func TestJSSites_FIH_V1_003_Errors(t *testing.T) {
	errCases := []struct {
		name string
		file string
		src  string
	}{
		{"unterminated-single-string", "a.js", "const s = 'hello\nconst x = 1 + 2;\n"},
		{"unterminated-double-string", "a.js", "const s = \"hello"},
		{"unterminated-string-escape", "a.js", "const s = 'abc\\"},
		{"unterminated-block-comment", "a.js", "const x = 1 + 2; /* open comment"},
		{"unterminated-template", "a.js", "const t = `hello ${1 + 2} world"},
		{"unterminated-template-expr", "a.js", "const t = `hello ${1 + 2`"},
		{"unterminated-regex", "a.js", "const r = /abc[def;\nconst x = 1 + 2;\n"},
		{"unterminated-jsx", "a.jsx", "const el = <div><span>text</div>;\n"},
		{"mismatched-jsx-fragment", "a.tsx", "const el = <><span>ok</>;\n"},
		{"ambiguous-slash-risky", "a.js", "if (cond) { f() } /a/g.test('x');\n"},
		{"invalid-utf8", "a.js", string([]byte{'c', 'o', 'n', 's', 't', ' ', 'x', '=', 0xff, ';'})},
	}

	for _, tc := range errCases {
		t.Run(tc.name, func(t *testing.T) {
			sites, err := jsSites(tc.file, []byte(tc.src), jsAllLines(tc.src), operatorFamilies)
			if err == nil {
				t.Fatalf("expected error for %s, got nil (sites=%+v)", tc.name, sites)
			}
			if len(sites) != 0 {
				t.Fatalf("expected no sites on error for %s, got %+v", tc.name, sites)
			}
		})
	}
}

func TestJSSites_FIH_V1_003_AmbiguousSafeSlash(t *testing.T) {
	// `(a + b) / c` has an ambiguous `/` after `)`, but no second slash or quote
	// on that line, so it must not error and must skip `/` while still finding `+`.
	src := "const r = (a + b) / c;\n"
	raw := []byte(src)
	sites, err := jsSites("a.js", raw, jsAllLines(src), operatorFamilies)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	jsCheckInvariants(t, raw, sites)
	offPlus := strings.Index(src, "+ b")
	want := []fault{{
		Path:     "a.js",
		Line:     1,
		Offset:   offPlus,
		Before:   "+",
		After:    "-",
		Operator: "arithmetic-swap",
	}}
	if !reflect.DeepEqual(sites, want) {
		t.Fatalf("got %+v, want %+v", sites, want)
	}
}

// jsEdits returns every site of src as "before=>after", in source order.
func jsEdits(t *testing.T, file, src string) []string {
	t.Helper()
	sites, err := jsSites(file, []byte(src), jsAllLines(src), operatorFamilies)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	jsCheckInvariants(t, []byte(src), sites)
	var edits []string
	for _, s := range sites {
		edits = append(edits, s.Before+"=>"+s.After)
	}
	return edits
}

type jsEditCase struct {
	name string
	file string
	src  string
	want []string
}

func jsRunEditCases(t *testing.T, cases []jsEditCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := jsEdits(t, tc.file, tc.src); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestJSSites_FIH_V1_003_PostfixNonNull(t *testing.T) {
	jsRunEditCases(t, []jsEditCase{
		{"keyword-member", "a.ts", "const v = slots.default!()\n", nil},
		{"optional-keyword-member", "a.ts", "const v = slots?.default!.x\n", nil},
		{"keyword-member-operand", "a.ts", "const v = slots.default + 1\n", []string{"+=>-", "1=>2"}},
		{"keyword-member-compare", "a.ts", "const v = o.in < o.of\n", []string{"<=>>="}},
	})
}

func TestJSSites_FIH_V1_003_LiteralTypes(t *testing.T) {
	jsRunEditCases(t, []jsEditCase{
		{"no-semicolon-after-ternary", "a.ts", "const a = c ? d : e\nfunction f(): true {\n  return true\n}\n", []string{"true=>false"}},
		{"optional-parameter", "a.ts", "function f(a?: X, b: 1 | 2) {}\n", nil},
		{"double-as", "a.ts", "const v = x as unknown as { k: true }\n", nil},
		{"object-method-return", "a.ts", "const o = { m(): 1 {} };\n", nil},
		{"arrow-return-in-array", "a.ts", "const a = [(x: 1): 2 => z];\n", nil},
		{"arrow-return-in-ternary", "a.ts", "const a = c ? (x: 1): 2 => z : 3;\n", []string{"3=>4"}},
		{"instantiation-without-call", "a.ts", "const a = new Foo<1>;\n", nil},
		{"nested-generic-close", "a.ts", "const m = new Map<string, Set<Array<1>>>([[k, 2]]);\n", []string{"2=>3"}},
		{"class-field-types", "a.ts", "class A {\n  a?: 1 | 2\n  b!: true\n  c = 3\n  d: { e: 4 } = f\n}\n", []string{"3=>4"}},
		{"function-type", "a.ts", "let f: (a: 1) => 2 | 3\nlet g = 4\n", []string{"4=>5"}},
		{"conditional-type", "a.ts", "let f: T extends 1 ? 2 : 3 = 4\n", []string{"4=>5"}},
		{"predicate", "a.ts", "function f(x): x is 1 { return x }\nfunction g(x): asserts x is 1 { return x }\n", nil},
		{"generic-default", "a.ts", "function f<T extends 1 = 1>(x: T) { return 2 }\nclass C<T = 1> { m<U = 2>(): 3 { return 4 } }\n", []string{"2=>3", "4=>5"}},
		{"type-alias-without-semicolon", "a.ts", "type A =\n  | 1\n  | { a: 2 }\nconst b = 3\n", []string{"3=>4"}},
		{"ambient", "a.ts", "declare module 'x' {\n  const a: 1\n  foo();\n}\ndeclare const b = 1;\nconst c = 2\n", []string{"2=>3"}},
		{"ambient-file", "a.d.ts", "export const a = 1;\n", nil},
		{"values-next-to-types", "a.ts", "const o = { a: 1, b: c ? 2 : 3 };\nswitch (x) { case 4: y(5) }\nz(a ? 6 : 7, 8);\n",
			[]string{"1=>2", "2=>3", "3=>4", "4=>5", "5=>6", "z(a ? 6 : 7, 8);=>;", "6=>7", "7=>8", "8=>9"}},
	})
}

func TestJSSites_FIH_V1_003_Flow(t *testing.T) {
	jsRunEditCases(t, []jsEditCase{
		{"pragma", "a.js", "/**\n * @flow strict\n */\nfunction f(a: 1): false { return a + 1; }\n", []string{"+=>-"}},
		{"annotation-without-pragma", "a.js", "function f(): false { return a + 1; }\n", []string{"+=>-"}},
		{"alias-without-pragma", "a.js", "type A = 1 | 2;\nf(a - 3);\n", []string{"f(a - 3);=>;", "-=>+"}},
		{"flow-typed-dir", "flow-typed/npm/x.js", "const a = b + 1;\n", nil},
		{"nested-flow-typed-dir", "scripts/flow-typed/x.js", "const a = b + 1;\n", nil},
	})
}

func TestJSSites_FIH_V1_003_ClassHeritage(t *testing.T) {
	jsRunEditCases(t, []jsEditCase{
		{"call", "a.ts", "class B extends mixin(C) {\n  foo();\n  foo() {\n    bar();\n    baz();\n  }\n}\n", []string{"bar();=>;", "baz();=>;"}},
		{"object-type-constraint", "a.ts", "class A<T extends { a: string }> {\n  foo();\n}\n", nil},
		{"anonymous-implements", "a.ts", "const a = class extends B implements C<X> {\n  foo();\n}\n", nil},
		{"class-in-heritage", "a.ts", "class A extends class { x = 1 } {\n  foo();\n}\n", []string{"1=>2"}},
		{"long-implements", "a.ts", "class A extends B implements C, D, E, F, G, H, I, J, K<{ a: 1 }> {\n  foo();\n}\n", nil},
	})
}

func TestJSSites_FIH_V1_003_NoTokenJoins(t *testing.T) {
	jsRunEditCases(t, []jsEditCase{
		{"return-not", "a.js", "function f() { return!x }\n", nil},
		{"plus-minus", "a.js", "const v = a+-b;\n", nil},
		{"minus-plus", "a.js", "const v = a-+b;\n", nil},
		{"star-comment", "a.js", "const v = a*/* n */b;\n", nil},
		{"star-regex", "a.js", "const v = a*/n/;\n", nil},
		{"spaced", "a.js", "const v = a + -b;\n", []string{"+=>-"}},
		{"tight-not", "a.js", "const v = a&&!b;\n", []string{"&&=>||", "!=>"}},
		{"html-comment", "a.js", "const v = a>=!--b;\n", []string{"!=>"}},
	})
}

func TestJSSites_FIH_V1_003_StatementStartNot(t *testing.T) {
	jsRunEditCases(t, []jsEditCase{
		{"short-circuit", "a.js", "function f() {\n  !a && b();\n  !c && d();\n}\n", []string{"!=>", "&&=>||", "!=>", "&&=>||"}},
		{"iife", "a.js", "!function () { f(x) }()\n", nil},
		{"iife-after-semicolon", "a.js", "g(x);\n!function () { f(x) }();\n", nil},
		{"after-line-without-semicolon", "a.js", "const a = b\n!(c) && d(x)\n", []string{"&&=>||"}},
		{"before-class", "a.js", "const a = !class {};\n", nil},
		{"before-object", "a.js", "const a = !{};\n", nil},
		{"condition", "a.js", "if (!(c)) d(x)\n", []string{"!=>"}},
	})
}

func TestJSSites_FIH_V1_003_GitLines(t *testing.T) {
	for name, brk := range map[string]string{"cr": "\r", "ls": "\u2028", "ps": "\u2029"} {
		t.Run(name, func(t *testing.T) {
			src := "// c" + brk + "/*" + brk + "*/ const s = 'a\\" + brk + "b', t = `" + brk + "`;\nconst v = a < b;\n"
			sites, err := jsSites("a.js", []byte(src), lineSet{2: true}, operatorFamilies)
			if err != nil {
				t.Fatal(err)
			}
			jsCheckInvariants(t, []byte(src), sites)
			if len(sites) != 1 || sites[0].Line != 2 || sites[0].Before != "<" {
				t.Fatalf("got %+v, want the comparison on line 2", sites)
			}
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, "a.js"), []byte(src), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := applyFault(t.Context(), root, sites[0]); err != nil {
				t.Fatalf("applyFault refused the site: %v", err)
			}
		})
	}
}

func TestJSSites_FIH_V1_003_NoEqualValues(t *testing.T) {
	jsRunEditCases(t, []jsEditCase{
		{"two-to-53", "a.js", "const a = 9007199254740991, b = 9007199254740992, c = 0x20000000000000;\n", []string{"9007199254740991=>9007199254740992"}},
		{"times-minus-one", "a.js", "const a = x * -1, b = x / -1;\n", []string{"1=>2", "1=>2"}},
		{"times-one", "a.js", "const a = x * 1;\n", []string{"1=>2"}},
		{"times-ten", "a.js", "const a = x * 10;\n", []string{"*=>/", "10=>11"}},
	})
}

func TestJSSites_FIH_V1_003_StringChains(t *testing.T) {
	jsRunEditCases(t, []jsEditCase{
		{"repeat", "a.js", "const s = prefix + '..'.repeat(n) + name;\n", nil},
		{"string-first", "a.js", "const s = 'a' + b + c;\n", nil},
		{"other-operand", "a.js", "const s = f('a', b + c);\n", []string{"+=>-"}},
	})
}

func TestJSSites_FIH_V1_003_DivisionAfterParen(t *testing.T) {
	jsRunEditCases(t, []jsEditCase{
		{"quote-later", "a.js", "const r = (a + b) / c + f('x');\n", []string{"+=>-", "+=>-"}},
		{"two-divisions", "a.js", "const r = f(a) / 2 / (b < c);\n", []string{"2=>3", "/=>*", "<=>>="}},
		{"regex-after-condition", "a.js", "if (a) /'/.test(b < c);\n", []string{"<=>>="}},
	})
}

func TestJSSites_FIH_V1_003_KeysAreNotValues(t *testing.T) {
	jsRunEditCases(t, []jsEditCase{
		{"numeric-keys", "a.js", "const o = { 1: a, 2() {}, get 3() { return 4 } };\n", []string{"4=>5"}},
		{"class-members", "a.js", "class A {\n  1 = 2\n  3() {}\n}\n", []string{"2=>3"}},
	})
}

func TestJSSites_FIH_V1_003_LinearTime(t *testing.T) {
	src := "const o = {" + strings.Repeat("a:b,", 60000) + "};\n"
	start := time.Now()
	if got := jsEdits(t, "a.ts", src); got != nil {
		t.Fatalf("got %d edits, want none", len(got))
	}
	// The backward scans took 41 s for this input; one pass takes milliseconds.
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("240 KB object literal took %v", d)
	}

	// Each level doubled the time: depth 24 took 11 s.
	const depth = 60
	src = "type T = " + strings.Repeat("infer A extends X<", depth) + "B" + strings.Repeat("> ? 1 : 2", depth) + ";\n"
	for _, file := range []string{"a.ts", "a.tsx", "a.js"} {
		start = time.Now()
		if _, err := jsSites(file, []byte(src), jsAllLines(src), operatorFamilies); err != nil {
			t.Logf("%s refused: %v", file, err)
		}
		if d := time.Since(start); d > 5*time.Second {
			t.Fatalf("%s: nested infer constraints took %v", file, d)
		}
	}
}

func TestJSSites_FIH_V1_003_IgnoredValues(t *testing.T) {
	jsRunEditCases(t, []jsEditCase{
		{"void", "a.js", "f(void 0, a.void - 2);\n", []string{"-=>+", "2=>3"}},
		{"not", "a.js", "x = [!1, !0];\n", []string{"!=>", "!=>", "0=>1"}},
		{"while", "a.js", "while (1) { a = 1 }\n", []string{"1=>2"}},
	})
}

func TestJSSites_FIH_V1_003_ExportDefault(t *testing.T) {
	jsRunEditCases(t, []jsEditCase{
		{"regex", "a.js", "export default /[1-5] + 3/g;\n", nil},
		{"jsx", "a.jsx", "export default <p>a && b</p>;\n", nil},
		{"async-function", "a.js", "export default !async function () {}();\n", nil},
		{"async-statement", "a.js", ";!async function () {}();\n", nil},
	})
}

func TestJSSites_FIH_V1_003_TypesBesideValues(t *testing.T) {
	jsRunEditCases(t, []jsEditCase{
		{"cast-compare", "a.ts", "if (x as Foo >= y) {}\n", nil},
		{"ternary-object", "a.ts", "v = c ? function (): { ok: true } { return a - b } : g;\n", []string{"-=>+"}},
		{"ternary-literal", "a.ts", "v = c ? function n(x): 1 { return a - b } : 2;\n", []string{"-=>+", "2=>3"}},
		{"ternary-async", "a.ts", "v = c ? async function (): Promise<1> { return a - b } : g;\n", []string{"-=>+"}},
		{"declare-class", "a.ts", "declare class A\n  extends B\n  implements C {\n  x: 1;\n}\n", nil},
	})
}

func FuzzJSSites(f *testing.F) {
	seeds := []string{
		"",
		"function f(a, b) {\n\tlog(a + 1);\n\treturn a < b && !ok || a === 0;\n}\n",
		"const t = `x ${a + `y ${b === c}`} z`;\n",
		"const r = /a\\/b[c/d]+/gi;\n",
		"type T<X> = X extends Foo<1> ? true : false;\nconst v: T<number> = true;\n",
		"const el = <Box a=\"1 < 2\" b={x + 1}><span>{!y}</span></Box>;\n",
		"if (a) { b() } /re/g;\n",
		"#!/usr/bin/env node\nconst n = 0x10_ff + 0b101 - 0o77;\n",
		"@{}0",
		"@a.{}0",
	}
	for _, s := range seeds {
		f.Add("sample.tsx", []byte(s))
		f.Add("sample.ts", []byte(s))
		f.Add("sample.js", []byte(s))
	}
	f.Fuzz(func(t *testing.T, name string, src []byte) {
		if name == "" {
			name = "fuzz.js"
		}
		all := make(lineSet)
		totalLines := 1 + strings.Count(string(src), "\n")
		for i := 1; i <= totalLines; i++ {
			all[i] = true
		}
		sites, err := jsSites(name, src, all, operatorFamilies)
		if err != nil {
			if len(sites) != 0 {
				t.Fatalf("returned sites with non-nil error: %v %+v", err, sites)
			}
			return
		}
		for i, s := range sites {
			if s.Offset < 0 || s.Offset+len(s.Before) > len(src) {
				t.Fatalf("out of bounds site: %+v", s)
			}
			if string(src[s.Offset:s.Offset+len(s.Before)]) != s.Before {
				t.Fatalf("Before mismatch: %+v", s)
			}
			if i > 0 {
				prev := sites[i-1]
				if prev.Offset > s.Offset || (prev.Offset == s.Offset && prev.Operator >= s.Operator) {
					t.Fatalf("unsorted or duplicate sites: %+v then %+v", prev, s)
				}
			}
		}
	})
}

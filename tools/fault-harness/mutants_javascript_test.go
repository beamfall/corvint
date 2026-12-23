// SPDX-License-Identifier: Apache-2.0
package main

import (
	"reflect"
	"strings"
	"testing"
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

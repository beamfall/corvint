// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func pythonAllLines(src []byte) lineSet {
	n := 1 + bytes.Count(src, []byte("\n")) + bytes.Count(src, []byte("\r"))
	ls := make(lineSet, n)
	for i := 1; i <= n; i++ {
		ls[i] = true
	}
	return ls
}

func pythonAssertSitesValid(t *testing.T, name string, src []byte, sites []fault) {
	t.Helper()
	for i, s := range sites {
		if s.Path != name {
			t.Fatalf("site %d path = %q, want %q", i, s.Path, name)
		}
		if s.ID != "" || s.Category != "" || s.Revert != nil || s.FlowReaching {
			t.Fatalf("site %d has unexpected extra fields: %+v", i, s)
		}
		if s.Offset < 0 || s.Offset+len(s.Before) > len(src) {
			t.Fatalf("site %d offset out of bounds: %+v (len=%d)", i, s, len(src))
		}
		if string(src[s.Offset:s.Offset+len(s.Before)]) != s.Before {
			t.Fatalf("site %d Before mismatch: got %q at %d, src has %q", i, s.Before, s.Offset, string(src[s.Offset:s.Offset+len(s.Before)]))
		}
		if s.Before == "" || s.Before == s.After {
			t.Fatalf("site %d empty or no-op mutation: %+v", i, s)
		}
		if i > 0 {
			prev := sites[i-1]
			if prev.Offset > s.Offset || (prev.Offset == s.Offset && prev.Operator > s.Operator) {
				t.Fatalf("sites not sorted at %d: %+v before %+v", i, prev, s)
			}
			if prev.Offset == s.Offset && prev.Operator == s.Operator && prev.Before == s.Before && prev.After == s.After {
				t.Fatalf("duplicate site at %d: %+v", i, s)
			}
		}
	}
}

func TestPythonSites_FIH_V1_003(t *testing.T) {
	srcStr := strings.Join([]string{
		"def calc(a, b):",
		"    if a < b and not ok():",
		"        log.info(a + 1)",
		"    return a == b or True",
		"",
	}, "\n")
	src := []byte(srcStr)
	all := lineSet{2: true, 3: true, 4: true}
	sites, err := pythonSites("mod.py", src, all, operatorFamilies)
	if err != nil {
		t.Fatal(err)
	}
	pythonAssertSitesValid(t, "mod.py", src, sites)

	want := []fault{
		{
			Path:     "mod.py",
			Line:     2,
			Offset:   strings.Index(srcStr, "< b"),
			Before:   "<",
			After:    ">=",
			Operator: "relational-swap",
		},
		{
			Path:     "mod.py",
			Line:     2,
			Offset:   strings.Index(srcStr, "and not"),
			Before:   "and",
			After:    "or",
			Operator: "boolean-negation",
		},
		{
			Path:     "mod.py",
			Line:     2,
			Offset:   strings.Index(srcStr, "not ok"),
			Before:   "not ",
			After:    "",
			Operator: "boolean-negation",
		},
		{
			Path:     "mod.py",
			Line:     3,
			Offset:   strings.Index(srcStr, "log.info(a + 1)"),
			Before:   "log.info(a + 1)",
			After:    "pass",
			Operator: "statement-removal",
		},
		{
			Path:     "mod.py",
			Line:     3,
			Offset:   strings.Index(srcStr, "+ 1"),
			Before:   "+",
			After:    "-",
			Operator: "arithmetic-swap",
		},
		{
			Path:     "mod.py",
			Line:     3,
			Offset:   strings.Index(srcStr, "1)"),
			Before:   "1",
			After:    "2",
			Operator: "constant-replacement",
		},
		{
			Path:     "mod.py",
			Line:     4,
			Offset:   strings.Index(srcStr, "== b"),
			Before:   "==",
			After:    "!=",
			Operator: "relational-swap",
		},
		{
			Path:     "mod.py",
			Line:     4,
			Offset:   strings.Index(srcStr, "or True"),
			Before:   "or",
			After:    "and",
			Operator: "boolean-negation",
		},
		{
			Path:     "mod.py",
			Line:     4,
			Offset:   strings.Index(srcStr, "True"),
			Before:   "True",
			After:    "False",
			Operator: "constant-replacement",
		},
	}
	if !reflect.DeepEqual(sites, want) {
		t.Fatalf("got sites:\n%+v\nwant:\n%+v", sites, want)
	}
}

func TestPythonSites_FIH_V1_003_Filters(t *testing.T) {
	srcStr := strings.Join([]string{
		"def f(a, b):",
		"    x = a < b",
		"    y = a + b",
		"    return x and False",
		"",
	}, "\n")
	src := []byte(srcStr)

	only4, err := pythonSites("f.py", src, lineSet{4: true}, operatorFamilies)
	if err != nil {
		t.Fatal(err)
	}
	pythonAssertSitesValid(t, "f.py", src, only4)
	for _, s := range only4 {
		if s.Line != 4 {
			t.Fatalf("site on unchanged line %d: %+v", s.Line, s)
		}
	}
	if len(only4) != 2 {
		t.Fatalf("line 4 sites = %d, want 2: %+v", len(only4), only4)
	}

	onlyArith, err := pythonSites("f.py", src, pythonAllLines(src), []string{"arithmetic-swap"})
	if err != nil {
		t.Fatal(err)
	}
	pythonAssertSitesValid(t, "f.py", src, onlyArith)
	wantArith := []fault{{
		Path:     "f.py",
		Line:     3,
		Offset:   strings.Index(srcStr, "+ b"),
		Before:   "+",
		After:    "-",
		Operator: "arithmetic-swap",
	}}
	if !reflect.DeepEqual(onlyArith, wantArith) {
		t.Fatalf("family filter got %+v, want %+v", onlyArith, wantArith)
	}

	none, err := pythonSites("f.py", src, lineSet{}, operatorFamilies)
	if err != nil || len(none) != 0 {
		t.Fatalf("empty changed lines got %+v, %v", none, err)
	}
}

func TestPythonSites_FIH_V1_003_OperatorMappings(t *testing.T) {
	srcStr := strings.Join([]string{
		"r = (a < b, c >= d, e > f, g <= h, i == j, k != m)",
		"id_in = (a is b, a is not b, a in b, a not in b)",
		"ar = (a + b, c - d, e * f, g / h)",
		"bo = (a and b, c or d, not   e)",
		"co = (True, False, 0, 42, 0x1_f, 0o1_7, 0b101_0, 3.14, 1e5, 2j, 99999999999999999999)",
		"",
	}, "\n")
	src := []byte(srcStr)

	rel, err := pythonSites("op.py", src, pythonAllLines(src), []string{"relational-swap"})
	if err != nil {
		t.Fatal(err)
	}
	pythonAssertSitesValid(t, "op.py", src, rel)
	wantRel := []fault{
		{Path: "op.py", Line: 1, Offset: strings.Index(srcStr, "< b"), Before: "<", After: ">=", Operator: "relational-swap"},
		{Path: "op.py", Line: 1, Offset: strings.Index(srcStr, ">= d"), Before: ">=", After: "<", Operator: "relational-swap"},
		{Path: "op.py", Line: 1, Offset: strings.Index(srcStr, "> f"), Before: ">", After: "<=", Operator: "relational-swap"},
		{Path: "op.py", Line: 1, Offset: strings.Index(srcStr, "<= h"), Before: "<=", After: ">", Operator: "relational-swap"},
		{Path: "op.py", Line: 1, Offset: strings.Index(srcStr, "== j"), Before: "==", After: "!=", Operator: "relational-swap"},
		{Path: "op.py", Line: 1, Offset: strings.Index(srcStr, "!= m"), Before: "!=", After: "==", Operator: "relational-swap"},
	}
	if !reflect.DeepEqual(rel, wantRel) {
		t.Fatalf("relational got:\n%+v\nwant:\n%+v", rel, wantRel)
	}

	arith, err := pythonSites("op.py", src, pythonAllLines(src), []string{"arithmetic-swap"})
	if err != nil {
		t.Fatal(err)
	}
	pythonAssertSitesValid(t, "op.py", src, arith)
	wantArith := []fault{
		{Path: "op.py", Line: 3, Offset: strings.Index(srcStr, "+ b"), Before: "+", After: "-", Operator: "arithmetic-swap"},
		{Path: "op.py", Line: 3, Offset: strings.Index(srcStr, "- d"), Before: "-", After: "+", Operator: "arithmetic-swap"},
		{Path: "op.py", Line: 3, Offset: strings.Index(srcStr, "* f"), Before: "*", After: "/", Operator: "arithmetic-swap"},
		{Path: "op.py", Line: 3, Offset: strings.Index(srcStr, "/ h"), Before: "/", After: "*", Operator: "arithmetic-swap"},
	}
	if !reflect.DeepEqual(arith, wantArith) {
		t.Fatalf("arithmetic got:\n%+v\nwant:\n%+v", arith, wantArith)
	}

	bo, err := pythonSites("op.py", src, pythonAllLines(src), []string{"boolean-negation"})
	if err != nil {
		t.Fatal(err)
	}
	pythonAssertSitesValid(t, "op.py", src, bo)
	wantBo := []fault{
		{Path: "op.py", Line: 4, Offset: strings.Index(srcStr, "and b"), Before: "and", After: "or", Operator: "boolean-negation"},
		{Path: "op.py", Line: 4, Offset: strings.Index(srcStr, "or d"), Before: "or", After: "and", Operator: "boolean-negation"},
		{Path: "op.py", Line: 4, Offset: strings.Index(srcStr, "not   e"), Before: "not   ", After: "", Operator: "boolean-negation"},
	}
	if !reflect.DeepEqual(bo, wantBo) {
		t.Fatalf("boolean got:\n%+v\nwant:\n%+v", bo, wantBo)
	}

	co, err := pythonSites("op.py", src, pythonAllLines(src), []string{"constant-replacement"})
	if err != nil {
		t.Fatal(err)
	}
	pythonAssertSitesValid(t, "op.py", src, co)
	wantCo := []fault{
		{Path: "op.py", Line: 5, Offset: strings.Index(srcStr, "True"), Before: "True", After: "False", Operator: "constant-replacement"},
		{Path: "op.py", Line: 5, Offset: strings.Index(srcStr, "False"), Before: "False", After: "True", Operator: "constant-replacement"},
		{Path: "op.py", Line: 5, Offset: strings.Index(srcStr, "0,"), Before: "0", After: "1", Operator: "constant-replacement"},
		{Path: "op.py", Line: 5, Offset: strings.Index(srcStr, "42,"), Before: "42", After: "43", Operator: "constant-replacement"},
		{Path: "op.py", Line: 5, Offset: strings.Index(srcStr, "0x1_f"), Before: "0x1_f", After: "32", Operator: "constant-replacement"},
		{Path: "op.py", Line: 5, Offset: strings.Index(srcStr, "0o1_7"), Before: "0o1_7", After: "16", Operator: "constant-replacement"},
		{Path: "op.py", Line: 5, Offset: strings.Index(srcStr, "0b101_0"), Before: "0b101_0", After: "11", Operator: "constant-replacement"},
	}
	if !reflect.DeepEqual(co, wantCo) {
		t.Fatalf("constants got:\n%+v\nwant:\n%+v", co, wantCo)
	}
}

func TestPythonSites_FIH_V1_003_ArithmeticSkips(t *testing.T) {
	srcStr := strings.Join([]string{
		"@deco(a + b)",
		"def fn(p, /, q=1 + 2, *args, k=3, **kw) -> list[int + str]:",
		"    u = (-x, +y, a * -b)",
		"    u += 1",
		"    u -= 2",
		"    u *= 3",
		"    u /= 4",
		"    p2 = a // b",
		"    p3 = a ** b",
		"    p4 = a @ b",
		"    p5 = (y := a)",
		"    s1 = 'hi' + name",
		"    s2 = name + \"!\"",
		"    s3 = 'x' * 3",
		"    unpack = [*items, *other, {**mapping}]",
		"    call(*items, a, **mapping)",
		"    lam = lambda a, b=1 + 2, *r, **k: a - b",
		"    soft = match + case * type / print",
		"    print >> sys.stderr, a",
		"",
	}, "\n")
	src := []byte(srcStr)

	arith, err := pythonSites("skip.py", src, pythonAllLines(src), []string{"arithmetic-swap"})
	if err != nil {
		t.Fatal(err)
	}
	pythonAssertSitesValid(t, "skip.py", src, arith)

	// No arithmetic in @deco line, def param list, -> return annotation, lambda param list,
	// unary signs, compound assignments, //, **, @, string neighbors, or unpacking.
	// Only binary `a * -b` (the `*`), lambda body `a - b`, and `match + case * type / print` qualify.
	wantArith := []fault{
		{Path: "skip.py", Line: 3, Offset: strings.Index(srcStr, "* -b"), Before: "*", After: "/", Operator: "arithmetic-swap"},
		{Path: "skip.py", Line: 17, Offset: strings.Index(srcStr, "- b"), Before: "-", After: "+", Operator: "arithmetic-swap"},
		{Path: "skip.py", Line: 18, Offset: strings.Index(srcStr, "+ case"), Before: "+", After: "-", Operator: "arithmetic-swap"},
		{Path: "skip.py", Line: 18, Offset: strings.Index(srcStr, "* type"), Before: "*", After: "/", Operator: "arithmetic-swap"},
		{Path: "skip.py", Line: 18, Offset: strings.Index(srcStr, "/ print"), Before: "/", After: "*", Operator: "arithmetic-swap"},
	}
	if !reflect.DeepEqual(arith, wantArith) {
		t.Fatalf("arithmetic skips got:\n%+v\nwant:\n%+v", arith, wantArith)
	}

	// Default arguments in def/lambda remain eligible for non-arithmetic mutations (e.g. constant-replacement).
	consts, err := pythonSites("skip.py", src, lineSet{2: true}, []string{"constant-replacement"})
	if err != nil {
		t.Fatal(err)
	}
	pythonAssertSitesValid(t, "skip.py", src, consts)
	if len(consts) != 3 {
		t.Fatalf("default arg constants on def line = %d, want 3: %+v", len(consts), consts)
	}

	// `print >>` produces no relational-swap site because `>>` is its own shift token.
	rel, err := pythonSites("skip.py", src, lineSet{19: true}, []string{"relational-swap"})
	if err != nil || len(rel) != 0 {
		t.Fatalf("print >> produced relational sites: %+v, %v", rel, err)
	}
}

func TestPythonSites_FIH_V1_003_StatementRemoval(t *testing.T) {
	srcStr := strings.Join([]string{
		"def run():",
		"    setup()",
		"    pkg.logger.info('ready')  # trailing comment",
		"    builder().with_x(1).build()",
		"    print(x)",
		"    match(x)",
		"    a(); b()",
		"    x = compute()",
		"    return finish()",
		"    yield emit()",
		"    await async_call()",
		"    await super().__init__()",
		"    res = super().__init__()",
		"    return super().__init__()",
		"    yield super().__init__()",
		"    multi(",
		"        1,",
		"    )",
		"    cont() \\",
		"        ",
		"    obj.attr",
		"    arr[0]()",
		"",
	}, "\n")
	src := []byte(srcStr)

	stmts, err := pythonSites("stmt.py", src, pythonAllLines(src), []string{"statement-removal"})
	if err != nil {
		t.Fatal(err)
	}
	pythonAssertSitesValid(t, "stmt.py", src, stmts)

	want := []fault{
		{
			Path:     "stmt.py",
			Line:     2,
			Offset:   strings.Index(srcStr, "setup()"),
			Before:   "setup()",
			After:    "pass",
			Operator: "statement-removal",
		},
		{
			Path:     "stmt.py",
			Line:     3,
			Offset:   strings.Index(srcStr, "pkg.logger.info('ready')"),
			Before:   "pkg.logger.info('ready')",
			After:    "pass",
			Operator: "statement-removal",
		},
		{
			Path:     "stmt.py",
			Line:     4,
			Offset:   strings.Index(srcStr, "builder().with_x(1).build()"),
			Before:   "builder().with_x(1).build()",
			After:    "pass",
			Operator: "statement-removal",
		},
		{
			Path:     "stmt.py",
			Line:     5,
			Offset:   strings.Index(srcStr, "print(x)"),
			Before:   "print(x)",
			After:    "pass",
			Operator: "statement-removal",
		},
		{
			Path:     "stmt.py",
			Line:     6,
			Offset:   strings.Index(srcStr, "match(x)"),
			Before:   "match(x)",
			After:    "pass",
			Operator: "statement-removal",
		},
		// The continued line is blank, so the statement still ends on line 19.
		{
			Path:     "stmt.py",
			Line:     19,
			Offset:   strings.Index(srcStr, "cont()"),
			Before:   "cont()",
			After:    "pass",
			Operator: "statement-removal",
		},
	}
	if !reflect.DeepEqual(stmts, want) {
		t.Fatalf("statement-removal got:\n%+v\nwant:\n%+v", stmts, want)
	}
}

func TestPythonSites_FIH_V1_003_LiteralsAndComments(t *testing.T) {
	srcStr := strings.Join([]string{
		`"""module docstring: a < b and True or 1 + 2"""`,
		"# comment: a < b and not x or 1 + 2 == 3",
		"s1 = 'a < b and True or 1 + 2'",
		`s2 = "a < b and True or 1 + 2"`,
		`s3 = '''triple single`,
		`a < b and not x`,
		`log(1 + 2)'''`,
		`s4 = r'raw \' quote a + b < c and True'`,
		`s5 = b"bytes a < b" if False else u'unicode 1 + 2'`,
		`s6 = rb'raw bytes 1 + 2'`,
		`s7 = BR"upper raw bytes a == b"`,
		`s8 = f"fstring {a + 1 < 2 and not ok} literal"`,
		`s9 = rf'raw fstring {x + 1} \' still string'`,
		`s10 = t"template {a + 1 == 2} literal"`,
		`s11 = RT"""raw template {a * 2}"""`,
		`s12 = f"nested312 {f'inner {a + 1 < 2}' + "str"}"`,
		`s13 = f"""multiline312 {`,
		`    a + 1 # comment inside f-string`,
		`}"""`,
		"joined = a \\",
		"    == b",
		"",
	}, "\n")
	src := []byte(srcStr)

	// Lines 1..19 contain only docstrings, comments, and string literals (with one real `False`
	// outside strings on line 9 to verify scanning resumes cleanly, so test lines 1..8 and 10..19
	// produce zero sites across all families).
	literalOnly := pythonAllLines(src)
	delete(literalOnly, 9)
	delete(literalOnly, 20)
	delete(literalOnly, 21)
	sites, err := pythonSites("lit.py", src, literalOnly, operatorFamilies)
	if err != nil {
		t.Fatal(err)
	}
	pythonAssertSitesValid(t, "lit.py", src, sites)
	if len(sites) != 0 {
		t.Fatalf("expected no sites inside literals/comments, got: %+v", sites)
	}

	// On line 9 only `False` outside the two strings is a site.
	line9, err := pythonSites("lit.py", src, lineSet{9: true}, operatorFamilies)
	if err != nil {
		t.Fatal(err)
	}
	pythonAssertSitesValid(t, "lit.py", src, line9)
	wantLine9 := []fault{{
		Path:     "lit.py",
		Line:     9,
		Offset:   strings.Index(srcStr, "False"),
		Before:   "False",
		After:    "True",
		Operator: "constant-replacement",
	}}
	if !reflect.DeepEqual(line9, wantLine9) {
		t.Fatalf("line 9 got %+v, want %+v", line9, wantLine9)
	}

	// Backslash line continuation joins lines 20 and 21 so `==` on line 21 is recognized as binary.
	cont, err := pythonSites("lit.py", src, lineSet{20: true, 21: true}, operatorFamilies)
	if err != nil {
		t.Fatal(err)
	}
	pythonAssertSitesValid(t, "lit.py", src, cont)
	wantCont := []fault{{
		Path:     "lit.py",
		Line:     21,
		Offset:   strings.LastIndex(srcStr, "== b"),
		Before:   "==",
		After:    "!=",
		Operator: "relational-swap",
	}}
	if !reflect.DeepEqual(cont, wantCont) {
		t.Fatalf("backslash continuation got %+v, want %+v", cont, wantCont)
	}
}

func TestPythonSites_FIH_V1_003_LexErrors(t *testing.T) {
	badInputs := map[string]string{
		"unterminated single quote":       "x = 'abc",
		"unterminated double quote":       `x = "abc`,
		"newline in single-line string":   "x = 'abc\ndef'",
		"unterminated triple quote":       `x = """abc`,
		"unterminated raw string escape":  `x = r'abc\`,
		"unterminated f-string field":     `x = f"{a + 1"`,
		"unmatched closing brace fstring": `x = f"hello } world"`,
		"mismatched bracket in fstring":   `x = f"{(a + 1]}"`,
		"unterminated nested fstring":     `x = f"{f'{a + 1}"`,
		"unterminated format spec":        `x = f"{a:10"`,
	}
	for label, raw := range badInputs {
		src := []byte(raw)
		sites, err := pythonSites("bad.py", src, pythonAllLines(src), operatorFamilies)
		if err == nil {
			t.Fatalf("%s: expected error, got nil (sites=%+v)", label, sites)
		}
		if len(sites) != 0 {
			t.Fatalf("%s: expected no sites on error, got %+v", label, sites)
		}
	}

	// Empty input and invalid UTF-8 outside unterminated strings must not panic.
	emptySites, err := pythonSites("empty.py", nil, lineSet{1: true}, operatorFamilies)
	if err != nil || len(emptySites) != 0 {
		t.Fatalf("empty input: %+v, %v", emptySites, err)
	}
	invalidUTF8 := []byte("x = \xff\xfe\ny = 1 + 2\n")
	utfSites, err := pythonSites("utf.py", invalidUTF8, pythonAllLines(invalidUTF8), operatorFamilies)
	if err != nil {
		t.Fatalf("invalid UTF-8 returned unexpected error: %v", err)
	}
	pythonAssertSitesValid(t, "utf.py", invalidUTF8, utfSites)
}

func FuzzPythonSites(f *testing.F) {
	seeds := [][]byte{
		[]byte(""),
		[]byte("def f(a, b=1):\n    if a < b and not ok():\n        log(a + 1)\n    return a == b or True\n"),
		[]byte("@deco(x + 1)\ndef g(a, /, b: int = 2, *args, **kw) -> int:\n    return a * b - 0x1_0\n"),
		[]byte("s = f\"nested {f'{a + 1:02d}'!r} {{escaped}}\"\nr = rf'raw \\' {x}'\n"),
		[]byte("match = 1\ncase = 2\ntype = match + case\nprint(type)\n"),
		[]byte("x = 'unterminated\n"),
		[]byte{0xff, 0xfe, 'a', '+', 'b', '\n', 'f', '"', '{', '1'},
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, src []byte) {
		sites, err := pythonSites("fuzz.py", src, pythonAllLines(src), operatorFamilies)
		if err != nil {
			if len(sites) != 0 {
				t.Fatalf("returned sites alongside error %v: %+v", err, sites)
			}
			return
		}
		pythonAssertSitesValid(t, "fuzz.py", src, sites)
	})
}

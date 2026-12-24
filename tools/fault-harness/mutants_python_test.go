// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func pythonAllLines(src []byte) lineSet {
	n := 1 + bytes.Count(src, []byte("\n"))
	ls := make(lineSet, n)
	for i := 1; i <= n; i++ {
		ls[i] = true
	}
	return ls
}

func pythonAssertSitesValid(t *testing.T, name string, src []byte, sites []fault) {
	t.Helper()
	line, at := 1, 0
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
		// Sites are sorted, so each newline is counted once. Git counts only \n.
		if s.Offset > at {
			line += bytes.Count(src[at:s.Offset], []byte("\n"))
			at = s.Offset
		}
		if s.Line != line {
			t.Fatalf("site %d is on line %d, recorded %d: %+v", i, line, s.Line, s)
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

// pythonSiteStrings renders sites as "line:before>after" for compact tables.
func pythonSiteStrings(sites []fault) []string {
	out := []string{}
	for _, s := range sites {
		out = append(out, fmt.Sprintf("%d:%s>%s", s.Line, s.Before, s.After))
	}
	return out
}

type pythonSiteCase struct {
	label    string
	src      string
	families []string
	want     []string
}

func pythonRunSiteCases(t *testing.T, cases []pythonSiteCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(strings.ReplaceAll(c.label, " ", "_"), func(t *testing.T) {
			src := []byte(c.src)
			families := c.families
			if families == nil {
				families = operatorFamilies
			}
			sites, err := pythonSites("case.py", src, pythonAllLines(src), families)
			if err != nil {
				t.Fatal(err)
			}
			pythonAssertSitesValid(t, "case.py", src, sites)
			if got := pythonSiteStrings(sites); !slices.Equal(got, c.want) {
				t.Fatalf("got %q, want %q in:\n%s", got, c.want, c.src)
			}
		})
	}
}

// A sign or star after the soft keywords match and case is never binary.
func TestPythonSites_FIH_V1_003_SoftKeywordHeaders(t *testing.T) {
	arith := []string{"arithmetic-swap"}
	pythonRunSiteCases(t, []pythonSiteCase{
		{"case sign", "match x:\n    case -1:\n        pass\n", arith, nil},
		{"case sign alternatives", "match x:\n    case -1 | -2.5:\n        pass\n", arith, nil},
		{"case star", "match x:\n    case *r, 1:\n        pass\n", arith, nil},
		{"match star", "match *a, b:\n    case _:\n        pass\n", arith, nil},
		{"match sign", "match -x:\n    case _:\n        pass\n", arith, nil},
		{"case after a continuation", "match x:\n    case \\\n -1:\n        pass\n", arith, nil},
		{"match star after a byte order mark", "\ufeffmatch *a, b:\n    case _:\n        pass\n", arith, nil},
		{"binary in header and body", "match -x + y:\n    case 1 + 2j if a - b:\n        z = a * b\n", arith, []string{"1:+>-", "2:+>-", "2:->+", "3:*>/"}},
		{"soft keywords as names", "y = match - 1 + case * 2\n", arith, []string{"1:->+", "1:+>-", "1:*>/"}},
	})
}

// Two equal keys in one mapping pattern do not compile, so keys are left alone.
func TestPythonSites_FIH_V1_003_MappingPatternKeys(t *testing.T) {
	pythonRunSiteCases(t, []pythonSiteCase{
		{"integer keys", "match x:\n    case {1: a, 2: b}:\n        pass\n", nil, nil},
		{"boolean keys", "match x:\n    case {True: a, False: b}:\n        pass\n", nil, nil},
		{"complex keys", "match x:\n    case {1 + 2j: a, 1 - 2j: b}:\n        pass\n", nil, nil},
		{"values stay", "match x:\n    case {1: 5, 2: [6, {3: 7}], **r}:\n        pass\n", nil, []string{"2:5>6", "2:6>7", "2:7>8"}},
		{"nested in a class pattern", "match x:\n    case P(a={1: 5, 2: 6}, b=3):\n        pass\n", nil, []string{"2:5>6", "2:6>7", "2:3>4"}},
		{"guard and body stay", "match x:\n    case {1: a} if a in {8: 9}:\n        y = {1: 2}\n", nil, []string{"2:8>9", "2:9>10", "3:1>2", "3:2>3"}},
		{"case as a name", "case = {1: 2}\n", nil, []string{"1:1>2", "1:2>3"}},
	})
}

func TestPythonSites_FIH_V1_003_FormattedStrings(t *testing.T) {
	pythonRunSiteCases(t, []pythonSiteCase{
		{"raw backslash before field", "a = rf'\\{c}'\nx = 1\n", nil, []string{"2:1>2"}},
		{"backslash before field", "a = f'\\{c}'\nx = 1\n", nil, []string{"2:1>2"}},
		{"raw backslash before doubled braces", "a = rf\"\\{{{n}\\}}\"\nx = 1\n", nil, []string{"2:1>2"}},
		{"raw backslash before one doubled brace", "a = rf\"\\{{\"\nx = 1\n", nil, []string{"2:1>2"}},
		{"template string", "a = tr'\\{{'\nx = 1\n", nil, []string{"2:1>2"}},
		{"escaped backslash before field", "a = f'\\\\{c}'\nx = 1\n", nil, []string{"2:1>2"}},
		{"named character", "a = f'\\N{DIGIT ONE}{c}'\nx = 1\n", nil, []string{"2:1>2"}},
		{"raw named character is a field", "a = rf'\\N{c}'\nx = 1\n", nil, []string{"2:1>2"}},
		{"backslash before field in a format spec", "a = rf'{c:\\{w}}'\nx = 1\n", nil, []string{"2:1>2"}},
		{"code between two raw strings", "x = rf'''\\{{'''\ny = 1\nz = '''} a < b '''\n", nil, []string{"2:1>2"}},
		{"newline in a field", "a = f'{\nb < 2\n}'\nx = 1\n", nil, []string{"4:1>2"}},
		{"newline after a conversion", "a = f'{b!r\n}'\nx = 1\n", nil, []string{"3:1>2"}},
		{"newline and comment in a field", "a = f\"{b # }\n}\"\nx = 1\n", nil, []string{"3:1>2"}},
	})
	for _, bad := range []string{"a = f'{b\n", "a = f'{b:d\nc}'\n", "a = f'x\n'", "a = rf'\\}'\n"} {
		if sites, err := pythonSites("bad.py", []byte(bad), lineSet{1: true}, operatorFamilies); err == nil || len(sites) != 0 {
			t.Errorf("%q: got %+v, %v, want an error", bad, sites, err)
		}
	}
}

// Code that never runs, or whose value nothing reads, holds no useful fault.
func TestPythonSites_FIH_V1_003_NoEffect(t *testing.T) {
	pythonRunSiteCases(t, []pythonSiteCase{
		{"signature annotations", "def f(a: L[2], *b: L[3], c: L[4] = 5, d=6) -> L[7]:\n    return 8\n", nil, []string{"1:5>6", "1:6>7", "2:8>9"}},
		{"lambda default before an annotation", "def f(a=lambda x, y: 1, b: L[2] = 3): return 4\n", nil, []string{"1:1>2", "1:3>4", "1:4>5"}},
		{"nested lambda default", "def f(a=lambda x=lambda: 1, y=2: 3, b: L[4] = 5): return 6\n", nil, []string{"1:1>2", "1:2>3", "1:3>4", "1:5>6", "1:6>7"}},
		{"type parameters", "def f[T: L[1]](a=2): pass\nclass C[T: L[3]](B[4]): pass\n", nil, []string{"1:2>3", "2:4>5"}},
		{"variable annotations", "b: L[4] = 5\nself.x[6].y: L[7]\n(z): L[8] = 9\n", nil, []string{"1:5>6", "2:6>7", "3:9>10"}},
		{"soft keyword annotations", "match: L[1] = 2\ncase.x: L[3] = 4\n", nil, []string{"1:2>3", "2:4>5"}},
		{"type alias", "type A[T] = L[1]\ntype = 2\n", nil, []string{"2:2>3"}},
		{"not annotations", "x = a[1:2]\ny = {3: 4}\nif a[5]: z = 6\nelse: z = 7\nmatch (x): \n    case [a]: z = 8\n", nil,
			[]string{"1:1>2", "1:2>3", "2:3>4", "2:4>5", "3:5>6", "3:6>7", "4:7>8", "6:8>9"}},
		{"type checking block", "if TYPE_CHECKING:\n    foo()\n\n    if a:\n        x = 1\n# c\n    y = 2\nelse:\n    bar()\n", nil, []string{"9:bar()>pass"}},
		{"qualified type checking block", "if typing.TYPE_CHECKING:\n    x = 1\ny = 2\n", nil, []string{"3:2>3"}},
		{"type checking with a condition stays", "if not TYPE_CHECKING:\n    x = 1\n", nil, []string{"1:not >", "2:1>2"}},
		{"one line type checking block", "if TYPE_CHECKING: x = 1\ny = 2\n", nil, []string{"2:2>3"}},
		{"overload", "class C:\n    @overload\n    @deco(1)\n    def f(self, a=2) -> L[3]:\n        x = 4\n    @typing.overload\n    async def f(self, a=5): ...\n    def f(self, a=6):\n        return 7\n", nil,
			[]string{"3:1>2", "8:6>7", "9:7>8"}},
		{"overload with arguments stays", "@overload(1)\ndef f(): return 2\n", nil, []string{"1:1>2", "2:2>3"}},
		{"constant false blocks", "if False:\n    x = 1\nelif 0:\n    x = 2\nelse:\n    x = 3\nwhile 0:\n    x = 4\n", nil,
			[]string{"1:False>True", "3:0>1", "6:3>4", "7:0>1"}},
		{"constant true block stays", "if 1:\n    x = 2\n", nil, []string{"1:1>2", "2:2>3"}},
	})
}

// Git ends a line at \n only, although Python also ends one at a lone \r.
func TestPythonSites_FIH_V1_003_LineEnds(t *testing.T) {
	pythonRunSiteCases(t, []pythonSiteCase{
		{"lone carriage return", "a = 1\rb = 2\nc = 3\n", nil, []string{"1:1>2", "1:2>3", "2:3>4"}},
		{"carriage return and newline", "a = 1\r\nb = 2\r\n", nil, []string{"1:1>2", "2:2>3"}},
		{"in strings and continuations", "a = '''\r''' + \\\r1\nb = f'''{\r1:\r}\\\r'''\nc = 'x\\\ry'\nd = 2\n", nil, []string{"1:1>2", "4:2>3"}},
		{"calls between carriage returns", "# x\rfoo()\rbar()\n", nil, []string{"1:foo()>pass", "1:bar()>pass"}},
	})
}

// Without its `not`, a line that starts with a joining backslash takes its
// indentation from the next line, which is an error at the top level.
func TestPythonSites_FIH_V1_003_NotBeforeContinuation(t *testing.T) {
	pythonRunSiteCases(t, []pythonSiteCase{
		{"at the line start", "not \\\n    x\n", nil, nil},
		{"inside a line", "y = not \\\n    x\n", nil, []string{"1:not >"}},
	})
}

func TestPythonSites_FIH_V1_003_StatementRemovalKeepsBindings(t *testing.T) {
	// Without the walrus, nonlocal has no binding and the file does not compile.
	pythonRunSiteCases(t, []pythonSiteCase{
		{"walrus", "def f():\n    g(x := y)\n    def h():\n        nonlocal x\n", nil, nil},
	})
}

func TestPythonSites_FIH_V1_003_UnbalancedBrackets(t *testing.T) {
	for _, bad := range []string{"f(1\n", "x = 1)\n", "x = (1]\n"} {
		if sites, err := pythonSites("bad.py", []byte(bad), lineSet{1: true}, operatorFamilies); err == nil || len(sites) != 0 {
			t.Errorf("%q: got %+v, %v, want an error", bad, sites, err)
		}
	}
}

// growsLinearly fails when the time of run grows much faster than its input. A run within limit is
// fine. A slower one may only be on a busy machine, so a quarter of the input is timed beside the
// whole again: a linear run takes about four times as long, a quadratic one sixteen.
func growsLinearly(t *testing.T, label string, limit time.Duration, run func(divisor int)) {
	t.Helper()
	timed := func(divisor int) time.Duration {
		start := time.Now()
		run(divisor)
		return time.Since(start)
	}
	if timed(1) <= limit {
		return
	}
	quarter, whole := timed(4), timed(1)
	if whole > limit && whole > 8*quarter {
		t.Fatalf("%s took %s, a quarter of it %s", label, whole, quarter)
	}
}

// Run time must grow with the file, not with its square.
func TestPythonSites_FIH_V1_003_LinearTime(t *testing.T) {
	const size = 2 << 20
	sources := map[string]func(size int) string{
		"operators": func(size int) string { return strings.Repeat("x = (a+b-c*d/e, -a, a<b)\n", size/26) },
		"nested lambda defaults": func(size int) string {
			return "x = " + strings.Repeat("lambda a=", size/12) + "1" + strings.Repeat(": 1", size/12) + "\n"
		},
		"calls and definitions": func(size int) string { return strings.Repeat("def f(a: b = 1):\n  g(a)\n", size/25) },
	}
	for label, text := range sources {
		growsLinearly(t, label, 30*time.Second, func(divisor int) {
			src := []byte(text(size / divisor))
			sites, err := pythonSites("big.py", src, pythonAllLines(src), operatorFamilies)
			if err != nil || len(sites) == 0 {
				t.Fatalf("%s: %d sites, %v", label, len(sites), err)
			}
		})
	}
}

// pythonParseSources are sources whose every fault must still compile. minor is
// the first Python 3 release that accepts the source.
var pythonParseSources = []struct {
	label string
	minor int
	src   string
}{
	{"integer attributes", 9, `y = 0xFF.to_bytes(1, "big") + 0x10 .real
x = 0b101.bit_count(0o17.real, 0x1F)
`},
	{"expressions", 9, `import os
@deco(1 + 2, flag=True)
def calc(p, /, q=1 + 2, *args, k: int = 3, **kw) -> "list[int]":
    """doc 1 + 2"""
    u = (-p, +q, p * -q, ~k, p - -q, p+-q, not(p), not q)
    u2 = [*args, *u, {**kw}, p if not q else k]
    if p < q <= k and not kw or p is not q and p not in u:
        log.info(p + 1)
        builder().with_x(1).build()  # done
    elif not \
            q: pass
    while True:
        os.getcwd()
        break
    lam = lambda a, b=1 + 2, *r, **s: a - b * 0x1f / 0o17
    calc(*args, 1_000, **kw)
    x = u[1:2, ::3]; y = 1if p else 2
    assert not (p == q), 'a' + "b"
    return p*q/k-1+2 != 9223372036854775807
async def co(a):
    print(await a, 1 > 2 >= 3)
    async with a as b, a: await b(1 - 2)
    return [i async for i in a if not i and i > 1]
def gen(x):
    send((yield))
    use(z := x)
    y = yield x - 1
    def inner():
        nonlocal y, z
        y += 1
    return y
class C(Base, metaclass=M):
    n: int = 1
    def f(self): super().f(1)
try: f()
except (A, B) as e: raise E(1) from e
finally: g(0)
match = case = type = 4
type(match); print(match - 1 + case * 2 / type)
match(1)
case[0] = 1 .real
del match, case
print >> x, 1
not \
    x
`},
	{"match statements", 10, `match x:
    case -1: pass
    case -1 | -2.5 | 3: a = 1
    case -1 + 2j | 1 - 2j: pass
    case *r, 1: pass
    case [1, *_] | (2, 3): f(1)
    case {1: a, 2: b}: pass
    case {True: a, False: b, None: c}: pass
    case {-1: a, 0: b, 1 + 2j: c, 1 - 2j: d, 'k': 1, **rest}: pass
    case P(1, a={1: 5, 2: 6}, b=True) if not a and b < 1: pass
    case True | False: pass
    case _: pass
match *a, b:
    case _: g()
match -x:
    case _: g()
match not x:
    case _: g()
match not -x + 1:
    case _: g()
match (x) * 2, 1:
    case _: g()
match - 1 * 2
match(x)
case: int = 1
`},
	{"except star and type parameters", 12, `def f[T: L[1], *Ts, **P](a: T = 1, *b: *Ts) -> L[2]: return a + 1
class C[T: (int, str)](B[1]): x: L[2] = 3
type A[T] = L[1] | T
try: f()
except* E: g(1)
x: tuple[*Ts] = a[*b, 1]
`},
	{"formatted strings", 12, `a = rf'\{c}' ; x = 1
b = rf"\{{{n}\}}"
c = f'{
  a + 1 # note }
}' + g(1 + 2)
d = f"{f'{a:{1 + 2}d}'!r:>{w}} {'}'} {a['b']} \N{DIGIT ONE}"
e = f'''{
a:
}''' ; y = 1 < 2
f(1)
`},
	{"template strings", 14, `a = tr'\{{' ; x = 1
b = t"{a + 1!r:>{w}}"
f(1)
`},
}

const pythonParseScript = `
import ast, json, sys, warnings
warnings.simplefilter("ignore")
bad = []
for i, source in enumerate(json.load(sys.stdin)):
    try:
        ast.parse(source)
        # Duplicate mapping keys and a nonlocal without a binding fail only here.
        compile(source, "fault.py", "exec", dont_inherit=True)
    except (SyntaxError, ValueError) as e:
        bad.append({"index": i, "error": "%s: %s" % (type(e).__name__, e)})
json.dump({"minor": sys.version_info[1], "bad": bad}, sys.stdout)
`

// Every fault must leave a file Python accepts: one that no longer parses fails
// every test that imports it and so says nothing about test selection.
func TestPythonSites_FIH_V1_003_FaultsStillParse(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("SKIPPED, NOTHING PROVED: python3 is not on PATH, so no fault was checked to still parse")
	}
	for _, c := range pythonParseSources {
		t.Run(strings.ReplaceAll(c.label, " ", "_"), func(t *testing.T) {
			src := []byte(c.src)
			sites, err := pythonSites("parse.py", src, pythonAllLines(src), operatorFamilies)
			if err != nil {
				t.Fatal(err)
			}
			pythonAssertSitesValid(t, "parse.py", src, sites)
			if len(sites) == 0 {
				t.Fatal("no sites, so nothing was checked")
			}
			sources := []string{c.src}
			for _, s := range sites {
				sources = append(sources, c.src[:s.Offset]+s.After+c.src[s.Offset+len(s.Before):])
			}
			in, err := json.Marshal(sources)
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(python, "-I", "-c", pythonParseScript)
			cmd.Stdin = bytes.NewReader(in)
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("python3: %v\n%s", err, stderr.String())
			}
			var got struct {
				Minor int
				Bad   []struct {
					Index int
					Error string
				}
			}
			if err := json.Unmarshal(out, &got); err != nil {
				t.Fatal(err)
			}
			if got.Minor < c.minor {
				t.Skipf("SKIPPED, NOTHING PROVED: %s is Python 3.%d and this source needs 3.%d", python, got.Minor, c.minor)
			}
			for _, b := range got.Bad {
				if b.Index == 0 {
					t.Fatalf("the unchanged source does not compile: %s", b.Error)
				}
				s := sites[b.Index-1]
				t.Errorf("line %d: %q to %q: %s", s.Line, s.Before, s.After, b.Error)
			}
			t.Logf("Python 3.%d checked %d faults", got.Minor, len(sites))
		})
	}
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
	for _, c := range pythonParseSources {
		seeds = append(seeds, []byte(c.src))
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

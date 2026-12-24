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

func rubyAllLines(src []byte) lineSet {
	n := 1 + bytes.Count(src, []byte("\n"))
	out := make(lineSet, n)
	for i := 1; i <= n; i++ {
		out[i] = true
	}
	return out
}

func rubyAssertSitesValid(t *testing.T, path string, src []byte, sites []fault) {
	t.Helper()
	for i, s := range sites {
		if s.Path != path {
			t.Fatalf("site %d path = %q, want %q", i, s.Path, path)
		}
		if s.ID != "" || s.Category != "" || s.Revert != nil || s.FlowReaching {
			t.Fatalf("site %d has unexpected extra fields: %+v", i, s)
		}
		if s.Before == "" || s.Before == s.After {
			t.Fatalf("site %d invalid before/after: %+v", i, s)
		}
		if s.Offset < 0 || s.Offset+len(s.Before) > len(src) {
			t.Fatalf("site %d offset out of bounds: %+v (len=%d)", i, s, len(src))
		}
		if got := string(src[s.Offset : s.Offset+len(s.Before)]); got != s.Before {
			t.Fatalf("site %d src[%d:%d] = %q, want %q", i, s.Offset, s.Offset+len(s.Before), got, s.Before)
		}
		wantLine := 1 + bytes.Count(src[:s.Offset], []byte("\n"))
		if s.Line != wantLine {
			t.Fatalf("site %d line = %d, want %d (%+v)", i, s.Line, wantLine, s)
		}
		if i > 0 {
			prev := sites[i-1]
			if prev.Offset > s.Offset || (prev.Offset == s.Offset && prev.Operator >= s.Operator) {
				t.Fatalf("sites not strictly sorted at %d: %+v then %+v", i, prev, s)
			}
		}
	}
}

func rubyMustIndex(t *testing.T, src, needle string) int {
	t.Helper()
	idx := strings.Index(src, needle)
	if idx < 0 {
		t.Fatalf("needle %q not found in %q", needle, src)
	}
	return idx
}

func TestRubySites_FIH_V1_003(t *testing.T) {
	raw := "def check(a, b)\n" +
		"  if a < b && !ok?(a)\n" +
		"    logger.info(a + 1) # trailing\n" +
		"  end\n" +
		"  a == b || true\n" +
		"end\n"
	src := []byte(raw)
	all := lineSet{2: true, 3: true, 5: true}
	sites, err := rubySites("app/check.rb", src, all, operatorFamilies)
	if err != nil {
		t.Fatal(err)
	}
	rubyAssertSitesValid(t, "app/check.rb", src, sites)

	want := []fault{
		{Path: "app/check.rb", Line: 2, Offset: rubyMustIndex(t, raw, "< b"), Before: "<", After: ">=", Operator: "relational-swap"},
		{Path: "app/check.rb", Line: 2, Offset: rubyMustIndex(t, raw, "&&"), Before: "&&", After: "||", Operator: "boolean-negation"},
		{Path: "app/check.rb", Line: 2, Offset: rubyMustIndex(t, raw, "!ok?"), Before: "!", After: "", Operator: "boolean-negation"},
		{Path: "app/check.rb", Line: 3, Offset: rubyMustIndex(t, raw, "logger.info(a + 1)"), Before: "logger.info(a + 1)", After: "nil", Operator: "statement-removal"},
		{Path: "app/check.rb", Line: 3, Offset: rubyMustIndex(t, raw, "+ 1"), Before: "+", After: "-", Operator: "arithmetic-swap"},
		{Path: "app/check.rb", Line: 3, Offset: rubyMustIndex(t, raw, "1)"), Before: "1", After: "2", Operator: "constant-replacement"},
		{Path: "app/check.rb", Line: 5, Offset: rubyMustIndex(t, raw, "== b"), Before: "==", After: "!=", Operator: "relational-swap"},
		{Path: "app/check.rb", Line: 5, Offset: rubyMustIndex(t, raw, "|| true"), Before: "||", After: "&&", Operator: "boolean-negation"},
		{Path: "app/check.rb", Line: 5, Offset: rubyMustIndex(t, raw, "true"), Before: "true", After: "false", Operator: "constant-replacement"},
	}
	if !reflect.DeepEqual(sites, want) {
		t.Fatalf("sites mismatch:\ngot:  %+v\nwant: %+v", sites, want)
	}

	// Changed-line filter: sites outside changed lines are skipped.
	only5, err := rubySites("app/check.rb", src, lineSet{5: true}, operatorFamilies)
	if err != nil {
		t.Fatal(err)
	}
	rubyAssertSitesValid(t, "app/check.rb", src, only5)
	if !reflect.DeepEqual(only5, want[6:]) {
		t.Fatalf("line 5 sites = %+v, want %+v", only5, want[6:])
	}

	// Family filter: only requested families are emitted.
	relOnly, err := rubySites("app/check.rb", src, all, []string{"relational-swap"})
	if err != nil {
		t.Fatal(err)
	}
	rubyAssertSitesValid(t, "app/check.rb", src, relOnly)
	if !reflect.DeepEqual(relOnly, []fault{want[0], want[6]}) {
		t.Fatalf("relational-swap filter = %+v", relOnly)
	}
}

func TestRubySites_FIH_V1_003_RelationalAndArithmetic(t *testing.T) {
	raw := strings.Join([]string{
		"r1 = a < b",
		"r2 = a >= b",
		"r3 = a > b",
		"r4 = a <= b",
		"r5 = a == b",
		"r6 = a != b",
		"r7 = a<b",
		"a1 = x + y",
		"a2 = x - y",
		"a3 = x * y",
		"a4 = x / y",
		"a5 = x*y",
		// Skipped comparisons, shifts, ranges, arrows, unary, compound, strings, definitions, symbols:
		"s1 = a === b",
		"s2 = a =~ b",
		"s3 = a !~ b",
		"s4 = a <=> b",
		"s5 = a.equal?(b) && a.eql?(b)",
		"s6 = -x + +y",
		"s7 = \"hi\" + name",
		"s8 = name + '!'",
		"x += y; x -= y; x *= y; x /= y",
		"s9 = a << b; s10 = a >> b; s11 = a ** b; s12 = a % b",
		"s13 = (a..b); s14 = (a...b); fn = ->(v) { { key => v } }",
		"foo -1",
		"foo *args",
		"class Sub < Base; class << self; def +(o); end; def ==(o); end; end; end",
		"syms = [:+ , :<=>, :==]",
	}, "\n") + "\n"
	src := []byte(raw)
	sites, err := rubySites("ops.rb", src, rubyAllLines(src), []string{"relational-swap", "arithmetic-swap"})
	if err != nil {
		t.Fatal(err)
	}
	rubyAssertSitesValid(t, "ops.rb", src, sites)

	want := []fault{
		{Path: "ops.rb", Line: 1, Offset: rubyMustIndex(t, raw, "< b"), Before: "<", After: ">=", Operator: "relational-swap"},
		{Path: "ops.rb", Line: 2, Offset: rubyMustIndex(t, raw, ">= b"), Before: ">=", After: "<", Operator: "relational-swap"},
		{Path: "ops.rb", Line: 3, Offset: rubyMustIndex(t, raw, "> b"), Before: ">", After: "<=", Operator: "relational-swap"},
		{Path: "ops.rb", Line: 4, Offset: rubyMustIndex(t, raw, "<= b"), Before: "<=", After: ">", Operator: "relational-swap"},
		{Path: "ops.rb", Line: 5, Offset: rubyMustIndex(t, raw, "== b"), Before: "==", After: "!=", Operator: "relational-swap"},
		{Path: "ops.rb", Line: 6, Offset: rubyMustIndex(t, raw, "!= b"), Before: "!=", After: "==", Operator: "relational-swap"},
		{Path: "ops.rb", Line: 7, Offset: rubyMustIndex(t, raw, "a<b") + 1, Before: "<", After: ">=", Operator: "relational-swap"},
		{Path: "ops.rb", Line: 8, Offset: rubyMustIndex(t, raw, "+ y"), Before: "+", After: "-", Operator: "arithmetic-swap"},
		{Path: "ops.rb", Line: 9, Offset: rubyMustIndex(t, raw, "- y"), Before: "-", After: "+", Operator: "arithmetic-swap"},
		{Path: "ops.rb", Line: 10, Offset: rubyMustIndex(t, raw, "* y"), Before: "*", After: "/", Operator: "arithmetic-swap"},
		{Path: "ops.rb", Line: 11, Offset: rubyMustIndex(t, raw, "/ y"), Before: "/", After: "*", Operator: "arithmetic-swap"},
		{Path: "ops.rb", Line: 12, Offset: rubyMustIndex(t, raw, "x*y") + 1, Before: "*", After: "/", Operator: "arithmetic-swap"},
		{Path: "ops.rb", Line: 18, Offset: rubyMustIndex(t, raw, "+ +y"), Before: "+", After: "-", Operator: "arithmetic-swap"},
	}
	if !reflect.DeepEqual(sites, want) {
		t.Fatalf("relational/arithmetic sites:\ngot:  %+v\nwant: %+v", sites, want)
	}
}

func TestRubySites_FIH_V1_003_BooleanAndConstants(t *testing.T) {
	raw := strings.Join([]string{
		"b1 = a && b",
		"b2 = a || b",
		"b3 = a and b",
		"b4 = a or b",
		"b5 = !ready",
		"b6 = not ready",
		// Skipped boolean forms:
		"b7 = !!ready; a &&= b; a ||= b; obj&.run(&block); items.each { |x, y| x }; items.each { || }",
		"b8 = (a != b) ? (a !~ /z/) : nil",
		// Constants:
		"c1 = true",
		"c2 = false",
		"c3 = [0, 42, 1_000, 0xff, 0b101, 0o77]",
		// Skipped constants:
		"c4 = { true: :true, false: :false }",
		"c5 = obj.true; c6 = obj.false",
		"c7 = [0755, 1.5, 1e3, 3r, 4i, 2.5r, 9223372036854775807, 9223372036854775808]",
	}, "\n") + "\n"
	src := []byte(raw)

	boolSites, err := rubySites("bc.rb", src, rubyAllLines(src), []string{"boolean-negation"})
	if err != nil {
		t.Fatal(err)
	}
	rubyAssertSitesValid(t, "bc.rb", src, boolSites)
	wantBool := []fault{
		{Path: "bc.rb", Line: 1, Offset: rubyMustIndex(t, raw, "&& b"), Before: "&&", After: "||", Operator: "boolean-negation"},
		{Path: "bc.rb", Line: 2, Offset: rubyMustIndex(t, raw, "|| b"), Before: "||", After: "&&", Operator: "boolean-negation"},
		{Path: "bc.rb", Line: 3, Offset: rubyMustIndex(t, raw, "and b"), Before: "and", After: "or", Operator: "boolean-negation"},
		{Path: "bc.rb", Line: 4, Offset: rubyMustIndex(t, raw, "or b"), Before: "or", After: "and", Operator: "boolean-negation"},
		{Path: "bc.rb", Line: 5, Offset: rubyMustIndex(t, raw, "!ready"), Before: "!", After: "", Operator: "boolean-negation"},
		{Path: "bc.rb", Line: 6, Offset: rubyMustIndex(t, raw, "not ready"), Before: "not ", After: "", Operator: "boolean-negation"},
	}
	if !reflect.DeepEqual(boolSites, wantBool) {
		t.Fatalf("boolean sites:\ngot:  %+v\nwant: %+v", boolSites, wantBool)
	}

	constSites, err := rubySites("bc.rb", src, rubyAllLines(src), []string{"constant-replacement"})
	if err != nil {
		t.Fatal(err)
	}
	rubyAssertSitesValid(t, "bc.rb", src, constSites)
	wantConst := []fault{
		{Path: "bc.rb", Line: 9, Offset: rubyMustIndex(t, raw, "= true") + 2, Before: "true", After: "false", Operator: "constant-replacement"},
		{Path: "bc.rb", Line: 10, Offset: rubyMustIndex(t, raw, "= false") + 2, Before: "false", After: "true", Operator: "constant-replacement"},
		{Path: "bc.rb", Line: 11, Offset: rubyMustIndex(t, raw, "[0,") + 1, Before: "0", After: "1", Operator: "constant-replacement"},
		{Path: "bc.rb", Line: 11, Offset: rubyMustIndex(t, raw, "42,"), Before: "42", After: "43", Operator: "constant-replacement"},
		{Path: "bc.rb", Line: 11, Offset: rubyMustIndex(t, raw, "1_000,"), Before: "1_000", After: "1001", Operator: "constant-replacement"},
		{Path: "bc.rb", Line: 11, Offset: rubyMustIndex(t, raw, "0xff,"), Before: "0xff", After: "256", Operator: "constant-replacement"},
		{Path: "bc.rb", Line: 11, Offset: rubyMustIndex(t, raw, "0b101,"), Before: "0b101", After: "6", Operator: "constant-replacement"},
		{Path: "bc.rb", Line: 11, Offset: rubyMustIndex(t, raw, "0o77]"), Before: "0o77", After: "64", Operator: "constant-replacement"},
	}
	if !reflect.DeepEqual(constSites, wantConst) {
		t.Fatalf("constant sites:\ngot:  %+v\nwant: %+v", constSites, wantConst)
	}
}

func TestRubySites_FIH_V1_003_StatementRemoval(t *testing.T) {
	raw := strings.Join([]string{
		"  audit.record.flush(a, b) # comment",
		"  notify()",
		// Skipped statement-removal forms:
		"  super(a)",
		"  yield(a)",
		"  raise(err)",
		"  require('json')",
		"  require_relative('helper')",
		"  def helper(a)",
		"    work(a) if ready",
		"    work(a) unless done",
		"    work(a) while running",
		"    work(a) until stopped",
		"    work(a) rescue nil",
		"    work(a) { |x| x }",
		"    work(a) do |x|",
		"      x",
		"    end",
		"    chain(a)",
		"      .next_step(b)",
		"    safe_chain(a)",
		"      &.next_step(b)",
		"    first(a); second(b)",
		"    bare_call a, b",
		"    spaced (a)",
		"    arr = [",
		"      inside_brackets(a)",
		"    ]",
		"    multi(",
		"      a",
		"    )",
		"  end",
	}, "\n") + "\n"
	src := []byte(raw)
	sites, err := rubySites("stmt.rb", src, rubyAllLines(src), []string{"statement-removal"})
	if err != nil {
		t.Fatal(err)
	}
	rubyAssertSitesValid(t, "stmt.rb", src, sites)

	want := []fault{
		{Path: "stmt.rb", Line: 1, Offset: rubyMustIndex(t, raw, "audit.record.flush(a, b)"), Before: "audit.record.flush(a, b)", After: "nil", Operator: "statement-removal"},
		{Path: "stmt.rb", Line: 2, Offset: rubyMustIndex(t, raw, "notify()"), Before: "notify()", After: "nil", Operator: "statement-removal"},
	}
	if !reflect.DeepEqual(sites, want) {
		t.Fatalf("statement-removal sites:\ngot:  %+v\nwant: %+v", sites, want)
	}
}

func TestRubySites_FIH_V1_003_LiteralsAndCommentsSkipped(t *testing.T) {
	raw := strings.Join([]string{
		"# a < b && true + 1 || !x",
		"=begin",
		"a < b && true + 1 || !x",
		"foo(1)",
		"=end",
		"s1 = 'a < b && true + 1'",
		"s2 = \"a < b #{inner_a + 1 && \"nested #{2 + 3}\" || true} && false\"",
		"s3 = `echo #{1 + 2} && true`",
		"p1 = %q(a < b && (1 + 2) || true)",
		"p2 = %Q[a < b #{1 + 2} && [true]]",
		"p3 = %w{true false 1 + 2}",
		"p4 = %W<a #{1 + 2} true>",
		"p5 = %i(true false)",
		"p6 = %I(true #{1 + 2})",
		"p7 = %r{a + 1 / #{2 + 3} && true}imx",
		"p8 = %x(true && false #{1 + 2})",
		"p9 = %s|a + 1 && true|",
		"p10 = %(bare #{1 + 2} && (true || false))",
		"sym1 = :true; sym2 = :\"a + 1 #{2 + 3}\"; sym3 = :'a < b'",
		"ch1 = ?a; ch2 = ?\\n; ch3 = ?\\u{0041}",
		"rx = /a + 1 && #{2 < 3} || true/i",
		"h = [<<A, <<-B, <<~'C', <<\"D\"]",
		"a < b && #{1 + 2} || true",
		"A",
		"  a < b && true + 1",
		"  B",
		"    a < b && #{1 + 2} || true",
		"  C",
		"a + 1 && true",
		"D",
		"real_flag = x == y",
		"__END__",
		"after_end = a < b && true + 1",
		"unterminated = \"still ignored after __END__",
	}, "\n") + "\n"
	src := []byte(raw)
	sites, err := rubySites("literals.rb", src, rubyAllLines(src), operatorFamilies)
	if err != nil {
		t.Fatal(err)
	}
	rubyAssertSitesValid(t, "literals.rb", src, sites)

	want := []fault{
		{
			Path:     "literals.rb",
			Line:     1 + bytes.Count(src[:rubyMustIndex(t, raw, "== y")], []byte("\n")),
			Offset:   rubyMustIndex(t, raw, "== y"),
			Before:   "==",
			After:    "!=",
			Operator: "relational-swap",
		},
	}
	if !reflect.DeepEqual(sites, want) {
		t.Fatalf("literals/comments sites:\ngot:  %+v\nwant: %+v", sites, want)
	}
}

func TestRubySites_FIH_V1_003_ErrorsAndAmbiguousConstructs(t *testing.T) {
	// Empty input succeeds with zero sites.
	if sites, err := rubySites("empty.rb", nil, lineSet{1: true}, operatorFamilies); err != nil || len(sites) != 0 {
		t.Fatalf("empty input: sites=%v err=%v", sites, err)
	}

	cases := map[string]string{
		"unterminated double string":     "a = \"hello\nx = 1 + 2\n",
		"unterminated single string":     "a = 'hello\nx = 1 + 2\n",
		"unterminated backtick":          "a = `echo hi\n",
		"unterminated interpolation":     "a = \"#{1 + 2\"\n",
		"unterminated percent":           "a = %Q(hello (world)\n",
		"unterminated regexp":            "a = /abc\n",
		"unterminated quoted symbol":     "a = :\"sym\n",
		"unterminated heredoc":           "a = <<EOF\nhello\n",
		"unterminated heredoc at EOF":    "a = <<EOF",
		"unterminated =begin":            "=begin\ncomment\n",
		"unterminated char escape":       "a = ?\\",
		"unterminated unicode char":      "a = ?\\u{123",
		"ambiguous slash after ident":    "foo /x/\n",
		"ambiguous heredoc after ident":  "foo <<A\nA\n",
		"ambiguous percent after ident":  "foo %(a)\n",
		"ambiguous question after ident": "foo ?a\n",
		"unexpected ASCII control byte":  "a = \x01 + 1\n",
		"invalid utf8 outside literal":   "a = \xff + 1\n",
	}
	for name, raw := range cases {
		src := []byte(raw)
		sites, err := rubySites("bad.rb", src, rubyAllLines(src), operatorFamilies)
		if err == nil || len(sites) != 0 {
			t.Fatalf("%s: expected error and no sites, got sites=%+v err=%v", name, sites, err)
		}
	}
}

// rubyCases holds small sources with every site they may give, as
// `line:before>after`. TestRubySites_FIH_V1_003_FaultsParse gives the same
// sources to a real Ruby, so they must be valid programs.
var rubyCases = []struct {
	name string
	raw  string
	want []string
}{
	{"heredoc argument", "log(<<~A)\n  hello there\nA\nafter(x)\n", []string{"4:after(x)>nil"}},
	{"two heredoc arguments", "f(<<A, <<~'B')\ntrue\nA\n  a + b\nB\n", nil},
	{"method on a heredoc argument", "eval(<<~A.strip)\n  1\nA\n", nil},
	{"heredoc in an interpolated argument", "log(\"#{<<~A}\")\n  true\nA\n", nil},
	{"heredoc and an escaped newline", "log(<<A, \\\ntrue && 1\nA\n  x)\n", nil},
	{"heredoc and an escaped newline in a string", "log(<<A, \"x\\\ntrue && 1\nA\ny\")\n", nil},
	{"heredoc keeps other sites", "log(x + y, <<~A)\n  1\nA\n", []string{"1:+>-"}},

	{"word list after a label", "foo(a: %w[true 1])\n", []string{"1:foo(a: %w[true 1])>nil"}},
	{"regexp after a label", "f m: /a + b && true/\n", nil},
	{"empty regexp after a label", "f name: //\nx = 1\n", []string{"2:1>2"}},
	{"quotes in a regexp after a label", "h = { a: /it's/, b: true }\n", []string{"1:true>false"}},
	{"heredoc after a label", "f(m: <<~A)\n  a == b && 1\nA\n", nil},
	{"character after a label", "h = { a: ?\", b: 1 }\n", []string{"1:1>2"}},
	{"signs after a label", "h = {a:-1, b:+2}\n", []string{"1:1>2", "1:2>3"}},
	{"label before a line break", "f(a:\n  %w[true])\n", nil},
	{"keyword label", "f(if: %w[true], true: 1)\n", []string{"1:1>2", "1:f(if: %w[true], true: 1)>nil"}},
	{"keyword parameters", "def f(a:, b: %w[1], c: 2)\n  a\nend\n", []string{"1:2>3"}},
	{"value on the line after a label", "f a:\n  g(x)\n", nil},
	{"ternary without spaces", "x = 1\ny = x ? x:2\nz = x ? true:x\nw = x ? x+x:x\n",
		[]string{"1:1>2", "2:2>3", "3:true>false", "4:+>-"}},
	{"label inside a ternary", "y = x ? f(a: %w[1]) : f(b: /2 + 1/)\n", nil},

	{"alias of operators", "class A\n  alias eql? ==\n\n  private\n\n  alias add +\n  foo(x)\n  alias div /\n  alias / div\n  alias == eql?\nend\n",
		[]string{"7:foo(x)>nil"}},
	{"alias of symbols and globals", "class A\n  alias :add :+\n  alias $new $stdout\n  alias true? !\n  alias end true\n  X = 1\nend\n",
		[]string{"6:1>2"}},
	{"undef of operators", "class A\n  undef ==, +\n  undef <<, /,\n    %, true\n  X = 1\nend\n", []string{"5:1>2"}},

	{"word list after a constant", "x = Array %w[true false]\n", nil},
	{"heredoc after a constant", "x = Foo <<~X\n  true\nX\n", nil},
	{"constant operands", "x = A / B\ny = A * 2\nz = A<<B\n", []string{"1:/>*", "2:*>/", "2:2>3"}},
	{"word list after def parameters", "def f(a) %w[true 1] end\n", nil},

	{"byte order mark before a comment", "\ufeff=begin\ntrue && 1\n=end\nx = 1\n", []string{"4:1>2"}},
	{"byte order mark before require", "\ufeffrequire(\"a\")\n", nil},
	{"byte order mark before a call", "\ufefffoo(x)\n", []string{"1:foo(x)>nil"}},

	{"dollar before a closing brace", "x = %r{a#$}\ny = 1\n", []string{"2:1>2"}},
	{"dollar before a closing parenthesis", "x = %r(a#$)\ny = 1\n", []string{"2:1>2"}},
	{"interpolated globals", "x = %r{a#$1#$/b#$-w#$stdout}\ny = 1\n", []string{"2:1>2"}},

	{"splats in parameters", "def f(a = 1, *b); end\ndef g(\n  *b); end\ndef h *b, c; end\ndef self.i *b; end\n", []string{"1:1>2"}},

	{"sig block", "class A\n  sig do\n    params(x: Integer)\n      .void\n  end\n  def a(x) = 1\n  sig do\n    returns(T::Boolean)\n  end\n  def b = true\nend\n",
		[]string{"6:1>2", "10:true>false"}},
	{"sig braces", "class A\n  sig { override(allow_incompatible: true).void }\n  X = 1\n  sig(:final) { params(x: T.any(A, B)).void }\n  sig {\n    params(n: 1)\n  }\n  Y = 2\nend\n",
		[]string{"3:1>2", "8:2>3"}},
	{"sorbet assertions", "T.let(x, Integer)\nT.must(x)\nT.bind(self, A)\nT.assert_type!(x, A)\nT.must(x + 1)\nfoo(T.must(x))\n",
		[]string{"5:+>-", "5:1>2", "6:foo(T.must(x))>nil"}},

	{"loop with an unused body", "1 while s.gsub!(/a/, '')\ntrue until f\nx = 1 while f\nif f then 1 while g end\n", []string{"3:1>2"}},
	{"negated hash", "p !{}\np ! {}\np !x\n", []string{"3:!>"}},
	{"negation next to a ternary", "x = 1\ny = x ?!x : x\nz = x ? x :!x\nw = x ? !x : x\n", []string{"1:1>2", "4:!>"}},
	{"argument that sets a variable", "f(a = x)\ng(b ||= x)\nh(a == b)\n", []string{"3:==>!=", "3:h(a == b)>nil"}},
	{"symbol before a comparison", "x = :a==y\nz = :a!=y\n", []string{"1:==>!=", "2:!=>=="}},
	{"representative program", "class Cart < Base\n  LIMIT = 10\n  def total(items, *rest, tax: 0.1)\n    return 0 if items.empty? || !valid?(items)\n    sum = items.sum { |i| i.price * i.count }\n    log(\"n=#{items.size + 1}\")\n    sum > LIMIT ? sum - 1 : sum\n  end\n\n  def check(a, b)\n    notify.call(a, b)\n    a <= b and not b.nil?\n  end\nend\n",
		[]string{"2:10>11", "4:0>1", "4:||>&&", "4:!>", "5:*>/", "6:log(\"n=#{items.size + 1}\")>nil", "7:>><=", "7:->+", "7:1>2",
			"11:notify.call(a, b)>nil", "12:<=>>", "12:and>or", "12:not >"}},
}

func TestRubySites_FIH_V1_003_Cases(t *testing.T) {
	for _, c := range rubyCases {
		t.Run(c.name, func(t *testing.T) {
			src := []byte(c.raw)
			sites, err := rubySites("case.rb", src, rubyAllLines(src), operatorFamilies)
			if err != nil {
				t.Fatal(err)
			}
			rubyAssertSitesValid(t, "case.rb", src, sites)
			var got []string
			for _, s := range sites {
				got = append(got, fmt.Sprintf("%d:%s>%s", s.Line, s.Before, s.After))
			}
			slices.Sort(got)
			want := slices.Clone(c.want)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Fatalf("source:\n%s\ngot:  %q\nwant: %q", c.raw, got, want)
			}
		})
	}
}

func TestRubySites_FIH_V1_003_Refused(t *testing.T) {
	for name, raw := range map[string]string{
		"regexp after a constant":               "x = Regexp /true && 1/\n",
		"bare heredoc after a constant":         "x = Foo <<A\ntrue\nA\n",
		"bare percent after a constant":         "x = Foo %(true)\n",
		"character after a constant":            "x = Foo ?1\n",
		"typed percent after a variable":        "x = 5\nw = 2\ny = x %w(1)\n",
		"typed percent after a parameter":       "def f(x, w) = x %w(1)\n",
		"quoted heredoc after a variable":       "x = []\nx <<\"A\"\ntrue\nA\n",
		"mismatched bracket":                    "x = (1]\n",
		"unclosed bracket":                      "x = (1\n",
		"stray closing bracket":                 "x = 1)\n",
		"heredoc opened inside a heredoc":       "x = <<A\n#{f(<<B)}\ntrue\nB\nA\ny = <<B\nB\n",
		"interpolation across a heredoc's body": "f(<<A, \"#{x +\ntrue\nA\n1}\")\n",
	} {
		src := []byte(raw)
		if sites, err := rubySites("refused.rb", src, rubyAllLines(src), operatorFamilies); err == nil || len(sites) != 0 {
			t.Errorf("%s: want an error and no sites, got sites=%+v err=%v", name, sites, err)
		}
	}
}

// Deep nesting must be refused before it exhausts the stack, which no caller
// can recover from, and repeated headers must not take quadratic time.
func TestRubySites_FIH_V1_003_HostileInput(t *testing.T) {
	nested := []byte("x = " + strings.Repeat("\"#{", 50) + "1" + strings.Repeat("}\"", 50) + "\n")
	if _, err := rubySites("nested.rb", nested, rubyAllLines(nested), operatorFamilies); err != nil {
		t.Fatalf("50 nested strings: %v", err)
	}
	for name, text := range map[string]func(count int) string{
		"open interpolations": func(count int) string { return strings.Repeat("\"#{", 4*count) },
		"balanced interpolations": func(count int) string {
			return strings.Repeat("\"#{", count/2) + "1" + strings.Repeat("}\"", count/2)
		},
		"open def headers":       func(count int) string { return strings.Repeat("def f(\n", count) },
		"def headers on a line":  func(count int) string { return strings.Repeat("def ;def f a ", count) },
		"def keywords on a line": func(count int) string { return strings.Repeat("def f def ", count) },
		"sig calls":              func(count int) string { return strings.Repeat("sig(", count) },
		"sig blocks":             func(count int) string { return strings.Repeat("sig do ", count) },
	} {
		growsLinearly(t, name, 10*time.Second, func(divisor int) {
			src := []byte(text(100_000 / divisor))
			sites, err := rubySites("hostile.rb", src, rubyAllLines(src), operatorFamilies)
			if strings.Contains(name, "interpolations") && (err == nil || len(sites) != 0) {
				t.Errorf("%s: want an error and no sites, got %d sites", name, len(sites))
			}
		})
	}
}

// rubyParseCheck reads JSON groups of base64 programs, the first of each group
// being the unchanged source, and prints the index pairs that do not compile.
const rubyParseCheck = `
require "json"
$VERBOSE = nil
abort "too old: #{RUBY_VERSION}" if (RUBY_VERSION.split(".").map(&:to_i) <=> [3, 1]) < 0
bad = []
JSON.parse($stdin.read).each_with_index do |group, g|
  group.each_with_index do |text, i|
    begin
      RubyVM::InstructionSequence.compile(text.unpack1("m").force_encoding("UTF-8"))
    rescue SyntaxError => e
      bad << [g, i, e.message]
    end
  end
end
puts JSON.dump(bad)
`

// A fault that does not parse breaks every test, so it would look caught
// without showing anything about the selection.
func TestRubySites_FIH_V1_003_FaultsParse(t *testing.T) {
	ruby, err := exec.LookPath("ruby")
	if err != nil {
		t.Skip("NOT CHECKED: no ruby on PATH, so no generated Ruby fault was parsed by a real Ruby")
	}
	var groups [][][]byte
	var labels [][]string
	count := 0
	for _, c := range rubyCases {
		src := []byte(c.raw)
		sites, err := rubySites("case.rb", src, rubyAllLines(src), operatorFamilies)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		group, label := [][]byte{src}, []string{c.name + ": unchanged source"}
		for _, s := range sites {
			group = append(group, slices.Concat(src[:s.Offset], []byte(s.After), src[s.Offset+len(s.Before):]))
			label = append(label, fmt.Sprintf("%s: line %d %q -> %q", c.name, s.Line, s.Before, s.After))
		}
		count += len(sites)
		groups, labels = append(groups, group), append(labels, label)
	}
	in, err := json.Marshal(groups)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(ruby, "-e", rubyParseCheck)
	cmd.Stdin = bytes.NewReader(in)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if strings.Contains(stderr.String(), "too old") {
		t.Skipf("NOT CHECKED: ruby is %s, and the sources need 3.1", strings.TrimSpace(stderr.String()))
	}
	if err != nil {
		t.Fatalf("ruby: %v\n%s", err, stderr.String())
	}
	var bad [][3]any
	if err := json.Unmarshal(out, &bad); err != nil {
		t.Fatalf("%v in %q", err, out)
	}
	for _, b := range bad {
		t.Errorf("does not parse: %s\n%v", labels[int(b[0].(float64))][int(b[1].(float64))], b[2])
	}
	t.Logf("%s compiled %d faults of %d sources", ruby, count, len(groups))
}

func FuzzRubySites(f *testing.F) {
	seeds := []string{
		"",
		"a < b && !ok?(a)\nlogger.info(a + 1)\na == b || true\n",
		"x = \"#{1 + 2} #{`echo #{3}`}\" + 'plain'\n",
		"h = <<~EOF\n  #{a < b}\nEOF\n",
		"=begin\na + b\n=end\n__END__\nunterminated \"",
		"foo -1; foo *args; class A < B; def +(o); a <=> o; end; end\n",
		"%w[a b c]; %r{foo/bar}i; :sym; ?a; 0xff; 1_000; not x\n",
		"\xff\xfe\x00\"#{",
	}
	for _, c := range rubyCases {
		seeds = append(seeds, c.raw)
	}
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, src []byte) {
		sites, err := rubySites("fuzz.rb", src, rubyAllLines(src), operatorFamilies)
		if err != nil {
			if len(sites) != 0 {
				t.Fatalf("error returned alongside %d sites: %v", len(sites), err)
			}
			return
		}
		rubyAssertSitesValid(t, "fuzz.rb", src, sites)
	})
}

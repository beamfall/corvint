// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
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

// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func preregFor(t *testing.T, language, runner, head string) (string, string) {
	t.Helper()
	p := basePrereg(t)
	p.Language = language
	p.Runner = runner
	p.Repository.SHA = head
	p.Operators = map[string][]string{language: slices.Clone(operatorFamilies)}
	if runner == "playwright" {
		p.FlowManifestSHA256 = strings.Repeat("b", 64)
	}
	return writePrereg(t, p)
}

func removeFixtureFile(t *testing.T, r *fixtureRepo, name string) {
	t.Helper()
	if err := os.Remove(filepath.Join(r.root, filepath.FromSlash(name))); err != nil {
		t.Fatal(err)
	}
}

func TestGenerateMutantsByLanguage_FIH_V1_002_003(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		language  string
		runner    string
		baseFiles map[string]string
		headFiles map[string]string
		deleteAt  string
		allowed   map[string]lineSet
	}{
		{
			language: "python",
			runner:   "pytest",
			baseFiles: map[string]string{
				"src/alpha.py":      "def keep(x):\n    return x > 0\n\ndef calc(a, b):\n    return a + b\n",
				"src/beta.py":       "def unchanged(y):\n    return y < 5\n",
				"src/removed.py":    "def old(z):\n    return z + 1\n",
				"tests/test_app.py": "def test_keep():\n    assert 1 < 2\n",
			},
			headFiles: map[string]string{
				"src/alpha.py":      "def keep(x):\n    return x > 0\n\ndef calc(a, b):\n    if a < b and not ok():\n        log(a + 1)\n    return a == b or True\n",
				"src/beta.py":       "def unchanged(y):\n    return y < 5\n\ndef extra(a, b):\n    return a * 2 - b\n",
				"src/gamma.py":      "def check(n):\n    return n != 3 and n <= 9\n",
				"tests/test_app.py": "def test_keep():\n    assert 1 < 2 and 3 + 4 == 7 and not False\n",
				"src/test_extra.py": "def helper(a, b):\n    return a < b and a + 1 == 2\n",
			},
			deleteAt: "src/removed.py",
			allowed: map[string]lineSet{
				"src/alpha.py": {5: true, 6: true, 7: true},
				"src/beta.py":  {3: true, 4: true, 5: true},
				"src/gamma.py": {1: true, 2: true},
			},
		},
		{
			language: "javascript",
			runner:   "jest",
			baseFiles: map[string]string{
				"src/alpha.js":      "export function keep(x) {\n  return x > 0;\n}\nexport function calc(a, b) {\n  return a + b;\n}\n",
				"src/beta.jsx":      "export function unchanged(y) {\n  return y < 5;\n}\n",
				"src/removed.js":    "export const old = 1 + 2;\n",
				"src/alpha.test.js": "test(\"keep\", () => expect(1 < 2).toBe(true));\n",
			},
			headFiles: map[string]string{
				"src/alpha.js":          "export function keep(x) {\n  return x > 0;\n}\nexport function calc(a, b) {\n  if (a < b && !ready(a)) {\n    logger.info(a + 1);\n  }\n  return a === b || true;\n}\n",
				"src/beta.jsx":          "export function unchanged(y) {\n  return y < 5;\n}\nexport function extra(a, b) {\n  return a * 2 - b;\n}\n",
				"src/gamma.mjs":         "export function check(n) {\n  return n !== 3 && n <= 9;\n}\n",
				"flow-typed/npm/lib.js": "declare function f(a: number): boolean;\nconst x = 1 + 2;\n",
				"src/alpha.test.js":     "test(\"keep\", () => expect(1 < 2 && 3 + 4 === 7 && !false).toBe(true));\n",
				"src/__tests__/util.js": "export const h = (a, b) => a < b && a + 1 === 2;\n",
			},
			deleteAt: "src/removed.js",
			allowed: map[string]lineSet{
				"src/alpha.js":  {5: true, 6: true, 7: true, 8: true},
				"src/beta.jsx":  {4: true, 5: true, 6: true},
				"src/gamma.mjs": {1: true, 2: true, 3: true},
			},
		},
		{
			language: "typescript",
			runner:   "vitest",
			baseFiles: map[string]string{
				"src/alpha.ts":      "export function keep(x: number): boolean {\n  return x > 0;\n}\nexport function calc(a: number, b: number): boolean {\n  return a === b;\n}\n",
				"src/beta.tsx":      "export function unchanged(y: number): boolean {\n  return y < 5;\n}\n",
				"src/removed.ts":    "export const old: number = 1 + 2;\n",
				"src/alpha.spec.ts": "it(\"keep\", () => expect(1 < 2).toBe(true));\n",
			},
			headFiles: map[string]string{
				"src/alpha.ts":      "export function keep(x: number): boolean {\n  return x > 0;\n}\nexport function calc(a: number, b: number): boolean {\n  if (a < b && !ready(a)) {\n    logger.info(a + 1);\n  }\n  return a === b || true;\n}\n",
				"src/beta.tsx":      "export function unchanged(y: number): boolean {\n  return y < 5;\n}\nexport function extra(a: number, b: number): number {\n  return a * 2 - b;\n}\n",
				"src/gamma.mts":     "export function check(n: number): boolean {\n  return n !== 3 && n <= 9;\n}\n",
				"src/types.d.ts":    "export declare const flag: boolean;\nexport const n = 1 + 2;\n",
				"src/types.d.mts":   "export declare const flag: boolean;\nexport const n = 1 + 2;\n",
				"src/alpha.spec.ts": "it(\"keep\", () => expect(1 < 2 && 3 + 4 === 7 && !false).toBe(true));\n",
			},
			deleteAt: "src/removed.ts",
			allowed: map[string]lineSet{
				"src/alpha.ts":  {5: true, 6: true, 7: true, 8: true},
				"src/beta.tsx":  {4: true, 5: true, 6: true},
				"src/gamma.mts": {1: true, 2: true, 3: true},
			},
		},
		{
			language: "ruby",
			runner:   "rspec",
			baseFiles: map[string]string{
				"lib/alpha.rb":       "def keep(x)\n  x > 0\nend\ndef calc(a, b)\n  a + b\nend\n",
				"lib/beta.rb":        "def unchanged(y)\n  y < 5\nend\n",
				"lib/removed.rb":     "def old(z)\n  z + 1\nend\n",
				"spec/alpha_spec.rb": "expect(1 < 2).to eq(true)\n",
			},
			headFiles: map[string]string{
				"lib/alpha.rb":         "def keep(x)\n  x > 0\nend\ndef calc(a, b)\n  if a < b && !ok?(a)\n    logger.info(a + 1)\n  end\n  a == b || true\nend\n",
				"lib/beta.rb":          "def unchanged(y)\n  y < 5\nend\ndef extra(a, b)\n  a * 2 - b\nend\n",
				"lib/gamma.rb":         "def check(n)\n  n != 3 && n <= 9\nend\n",
				"spec/alpha_spec.rb":   "expect(1 < 2 && 3 + 4 == 7 && !false).to eq(true)\n",
				"spec/support/util.rb": "def helper(a, b)\n  a < b && a + 1 == 2\nend\n",
			},
			deleteAt: "lib/removed.rb",
			allowed: map[string]lineSet{
				"lib/alpha.rb": {5: true, 6: true, 7: true, 8: true},
				"lib/beta.rb":  {4: true, 5: true, 6: true},
				"lib/gamma.rb": {1: true, 2: true, 3: true},
			},
		},
		{
			language: "ruby",
			runner:   "minitest",
			baseFiles: map[string]string{
				"lib/alpha.rb":       "def keep(x)\n  x > 0\nend\ndef calc(a, b)\n  a + b\nend\n",
				"lib/beta.rb":        "def unchanged(y)\n  y < 5\nend\n",
				"lib/removed.rb":     "def old(z)\n  z + 1\nend\n",
				"test/alpha_test.rb": "assert 1 < 2\n",
			},
			headFiles: map[string]string{
				"lib/alpha.rb":       "def keep(x)\n  x > 0\nend\ndef calc(a, b)\n  if a < b && !ok?(a)\n    logger.info(a + 1)\n  end\n  a == b || true\nend\n",
				"lib/beta.rb":        "def unchanged(y)\n  y < 5\nend\ndef extra(a, b)\n  a * 2 - b\nend\n",
				"lib/gamma.rb":       "def check(n)\n  n != 3 && n <= 9\nend\n",
				"test/alpha_test.rb": "assert 1 < 2 && 3 + 4 == 7 && !false\n",
				"test/helper.rb":     "def helper(a, b)\n  a < b && a + 1 == 2\nend\n",
			},
			deleteAt: "lib/removed.rb",
			allowed: map[string]lineSet{
				"lib/alpha.rb": {5: true, 6: true, 7: true, 8: true},
				"lib/beta.rb":  {4: true, 5: true, 6: true},
				"lib/gamma.rb": {1: true, 2: true, 3: true},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.language+"/"+tc.runner, func(t *testing.T) {
			r := newFixtureRepo(t)
			for name, body := range tc.baseFiles {
				r.write(name, body)
			}
			base := r.commit("base")
			for name, body := range tc.headFiles {
				r.write(name, body)
			}
			removeFixtureFile(t, r, tc.deleteAt)
			head := r.commit("pr")

			faults, err := generateMutants(ctx, r.root, tc.language, tc.runner, base, head, 42, 20261109, operatorFamilies)
			if err != nil {
				t.Fatalf("generateMutants: %v", err)
			}
			if len(faults) < 3 || len(faults) > 5 {
				t.Fatalf("got %d mutants, want 3..5: %+v", len(faults), faults)
			}
			for i, f := range faults {
				wantID := fmt.Sprintf("pr42-m%d", i+1)
				if f.ID != wantID {
					t.Fatalf("fault %d id = %q, want %q", i, f.ID, wantID)
				}
				lines, ok := tc.allowed[f.Path]
				if !ok {
					t.Fatalf("mutant placed in disallowed file %q: %+v", f.Path, f)
				}
				if !lines[f.Line] {
					t.Fatalf("mutant placed on unchanged line %s:%d: %+v", f.Path, f.Line, f)
				}
				if !slices.Contains(operatorFamilies, f.Operator) {
					t.Fatalf("unexpected operator %q: %+v", f.Operator, f)
				}
				if err := applyFault(ctx, r.root, f); err != nil {
					t.Fatalf("applyFault(%+v): %v", f, err)
				}
				if got := r.git("diff", "--name-only"); got != f.Path {
					t.Fatalf("applyFault modified %q, want %q", got, f.Path)
				}
				r.git("checkout", "--quiet", "--", f.Path)
			}

			// Repeat on a multi-file PR so map iteration order cannot affect the result.
			for i := 0; i < 10; i++ {
				again, err := generateMutants(ctx, r.root, tc.language, tc.runner, base, head, 42, 20261109, operatorFamilies)
				if err != nil {
					t.Fatalf("repeat %d: %v", i, err)
				}
				if !reflect.DeepEqual(again, faults) {
					t.Fatalf("repeat %d differed:\ngot:  %+v\nwant: %+v", i, again, faults)
				}
			}

			// CLI generate-mutants returns the same faults and is reproducible.
			prePath, preHash := preregFor(t, tc.language, tc.runner, head)
			args := []string{"generate-mutants", "--preregistration", prePath, "--hash", preHash, "--root", r.root, "--pr", "42", "--base", base, "--head", head}
			var first, second bytes.Buffer
			if code := run(ctx, args, &first); code != 0 {
				t.Fatalf("generate-mutants exit %d: %s", code, first.String())
			}
			if code := run(ctx, args, &second); code != 0 || !bytes.Equal(first.Bytes(), second.Bytes()) {
				t.Fatalf("generate-mutants second run exit %d differs:\nfirst:\n%s\nsecond:\n%s", code, first.String(), second.String())
			}
			var c harnessCase
			if err := json.Unmarshal(first.Bytes(), &c); err != nil {
				t.Fatalf("unmarshal case: %v\n%s", err, first.String())
			}
			if c.ID != "pr42" || c.Kind != "mutants" || c.PR != 42 || c.BaseSHA != base || c.HeadSHA != head || !reflect.DeepEqual(c.Faults, faults) {
				t.Fatalf("CLI case mismatch: %+v", c)
			}
		})
	}
}

func TestGenerateMutantsRefusals_FIH_V1_002_003(t *testing.T) {
	ctx := context.Background()
	r := newFixtureRepo(t)
	r.write("src/a.py", "def f(x):\n    return x > 0\n")
	base := r.commit("base")
	r.write("src/a.py", "def f(a, b):\n    return a < b and a + 1 == 2 and not False\n")
	head := r.commit("pr")

	// Point 3: mismatched language/runner, unowned runner, or unknown language.
	badPairs := []struct{ language, runner string }{
		{"python", "jest"},
		{"go", "pytest"},
		{"ruby", "vitest"},
		{"javascript", "rspec"},
		{"typescript", "pytest"},
		{"python", "minitest"},
		{"typescript", "playwright"},
		{"javascript", "playwright"},
		{"python", "unittest"},
		{"rust", "go"},
		{"perl", "pytest"},
		{"", "go"},
	}
	for _, pair := range badPairs {
		faults, err := generateMutants(ctx, r.root, pair.language, pair.runner, base, head, 7, 1, operatorFamilies)
		if len(faults) != 0 || refusalCode(err) != "runner-adapter-missing" {
			t.Fatalf("%s/%s: faults=%v err=%v, want runner-adapter-missing", pair.language, pair.runner, faults, err)
		}
	}

	// Point 3 through CLI generate-mutants, plus generate-go refusal text.
	cliRefusals := []struct {
		cmd      string
		language string
		runner   string
		wantText string
	}{
		{"generate-mutants", "python", "jest", "refused: runner-adapter-missing"},
		{"generate-mutants", "typescript", "playwright", "refused: runner-adapter-missing"},
		{"generate-mutants", "rust", "go", "refused: runner-adapter-missing"},
		{"generate-go", "python", "pytest", "refused: runner-adapter-missing: generate-go cannot generate python mutants"},
	}
	for _, tc := range cliRefusals {
		prePath, preHash := preregFor(t, tc.language, tc.runner, head)
		var w bytes.Buffer
		code := run(ctx, []string{tc.cmd, "--preregistration", prePath, "--hash", preHash, "--root", r.root, "--pr", "7", "--base", base, "--head", head}, &w)
		if code != 1 || !strings.Contains(w.String(), tc.wantText) {
			t.Fatalf("%s %s/%s: exit %d, out=%q, want %q", tc.cmd, tc.language, tc.runner, code, w.String(), tc.wantText)
		}
	}

	// Point 4: unsupported JS/TS file extension (.vue) refused by name, never skipped silently.
	for _, tc := range []struct{ language, runner, good string }{
		{"typescript", "vitest", "src/good.ts"},
		{"javascript", "jest", "src/good.js"},
	} {
		t.Run("vue/"+tc.language, func(t *testing.T) {
			vr := newFixtureRepo(t)
			vr.write(tc.good, "export const x = 1;\n")
			vBase := vr.commit("base")
			vr.write(tc.good, "export function f(a, b) {\n  return a < b && a + 1 === 2 && !false;\n}\n")
			vr.write("src/z.vue", "<template><div>{{ a < b }}</div></template>\n<script>export default { data: () => ({ n: 1 + 2 }) }</script>\n")
			vHead := vr.commit("pr")
			faults, err := generateMutants(ctx, vr.root, tc.language, tc.runner, vBase, vHead, 9, 1, operatorFamilies)
			if len(faults) != 0 || err == nil || !strings.Contains(err.Error(), "src/z.vue") {
				t.Fatalf("expected error naming src/z.vue: faults=%v err=%v", faults, err)
			}
			prePath, preHash := preregFor(t, tc.language, tc.runner, vHead)
			var w bytes.Buffer
			if code := run(ctx, []string{"generate-mutants", "--preregistration", prePath, "--hash", preHash, "--root", vr.root, "--pr", "9", "--base", vBase, "--head", vHead}, &w); code != 2 || !strings.Contains(w.String(), "src/z.vue") {
				t.Fatalf("CLI .vue: exit %d out=%q", code, w.String())
			}
			// Only deleting lines from it leaves nowhere to place a mutant.
			vr.write(tc.good, "export function f(a, b) {\n  return a > b && a + 3 === 4 && !true;\n}\n")
			vr.write("src/z.vue", "<template><div>{{ a < b }}</div></template>\n")
			vCut := vr.commit("cut vue")
			if faults, err := generateMutants(ctx, vr.root, tc.language, tc.runner, vHead, vCut, 11, 1, operatorFamilies); err != nil || len(faults) < 3 {
				t.Fatalf("a .vue file with only deleted lines should not error: faults=%v err=%v", faults, err)
			}
			// Deleting the .vue file in a later PR causes no error.
			removeFixtureFile(t, vr, "src/z.vue")
			vr.write(tc.good, "export function f(a, b) {\n  return a > b && a + 2 === 3 && !true;\n}\n")
			vDel := vr.commit("delete vue")
			if faults, err := generateMutants(ctx, vr.root, tc.language, tc.runner, vCut, vDel, 10, 1, operatorFamilies); err != nil || len(faults) < 3 {
				t.Fatalf("deleted .vue should not error: faults=%v err=%v", faults, err)
			}
		})
	}

	// Point 4: type declaration files produce no sites (so a declaration-only PR has < 3 sites).
	t.Run("declarations-only", func(t *testing.T) {
		dr := newFixtureRepo(t)
		dr.write("README.md", "hello\n")
		dBase := dr.commit("base")
		dr.write("src/types.d.ts", "export const a = 1 + 2;\nexport const b = a < 3 && !false;\n")
		dr.write("src/types.d.mts", "export const a = 1 + 2;\nexport const b = a < 3 && !false;\n")
		dr.write("src/types.d.cts", "export const a = 1 + 2;\nexport const b = a < 3 && !false;\n")
		dr.write("flow-typed/npm/lib.js", "const a = 1 + 2;\nconst b = a < 3 && !false;\n")
		dHead := dr.commit("decls")
		faults, err := generateMutants(ctx, dr.root, "typescript", "vitest", dBase, dHead, 11, 1, operatorFamilies)
		if len(faults) != 0 || err == nil || !strings.Contains(err.Error(), "fewer than 3") {
			t.Fatalf("declarations-only PR: faults=%v err=%v", faults, err)
		}
	})

	// Point 4: syntax error in a source file is an error naming the file, never skipped silently.
	syntaxCases := []struct {
		language, runner string
		goodName, good   string
		badName, bad     string
	}{
		{
			"python", "pytest",
			"src/good.py", "def f(a, b):\n    return a < b and a + 1 == 2 and not False\n",
			"src/z_broken.py", "x = 'unterminated\n",
		},
		{
			"javascript", "jest",
			"src/good.js", "export function f(a, b) {\n  return a < b && a + 1 === 2 && !false;\n}\n",
			"src/z_broken.js", "const s = 'unterminated\n",
		},
		{
			"typescript", "vitest",
			"src/good.ts", "export function f(a: number, b: number): boolean {\n  return a < b && a + 1 === 2 && !false;\n}\n",
			"src/z_broken.ts", "const s: string = 'unterminated\n",
		},
		{
			"ruby", "rspec",
			"lib/good.rb", "def f(a, b)\n  a < b && a + 1 == 2 && !false\nend\n",
			"lib/z_broken.rb", "a = \"unterminated\n",
		},
	}
	for _, tc := range syntaxCases {
		t.Run("syntax/"+tc.language, func(t *testing.T) {
			sr := newFixtureRepo(t)
			sr.write("README.md", "start\n")
			sBase := sr.commit("base")
			sr.write(tc.goodName, tc.good)
			sr.write(tc.badName, tc.bad)
			sHead := sr.commit("broken")
			faults, err := generateMutants(ctx, sr.root, tc.language, tc.runner, sBase, sHead, 12, 1, operatorFamilies)
			if len(faults) != 0 || err == nil || !strings.Contains(err.Error(), tc.badName) {
				t.Fatalf("%s syntax error: faults=%v err=%v, want error naming %s", tc.language, faults, err, tc.badName)
			}
			prePath, preHash := preregFor(t, tc.language, tc.runner, sHead)
			var w bytes.Buffer
			if code := run(ctx, []string{"generate-mutants", "--preregistration", prePath, "--hash", preHash, "--root", sr.root, "--pr", "12", "--base", sBase, "--head", sHead}, &w); code != 2 || !strings.Contains(w.String(), tc.badName) {
				t.Fatalf("CLI %s syntax error: exit %d out=%q", tc.language, code, w.String())
			}
		})
	}

	// Non-regular files (symlinks) at head are skipped so applyFault is never given a symlink.
	t.Run("symlink-skipped", func(t *testing.T) {
		lr := newFixtureRepo(t)
		lr.write("src/real.py", "def keep(x):\n    return x > 0\n")
		lBase := lr.commit("base")
		lr.write("src/real.py", "def keep(x):\n    return x > 0\n\ndef f(a, b):\n    return a < b and a + 1 == 2 and not False\n")
		if err := os.Symlink("real.py", filepath.Join(lr.root, "src", "link.py")); err != nil {
			t.Fatal(err)
		}
		lHead := lr.commit("symlink")
		faults, err := generateMutants(ctx, lr.root, "python", "pytest", lBase, lHead, 13, 1, operatorFamilies)
		if err != nil || len(faults) < 3 || len(faults) > 5 {
			t.Fatalf("symlink PR: faults=%v err=%v", faults, err)
		}
		for _, f := range faults {
			if f.Path != "src/real.py" {
				t.Fatalf("mutant placed in symlink %+v", f)
			}
		}
	})
}

func TestGenerateMutantsTooFewSites_FIH_V1_002_003(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		language, runner string
		file, body       string
	}{
		{"python", "pytest", "src/small.py", "def f(x, y):\n    return x > y\n"},
		{"javascript", "jest", "src/small.js", "export function f(x, y) {\n  return x < y;\n}\n"},
		{"typescript", "vitest", "src/small.ts", "export function f(x: number, y: number): boolean {\n  return x < y;\n}\n"},
		{"ruby", "minitest", "lib/small.rb", "def f(x, y)\n  x < y\nend\n"},
	}
	for _, tc := range cases {
		t.Run(tc.language, func(t *testing.T) {
			r := newFixtureRepo(t)
			r.write("README.md", "start\n")
			base := r.commit("base")
			r.write(tc.file, tc.body)
			head := r.commit("tiny")
			faults, err := generateMutants(ctx, r.root, tc.language, tc.runner, base, head, 5, 1, operatorFamilies)
			if len(faults) != 0 || err == nil || !strings.Contains(err.Error(), "fewer than 3") {
				t.Fatalf("%s too few sites: faults=%v err=%v", tc.language, faults, err)
			}
			prePath, preHash := preregFor(t, tc.language, tc.runner, head)
			var w bytes.Buffer
			if code := run(ctx, []string{"generate-mutants", "--preregistration", prePath, "--hash", preHash, "--root", r.root, "--pr", "5", "--base", base, "--head", head}, &w); code != 2 || !strings.Contains(w.String(), "fewer than 3") {
				t.Fatalf("CLI %s too few sites: exit %d out=%q", tc.language, code, w.String())
			}
		})
	}
}

func TestGenerateMutantsMatchesGenerateGo_FIH_V1_002_003(t *testing.T) {
	ctx := context.Background()
	r := newFixtureRepo(t)
	r.write("lib.go", "package lib\n\nfunc A(x int) bool { return x > 0 }\n\nfunc B(x int) int { return x * 2 }\n")
	r.write("lib_test.go", "package lib\n")
	r.write("testdata/helper.go", "package helper\n\nfunc H(x int) int { return x }\n")
	base := r.commit("base")
	r.write("lib.go", "package lib\n\nfunc A(x int) bool { return x > 0 }\n\nfunc B(x int) int { return x*2 + 1 - x }\n\nfunc C(x int) bool { return x != 3 && x <= 9 }\n")
	r.write("testdata/helper.go", "package helper\n\nfunc H(x int) int { return x + 1 }\n")
	head := r.commit("pr")

	prePath, preHash := preregFor(t, "go", "go", head)
	for _, extra := range [][]string{nil, {"--fills-shortfall"}} {
		common := append([]string{"--preregistration", prePath, "--hash", preHash, "--root", r.root, "--pr", "17", "--base", base, "--head", head}, extra...)
		var goOut, mutOut bytes.Buffer
		goCode := run(ctx, append([]string{"generate-go"}, common...), &goOut)
		mutCode := run(ctx, append([]string{"generate-mutants"}, common...), &mutOut)
		if goCode != 0 || mutCode != 0 {
			t.Fatalf("exit codes go=%d mut=%d\ngo:\n%s\nmut:\n%s", goCode, mutCode, goOut.String(), mutOut.String())
		}
		if !bytes.Equal(goOut.Bytes(), mutOut.Bytes()) {
			t.Fatalf("generate-mutants differed from generate-go (extra=%v):\ngo:\n%s\nmut:\n%s", extra, goOut.String(), mutOut.String())
		}
	}

	var topHelp, subHelp bytes.Buffer
	if code := run(ctx, []string{"--help"}, &topHelp); code != 0 || !strings.Contains(topHelp.String(), "generate-mutants") {
		t.Fatalf("top help exit %d missing generate-mutants:\n%s", code, topHelp.String())
	}
	if code := run(ctx, []string{"generate-mutants", "--help"}, &subHelp); code != 0 || !strings.Contains(subHelp.String(), "--fills-shortfall") {
		t.Fatalf("generate-mutants help exit %d:\n%s", code, subHelp.String())
	}
}

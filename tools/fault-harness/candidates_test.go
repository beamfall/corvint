// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOwnedByRunner_FIH_V1_002(t *testing.T) {
	for _, tc := range []struct {
		runner, name string
		source, test bool
	}{
		{"go", "a/b.go", true, false}, {"go", "a/b_test.go", false, true}, {"go", "a/testdata/x.go", false, false}, {"go", "vendor/a/b.go", false, false}, {"go", "go.mod", false, false},
		{"pytest", "src/a.py", true, false}, {"pytest", "src/test_a.py", false, true}, {"pytest", "a_test.py", false, true}, {"pytest", "conftest.py", false, true}, {"pytest", "tests/helpers.py", false, true}, {"pytest", "docs/a.md", false, false},
		{"vitest", "src/a.ts", true, false}, {"vitest", "src/a.vue", true, false}, {"vitest", "src/a.spec.ts", false, true}, {"vitest", "src/a.d.ts", false, false}, {"vitest", "a.css", false, false},
		{"jest", "a.ts", true, false}, {"jest", "a.test.jsx", false, true}, {"jest", "p/__tests__/a-test.js", false, true}, {"jest", "package.json", false, false},
		{"rspec", "lib/a.rb", true, false}, {"rspec", "spec/a_spec.rb", false, true}, {"rspec", "spec/support/h.rb", false, true}, {"rspec", "Gemfile", false, false},
		{"minitest", "lib/a.rb", true, false}, {"minitest", "test/a_test.rb", false, true}, {"minitest", "test/helper.rb", false, true}, {"minitest", "a.gemspec", false, false},
		{"playwright", "a.ts", false, false},
	} {
		if s, x := ownedByRunner(tc.runner, tc.name); s != tc.source || x != tc.test {
			t.Errorf("%s %s: source %t test %t", tc.runner, tc.name, s, x)
		}
	}
}

// TestObserveReverts_FIH_V1_002 observes synthetic PRs at a synthetic pin with
// the real Go adapter: a fix a test catches, one no test catches, one whose
// revert no longer applies, one whose revert does not build, and PRs the rule
// never runs. select-reverts then takes exactly the first.
func TestObserveReverts_FIH_V1_002(t *testing.T) {
	repo := newFixtureRepo(t)
	repo.writeGoModule()
	repo.write("quiet.go", "package leaf\n\nfunc Quiet() int { return 1 }\n")
	repo.write("moved.go", "package leaf\n\nfunc Moved() int { return 1 }\n")
	repo.write("leaf.go", "package leaf\n\nfunc Value() int { return 7 }\n")
	last := repo.commit("start")
	facts := prFacts{Profile: prFactsProfile}
	pr := func(title, merged string, files map[string]string) {
		for name, body := range files {
			repo.write(name, body)
		}
		head := repo.commit(title)
		facts.PRs = append(facts.PRs, prFact{Number: len(facts.PRs) + 1, MergedAt: merged, Title: title, BaseSHA: last, HeadSHA: head})
		last = head
	}
	note := func(n string) string { return "package leaf\n\n// " + n + "\n" }
	pr("fix: value", "2026-10-01", map[string]string{"leaf.go": "package leaf\n\nfunc Value() int { return 1 }\n", "a_test.go": note("a")})
	pr("fix: quiet", "2026-10-02", map[string]string{"quiet.go": "package leaf\n\nfunc Quiet() int { return 2 }\n", "b_test.go": note("b")})
	pr("fix: moved", "2026-10-03", map[string]string{"moved.go": "package leaf\n\nfunc Moved() int { return 2 }\n", "c_test.go": note("c")})
	pr("feat: moved again", "2026-10-04", map[string]string{"moved.go": "package leaf\n\nfunc Moved() int { return 3 }\n", "d_test.go": note("d")})
	pr("fix: add a helper", "2025-06-01", map[string]string{"helper.go": "package leaf\n\nfunc Helper() int { return 1 }\n", "e_test.go": "package leaf\n\nvar _ = Helper()\n"})
	pr("fix: no test", "2026-10-06", map[string]string{"plain.go": "package leaf\n\nfunc Plain() int { return 1 }\n"})
	pr("fix: too old", "2023-01-01", map[string]string{"old.go": "package leaf\n\nfunc Old() int { return 1 }\n", "f_test.go": note("f")})
	pre := basePrereg(t)
	pre.Repository.SHA = last
	prePath, preHash := writePrereg(t, pre)
	clones, out := t.TempDir(), filepath.Join(t.TempDir(), "candidates.json")
	args := func(facts prFacts) []string {
		return []string{"observe-reverts", "--preregistration", prePath, "--hash", preHash, "--rule", committedRule, "--facts", writeJSON(t, facts), "--root", repo.root, "--clones", clones, "--out", out}
	}
	var w bytes.Buffer
	if code := run(context.Background(), args(facts), &w); code != 0 {
		t.Fatalf("%d %s", code, w.String())
	}
	got, err := loadCandidates(out)
	if err != nil {
		t.Fatal(err)
	}
	type facet struct {
		applies, builds bool
		runs            int
	}
	want := map[int]facet{1: {true, true, 3}, 2: {true, true, 0}, 3: {false, false, 0}, 5: {true, false, 0}}
	for _, c := range got {
		if w, ok := want[c.Number]; !ok || w != (facet{c.RevertApplies, c.RevertBuilds, c.RevertFailRuns}) {
			t.Errorf("PR %+v", c)
		}
		delete(want, c.Number)
	}
	if len(want) != 0 {
		t.Errorf("not observed: %v\n%s", want, w.String())
	}
	p, err := loadPreregistration(prePath, preHash)
	if err != nil {
		t.Fatal(err)
	}
	if sel, err := selectFromFiles(p, committedRule, out); err != nil || len(sel.Reverts) != 1 || sel.Reverts[0] != 1 {
		t.Errorf("selection %+v %v", sel, err)
	}
	if entries, _ := os.ReadDir(clones); len(entries) != 0 {
		t.Errorf("clones leaked: %v", entries)
	}
	// Commits the repository does not hold refuse and write nothing.
	if err := os.Remove(out); err != nil {
		t.Fatal(err)
	}
	gone := prFacts{Profile: prFactsProfile, PRs: []prFact{{Number: 1, MergedAt: "2026-10-01", Title: "fix: x", BaseSHA: strings.Repeat("e", 40), HeadSHA: last}}}
	w.Reset()
	if code := run(context.Background(), args(gone), &w); code != 1 || !strings.Contains(w.String(), "refused: pin-unavailable") || fileExists(out) {
		t.Errorf("missing commit: %d %s", code, w.String())
	}
	if entries, _ := os.ReadDir(clones); len(entries) != 0 {
		t.Errorf("clones leaked: %v", entries)
	}
}

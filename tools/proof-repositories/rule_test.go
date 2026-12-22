// SPDX-License-Identifier: Apache-2.0
package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func resultOf(t *testing.T, cs []criterion, name string) criterion {
	t.Helper()
	i := slices.IndexFunc(cs, func(c criterion) bool { return c.Name == name })
	if i < 0 {
		t.Fatalf("no criterion %s in %v", name, cs)
	}
	return cs[i]
}

func TestGreenRate_PRR_V1_001(t *testing.T) {
	m := testManifest("rspec")
	if err := m.validate(); err != nil {
		t.Fatal(err)
	}
	c := resultOf(t, evaluate(testRule(), m), "green-rate")
	if c.Result != pass || c.Value != "88.9 percent (160 of 180)" || c.Source != testSource {
		t.Fatalf("green rate %+v", c)
	}
	// 84.96 percent rounds to 85.0 but is below the minimum.
	m.Measured.GreenRate.Successful, m.Measured.GreenRate.Completed, m.Measured.GreenRate.Percent = 1192, 1403, 85
	if c := resultOf(t, evaluate(testRule(), m), "green-rate"); c.Result != fail {
		t.Fatalf("a rate below 85 percent passed: %+v", c)
	}
	m.Measured.GreenRate.Percent = 91
	wantRefusal(t, m.validate(), "manifest-invalid", "greenRate")
	m = testManifest("rspec")
	m.Measured.GreenRate.WindowStart = "2026-12-01"
	wantRefusal(t, checkWindow(testRule(), m), "manifest-invalid", "90 days")
	m.Measured.GreenRate.Workflow = ""
	wantRefusal(t, m.validate(), "manifest-invalid", "workflow")
}

func TestRuleHashMismatch_PRR_V1_001(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rule.json")
	r := testRule()
	writeHashed(t, path, r)
	m := filepath.Join(dir, "named", "go.json")
	writeHashed(t, m, testManifest("go"))
	if code, out := cli("check-rule", "--rule", path, "--manifest", m); code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	r.MinTests = 400
	writeJSON(t, path, r)
	if code, out := cli("check-rule", "--rule", path, "--manifest", m); code != 1 || !strings.Contains(out, "refused: rule-hash-mismatch") {
		t.Fatalf("exit %d: %s", code, out)
	}
	writePools(t, dir, nil)
	if code, out := cli("seal-pools", "--rule", path, "--pools", dir); code != 1 || !strings.Contains(out, "refused: rule-hash-mismatch") {
		t.Fatalf("exit %d: %s", code, out)
	}
}

func TestRuleCriteria_PRR_V1_001(t *testing.T) {
	for name, tc := range map[string]struct {
		edit func(*manifest)
		want string
	}{
		"licence":              {func(m *manifest) { m.Measured.Licence = text("GPL-3.0") }, fail},
		"tests":                {func(m *manifest) { m.Measured.Tests = number(499) }, fail},
		"suite-minutes":        {func(m *manifest) { m.Measured.SuiteMinutes = number(30.1) }, fail},
		"merged-pull-requests": {func(m *manifest) { m.Measured.MergedPullRequests = number(99) }, fail},
		"running-app":          {func(m *manifest) { no := text("no"); m.Measured.RunningApp = &no }, fail},
	} {
		m := testManifest("playwright")
		for _, c := range evaluate(testRule(), m) {
			if c.Result != pass {
				t.Fatalf("the unedited manifest fails %+v", c)
			}
		}
		tc.edit(&m)
		for _, c := range evaluate(testRule(), m) {
			if want := map[bool]string{true: tc.want, false: pass}[c.Name == name]; c.Result != want {
				t.Fatalf("%s: %+v, want %s", name, c, want)
			}
		}
	}
	m := testManifest("go")
	m.Measured.SuiteMinutes = unread(notRun, "no box")
	if c := resultOf(t, evaluate(testRule(), m), "suite-minutes"); c.Result != notRun {
		t.Fatalf("an unmeasured value was judged: %+v", c)
	}
}

func TestObservationStates_PRR_V1_002(t *testing.T) {
	for name, edit := range map[string]func(*manifest){
		"observed without a source": func(m *manifest) { m.Measured.Tests.Source = "" },
		"observed without a date":   func(m *manifest) { m.Measured.Tests.Date = "" },
		"observed without a value":  func(m *manifest) { m.Measured.Tests.Value = nil },
		"unread with a value":       func(m *manifest) { m.Measured.Tests.Status = notObserved },
		"unread without a reason":   func(m *manifest) { m.Measured.Tests = unread(notRun, "") },
		"unknown status":            func(m *manifest) { m.Measured.Tests.Status = "ESTIMATED" },
	} {
		m := testManifest("rspec")
		edit(&m)
		if err := m.validate(); err == nil || !strings.Contains(err.Error(), "tests") {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

// namedDir writes seven named manifests and returns the rule path.
func namedDir(t *testing.T, edit func(*manifest)) (rulePath, named string) {
	t.Helper()
	dir := t.TempDir()
	rulePath, named = filepath.Join(dir, "rule.json"), filepath.Join(dir, "named")
	writeJSON(t, rulePath, testRule())
	for _, r := range runners {
		m := testManifest(r)
		if edit != nil {
			edit(&m)
		}
		writeHashed(t, filepath.Join(named, r+".json"), m)
	}
	return rulePath, named
}

func TestHashRule_PRR_V1_001_002(t *testing.T) {
	rulePath, named := namedDir(t, nil)
	if code, out := cli("hash-rule", "--rule", rulePath, "--named", named, "--pools", sealedPools(t)); code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	if want, err := readHashFile(rulePath + ".sha256"); err != nil || len(want) != 64 {
		t.Fatalf("hash %q: %v", want, err)
	}

	for name, tc := range map[string]struct {
		edit func(*manifest)
		code string
	}{
		"unmeasured": {func(m *manifest) { m.Measured.SuiteMinutes = unread(notRun, "no box") }, "rule-values-unmeasured"},
		"failed":     {func(m *manifest) { m.Measured.Tests = number(3) }, "rule-failed"},
	} {
		rulePath, named := namedDir(t, func(m *manifest) {
			if m.Runner == "jest" {
				tc.edit(m)
			}
		})
		code, out := cli("hash-rule", "--rule", rulePath, "--named", named, "--pools", sealedPools(t))
		if code != 1 || !strings.Contains(out, "refused: "+tc.code) || !strings.Contains(out, "jest") {
			t.Fatalf("%s: exit %d: %s", name, code, out)
		}
		if _, err := os.Stat(rulePath + ".sha256"); !os.IsNotExist(err) {
			t.Fatalf("%s: a refused rule was hashed", name)
		}
	}

	rulePath, named = namedDir(t, nil)
	if err := os.Remove(filepath.Join(named, "go.json")); err != nil {
		t.Fatal(err)
	}
	if code, out := cli("hash-rule", "--rule", rulePath, "--named", named, "--pools", sealedPools(t)); code != 1 || !strings.Contains(out, "refused: named-repository-missing") {
		t.Fatalf("exit %d: %s", code, out)
	}
}

func TestSwap_PRR_V1_002_010(t *testing.T) {
	pools := []pool{testPool("js-ts")}
	swapped := func(edit func(*manifest)) manifest {
		m := testManifest("playwright")
		m.Swap = &swap{Replaces: "fixture/old", FailedCriterion: "merged-pull-requests", Evidence: number(20), Untouched: untouchedFixture()}
		if edit != nil {
			edit(&m)
		}
		return m
	}
	if err := checkSwap(testRule(), swapped(nil), pools); err != nil {
		t.Fatal(err)
	}
	wantRefusal(t, checkSwap(testRule(), swapped(func(m *manifest) { m.Repository.Slug = "fixture/js-ts-a" }), pools), "held-out-repository", "fixture/js-ts-a")
	wantRefusal(t, checkSwap(testRule(), swapped(func(m *manifest) { m.Alternates = []string{"fixture/js-ts-b"} }), pools), "held-out-repository", "fixture/js-ts-b")
	// Flask: 20 merged PRs fail the activity criterion.
	wantRefusal(t, checkSwap(testRule(), swapped(func(m *manifest) { m.Measured.MergedPullRequests = number(20) }), pools), "rule-failed", "merged-pull-requests")
	wantRefusal(t, checkSwap(testRule(), swapped(func(m *manifest) { m.Swap.Untouched = nil }), pools), "untouched-search-missing")
	wantRefusal(t, checkSwap(testRule(), swapped(func(m *manifest) {
		m.Swap.Untouched.Searches[0].Matches = []match{{Path: "x", Kind: "run"}}
	}), pools), "touched-repository")
	wantRefusal(t, checkSwap(testRule(), swapped(func(m *manifest) { m.Swap = nil }), pools), "swap-not-reported")
	wantRefusal(t, checkSwap(testRule(), swapped(func(m *manifest) { m.Swap.Evidence = unread(notObserved, "x") }), pools), "swap-not-reported", "evidence")
	rails := swapped(nil)
	rails.Runner, rails.Repository.Slug, rails.BrowserBuild, rails.Measured.RunningApp = "minitest", "rails/rails", nil, nil
	wantRefusal(t, checkSwap(testRule(), rails, pools), "owner-decision-required", "Rails")
}

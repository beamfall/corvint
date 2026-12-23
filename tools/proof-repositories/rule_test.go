// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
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
		"suite-minutes":        {func(m *manifest) { m.Measured.SuiteMinutes = suite(30.1) }, fail},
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
	m.Measured.SuiteMinutes = suiteTime{observation: unread(notRun, "no box")}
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
	r := testRule()
	for _, runner := range runners {
		r.Named[runner] = primaries[runner].Slug
	}
	writeJSON(t, rulePath, r)
	for _, r := range runners {
		m := testManifest(r)
		m.Repository.Slug, m.Repository.Subdirectory = primaries[r].Slug, primaries[r].Subdirectory
		m.Repository.URL = "https://github.com/" + m.Repository.Slug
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
	if want, err := readHashFile(boundedRead, rulePath+".sha256"); err != nil || len(want) != 64 {
		t.Fatalf("hash %q: %v", want, err)
	}

	for name, tc := range map[string]struct {
		edit func(*manifest)
		code string
	}{
		"unmeasured": {func(m *manifest) { m.Measured.SuiteMinutes = suiteTime{observation: unread(notRun, "no box")} }, "rule-values-unmeasured"},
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
		m.Swap = &swap{Replaces: "freecodecamp/freecodecamp", FailedCriterion: "merged-pull-requests", Evidence: number(20), Untouched: untouchedFixture()}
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
	wantRefusal(t, checkSwap(testRule(), swapped(func(m *manifest) { m.Swap.Replaces = "fixture/old" }), pools), "swap-not-justified", "freecodecamp/freecodecamp")
	rails := swapped(nil)
	rails.Runner, rails.Repository.Slug, rails.BrowserBuild, rails.Measured.RunningApp = "minitest", "rails/rails", nil, nil
	wantRefusal(t, checkSwap(testRule(), rails, pools), "owner-decision-required", "Rails")
}

// The evidence must miss the criterion the swap names.
func TestSwapEvidenceFails_PRR_V1_010(t *testing.T) {
	for name, tc := range map[string]struct{ misses, meets observation }{
		"licence":              {text("NOASSERTION"), text("MIT")},
		"tests":                {number(499), number(99999)},
		"suite-minutes":        {number(30.1), number(30)},
		"green-rate":           {number(84.9), number(85)},
		"merged-pull-requests": {number(99), number(100)},
		"running-app":          {text("no"), text("yes")},
	} {
		m := testManifest("jest")
		m.Swap = &swap{Replaces: "prettier/prettier", FailedCriterion: name, Evidence: tc.misses, Untouched: untouchedFixture()}
		if err := checkSwap(testRule(), m, nil); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		wrongKind := number(1)
		if tc.misses.Value != nil {
			wrongKind = text("bad")
		}
		for _, o := range []observation{tc.meets, wrongKind} {
			m.Swap.Evidence = o
			wantRefusal(t, checkSwap(testRule(), m, nil), "swap-not-justified", name)
		}
	}
}

// A primary the rule cannot measure may be swapped too, but only when the
// evidence proves that the rule's own source does not exist for it.
func TestSwapUnmeasurable_PRR_V1_010(t *testing.T) {
	const source = "https://api.github.com/repos/rails/rails/actions/workflows"
	proof := observation{Status: notObserved, Reason: "no Actions workflow runs the suite", Source: source, Date: testDay}
	swapped := func(criterion string, edit func(*observation)) manifest {
		m := testManifest("minitest")
		e := proof
		if edit != nil {
			edit(&e)
		}
		m.Swap = &swap{Replaces: "rails/rails", FailedCriterion: criterion, Evidence: e, Untouched: untouchedFixture()}
		return m
	}
	for _, criterion := range []string{"green-rate", "suite-minutes"} {
		if err := checkSwap(testRule(), swapped(criterion, nil), nil); err != nil {
			t.Fatalf("%s: %v", criterion, err)
		}
		for name, edit := range map[string]func(*observation){
			"no reason":                 func(o *observation) { o.Reason = "" },
			"blank reason":              func(o *observation) { o.Reason = " " },
			"no source":                 func(o *observation) { o.Source = "" },
			"source is no URL":          func(o *observation) { o.Source = "the Actions tab of rails/rails" },
			"source is not https":       func(o *observation) { o.Source = strings.Replace(source, "https", "http", 1) },
			"another repository":        func(o *observation) { o.Source = "https://api.github.com/repos/rails/rails-html/actions/workflows" },
			"another host":              func(o *observation) { o.Source = "https://example.org/rails/rails" },
			"host that ends alike":      func(o *observation) { o.Source = "https://notgithub.com/rails/rails" },
			"host that starts alike":    func(o *observation) { o.Source = "https://github.com.example.org/rails/rails" },
			"host as the user name":     func(o *observation) { o.Source = "https://github.com@example.org/rails/rails" },
			"a user name":               func(o *observation) { o.Source = "https://example@github.com/rails/rails" },
			"another port":              func(o *observation) { o.Source = "https://github.com:8443/rails/rails" },
			"slug below another":        func(o *observation) { o.Source = "https://github.com/example/x/blob/main/rails/rails" },
			"slug below another, API":   func(o *observation) { o.Source = "https://api.github.com/repos/example/x/contents/rails/rails" },
			"slug in the query":         func(o *observation) { o.Source = "https://github.com/search?q=/rails/rails/" },
			"slug in the fragment":      func(o *observation) { o.Source = "https://github.com/example/x#/rails/rails/" },
			"slug as one segment":       func(o *observation) { o.Source = "https://github.com/rails%2Frails" },
			"path that leaves the slug": func(o *observation) { o.Source = "https://github.com/rails/rails/../../example/x" },
			"escaped path that leaves":  func(o *observation) { o.Source = "https://github.com/rails/rails/%2e%2e/%2E%2E/example/x" },
			"API path on the site":      func(o *observation) { o.Source = "https://github.com/repos/rails/rails" },
			"site path on the API":      func(o *observation) { o.Source = "https://api.github.com/rails/rails" },
			"owner only":                func(o *observation) { o.Source = "https://github.com/rails" },
			"no date":                   func(o *observation) { o.Date = "" },
			"no calendar date":          func(o *observation) { o.Date = "2026-13-01" },
			"not run":                   func(o *observation) { o.Status = notRun },
			"observed without a value":  func(o *observation) { o.Status, o.Method = observed, "read" },
			"unmeasured but with value": func(o *observation) { v := 80.0; o.Value = &v },
		} {
			t.Run(criterion+" "+name, func(t *testing.T) {
				wantRefusal(t, checkSwap(testRule(), swapped(criterion, edit), nil), "swap-not-reported", "evidence")
			})
		}
	}
	for _, url := range []string{
		"https://github.com/rails/rails", "https://github.com/Rails/Rails/actions/", "https://GitHub.com/rails/rails/tree/main/.github/workflows",
		"https://api.github.com/repos/rails/rails", "https://api.github.com/repos/rails/rails/actions/workflows?per_page=100",
	} {
		if err := checkSwap(testRule(), swapped("green-rate", func(o *observation) { o.Source = url }), nil); err != nil {
			t.Errorf("%s: %v", url, err)
		}
	}
	for _, criterion := range []string{"tests", "licence", "merged-pull-requests", "running-app"} {
		wantRefusal(t, checkSwap(testRule(), swapped(criterion, nil), nil), "swap-not-reported", "evidence")
	}
	// The replacement itself still has to be measured and pass.
	m := swapped("green-rate", nil)
	m.Measured.SuiteMinutes = suiteTime{observation: unread(notObserved, "x")}
	wantRefusal(t, checkSwap(testRule(), m, nil), "rule-values-unmeasured", "suite-minutes")

	dir := t.TempDir()
	rulePath, path := filepath.Join(dir, "rule.json"), filepath.Join(dir, "minitest.json")
	writeJSON(t, rulePath, testRule())
	writeHashed(t, path, swapped("green-rate", nil))
	code, out := cli("check-swap", "--rule", rulePath, "--manifest", path, "--pools", sealedPools(t))
	if code != 0 || !strings.Contains(out, "rails/rails: green-rate cannot be measured by the rule: "+proof.Reason) || !strings.Contains(out, source) {
		t.Fatalf("exit %d: %s", code, out)
	}
	if strings.Contains(out, pass) || strings.Contains(strings.ToLower(out), "fail") {
		t.Fatalf("an unmeasurable value was judged: %s", out)
	}
}

// hash-rule checks the swap itself; check-swap need not have been run.
func TestHashRuleChecksSwaps_PRR_V1_002_010(t *testing.T) {
	for name, tc := range map[string]struct {
		runner string
		edit   func(*manifest)
		code   string
	}{
		"recorded": {"jest", func(m *manifest) {
			m.Swap = &swap{Replaces: "prettier/prettier", FailedCriterion: "tests", Evidence: number(3), Untouched: untouchedFixture()}
		}, ""},
		"no record": {"jest", func(*manifest) {}, "swap-not-reported"},
		"evidence passes": {"jest", func(m *manifest) {
			m.Swap = &swap{Replaces: "prettier/prettier", FailedCriterion: "tests", Evidence: number(99999), Untouched: untouchedFixture()}
		}, "swap-not-justified"},
		"touched": {"jest", func(m *manifest) {
			m.Swap = &swap{Replaces: "prettier/prettier", FailedCriterion: "tests", Evidence: number(3), Untouched: untouchedFixture()}
			m.Swap.Untouched.Result = "touched"
		}, "touched-repository"},
		"second Rails component": {"minitest", func(m *manifest) { m.Repository.Subdirectory = "activemodel" }, "owner-decision-required"},
	} {
		t.Run(name, func(t *testing.T) {
			rulePath, named := namedDir(t, func(m *manifest) {
				if m.Runner != tc.runner {
					return
				}
				if m.Runner == "jest" {
					m.Repository.Slug, m.Repository.URL = "fixture/jest", "https://github.com/fixture/jest"
				}
				tc.edit(m)
			})
			if tc.runner == "jest" {
				r := testRule()
				for _, runner := range runners {
					r.Named[runner] = primaries[runner].Slug
				}
				r.Named["jest"] = "fixture/jest"
				writeJSON(t, rulePath, r)
			}
			code, out := cli("hash-rule", "--rule", rulePath, "--named", named, "--pools", sealedPools(t))
			if tc.code == "" {
				if code != 0 {
					t.Fatalf("exit %d: %s", code, out)
				}
				return
			}
			if code != 1 || !strings.Contains(out, "refused: "+tc.code) {
				t.Fatalf("exit %d: %s", code, out)
			}
		})
	}
}

// A rule without the running-app switch would skip that criterion.
func TestRuleStatesEveryField_PRR_V1_001(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rule.json")
	writeWithout(t, path, testRule(), "playwrightRequiresRunningApp", false)
	_, _, err := readRule(path)
	wantRefusal(t, err, "evidence-missing", "playwrightRequiresRunningApp")
	if err := writeHashFile(path); err != nil {
		t.Fatal(err)
	}
	_, _, err = readRule(path)
	wantRefusal(t, err, "evidence-missing", "playwrightRequiresRunningApp")
}

func TestVersionRangeIsOpen_PRR_V1_003(t *testing.T) {
	for version, exact := range map[string]bool{
		"1.27.0": true, "v24.22.1": true, "12.29.0+sha512.ab": true, "6.0.0-rc.1": true, "3.3.5.1": true,
		"26": false, "3.11": false, "lts/*": false, "^4.1.12": false, "~> 3.7": false, ">= 2.7.0": false, "1.2.x": false, "1.2.3 || 2.0.0": false, "latest": false,
	} {
		m := testManifest("go")
		m.Toolchains[0].Version = version
		unpinned, _ := m.open()
		if open := slices.ContainsFunc(unpinned, func(s string) bool { return strings.HasPrefix(s, "toolchain go:") }); open == exact {
			t.Errorf("%q: open %v, exact %v", version, open, exact)
		}
	}
	m := testManifest("go")
	m.ImageDigest = text("sha256:" + strings.Repeat("a", 64))
	path := filepath.Join(t.TempDir(), "go.json")
	writeHashed(t, path, m)
	if code, out := cli("check-manifest", "--manifest", path, "--complete"); code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	m.Toolchains[0].Version = ">= 1.27.0"
	writeHashed(t, path, m)
	if code, out := cli("check-manifest", "--manifest", path); code != 0 || !strings.Contains(out, "open: toolchain go:") {
		t.Fatalf("exit %d: %s", code, out)
	}
	if code, out := cli("check-manifest", "--manifest", path, "--complete"); code != 1 || !strings.Contains(out, "refused: manifest-incomplete") {
		t.Fatalf("exit %d: %s", code, out)
	}
}

// hashedRuleRepo commits a hashed rule to main and returns a hash-rule call.
func hashedRuleRepo(t *testing.T) (repo gitRepo, rulePath string, hashRule func() (int, string)) {
	t.Helper()
	repo = newGitRepo(t)
	fixture, named := namedDir(t, nil)
	body, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	repo.write("rule.json", string(body))
	repo.commit("rule")
	rulePath = filepath.Join(repo.root, "rule.json")
	pools := sealedPools(t)
	hashRule = func() (int, string) { return cli("hash-rule", "--rule", rulePath, "--named", named, "--pools", pools) }
	if code, out := hashRule(); code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	repo.commit("hash the rule")
	return repo, rulePath, hashRule
}

// lowerThreshold edits the rule and leaves its hash file alone.
func lowerThreshold(t *testing.T, path string) {
	t.Helper()
	var r rule
	if err := readEvidence(path, &r); err != nil {
		t.Fatal(err)
	}
	r.MinTests--
	writeJSON(t, path, r)
}

// changeRule lowers a threshold and deletes the hash file.
func changeRule(t *testing.T, path string) {
	t.Helper()
	lowerThreshold(t, path)
	if err := os.Remove(hashPath(path)); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

// Deleting the hash file does not let a changed rule be hashed again.
func TestHashedRuleBinds_PRR_V1_001(t *testing.T) {
	refused := func(t *testing.T, hashRule func() (int, string), path, code string, parts ...string) {
		t.Helper()
		got, out := hashRule()
		if got != 1 || !strings.Contains(out, "refused: "+code) {
			t.Fatalf("exit %d: %s", got, out)
		}
		for _, p := range parts {
			if !strings.Contains(out, p) {
				t.Fatalf("%q is not in %s", p, out)
			}
		}
		if _, err := os.Stat(hashPath(path)); !os.IsNotExist(err) {
			t.Fatal("a refused rule was hashed")
		}
	}
	t.Run("unchanged", func(t *testing.T) {
		_, path, hashRule := hashedRuleRepo(t)
		if err := os.Remove(hashPath(path)); err != nil {
			t.Fatal(err)
		}
		if code, out := hashRule(); code != 0 {
			t.Fatalf("exit %d: %s", code, out)
		}
	})
	t.Run("hash file deleted", func(t *testing.T) {
		_, path, hashRule := hashedRuleRepo(t)
		changeRule(t, path)
		refused(t, hashRule, path, "rule-hash-mismatch", "refs/heads/main")
	})
	t.Run("deletion committed", func(t *testing.T) {
		repo, path, hashRule := hashedRuleRepo(t)
		changeRule(t, path)
		repo.commit("drop the hash")
		refused(t, hashRule, path, "rule-hash-mismatch", "refs/heads/main")
	})
	t.Run("hashed after the candidate tag", func(t *testing.T) {
		repo, path, hashRule := hashedRuleRepo(t)
		repo.git("tag", firstCandidateTag, "HEAD~1")
		changeRule(t, path)
		refused(t, hashRule, path, "rule-hash-mismatch", "refs/heads/main")
	})
	t.Run("hashed at the candidate tag only", func(t *testing.T) {
		repo, path, hashRule := hashedRuleRepo(t)
		repo.git("tag", firstCandidateTag)
		repo.git("update-ref", "refs/remotes/origin/main", "HEAD~1")
		changeRule(t, path)
		refused(t, hashRule, path, "rule-hash-mismatch", "refs/tags/"+firstCandidateTag)
	})
	t.Run("draft on another branch", func(t *testing.T) {
		repo, path, hashRule := hashedRuleRepo(t)
		repo.git("checkout", "--quiet", "-b", "draft")
		repo.git("branch", "--force", "main", "HEAD~1")
		changeRule(t, path)
		if code, out := hashRule(); code != 0 {
			t.Fatalf("a draft binds the rule: exit %d: %s", code, out)
		}
	})
	// Git leaves a side branch out of a file's history when the merge took
	// nothing from it, unless the full history is asked for.
	t.Run("dropped by a merge", func(t *testing.T) {
		repo, path, hashRule := hashedRuleRepo(t)
		repo.git("branch", "side")
		repo.git("reset", "--quiet", "--hard", "HEAD~1")
		repo.write("other", "x\n")
		repo.commit("other")
		repo.git("merge", "--quiet", "--no-ff", "--no-commit", "side")
		repo.git("rm", "--quiet", "--force", "rule.json.sha256")
		repo.commit("merge side without the hash")
		repo.git("branch", "--delete", "--force", "side")
		if parents := strings.Fields(repo.git("log", "-1", "--format=%P")); len(parents) != 2 {
			t.Fatalf("the merge has parents %v", parents)
		}
		changeRule(t, path)
		refused(t, hashRule, path, "rule-hash-mismatch", "refs/heads/main")
	})
	t.Run("no main branch", func(t *testing.T) {
		repo, path, hashRule := hashedRuleRepo(t)
		repo.git("tag", firstCandidateTag, "HEAD~1")
		repo.git("branch", "--move", "main", "trunk")
		changeRule(t, path)
		refused(t, hashRule, path, "seal-ref-unreadable", "main")
	})
	t.Run("shallow clone", func(t *testing.T) {
		repo, path, hashRule := hashedRuleRepo(t)
		changeRule(t, path)
		repo.commit("drop the hash")
		repo.write(".git/shallow", repo.git("rev-parse", "HEAD")+"\n")
		refused(t, hashRule, path, "seal-ref-unreadable", "shallow")
	})
}

// Every command that reads the rule compares it with its committed hashes, so
// writing a new hash beside an edited rule does not help.
func TestEditedRuleRefusedEverywhere_PRR_V1_001(t *testing.T) {
	held := newGitRepo(t)
	held.write("go.sum", "x\n")
	drawn := newRealDraw(t, held.commit("pin"), nil)
	manifests := t.TempDir()
	plain, swapped := filepath.Join(manifests, "go.json"), filepath.Join(manifests, "jest.json")
	writeHashed(t, plain, testManifest("go"))
	m := testManifest("jest")
	m.Swap = &swap{Replaces: "prettier/prettier", FailedCriterion: "tests", Evidence: number(3), Untouched: untouchedFixture()}
	writeHashed(t, swapped, m)
	pools := sealedPools(t)

	for name, tc := range map[string]struct {
		run func(rulePath string) (int, string)
		// unedited is the refusal of the unedited rule, if there is one.
		unedited string
	}{
		"check-rule": {run: func(p string) (int, string) { return cli("check-rule", "--rule", p, "--manifest", plain) }},
		"check-swap": {run: func(p string) (int, string) {
			return cli("check-swap", "--rule", p, "--manifest", swapped, "--pools", pools)
		}, unedited: "rule-already-hashed"},
		"seal-pools": {run: func(p string) (int, string) { return cli("seal-pools", "--rule", p, "--pools", pools) }},
		"freeze-list": {run: func(p string) (int, string) {
			list := filepath.Join(t.TempDir(), "list.json")
			code, out := cli(append([]string{"freeze-list", "--draw", drawn.draw, "--checks", drawn.checks, "--rule", p, "--out", list}, drawn.flags()...)...)
			if _, err := os.Stat(list); code != 0 && !os.IsNotExist(err) {
				t.Error("a refused list was written")
			}
			return code, out
		}},
		"gate-heldout": {run: func(p string) (int, string) {
			_, err := heldoutGate(context.Background(), gateRequest{Repo: drawn.repo.root, Remote: "origin", Tag: firstCandidateTag, List: drawn.list,
				Pools: drawn.pools, Rule: p, Family: "go", Checkout: held.root, Box: "fixture-box", OS: "linux"})
			if err != nil {
				return 1, "refused: " + err.Error()
			}
			return 0, ""
		}},
		"hash-rule": {},
	} {
		t.Run(name, func(t *testing.T) {
			repo, path, hashRule := hashedRuleRepo(t)
			run := func() (int, string) { return hashRule() }
			if tc.run != nil {
				run = func() (int, string) { return tc.run(path) }
			}
			if code, out := run(); code != 0 && (tc.unedited == "" || !strings.Contains(out, "refused: "+tc.unedited)) {
				t.Fatalf("the unedited rule: exit %d: %s", code, out)
			}
			refused := func(when string) {
				t.Helper()
				if code, out := run(); code != 1 || !strings.Contains(out, "refused: rule-hash-mismatch") || !strings.Contains(out, "refs/heads/main") {
					t.Errorf("%s: exit %d: %s", when, code, out)
				}
			}
			lowerThreshold(t, path)
			if err := writeHashFile(path); err != nil {
				t.Fatal(err)
			}
			refused("hash rewritten")
			repo.commit("rewrite the hash")
			refused("rewritten hash committed")
			if err := os.Remove(hashPath(path)); err != nil {
				t.Fatal(err)
			}
			refused("hash file deleted")
		})
	}
}

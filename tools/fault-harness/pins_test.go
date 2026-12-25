// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// pinnedFixture is a synthetic repository, a sealed one-case fault set for it
// and a manifest that matches both the repository and this host.
type pinnedFixture struct {
	repo       *fixtureRepo
	base, head string
	args       []string // `run` without --manifest and --out
	clones     string
	manifest   map[string]any
	digest     string // file the imageDigest observer prints
}

func newPinnedFixture(t *testing.T) *pinnedFixture {
	t.Helper()
	ctx := context.Background()
	f := &pinnedFixture{repo: newFixtureRepo(t), clones: t.TempDir()}
	f.repo.writeGoModule()
	f.base = f.repo.commit("base")
	f.repo.write("leaf.go", "package leaf\n\nfunc Value() int { return 3 - 2 }\n")
	f.head = f.repo.commit("pr: compute the value")
	pre := basePrereg(t)
	pre.Repository.SHA = f.head
	prePath, preHash := writePrereg(t, pre)
	var w bytes.Buffer
	if code := run(ctx, []string{"generate-go", "--preregistration", prePath, "--hash", preHash, "--root", f.repo.root, "--pr", "7", "--base", f.base, "--head", f.head}, &w); code != 0 {
		t.Fatalf("generate-go: %d %s", code, w.String())
	}
	var c harnessCase
	if err := json.Unmarshal(w.Bytes(), &c); err != nil {
		t.Fatal(err)
	}
	p, err := loadPreregistration(prePath, preHash)
	if err != nil {
		t.Fatal(err)
	}
	setPath := writeJSON(t, faultSet{Profile: faultSetProfile, PreregistrationSHA256: p.SHA256, Runner: "go", Cases: []harnessCase{c}})
	setBody, _ := os.ReadFile(setPath)
	sealPath := writeJSON(t, sealRecord{Profile: sealProfile, Runner: "go", PreregistrationSHA256: p.SHA256, RuleSHA256: p.RevertRule.SHA256, FaultSetSHA256: sha(setBody)})
	planner, mode := fakePlanner(t)
	setMode(t, mode, "go:oracle.invalid/leaf")
	f.args = []string{"run", "--preregistration", prePath, "--hash", preHash, "--set", setPath, "--seal", sealPath, "--root", f.repo.root, "--clones", f.clones, "--corvint", planner,
		"--record", filepath.Join(t.TempDir(), "run.json")}
	goVersion, err := command(ctx, f.repo.root, time.Minute, "go", "env", "GOVERSION")
	if err != nil {
		t.Fatal(err)
	}
	goMod, _ := os.ReadFile(filepath.Join(f.repo.root, "go.mod"))
	f.digest = filepath.Join(t.TempDir(), "digest")
	if err := os.WriteFile(f.digest, []byte("sha256:feed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.manifest = map[string]any{
		"profile": manifestProfile, "role": "named", "runner": "go",
		"repository":  map[string]any{"slug": "example/go-repo", "sha": f.head},
		"lockfiles":   []any{map[string]any{"path": "go.mod", "kind": "dependency-manifest", "sha256": sha(goMod)}},
		"toolchains":  []any{map[string]any{"name": "go", "version": strings.TrimPrefix(strings.Fields(string(goVersion))[0], "go")}},
		"imageDigest": map[string]any{"status": "OBSERVED", "text": "sha256:feed"},
	}
	return f
}

// run writes the manifest and executes `run` with it.
func (f *pinnedFixture) run(t *testing.T, manifest map[string]any, extra ...string) (int, string, results) {
	t.Helper()
	path := writeJSON(t, manifest)
	body, _ := os.ReadFile(path)
	if err := os.WriteFile(path+".sha256", []byte(sha(body)+"  file.json\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "results.json")
	args := slices.Concat(f.args, []string{"--manifest", path, "--manifest-hash", path + ".sha256", "--out", out}, extra)
	var w bytes.Buffer
	code := run(context.Background(), args, &w)
	var res results
	if raw, err := os.ReadFile(out); err == nil {
		if err := decodeStrict(raw, &res); err != nil {
			t.Fatal(err)
		}
	}
	return code, w.String(), res
}

// TestPinMismatch_FIH_V1_009 changes one pin at a time: the run refuses with
// pin-mismatch and clones and runs nothing.
func TestPinMismatch_FIH_V1_009(t *testing.T) {
	f := newPinnedFixture(t)
	digest := "imageDigest=cat " + f.digest
	with := func(key string, v any) map[string]any {
		m := maps.Clone(f.manifest)
		m[key] = v
		return m
	}
	tool := func(name, version string) []any {
		return []any{map[string]any{"name": name, "version": version}}
	}
	for name, tc := range map[string]struct {
		manifest map[string]any
		observe  []string
		want     string
	}{
		"runner":            {with("runner", "jest"), []string{digest}, "is for runner"},
		"repository":        {with("repository", map[string]any{"slug": "example/go-repo", "sha": f.base}), []string{digest}, "the manifest pins"},
		"lockfile":          {with("lockfiles", []any{map[string]any{"path": "go.mod", "sha256": strings.Repeat("0", 64)}}), []string{digest}, "go.mod is"},
		"missing lockfile":  {with("lockfiles", []any{map[string]any{"path": "go.sum", "sha256": strings.Repeat("0", 64)}}), []string{digest}, "go.sum at the pin"},
		"toolchain":         {with("toolchains", tool("go", "1.2.3")), []string{digest}, "go is"},
		"version range":     {with("toolchains", tool("go", ">=1.27")), []string{digest}, "not an exact version"},
		"unobserved tool":   {with("toolchains", tool("yarn", "4.1.0")), []string{digest}, "nothing observes yarn"},
		"image digest":      {f.manifest, []string{"imageDigest=echo sha256:beef"}, "imageDigest is"},
		"unobserved digest": {f.manifest, nil, "nothing observes imageDigest"},
		"open digest":       {with("imageDigest", map[string]any{"status": "NOT_OBSERVED", "reason": "no image"}), []string{digest}, "leaves imageDigest open"},
		"browser build":     {with("browserBuild", map[string]any{"status": "OBSERVED", "text": "chromium 1200"}), []string{digest, "browserBuild=echo chromium 1201"}, "browserBuild is"},
	} {
		var extra []string
		for _, o := range tc.observe {
			extra = append(extra, "--observe", o)
		}
		code, out, _ := f.run(t, tc.manifest, extra...)
		if code != 1 || !strings.Contains(out, "refused: pin-mismatch") || !strings.Contains(out, tc.want) {
			t.Errorf("%s: %d %s", name, code, out)
		}
		if entries, _ := os.ReadDir(f.clones); len(entries) != 0 {
			t.Fatalf("%s: a refused run cloned", name)
		}
	}
	if code, out, _ := f.run(t, f.manifest, "--observe", digest, "--observe", "yarn=echo 1"); code != 2 || !strings.Contains(out, "names no pin") {
		t.Errorf("an observer without a pin: %d %s", code, out)
	}
	path := writeJSON(t, f.manifest)
	if err := os.WriteFile(path+".sha256", []byte(strings.Repeat("0", 64)+"  file.json\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := loadPinManifest(path, path+".sha256"); refusalCode(err) != "pin-mismatch" {
		t.Errorf("an edited manifest: %v", err)
	}
}

func TestReportsVersion_FIH_V1_009(t *testing.T) {
	for _, tc := range []struct {
		output, version string
		want            bool
	}{
		{"go1.27.1", "1.27.1", true}, {"Python 3.12.4", "3.12.4", true}, {"v22.1.0", "v22.1.0", true}, {"ruby 3.3.1 (2026) [x]", "3.3.1", true},
		{"go1.27.10", "1.27.1", false}, {"go11.27.1", "1.27.1", false}, {"go1.27.1-rc1", "1.27.1", false}, {"5.1.27.1", "1.27.1", false}, {"", "1.27.1", false},
	} {
		if got := reportsVersion(tc.output, tc.version); got != tc.want {
			t.Errorf("%q names %s: %t", tc.output, tc.version, got)
		}
	}
	// The default observer asks through the argv that runs the suite.
	opt := adapterOptions{GoTest: []string{"box", "go", "test"}, Pytest: []string{"/venv/bin/python", "-m", "pytest"}}
	if got := versionCommands("go", opt)["go"]; !slices.Equal(got, []string{"box", "go", "env", "GOVERSION"}) {
		t.Errorf("go observer %q", got)
	}
	if got := versionCommands("pytest", opt)["python"]; !slices.Equal(got, []string{"/venv/bin/python", "--version"}) {
		t.Errorf("python observer %q", got)
	}
	if got := versionCommands("pytest", adapterOptions{Pytest: []string{"/bin/run-pytest"}}); got != nil {
		t.Errorf("an unknown wrapper has an observer: %q", got)
	}
}

// TestRunnerVersionCommands_FIH_V1_009: a JavaScript or Ruby runner has a
// default observer only when its argv names the program itself, so asking for a
// version fetches nothing. Every other pin is refused with the reason.
func TestRunnerVersionCommands_FIH_V1_009(t *testing.T) {
	minitest := "require 'minitest'; puts Minitest::VERSION"
	for _, tc := range []struct {
		runner string
		argv   []string
		want   map[string][]string
	}{
		{"vitest", defaultVitest, map[string][]string{"vitest": {"npx", "--no-install", "vitest", "--version"}}},
		{"vitest", []string{"/bin/vitest", "run", "--globals"}, map[string][]string{"vitest": {"/bin/vitest", "--version"}}},
		{"vitest", []string{"npx", "vitest", "run"}, nil},
		{"vitest", []string{"pnpm", "vitest", "run"}, nil},
		{"jest", defaultJest, map[string][]string{"jest": {"npx", "--no-install", "jest", "--version"}}},
		{"jest", []string{"node_modules/.bin/jest", "--ci"}, map[string][]string{"jest": {"node_modules/.bin/jest", "--version"}}},
		{"jest", []string{"yarn", "jest"}, nil},
		{"minitest", []string{"/bin/ruby", "-Itest"}, map[string][]string{"ruby": {"/bin/ruby", "--version"}, "minitest": {"/bin/ruby", "-Itest", "-e", minitest}}},
		{"minitest", defaultMinitest, nil},
		{"rspec", defaultRSpec, nil},
		{"rspec", []string{"rspec"}, nil},
		{"playwright", nil, nil},
	} {
		opt := adapterOptions{Vitest: tc.argv, Jest: tc.argv, RSpec: tc.argv, Minitest: tc.argv}
		if got := versionCommands(tc.runner, opt); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s %q: %q", tc.runner, tc.argv, got)
		}
	}

	f := newPinnedFixture(t)
	for name, why := range map[string]string{"vitest": "npx --no-install vitest", "jest": "npx --no-install jest", "rspec": "rspec --version", "minitest": "bundle exec", "ruby": "bundle exec", "playwright": "no playwright adapter"} {
		manifest := maps.Clone(f.manifest)
		manifest["toolchains"] = []any{map[string]any{"name": name, "version": "1.2.3"}}
		code, out, res := f.run(t, manifest, "--observe", "imageDigest=cat "+f.digest)
		if code == 0 || len(res.Cases) != 0 || !strings.Contains(out, "pin-mismatch") || !strings.Contains(out, "--observe "+name+"=COMMAND") || !strings.Contains(out, why) {
			t.Errorf("%s: exit %d, %d cases, %s", name, code, len(res.Cases), out)
		}
	}
}

// TestHeldOutNeedsManifest_FIH_V1_009 refuses a held-out run that names no
// manifest; another run without one says its pins were not checked.
func TestHeldOutNeedsManifest_FIH_V1_009(t *testing.T) {
	ctx := context.Background()
	_, _, held := heldoutPrereg(t)
	held.HeldOut = true
	if _, err := pinsForRun(ctx, &bytes.Buffer{}, held, runConfig{}, nil, adapterOptions{}, "", "", nil); refusalCode(err) != "pin-mismatch" {
		t.Errorf("held-out run without a manifest: %v", err)
	}
	held.HeldOut = false
	if rep, err := pinsForRun(ctx, &bytes.Buffer{}, held, runConfig{}, nil, adapterOptions{}, "", "", nil); rep != nil || err != nil {
		t.Errorf("named run without a manifest: %v %v", rep, err)
	}
}

// TestCostMeasures_FIH_V1_009_010 runs one sealed set against matching pins,
// first as is and then with both cost measures: the kills, misses and plan
// kinds agree.
func TestCostMeasures_FIH_V1_009_010(t *testing.T) {
	f := newPinnedFixture(t)
	observe := []string{"--observe", "imageDigest=cat " + f.digest}
	code, out, plain := f.run(t, f.manifest, observe...)
	if code != 0 || plain.Pins == nil || len(plain.Pins.Observed) != 2 || len(plain.Pins.LockfileDrift) != 0 || plain.CostMeasures != 0 {
		t.Fatalf("matching pins: %d %s %+v", code, out, plain.Pins)
	}
	code, out, cheap := f.run(t, f.manifest, append(observe, "--cost-measures", "2")...)
	if code != 0 || cheap.CostMeasures != 2 || len(cheap.Baselines) != 1 || cheap.Baselines[0].SHA != f.head {
		t.Fatalf("both measures: %d %s %+v", code, out, cheap.Baselines)
	}
	for i, r := range plain.Cases[0].Faults {
		c := cheap.Cases[0].Faults[i]
		if r.Status != faultKilled || c.Status != r.Status || c.PlanKind != r.PlanKind || !reflect.DeepEqual(c.Kills, r.Kills) || !reflect.DeepEqual(c.Misses, r.Misses) {
			t.Errorf("fault %s: %+v, with the measures %+v", r.ID, r, c)
		}
	}
	if code, _, _ := f.run(t, f.manifest, append(observe, "--cost-measures", "3")...); code != 2 {
		t.Errorf("an unknown measure: exit %d", code)
	}
}

// scriptedAdapter answers each run from a function of the checkout and the
// selection, and records the selections.
type scriptedAdapter struct {
	runs   [][]planEntry
	answer func(root string, entries []planEntry) (RunResult, error)
}

func (*scriptedAdapter) Runner() string { return "go" }

func (a *scriptedAdapter) Run(_ context.Context, root string, entries []planEntry) (RunResult, error) {
	a.runs = append(a.runs, entries)
	return a.answer(root, entries)
}

func (*scriptedAdapter) DependentUnits(context.Context, string, []string) ([]string, error) {
	return nil, nil
}

// TestOneBaselinePerPin_FIH_V1_010 counts the suite runs of two case heads
// under each measure, and checks the paths that differ from a full rerun.
func TestOneBaselinePerPin_FIH_V1_010(t *testing.T) {
	ctx := context.Background()
	repo := newFixtureRepo(t)
	repo.writeGoModule()
	pin := repo.commit("pin")
	var heads []string
	for _, v := range []string{"2 - 1", "3 - 2"} {
		repo.write("leaf.go", "package leaf\n\nfunc Value() int { return "+v+" }\n")
		heads = append(heads, repo.commit("pr "+v))
	}
	const value, extra = "go:oracle.invalid/leaf#TestValue", "go:oracle.invalid/leaf#TestExtra"
	faulted := func(root string) bool {
		body, _ := os.ReadFile(filepath.Join(root, "leaf.go"))
		return bytes.Contains(body, []byte("+"))
	}
	run := func(cfg runConfig, answer func(string, []planEntry) (RunResult, error)) (*scriptedAdapter, *harness, []caseResult) {
		a := &scriptedAdapter{answer: answer}
		cfg.Source, cfg.Clones, cfg.Adapter = repo.root, t.TempDir(), a
		planner, mode := fakePlanner(t)
		setMode(t, mode, "go:oracle.invalid/leaf")
		cfg.Binary = planner
		h := newHarness(cfg)
		var out []caseResult
		for i, head := range heads {
			f := fault{ID: "m1", Path: "leaf.go", Line: 3, Offset: len("package leaf\n\nfunc Value() int { return 2 "), Before: "-", After: "+", Operator: "arithmetic-swap"}
			out = append(out, h.runCase(ctx, harnessCase{ID: []string{"a", "b"}[i], Kind: "mutants", PR: i + 1, BaseSHA: pin, HeadSHA: head, Faults: []fault{f}}))
		}
		if entries, _ := os.ReadDir(cfg.Clones); len(entries) != 0 {
			t.Fatalf("clones leaked: %v", entries)
		}
		return a, h, out
	}
	killed := func(root string, entries []planEntry) (RunResult, error) {
		res := RunResult{value: Pass}
		if faulted(root) {
			res[value] = Fail
		}
		if entries == nil {
			res[extra] = Pass
		}
		return res, nil
	}
	for _, tc := range []struct {
		cfg              runConfig
		runs, whole, pin int
	}{
		{runConfig{}, 12, 12, 0},
		// Each head other than the pin adds three runs without the fault.
		{runConfig{PinSHA: pin}, 15, 15, 1},
		// So do reruns of the failing tests, and one whole run of the clean head.
		{runConfig{PinSHA: pin, ConfirmFailingOnly: true}, 17, 7, 1},
	} {
		a, h, cases := run(tc.cfg, killed)
		whole := 0
		for _, e := range a.runs {
			if e == nil {
				whole++
			} else if !reflect.DeepEqual(e, []planEntry{{Unit: "go:oracle.invalid/leaf", Run: []string{"TestValue"}}}) {
				t.Errorf("%+v reran %v", tc.cfg, e)
			}
		}
		records := h.baselineRecords()
		if len(a.runs) != tc.runs || whole != tc.whole || (tc.pin == 1 && (len(records) != 1 || records[0].SHA != pin)) {
			t.Errorf("pin %q failing-only %t: %d runs, %d whole, baselines %+v", tc.cfg.PinSHA, tc.cfg.ConfirmFailingOnly, len(a.runs), whole, records)
		}
		for _, c := range cases {
			if c.Status != caseCounted || c.Faults[0].Status != faultKilled || !slices.Equal(c.Faults[0].Kills, []string{value}) {
				t.Errorf("case %+v", c)
			}
		}
	}
	cheap := runConfig{PinSHA: pin, ConfirmFailingOnly: true}
	// A fault no test catches costs one run, and its head one without the fault.
	a, _, cases := run(cheap, func(string, []planEntry) (RunResult, error) { return RunResult{value: Pass}, nil })
	if len(a.runs) != 3+2*2 || cases[0].Faults[0].Status != faultNoKill {
		t.Errorf("no kill: %d runs, %+v", len(a.runs), cases[0].Faults[0])
	}
	// A rerun of the failing tests alone that gives no outcome falls back to
	// the whole suite.
	_, _, cases = run(cheap, func(root string, entries []planEntry) (RunResult, error) {
		if entries != nil {
			return nil, errors.New("does not run alone")
		}
		return killed(root, entries)
	})
	if cases[0].Faults[0].Status != faultKilled {
		t.Errorf("fallback: %+v", cases[0].Faults[0])
	}
	// The pin's suite may be smaller than the head's: a plan that leaves out a
	// unit only the head has is narrowed.
	_, _, cases = run(cheap, func(root string, entries []planEntry) (RunResult, error) {
		res := RunResult{value: Pass}
		if faulted(root) {
			res[value] = Fail
			if entries == nil {
				res["go:oracle.invalid/leaf/later#TestLater"] = Pass
			}
		}
		return res, nil
	})
	if got := cases[0].Faults[0].PlanKind; got != "NARROWED" {
		t.Errorf("plan kind %s", got)
	}
	// An unavailable pin is a failed measurement, never an excluded case.
	_, _, cases = run(runConfig{PinSHA: strings.Repeat("e", 40)}, killed)
	if cases[0].Status != caseError {
		t.Errorf("unavailable pin: %+v", cases[0])
	}
	// The one baseline's quarantined tests are read for every head.
	flaky := []baselineRecord{{SHA: pin, Quarantined: []string{"go:oracle.invalid/other#TestFlaky"}}}
	res := []caseResult{{ID: "a", HeadSHA: heads[0], Status: caseCounted, Faults: []faultResult{{ID: "m1", Status: faultKilled, Planned: true, PlanKind: "NARROWED", DependentUnits: []string{"go:oracle.invalid/other"}, Plan: []planEntry{{Unit: "go:oracle.invalid/leaf"}}}}}}
	if got := omittedQuarantined(flaky, res); len(got) != 1 {
		t.Errorf("omitted quarantined tests of the pin: %+v", got)
	}
}

// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// heldoutPrereg is a hashed held-out pre-registration with a fixture draw.
func heldoutPrereg(t *testing.T) (path, hash string, lp loadedPreregistration) {
	t.Helper()
	p := basePrereg(t)
	p.HeldOut, p.ExclusionBudget = true, 2
	draw := writeJSON(t, map[string]string{"draw": "fixture"})
	body, err := os.ReadFile(draw)
	if err != nil {
		t.Fatal(err)
	}
	p.DrawRecord = &struct {
		Path   string `json:"path"`
		SHA256 string `json:"sha256"`
	}{draw, sha(body)}
	path, hash = writePrereg(t, p)
	if lp, err = loadPreregistration(path, hash); err != nil {
		t.Fatal(err)
	}
	return path, hash, lp
}

func heldoutGateFor(p loadedPreregistration) heldoutGateRecord {
	return heldoutGateRecord{Profile: heldoutGateProfile, Family: "go", Slug: p.Repository.Name, Runner: p.Runner, SHA: p.Repository.SHA,
		Tag: "v1.0.0-rc.6", TagCommit: strings.Repeat("d", 40), ListSHA256: strings.Repeat("e", 64), Box: "fixture", OS: "linux"}
}

// TestHeldoutRunCases_FIH_V1_012 maps every case status to the outcome the
// held-out verdict counts, and keeps a miss.
func TestHeldoutRunCases_FIH_V1_012(t *testing.T) {
	_, _, lp := heldoutPrereg(t)
	missed := caseResult{ID: "m", Kind: "mutants", Status: caseCounted, Faults: []faultResult{
		{ID: "m1", Status: faultKilled, PlanKind: "FULL", Kills: []string{"go:p#A"}},
		{ID: "m2", Status: faultKilled, PlanKind: "NARROWED", Kills: []string{"go:p#B", "go:p#A"}, Misses: []string{"go:p#B", "go:p#A"},
			Plan: []planEntry{{Unit: "go:p"}, {Unit: "go:q"}}, DependentUnits: []string{"go:p"}},
		{ID: "m3", Status: faultKilled, PlanKind: "NARROWED", Kills: []string{"go:p#A"}, Misses: []string{"go:p#A"}},
	}}
	res := fixtureResults(fixtureCases("c", "mutants", caseCounted, "NARROWED", "line", 1), fixtureCases("f", "mutants", caseCounted, "FULL", "line", 1),
		fixtureCases("u", "revert", caseCounted, "UNKNOWN", "line", 1), fixtureCases("n", "mutants", caseDropped, "", "", 1),
		fixtureCases("e", "mutants", caseError, "", "", 1), fixtureCases("x", "mutants", caseExcluded, "", "", 1), []caseResult{missed})
	res.Baselines = []baselineRecord{{SHA: "h", Suite: 500, Quarantined: []string{"go:p#Q"}, Unrunnable: []string{}},
		{SHA: "i", Suite: 480, Quarantined: []string{"go:p#Q"}, Unrunnable: []string{"go:p#R"}}}
	doc, err := buildHeldoutRun(lp, heldoutGateFor(lp), "one", nil, "no E2E suite", res)
	if err != nil {
		t.Fatal(err)
	}
	none := []string{}
	want := []heldoutRunCase{{"c0", "counted", none, 0}, {"f0", "refused", none, 0}, {"u0", "refused", none, 0}, {"n0", "no-kill", none, 0},
		{"e0", "error", none, 0}, {"x0", "error", none, 0}, {"m", "counted", []string{"go:p#A", "go:p#B"}, 1}}
	if !reflect.DeepEqual(doc.Cases, want) {
		t.Fatalf("cases %+v\nwant %+v", doc.Cases, want)
	}
	if doc.SuiteTests != 480 || !reflect.DeepEqual(doc.ExcludedTests, []string{"go:p#Q", "go:p#R"}) || doc.Fixture || doc.E2E == nil {
		t.Fatalf("run %+v", doc)
	}
}

// TestHeldoutRunRefusals_FIH_V1_012 refuses another repository's gate, a set
// that is not held out and an unstated E2E inventory.
func TestHeldoutRunRefusals_FIH_V1_012(t *testing.T) {
	_, _, lp := heldoutPrereg(t)
	_, _, named := verdictPrereg(t)
	gate := heldoutGateFor(lp)
	e2e := []heldoutE2ETest{{"e2e/a", true, "held-out-unnarrowed"}}
	for _, tc := range []struct {
		name, code string
		p          loadedPreregistration
		edit       func(*heldoutGateRecord)
		e2e        []heldoutE2ETest
		reason     string
	}{
		{"named repository", "held-out-not-drawn", named, func(*heldoutGateRecord) {}, e2e, ""},
		{"other profile", "held-out-gate-mismatch", lp, func(g *heldoutGateRecord) { g.Profile = "x" }, e2e, ""},
		{"other slug", "held-out-gate-mismatch", lp, func(g *heldoutGateRecord) { g.Slug = "other/repo" }, e2e, ""},
		{"other pin", "held-out-gate-mismatch", lp, func(g *heldoutGateRecord) { g.SHA = strings.Repeat("9", 40) }, e2e, ""},
		{"other runner", "held-out-gate-mismatch", lp, func(g *heldoutGateRecord) { g.Runner = "pytest" }, e2e, ""},
		{"no E2E statement", "held-out-e2e-unstated", lp, func(*heldoutGateRecord) {}, nil, ""},
		{"both E2E statements", "held-out-e2e-unstated", lp, func(*heldoutGateRecord) {}, e2e, "none"},
	} {
		g := gate
		tc.edit(&g)
		if _, err := buildHeldoutRun(tc.p, g, "one", tc.e2e, tc.reason, fixtureResults()); refusalCode(err) != tc.code {
			t.Errorf("%s: %v, want %s", tc.name, err, tc.code)
		}
	}
	if _, err := buildHeldoutRun(lp, gate, "one", e2e, "", fixtureResults()); err != nil {
		t.Errorf("matching gate: %v", err)
	}
}

// TestHeldoutRunCommand_FIH_V1_012 writes the record from sealed results and
// refuses results edited after the run.
func TestHeldoutRunCommand_FIH_V1_012(t *testing.T) {
	prePath, preHash, lp := heldoutPrereg(t)
	res := fixtureResults(fixtureCases("c", "mutants", caseCounted, "NARROWED", "line", 104), fixtureCases("n", "non-code", caseCounted, "NARROWED", "line", 32))
	res.PreregistrationSHA256 = lp.SHA256
	setPath, sealPath, res := sealFor(t, lp, res)
	record := recordFor(t, lp, res)
	out := filepath.Join(t.TempDir(), "run.json")
	command := func(res results) (int, string) {
		var w bytes.Buffer
		code := run(context.Background(), []string{"held-out-run", "--preregistration", prePath, "--hash", preHash, "--set", setPath, "--seal", sealPath,
			"--results", writeJSON(t, res), "--record", record, "--gate", writeJSON(t, heldoutGateFor(lp)), "--run-id", "one",
			"--e2e", writeJSON(t, heldoutE2EPlan{heldoutE2EProfile, []heldoutE2ETest{{"e2e/a", true, "held-out-unnarrowed"}}}), "--out", out}, &w)
		return code, w.String()
	}
	if code, w := command(res); code != 0 {
		t.Fatalf("held-out-run: %d %s", code, w)
	}
	var doc heldoutRunDoc
	raw, _ := os.ReadFile(out)
	if err := json.Unmarshal(raw, &doc); err != nil || doc.Profile != heldoutRunProfile || len(doc.Cases) != 136 || doc.E2ETests != 1 || doc.FaultSetSHA256 != res.FaultSetSHA256 {
		t.Fatalf("record %.300s %v", raw, err)
	}
	res.Baselines = []baselineRecord{{SHA: "h", Suite: 9000, Quarantined: []string{}, Unrunnable: []string{}}}
	if code, w := command(res); code != 1 || !strings.Contains(w, "refused: results-digest-mismatch") {
		t.Fatalf("edited results: %d %s", code, w)
	}
}

// heldoutSample is the record tools/proof-repositories reads in its own test,
// so a field that changes on either side fails one of the two.
const heldoutSample = "../proof-repositories/testdata/harness-run.json"

func TestHeldoutRunMatchesReader_FIH_V1_012(t *testing.T) {
	_, _, lp := heldoutPrereg(t)
	gate := heldoutGateFor(lp)
	gate.Slug, gate.SHA = "fixture/repo", strings.Repeat("c", 40)
	lp.Repository.Name, lp.Repository.SHA = gate.Slug, gate.SHA
	doc, err := buildHeldoutRun(lp, gate, "one", []heldoutE2ETest{{"e2e/a", true, "held-out-unnarrowed"}}, "",
		fixtureResults(fixtureCases("c", "mutants", caseCounted, "NARROWED", "line", 2), fixtureCases("n", "non-code", caseDropped, "", "", 1)))
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(heldoutSample)
	if err != nil || strings.TrimSpace(string(want)) != string(got) {
		t.Fatalf("%s: %v\ngot\n%s", heldoutSample, err, got)
	}
}

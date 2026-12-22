// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func heldoutFixture(runID string, counted, refused, missed int) heldoutRun {
	r := heldoutRun{Profile: runProfile, Fixture: true, RunID: runID, Family: "go", Slug: "fixture/go-a", SHA: strings.Repeat("c", 40),
		Tag: firstCandidateTag, TagCommit: strings.Repeat("d", 40), FaultSetSHA256: strings.Repeat("e", 64),
		SuiteTests: 1000, ExcludedTests: []string{}, E2E: []e2eSelection{}}
	for i := range counted {
		c := heldoutCase{ID: fmt.Sprintf("c%03d", i), Outcome: outcomeCounted, MissedTests: []string{}, OverSelected: 2}
		if i < missed {
			c.MissedTests = []string{"TestX"}
		}
		r.Cases = append(r.Cases, c)
	}
	for i := range refused {
		r.Cases = append(r.Cases, heldoutCase{ID: fmt.Sprintf("r%03d", i), Outcome: outcomeRefused, MissedTests: []string{}})
	}
	return r
}

func codes(v heldoutVerdict) []string {
	out := []string{}
	for _, b := range v.Blocks {
		out = append(out, b.Code)
	}
	return out
}

func verdictFor(t *testing.T, edit func(*heldoutRun), counted, refused, missed int) heldoutVerdict {
	t.Helper()
	a, b := heldoutFixture("1", counted, refused, missed), heldoutFixture("2", counted, refused, missed)
	if edit != nil {
		edit(&a)
		edit(&b)
	}
	v, err := buildHeldoutVerdict(a, b)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestMissBound_PRR_V1_008(t *testing.T) {
	v := verdictFor(t, nil, 100, 0, 4)
	if v.Status != statusBlock || !slices.Equal(codes(v), []string{"miss-bound-exceeded"}) {
		t.Fatalf("%+v", v)
	}
	// Wilson 95 percent interval for 4 of 100.
	if v.WilsonLower95 != 0.015663 || v.WilsonUpper95 != 0.098371 || !strings.Contains(v.Blocks[0].Detail, "1.57 to 9.84 percent") {
		t.Fatalf("interval %v %v: %s", v.WilsonLower95, v.WilsonUpper95, v.Blocks[0].Detail)
	}
	v = verdictFor(t, nil, 100, 0, 3)
	if v.Status != statusPass || len(v.Misses) != 3 || v.OverSelected != 200 {
		t.Fatalf("%+v", v)
	}
	if len(v.OwedActions) != 3 || !strings.Contains(v.OwedActions[0], "P1 ticket") {
		t.Fatalf("a miss within the bound owes no ticket: %+v", v.OwedActions)
	}
}

func TestRefusalCeiling_PRR_V1_008(t *testing.T) {
	v := verdictFor(t, nil, 100, 34, 0) // 34 of 134 is 25.4 percent
	if v.Status != statusBlock || !slices.Equal(codes(v), []string{"refusal-above-ceiling"}) {
		t.Fatalf("%+v", v)
	}
	if v := verdictFor(t, nil, 100, 33, 0); v.Status != statusPass {
		t.Fatalf("33 of 133 blocked: %+v", v)
	}
	// The spec's case: 26 of 100 refused. N then is 74, which also blocks.
	v = verdictFor(t, nil, 74, 26, 0)
	if v.Status != statusBlock || !slices.Contains(codes(v), "refusal-above-ceiling") || !slices.Contains(codes(v), "fault-count-short") {
		t.Fatalf("%+v", v)
	}
}

func TestOtherBlocks_PRR_V1_007_008(t *testing.T) {
	excluded := make([]string, 51)
	for i := range excluded {
		excluded[i] = fmt.Sprintf("T%d", i)
	}
	for want, edit := range map[string]func(*heldoutRun){
		"excluded-tests-above-ceiling": func(r *heldoutRun) { r.ExcludedTests = excluded },
		"failed-measurement":           func(r *heldoutRun) { r.Cases = append(r.Cases, heldoutCase{ID: "x", Outcome: outcomeError}) },
		"e2e-narrowed":                 func(r *heldoutRun) { r.E2E = []e2eSelection{{Test: "a.spec", Selected: false}} },
		"suite-unmeasured":             func(r *heldoutRun) { r.SuiteTests = 0 },
	} {
		if v := verdictFor(t, edit, 100, 0, 0); v.Status != statusBlock || !slices.Contains(codes(v), want) {
			t.Fatalf("%s: %+v", want, v)
		}
	}
	if v := verdictFor(t, func(r *heldoutRun) { r.ExcludedTests = excluded[:50] }, 100, 0, 0); v.Status != statusPass {
		t.Fatalf("5 percent excluded blocked: %+v", v)
	}
}

func TestRerunComparison_PRR_V1_008(t *testing.T) {
	a, b := heldoutFixture("1", 100, 0, 1), heldoutFixture("2", 100, 0, 0)
	v, err := buildHeldoutVerdict(a, b)
	if err != nil {
		t.Fatal(err)
	}
	if v.Status != statusBlock || !slices.Equal(codes(v), []string{"NON_REPRODUCIBLE"}) || !strings.Contains(v.Blocks[0].Detail, "c000") {
		t.Fatalf("%+v", v)
	}
	// Case order is not a difference; the same run given twice is not a rerun.
	b = heldoutFixture("2", 100, 0, 1)
	slices.Reverse(b.Cases)
	if v, err := buildHeldoutVerdict(a, b); err != nil || v.Status != statusPass {
		t.Fatalf("%+v %v", v, err)
	}
	_, err = buildHeldoutVerdict(a, a)
	wantRefusal(t, err, "rerun-missing")
	b.SHA = strings.Repeat("f", 40)
	_, err = buildHeldoutVerdict(a, b)
	wantRefusal(t, err, "rerun-not-identical", "sha")
}

func TestHeldoutRunIsBound_PRR_V1_009(t *testing.T) {
	a, b := heldoutFixture("1", 100, 0, 0), heldoutFixture("2", 100, 0, 0)
	a.Tag, b.Tag = "v1.0.0-rc.3", "v1.0.0-rc.3"
	_, err := buildHeldoutVerdict(a, b)
	wantRefusal(t, err, "held-out-before-rc")
	a = heldoutFixture("1", 100, 0, 0)
	a.Cases[1].ID = a.Cases[0].ID
	_, err = buildHeldoutVerdict(a, heldoutFixture("2", 100, 0, 0))
	wantRefusal(t, err, "run-invalid", "c000")
	a = heldoutFixture("1", 100, 0, 0)
	a.Cases[0].Outcome = "skipped"
	_, err = buildHeldoutVerdict(a, heldoutFixture("2", 100, 0, 0))
	wantRefusal(t, err, "run-invalid", "skipped")
}

func TestE2EUnnarrowed_PRR_V1_007(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tests")
	if err := os.WriteFile(path, []byte("b.spec.ts::two\na.spec.ts::one\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out := cli("plan-e2e", "--tests", path)
	if code != 0 || strings.Count(out, `"reason": "held-out-unnarrowed"`) != 2 || strings.Count(out, `"selected": true`) != 2 {
		t.Fatalf("exit %d: %s", code, out)
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out := cli("plan-e2e", "--tests", path); code != 1 || !strings.Contains(out, "refused: e2e-inventory-empty") {
		t.Fatalf("exit %d: %s", code, out)
	}
}

func TestHeldoutGate_PRR_V1_007_009(t *testing.T) {
	ctx := context.Background()
	repo, _ := candidateRepo(t, firstCandidateTag)
	held := newGitRepo(t)
	held.write("go.sum", "x\n")
	sha := held.commit("pin")
	dir := t.TempDir()
	listPath := filepath.Join(dir, "list.json")
	l := drawnList{Profile: listProfile}
	for _, f := range families {
		l.Families = append(l.Families, listEntry{drawnCheck: drawnCheck{Family: f.Name, Slug: "fixture/" + f.Name, Runner: f.Runners[0], SHA: sha}, Status: statusUsable})
	}
	l.Families[1].Status, l.Families[1].FailedCheck = statusUnusable, "pin"
	writeHashed(t, listPath, l)
	req := gateRequest{Repo: repo.root, Remote: "origin", Tag: firstCandidateTag, List: listPath, Family: "go", Checkout: held.root, Box: "fixture-box", OS: "linux"}
	rec, err := heldoutGate(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if rec.TagCommit != repo.git("rev-parse", "HEAD") || rec.SHA != sha || rec.Box != "fixture-box" {
		t.Fatalf("%+v", rec)
	}
	refusedWith := func(code string, edit func(*gateRequest), parts ...string) {
		t.Helper()
		r := req
		edit(&r)
		_, err := heldoutGate(ctx, r)
		wantRefusal(t, err, code, parts...)
	}
	for _, tag := range []string{"", "main", "v1.0.0-rc.3", "v1.0.0", "v1.0.0-rc.9"} {
		refusedWith("held-out-before-rc", func(r *gateRequest) { r.Tag = tag })
	}
	repo.git("tag", "v1.0.0-rc.5")
	refusedWith("held-out-before-rc", func(r *gateRequest) { r.Tag = "v1.0.0-rc.5" }, "not pushed")
	refusedWith("held-out-wrong-host", func(r *gateRequest) { r.OS = "windows" })
	refusedWith("held-out-wrong-host", func(r *gateRequest) { r.Box = "" })
	refusedWith("held-out-unusable", func(r *gateRequest) { r.Family = "js-ts" }, "pin")

	held.write(".corvint/flows.json", "{}\n")
	refusedWith("held-out-flows-present", func(*gateRequest) {}, ".corvint/flows.json")
	if err := os.RemoveAll(filepath.Join(held.root, ".corvint")); err != nil {
		t.Fatal(err)
	}
	held.write("later", "x\n")
	held.commit("later")
	refusedWith("pin-mismatch", func(*gateRequest) {})
	repo.write("later", "x\n")
	repo.commit("later")
	refusedWith("candidate-not-checked-out", func(*gateRequest) {})

	l.Fixture = true
	writeHashed(t, listPath, l)
	refusedWith("fixture-evidence", func(*gateRequest) {})
}

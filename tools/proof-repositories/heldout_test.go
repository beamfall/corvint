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

// firstHeldOutTag is the narrowing candidate, the first tag a held-out run accepts.
const firstHeldOutTag = "v1.0.0-rc.6"

// pushHeldOutTag moves the tag of the narrowing candidate to HEAD and pushes it.
func pushHeldOutTag(repo gitRepo) {
	repo.git("tag", "--force", "-a", "-m", firstHeldOutTag, firstHeldOutTag)
	repo.git("push", "--quiet", "--force", "origin", "refs/tags/"+firstHeldOutTag)
}

func heldoutFixture(runID string, counted, refused, missed int) heldoutRun {
	r := heldoutRun{Profile: runProfile, Fixture: true, RunID: runID, Family: "go", Slug: "fixture/go-a", Runner: "go", SHA: strings.Repeat("c", 40),
		Tag: firstHeldOutTag, TagCommit: strings.Repeat("d", 40), FaultSetSHA256: strings.Repeat("e", 64),
		SuiteTests: 1000, ExcludedTests: []string{}, NoE2EReason: "a Go library", E2E: []e2eSelection{}}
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

// withE2E gives a run n E2E tests, all selected.
func withE2E(r *heldoutRun, n int) {
	r.E2ETests, r.NoE2EReason, r.E2E = n, "", []e2eSelection{}
	for i := range n {
		r.E2E = append(r.E2E, e2eSelection{fmt.Sprintf("%d.spec", i), true, unnarrowed})
	}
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
		"failed-measurement": func(r *heldoutRun) {
			r.Cases = append(r.Cases, heldoutCase{ID: "x", Outcome: outcomeError, MissedTests: []string{}})
		},
		"e2e-narrowed":     func(r *heldoutRun) { withE2E(r, 1); r.E2E[0].Selected = false },
		"suite-unmeasured": func(r *heldoutRun) { r.SuiteTests = 0 },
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
	for _, tag := range []string{"v1.0.0-rc.3", firstCandidateTag, "v1.0.0-rc.5"} {
		a.Tag, b.Tag = tag, tag
		_, err := buildHeldoutVerdict(a, b)
		wantRefusal(t, err, "held-out-before-rc")
	}
	a = heldoutFixture("1", 100, 0, 0)
	a.Cases[1].ID = a.Cases[0].ID
	_, err := buildHeldoutVerdict(a, heldoutFixture("2", 100, 0, 0))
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
	held := newGitRepo(t)
	held.write("go.sum", "x\n")
	sha := held.commit("pin")
	drawn := newRealDraw(t, sha, func(c *drawnChecks) { c.Families[1].Unusable = &unusable{Check: "pin", Detail: "deleted"} })
	repo, listPath, l := drawn.repo, drawn.list, drawn.l
	req := gateRequest{Repo: repo.root, Remote: "origin", Tag: firstHeldOutTag, List: listPath, Pools: drawn.pools, Rule: drawn.rule,
		Family: "go", Checkout: held.root, Box: "fixture-box", OS: "linux"}
	rec, err := heldoutGate(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if rec.TagCommit != repo.git("rev-parse", "HEAD") || rec.SHA != sha || rec.Box != "fixture-box" || rec.Slug != drawn.d.Families[0].Slug {
		t.Fatalf("%+v", rec)
	}
	refusedWith := func(code string, edit func(*gateRequest), parts ...string) {
		t.Helper()
		r := req
		edit(&r)
		_, err := heldoutGate(ctx, r)
		wantRefusal(t, err, code, parts...)
	}
	for _, tag := range []string{"", "main", "v1.0.0-rc.3", firstCandidateTag, "v1.0.0-rc.5", "v1.0.0", "v1.0.0-rc.9"} {
		refusedWith("held-out-before-rc", func(r *gateRequest) { r.Tag = tag })
	}
	repo.git("tag", "v1.0.0-rc.7")
	refusedWith("held-out-before-rc", func(r *gateRequest) { r.Tag = "v1.0.0-rc.7" }, "not pushed")
	refusedWith("held-out-wrong-host", func(r *gateRequest) { r.OS = "windows" })
	refusedWith("held-out-wrong-host", func(r *gateRequest) { r.Box = "" })
	refusedWith("held-out-unusable", func(r *gateRequest) { r.Family = "js-ts" }, "pin")

	// A list that was edited and hashed again is still not the draw.
	for name, tc := range map[string]struct {
		edit func(*drawnList)
		code string
	}{
		"another slug":        {func(l *drawnList) { l.Families[0].Slug = "nobody/drew-this" }, "held-out-not-drawn"},
		"another pool member": {func(l *drawnList) { l.Families[0].Slug = otherMember(l.Families[0].Slug) }, "held-out-not-drawn"},
		"another seed":        {func(l *drawnList) { l.Seed = fixtureSeed }, "seed-not-first-candidate"},
		"another runner":      {func(l *drawnList) { l.Families[1].Runner = "jest" }, "checks-invalid"},
		"another status":      {func(l *drawnList) { l.Families[1].Status, l.Families[1].FailedCheck = statusUsable, "" }, "held-out-list-changed"},
		"a dropped family":    {func(l *drawnList) { l.Families = l.Families[:3] }, "checks-incomplete"},
	} {
		edited := l
		edited.Families = slices.Clone(l.Families)
		tc.edit(&edited)
		path := filepath.Join(t.TempDir(), "list.json")
		writeHashed(t, path, edited)
		t.Run(name, func(t *testing.T) { refusedWith(tc.code, func(r *gateRequest) { r.List = path }) })
	}
	for _, field := range []string{"fixture", "seed", "families.sha", "families.untouched", "families.status"} {
		path := filepath.Join(t.TempDir(), "list.json")
		writeWithout(t, path, l, field, false)
		if err := writeHashFile(path); err != nil {
			t.Fatal(err)
		}
		refusedWith("evidence-missing", func(r *gateRequest) { r.List = path }, field[strings.LastIndex(field, ".")+1:])
	}
	unhashed := filepath.Join(t.TempDir(), "rule.json")
	writeJSON(t, unhashed, testRule())
	refusedWith("rule-unhashed", func(r *gateRequest) { r.Rule = unhashed })

	for _, name := range []string{".corvint/flows.json", ".corvint/e2e-flows.json"} {
		held.write(name, "{}\n")
		refusedWith("held-out-flows-present", func(*gateRequest) {}, name)
		if err := os.RemoveAll(filepath.Join(held.root, ".corvint")); err != nil {
			t.Fatal(err)
		}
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

// otherMember returns another entry of a fixture pool.
func otherMember(slug string) string {
	if strings.HasSuffix(slug, "-a") {
		return strings.TrimSuffix(slug, "-a") + "-b"
	}
	return slug[:len(slug)-1] + "a"
}

// Absent, null and unaccounted evidence is refused, never read as zero.
func TestRunEvidenceIsStated_PRR_V1_008(t *testing.T) {
	dir := t.TempDir()
	first, second := filepath.Join(dir, "1.json"), filepath.Join(dir, "2.json")
	whole := heldoutFixture("1", 100, 0, 0)
	withE2E(&whole, 2)
	writeJSON(t, second, whole)
	for _, field := range []string{
		"profile", "fixture", "runId", "family", "slug", "runner", "sha", "tag", "tagCommit", "faultSetSha256", "suiteTests", "excludedTests",
		"cases", "cases.id", "cases.outcome", "cases.missedTests", "cases.overSelected", "e2eTests", "e2e", "e2e.test", "e2e.selected", "e2e.reason",
	} {
		for _, null := range []bool{false, true} {
			writeWithout(t, first, whole, field, null)
			for _, args := range [][]string{{"--first", first, "--second", second}, {"--first", second, "--second", first}} {
				code, out := cli(append([]string{"verdict"}, args...)...)
				if code != 1 || !strings.Contains(out, "refused: evidence-missing") || !strings.Contains(out, field[strings.LastIndex(field, ".")+1:]) {
					t.Fatalf("%s (null %v): exit %d: %s", field, null, code, out)
				}
			}
		}
	}

	for name, tc := range map[string]struct {
		edit func(*heldoutRun)
		code string
	}{
		"nil excluded list":     {func(r *heldoutRun) { r.ExcludedTests = nil }, "evidence-missing"},
		"nil missed list":       {func(r *heldoutRun) { r.Cases[0].MissedTests = nil }, "evidence-missing"},
		"nil E2E list":          {func(r *heldoutRun) { r.E2E = nil }, "evidence-missing"},
		"no E2E and no reason":  {func(r *heldoutRun) { r.NoE2EReason = "" }, "run-invalid"},
		"E2E and a reason":      {func(r *heldoutRun) { withE2E(r, 1); r.NoE2EReason = "x" }, "run-invalid"},
		"more than counted":     {func(r *heldoutRun) { withE2E(r, 2); r.E2ETests = 1 }, "run-invalid"},
		"an E2E test twice":     {func(r *heldoutRun) { withE2E(r, 2); r.E2E[1] = r.E2E[0] }, "run-invalid"},
		"a runner of no family": {func(r *heldoutRun) { r.Runner = "jest" }, "run-invalid"},
	} {
		a, b := heldoutFixture("1", 100, 0, 0), heldoutFixture("2", 100, 0, 0)
		tc.edit(&a)
		tc.edit(&b)
		_, err := buildHeldoutVerdict(a, b)
		t.Run(name, func(t *testing.T) { wantRefusal(t, err, tc.code) })
	}
}

func TestE2EInventoryIsCovered_PRR_V1_007_008(t *testing.T) {
	playwright := func(r *heldoutRun) { r.Family, r.Runner = "js-ts", "playwright" }
	v := verdictFor(t, playwright, 100, 0, 0)
	if v.Status != statusBlock || !slices.Equal(codes(v), []string{"e2e-missing"}) {
		t.Fatalf("a Playwright run with no E2E test: %+v", v)
	}
	v = verdictFor(t, func(r *heldoutRun) { playwright(r); withE2E(r, 3); r.E2E = r.E2E[:2] }, 100, 0, 0)
	if v.Status != statusBlock || !slices.Equal(codes(v), []string{"e2e-narrowed"}) {
		t.Fatalf("two of three E2E tests listed: %+v", v)
	}
	v = verdictFor(t, func(r *heldoutRun) { playwright(r); withE2E(r, 3) }, 100, 0, 0)
	if v.Status != statusPass || v.E2ETests != 3 || v.Runner != "playwright" {
		t.Fatalf("%+v", v)
	}
}

// A rehearsal says so and never exits 0, with and without --out.
func TestFixtureVerdictIsNoPass_PRR_V1_008(t *testing.T) {
	dir := t.TempDir()
	first, second, file := filepath.Join(dir, "1.json"), filepath.Join(dir, "2.json"), filepath.Join(dir, "v.json")
	for missed, status := range map[int]string{0: "FIXTURE_PASS", 4: "FIXTURE_BLOCK"} {
		writeJSON(t, first, heldoutFixture("1", 100, 0, missed))
		writeJSON(t, second, heldoutFixture("2", 100, 0, missed))
		if code, out := cli("verdict", "--first", first, "--second", second); code != 1 || !strings.Contains(out, `"status": "`+status+`"`) {
			t.Fatalf("exit %d: %s", code, out)
		}
		if code, out := cli("verdict", "--first", first, "--second", second, "--out", file); code != 1 || !strings.Contains(out, "FIXTURE verdict; not release evidence") {
			t.Fatalf("exit %d: %s", code, out)
		}
		if body, err := boundedRead(file); err != nil || !strings.Contains(string(body), `"status": "`+status+`"`) {
			t.Fatalf("%s %v", body, err)
		}
	}
}

func gateFor(r heldoutRun) gateRecord {
	return gateRecord{Profile: gateProfile, Family: r.Family, Slug: r.Slug, Runner: r.Runner, SHA: r.SHA, Tag: r.Tag, TagCommit: r.TagCommit,
		ListSHA256: strings.Repeat("a", 64), Box: "fixture-box", OS: "linux"}
}

func TestGateRecordBindsRun_PRR_V1_009(t *testing.T) {
	run := heldoutFixture("1", 100, 0, 0)
	if err := checkGateRecord(run, gateFor(run)); err != nil {
		t.Fatal(err)
	}
	for name, edit := range map[string]func(*gateRecord){
		"profile":   func(g *gateRecord) { g.Profile = "x" },
		"family":    func(g *gateRecord) { g.Family = "ruby" },
		"slug":      func(g *gateRecord) { g.Slug = "fixture/go-b" },
		"runner":    func(g *gateRecord) { g.Runner = "jest" },
		"sha":       func(g *gateRecord) { g.SHA = strings.Repeat("9", 40) },
		"tag":       func(g *gateRecord) { g.Tag = "v1.0.0-rc.7" },
		"tagCommit": func(g *gateRecord) { g.TagCommit = strings.Repeat("9", 40) },
		"box":       func(g *gateRecord) { g.Box = "" },
		"system":    func(g *gateRecord) { g.OS = "windows" },
		"digest":    func(g *gateRecord) { g.ListSHA256 = "" },
	} {
		g := gateFor(run)
		edit(&g)
		t.Run(name, func(t *testing.T) { wantRefusal(t, checkGateRecord(run, g), "gate-record-mismatch", name) })
	}
}

// A verdict that is not a rehearsal needs the gate's record of the same run.
// The values below are still invented; only the fixture mark is taken off to
// reach the check.
func TestRealVerdictNeedsGate_PRR_V1_008_009(t *testing.T) {
	dir := t.TempDir()
	first, second, gate := filepath.Join(dir, "1.json"), filepath.Join(dir, "2.json"), filepath.Join(dir, "gate.json")
	a, b := heldoutFixture("1", 100, 0, 0), heldoutFixture("2", 100, 0, 0)
	a.Fixture, b.Fixture = false, false
	writeJSON(t, first, a)
	writeJSON(t, second, b)
	verdict := func(more ...string) (int, string) {
		return cli(append([]string{"verdict", "--first", first, "--second", second}, more...)...)
	}
	if code, out := verdict(); code != 1 || !strings.Contains(out, "refused: gate-record-missing") {
		t.Fatalf("exit %d: %s", code, out)
	}
	writeJSON(t, gate, gateFor(a))
	if code, out := verdict("--gate", gate); code != 0 || !strings.Contains(out, `"status": "PASS"`) {
		t.Fatalf("exit %d: %s", code, out)
	}
	g := gateFor(a)
	g.Slug = "fixture/go-b"
	writeJSON(t, gate, g)
	if code, out := verdict("--gate", gate); code != 1 || !strings.Contains(out, "refused: gate-record-mismatch") {
		t.Fatalf("exit %d: %s", code, out)
	}
	writeWithout(t, gate, gateFor(a), "listSha256", false)
	if code, out := verdict("--gate", gate); code != 1 || !strings.Contains(out, "refused: evidence-missing") {
		t.Fatalf("exit %d: %s", code, out)
	}
}

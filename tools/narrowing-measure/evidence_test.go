// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/sessiontest"
	"github.com/Beamfall/corvint/internal/testid"
)

// TestNMSV1006UnusableEvidenceIsNotRun gives one PR of 100 one bad input at a
// time, through the store and manifest files.
func TestNMSV1006UnusableEvidenceIsNotRun(t *testing.T) {
	list := fixtureList(1)
	pull := list.PullRequests[0]
	plan := func(t *testing.T) (sessiontest.Manifest, sessiontest.Receipt) {
		return fixtureRun(t, testid.Go, pull, sessiontest.ScopeNarrowed, "", suiteUnits(testid.Go)[:3])
	}
	full := func(t *testing.T) (sessiontest.Manifest, sessiontest.Receipt) {
		return fixtureRun(t, testid.Go, pull, sessiontest.ScopeFull, "full:go", suiteUnits(testid.Go))
	}
	rebuild := func(t *testing.T, m sessiontest.Manifest, receipt sessiontest.Receipt) (sessiontest.Manifest, sessiontest.Receipt) {
		id, err := sessiontest.Digest(m)
		if err != nil {
			t.Fatal(err)
		}
		fresh := sessiontest.NewReceipt(m, id, 0, "fixture")
		fresh.Invocations = receipt.Invocations
		return m, sessiontest.Finish(fresh, m)
	}
	for name, test := range map[string]struct {
		build func(t *testing.T, d evidenceDir)
		want  string
	}{
		"complete":    {func(t *testing.T, d evidenceDir) { d.add(t, pair(plan(t))); d.add(t, pair(full(t))) }, ""},
		"no evidence": {func(*testing.T, evidenceDir) {}, reasonBaselineMissing},
		"no baseline": {func(t *testing.T, d evidenceDir) { d.add(t, pair(plan(t))) }, reasonBaselineMissing},
		"no plan run": {func(t *testing.T, d evidenceDir) { d.add(t, pair(full(t))) }, reasonPlanMissing},
		"partial plan": {func(t *testing.T, d evidenceDir) {
			d.add(t, pair(full(t)))
			m, receipt := plan(t)
			receipt.Invocations[0].Outcomes = receipt.Invocations[0].Outcomes[:2]
			d.add(t, pair(rebuild(t, m, receipt)))
		}, reasonRunPartial},
		"partial baseline claiming PASS": {func(t *testing.T, d evidenceDir) {
			d.add(t, pair(plan(t)))
			m, receipt := full(t)
			receipt.Invocations[0].Outcomes = receipt.Invocations[0].Outcomes[:9]
			d.add(t, pair(m, receipt))
		}, reasonRunPartial},
		"another build": {func(t *testing.T, d evidenceDir) {
			d.add(t, pair(full(t)))
			m, receipt := plan(t)
			m.Producer.Commit = strings.Repeat("e", 40)
			d.add(t, pair(rebuild(t, m, receipt)))
		}, reasonBuildStale},
		"a modified build": {func(t *testing.T, d evidenceDir) {
			d.add(t, pair(full(t)))
			m, receipt := plan(t)
			m.Producer.CommitState = "modified"
			d.add(t, pair(rebuild(t, m, receipt)))
		}, reasonBuildStale},
		"no build named": {func(t *testing.T, d evidenceDir) {
			d.add(t, pair(full(t)))
			m, receipt := plan(t)
			m.Producer = nil
			d.add(t, pair(rebuild(t, m, receipt)))
		}, reasonBuildStale},
		"another base": {func(t *testing.T, d evidenceDir) {
			d.add(t, pair(full(t)))
			m, receipt := plan(t)
			m.Base = strings.Repeat("e", 40)
			d.add(t, pair(rebuild(t, m, receipt)))
		}, reasonPlanStale},
		"modified sources": {func(t *testing.T, d evidenceDir) {
			d.add(t, pair(full(t)))
			m, receipt := plan(t)
			m.Source.Paths = []sessiontest.PathDigest{{}}
			var err error
			if m.SourceDigest, err = sessiontest.Digest(m.Source); err != nil {
				t.Fatal(err)
			}
			d.add(t, pair(rebuild(t, m, receipt)))
		}, reasonSourceModified},
		"a plan under the kill switch": {func(t *testing.T, d evidenceDir) {
			d.add(t, pair(full(t)))
			d.add(t, pair(fixtureRun(t, testid.Go, pull, sessiontest.ScopeNarrowed, "full:jest", suiteUnits(testid.Go)[:3])))
		}, reasonPlanMissing},
		"two plan runs": {func(t *testing.T, d evidenceDir) {
			d.add(t, pair(full(t)))
			d.add(t, pair(plan(t)))
			m, receipt := plan(t)
			m.Units = m.Units[:2]
			receipt.Invocations[0].Outcomes = receipt.Invocations[0].Outcomes[:2]
			d.add(t, pair(rebuild(t, m, receipt)))
		}, reasonPlanRepeated},
	} {
		t.Run(name, func(t *testing.T) {
			d := newEvidenceDir(t)
			test.build(t, d)
			_, _, missing := measurePull(testid.Go, pull, d.load(t))
			if got, _, _ := strings.Cut(missing, ":"); got != test.want {
				t.Fatalf("reason %q, want %q", missing, test.want)
			}
			// In a list of 100 good PRs the one bad PR keeps the runner from passing.
			hundred := fixtureList(100)
			found := inMemory(t, testid.Go, hundred, 100, 3, nil)
			found.byHead[pull.HeadSHA] = d.load(t).byHead[pull.HeadSHA]
			report := measureFixture(testid.Go, hundred, found, goodProof())
			if test.want == "" {
				wantStatus(t, report, statusPass)
				return
			}
			wantStatus(t, report, statusNotRun, reasonEvidenceAbsent)
			if len(report.NotRunPullRequests) != 1 || report.MeasuredPullRequests != 99 {
				t.Fatalf("NOT_RUN %v, measured %d", report.NotRunPullRequests, report.MeasuredPullRequests)
			}
		})
	}
}

// TestNMSV1006SelfReportedEvidenceIsNotAccepted stores another tool's report
// of the same commit: it is listed, and its PR is still missing.
func TestNMSV1006SelfReportedEvidenceIsNotAccepted(t *testing.T) {
	pull := fixtureList(1).PullRequests[0]
	d := newEvidenceDir(t)
	d.add(t, pair(fixtureRun(t, testid.Go, pull, sessiontest.ScopeNarrowed, "", suiteUnits(testid.Go)[:3])))
	digest := strings.Repeat("a", 64)
	line, err := json.Marshal(map[string]any{
		"schema": "test-run-evidence/0", "authority": "INGESTED", "run_id": "r1", "runner": map[string]any{"name": "go", "version": "1"},
		"source": map[string]any{"commit": pull.HeadSHA, "tree": pull.HeadSHA, "clean": true}, "build_artifact_digest": digest,
		"environment": map[string]any{"id": "e", "digest": digest}, "fixture": map[string]any{"id": "f", "digest": digest},
		"test_key": "go:p0::TestA", "attempts": []any{map[string]any{"ordinal": 1, "outcome": "passed", "duration_ms": 5, "assertion_anchors": []any{}, "attachments": []any{}}}, "cleanup": "not-declared", "negative_controls": []any{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.store.Append(append(line, '\n')); err != nil {
		t.Fatal(err)
	}
	found := d.load(t)
	if found.damaged || !slices.ContainsFunc(found.problems, func(p string) bool { return strings.HasPrefix(p, reasonSelfReported+":") }) {
		t.Fatalf("problems are %v", found.problems)
	}
	if _, _, missing := measurePull(testid.Go, pull, found); missing != reasonBaselineMissing {
		t.Fatalf("a self-reported run counts as the full run: %q", missing)
	}
}

// TestNMSV1006DamagedInputIsNotRun damages inputs beside complete evidence.
func TestNMSV1006DamagedInputIsNotRun(t *testing.T) {
	list := fixtureList(100)
	good := inMemory(t, testid.Go, list, 100, 3, nil)
	measure := func(problem evidence) runnerReport {
		found := good
		found.problems, found.damaged = problem.problems, problem.damaged
		return measureFixture(testid.Go, list, found, goodProof())
	}
	fresh := func(t *testing.T) evidenceDir {
		d := newEvidenceDir(t)
		d.add(t, pair(fixtureRun(t, testid.Go, list.PullRequests[0], sessiontest.ScopeFull, "full", suiteUnits(testid.Go))))
		return d
	}
	for name, test := range map[string]struct {
		damage func(t *testing.T, d evidenceDir)
		want   string
	}{
		"damaged record": {func(t *testing.T, d evidenceDir) {
			names, err := filepath.Glob(filepath.Join(d.store.Dir, "records", "*.json"))
			if err != nil || len(names) != 1 {
				t.Fatal(names, err)
			}
			writeFile(t, names[0], []byte("{"))
		}, reasonStoreDamaged},
		"damaged manifest": {func(t *testing.T, d evidenceDir) {
			writeFile(t, filepath.Join(d.manifests, "x.json"), []byte("{}"))
		}, reasonManifestDamaged},
		"no manifests": {func(t *testing.T, d evidenceDir) {
			if err := os.RemoveAll(d.manifests); err != nil {
				t.Fatal(err)
			}
		}, reasonManifestMissing},
		"no store": {func(t *testing.T, d evidenceDir) {
			if err := os.RemoveAll(d.store.Dir); err != nil {
				t.Fatal(err)
			}
		}, reasonStoreMissing},
	} {
		t.Run(name, func(t *testing.T) {
			d := fresh(t)
			if loaded := d.load(t); loaded.damaged {
				t.Fatalf("intact input is damaged: %v", loaded.problems)
			}
			test.damage(t, d)
			loaded := d.load(t)
			if !slices.ContainsFunc(loaded.problems, func(p string) bool { return strings.HasPrefix(p, test.want+":") }) {
				t.Fatalf("problems are %v, want %s", loaded.problems, test.want)
			}
			wantStatus(t, measure(loaded), statusNotRun, reasonEvidenceAbsent)
		})
	}
}

// TestNMSV1006RerunRepairsAnIncompleteRun repeats a plan whose first receipt
// is INCOMPLETE. The rerun writes the same manifest, so both receipts bind it.
func TestNMSV1006RerunRepairsAnIncompleteRun(t *testing.T) {
	pull := fixtureList(1).PullRequests[0]
	receipt := func(t *testing.T, change func(*sessiontest.Receipt)) runPair {
		m, whole := fixtureRun(t, testid.Go, pull, sessiontest.ScopeNarrowed, "", suiteUnits(testid.Go)[:3])
		id, err := sessiontest.Digest(m)
		if err != nil {
			t.Fatal(err)
		}
		fresh := sessiontest.NewReceipt(m, id, 0, "fixture")
		fresh.Invocations = whole.Invocations
		change(&fresh)
		return pair(m, sessiontest.Finish(fresh, m))
	}
	outcome := func(at int, value string) func(*sessiontest.Receipt) {
		return func(r *sessiontest.Receipt) { r.Invocations[0].Outcomes[at].Outcome = value }
	}
	both := func(changes ...func(*sessiontest.Receipt)) func(*sessiontest.Receipt) {
		return func(r *sessiontest.Receipt) {
			for _, change := range changes {
				change(r)
			}
		}
	}
	// The two complete receipts differ in one time, as two runs do.
	complete, slower := func(*sessiontest.Receipt) {}, func(r *sessiontest.Receipt) { r.Invocations[0].Outcomes[0].DurationMs = ms(101) }
	stopped := outcome(2, sessiontest.OutcomeNotRun)
	failedThenStopped := both(outcome(0, sessiontest.OutcomeFail), stopped)
	for name, test := range map[string]struct {
		receipts []func(*sessiontest.Receipt)
		want     string
		stated   bool
	}{
		"rerun passes":                 {[]func(*sessiontest.Receipt){stopped, complete}, "", true},
		"in the other order":           {[]func(*sessiontest.Receipt){complete, stopped}, "", true},
		"rerun is INCOMPLETE too":      {[]func(*sessiontest.Receipt){stopped, both(stopped, slower)}, reasonRunPartial, false},
		"the third one passes":         {[]func(*sessiontest.Receipt){stopped, both(stopped, slower), complete}, "", true},
		"two complete runs":            {[]func(*sessiontest.Receipt){complete, slower}, reasonRunPartial, false},
		"the failure is gone":          {[]func(*sessiontest.Receipt){failedThenStopped, complete}, reasonRunPartial, false},
		"the timeout is gone":          {[]func(*sessiontest.Receipt){both(outcome(0, sessiontest.OutcomeTimedOut), stopped), complete}, reasonRunPartial, false},
		"the failure is there as well": {[]func(*sessiontest.Receipt){failedThenStopped, outcome(0, sessiontest.OutcomeFail)}, "", true},
	} {
		t.Run(name, func(t *testing.T) {
			d := newEvidenceDir(t)
			d.add(t, pair(fixtureRun(t, testid.Go, pull, sessiontest.ScopeFull, "full", suiteUnits(testid.Go))))
			for _, change := range test.receipts {
				d.add(t, receipt(t, change))
			}
			found := d.load(t)
			_, _, missing := measurePull(testid.Go, pull, found)
			if got, _, _ := strings.Cut(missing, ":"); got != test.want {
				t.Fatalf("reason %q, want %q", missing, test.want)
			}
			stated := slices.ContainsFunc(found.problems, func(p string) bool { return strings.HasPrefix(p, "run-evidence-superseded:") })
			if stated != test.stated || found.damaged {
				t.Fatalf("superseded stated: %t, want %t; damaged: %t; %v", stated, test.stated, found.damaged, found.problems)
			}
		})
	}
}

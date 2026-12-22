// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/testid"
)

// proofFixture writes the six inputs and the verdict the stub harness gives.
func proofFixture(t *testing.T, status string, record map[string]any, change func(map[string]any)) (proofFiles, barRunner) {
	t.Helper()
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	prereg := []byte(`{"repository":{"sha":"` + pinnedCommit + `"}}`)
	files := proofFiles{Binary: binary, Preregistration: writeFile(t, filepath.Join(dir, "prereg.json"), prereg), Record: writeJSON(t, filepath.Join(dir, "record.json"), record)}
	for at, name := range []*string{&files.Hash, &files.Set, &files.Seal, &files.Results} {
		*name = writeFile(t, filepath.Join(dir, "input"+string(rune('0'+at))), []byte("x"))
	}
	section := map[string]any{"misses": []any{}}
	verdict := map[string]any{
		"profile": "fault-harness-verdict/1", "runner": testid.Go, "status": status, "reasons": []string{}, "preregistrationSha256": digest(prereg),
		"code": section, "nonCode": section, "granularity": "package",
		"baselines": []any{
			map[string]any{"suite": 100, "quarantined": []string{"a"}, "unrunnable": []string{}},
			map[string]any{"suite": 50, "quarantined": []string{"a"}, "unrunnable": []string{"b"}},
		},
	}
	if change != nil {
		change(verdict)
	}
	t.Setenv(stubEnv, writeJSON(t, filepath.Join(dir, "stub.json"), verdict))
	return files, barRunner{Runner: testid.Go, Repository: "example/repo", PinSHA: pinnedCommit}
}

func TestNMSV1004ProofIsRecomputedAndBound(t *testing.T) {
	bound := map[string]any{"corvintCommit": measuredCommit}
	for name, test := range map[string]struct {
		status string
		record map[string]any
		change func(map[string]any)
		want   string
	}{
		"zero-miss":        {proofZeroMiss, bound, nil, ""},
		"no build named":   {proofZeroMiss, map[string]any{}, nil, reasonProofUnbound},
		"another build":    {proofZeroMiss, map[string]any{"corvintCommit": pinnedCommit}, nil, reasonProofStale},
		"a miss":           {proofMiss, bound, nil, reasonMiss},
		"invalid":          {"INVALID", bound, nil, reasonProofNotZeroMiss},
		"disqualified":     {"DISQUALIFIED", bound, nil, reasonProofNotZeroMiss},
		"another runner":   {proofZeroMiss, bound, func(v map[string]any) { v["runner"] = testid.Jest }, reasonProofOther},
		"an older profile": {proofZeroMiss, bound, func(v map[string]any) { v["profile"] = "fault-harness-verdict/0" }, reasonProofRefused},
		"a listed miss": {proofZeroMiss, bound, func(v map[string]any) {
			v["nonCode"] = map[string]any{"misses": []any{map[string]string{"case": "c1", "fault": "f1", "test": "t1"}}}
		}, reasonMiss},
	} {
		t.Run(name, func(t *testing.T) {
			files, entry := proofFixture(t, test.status, test.record, test.change)
			proof := recomputeProof(context.Background(), files, entry, measuredCommit)
			if proof.Reason != test.want {
				t.Fatalf("reason %q (%s), want %q", proof.Reason, proof.Detail, test.want)
			}
			if test.want == "" && (proof.ExcludedTests != 2 || proof.SuiteTests != 50) {
				t.Fatalf("the largest excluded share is %d of %d, want 2 of 50", proof.ExcludedTests, proof.SuiteTests)
			}
			if name == "a listed miss" && strings.Join(proof.Misses, ",") != "c1 f1 t1" {
				t.Fatalf("misses are %v", proof.Misses)
			}
		})
	}
}

func TestNMSV1004ProofThatCannotBeRecomputedIsRefused(t *testing.T) {
	files, entry := proofFixture(t, proofZeroMiss, map[string]any{}, nil)
	entry.PinSHA = measuredCommit
	if proof := recomputeProof(context.Background(), files, entry, measuredCommit); proof.Reason != reasonProofOther {
		t.Fatalf("another repository: %q", proof.Reason)
	}
	t.Setenv(stubEnv, filepath.Join(t.TempDir(), "absent"))
	if proof := recomputeProof(context.Background(), files, entry, measuredCommit); proof.Reason != reasonProofRefused || !strings.Contains(proof.Detail, "results-digest-mismatch") {
		t.Fatalf("a refused verdict: %+v", proof)
	}
	files.Binary = filepath.Join(t.TempDir(), "absent")
	if proof := recomputeProof(context.Background(), files, entry, measuredCommit); proof.Reason != reasonProofRefused {
		t.Fatalf("no harness: %+v", proof)
	}
	files.Seal = ""
	if proof := recomputeProof(context.Background(), files, entry, measuredCommit); proof.Reason != reasonProofMissing {
		t.Fatalf("no seal: %+v", proof)
	}
}

// TestNMSV1002MeasureEndToEnd measures 100 stored PRs through the command.
func TestNMSV1002MeasureEndToEnd(t *testing.T) {
	list := fixtureList(100)
	b := writeBar(t, newRepository(t), frozenBar(), list)
	commitAll(t, b.root, "freeze", fixtureDate)
	d := newEvidenceDir(t)
	for at, pull := range list.PullRequests {
		units, scope := suiteUnits(testid.Go), "FULL"
		if at < 70 {
			units, scope = units[:2], "NARROWED"
		}
		d.add(t, pair(fixtureRun(t, testid.Go, pull, "FULL", "full", suiteUnits(testid.Go))))
		d.add(t, pair(fixtureRun(t, testid.Go, pull, scope, "", units)))
	}
	measure := func(files proofFiles) (int, runnerReport, string) {
		out := filepath.Join(t.TempDir(), "report.json")
		code, stdout, stderr := tool("measure", "--bar", b.bar, "--hash", b.hash, "--runner", testid.Go, "--commit", measuredCommit, "--evidence", d.store.Dir,
			"--manifests", d.manifests, "--fault-harness", files.Binary, "--preregistration", files.Preregistration, "--preregistration-hash", files.Hash,
			"--set", files.Set, "--seal", files.Seal, "--results", files.Results, "--record", files.Record, "--out", out)
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatalf("exit %d: %s%s", code, stdout, stderr)
		}
		var report runnerReport
		if err := json.Unmarshal(data, &report); err != nil {
			t.Fatal(err)
		}
		return code, report, stderr
	}
	files, _ := proofFixture(t, proofZeroMiss, map[string]any{"corvintCommit": measuredCommit}, func(v map[string]any) {
		v["baselines"] = []any{map[string]any{"suite": 100, "quarantined": []string{}, "unrunnable": []string{}}}
	})
	code, report, stderr := measure(files)
	wantStatus(t, report, statusPass)
	if code != 0 || *report.NarrowingRate != 0.7 || !strings.Contains(stderr, "go ran in full on 30 PRs: fixture-full") {
		t.Fatalf("exit %d, rate %v: %s", code, *report.NarrowingRate, stderr)
	}
	// Today's harness names no Corvint build in its run record.
	writeFile(t, files.Record, []byte(`{"profile":"fault-harness-run/1"}`))
	code, report, _ = measure(files)
	wantStatus(t, report, statusNotRun, reasonProofUnbound)
	if code != 1 {
		t.Fatalf("NOT_RUN exits %d, want 1", code)
	}
}

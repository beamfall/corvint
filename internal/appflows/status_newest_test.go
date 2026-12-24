// SPDX-License-Identifier: Apache-2.0

package appflows

import (
	"testing"

	"github.com/Beamfall/corvint/internal/runevidence"
)

// lastResult is lastResultFor a target known only by its key.
func lastResult(evidence []TestRunEvidence, key, project string, at head) StatusTest {
	return lastResultFor(evidence, testTarget{key: key}, project, false, at)
}

// RVD-V1-007, AFU-V1-161: a clean PASS at HEAD stored first and a failing run of the same test
// against the dirty worktree stored after it give the newer FAIL, marked stale with its commit and
// tree, never the older PASS. Stored the other way round, the newer clean PASS wins and is fresh.
// An older run on another commit followed by none at HEAD stays the newest and stale.
func TestRVDV1007NewestStoredResultWins(t *testing.T) {
	at := head{commit: "c1", tree: "t1"}
	stored := func(id, outcome string, clean bool) []TestRunEvidence {
		t.Helper()
		records, err := storedRecords(runevidence.Record{
			Entry: runevidence.Entry{ID: id, Profile: runevidence.ProfileReceipt},
			Rows:  []runevidence.Row{{TestID: "go:a", Outcome: outcome, Commit: "c1", Tree: "t1", Clean: clean}},
		})
		if err != nil || len(records) != 1 {
			t.Fatalf("stored records %+v %v", records, err)
		}
		return records
	}
	cleanPass, dirtyFail := stored("clean-pass", "passed", true), stored("dirty-fail", "failed", false)

	got := lastResult(append(append([]TestRunEvidence{}, cleanPass...), dirtyFail...), "go:a", "", at)
	if got.Result != "failed" || !got.Stale || got.RunID != "dirty-fail" || got.SourceCommit != "c1" || got.SourceTree != "t1" {
		t.Fatalf("clean PASS then dirty FAIL: %+v", got)
	}
	got = lastResult(append(append([]TestRunEvidence{}, dirtyFail...), cleanPass...), "go:a", "", at)
	if got.Result != "passed" || got.Stale || got.RunID != "clean-pass" {
		t.Fatalf("dirty FAIL then clean PASS: %+v", got)
	}
	other := cleanPass[0]
	other.Source, other.RunID = RunSource{Commit: "c0", Tree: "t0", Clean: true}, "older-commit"
	got = lastResult([]TestRunEvidence{other}, "go:a", "", at)
	if got.Result != "passed" || !got.Stale || got.SourceCommit != "c0" {
		t.Fatalf("another commit only: %+v", got)
	}
}

// AFU-V1-014, AFL-V1-002: a STATIC record never gives a status result, even when it is the newest
// record naming the test; the older ingested run does, and with only the STATIC record the result
// is NOT_OBSERVED.
func TestAFUV1014StatusSkipsStaticRecord(t *testing.T) {
	at := head{commit: "c1", tree: "t1"}
	ingested := TestRunEvidence{Schema: RunEvidenceSchema, Authority: AuthorityIngested, RunID: "run-1", TestKey: "k",
		Source: RunSource{Commit: "c1", Tree: "t1", Clean: true}, Attempts: []RunAttempt{{Ordinal: 1, Outcome: "passed"}}}
	static := TestRunEvidence{Schema: RunEvidenceSchema, Authority: AuthorityStatic, RunID: "static", TestKey: "k", Attempts: []RunAttempt{}}
	if got := lastResult([]TestRunEvidence{ingested, static}, "k", "", at); got.Result != "passed" || got.RunID != "run-1" {
		t.Fatalf("a newer STATIC record counted: %+v", got)
	}
	if got := lastResult([]TestRunEvidence{static}, "k", "", at); got.Result != ResultNotObserved || got.RunID != "" {
		t.Fatalf("a STATIC record alone gave %+v", got)
	}
}

// RVD-V1-007: one record may hold several rows for a test, one per runner instance or slice of a
// receipt and one per project of an ingested run. A failing row is that record's result wherever it
// stands; a newer record still replaces it, even one that carries the same run_id.
func TestRVDV1007FailingRowOfOneRecordWins(t *testing.T) {
	at := head{commit: "c1", tree: "t1"}
	receipt := func(id string, outcomes ...string) []TestRunEvidence {
		t.Helper()
		record := runevidence.Record{Entry: runevidence.Entry{ID: id, Profile: runevidence.ProfileReceipt}}
		for _, outcome := range outcomes {
			record.Rows = append(record.Rows, runevidence.Row{TestID: "go:a", Outcome: outcome, Commit: "c1", Tree: "t1", Clean: true})
		}
		records, err := storedRecords(record)
		if err != nil {
			t.Fatal(err)
		}
		return records
	}
	for _, tc := range []struct {
		name     string
		evidence []TestRunEvidence
		want     string
	}{
		{"fail then pass", receipt("one", "failed", "passed"), "failed"},
		{"pass then fail", receipt("one", "passed", "failed"), "failed"},
		{"timed out, pass, not run", receipt("one", "timedOut", "passed", "not-run"), "timedOut"},
		{"newer passing record", append(receipt("one", "failed", "passed"), receipt("two", "passed")...), "passed"},
	} {
		if got := lastResult(tc.evidence, "go:a", "", at); got.Result != tc.want {
			t.Errorf("%s: %+v, want %s", tc.name, got, tc.want)
		}
	}

	ingested := func(record, project, outcome string) TestRunEvidence {
		return TestRunEvidence{Schema: RunEvidenceSchema, Authority: AuthorityIngested, RunID: "run-1", TestKey: "k", Project: project, record: record,
			Source: RunSource{Commit: "c1", Tree: "t1", Clean: true}, Attempts: []RunAttempt{{Ordinal: 1, Outcome: outcome}}}
	}
	projects := []TestRunEvidence{ingested("one", "chromium", "failed"), ingested("one", "webkit", "passed")}
	if got := lastResult(projects, "k", "", at); got.Result != "failed" {
		t.Errorf("failing project of one run: %+v", got)
	}
	if got := lastResult(projects, "k", "webkit", at); got.Result != "passed" {
		t.Errorf("webkit alone: %+v", got)
	}
	if got := lastResult(append(projects, ingested("two", "webkit", "passed")), "k", "", at); got.Result != "passed" {
		t.Errorf("a newer record with the same run_id: %+v", got)
	}
}

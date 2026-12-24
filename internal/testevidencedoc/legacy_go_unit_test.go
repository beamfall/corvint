// SPDX-License-Identifier: Apache-2.0

//go:build darwin || linux

package testevidencedoc

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/appflows"
	"github.com/Beamfall/corvint/internal/runevidence"
)

const legacyUnit = "go:example.test/m/internal/x"

// goRun is one stored package outcome; id is its testId, "" for a receipt written before
// CTI-V1-009, and dirtyModule marks a run whose worktree changed go.mod.
type goRun struct {
	unit, id, outcome string
	dirtyModule       bool
	named             string // outcome of a second row, with testId go:internal/x
	namedFirst        bool   // that row stands before the other
}

func appendGoRun(t *testing.T, root, commit string, run goRun) string {
	t.Helper()
	receipt := strings.Replace(string(rvdReceipt(commit, run.outcome)), `"unit":"go:m/a"`, `"unit":"`+run.unit+`"`, 1)
	if run.id != "" {
		receipt = strings.Replace(receipt, `"unit":`, `"testId":"`+run.id+`","unit":`, 1)
	}
	if run.named != "" && run.namedFirst {
		receipt = strings.Replace(receipt, `"outcomes":[`, `"outcomes":[{"testId":"go:internal/x","outcome":"`+run.named+`","unit":"`+run.unit+`"},`, 1)
	} else if run.named != "" {
		receipt = strings.Replace(receipt, `"outcomes":[`, `"outcomes":[{"outcome":"`+run.outcome+`","unit":"`+run.unit+`"},`, 1)
		receipt = strings.Replace(receipt, `"outcome":"`+run.outcome+`","slice":"whole",`, `"outcome":"`+run.named+`","slice":"whole","testId":"go:internal/x",`, 1)
	}
	if run.dirtyModule {
		receipt = strings.Replace(receipt, `"paths":[]`, `"paths":[{"digest":"d","path":"go.mod"}]`, 1)
	}
	record, err := runevidence.Store{Dir: runevidence.Locate(filepath.Join(root, ".git"))}.Append([]byte(receipt))
	if err != nil {
		t.Fatal(err)
	}
	return record
}

func legacyFiles(extra map[string]string) map[string]string {
	files := map[string]string{"go.mod": "module example.test/m\n", "internal/x/x.go": "package x\n", "x/x.go": "package x\n"}
	for name, content := range extra {
		files[name] = content
	}
	return files
}

// CTI-V1-012, RVD-V1-007: `corvint test-evidence` joins a stored Go unit to the queried package as
// the flows reports do, so a newer failure recorded under the import path is never hidden behind an
// older pass, and a run of another package or module is never joined.
func TestCTIV1012TestEvidenceJoinsLegacyGoUnits(t *testing.T) {
	pass := goRun{unit: legacyUnit, id: "go:internal/x", outcome: "PASS"}
	nested := map[string]string{"internal/x/go.mod": "module example.test/m/internal/x\n"}
	for _, tc := range []struct {
		name    string
		files   map[string]string
		queries []string
		runs    []goRun
		want    string // "" when no result is claimed
		reason  string
	}{
		{"newer legacy failure", nil, []string{"go:internal/x", legacyUnit}, []goRun{pass, {unit: legacyUnit, outcome: "FAIL"}}, "failed", ""},
		{"newer current failure", nil, []string{"go:internal/x", legacyUnit}, []goRun{{unit: legacyUnit, outcome: "PASS"}, {unit: legacyUnit, id: "go:internal/x", outcome: "FAIL"}}, "failed", ""},
		{"newer failure of an unestablished module", nil, []string{"go:internal/x", legacyUnit}, []goRun{pass, {unit: legacyUnit, outcome: "FAIL", dirtyModule: true}}, "", appflows.ReasonTestUnitUnresolved},
		{"resolved run after an unestablished one", nil, []string{"go:internal/x", legacyUnit}, []goRun{{unit: legacyUnit, outcome: "FAIL", dirtyModule: true}, {unit: legacyUnit, outcome: "PASS"}}, "passed", ""},
		{"newer failure of a nested module", nested, []string{"go:internal/x"}, []goRun{pass, {unit: legacyUnit, outcome: "FAIL"}}, "", appflows.ReasonTestUnitUnresolved},
		{"newer failure of another package", nil, []string{"go:internal/x", legacyUnit}, []goRun{pass, {unit: "go:example.test/m/x", outcome: "FAIL"}}, "passed", ""},
		{"newer failure of another module", nil, []string{"go:internal/x", legacyUnit}, []goRun{pass, {unit: "go:other.test/o/internal/x", outcome: "FAIL"}}, "passed", ""},
		{"failure before an unresolved pass", nil, []string{"go:internal/x", legacyUnit}, []goRun{{unit: legacyUnit, id: "go:internal/x", outcome: "FAIL"}, {unit: "go:example.test/m/sub/internal/x", outcome: "PASS"}}, "failed", ""},
		{"root failure before an unresolved pass", map[string]string{"m.go": "package m\n"}, []string{"go:.", "go:example.test/m"},
			[]goRun{{unit: "go:example.test/m", id: "go:.", outcome: "FAIL"}, {unit: "go:example.test/m/gone", outcome: "PASS"}}, "failed", ""},
		{"pass beside an unresolved row of its run", nil, []string{"go:internal/x", legacyUnit}, []goRun{pass, {unit: legacyUnit, outcome: "FAIL", dirtyModule: true, named: "PASS"}}, "", appflows.ReasonTestUnitUnresolved},
		{"failure beside an unresolved row of its run", nil, []string{"go:internal/x", legacyUnit}, []goRun{pass, {unit: legacyUnit, outcome: "PASS", dirtyModule: true, named: "FAIL"}}, "failed", ""},
		{"older failure, unresolved row before a pass of its run", nil, []string{"go:internal/x", legacyUnit}, []goRun{{unit: legacyUnit, id: "go:internal/x", outcome: "FAIL"}, {unit: legacyUnit, outcome: "PASS", dirtyModule: true, named: "PASS"}}, "failed", ""},
		{"older failure, unresolved row after a pass of its run", nil, []string{"go:internal/x", legacyUnit}, []goRun{{unit: legacyUnit, id: "go:internal/x", outcome: "FAIL"}, {unit: legacyUnit, outcome: "PASS", dirtyModule: true, named: "PASS", namedFirst: true}}, "failed", ""},
		{"older pass, unresolved row after a pass of its run", nil, []string{"go:internal/x", legacyUnit}, []goRun{pass, {unit: legacyUnit, outcome: "FAIL", dirtyModule: true, named: "PASS", namedFirst: true}}, "", appflows.ReasonTestUnitUnresolved},
		{"newer failure of a test file", nil, []string{"vitest:a.test.ts", "typescript:vitest:a.test.ts"},
			[]goRun{{unit: "typescript:vitest:a.test.ts", id: "vitest:a.test.ts", outcome: "PASS"}, {unit: "typescript:vitest:a.test.ts", outcome: "FAIL"}}, "failed", ""},
		{"unit that spells another directory", map[string]string{"go.mod": "module x\n", "m.go": "package m\n"}, []string{"go:x"},
			[]goRun{{unit: "go:x/x", id: "go:x", outcome: "PASS"}, {unit: "go:x", outcome: "FAIL"}}, "passed", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, commit := goRepository(t, legacyFiles(tc.files))
			for _, run := range tc.runs {
				appendGoRun(t, root, commit, run)
			}
			for _, name := range tc.queries {
				for _, query := range []Query{{Test: name, Revision: "HEAD"}, {Explain: name, Base: "HEAD", Revision: "HEAD"}} {
					d := Read(context.Background(), root, query)
					if d.Runs == nil {
						t.Fatalf("%+v: no runs", query)
					}
					got := ""
					if len(d.Runs.Results) == 1 && d.Runs.Results[0].Test == name {
						got = d.Runs.Results[0].Outcome
					}
					if got != tc.want || strings.Join(d.Runs.Reasons, ",") != tc.reason || (tc.want == "") != (len(d.Runs.Results) == 0) {
						t.Errorf("%+v: runs %+v, want %q %q", query, d.Runs, tc.want, tc.reason)
					}
				}
			}
		})
	}
}

// RVD-V1-010: a skipped record is named for the package it held, whichever form its log line and
// the query use, and not for another package.
func TestRVDV1010TestEvidenceNamesCorruptLegacyRecord(t *testing.T) {
	root, commit := goRepository(t, legacyFiles(nil))
	for _, id := range []string{"go:internal/x", "go:x"} {
		appendGoRun(t, root, commit, goRun{unit: "go:unused", id: id, outcome: "PASS"})
	}
	held := appendGoRun(t, root, commit, goRun{unit: legacyUnit, outcome: "FAIL"})
	if err := os.WriteFile(filepath.Join(runevidence.Locate(filepath.Join(root, ".git")), "records", held+".json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{"go:internal/x": true, legacyUnit: true, "go:x": false} {
		d := Read(context.Background(), root, Query{Test: name, Revision: "HEAD"})
		if d.Runs == nil || len(d.Runs.Results) != 1 {
			t.Fatalf("%s: runs %+v", name, d.Runs)
		}
		if named := slices.Contains(d.Runs.CorruptRecords, held) && slices.Contains(d.Runs.Reasons, runevidence.ReasonCorrupt); named != want {
			t.Errorf("%s: runs %+v, corrupt named %v, want %v", name, d.Runs, named, want)
		}
	}
}

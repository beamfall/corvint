// SPDX-License-Identifier: Apache-2.0

package appflows

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Beamfall/corvint/internal/execfile"
	"github.com/Beamfall/corvint/internal/runevidence"
)

const (
	legacyModule = "module example.test/m\n\ngo 1.22\n"
	legacyKey    = "go:example.test/m/internal/x"
)

// legacyGoFiles is a repository whose root module holds internal/x and x.
func legacyGoFiles(extra map[string]string) map[string]string {
	files := map[string]string{
		"go.mod":          legacyModule,
		"internal/x/x.go": "package x\n",
		"x/x.go":          "package x\n",
		"a_test.go":       "package m\n",
	}
	for name, content := range extra {
		if files[name] = content; content == "" {
			delete(files, name)
		}
	}
	return files
}

// legacyGoRepo commits files and one flow whose only variation has one reviewed test link per key.
func legacyGoRepo(t *testing.T, files map[string]string, keys ...string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		writeRaw(t, root, name, []byte(content))
	}
	intent := func(anchor string) FlowIntent {
		f := FlowIntent{Schema: FlowIntentSchema, FlowID: "compute", Revision: 1, Kind: "ui", Actor: "developer",
			Preconditions: []string{}, Steps: []FlowStep{{StepID: "run", Action: "run"}}, Outcomes: []FlowOutcome{},
			Variations: []FlowVariation{{VariationID: "compute.basic", Preconditions: []string{}, Steps: []string{"run"}, ObservableFacts: []string{}, Outcomes: []string{}, Projects: []string{}}}}
		for _, key := range keys {
			f.Links = append(f.Links, FlowLink{From: "compute.basic", Basis: "declared", Target: LinkTarget{Type: "test", Path: "a_test.go", TestKey: key}, ReviewedAt: anchor})
		}
		return f
	}
	writeIntent(t, root, "flows/compute.json", intent(""))
	gitTest(t, root, "init", "-q")
	anchor := commitAll(t, root, "flow")
	writeIntent(t, root, "flows/compute.json", intent(anchor))
	commitAll(t, root, "review")
	return root
}

// appendGoReceipt stores one package outcome recorded at HEAD, with a testId when id is given and
// with the given dirty paths, and returns its record ID.
func appendGoReceipt(t *testing.T, root, unit, id, outcome string, dirty ...string) string {
	t.Helper()
	if id != "" {
		id = fmt.Sprintf(`"testId":%q,`, id)
	}
	paths := []string{}
	for _, path := range dirty {
		paths = append(paths, fmt.Sprintf(`{"digest":"d","path":%q}`, path))
	}
	data := fmt.Sprintf(`{"profile":"corvint-test-run/0","source":{"head":%q,"paths":[%s],"tree":%q},"invocations":[{"adapter":"go","version":"go1.27.3","outcomes":[{%s"outcome":%q,"slice":"whole","unit":%q}]}],"stamp":%d}`+"\n",
		gitOut(t, root, "rev-parse", "HEAD"), strings.Join(paths, ","), gitOut(t, root, "rev-parse", "HEAD^{tree}"), id, outcome, unit, time.Now().UnixNano())
	record, err := goKeyStore(t, root).Append([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	return record
}

func goKeyStore(t *testing.T, root string) runevidence.Store {
	t.Helper()
	store, err := RunEvidenceStore(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func goKeyIntents(t *testing.T, root string) IntentSet {
	t.Helper()
	set, err := LoadIntentsAt(context.Background(), root, "flows", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func goKeyStatus(t *testing.T, root string) (StatusReport, string) {
	t.Helper()
	results, err := ReadResults(context.Background(), root, ResultInputs{})
	if err != nil {
		t.Fatal(err)
	}
	data, err := FlowStatus(context.Background(), root, goKeyIntents(t, root), StatusOptions{Results: results})
	if err != nil {
		t.Fatal(err)
	}
	var report StatusReport
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatal(err)
	}
	return report, string(data)
}

func onlyGoResult(t *testing.T, report StatusReport) StatusTest {
	t.Helper()
	if len(report.Flows) != 1 || len(report.Flows[0].Variations) != 1 || len(report.Flows[0].Variations[0].Tests) != 1 {
		t.Fatalf("report %+v", report)
	}
	return report.Flows[0].Variations[0].Tests[0]
}

// CTI-V1-012, AFL-V1-002: a legacy go:<import path> link, and a legacy receipt without testId, join
// through the canonical package ID, and only when the commit establishes that the root module holds
// the package.
func TestCTIV1012LegacyGoLinkJoinsOnlyItsPackage(t *testing.T) {
	const unit = "go:example.test/m/internal/x"
	for _, tc := range []struct {
		name          string
		files         map[string]string
		key, unit, id string
		want          string
	}{
		{"legacy link, current receipt", nil, legacyKey, unit, "go:internal/x", "passed"},
		{"legacy link, legacy receipt", nil, legacyKey, unit, "", "passed"},
		{"canonical link, legacy receipt", nil, "go:internal/x", unit, "", "passed"},
		{"canonical link, current receipt", nil, "go:internal/x", unit, "go:internal/x", "passed"},
		{"root package", nil, "go:example.test/m", "go:example.test/m", "go:.", "passed"},
		{"module in a block", map[string]string{"go.mod": "module ( // x\n\n\t\"example.test/m\" // y\n)\n\ngo 1.22\n"}, legacyKey, unit, "", "passed"},
		{"quoted module with comment", map[string]string{"go.mod": "// x\nmodule \"example.test/m\" // y\n"}, legacyKey, unit, "go:internal/x", "passed"},

		{"another package", nil, "go:example.test/m/x", unit, "go:internal/x", ResultNotObserved},
		{"another module", nil, "go:example.test/other/internal/x", unit, "go:internal/x", ResultNotObserved},
		{"module path is a prefix of the link's", nil, "go:example.test/m2/internal/x", unit, "go:internal/x", ResultNotObserved},
		{"link's module is a prefix of the root's", map[string]string{"go.mod": "module example.test/m/v2\n"}, legacyKey, "go:example.test/m/v2/internal/x", "go:internal/x", ResultNotObserved},
		{"extended module path without the directory", nil, "go:example.test/m/tools/x", unit, "go:tools/x", ResultNotObserved},
		{"nested module", map[string]string{"internal/x/go.mod": "module example.test/m/internal/x\n"}, legacyKey, unit, "go:internal/x", ResultNotObserved},
		{"nested module above the package", map[string]string{"internal/go.mod": "module example.test/m/internal\n"}, legacyKey, unit, "go:internal/x", ResultNotObserved},
		{"nested module, canonical link, legacy receipt", map[string]string{"internal/x/go.mod": "module example.test/m/internal/x\n"}, "go:internal/x", unit, "", ResultNotObserved},
		{"nested module, same legacy key without testId", map[string]string{"internal/x/go.mod": "module example.test/m/internal/x\n"}, legacyKey, unit, "", ResultNotObserved},
		{"another module, same legacy key without testId", nil, "go:other.test/o/x", "go:other.test/o/x", "", ResultNotObserved},
		{"missing go.mod", map[string]string{"go.mod": ""}, legacyKey, unit, "go:internal/x", ResultNotObserved},
		{"missing go.mod, legacy receipt", map[string]string{"go.mod": ""}, legacyKey, unit, "", ResultNotObserved},
		{"go.mod without a module", map[string]string{"go.mod": "go 1.22\n"}, legacyKey, unit, "go:internal/x", ResultNotObserved},
		{"go.mod with two modules", map[string]string{"go.mod": legacyModule + "module example.test/n\n"}, legacyKey, unit, "go:internal/x", ResultNotObserved},
		{"module named inside a block", map[string]string{"go.mod": "require (\n\tmodule example.test/m\n)\n"}, legacyKey, unit, "go:internal/x", ResultNotObserved},
		{"empty module block", map[string]string{"go.mod": "module (\n)\n"}, legacyKey, unit, "go:internal/x", ResultNotObserved},
		{"two modules in a block", map[string]string{"go.mod": "module (\n\texample.test/m\n\texample.test/n\n)\n"}, legacyKey, unit, "go:internal/x", ResultNotObserved},
		{"module block after a module", map[string]string{"go.mod": legacyModule + "module (\n\texample.test/n\n)\n"}, legacyKey, unit, "go:internal/x", ResultNotObserved},
		{"unclosed module block", map[string]string{"go.mod": "module (\n\texample.test/m\n"}, legacyKey, unit, "go:internal/x", ResultNotObserved},
		{"raw-string module", map[string]string{"go.mod": "module `example.test/m`\n"}, legacyKey, unit, "go:internal/x", ResultNotObserved},
		{"vendored package", map[string]string{"vendor/dep.test/d/d.go": "package d\n"}, "go:example.test/m/vendor/dep.test/d", unit, "go:vendor/dep.test/d", ResultNotObserved},
		{"vendored copy of the import path", map[string]string{"vendor/example.test/m/internal/x/x.go": "package x\n"}, legacyKey, unit, "go:internal/x", ResultNotObserved},
		{"import path that reads as another directory", map[string]string{"go.mod": "module x\n", "x/x.go": "package x\n", "m.go": "package m\n"}, "go:x", "go:x", "", ResultNotObserved},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := legacyGoRepo(t, legacyGoFiles(tc.files), tc.key)
			appendGoReceipt(t, root, tc.unit, tc.id, "PASS")
			report, raw := goKeyStatus(t, root)
			got := onlyGoResult(t, report)
			if got.TestKey != tc.key || got.Result != tc.want {
				t.Fatalf("%q reads %q, want %q\n%s", got.TestKey, got.Result, tc.want, raw)
			}
			if tc.want == "passed" && (got.Stale || got.Granularity != runevidence.GranularityFile) {
				t.Fatalf("joined result %+v", got)
			}
		})
	}
}

// A symbolic link named go.mod starts a nested module for the go command too.
func TestCTIV1012SymlinkedNestedModuleIsNotJoined(t *testing.T) {
	root := legacyGoRepo(t, legacyGoFiles(nil), legacyKey)
	if err := os.Symlink("../../go.mod", filepath.Join(root, "internal", "x", "go.mod")); err != nil {
		t.Skip(err)
	}
	commitAll(t, root, "nested")
	appendGoReceipt(t, root, legacyKey, "go:internal/x", "PASS")
	report, raw := goKeyStatus(t, root)
	if got := onlyGoResult(t, report); got.Result != ResultNotObserved {
		t.Fatal(raw)
	}
}

// AFL-V1-002, invariant 2: a newer legacy run whose module cannot be established is not joined, and
// an older pass never stands in for it.
func TestAFLV1002UnresolvedNewerRunIsNotHidden(t *testing.T) {
	for _, key := range []string{legacyKey, "go:internal/x"} {
		root := legacyGoRepo(t, legacyGoFiles(nil), key)
		appendGoReceipt(t, root, legacyKey, "go:internal/x", "PASS")
		appendGoReceipt(t, root, legacyKey, "", "FAIL", "go.mod")
		report, raw := goKeyStatus(t, root)
		if got := onlyGoResult(t, report); got.Result != ResultNotObserved || got.Reason != ReasonTestUnitUnresolved {
			t.Fatalf("%s: %s", key, raw)
		}
		appendGoReceipt(t, root, "go:example.test/m/x", "", "FAIL", "go.sum")
		appendGoReceipt(t, root, legacyKey, "", "PASS")
		report, raw = goKeyStatus(t, root)
		if got := onlyGoResult(t, report); got.Result != "passed" || got.Reason != "" {
			t.Fatalf("%s: a newer resolved run did not count: %s", key, raw)
		}
	}
}

// CTI-V1-012: a newer legacy failure whose package the root module does not hold, because it is
// nested or vendored, joins nothing and still withdraws the older pass of the directory it may name.
func TestCTIV1012NewerNestedOrVendoredFailureWithdrawsOlderPass(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files map[string]string
		unit  string
		want  string
	}{
		{"nested", map[string]string{"internal/x/go.mod": "module example.test/m/internal/x\n"}, legacyKey, ResultNotObserved},
		{"vendored", map[string]string{"vendor/example.test/m/internal/x/x.go": "package x\n"}, legacyKey, ResultNotObserved},
		{"another module", nil, "go:other.test/o/internal/x", "passed"},
		{"another nested package", map[string]string{"nested/go.mod": "module example.test/m/nested\n"}, "go:example.test/m/nested", "passed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := legacyGoRepo(t, legacyGoFiles(tc.files), "go:internal/x")
			appendGoReceipt(t, root, legacyKey, "go:internal/x", "PASS")
			appendGoReceipt(t, root, tc.unit, "", "FAIL")
			report, raw := goKeyStatus(t, root)
			got := onlyGoResult(t, report)
			if got.Result != tc.want || (tc.want == ResultNotObserved) != (got.Reason == ReasonTestUnitUnresolved) {
				t.Fatal(raw)
			}
		})
	}
}

// CTI-V1-012: an unresolved run withdraws an older pass of every test it may name, the root package
// included, but never a failure: that stays the result until a newer run names the test.
func TestCTIV1012UnresolvedRunKeepsAFailure(t *testing.T) {
	type run struct{ unit, id, outcome string }
	for _, tc := range []struct {
		name, key string
		runs      []run
		want      string
	}{
		{"nested directory, pass", "go:internal/x", []run{{legacyKey, "go:internal/x", "FAIL"}, {"go:example.test/m/sub/internal/x", "", "PASS"}}, "failed"},
		{"nested directory, failure", "go:internal/x", []run{{legacyKey, "go:internal/x", "FAIL"}, {"go:example.test/m/sub/internal/x", "", "FAIL"}}, "failed"},
		{"nested directory, older pass", "go:internal/x", []run{{legacyKey, "go:internal/x", "PASS"}, {"go:example.test/m/sub/internal/x", "", "PASS"}}, ResultNotObserved},
		{"root package, pass", "go:example.test/m", []run{{"go:example.test/m", "go:.", "FAIL"}, {"go:example.test/m/gone", "", "PASS"}}, "failed"},
		{"root package, older pass", "go:example.test/m", []run{{"go:example.test/m", "go:.", "PASS"}, {"go:example.test/m/gone", "", "FAIL"}}, ResultNotObserved},
		{"newer named pass", "go:internal/x", []run{{legacyKey, "go:internal/x", "FAIL"}, {"go:example.test/m/sub/internal/x", "", "PASS"}, {legacyKey, "", "PASS"}}, "passed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := legacyGoRepo(t, legacyGoFiles(nil), tc.key)
			for _, r := range tc.runs {
				appendGoReceipt(t, root, r.unit, r.id, r.outcome)
			}
			report, raw := goKeyStatus(t, root)
			got := onlyGoResult(t, report)
			if got.Result != tc.want || (tc.want == ResultNotObserved) != (got.Reason == ReasonTestUnitUnresolved) {
				t.Fatal(raw)
			}
		})
	}
}

// CTI-V1-012, RVD-V1-007: a passing row beside an unresolved one in the same run restores no
// result, and a failing one is the run's result.
func TestCTIV1012UnresolvedRowOutranksPassOfItsRun(t *testing.T) {
	for _, tc := range []struct {
		older, outcome, want, reason string
		namedFirst                   bool
	}{
		{"PASS", "PASS", ResultNotObserved, ReasonTestUnitUnresolved, false}, {"PASS", "FAIL", "failed", "", false},
		{"PASS", "PASS", ResultNotObserved, ReasonTestUnitUnresolved, true}, {"PASS", "FAIL", "failed", "", true},
		{"FAIL", "PASS", "failed", "", false}, {"FAIL", "PASS", "failed", "", true},
	} {
		root := legacyGoRepo(t, legacyGoFiles(nil), "go:internal/x")
		appendGoReceipt(t, root, legacyKey, "go:internal/x", tc.older)
		rows := []string{fmt.Sprintf(`{"outcome":"FAIL","unit":%q}`, legacyKey), fmt.Sprintf(`{"testId":"go:internal/x","outcome":%q,"unit":%q}`, tc.outcome, legacyKey)}
		if tc.namedFirst {
			slices.Reverse(rows)
		}
		data := fmt.Sprintf(`{"profile":"corvint-test-run/0","source":{"head":%q,"paths":[{"digest":"d","path":"go.mod"}],"tree":%q},"invocations":[{"adapter":"go","outcomes":[%s]}]}`,
			gitOut(t, root, "rev-parse", "HEAD"), gitOut(t, root, "rev-parse", "HEAD^{tree}"), strings.Join(rows, ","))
		if _, err := goKeyStore(t, root).Append([]byte(data)); err != nil {
			t.Fatal(err)
		}
		report, raw := goKeyStatus(t, root)
		if got := onlyGoResult(t, report); got.Result != tc.want || got.Reason != tc.reason {
			t.Errorf("%+v: %s", tc, raw)
		}
	}
}

// CTI-V1-012, RVD-V1-007, RVD-V1-010: a test-file unit without testId reads as its file-level ID, so
// its newer failure, or its skipped record, is not hidden behind an older pass.
func TestCTIV1012LegacyFileUnitIsNotHidden(t *testing.T) {
	for _, tc := range []struct{ name, key, unit, id string }{
		{"by path", "a title", "typescript:vitest:a_test.go", "vitest:a_test.go"},
		{"by ID", "vitest:web/a.test.ts", "typescript:vitest:web/a.test.ts", "vitest:web/a.test.ts"},
		{"by legacy key", "typescript:vitest:web/a.test.ts", "typescript:vitest:web/a.test.ts", "vitest:web/a.test.ts"},
		{"Ruby", "rspec:spec/a_spec.rb", "ruby:rspec:spec/a_spec", "rspec:spec/a_spec.rb"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := legacyGoRepo(t, legacyGoFiles(nil), tc.key)
			result := func(want, reason string) {
				t.Helper()
				report, raw := goKeyStatus(t, root)
				if got := onlyGoResult(t, report); got.Result != want || got.Reason != reason {
					t.Fatalf("want %s %q: %s", want, reason, raw)
				}
			}
			appendGoReceipt(t, root, tc.unit, tc.id, "PASS")
			result("passed", "")
			held := appendGoReceipt(t, root, tc.unit, "", "FAIL")
			result("failed", "")
			if err := os.WriteFile(filepath.Join(goKeyStore(t, root).Dir, "records", held+".json"), []byte("damaged"), 0o600); err != nil {
				t.Fatal(err)
			}
			result(ResultNotObserved, runevidence.ReasonCorrupt)
		})
	}
}

// CTI-V1-012: a root go.mod over the bound establishes no module and its content is never read.
func TestCTIV1012OversizedGoModIsNotRead(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Git wrapper is a shell script")
	}
	root := legacyGoRepo(t, legacyGoFiles(map[string]string{"go.mod": legacyModule + "//" + strings.Repeat("x", maxGoModBytes)}), legacyKey)
	packages := newGoPackages(context.Background(), root)
	log := filepath.Join(t.TempDir(), "log")
	wrapper := filepath.Join(t.TempDir(), "git")
	script := fmt.Sprintf("#!/bin/sh\necho \"$*\" >> '%s'\nexec '%s' \"$@\"\n", log, packages.git.Executable)
	if err := execfile.WriteFile(wrapper, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	packages.git.Executable = wrapper
	if _, reason := packages.directory(gitOut(t, root, "rev-parse", "HEAD"), "example.test/m/internal/x"); reason != LegacyKeyModuleUnknown {
		t.Fatalf("reason %q", reason)
	}
	calls, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(calls), "ls-tree") || strings.Contains(string(calls), "cat-file blob") {
		t.Fatalf("git calls:\n%s", calls)
	}
}

// RVD-V1-010: a skipped record blanks the package's result whichever form its log line and the link
// use, and leaves another package's result alone.
func TestRVDV1010CorruptLegacyRecordBlanksItsPackage(t *testing.T) {
	for _, tc := range []struct {
		name, key, heldUnit, heldID, want string
		files                             map[string]string
	}{
		{"legacy link, legacy record", legacyKey, legacyKey, "", ResultNotObserved, nil},
		{"legacy link, current record", legacyKey, legacyKey, "go:internal/x", ResultNotObserved, nil},
		{"canonical link, legacy record", "go:internal/x", legacyKey, "", ResultNotObserved, nil},
		{"another package", legacyKey, "go:example.test/m/x", "", "passed", nil},
		{"another package, current record", "go:x", legacyKey, "go:internal/x", "passed", nil},
		{"module not established", "go:internal/x", legacyKey, "", ResultNotObserved, map[string]string{"go.mod": ""}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := legacyGoRepo(t, legacyGoFiles(tc.files), tc.key)
			own := "go:internal/x"
			if tc.key == "go:x" {
				own = "go:x"
			}
			appendGoReceipt(t, root, "go:example.test/m/unused", own, "PASS")
			held := appendGoReceipt(t, root, tc.heldUnit, tc.heldID, "FAIL")
			name := filepath.Join(goKeyStore(t, root).Dir, "records", held+".json")
			if err := os.WriteFile(name, []byte("damaged"), 0o600); err != nil {
				t.Fatal(err)
			}
			report, raw := goKeyStatus(t, root)
			got := onlyGoResult(t, report)
			if got.Result != tc.want || (tc.want == ResultNotObserved) != (got.Reason == runevidence.ReasonCorrupt) {
				t.Fatal(raw)
			}
		})
	}
}

// CTI-V1-012: flows status and flows docs --check name each legacy Go link key with its canonical
// form, or with why it has none; a repository without one keeps its report bytes.
func TestCTIV1012ChecksReportLegacyGoLinkKeys(t *testing.T) {
	keys := []string{
		legacyKey, "go:internal/x", "go:internal/removed", "go:example.test/m/nested", "go:example.test/m/gone",
		"go:example.test/other/x", "go:example.test/m/vendor/dep.test/d", "go:internal/x::TestX", "a.spec.ts > runs",
	}
	files := legacyGoFiles(map[string]string{"nested/go.mod": "module example.test/m/nested\n", "nested/n.go": "package n\n", "vendor/dep.test/d/d.go": "package d\n"})
	want := []LegacyTestKey{
		{TestKey: "go:example.test/m/gone", Reason: LegacyKeyPackageAbsent},
		{TestKey: legacyKey, Replacement: "go:internal/x"},
		{TestKey: "go:example.test/m/nested", Reason: LegacyKeyNestedModule},
		{TestKey: "go:example.test/m/vendor/dep.test/d", Reason: LegacyKeyVendored},
		{TestKey: "go:example.test/other/x", Reason: LegacyKeyOtherModule},
	}
	check := func(root string, want []LegacyTestKey) {
		t.Helper()
		for i := range want {
			want[i].FlowID, want[i].From = "compute", "compute.basic"
		}
		report, raw := goKeyStatus(t, root)
		if fmt.Sprintf("%+v", report.LegacyTestKeys) != fmt.Sprintf("%+v", want) {
			t.Fatalf("status names %+v, want %+v", report.LegacyTestKeys, want)
		}
		if strings.Contains(raw, "legacy_test_keys") != (len(want) != 0) {
			t.Fatal(raw)
		}
		docs, err := CheckDocs(context.Background(), root, goKeyIntents(t, root), DocOptions{Page: "docs/flows.md", Claims: "docs/flows.json"}, "", "2026-12-22")
		if err != nil {
			t.Fatal(err)
		}
		if fmt.Sprintf("%+v", docs.LegacyTestKeys) != fmt.Sprintf("%+v", want) {
			t.Fatalf("docs check names %+v, want %+v", docs.LegacyTestKeys, want)
		}
	}
	check(legacyGoRepo(t, files, keys...), want)
	check(legacyGoRepo(t, legacyGoFiles(nil), "go:internal/x", "a.spec.ts > runs"), nil)
	check(legacyGoRepo(t, legacyGoFiles(map[string]string{"go.mod": ""}), legacyKey), []LegacyTestKey{{TestKey: legacyKey, Reason: LegacyKeyModuleUnknown}})
}

// RVD-V1-007: flows impact and flows gaps join a legacy link the same way flows status does.
func TestRVDV1007LegacyGoLinkInImpactAndGaps(t *testing.T) {
	ctx := context.Background()
	root := legacyGoRepo(t, legacyGoFiles(nil), legacyKey)
	base := gitOut(t, root, "rev-parse", "HEAD")
	writeRaw(t, root, "a_test.go", []byte("package m\n\n// changed\n"))
	commitAll(t, root, "change")
	appendGoReceipt(t, root, legacyKey, "go:internal/x", "FAIL")
	records, read, err := RunEvidenceFor(ctx, root, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	data, err := FlowImpactResults(ctx, root, goKeyIntents(t, root), base, records, read)
	if err != nil {
		t.Fatal(err)
	}
	var impact ImpactReport
	if err := json.Unmarshal(data, &impact); err != nil || len(impact.Flows) != 1 || len(impact.Flows[0].LastResults) != 1 ||
		impact.Flows[0].LastResults[0].Result != "failed" || impact.Flows[0].LastResults[0].TestKey != legacyKey {
		t.Fatalf("impact %s %v", data, err)
	}
	set := goKeyIntents(t, root)
	links, at, err := evaluateSet(ctx, root, set)
	if err != nil {
		t.Fatal(err)
	}
	pairs := variationEvidence(set.Flows[0], set.Flows[0].Variations[0], flowLinks(links, "compute"), records, at)
	if len(pairs) != 1 || pairs[0].TestKey != legacyKey || pairs[0].State != "failed" {
		t.Fatalf("gaps evidence %+v", pairs)
	}
}

// CTI-V1-012: flows gaps claims no pass while a failing run of the same source may name the test but
// its module is not established.
func TestCTIV1012GapsWithholdPassBesideUnresolvedFailure(t *testing.T) {
	at := head{commit: strings.Repeat("a", 40), tree: strings.Repeat("b", 40)}
	source := RunSource{Commit: at.commit, Tree: at.tree, Clean: true}
	run := func(key, unit, outcome string) TestRunEvidence {
		return TestRunEvidence{Authority: AuthorityLocallyObserved, Source: source, TestKey: key, unit: unit, unresolved: unit != "",
			Attempts: []RunAttempt{{Ordinal: 1, Outcome: outcome}}, Cleanup: "done"}
	}
	links := []EvaluatedLink{{Flow: "f", From: "v", ReviewState: ReviewReviewed, Target: LinkTarget{Type: "test", TestKey: "go:internal/x"}}}
	state := func(records ...TestRunEvidence) string {
		return variationEvidence(FlowIntent{}, FlowVariation{VariationID: "v"}, links, records, at)[0].State
	}
	pass := run("go:internal/x", "", "passed")
	alone := state(pass)
	for _, tc := range []struct{ unit, outcome, want string }{
		{legacyKey, "failed", "missing"}, {legacyKey, "passed", alone}, {"go:example.test/m/y", "failed", alone},
	} {
		if got := state(pass, run(tc.unit, tc.unit, tc.outcome)); got != tc.want {
			t.Errorf("%s %s: %q, want %q", tc.unit, tc.outcome, got, tc.want)
		}
	}
}

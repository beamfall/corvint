// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/sessiontest"
	"github.com/Beamfall/corvint/internal/testrunner/contract"
)

// RVE-V1-002: a part of a unit counts only for the same part of the recomputed plan, and all parts
// of one partition count for the whole.
func TestRVEV1002SlicesOfAUnit(t *testing.T) {
	const partition = "sha256:plan"
	type row struct {
		partition string
		adapter   string
		argv      []string
		env       []string
		slice     string
		unit      string
		outcome   string
		tests     []contract.Result
	}
	goRow := func(slice string, argv ...string) row {
		return row{partition: partition, adapter: sessiontest.AdapterGo, argv: append([]string{"go", "test"}, argv...), slice: slice, unit: "go:example.test/m/lib"}
	}
	of := func(r row, change func(*row)) row { change(&r); return r }
	file := row{partition: partition, adapter: sessiontest.AdapterContract, argv: []string{"jest"}, slice: "jest@.", unit: "jest:src/a.test.js",
		tests: []contract.Result{{ID: "jest:src/a.test.js::a", Outcome: "pass"}}}
	suite := row{partition: partition, adapter: sessiontest.AdapterDeclared, argv: []string{"npm", "test"}, slice: sessiontest.SliceWhole, unit: "declared:jest@."}
	whole := sessiontest.Unit{Adapter: sessiontest.AdapterGo, Slice: sessiontest.SliceWhole, Unit: "go:example.test/m/lib"}
	half := sessiontest.Unit{Adapter: sessiontest.AdapterGo, Slice: "0/2", Unit: whole.Unit, Flag: "-run", Pattern: "^(TestA)$"}
	last := sessiontest.Unit{Adapter: sessiontest.AdapterGo, Slice: "1/2", Unit: whole.Unit, Flag: "-skip", Pattern: "^(TestA)$"}
	selected := sessiontest.Unit{Adapter: sessiontest.AdapterGo, Slice: sessiontest.SliceSelected, Unit: whole.Unit, Flag: "-run", Pattern: "^(TestA)$"}
	jest := sessiontest.Unit{Adapter: sessiontest.AdapterContract, Slice: "jest@.", Unit: "jest:src/a.test.js"}
	declared := sessiontest.Unit{Adapter: sessiontest.AdapterDeclared, Slice: sessiontest.SliceWhole, Unit: "declared:jest@."}
	foreign := func(r *row) { r.partition = "sha256:other" }
	skips := func(r *row) { r.env = []string{"GOFLAGS=-skip=TestA"} }
	for name, test := range map[string]struct {
		unit sessiontest.Unit
		rows []row
		want string
	}{
		"every slice":                       {whole, []row{goRow("0/2", "-run", "A"), goRow("1/2", "-skip", "A")}, ""},
		"one slice missing":                 {whole, []row{goRow("0/2", "-run", "A")}, "narrower-run"},
		"slices of two counts":              {whole, []row{goRow("0/2", "-run", "A"), goRow("1/3", "-run", "B")}, "narrower-run"},
		"a slice of another partition":      {whole, []row{goRow("0/2", "-run", "A"), of(goRow("1/2", "-skip", "A"), foreign)}, "narrower-run"},
		"malformed slice":                   {whole, []row{goRow("0/2", "-run", "A"), goRow("01/2", "-skip", "A")}, "narrower-run"},
		"a slice did not run":               {whole, []row{goRow("0/2", "-run", "A"), of(goRow("1/2"), func(r *row) { r.outcome = sessiontest.OutcomeNotRun })}, "not-run"},
		"a slice failed beside a whole run": {whole, []row{goRow("whole"), of(goRow("1/2"), func(r *row) { r.outcome = sessiontest.OutcomeFail })}, "failed"},
		"short slice":                       {whole, []row{goRow("0/2", "-run", "A", "-short"), goRow("1/2", "-skip", "A")}, "narrower-run"},
		"every slice, one also skips":       {whole, []row{goRow("0/2", "-run", "A", "-skip", "A"), goRow("1/2", "-skip", "A")}, "narrower-run"},
		"every slice, GOFLAGS skips":        {whole, []row{of(goRow("0/2", "-run", "A"), skips), of(goRow("1/2", "-skip", "A"), skips)}, "narrower-run"},
		"last slice, GOFLAGS skips":         {last, []row{of(goRow("1/2"), skips)}, "narrower-run"},
		"last slice, two skips":             {last, []row{goRow("1/2", "-skip", "B", "-skip", "A")}, "narrower-run"},
		"last slice, also a pattern":        {last, []row{goRow("1/2", "-run", "B", "-skip", "A")}, "narrower-run"},
		"last slice":                        {last, []row{goRow("1/2", "-skip", "A")}, ""},
		"planned slice":                     {half, []row{goRow("0/2", "-run", "A")}, ""},
		"planned slice, other partition":    {half, []row{of(goRow("0/2", "-run", "A"), foreign)}, "narrower-run"},
		"planned slice, other index":        {half, []row{goRow("1/2", "-skip", "A")}, "narrower-run"},
		"selected":                          {selected, []row{goRow("selected", "-run", "^(TestA)$")}, ""},
		"selected, covered by whole":        {selected, []row{goRow("whole")}, ""},
		"selected, other pattern":           {selected, []row{goRow("selected", "-run", "^(TestB)$")}, "narrower-run"},
		"selected with a skip":              {selected, []row{goRow("selected", "-run=^(TestA)$", "-skip", "TestA")}, "narrower-run"},
		"selected does not cover whole":     {whole, []row{goRow("selected", "-run", "^(TestA)$")}, "narrower-run"},
		"Go unit of a suite":                {whole, []row{of(suite, func(r *row) { r.unit = whole.Unit })}, "narrower-run"},
		"contract file":                     {jest, []row{file}, ""},
		"contract file of another instance": {jest, []row{of(file, func(r *row) { r.slice = "jest@web" })}, "not-run"},
		"contract file, whole suite":        {jest, []row{suite}, ""},
		"contract file failed in the suite": {jest, []row{suite, of(file, func(r *row) { r.outcome = sessiontest.OutcomeFail })}, "failed"},
		"contract file, no test results":    {jest, []row{of(file, func(r *row) { r.tests = nil })}, "narrower-run"},
		"contract file, skipped tests only": {jest, []row{of(file, func(r *row) {
			r.tests = []contract.Result{{ID: "jest:src/a.test.js::a", Outcome: "skip"}}
		})}, "narrower-run"},
		"contract file, a test failed": {jest, []row{of(file, func(r *row) {
			r.tests = []contract.Result{{ID: "jest:src/a.test.js::a", Outcome: "pass"}, {ID: "jest:src/a.test.js::b", Outcome: "fail"}}
		})}, "narrower-run"},
		"suite":                       {declared, []row{suite}, ""},
		"suite with a failed file":    {declared, []row{suite, of(file, func(r *row) { r.outcome = sessiontest.OutcomeFail })}, "failed"},
		"suite shown by one file":     {declared, []row{file}, "not-run"},
		"suite with an unknown state": {declared, []row{of(suite, func(r *row) { r.outcome = "FLAKY" })}, "failed"},
	} {
		t.Run(name, func(t *testing.T) {
			evidence := &reviewEvidence{partition: partition, rows: map[string][]reviewRow{}, root: t.TempDir()}
			source := sessiontest.SourceIdentity{Head: strings.Repeat("a", 40), Tree: strings.Repeat("b", 40)}
			for _, r := range test.rows {
				outcome := r.outcome
				if outcome == "" {
					outcome = sessiontest.OutcomePass
				}
				receipt := sessiontest.Receipt{Revision: source.Head, Source: source, SourceDigest: mustDigest(source), Result: sessiontest.ResultPass, PartitionDigest: r.partition,
					Invocations: []sessiontest.Invocation{{Adapter: r.adapter, AdapterManifest: sessiontest.AdapterManifests()[r.adapter].Profile, Argv: r.argv, Env: r.env, Instance: r.slice, Tests: r.tests, Settings: &sessiontest.RunSettings{Changed: []string{}},
						Outcomes: []sessiontest.Outcome{{Unit: r.unit, Slice: r.slice, Outcome: outcome}}}}}
				if state, reason := evidence.add(receipt, "receipt.json", source); state != "OBSERVED" {
					t.Fatalf("receipt %s %s", state, reason)
				}
			}
			if got, _ := evidence.coverage(test.unit); got != test.want {
				t.Fatalf("coverage %q, want %q", got, test.want)
			}
		})
	}
}

// STR-V0-010: a passing Go outcome listed in invocation.Untested is treated
// like NO_TESTS: accepted only for a whole package with no _test.go file,
// otherwise not counted with reason no-tests-ran; undeclared settings keep
// their own reason first, and nil Untested behaves as before.
func TestSTRV0010UntestedPassInReview(t *testing.T) {
	root := t.TempDir()
	shopWrite(t, root, map[string]string{
		"go.mod":                "module example.test/m\n\ngo 1.27.0\n",
		"tested/tested.go":      "package tested\n",
		"tested/tested_test.go": "package tested\n",
		"bare/bare.go":          "package bare\n",
	})
	tested := sessiontest.Unit{Adapter: sessiontest.AdapterGo, Slice: sessiontest.SliceWhole, Unit: "go:example.test/m/tested"}
	bare := sessiontest.Unit{Adapter: sessiontest.AdapterGo, Slice: sessiontest.SliceWhole, Unit: "go:example.test/m/bare"}
	source := sessiontest.SourceIdentity{Head: strings.Repeat("a", 40), Tree: strings.Repeat("b", 40)}
	for name, test := range map[string]struct {
		unit     sessiontest.Unit
		untested sessiontest.Untested
		changed  []string
		want     string
	}{
		"untested pass with test file":            {tested, sessiontest.Untested{tested.Unit}, []string{}, "no-tests-ran"},
		"untested pass without test file":         {bare, sessiontest.Untested{bare.Unit}, []string{}, ""},
		"pass not listed in untested":             {tested, sessiontest.Untested{bare.Unit}, []string{}, ""},
		"pass with empty untested":                {tested, sessiontest.Untested{}, []string{}, ""},
		"pass with nil untested":                  {tested, nil, []string{}, ""},
		"untested pass keeps undeclared settings": {tested, sessiontest.Untested{tested.Unit}, []string{"GOFLAGS=-run=XXX"}, "settings-not-declared: GOFLAGS"},
		"untested bare keeps undeclared settings": {bare, sessiontest.Untested{bare.Unit}, []string{"GOFLAGS=-run=XXX"}, "settings-not-declared: GOFLAGS"},
	} {
		t.Run(name, func(t *testing.T) {
			evidence := &reviewEvidence{
				partition:    "sha256:plan",
				rows:         map[string][]reviewRow{},
				goPackageDir: sessiontest.GoUnitDir(root),
				root:         root,
			}
			receipt := sessiontest.Receipt{
				Revision:        source.Head,
				Source:          source,
				SourceDigest:    mustDigest(source),
				Result:          sessiontest.ResultPass,
				PartitionDigest: evidence.partition,
				Invocations: []sessiontest.Invocation{{
					Adapter:         sessiontest.AdapterGo,
					AdapterManifest: sessiontest.AdapterManifests()[sessiontest.AdapterGo].Profile,
					Argv:            []string{"go", "test", "-json"},
					Env:             []string{},
					Untested:        test.untested,
					Settings:        &sessiontest.RunSettings{Changed: test.changed},
					Outcomes:        []sessiontest.Outcome{{Unit: test.unit.Unit, Slice: test.unit.Slice, Outcome: sessiontest.OutcomePass}},
				}},
			}
			if state, reason := evidence.add(receipt, "receipt.json", source); state != "OBSERVED" {
				t.Fatalf("receipt %s %s", state, reason)
			}
			if got, _ := evidence.coverage(test.unit); got != test.want {
				t.Fatalf("coverage %q, want %q", got, test.want)
			}
		})
	}
}

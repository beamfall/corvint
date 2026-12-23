// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
)

// Profiles of tools/proof-repositories that a held-out run reads and writes.
const (
	heldoutGateProfile = "proof-repositories-held-out-gate/1"
	heldoutE2EProfile  = "proof-repositories-held-out-e2e-plan/1"
	heldoutRunProfile  = "proof-repositories-held-out-run/1"
)

// heldoutGateRecord is what `proof-repositories gate-heldout` wrote for this run.
type heldoutGateRecord struct {
	Profile    string `json:"profile"`
	Family     string `json:"family"`
	Slug       string `json:"slug"`
	Runner     string `json:"runner"`
	SHA        string `json:"sha"`
	Tag        string `json:"tag"`
	TagCommit  string `json:"tagCommit"`
	ListSHA256 string `json:"listSha256"`
	Box        string `json:"box"`
	OS         string `json:"os"`
}

type heldoutE2ETest struct {
	Test     string `json:"test"`
	Selected bool   `json:"selected"`
	Reason   string `json:"reason"`
}

type heldoutE2EPlan struct {
	Profile string           `json:"profile"`
	Tests   []heldoutE2ETest `json:"tests"`
}

type heldoutRunCase struct {
	ID           string   `json:"id"`
	Outcome      string   `json:"outcome"`
	MissedTests  []string `json:"missedTests"`
	OverSelected int      `json:"overSelected"`
}

// heldoutRunDoc is the record `proof-repositories verdict` reads.
type heldoutRunDoc struct {
	Profile        string           `json:"profile"`
	Fixture        bool             `json:"fixture"`
	RunID          string           `json:"runId"`
	Family         string           `json:"family"`
	Slug           string           `json:"slug"`
	Runner         string           `json:"runner"`
	SHA            string           `json:"sha"`
	Tag            string           `json:"tag"`
	TagCommit      string           `json:"tagCommit"`
	FaultSetSHA256 string           `json:"faultSetSha256"`
	SuiteTests     int              `json:"suiteTests"`
	ExcludedTests  []string         `json:"excludedTests"`
	Cases          []heldoutRunCase `json:"cases"`
	E2ETests       int              `json:"e2eTests"`
	NoE2EReason    string           `json:"noE2eReason,omitempty"`
	E2E            []heldoutE2ETest `json:"e2e"`
}

// buildHeldoutRun restates checked results of a held-out set as the run record
// of PRR-V1-008. It decides nothing: `proof-repositories verdict` applies the
// bounds to two such records.
func buildHeldoutRun(p loadedPreregistration, gate heldoutGateRecord, runID string, e2e []heldoutE2ETest, noE2E string, res results) (heldoutRunDoc, error) {
	doc := heldoutRunDoc{Profile: heldoutRunProfile, RunID: runID, Family: gate.Family, Slug: gate.Slug, Runner: gate.Runner,
		SHA: gate.SHA, Tag: gate.Tag, TagCommit: gate.TagCommit, FaultSetSHA256: res.FaultSetSHA256, ExcludedTests: []string{},
		Cases: []heldoutRunCase{}, E2ETests: len(e2e), NoE2EReason: noE2E, E2E: e2e}
	if !p.HeldOut {
		return doc, refuse("held-out-not-drawn", "the pre-registration is not for a held-out repository")
	}
	if gate.Profile != heldoutGateProfile || gate.Slug != p.Repository.Name || gate.SHA != p.Repository.SHA || gate.Runner != p.Runner {
		return doc, refuse("held-out-gate-mismatch", "the gate record %s allows %s@%s with %s; the results are for %s@%s with %s",
			gate.Profile, gate.Slug, gate.SHA, gate.Runner, p.Repository.Name, p.Repository.SHA, p.Runner)
	}
	if (len(e2e) == 0) != (noE2E != "") {
		return doc, refuse("held-out-e2e-unstated", "give the E2E plan, or the reason there is no E2E test")
	}
	if doc.E2E == nil {
		doc.E2E = []heldoutE2ETest{}
	}
	// Each PR head has its own baseline. The smallest suite and the union of
	// the excluded tests give the largest share, so the 5 percent ceiling is
	// never passed by an average.
	for i, b := range res.Baselines {
		if i == 0 || b.Suite < doc.SuiteTests {
			doc.SuiteTests = b.Suite
		}
		doc.ExcludedTests = append(append(doc.ExcludedTests, b.Quarantined...), b.Unrunnable...)
	}
	slices.Sort(doc.ExcludedTests)
	doc.ExcludedTests = slices.Compact(doc.ExcludedTests)
	for _, c := range res.Cases {
		doc.Cases = append(doc.Cases, heldoutCaseOf(c))
	}
	return doc, nil
}

// heldoutCaseOf classifies a case as `verdict` counts it: N is a confirmed kill
// under a NARROWED plan. An excluded case has no result, so it is an error.
func heldoutCaseOf(c caseResult) heldoutRunCase {
	out := heldoutRunCase{ID: c.ID, MissedTests: []string{}}
	switch c.Status {
	case caseCounted:
		out.Outcome = "refused"
	case caseDropped:
		out.Outcome = "no-kill"
	default:
		out.Outcome = "error"
	}
	if c.Status != caseCounted {
		return out
	}
	for _, f := range c.Faults {
		if f.Status != faultKilled || f.PlanKind != "NARROWED" {
			continue
		}
		out.Outcome = "counted"
		out.MissedTests = append(out.MissedTests, f.Misses...)
		for _, e := range f.Plan {
			if !slices.Contains(f.DependentUnits, e.Unit) {
				out.OverSelected++
			}
		}
	}
	slices.Sort(out.MissedTests)
	out.MissedTests = slices.Compact(out.MissedTests)
	return out
}

func runHeldoutRunCommand(_ context.Context, args []string, w io.Writer) int {
	fs := flags("held-out-run", "--preregistration FILE --hash FILE --set FILE --seal FILE --results FILE --record FILE --gate FILE --run-id ID (--e2e FILE | --no-e2e-reason TEXT) --out FILE",
		"--preregistration py.prereg.json --hash py.prereg.json.sha256 --set py.faults.json --seal py.seal.json --results py.results.json --record py.run.json --gate py.gate.json --run-id py-1 --no-e2e-reason 'no E2E suite' --out py.heldout-1.json", w)
	files := resultFlags(fs)
	gatePath := fs.String("gate", "", "record written by `proof-repositories gate-heldout` for this run")
	runID := fs.String("run-id", "", "name of this run; the rerun needs another one")
	e2ePath := fs.String("e2e", "", "plan written by `proof-repositories plan-e2e`")
	noE2E := fs.String("no-e2e-reason", "", "why the repository has no E2E test")
	out := fs.String("out", "", "write the held-out run record to this file")
	if code := parse(fs, args, files.prereg, files.set, files.seal, files.results, files.record, gatePath, runID, out); code >= 0 {
		return code
	}
	p, res, err := files.load()
	if err != nil {
		return refused(w, err)
	}
	var gate heldoutGateRecord
	if err := readStrict(*gatePath, &gate); err != nil {
		return refused(w, err)
	}
	var plan heldoutE2EPlan
	if *e2ePath != "" {
		if err := readStrict(*e2ePath, &plan); err != nil {
			return refused(w, err)
		}
		if plan.Profile != heldoutE2EProfile {
			return refused(w, refuse("held-out-e2e-unstated", "profile %q, want %s", plan.Profile, heldoutE2EProfile))
		}
	}
	doc, err := buildHeldoutRun(p, gate, *runID, plan.Tests, strings.TrimSpace(*noE2E), res)
	if err != nil {
		return refused(w, err)
	}
	if err := report(w, *out, doc); err != nil {
		return refused(w, err)
	}
	fmt.Fprintf(w, "held-out run %s: %s@%s, %d cases\n", doc.RunID, doc.Slug, doc.SHA, len(doc.Cases))
	return 0
}

func readStrict(path string, v any) error {
	body, err := boundedRead(path, 16<<20)
	if err != nil {
		return err
	}
	if err := decodeStrict(body, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

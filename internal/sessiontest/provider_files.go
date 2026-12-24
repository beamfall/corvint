// SPDX-License-Identifier: Apache-2.0
package sessiontest

import (
	"encoding/json"
	"fmt"
	"io"
	"path"
	"slices"

	"github.com/Beamfall/corvint/internal/jstestreceipt"
	"github.com/Beamfall/corvint/internal/testduration"
)

// FileSelection is a Vitest provider invocation's record of its selected test files
// (STR-V0-8764): repository-relative paths, whether exactly those files ran, and why not.
// Coverage is NOT_MEASURED when the provider says that it turned coverage off (STR-V0-8767).
type FileSelection struct {
	Exact    bool     `json:"exact"`
	Files    []string `json:"files"`
	Reason   string   `json:"reason,omitempty"`
	Coverage string   `json:"coverage,omitempty"`
}

// selectionDocument is the part of the provider's document that says which files ran.
type selectionDocument struct {
	Receipt *struct {
		Selection *struct {
			Exact    bool     `json:"exact"`
			Ran      []string `json:"ran"`
			Reason   string   `json:"reason"`
			Coverage string   `json:"coverage"`
		} `json:"selection"`
	} `json:"receipt"`
}

// providerResult is providerOutcomes for a run that may have been limited to its selected test
// files. The receipt must then list a unit's file among those that ran, or the unit's PASS is
// NOT_RUN with a reason (STR-V0-8764). Exactness is computed from the listed files as well as
// read, and the time of any other run is nobody's: its units are NOT_MEASURED.
func providerResult(planned Planned, exit int, capture *providerCapture, out io.Writer) ([]Outcome, *FileSelection, []string) {
	outcomes, reasons := providerOutcomes(planned, exit, capture, out)
	if !slices.Contains(planned.Argv, onlyTestFilesFlag) {
		return outcomes, nil, reasons
	}
	runner, _, _ := splitProviderUnit(planned.Units[0].Unit)
	name := "provider " + runner
	selection := &FileSelection{}
	for _, unit := range planned.Units {
		_, file, _ := splitProviderUnit(unit.Unit)
		selection.Files = append(selection.Files, file)
	}
	counted := slices.ContainsFunc(outcomes, func(o Outcome) bool { return o.Outcome != OutcomeNotRun })

	var document selectionDocument
	if capture.overflow || json.Unmarshal(capture.data, &document) != nil {
		document.Receipt = nil
	}
	receipt := document.Receipt
	if receipt == nil || receipt.Selection == nil {
		selection.Reason = "its receipt does not record which files ran"
		if counted {
			for index := range outcomes {
				outcomes[index] = unprovenPass(outcomes[index])
			}
			reasons = append(reasons, name+": "+selection.Reason+"; its selected tests are NOT_RUN")
		}
		return outcomes, selection, reasons
	}

	reported := receipt.Selection
	if reported.Coverage == jstestreceipt.CoverageNotMeasured {
		selection.Coverage = reported.Coverage
		_, _ = fmt.Fprintf(out, "%s: ran the selected files alone: coverage and its thresholds were not measured\n", name)
	}
	dir, _ := providerDir(planned.Argv)
	ran := map[string]bool{}
	for _, file := range reported.Ran {
		ran[path.Join(dir, file)] = true
	}
	missing := slices.ContainsFunc(selection.Files, func(file string) bool { return !ran[file] })
	switch {
	case !reported.Exact:
		if selection.Reason = providerText(reported.Reason); selection.Reason == "" {
			selection.Reason = "its receipt gives no reason"
		}
		if counted {
			_, _ = fmt.Fprintf(out, "%s: ran the full command: %s\n", name, selection.Reason)
		}
	case missing || len(ran) != len(selection.Files):
		selection.Reason = "the files its receipt lists are not the selected files"
	default:
		selection.Exact = true
		return outcomes, selection, reasons
	}
	if !counted {
		return outcomes, selection, reasons
	}
	for index, file := range selection.Files {
		if !ran[file] && outcomes[index].Outcome == OutcomePass {
			outcomes[index] = unprovenPass(outcomes[index])
			reasons = append(reasons, name+": its receipt does not list "+file+" among the files that ran; the unit is NOT_RUN")
			continue
		}
		measure := testduration.Missing()
		measure.Invalid = outcomes[index].durationInvalid
		outcomes[index] = timedOutcome(outcomes[index], &measure)
	}
	return outcomes, selection, reasons
}

// unprovenPass is a PASS withdrawn to NOT_RUN; a failure stands.
func unprovenPass(outcome Outcome) Outcome {
	if outcome.Outcome != OutcomePass {
		return outcome
	}
	return Outcome{Outcome: OutcomeNotRun, Slice: outcome.Slice, Unit: outcome.Unit}
}

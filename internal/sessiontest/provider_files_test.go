// SPDX-License-Identifier: Apache-2.0
package sessiontest

import (
	"bytes"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/testduration"
	"github.com/Beamfall/corvint/internal/testrunner/contract"
)

const providerUnitB = "typescript:vitest:web/src/b.test.ts"

// vitestRun reads one Vitest provider document as launch does, for an invocation that asked
// for the selected files only.
func vitestRun(units []string, document string) (outcomes []Outcome, selection *FileSelection, reasons []string, output string) {
	planned := Planned{Adapter: AdapterProvider, Argv: append(slices.Clone(vitestArgv), onlyTestFilesFlag)}
	for _, unit := range units {
		planned.Units = append(planned.Units, Unit{Adapter: AdapterProvider, Slice: SliceWhole, Unit: unit})
	}
	var capture providerCapture
	_, _ = capture.Write([]byte(document))
	var out bytes.Buffer
	outcomes, selection, reasons = providerResult(planned, 0, &capture, &out)
	return outcomes, selection, reasons, out.String()
}

func selectionReceipt(selection string, tests ...string) string {
	return fmt.Sprintf(`{"receipt": {"kind": "unit", "tests": [%s], "selection": %s}}`, strings.Join(tests, ", "), selection)
}

// STR-V0-8763, STR-V0-8764: the receipt records the selected files and whether only they ran,
// and a selected file the run did not report is NOT_RUN.
func TestSTRV08764SelectionOutcomes(t *testing.T) {
	two := []string{providerUnitA, providerUnitB}
	files := []string{"web/src/a.test.ts", "web/src/b.test.ts"}
	passed := []string{providerTest("", "a > adds", "passed"), providerTest("", "b > subtracts", "passed")}
	for name, test := range map[string]struct {
		document  string
		outcomes  []string
		selection *FileSelection
		reasons   []string
		output    string
	}{
		"exactly the selected files ran": {
			document:  selectionReceipt(`{"requested": ["src/a.test.ts", "src/b.test.ts"], "ran": ["src/a.test.ts", "src/b.test.ts"], "exact": true}`, passed...),
			outcomes:  []string{OutcomePass, OutcomePass},
			selection: &FileSelection{Exact: true, Files: files},
		},
		"a run without coverage says so": {
			document:  selectionReceipt(`{"requested": ["src/a.test.ts", "src/b.test.ts"], "ran": ["src/a.test.ts", "src/b.test.ts"], "exact": true, "coverage": "NOT_MEASURED"}`, passed...),
			outcomes:  []string{OutcomePass, OutcomePass},
			selection: &FileSelection{Exact: true, Files: files, Coverage: "NOT_MEASURED"},
			output:    "provider vitest: ran the selected files alone: coverage and its thresholds were not measured\n",
		},
		"the full command ran and the reason is kept": {
			document:  selectionReceipt(`{"requested": ["src/a.test.ts", "src/b.test.ts"], "ran": ["src/a.test.ts", "src/b.test.ts", "src/c.test.ts"], "exact": false, "reason": "the file filters ran src/c.test.ts, which was not named"}`, passed...),
			outcomes:  []string{OutcomePass, OutcomePass},
			selection: &FileSelection{Files: files, Reason: "the file filters ran src/c.test.ts, which was not named"},
			output:    "provider vitest: ran the full command: the file filters ran src/c.test.ts, which was not named\n",
		},
		"a selected file that did not run is NOT_RUN": {
			document:  selectionReceipt(`{"requested": ["src/a.test.ts", "src/b.test.ts"], "ran": ["src/a.test.ts"], "exact": false, "reason": "the file filters did not run src/b.test.ts"}`, passed...),
			outcomes:  []string{OutcomePass, OutcomeNotRun},
			selection: &FileSelection{Files: files, Reason: "the file filters did not run src/b.test.ts"},
			reasons:   []string{"provider vitest: its receipt does not list web/src/b.test.ts among the files that ran; the unit is NOT_RUN"},
			output:    "provider vitest: ran the full command: the file filters did not run src/b.test.ts\n",
		},
		"an exact claim the files contradict is not exact": {
			document:  selectionReceipt(`{"requested": ["src/a.test.ts"], "ran": ["src/a.test.ts"], "exact": true}`, passed...),
			outcomes:  []string{OutcomePass, OutcomeNotRun},
			selection: &FileSelection{Files: files, Reason: "the files its receipt lists are not the selected files"},
			reasons:   []string{"provider vitest: its receipt does not list web/src/b.test.ts among the files that ran; the unit is NOT_RUN"},
		},
		"a failure outside the selected files still fails": {
			document: selectionReceipt(`{"requested": ["src/a.test.ts", "src/b.test.ts"], "ran": ["src/a.test.ts", "src/b.test.ts", "src/c.test.ts"], "exact": false, "reason": "r"}`,
				providerTest("/repo/web/src/c.test.ts", "c > divides", "failed")),
			outcomes:  []string{OutcomeFail, OutcomeFail},
			selection: &FileSelection{Files: files, Reason: "r"},
			output:    "provider vitest: ran the full command: r\n",
		},
		"a receipt without the record proves no file ran": {
			document:  providerReceipt("unit", passed...),
			outcomes:  []string{OutcomeNotRun, OutcomeNotRun},
			selection: &FileSelection{Files: files, Reason: "its receipt does not record which files ran"},
			reasons:   []string{"provider vitest: its receipt does not record which files ran; its selected tests are NOT_RUN"},
		},
		"a refused run keeps its own reason": {
			document:  `{"receipt": {"kind": "unit", "tests": [], "infrastructure": {"reason": "timeout", "detail": "3s"}, "selection": {"requested": ["src/a.test.ts"], "ran": [], "exact": false, "reason": "the run failed: timeout"}}}`,
			outcomes:  []string{OutcomeNotRun, OutcomeNotRun},
			selection: &FileSelection{Files: files, Reason: "the run failed: timeout"},
			reasons:   []string{"provider vitest: infrastructure failure timeout: 3s; its selected tests are NOT_RUN"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			outcomes, selection, reasons, output := vitestRun(two, test.document)
			if got := outcomeNames(outcomes); !reflect.DeepEqual(got, test.outcomes) {
				t.Errorf("outcomes %q, want %q", got, test.outcomes)
			}
			if !reflect.DeepEqual(selection, test.selection) {
				t.Errorf("selection %+v, want %+v", selection, test.selection)
			}
			if !reflect.DeepEqual(reasons, test.reasons) {
				t.Errorf("reasons %q, want %q", reasons, test.reasons)
			}
			if test.output != "" && !strings.Contains(output, test.output) || test.output == "" && strings.Contains(output, "full command") {
				t.Errorf("output %q, want %q", output, test.output)
			}
		})
	}
}

// STR-V0-8764: the time of a run that was not exactly the selected file is not that file's time.
func TestSTRV08764FullRunTimeIsNotTheFilesTime(t *testing.T) {
	test := `{"fullName": "a > adds", "state": "passed", "durationMs": 5}`
	exact := selectionReceipt(`{"requested": ["src/a.test.ts"], "ran": ["src/a.test.ts"], "exact": true}`, test)
	outcomes, _, _, _ := vitestRun([]string{providerUnitA}, exact)
	if outcomes[0].DurationMs == nil || *outcomes[0].DurationMs != 5 {
		t.Fatalf("exact outcome %+v, want 5 ms", outcomes[0])
	}
	full := selectionReceipt(`{"requested": ["src/a.test.ts"], "ran": ["src/a.test.ts", "src/b.test.ts"], "exact": false, "reason": "r"}`, test, test)
	outcomes, _, _, _ = vitestRun([]string{providerUnitA}, full)
	if outcomes[0].Outcome != OutcomePass || outcomes[0].DurationMs != nil || outcomes[0].DurationSource != testduration.NotMeasured {
		t.Fatalf("full-run outcome %+v, want PASS with no measured time", outcomes[0])
	}
}

// STR-V0-8760, STR-V0-8765: a complete selection plans the selected files alone, and the tier says so;
// an open TypeScript frontier adds the declared full command and names its cause.
func TestSTRV08765IncompleteSelectionRunsTheDeclaredCommand(t *testing.T) {
	in := fixtureInput()
	in.Declared = withProviders()
	declare(&in, typescriptArgv)
	in.Selected = []string{providerUnitA}
	m, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := otherUnits(m), []string{"provider 0 " + providerUnitA + " whole"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("complete selection plans %q, want %q", got, want)
	}
	if _, tier := selectedTier(in, providerUnitA); tier != contract.TierFile {
		t.Fatalf("tier %q, want %q", tier, contract.TierFile)
	}

	frontier := Unknown{Reason: "LANGUAGE_FRONTIER", Detail: "typescript:dynamic-import:web/src/load.ts:3"}
	in.Unknown = []Unknown{frontier}
	if m, err = Build(in); err != nil {
		t.Fatal(err)
	}
	if got := otherUnits(m); !slices.Contains(got, "declared 0 declared:typescript whole") {
		t.Fatalf("incomplete selection plans %q, want the declared suite", got)
	}
	verdict := decideUnknown(frontier, "", in.RunnerProfile)
	if verdict.effect != EffectAddsSuite+"typescript" || !strings.Contains(verdict.hint, "the declared typescript suite runs") {
		t.Fatalf("effect %q hint %q", verdict.effect, verdict.hint)
	}
}

// STR-V0-8760: the flag takes no value, so a --dir declared after it is still read.
func TestSTRV08760ProviderDirReadsPastTheFlag(t *testing.T) {
	dir, ok := providerDir([]string{"corvint-js-test-provider", "unit", "--only-test-files", "--dir", "web"})
	if !ok || dir != "web" {
		t.Fatalf("providerDir = %q, %v, want web", dir, ok)
	}
}

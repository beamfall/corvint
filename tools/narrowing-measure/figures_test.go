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

// figureRun is one replay or agreement command over a list and its evidence.
type figureRun struct {
	list   string
	stores []evidenceDir
}

func (f figureRun) run(t *testing.T, command string) (int, map[string]any, string) {
	t.Helper()
	args := []string{command, "--list", f.list, "--runner", testid.Go, "--commit", measuredCommit}
	for _, dir := range f.stores {
		args = append(args, "--evidence", dir.store.Dir, "--manifests", dir.manifests)
	}
	code, stdout, stderr := tool(args...)
	report := map[string]any{}
	if stdout != "" {
		if err := json.Unmarshal([]byte(stdout), &report); err != nil {
			t.Fatal(err)
		}
	}
	return code, report, stderr
}

// recordRuns stores a narrowed and a forced-full run for each PR, split over
// the given number of clones.
func recordRuns(t *testing.T, list replayList, clones int) figureRun {
	t.Helper()
	recorded := figureRun{list: writeJSON(t, filepath.Join(t.TempDir(), "list.json"), list)}
	for range clones {
		recorded.stores = append(recorded.stores, newEvidenceDir(t))
	}
	for at, pull := range list.PullRequests {
		dir := recorded.stores[at%clones]
		dir.add(t, pair(fixtureRun(t, testid.Go, pull, sessiontest.ScopeFull, "full", suiteUnits(testid.Go))))
		dir.add(t, pair(fixtureRun(t, testid.Go, pull, sessiontest.ScopeNarrowed, "", suiteUnits(testid.Go)[:1])))
	}
	return recorded
}

func TestNMSV1010And011ShardedEvidenceIsReadTogether(t *testing.T) {
	recorded := recordRuns(t, fixtureList(100), 2)
	raw, err := os.ReadFile(recorded.list)
	if err != nil {
		t.Fatal(err)
	}
	for command, want := range map[string]string{"replay": "measuredPullRequests", "agreement": "comparedPullRequests"} {
		code, report, stderr := recorded.run(t, command)
		if code != 0 || report[want] != 100.0 {
			t.Fatalf("%s: exit %d, %v of 100: %s", command, code, report[want], stderr)
		}
		if report["listSha256"] != digest(raw) || report["listMode"] != modeWindow {
			t.Fatalf("%s does not bind its list: %v %v", command, report["listSha256"], report["listMode"])
		}
		if report["requiredPullRequests"] != 100.0 || report["countStatus"] != "OK" {
			t.Fatalf("%s: count %v of %v", command, report["countStatus"], report["requiredPullRequests"])
		}
	}
	if _, report, _ := recorded.run(t, "agreement"); report["narrowedPullRequests"] != 100.0 {
		t.Fatalf("narrowed %v", report["narrowedPullRequests"])
	}
}

func TestNMSV1010And011CountsAreChecked(t *testing.T) {
	corvint, heldOut := fixtureList(100), fixtureList(49)
	corvint.Repository = "example/corvint"
	heldOut.Mode = modeHeldOut
	for _, test := range []struct {
		name, want string
		list       replayList
	}{
		{"other", "3 PRs, needs 100", fixtureList(3)},
		{"corvint", "100 PRs, needs 200", corvint},
		{"held-out", "49 PRs, needs 50", heldOut},
	} {
		recorded := recordRuns(t, test.list, 1)
		for _, command := range []string{"replay", "agreement"} {
			code, report, stderr := recorded.run(t, command)
			if code != 1 || report["countStatus"] != reasonTooSmall || !strings.Contains(stderr, test.want) || !strings.Contains(stderr, test.list.Repository) {
				t.Fatalf("%s %s: exit %d, %v: %s", test.name, command, code, report["countStatus"], stderr)
			}
		}
	}
}

func TestNMSV1010And011UnusableListsAreRefused(t *testing.T) {
	recorded := recordRuns(t, fixtureList(100), 1)
	for name, change := range map[string]func(*replayList){
		"INVALID":   func(l *replayList) { l.Status, l.Reason = statusInvalid, reasonTooSmall },
		"hand-made": func(l *replayList) { l.Mode = "hand-made" },
		"repeated":  func(l *replayList) { l.PullRequests = append(l.PullRequests, l.PullRequests[0], l.PullRequests[0]) },
		"empty":     func(l *replayList) { l.PullRequests = nil },
	} {
		list := fixtureList(100)
		change(&list)
		recorded.list = writeJSON(t, filepath.Join(t.TempDir(), "list.json"), list)
		for _, command := range []string{"replay", "agreement"} {
			if code, report, stderr := recorded.run(t, command); code != 1 || len(report) != 0 || !strings.Contains(stderr, "replay-list-invalid") {
				t.Fatalf("%s %s: exit %d: %s", name, command, code, stderr)
			}
		}
	}
}

// One manifest under two names would let one run stand for two.
func TestNMSV1006RepeatedManifestIsRefused(t *testing.T) {
	recorded := recordRuns(t, fixtureList(100), 2)
	from, err := os.ReadDir(recorded.stores[0].manifests)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(recorded.stores[0].manifests, from[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range recorded.stores {
		again := writeFile(t, filepath.Join(dir.manifests, "again.json"), data)
		for _, command := range []string{"replay", "agreement"} {
			if code, _, stderr := recorded.run(t, command); code != 1 || !strings.Contains(stderr, "manifest-repeated") {
				t.Fatalf("%s: exit %d: %s", command, code, stderr)
			}
		}
		if err := os.Remove(again); err != nil {
			t.Fatal(err)
		}
	}
}

// A plan that ran in full is one run, not a pair.
func TestNMSV1011OnlyAForcedFullRunIsTheOtherSide(t *testing.T) {
	list := fixtureList(3)
	found := inMemory(t, testid.Go, list, 0, 0, nil)
	for head, runs := range found.byHead {
		found.byHead[head] = slices.DeleteFunc(runs, func(run recordedRun) bool { return run.manifest.KillSwitch != "" })
	}
	report := buildAgreement(testid.Go, measuredCommit, list, found)
	if report.ComparedPRs != 0 || len(report.Excluded) != 3 || report.Excluded[0].Reason != reasonBaselineMissing {
		t.Fatalf("%d compared, excluded %+v", report.ComparedPRs, report.Excluded)
	}
}

// edit changes one side of every listed PR's pair of runs.
func edit(found evidence, full bool, change func(*recordedRun)) {
	for _, runs := range found.byHead {
		for at := range runs {
			if (runs[at].manifest.KillSwitch != "") == full {
				change(&runs[at])
			}
		}
	}
}

func TestNMSV1011ComparesTheNamedRunnersOwnResult(t *testing.T) {
	list := fixtureList(3)
	// Another runner's failure in the full run says nothing about Jest.
	found := inMemory(t, testid.Jest, list, 3, 2, nil)
	edit(found, true, func(run *recordedRun) {
		run.result = sessiontest.ResultFail
		run.manifest.Units = append(run.manifest.Units, sessiontest.Unit{Adapter: sessiontest.AdapterGo, Slice: sessiontest.SliceWhole, Unit: "go:other"})
		run.receipts[0].Invocations = append(run.receipts[0].Invocations, sessiontest.Invocation{Adapter: sessiontest.AdapterGo, Exit: 1,
			Outcomes: []sessiontest.Outcome{{Unit: "go:other", Slice: sessiontest.SliceWhole, Outcome: sessiontest.OutcomeFail}}})
	})
	if report := buildAgreement(testid.Jest, measuredCommit, list, found); report.ComparedPRs != 3 || report.AgreeingPRs != 3 {
		t.Fatalf("another runner failed: %d of %d agree", report.AgreeingPRs, report.ComparedPRs)
	}
	// Two failing runs do not agree when Jest itself failed in only one.
	edit(found, false, func(run *recordedRun) {
		run.result = sessiontest.ResultFail
		run.receipts[0].Invocations[0].Outcomes[0].Outcome = sessiontest.OutcomeFail
	})
	if report := buildAgreement(testid.Jest, measuredCommit, list, found); report.AgreeingPRs != 0 || len(report.Disagreeing) != 3 {
		t.Fatalf("jest failed only in the narrowed run: %d of %d agree", report.AgreeingPRs, report.ComparedPRs)
	}
}

// A failure the plan selected nothing for is a disagreement, and so is a
// runner that exits non-zero with every test passing.
func TestNMSV1011HiddenFailuresDisagree(t *testing.T) {
	list := fixtureList(3)
	found := inMemory(t, testid.Jest, list, 3, 0, nil)
	edit(found, true, func(run *recordedRun) { run.receipts[0].Invocations[0].Exit = 1 })
	report := buildAgreement(testid.Jest, measuredCommit, list, found)
	if report.AgreeingPRs != 0 || len(report.Disagreeing) != 3 {
		t.Fatalf("%d of %d agree", report.AgreeingPRs, report.ComparedPRs)
	}
	if text := encoded(t, report); !strings.Contains(text, `"noSelectionPullRequests":3`) || !strings.Contains(text, `"narrowedPullRequests":0`) {
		t.Fatalf("the empty selections are not counted: %s", text)
	}
}

// The declared full command is one unit and the plan selects test files, so
// there is no share to state.
func TestNMSV1010ShareNeedsTheSelectedUnitsInTheSuite(t *testing.T) {
	list := fixtureList(3)
	found := inMemory(t, testid.Jest, list, 3, 4, nil)
	edit(found, true, func(run *recordedRun) {
		run.manifest.Units = []sessiontest.Unit{{Adapter: sessiontest.AdapterDeclared, Slice: sessiontest.SliceWhole, Unit: "declared:typescript"}}
		run.receipts[0].Invocations = []sessiontest.Invocation{{Adapter: sessiontest.AdapterDeclared,
			Outcomes: []sessiontest.Outcome{{Unit: "declared:typescript", Slice: sessiontest.SliceWhole, Outcome: sessiontest.OutcomePass}}}}
	})
	report := buildReplayReport(testid.Jest, measuredCommit, list, found)
	if report.SelectionShareMedian != nil {
		t.Fatalf("median share %v", *report.SelectionShareMedian)
	}
	if text := encoded(t, report); !strings.Contains(text, `"selectionStatus":"NOT_MEASURED"`) || !strings.Contains(text, `"selectionNotMeasured":3`) {
		t.Fatalf("the missing share is not stated: %s", text)
	}
}

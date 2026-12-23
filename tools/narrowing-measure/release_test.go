// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Beamfall/corvint/internal/sessiontest"
	"github.com/Beamfall/corvint/internal/testid"
)

func TestNMSV1010ReplayReportsSelectionSizeOnly(t *testing.T) {
	list := fixtureList(5)
	found := inMemory(t, testid.Go, list, 3, 2, nil)
	delete(found.byHead, list.PullRequests[4].HeadSHA)
	report := buildReplayReport(testid.Go, measuredCommit, list, found)
	if report.MeasuredPullRequests != 4 || report.SelectionShareMedian == nil || *report.SelectionShareMedian != 0.2 {
		t.Fatalf("measured %d, median %v", report.MeasuredPullRequests, report.SelectionShareMedian)
	}
	if first := report.PullRequests[0]; first.SelectedUnits != 2 || first.SuiteUnits != 10 {
		t.Fatalf("first PR %+v", first)
	}
	if len(report.NotRunPullRequests) != 1 || report.NotRunPullRequests[0].Number != 5 {
		t.Fatalf("NOT_RUN %+v", report.NotRunPullRequests)
	}
	if report.OverSelection != costNotMeasured || !strings.Contains(report.Statement, "not miss evidence") {
		t.Fatalf("over-selection %q, statement %q", report.OverSelection, report.Statement)
	}
}

func TestNMSV1011OneDisagreement(t *testing.T) {
	list := fixtureList(122)
	found := inMemory(t, testid.Go, list, 122, 2, nil)
	delete(found.byHead, list.PullRequests[120].HeadSHA)
	delete(found.byHead, list.PullRequests[121].HeadSHA)
	runs := found.byHead[list.PullRequests[6].HeadSHA]
	for at := range runs {
		if runs[at].manifest.Scope == sessiontest.ScopeFull {
			runs[at].result = sessiontest.ResultFail
		}
	}
	report := buildAgreement(testid.Go, measuredCommit, list, found)
	if report.ComparedPRs != 120 || report.AgreeingPRs != 119 || len(report.Excluded) != 2 {
		t.Fatalf("%d of %d agree, %d excluded", report.AgreeingPRs, report.ComparedPRs, len(report.Excluded))
	}
	if len(report.Disagreeing) != 1 || report.Disagreeing[0].Number != 7 {
		t.Fatalf("disagreeing %+v", report.Disagreeing)
	}
	if w := report.AgreementWilson95; len(w) != 2 || !(w[0] < 119.0/120 && 119.0/120 < w[1]) {
		t.Fatalf("interval %v", w)
	}
}

const rcCommit = "dddddddddddddddddddddddddddddddddddddddd"

// releaseReports is one zero-miss report for each runner at commit; the named
// runners fail.
func releaseReports(commit string, failing ...string) map[string]runnerReport {
	reports := map[string]runnerReport{}
	for _, name := range allRunners {
		report := runnerReport{Profile: reportProfile, Runner: name, Commit: commit, BarSHA256: "bar", Status: statusPublishOnly, Reasons: []string{}, FaultProof: goodProof()}
		if slices.Contains(blocking, name) {
			report.Status = statusPass
		}
		if slices.Contains(failing, name) {
			report.Status, report.Reasons = statusFail, []string{reasonRateLow}
		}
		reports[name] = report
	}
	return reports
}

func releaseState(t *testing.T, report releaseReport, runner string) releaseRunner {
	t.Helper()
	for _, entry := range report.Runners {
		if entry.Runner == runner {
			return entry
		}
	}
	t.Fatalf("no entry for %s", runner)
	return releaseRunner{}
}

func TestNMSV1007ReleaseVerdict(t *testing.T) {
	missed := releaseReports(measuredCommit)
	report := missed[testid.RSpec]
	report.FaultProof.Status = "MISS"
	missed[testid.RSpec] = report
	reason := func(names ...string) map[string]string {
		reasons := map[string]string{}
		for _, name := range names {
			reasons[name] = "owner: ships with the full suite"
		}
		return reasons
	}
	four := []string{testid.Go, testid.Jest, testid.Pytest, testid.Minitest}
	for _, test := range []struct {
		name          string
		candidate, rc map[string]runnerReport
		reasons       map[string]string
		verdict       string
		selective     int
	}{
		{"all selective", releaseReports(measuredCommit), releaseReports(rcCommit), nil, releaseShip, 7},
		{"no RC yet", releaseReports(measuredCommit), nil, nil, releaseIncomplete, 7},
		{"three demoted", releaseReports(measuredCommit, four[:3]...), releaseReports(rcCommit, four[:3]...), reason(four[:3]...), releaseShip, 4},
		{"four demoted", releaseReports(measuredCommit, four...), releaseReports(rcCommit, four...), reason(four...), releaseSlip, 3},
		{"four demoted before the RC", releaseReports(measuredCommit, four...), nil, reason(four...), releaseSlip, 3},
		{"no owner reason", releaseReports(measuredCommit, testid.Go), releaseReports(rcCommit, testid.Go), nil, releaseIncomplete, 6},
		{"publish-only with a miss", missed, releaseReports(rcCommit), nil, releaseIncomplete, 6},
		{"regression", releaseReports(measuredCommit), releaseReports(rcCommit, testid.Jest), nil, releaseMiss, 6},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := buildRelease(test.candidate, test.rc, test.reasons)
			if err != nil {
				t.Fatal(err)
			}
			if got.Verdict != test.verdict || got.Selective != test.selective {
				t.Fatalf("%s with %d selective, want %s with %d", got.Verdict, got.Selective, test.verdict, test.selective)
			}
		})
	}
}

func TestNMSV1007RegressionIsNeverADemotion(t *testing.T) {
	candidate, rc := releaseReports(measuredCommit), releaseReports(rcCommit, testid.Jest)
	report, err := buildRelease(candidate, rc, nil)
	if err != nil {
		t.Fatal(err)
	}
	entry := releaseState(t, report, testid.Jest)
	if entry.State != runnerRegressed || !strings.Contains(entry.Reason, measuredCommit) || !strings.Contains(entry.Reason, rcCommit) {
		t.Fatalf("entry %+v", entry)
	}
	if _, err := buildRelease(candidate, rc, map[string]string{testid.Jest: "too slow"}); refusalCode(err) != "demotion-after-regression" {
		t.Fatalf("a regression was demoted: %v", err)
	}
	delete(rc, testid.Jest)
	if report, err = buildRelease(candidate, rc, nil); err != nil || report.Verdict != releaseIncomplete {
		t.Fatalf("a runner with no RC report gave %s, %v", report.Verdict, err)
	}
}

func TestNMSV1007ReleaseRefusesMixedInputs(t *testing.T) {
	mixed := releaseReports(measuredCommit)
	other := mixed[testid.Go]
	other.Commit = rcCommit
	mixed[testid.Go] = other
	if _, err := buildRelease(mixed, nil, nil); refusalCode(err) != "release-commit-mixed" {
		t.Fatalf("mixed commits: %v", err)
	}
	rebarred := releaseReports(rcCommit)
	for name, report := range rebarred {
		report.BarSHA256 = "other"
		rebarred[name] = report
	}
	if _, err := buildRelease(releaseReports(measuredCommit), rebarred, nil); refusalCode(err) != "release-bar-differs" {
		t.Fatalf("another bar: %v", err)
	}
	if _, err := buildRelease(releaseReports(measuredCommit), nil, map[string]string{"cypress": "x"}); refusalCode(err) != "demotion-invalid" {
		t.Fatalf("unknown runner: %v", err)
	}
}

func TestNMSV1007And010And011Commands(t *testing.T) {
	dir := t.TempDir()
	args := []string{"release", "--out", filepath.Join(dir, "release.json")}
	for name, report := range releaseReports(measuredCommit, testid.Go) {
		data, err := json.Marshal(report)
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(dir, name+".json"), data)
		args = append(args, "--candidate", filepath.Join(dir, name+".json"))
	}
	writeFile(t, filepath.Join(dir, "demotions.json"), []byte(`{"profile":"narrowing-demotions/0","reasons":{"go":"owner: full suite"}}`))
	if code, _, stderr := tool(append(args, "--demotions", filepath.Join(dir, "demotions.json"))...); code != 1 || !strings.Contains(stderr, "release NOT_RUN, 6 of 7") || !strings.Contains(stderr, "go DEMOTED owner: full suite") {
		t.Fatalf("release: exit %d %s", code, stderr)
	}
	if code, _, stderr := tool(append(args, "--candidate", filepath.Join(dir, "go.json"))...); code != 1 || !strings.Contains(stderr, "release-report-repeated") {
		t.Fatalf("repeated report: exit %d %s", code, stderr)
	}

	list := fixtureList(3)
	data, err := json.Marshal(list)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "list.json"), data)
	store := newEvidenceDir(t)
	for _, pull := range list.PullRequests {
		store.add(t, pair(fixtureRun(t, testid.Go, pull, sessiontest.ScopeFull, "full", suiteUnits(testid.Go))))
		store.add(t, pair(fixtureRun(t, testid.Go, pull, sessiontest.ScopeNarrowed, "", suiteUnits(testid.Go)[:1])))
	}
	for name, want := range map[string]string{"replay": `"selectionShareMedian": 0.1`, "agreement": `"agreeingPullRequests": 3`} {
		code, stdout, stderr := tool(name, "--list", filepath.Join(dir, "list.json"), "--runner", "go", "--commit", measuredCommit, "--evidence", store.store.Dir, "--manifests", store.manifests)
		if code != 0 || !strings.Contains(stdout, want) {
			t.Fatalf("%s: exit %d\n%s%s", name, code, stdout, stderr)
		}
	}
}

// TestReplayScriptRecordsEachRun drives replay.sh with a stub corvint and a
// stub heavy.sh.
func TestReplayScriptRecordsEachRun(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("replay.sh needs timeout and process groups, and runs on the Linux host")
	}
	dir := t.TempDir()
	git := func(at string, args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", at, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	script := func(name, body string) string {
		at := filepath.Join(dir, name)
		writeFile(t, at, []byte("#!/usr/bin/env bash\nset -eu\n"+body))
		if err := os.Chmod(at, 0o755); err != nil {
			t.Fatal(err)
		}
		return at
	}
	list := replayList{Profile: listProfile, Status: "OK"}
	clones := []string{}
	for _, name := range []string{"a", "b"} {
		clone := filepath.Join(dir, name)
		if err := os.MkdirAll(clone, 0o755); err != nil {
			t.Fatal(err)
		}
		if name == "b" {
			git(dir, "clone", "--quiet", clones[0], clone)
			clones = append(clones, clone)
			break
		}
		git(clone, "init", "--quiet")
		git(clone, "commit", "--quiet", "--allow-empty", "-m", "base")
		for n := 1; n <= 4; n++ {
			base := git(clone, "rev-parse", "HEAD")
			git(clone, "commit", "--quiet", "--allow-empty", "-m", "change")
			list.PullRequests = append(list.PullRequests, pullRequest{Number: n, BaseSHA: base, HeadSHA: git(clone, "rev-parse", "HEAD")})
		}
		clones = append(clones, clone)
	}
	data, err := json.Marshal(list)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "list.json"), data)
	heavy := script("heavy", `[ "$1" = --admit-only ]; shift; exec "$@"`+"\n")
	// The stub writes the manifest on the dry run and needs it on the real one.
	corvint := script("corvint", `[ "$1 $2 $4 $5" = "test --base --accept-stale-binary --manifest" ]
if [ "${7-}" = --dry-run ]; then echo "$(git rev-parse HEAD) ${CORVINT_SELECTION-plan}" >"$6"; exit 0; fi
[ -s "$6" ]
if [ -n "${STUB_PID-}" ]; then echo $$ >"$STUB_PID.new"; mv "$STUB_PID.new" "$STUB_PID"; exec sleep 300; fi
mkdir -p "$(git rev-parse --absolute-git-dir)/corvint/evidence"
echo SECRET-COUNT
exit "${STUB_EXIT:-1}"
`)
	replay := func(env string, args ...string) (int, string) {
		t.Helper()
		cmd := exec.Command("bash", append([]string{"replay.sh", "--corvint", corvint}, args...)...)
		cmd.Env = append(os.Environ(), "REPLAY_HEAVY="+heavy, env)
		out, err := cmd.CombinedOutput()
		if cmd.ProcessState == nil {
			t.Fatal(err)
		}
		return cmd.ProcessState.ExitCode(), string(out)
	}
	lines := func(at string) []string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(at, "timings.tsv"))
		if err != nil {
			t.Fatal(err)
		}
		return strings.Split(strings.TrimSpace(string(data)), "\n")
	}
	jobs := []string{"one," + clones[0] + "," + filepath.Join(dir, "list.json") + ",1/2", "two," + clones[1] + "," + filepath.Join(dir, "list.json") + ",2/2"}

	full := filepath.Join(dir, "out")
	// The second call resumes and repeats nothing.
	for range 2 {
		if code, out := replay("STUB_EXIT=1", append([]string{"--out", full}, jobs...)...); code != 0 {
			t.Fatalf("exit %d: %s", code, out)
		}
		if got := lines(full); len(got) != 8 {
			t.Fatalf("%d runs: %q", len(got), got)
		}
	}
	for at, name := range []string{"one/1", "two/2", "one/3", "two/4"} {
		for kind, selection := range map[string]string{"plan": "plan", "full": "full"} {
			data, err := os.ReadFile(filepath.Join(full, "manifests", name+"."+kind+".json"))
			if want := list.PullRequests[at].HeadSHA + " " + selection; err != nil || strings.TrimSpace(string(data)) != want {
				t.Fatalf("%s %s: %q, %v", name, kind, data, err)
			}
		}
	}

	// Stopping the script stops the run it started.
	pidFile := filepath.Join(dir, "pid")
	stopped := exec.Command("bash", "replay.sh", "--corvint", corvint, "--out", filepath.Join(dir, "stopped"), jobs[0])
	stopped.Env = append(os.Environ(), "REPLAY_HEAVY="+heavy, "STUB_PID="+pidFile)
	if err := stopped.Start(); err != nil {
		t.Fatal(err)
	}
	eventually := func(what string, done func() bool) {
		t.Helper()
		for range 200 {
			if done() {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		_ = stopped.Process.Kill()
		t.Fatal(what)
	}
	eventually("the run did not start", func() bool { _, err := os.Stat(pidFile); return err == nil })
	written, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(written)))
	if err != nil {
		t.Fatal(err)
	}
	run, err := os.FindProcess(pid)
	if err != nil {
		t.Fatal(err)
	}
	if err := stopped.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err := stopped.Wait(); err == nil {
		t.Fatal("a stopped replay passed")
	}
	eventually("the run outlived the script", func() bool { return run.Signal(syscall.Signal(0)) != nil })

	rehearsal := filepath.Join(dir, "rehearsal")
	code, out := replay("STUB_EXIT=3", append([]string{"--out", rehearsal, "--timings-only", "--sample", "2"}, jobs[0])...)
	if code != 1 || strings.Contains(out, "SECRET-COUNT") || !strings.Contains(out, "exit 3 (rehearsal)") {
		t.Fatalf("exit %d: %s", code, out)
	}
	if got := lines(rehearsal); len(got) != 2 {
		t.Fatalf("rehearsal runs: %q", got)
	}
	if left, _ := filepath.Glob(filepath.Join(rehearsal, "*", "one", "*")); len(left) != 0 {
		t.Fatalf("the rehearsal left %q", left)
	}
	if _, err := os.Stat(filepath.Join(clones[0], ".git", "corvint", "evidence")); !os.IsNotExist(err) {
		t.Fatalf("the rehearsal left an evidence store: %v", err)
	}
	if code, _ := replay("STUB_EXIT=0", "--out", full, "--sample", "2", jobs[0]); code != 2 {
		t.Fatalf("a sample outside a rehearsal: exit %d", code)
	}
	if code, _ := replay("STUB_EXIT=0", "--out", full, jobs[0], jobs[0]); code != 2 {
		t.Fatalf("a shared clone: exit %d", code)
	}
}

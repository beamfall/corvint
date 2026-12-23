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

	"github.com/Beamfall/corvint/internal/testid"
)

// scriptFixture drives replay.sh with a stub corvint and a stub heavy.sh.
type scriptFixture struct {
	dir            string
	corvint, heavy string
	listFile       string
	list           replayList
	// clones are three clones of one repository with four PRs.
	clones []string
}

func (f *scriptFixture) git(t *testing.T, at string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", at, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (f *scriptFixture) script(t *testing.T, name, body string) string {
	t.Helper()
	at := writeFile(t, filepath.Join(f.dir, name), []byte("#!/usr/bin/env bash\nset -eu\n"+body))
	if err := os.Chmod(at, 0o755); err != nil {
		t.Fatal(err)
	}
	return at
}

func newScriptFixture(t *testing.T) *scriptFixture {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("replay.sh needs timeout, flock and process groups, and runs on the Linux host")
	}
	f := &scriptFixture{dir: t.TempDir(), list: replayList{Profile: listProfile, Mode: modeWindow, Status: "OK"}}
	for _, name := range []string{"a", "b", "c"} {
		f.clones = append(f.clones, filepath.Join(f.dir, name))
	}
	if err := os.MkdirAll(f.clones[0], 0o755); err != nil {
		t.Fatal(err)
	}
	f.git(t, f.clones[0], "init", "--quiet")
	writeFile(t, filepath.Join(f.clones[0], "tracked"), []byte("base\n"))
	f.git(t, f.clones[0], "add", "tracked")
	f.git(t, f.clones[0], "commit", "--quiet", "-m", "base")
	for n := 1; n <= 4; n++ {
		base := f.git(t, f.clones[0], "rev-parse", "HEAD")
		f.git(t, f.clones[0], "commit", "--quiet", "--allow-empty", "-m", "change")
		f.list.PullRequests = append(f.list.PullRequests, pullRequest{Number: n, BaseSHA: base, HeadSHA: f.git(t, f.clones[0], "rev-parse", "HEAD")})
	}
	for _, clone := range f.clones[1:] {
		f.git(t, f.dir, "clone", "--quiet", f.clones[0], clone)
	}
	data, err := json.Marshal(f.list)
	if err != nil {
		t.Fatal(err)
	}
	f.listFile = writeFile(t, filepath.Join(f.dir, "list.json"), data)
	f.heavy = f.script(t, "heavy", `[ "$1" = --admit-only ]; shift; exec "$@"`+"\n")
	// The stub writes the manifest on the dry run and needs it on the real
	// one, which leaves a file in the clone as a build does.
	f.corvint = f.script(t, "corvint", `if [ "$1" = --version ]; then
  printf '{"commit":"%s","commitState":"%s"}\n' "${STUB_COMMIT:-`+measuredCommit+`}" "${STUB_STATE:-clean}"; exit 0
fi
if [ "$1 $2 $3" = "inventory refresh --runner" ]; then
  [ -z "${CORVINT_SELECTION-}" ]
  if [ "${STUB_LIST:-0}" != 2 ]; then mkdir -p .corvint; echo "$4 $(git rev-parse HEAD)" >.corvint/test-inventory.json; fi
  exit "${STUB_LIST:-0}"
fi
[ "$1 $2 $4 $5" = "test --base --accept-stale-binary --manifest" ]
if [ "${7-}" = --dry-run ]; then echo "$(git rev-parse HEAD) ${CORVINT_SELECTION-plan}" >"$6"; exit 0; fi
[ -s "$6" ]
echo built >built
if [ -n "${STUB_REPORT-}" ] && [ "${CORVINT_SELECTION-}" = full ]; then mkdir -p out; echo "$STUB_REPORT" >out/report; fi
# A changed source file ends a real run as incomplete.
if git status --porcelain --untracked-files=all | grep -q out/report; then echo source drift; exit 3; fi
if [ -n "${STUB_PID-}" ]; then echo $$ >"$STUB_PID.new"; mv "$STUB_PID.new" "$STUB_PID"; exec sleep 300; fi
mkdir -p "$(git rev-parse --absolute-git-dir)/corvint/evidence"
echo receipt >"$(git rev-parse --absolute-git-dir)/corvint/test-run.json"
echo SECRET-COUNT
exit "${STUB_EXIT:-1}"
`)
	return f
}

func (f *scriptFixture) command(env []string, args ...string) *exec.Cmd {
	cmd := exec.Command("bash", append([]string{"replay.sh", "--corvint", f.corvint}, args...)...)
	cmd.Env = append(append(os.Environ(), "REPLAY_HEAVY="+f.heavy), env...)
	return cmd
}

func (f *scriptFixture) replay(t *testing.T, env string, args ...string) (int, string) {
	t.Helper()
	cmd := f.command([]string{env}, args...)
	out, err := cmd.CombinedOutput()
	if cmd.ProcessState == nil {
		t.Fatal(err)
	}
	return cmd.ProcessState.ExitCode(), string(out)
}

// job is the JOB argument for one clone.
func (f *scriptFixture) job(name string, clone int, part string) string {
	return strings.TrimSuffix(name+","+f.clones[clone]+","+f.listFile+","+part, ",")
}

func timingLines(t *testing.T, out string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(out, "timings.tsv"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func (f *scriptFixture) store(clone int) string {
	return filepath.Join(f.clones[clone], ".git", "corvint", "evidence")
}

// receipt is the file corvint test writes its last receipt to.
func (f *scriptFixture) receipt(clone int) string {
	return filepath.Join(filepath.Dir(f.store(clone)), "test-run.json")
}

func eventually(t *testing.T, what string, done func() bool) {
	t.Helper()
	for range 200 {
		if done() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal(what)
}

// start runs replay.sh until its first run is under way, and returns the run.
func (f *scriptFixture) start(t *testing.T, args ...string) (script *exec.Cmd, run *os.Process) {
	t.Helper()
	pidFile := filepath.Join(t.TempDir(), "pid")
	script = f.command([]string{"STUB_PID=" + pidFile}, args...)
	if err := script.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = script.Process.Signal(syscall.SIGTERM)
		_ = script.Wait()
	})
	eventually(t, "the run did not start", func() bool { _, err := os.Stat(pidFile); return err == nil })
	written, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(written)))
	if err != nil {
		t.Fatal(err)
	}
	if run, err = os.FindProcess(pid); err != nil {
		t.Fatal(err)
	}
	return script, run
}

func TestReplayScriptRecordsEachRun(t *testing.T) {
	f := newScriptFixture(t)
	jobs := []string{f.job("one", 0, "1/2"), f.job("two", 1, "2/2")}
	full := filepath.Join(f.dir, "out")
	// The second call resumes and repeats nothing.
	for range 2 {
		if code, out := f.replay(t, "STUB_EXIT=1", append([]string{"--out", full}, jobs...)...); code != 0 {
			t.Fatalf("exit %d: %s", code, out)
		}
		if got := timingLines(t, full); len(got) != 8 {
			t.Fatalf("%d runs: %q", len(got), got)
		}
	}
	for at, name := range []string{"one/1", "two/2", "one/3", "two/4"} {
		for kind, selection := range map[string]string{"plan": "plan", "full": "full"} {
			data, err := os.ReadFile(filepath.Join(full, "manifests", name+"."+kind+".json"))
			if want := f.list.PullRequests[at].HeadSHA + " " + selection; err != nil || strings.TrimSpace(string(data)) != want {
				t.Fatalf("%s %s: %q, %v", name, kind, data, err)
			}
		}
	}

	rehearsal := filepath.Join(f.dir, "rehearsal")
	code, out := f.replay(t, "STUB_EXIT=3", "--out", rehearsal, "--timings-only", "--sample", "2", f.job("one", 2, "1/2"))
	if code != 1 || strings.Contains(out, "SECRET-COUNT") || !strings.Contains(out, "exit 3 (rehearsal)") {
		t.Fatalf("exit %d: %s", code, out)
	}
	if got := timingLines(t, rehearsal); len(got) != 2 {
		t.Fatalf("rehearsal runs: %q", got)
	}
	if left, _ := filepath.Glob(filepath.Join(rehearsal, "*", "one", "*")); len(left) != 0 {
		t.Fatalf("the rehearsal left %q", left)
	}
	if _, err := os.Stat(f.store(2)); !os.IsNotExist(err) {
		t.Fatalf("the rehearsal left an evidence store: %v", err)
	}
	if _, err := os.Stat(f.receipt(2)); !os.IsNotExist(err) {
		t.Fatalf("the rehearsal left its last receipt: %v", err)
	}
	if code, _ := f.replay(t, "STUB_EXIT=0", "--out", full, "--sample", "2", jobs[0]); code != 2 {
		t.Fatalf("a sample outside a rehearsal: exit %d", code)
	}
	if code, _ := f.replay(t, "STUB_EXIT=0", "--out", full, jobs[0], f.job("three", 0, "")); code != 2 {
		t.Fatalf("a shared clone: exit %d", code)
	}
}

// Stopping the script stops the run it started and leaves the clone clean.
func TestReplayScriptStopsItsRuns(t *testing.T) {
	for signal, want := range map[syscall.Signal]int{syscall.SIGTERM: 143, syscall.SIGHUP: 129} {
		t.Run(signal.String(), func(t *testing.T) {
			f := newScriptFixture(t)
			script, run := f.start(t, "--out", filepath.Join(f.dir, "stopped"), f.job("one", 0, ""))
			if err := script.Process.Signal(signal); err != nil {
				t.Fatal(err)
			}
			_ = script.Wait()
			if code := script.ProcessState.ExitCode(); code != want {
				t.Fatalf("a replay stopped by %s: exit %d, want %d", signal, code, want)
			}
			eventually(t, "the run outlived the script", func() bool { return run.Signal(syscall.Signal(0)) != nil })
			if left := f.git(t, f.clones[0], "status", "--porcelain", "--ignored"); left != "" {
				t.Fatalf("the clone was left with %s", left)
			}
		})
	}
}

func TestReplayScriptKeepsRealEvidence(t *testing.T) {
	f := newScriptFixture(t)
	kept := writeFile(t, filepath.Join(f.store(0), "receipt"), []byte("real"))
	code, out := f.replay(t, "STUB_EXIT=0", "--out", filepath.Join(f.dir, "rehearsal"), "--timings-only", f.job("one", 0, ""))
	if _, err := os.Stat(kept); err != nil {
		t.Fatalf("a rehearsal deleted the evidence of an earlier run: %v", err)
	}
	if code != 2 || !strings.Contains(out, f.store(0)) {
		t.Fatalf("exit %d: %s", code, out)
	}
	// So is the last receipt, without a store beside it.
	last := writeFile(t, f.receipt(1), []byte("real"))
	code, out = f.replay(t, "STUB_EXIT=0", "--out", filepath.Join(f.dir, "second"), "--timings-only", f.job("one", 1, ""))
	if data, err := os.ReadFile(last); err != nil || string(data) != "real" || code != 2 || !strings.Contains(out, last) {
		t.Fatalf("a rehearsal over an earlier receipt: exit %d, %q, %v: %s", code, data, err, out)
	}
	if err := os.Remove(last); err != nil {
		t.Fatal(err)
	}
	// The logs of a real pass are evidence too.
	real := filepath.Join(f.dir, "real")
	if code, out := f.replay(t, "STUB_EXIT=0", "--out", real, f.job("one", 1, "")); code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	code, out = f.replay(t, "STUB_EXIT=0", "--out", real, "--timings-only", f.job("one", 2, ""))
	if logs, _ := filepath.Glob(filepath.Join(real, "logs", "one", "*.log")); code != 2 || len(logs) != 8 {
		t.Fatalf("a rehearsal over a real pass: exit %d, %d logs left: %s", code, len(logs), out)
	}
}

func TestReplayScriptRefusesACloneWithWork(t *testing.T) {
	for name, change := range map[string]string{"untracked": "notes", "modified": "tracked"} {
		t.Run(name, func(t *testing.T) {
			f := newScriptFixture(t)
			work := writeFile(t, filepath.Join(f.clones[0], change), []byte("work\n"))
			code, out := f.replay(t, "STUB_EXIT=0", "--out", filepath.Join(f.dir, "out"), f.job("two", 1, ""), f.job("one", 0, ""))
			if data, err := os.ReadFile(work); err != nil || string(data) != "work\n" {
				t.Fatalf("the work was lost: %q, %v", data, err)
			}
			if code != 2 || !strings.Contains(out, change) || len(timingLines(t, filepath.Join(f.dir, "out"))) != 0 {
				t.Fatalf("exit %d: %s", code, out)
			}
		})
	}
}

func TestReplayScriptNamesAreUniqueAndLiteral(t *testing.T) {
	f := newScriptFixture(t)
	out := filepath.Join(f.dir, "out")
	for _, jobs := range [][]string{{f.job("one", 0, "1/2"), f.job("one", 1, "2/2")}, {f.job("..", 0, "")}} {
		if code, printed := f.replay(t, "STUB_EXIT=0", append([]string{"--out", out}, jobs...)...); code != 2 || len(timingLines(t, out)) != 0 {
			t.Fatalf("%q: exit %d: %s", jobs, code, printed)
		}
	}
	// a.b read as a pattern matches the lines of axb.
	for at, name := range []string{"axb", "a.b"} {
		if code, printed := f.replay(t, "STUB_EXIT=0", "--out", out, "--timings-only", f.job(name, at, "")); code != 0 {
			t.Fatalf("%s: exit %d: %s", name, code, printed)
		}
		if got := timingLines(t, out); len(got) != 8*(at+1) {
			t.Fatalf("%d runs after %s", len(got), name)
		}
	}
}

func TestReplayScriptLocksItsNameAndClone(t *testing.T) {
	f := newScriptFixture(t)
	out := filepath.Join(f.dir, "out")
	f.start(t, "--out", out, f.job("one", 0, ""))
	for what, args := range map[string][]string{
		"the same NAME":  {"--out", out, f.job("one", 1, "")},
		"the same clone": {"--out", filepath.Join(f.dir, "other"), f.job("two", 0, "")},
	} {
		if code, printed := f.replay(t, "STUB_EXIT=0", args...); code != 2 || !strings.Contains(printed, "another replay.sh") {
			t.Fatalf("%s: exit %d: %s", what, code, printed)
		}
	}
}

func TestReplayScriptResumesOnlyTheSameBuild(t *testing.T) {
	f := newScriptFixture(t)
	out := filepath.Join(f.dir, "out")
	job := f.job("one", 0, "")
	if code, printed := f.replay(t, "STUB_EXIT=0", "--out", out, "--limit", "1", job); code != 0 {
		t.Fatalf("exit %d: %s", code, printed)
	}
	if code, printed := f.replay(t, "STUB_COMMIT="+rcCommit, "--out", out, job); code != 2 || !strings.Contains(printed, measuredCommit) || !strings.Contains(printed, rcCommit) {
		t.Fatalf("another build: exit %d: %s", code, printed)
	}
	if got := timingLines(t, out); len(got) != 2 {
		t.Fatalf("another build added runs: %q", got)
	}
	if err := os.Remove(filepath.Join(out, "corvint-commit")); err != nil {
		t.Fatal(err)
	}
	if code, printed := f.replay(t, "STUB_EXIT=0", "--out", out, job); code != 2 {
		t.Fatalf("results of an unnamed build: exit %d: %s", code, printed)
	}
	if code, printed := f.replay(t, "STUB_STATE=dirty", "--out", filepath.Join(f.dir, "dirty"), job); code != 2 {
		t.Fatalf("a dirty build: exit %d: %s", code, printed)
	}
}

func TestReplayScriptRunsEveryPRWhenARunReadsItsInput(t *testing.T) {
	f := newScriptFixture(t)
	f.heavy = f.script(t, "reader", `cat >/dev/null; [ "$1" = --admit-only ]; shift; exec "$@"`+"\n")
	out := filepath.Join(f.dir, "out")
	if code, printed := f.replay(t, "STUB_EXIT=0", "--out", out, f.job("one", 0, "")); code != 0 || len(timingLines(t, out)) != 8 {
		t.Fatalf("exit %d, %d runs: %s", code, len(timingLines(t, out)), printed)
	}
}

// A run that never started must not be recorded with the times and manifest an
// earlier attempt left.
func TestReplayScriptDropsStaleFilesOfAnEarlierAttempt(t *testing.T) {
	f := newScriptFixture(t)
	f.heavy = f.script(t, "refuses", "exit 0\n")
	out := filepath.Join(f.dir, "out")
	for _, kind := range []string{"plan", "full"} {
		writeFile(t, filepath.Join(out, "logs", "one", "1."+kind+".time"), []byte("1.0\t0\n"))
		writeFile(t, filepath.Join(out, "logs", "one", "1."+kind+".manifest"), []byte("stale\n"))
	}
	code, printed := f.replay(t, "STUB_EXIT=0", "--out", out, "--limit", "1", f.job("one", 0, ""))
	if code != 1 || len(timingLines(t, out)) != 0 {
		t.Fatalf("exit %d, runs %q: %s", code, timingLines(t, out), printed)
	}
}

func TestReplayScriptRefusesAnUnusableList(t *testing.T) {
	f := newScriptFixture(t)
	for name, change := range map[string]func(*replayList){
		"repeated":  func(l *replayList) { l.PullRequests = append(l.PullRequests, l.PullRequests[0]) },
		"one head":  func(l *replayList) { l.PullRequests[1].HeadSHA = l.PullRequests[0].HeadSHA },
		"hand-made": func(l *replayList) { l.Mode = "hand-made" },
		"INVALID":   func(l *replayList) { l.Status = statusInvalid },
	} {
		list := f.list
		list.PullRequests = slices.Clone(list.PullRequests)
		change(&list)
		f.listFile = writeJSON(t, filepath.Join(f.dir, name+".json"), list)
		out := filepath.Join(f.dir, name)
		if code, printed := f.replay(t, "STUB_EXIT=0", "--out", out, f.job("one", 0, "")); code != 2 || len(timingLines(t, out)) != 0 {
			t.Fatalf("%s: exit %d: %s", name, code, printed)
		}
	}
}

// A NAME resumes by PR number, so another list under it would run nothing for
// the PRs it shares and mix the rest.
func TestReplayScriptResumesOnlyTheSameList(t *testing.T) {
	for _, flags := range [][]string{nil, {"--timings-only"}} {
		f := newScriptFixture(t)
		out := filepath.Join(f.dir, "out")
		replay := func(list string, extra ...string) (int, string) {
			f.listFile = list
			return f.replay(t, "STUB_EXIT=0", append(append(append([]string{"--out", out}, flags...), extra...), f.job("one", 0, ""))...)
		}
		first := f.listFile
		if code, printed := replay(first, "--limit", "1"); code != 0 {
			t.Fatalf("exit %d: %s", code, printed)
		}
		list := f.list
		list.PullRequests = f.list.PullRequests[:1]
		other := writeJSON(t, filepath.Join(f.dir, "other.json"), list)
		if code, printed := replay(other); code != 2 || !strings.Contains(printed, "one") || !strings.Contains(printed, "another list") {
			t.Fatalf("another list: exit %d: %s", code, printed)
		}
		if got := timingLines(t, out); len(got) != 2 {
			t.Fatalf("another list added runs: %q", got)
		}
		// The refusal records nothing: the first list still resumes.
		if code, printed := replay(first); code != 0 || len(timingLines(t, out)) != 8 {
			t.Fatalf("the same list: exit %d, %d runs: %s", code, len(timingLines(t, out)), printed)
		}
		if err := os.Remove(filepath.Join(out, ".one.list")); err != nil {
			t.Fatal(err)
		}
		if code, printed := replay(first); code != 2 || !strings.Contains(printed, "no list") {
			t.Fatalf("results of an unnamed list: exit %d: %s", code, printed)
		}
	}
}

// commandReportBar is a bar file whose Vitest entry takes its baseline from out/report.
func (f *scriptFixture) commandReportBar(t *testing.T) string {
	t.Helper()
	data, err := json.Marshal(barFile{Profile: barProfile, Status: statusProposed, Runners: []barRunner{
		{Runner: testid.Go, BaselineForm: formTestDurations},
		{Runner: testid.Vitest, BaselineForm: formCommandReport, Report: &reportPin{Path: "out/report", Format: "vitest-json"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return writeFile(t, filepath.Join(f.dir, "bar.json"), data)
}

func TestReplayScriptKeepsTheCommandReport(t *testing.T) {
	for _, test := range []struct {
		name, state, report string
		env                 []string
		tracked             bool
		code                int
		inventory           bool
	}{
		{name: "recorded", state: reportRecorded, report: "new\n", env: []string{"STUB_REPORT=new"}, inventory: true},
		{name: "a lister that failed", state: reportRecorded, report: "new\n", env: []string{"STUB_REPORT=new", "STUB_LIST=1"}, inventory: true},
		{name: "a refused suite list", state: reportRecorded, report: "new\n", env: []string{"STUB_REPORT=new", "STUB_LIST=2"}, code: 1},
		{name: "no report", state: reportAbsent, inventory: true, code: 1},
		{name: "a report that existed", state: reportPreexisting, env: []string{"STUB_REPORT=old"}, tracked: true, inventory: true, code: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newScriptFixture(t)
			if test.tracked {
				writeFile(t, filepath.Join(f.clones[0], "out", "report"), []byte("old\n"))
				f.git(t, f.clones[0], "add", "out/report")
				f.git(t, f.clones[0], "commit", "--quiet", "-m", "report")
				pull := pullRequest{Number: 1, BaseSHA: f.list.PullRequests[3].HeadSHA, HeadSHA: f.git(t, f.clones[0], "rev-parse", "HEAD")}
				data, err := json.Marshal(replayList{Profile: listProfile, Mode: modeWindow, Status: "OK", PullRequests: []pullRequest{pull}})
				if err != nil {
					t.Fatal(err)
				}
				writeFile(t, f.listFile, data)
			}
			out := filepath.Join(f.dir, "evidence")
			cmd := f.command(test.env, "--out", out, "--limit", "1", "--bar", f.commandReportBar(t), "--runner", testid.Vitest, f.job("one", 0, ""))
			output, _ := cmd.CombinedOutput()
			if code := cmd.ProcessState.ExitCode(); code != test.code {
				t.Fatalf("exit %d, want %d: %s", code, test.code, output)
			}
			manifests, err := filepath.Glob(filepath.Join(out, "manifests", "one", "*.full.json"))
			if err != nil || len(manifests) != 1 {
				t.Fatalf("manifests %q, %v", manifests, err)
			}
			manifest, err := os.ReadFile(manifests[0])
			if err != nil {
				t.Fatal(err)
			}
			head, _, _ := strings.Cut(string(manifest), " ")
			dir := strings.TrimSuffix(manifests[0], ".json") + ".report"
			data, err := os.ReadFile(filepath.Join(dir, "run.json"))
			if err != nil {
				t.Fatal(err)
			}
			var run reportRun
			if err := json.Unmarshal(data, &run); err != nil {
				t.Fatal(err)
			}
			root, err := filepath.EvalSymlinks(f.clones[0])
			if err != nil {
				t.Fatal(err)
			}
			want := reportRun{Profile: reportRunProfile, Runner: testid.Vitest, Report: reportPin{Path: "out/report", Format: "vitest-json"}, HeadSHA: head,
				Root: root, ManifestSHA256: digest(manifest), State: test.state}
			if test.report != "" {
				want.ReportSHA256 = digest([]byte(test.report))
			}
			if test.inventory {
				want.InventorySHA256 = digest([]byte(testid.Vitest + " " + head + "\n"))
			}
			if run != want {
				t.Fatalf("record %+v, want %+v", run, want)
			}
			if kept, _ := os.ReadFile(filepath.Join(dir, "report")); string(kept) != test.report {
				t.Fatalf("report %q, want %q", kept, test.report)
			}
			if _, err := os.Stat(strings.TrimSuffix(dir, ".full.report") + ".plan.report"); !os.IsNotExist(err) {
				t.Fatalf("the plan run has a report: %v", err)
			}
		})
	}
}

// A run that failed for another reason than a test gives no evidence at all.
func TestReplayScriptKeepsNoReportOfABrokenRun(t *testing.T) {
	f := newScriptFixture(t)
	out := filepath.Join(f.dir, "evidence")
	cmd := f.command([]string{"STUB_REPORT=new", "STUB_EXIT=3"}, "--out", out, "--limit", "1", "--bar", f.commandReportBar(t), "--runner", testid.Vitest, f.job("one", 0, ""))
	output, _ := cmd.CombinedOutput()
	left, err := os.ReadDir(filepath.Join(out, "manifests", "one"))
	if cmd.ProcessState.ExitCode() != 1 || err != nil || len(left) != 0 {
		t.Fatalf("exit %d, left %v, %v: %s", cmd.ProcessState.ExitCode(), left, err, output)
	}
}

func TestReplayScriptRefusesAnUnusableBar(t *testing.T) {
	f := newScriptFixture(t)
	bar := f.commandReportBar(t)
	noForm := writeFile(t, filepath.Join(f.dir, "old.json"), []byte(`{"runners":[{"runner":"vitest"}]}`))
	for name, args := range map[string][]string{
		"no runner":            {"--bar", bar},
		"no bar":               {"--runner", testid.Vitest},
		"a rehearsal":          {"--bar", bar, "--runner", testid.Vitest, "--timings-only"},
		"an unknown runner":    {"--bar", bar, "--runner", testid.Jest},
		"a bar without a form": {"--bar", noForm, "--runner", testid.Vitest},
		"a bar that is absent": {"--bar", bar + ".gone", "--runner", testid.Vitest},
	} {
		out := filepath.Join(t.TempDir(), "evidence")
		if code, output := f.replay(t, "STUB_REPORT=new", append(append([]string{"--out", out}, args...), f.job("one", 0, ""))...); code != 2 {
			t.Errorf("%s: exit %d: %s", name, code, output)
		}
		if lines := timingLines(t, out); len(lines) != 0 {
			t.Errorf("%s: ran %q", name, lines)
		}
	}
}

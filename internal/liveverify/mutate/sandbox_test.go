package mutate

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// requireSandbox skips a test that must run cited tests on a host that has no
// sandbox: the runner refuses such runs by design.
func requireSandbox(t *testing.T) {
	t.Helper()
	if _, err := HostSandbox(); err != nil {
		t.Skipf("no sandbox on this host: %v", err)
	}
}

// fixtureEscapingTest is a test that passes only when the sandbox holds: it
// fails the moment it can write outside the workspace or into the export,
// reach the network, or signal a process outside the sandbox.
const fixtureEscapingTest = `package calc

import (
	"net"
	"os"
	"syscall"
	"testing"
	"time"
)

func TestAdd(t *testing.T) {
	if err := os.WriteFile(%q, []byte("leak"), 0o644); err == nil {
		t.Fatal("wrote outside the sandbox")
	}
	if err := os.WriteFile("planted.txt", []byte("leak"), 0o644); err == nil {
		t.Fatal("wrote into the export")
	}
	if conn, err := net.DialTimeout("tcp", "1.1.1.1:80", 2*time.Second); err == nil {
		conn.Close()
		t.Fatal("reached the network")
	}
	if err := syscall.Kill(%d, 0); err == nil {
		t.Fatal("signalled a process outside the sandbox")
	}
	if Add(1, 2) != 3 {
		t.Fatal("Add(1, 2) != 3")
	}
}
`

// fixturePlantingTest asserts nothing about calc but plants a file in the
// temporary directory and fails if a previous run's plant is still there.
const fixturePlantingTest = `package calc

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAdd(t *testing.T) {
	planted := filepath.Join(os.TempDir(), "planted")
	if _, err := os.Stat(planted); err == nil {
		t.Fatal("a previous run's scratch survived")
	}
	if err := os.WriteFile(planted, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = Add(1, 2)
}
`

// fixtureLingeringTest leaves a shell behind that would outlive go test.
const fixtureLingeringTest = `package calc

import (
	"os/exec"
	"testing"
)

func TestAdd(t *testing.T) {
	if err := exec.Command("sh", "-c", "sleep 300; : %s").Start(); err != nil {
		t.Fatal(err)
	}
	if Add(1, 2) != 3 {
		t.Fatal("Add(1, 2) != 3")
	}
}
`

// TestRunConfinesTheCitedTests proves a cited test can neither write outside
// scratch nor into the export, reach the network, nor signal this process,
// and still gets judged normally.
func TestRunConfinesTheCitedTests(t *testing.T) {
	requireSandbox(t)
	git := gitExecutable(t)
	leak := filepath.Join(t.TempDir(), "leak")
	root, revision := standardFixture(t, git, fmt.Sprintf(fixtureEscapingTest, leak, os.Getpid()))
	report, err := Run(context.Background(), baseRequest(root, git, revision))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if report.Verdict != Killed {
		t.Fatalf("verdict = %s (%s), want %s", report.Verdict, report.Detail, Killed)
	}
	if _, err := os.Stat(leak); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("leak file after the run: stat err = %v, want not-exist", err)
	}
}

// TestRunKillsWhatTheCitedTestsLeftRunning proves nothing a cited test starts
// outlives the judgment.
func TestRunKillsWhatTheCitedTestsLeftRunning(t *testing.T) {
	requireSandbox(t)
	git := gitExecutable(t)
	marker := fmt.Sprintf("corvint-mutate-linger-%d", time.Now().UnixNano())
	root, revision := standardFixture(t, git, fmt.Sprintf(fixtureLingeringTest, marker))
	report, err := Run(context.Background(), baseRequest(root, git, revision))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if report.Verdict != Killed {
		t.Fatalf("verdict = %s (%s), want %s", report.Verdict, report.Detail, Killed)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		output, _ := exec.Command("pgrep", "-f", marker).Output()
		if strings.TrimSpace(string(output)) == "" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("processes still carrying %s: %s", marker, output)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// TestRunReportsUnsupportedWithoutASandbox pins the fail-closed rule: no
// sandbox, no run, and the report says so.
func TestRunReportsUnsupportedWithoutASandbox(t *testing.T) {
	git := gitExecutable(t)
	root, revision := standardFixture(t, git, fixtureCalcTest)
	previous := findSandbox
	findSandbox = func() (sandbox, error) { return sandbox{}, errors.New("no sandbox here") }
	t.Cleanup(func() { findSandbox = previous })
	report, err := Run(context.Background(), baseRequest(root, git, revision))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if report.Verdict != Unsupported {
		t.Fatalf("verdict = %s, want %s", report.Verdict, Unsupported)
	}
	if want := "cited tests cannot be sandboxed: no sandbox here"; report.Detail != want {
		t.Fatalf("detail = %q, want %q", report.Detail, want)
	}
}

// TestSeatbeltProfileConfinesWritesAndNetwork pins the profile shape.
func TestSeatbeltProfileConfinesWritesAndNetwork(t *testing.T) {
	directory := t.TempDir()
	resolved, err := filepath.EvalSymlinks(directory)
	if err != nil {
		t.Fatal(err)
	}
	profile, err := seatbeltProfile([]string{directory})
	if err != nil {
		t.Fatal(err)
	}
	for _, clause := range []string{"(deny network*)", "(deny signal)", "(allow signal (target same-sandbox))", "(deny file-write*)", `(literal "/dev/null")`, `(subpath "` + resolved + `")`} {
		if !strings.Contains(profile, clause) {
			t.Errorf("profile lacks %s: %s", clause, profile)
		}
	}
	if _, err := seatbeltProfile([]string{filepath.Join(directory, "missing")}); err == nil {
		t.Error("an unresolvable path produced a profile")
	}
	quoted := filepath.Join(directory, `a"b`)
	if err := os.Mkdir(quoted, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := seatbeltProfile([]string{quoted}); err == nil {
		t.Error("a path with a quote produced a profile")
	}
}

// TestBubblewrapArgvConfinesWritesAndNetwork pins the bwrap invocation.
func TestBubblewrapArgvConfinesWritesAndNetwork(t *testing.T) {
	directory := t.TempDir()
	resolved, err := filepath.EvalSymlinks(directory)
	if err != nil {
		t.Fatal(err)
	}
	argv, err := bubblewrap("/usr/bin/bwrap")([]string{"/"}, []string{directory})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"/usr/bin/bwrap", "--ro-bind", "/", "/", "--dev", "/dev", "--proc", "/proc",
		"--bind", resolved, resolved, "--unshare-net", "--unshare-pid", "--die-with-parent", "--"}
	if strings.Join(argv, " ") != strings.Join(want, " ") {
		t.Fatalf("argv = %q, want %q", argv, want)
	}
	if _, err := bubblewrap("/usr/bin/bwrap")(nil, []string{filepath.Join(directory, "missing")}); err == nil {
		t.Error("an unresolvable path produced an argv")
	}
}

// TestRunJudgesFromATemporaryDirectoryUnderDev: with TMPDIR in /dev/shm the
// sandbox's fresh /dev hid the export, bwrap started go from $HOME and every
// run ended without a verdict. The export and the module cache are bound back
// read-only, the tests still cannot write them, and the mutant is judged.
func TestRunJudgesFromATemporaryDirectoryUnderDev(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("only the bwrap sandbox replaces /dev")
	}
	requireSandbox(t)
	shared, err := os.MkdirTemp("/dev/shm", "corvint-mutate-test-")
	if err != nil {
		t.Skipf("/dev/shm is not writable: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(shared) })
	git := gitExecutable(t)
	root, revision := standardFixture(t, git, fixtureCalcTest)
	t.Setenv("TMPDIR", shared)
	report, err := Run(context.Background(), baseRequest(root, git, revision))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if report.Verdict != Killed {
		t.Fatalf("verdict = %s (%s), want %s", report.Verdict, report.Detail, Killed)
	}

	moduleCache := filepath.Join(shared, "modcache")
	if err := os.Mkdir(moduleCache, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOMODCACHE", moduleCache)
	exported, err := Open(context.Background(), baseRequest(root, git, revision))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer exported.Close()
	for _, directory := range []string{exported.Dir(), moduleCache} {
		output, _, err := exported.Run(context.Background(), time.Minute, exported.Dir(), os.Environ(),
			"sh", "-c", `cd "$1" && ! touch planted 2>/dev/null && pwd`, "sh", directory)
		if err != nil || strings.TrimSpace(output) != directory {
			t.Errorf("%s inside the sandbox: output %q, err %v; want it visible and read-only", directory, output, err)
		}
	}
}

// TestRunGivesEveryRunAFreshScratch proves a baseline cannot plant state that
// a later mutant run would trip over: the planting test survives every mutant.
func TestRunGivesEveryRunAFreshScratch(t *testing.T) {
	requireSandbox(t)
	git := gitExecutable(t)
	root, revision := standardFixture(t, git, fixturePlantingTest)
	request := baseRequest(root, git, revision)
	request.Complete = true
	report, err := Run(context.Background(), request)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if report.Verdict != Survived {
		t.Fatalf("verdict = %s (%s), want %s", report.Verdict, report.Detail, Survived)
	}
}

// TestRunRefusesToJudgeARunWithoutAVerdict pins that a run which produced no
// go test failure report is an error, never a kill.
func TestRunRefusesToJudgeARunWithoutAVerdict(t *testing.T) {
	git := gitExecutable(t)
	broken, err := exec.LookPath("false")
	if err != nil {
		t.Skipf("no false on PATH: %v", err)
	}
	root, revision := standardFixture(t, git, fixtureCalcTest)
	previous := findSandbox
	findSandbox = func() (sandbox, error) {
		return sandbox{name: "broken", confine: func(_, _ []string) ([]string, error) { return []string{broken}, nil }}, nil
	}
	t.Cleanup(func() { findSandbox = previous })
	_, err = Run(context.Background(), baseRequest(root, git, revision))
	if err == nil || !strings.Contains(err.Error(), "run ended without a verdict") {
		t.Fatalf("err = %v, want a run-without-verdict error", err)
	}
}

// TCQ-V0-059: a launcher that refuses to apply its profile before go test
// starts, as sandbox-exec does inside an enclosing sandbox that forbids
// nesting, is a distinct sandbox-unavailable error, never a kill. The fake
// launcher prints sandbox-exec's own refusal line and exit status, so the test
// does not depend on running inside a real outer sandbox. It lets the
// FPK-V0-142 preflight (go version) through so the per-run path is reached.
func TestRunReportsASandboxLauncherRefusalAsUnavailable(t *testing.T) {
	git := gitExecutable(t)
	shell, err := exec.LookPath("sh")
	if err != nil {
		t.Skipf("no sh on PATH: %v", err)
	}
	root, revision := standardFixture(t, git, fixtureCalcTest)
	previous := findSandbox
	findSandbox = func() (sandbox, error) {
		return sandbox{name: "refusing", confine: func(_, _ []string) ([]string, error) {
			return []string{shell, "-c", `[ "$2" = version ] && exit 0; echo 'sandbox-exec: sandbox_apply: Operation not permitted' >&2; exit 71`, "sandbox-exec"}, nil
		}}, nil
	}
	t.Cleanup(func() { findSandbox = previous })
	_, err = Run(context.Background(), baseRequest(root, git, revision))
	if !errors.Is(err, ErrSandboxUnavailable) {
		t.Fatalf("err = %v, want %v", err, ErrSandboxUnavailable)
	}
	if strings.Contains(err.Error(), "Operation not permitted") {
		t.Fatalf("err %q echoes launcher output", err)
	}
}

// TestRunRejectsARelativeCacheDir keeps the shared cache an absolute path.
func TestRunRejectsARelativeCacheDir(t *testing.T) {
	request := baseRequest("/repo", "git", "HEAD")
	request.CacheDir = "cache"
	if _, err := Run(context.Background(), request); err == nil || !strings.Contains(err.Error(), "CacheDir") {
		t.Fatalf("err = %v, want a CacheDir error", err)
	}
}

// TAT-V0-006: cancellation retires ordinary descendants in the run's process
// group. This does not claim containment of descendants that change sessions.
func TestRunCancellationRetiresProcessGroupDescendants(t *testing.T) {
	requireSandbox(t)
	git := gitExecutable(t)
	marker := fmt.Sprintf("corvint-mutate-cancel-%d", time.Now().UnixNano())
	source := fmt.Sprintf(`package calc
import ("os/exec"; "testing"; "time")
func TestAdd(t *testing.T) {
 if err := exec.Command("sh", "-c", "sleep 300; : %s").Start(); err != nil { t.Fatal(err) }
 time.Sleep(300*time.Second)
}
`, marker)
	root, revision := standardFixture(t, git, source)
	before := treeDigest(t, root)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	type result struct {
		report Report
		err    error
	}
	done := make(chan result, 1)
	go func() { report, err := Run(ctx, baseRequest(root, git, revision)); done <- result{report, err} }()
	// Cancel and wait even when startup fails; no owned runner survives a test failure.
	defer func() { cancel() }()
	deadline := time.Now().Add(2 * time.Minute)
	observed := false
	for time.Now().Before(deadline) {
		select {
		case result := <-done:
			t.Fatalf("runner stopped before child observation: %+v %v", result.report, result.err)
		default:
		}
		output, err := exec.Command("pgrep", "-f", marker).Output()
		if err == nil && strings.TrimSpace(string(output)) != "" {
			observed = true
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	cancel()
	select {
	case result := <-done:
		if result.err != nil || result.report.Verdict != BudgetExceeded {
			t.Fatalf("cancel: %+v %v", result.report, result.err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("cancel did not retire runner")
	}
	if !observed {
		t.Fatal("never observed child before cancellation")
	}
	deadline = time.Now().Add(5 * time.Second)
	for {
		output, _ := exec.Command("pgrep", "-f", marker).Output()
		if strings.TrimSpace(string(output)) == "" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("child remains after cancellation: %s", output)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if treeDigest(t, root) != before {
		t.Fatal("cancel changed caller repository")
	}
}

// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/Beamfall/corvint/internal/testid"
	"github.com/Beamfall/corvint/internal/testrunner/killswitch"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Beamfall/corvint/internal/linecov"
	"github.com/Beamfall/corvint/internal/linecov/watch"
	"github.com/Beamfall/corvint/internal/liveverify/affected/golang"
	"github.com/Beamfall/corvint/internal/sessiontest"
)

const watchHelp = `Rerun the tests a working-tree save can affect (experimental, LPCV-V0).

Usage:
  corvint [--root PATH] watch --index FILE [--once | --events-stdin] [--dry-run]
      [--packages a,b] [--go-wrapper PATH]

FILE is a line index collected at the last recorded commit (linecov
collect, linecov-index/4), resolved from the current directory. On each save
every staged, unstaged and untracked edit under the root is replanned against
that commit with the same analyzers and fallbacks as a committed range
(LPCV-V0-7607): a package keeps whole, narrows to the tests whose recorded
coverage a changed block reaches, compiles only, or is excluded. The plan,
each run's result and a terminal error stream as one JSON object per line on
stdout; every event is user-scoped (Scope "user", GateEligible false) and
never closes a CI gate (LPCV-V0-960, LPCV-V0-1085). Each plan event carries
Inventory, the committed test inventory (.corvint/test-inventory.json)
judged against the working tree with its reasons (inventory-absent,
inventory-stale, unassigned, inventory-invalid); watch never refreshes it
(TIV-V1-002).

Save events are native and foreground: inotify on Linux, kqueue on macOS
(LPCV-V0-1086); no daemon, no polling. --events-stdin reads one notification
per line from stdin instead, for an editor hook or another system. --once
replans the current working tree once and exits. --dry-run streams plans
only and runs no test. An event source that stops ends the run with a
{"Kind":"error"} event naming the cause and exit 2, never with a stale plan
left as current (LPCV-V0-1087). Each plan event carries ReplanMillis, the
time from the save to the plan.

--packages a,b restricts the plan to these module-relative directories
(default: every package of the module). --go-wrapper PATH prefixes each go
test invocation with PATH (for example script/heavy.sh). These two flags apply
to legacy Go indexes. Private line-evidence indexes and non-Go indexes use
the shared affected planner; absent or unqualified evidence runs whole files.
No runner has an admitted FIH record, so tier line remains disabled there.

Exit status: 0 when the loop ends by signal or every --once run passed, 1
when a --once run failed, 2 for a refusal or an event source failure.
Writes: each save's test run appends one corvint-test-run/0 record to the
run evidence store under the Git directory (RVD-V1-004), never the worktree;
a failed append prints run-evidence-write-failed on stderr and changes no
exit status. --dry-run writes nothing. Tests write what they write.

Example:
  corvint watch --index linecov.idx --once --dry-run
`

// watchInvocation recognises `[--root PATH] watch ARGS...`.
func watchInvocation(args []string) (string, []string, bool) {
	root := ""
	for len(args) > 0 {
		if args[0] == "--root" {
			if !rootPreambleValue(args, 1) {
				return "", nil, false
			}
			root = args[1]
			args = args[2:]
			continue
		}
		if strings.HasPrefix(args[0], "--root=") {
			root = strings.TrimPrefix(args[0], "--root=")
			args = args[1:]
			continue
		}
		break
	}
	if len(args) == 0 || args[0] != "watch" {
		return "", nil, false
	}
	return root, args[1:], true
}

func watchRefuse(diagnostic io.Writer, code, message string) int {
	_ = json.NewEncoder(diagnostic).Encode(map[string]any{"code": code, "error": message, "ok": false})
	return 2
}

const watchFullOnly = "; watch answers only narrowed Go selections, so run corvint test for the full command"

// errWatchMiss is a confirmed miss found while watch runs.
var errWatchMiss = errors.New("the selection policy stops watch")

// watchBlocked reads the selection policy before every plan, so a miss
// recorded during a session stops the session's narrowed plans too
// (RSP-V0-037). runner is the one the index was collected with.
func watchBlocked(root, runner string) func(context.Context) error {
	return func(ctx context.Context) error {
		misses := withConfirmedMisses(ctx, root, killswitch.Switch{}, true, "HEAD")
		if !misses.Full(testid.Go) && !misses.Full(runner) {
			return nil
		}
		return fmt.Errorf("%w: %s%s", errWatchMiss, misses.Describe(), watchFullOnly)
	}
}

// runWatch is `corvint watch` (LPCV-V0-1085): the shared loop over a native,
// stdin or one-shot event source.
func runWatch(ctx context.Context, root string, args []string, stdin io.Reader, out, diagnostic io.Writer) int {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		_, _ = io.WriteString(out, watchHelp)
		return 0
	}
	f := flag.NewFlagSet("watch", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	index := f.String("index", "", "")
	once := f.Bool("once", false, "")
	eventsStdin := f.Bool("events-stdin", false, "")
	dryRun := f.Bool("dry-run", false, "")
	packages := f.String("packages", "", "")
	wrapper := f.String("go-wrapper", "", "")
	if err := f.Parse(args); err != nil {
		return watchRefuse(diagnostic, "watch-invalid-arguments", err.Error()+"; usage: corvint [--root PATH] watch --index FILE [--once | --events-stdin] [--dry-run] [--packages a,b] [--go-wrapper PATH]")
	}
	if f.NArg() != 0 {
		return watchRefuse(diagnostic, "watch-invalid-arguments", fmt.Sprintf("unexpected argument %q; watch takes options only", f.Arg(0)))
	}
	if *index == "" {
		return watchRefuse(diagnostic, "watch-invalid-arguments", "--index FILE is required: the Go line index collected at the last recorded commit")
	}
	if *once && *eventsStdin {
		return watchRefuse(diagnostic, "watch-invalid-arguments", "--once and --events-stdin exclude each other")
	}
	// RNC-V1-008: watch answers for Go only, so a switch that sends Go to
	// its full command is refused rather than answered narrowed, as is a
	// value outside the kill-switch grammar; a switch naming only other
	// runners leaves the Go answer unchanged.
	selectionSwitch, err := killswitch.FromEnv(os.Getenv)
	if err != nil {
		return watchRefuse(diagnostic, killswitch.CodeUnknown, err.Error())
	}
	refuseFull := func() int {
		return watchRefuse(diagnostic, killswitch.CodeActive, selectionSwitch.Describe()+watchFullOnly)
	}
	if selectionSwitch.Full(testid.Go) {
		return refuseFull()
	}
	if root == "" {
		root = "."
	}
	resolved, err := resolveExplicitRoot(root)
	if err != nil {
		emitError(diagnostic, err)
		return 2
	}
	// RSP-V0-037: so is a confirmed Go miss the checkout records, and one
	// recorded while watch runs ends it at the next save (watchBlocked).
	if selectionSwitch = withConfirmedMisses(ctx, resolved, selectionSwitch, true, "HEAD"); selectionSwitch.Full(testid.Go) {
		return refuseFull()
	}
	ix, err := linecov.Open(*index)
	if err != nil {
		return watchRefuse(diagnostic, "watch-index-unavailable", fmt.Sprintf("index %s: %v", *index, err))
	}
	defer ix.Close()

	var source *watch.Source
	switch {
	case *once:
		source = watch.Once()
	case *eventsStdin:
		source = watch.Lines(ctx, stdin)
	default:
		if source, err = watch.Native(ctx, resolved); err != nil {
			return watchRefuse(diagnostic, "watch-events-unavailable", err.Error())
		}
	}
	if ix.Language != "" && ix.Language != (golang.Language{}).Name() || strings.HasPrefix(ix.Runner, "line-evidence/1:") {
		if *packages != "" || *wrapper != "" {
			return watchRefuse(diagnostic, "watch-invalid-arguments", "--packages and --go-wrapper apply to legacy Go indexes only")
		}
		return runLineEvidenceWatch(ctx, resolved, *index, ix, source, *once, *dryRun, out, diagnostic)
	}
	var static []string
	if *packages != "" {
		static = strings.Split(*packages, ",")
	}
	failed := false
	o := watch.Options{Root: resolved, Index: ix, Static: static, Saves: source.C, Stopped: source.Err, Out: out, Blocked: watchBlocked(resolved, testid.Go),
		// Each save reads the committed test inventory against the working
		// tree and reports its reasons; watch never refreshes it (TIV-V1-002).
		Inventory: func(ctx context.Context) any { return readInventoryVerdict(ctx, resolved, true) }}
	if !*dryRun {
		o.Run = func(ctx context.Context, p watch.Plan) error {
			err := runWatchPlan(ctx, resolved, ix, p, *wrapper, diagnostic)
			if err != nil {
				failed = true
			}
			return err
		}
	}
	if err := watch.Run(ctx, o); err != nil {
		code := "watch-failed"
		if errors.Is(err, watch.ErrSourceStopped) {
			code = "watch-events-stopped"
		} else if errors.Is(err, errWatchMiss) {
			code = killswitch.CodeActive
		}
		return watchRefuse(diagnostic, code, err.Error())
	}
	// A watch that ends by signal exits 0 whatever an earlier save's run
	// did: a later save may have repaired it. Only --once reports its run.
	if failed && *once {
		return 1
	}
	return 0
}

// runWatchPlan runs each planned invocation under the recorded test runtime
// (GLS-V0-020), through wrapper when named, with native output on the
// diagnostic stream so stdout stays one event per line. The run's go test
// -json streams are read as corvint test reads them and appended as one
// corvint-test-run/0 record to the run evidence store (RVD-V1-004).
func runWatchPlan(ctx context.Context, root string, ix *linecov.Index, p watch.Plan, wrapper string, diagnostic io.Writer) error {
	gitExecutable, gitErr := exec.LookPath("git")
	var source sessiontest.SourceIdentity
	if gitErr == nil {
		source, gitErr = testSourceIdentity(ctx, gitExecutable, root)
	}
	runner, version := watchGoRunner(ctx, root)
	runs := make([]sessiontest.WatchRun, 0, len(p.Run))
	var lastErr error
	for _, inv := range p.Run {
		a := watch.TestArgs(ix, inv)
		if wrapper != "" {
			if !filepath.IsAbs(wrapper) && strings.Contains(wrapper, string(filepath.Separator)) {
				wrapper = filepath.Join(root, wrapper)
			}
			a = append([]string{wrapper}, a...)
		}
		cmd := exec.CommandContext(ctx, a[0], a[1:]...)
		cmd.Dir = root
		events, pipe := io.Pipe()
		parsed := make(chan sessiontest.GoEvents, 1)
		go func() {
			read := sessiontest.ReadGoEvents(events, io.Discard)
			_, _ = io.Copy(io.Discard, events)
			parsed <- read
		}()
		// Stdout and stderr are different writers, so os/exec copies them on two
		// goroutines; both reach diagnostic, which is serialized.
		diag := &lockedWriter{w: diagnostic}
		cmd.Stdout, cmd.Stderr = io.MultiWriter(diag, pipe), diag
		cmd.Env = append(os.Environ(), "HEAVY_WHOLE_REASON=corvint watch working-tree plan selects whole package")
		// A cancelled watch kills the wrapper, go test and the test binary
		// together, and a child that keeps the output pipe cannot hold the
		// watch open.
		started := time.Now()
		if err := linecov.RunIsolated(cmd); err != nil {
			lastErr = err
		}
		elapsed := time.Since(started).Milliseconds()
		_ = pipe.Close()
		exit := -1
		if cmd.ProcessState != nil {
			exit = cmd.ProcessState.ExitCode()
		}
		runs = append(runs, sessiontest.WatchRun{
			Argv: a, Package: watchImportPath(ix.Module, inv.Package), Selected: inv.Run != "",
			Runner: runner, Version: version, Exit: exit, ElapsedMilliseconds: elapsed, Events: <-parsed,
		})
	}
	if len(runs) != 0 {
		var incomplete []string
		if gitErr == nil {
			// A save during the run changes the bytes the later tests ran on.
			current, err := testSourceIdentity(ctx, gitExecutable, root)
			if drift := sessiontest.DriftReason(source, current, err); drift != "" {
				incomplete = append(incomplete, drift+" after the last run")
			}
		}
		watchAppendRunEvidence(ctx, gitExecutable, root, source, gitErr, runs, incomplete, diagnostic)
	}
	return lastErr
}

// watchAppendRunEvidence appends one save's run as a corvint-test-run/0
// record through the writer corvint test uses (RVD-V1-004). A failure prints
// run-evidence-write-failed and leaves the run's result alone (RVD-V1-010).
func watchAppendRunEvidence(ctx context.Context, gitExecutable, root string, source sessiontest.SourceIdentity, sourceErr error, runs []sessiontest.WatchRun, incomplete []string, diagnostic io.Writer) {
	const prefix = "corvint-watch"
	if sourceErr != nil {
		writeFailed(diagnostic, prefix, "the source identity cannot be read: "+sourceErr.Error())
		return
	}
	encoded, err := sessiontest.Encode(sessiontest.WatchReceipt(source, runs, time.Now(), sessiontest.GoUnitDir(root), incomplete...))
	if err != nil {
		writeFailed(diagnostic, prefix, err.Error())
		return
	}
	appendRunEvidence(ctx, gitExecutable, root, encoded, diagnostic, prefix)
}

// watchImportPath is the import path go test -json names for a module-relative
// "./dir" package argument.
func watchImportPath(module, pkg string) string {
	dir := strings.TrimPrefix(filepath.ToSlash(pkg), "./")
	if dir == "" || dir == "." {
		return module
	}
	return module + "/" + dir
}

// watchGoRunner is the go executable the plan's tests run under and its
// version, as a receipt names them; either is empty when it cannot be read.
func watchGoRunner(ctx context.Context, root string) (string, string) {
	runner, err := exec.LookPath(golang.New().Name())
	if err != nil {
		return "", ""
	}
	cmd := exec.CommandContext(ctx, runner, "env", "GOVERSION")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return runner, ""
	}
	return runner, strings.TrimSpace(string(out))
}

// lockedWriter serializes writes to a writer shared by a child's stdout and
// stderr copy goroutines.
type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

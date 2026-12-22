package main

import (
	"bytes"
	"context"
	"debug/buildinfo"
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/Beamfall/corvint/internal/gokernel"
	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/golang"
	"github.com/Beamfall/corvint/internal/testrunner/killswitch"
)

// selfBinaryStaleCode is the degradation a Corvint binary reports when it runs
// inside its own repository and the Go source it was built from differs from
// HEAD there, so its selections and evidence may not be the ones current
// source gives (V1-3216, AFP-V0-846).
const selfBinaryStaleCode = "self-binary-stale"

// selfBinaryUnverifiedCode is the degradation reported instead when that
// comparison could not complete: the stamped commit is absent here, Git
// failed or the deadline expired (AFP-V0-846).
const selfBinaryUnverifiedCode = "self-binary-unverified"

const (
	selfBinaryDiffDeadline = 2 * time.Second
	selfBinaryDiffBytes    = 64 * 1024
	selfBinaryPathsShown   = 3
	// selfBinaryGraphDirectories bounds the package directories the main
	// build-graph walk visits; past it every changed path counts (TSP-V0-722).
	selfBinaryGraphDirectories = 4096
)

// selfBuildInfo is this binary's build information, and
// readExecutableBuildInfo another executable's; tests replace them.
var (
	selfBuildInfo           = func() (*debug.BuildInfo, bool) { return debug.ReadBuildInfo() }
	readExecutableBuildInfo = buildinfo.ReadFile
)

// binaryFreshness is a stale or unverified binary's degradation code and
// detail; Code is "" for a fresh binary or one no stamp or repository lets
// Corvint judge.
type binaryFreshness struct {
	Code   string
	Detail string
}

// headRead is HEAD as a caller already read it (AFP-V0-825): the full commit
// id, "" when that read failed, and how long it took, which counts against
// selfBinaryDiffDeadline as the check's own read would.
type headRead struct {
	revision string
	elapsed  time.Duration
}

// judgedBinary is the verdict judgeBeforePlanning reached for root, carried on
// the context so the plan's own check does not judge again (ACX-V0-751).
type judgedBinary struct {
	root      string
	freshness binaryFreshness
}

type judgedBinaryKey struct{}

// selfBinaryStale judges this binary against root (AFP-V0-846), or returns the
// verdict judgeBeforePlanning already reached.
func selfBinaryStale(ctx context.Context, root string) binaryFreshness {
	if judged, ok := ctx.Value(judgedBinaryKey{}).(judgedBinary); ok && judged.root == root {
		return judged.freshness
	}
	return selfBinaryStaleAt(ctx, root, nil)
}

// runJudgedAffected is runAffected behind the pre-planning check.
func runJudgedAffected(ctx context.Context, invocation affectedInvocation, stdout, stderr io.Writer) int {
	ctx, invocation, refusal := judgeBeforePlanning(ctx, invocation)
	if refusal != nil {
		emitError(stderr, refusal)
		return 2
	}
	return runAffected(ctx, invocation, stdout, stderr)
}

// judgeBeforePlanning judges this binary before `corvint affected` plans, so
// the AFP-V0-9730 refusal does not wait for a plan it discards. It returns
// that refusal, or the context and invocation to plan with: they carry the
// verdict and the HEAD and dirty set it was reached at, so the plan is bound to
// the HEAD that was judged and neither is read twice.
//
// It leaves the check after the plan, by returning its arguments, for an
// accepted stale binary and for each form that prints something, or can refuse
// for another reason, between here and that check. A refusal the reads below
// give is left for the plan to report too, so it still comes first.
func judgeBeforePlanning(ctx context.Context, invocation affectedInvocation) (context.Context, affectedInvocation, error) {
	otherForm := invocation.PlaywrightList != "" || invocation.CacheStatus || invocation.AuditChanges != "" || invocation.OwnershipAudit ||
		invocation.JobsDeclaration != "" || invocation.ProposeDataMap != "" || invocation.Head != "" || invocation.Snapshot != "" || invocation.PlaywrightConfig != ""
	refusesLater := len(invocation.AppmapImpacts) != 0 || len(invocation.PathList) != 0 && !invocation.Worktree
	if invocation.AcceptStaleBinary || otherForm || refusesLater {
		return ctx, invocation, nil
	}
	if selectionSwitch, err := killswitch.FromEnv(os.Getenv); err != nil || selectionSwitch.Active() {
		return ctx, invocation, nil
	}
	root := invocation.Root
	gitExecutable, err := exec.LookPath("git")
	if err != nil {
		return ctx, invocation, nil
	}
	started := time.Now()
	revision, err := affectedHeadRevision(ctx, gitExecutable, root)
	if err != nil {
		return ctx, invocation, nil
	}
	freshness := selfBinaryStaleAt(ctx, root, &headRead{revision: revision, elapsed: time.Since(started)})
	dirty, err := affected.DirtyPaths(ctx, gitExecutable, root)
	if err != nil {
		return ctx, invocation, nil
	}
	if freshness.Code == selfBinaryStaleCode {
		if invocation.RequireClean && len(dirty) != 0 {
			return ctx, invocation, nil
		}
		if _, err := affectedRangePaths(ctx, gitExecutable, root, invocation.Base); err != nil {
			return ctx, invocation, nil
		}
		return ctx, invocation, selfBinaryStaleRefusal(freshness, "affected")
	}
	invocation.observed = &affectedObservation{revision: revision, dirty: dirty}
	return context.WithValue(ctx, judgedBinaryKey{}, judgedBinary{root: root, freshness: freshness}), invocation, nil
}

// selfBinaryStaleAt is selfBinaryStale against the HEAD the caller read, so
// the judgement spawns no rev-parse of its own; nil reads it here
// (AFP-V0-825).
func selfBinaryStaleAt(ctx context.Context, root string, read *headRead) binaryFreshness {
	info, ok := selfBuildInfo()
	if !ok {
		return binaryFreshness{}
	}
	return binaryStaleAgainst(ctx, root, info, read)
}

// selfBinaryNotice is what corvint affected and corvint test print and carry
// for a freshness verdict (ACX-V0-750): the shared detail; for a stale binary,
// a way to use this checkout's own build without replacing an installed
// binary other checkouts may share; and the statement that the notice changes
// nothing, so a reader does not attribute the plan's scope to it. It claims no
// more: the plan is this binary's own and current source may compute it
// differently (invariant 2).
func selfBinaryNotice(freshness binaryFreshness) string {
	notice := freshness.Detail
	if freshness.Code == selfBinaryStaleCode {
		notice += ", or run this checkout's own build without installing it (go run ./cmd/corvint)"
	}
	return notice + "; this notice changes no plan, selection or exit status: they are this binary's own, and current source may compute them differently"
}

// selfBinaryStaleRefusal is the error `corvint affected` and `corvint test`
// exit 2 with for a self-binary-stale binary unless --accept-stale-binary is
// given (AFP-V0-9730; V1-4968): a plan computed by selection code that
// differs from this checkout's may select fewer tests than the checkout's
// own build would, so it is never returned silently. The message carries
// the AFP-V0-846 detail and a fix: line naming the three recoveries.
func selfBinaryStaleRefusal(freshness binaryFreshness, command string) error {
	return &gokernel.Error{Code: selfBinaryStaleCode, Message: freshness.Detail +
		"; its selection may be narrower than this checkout's own build gives, so the plan is refused" +
		"; fix: rebuild the binary from this checkout (go install ./cmd/corvint), run that build without installing it (go run ./cmd/corvint " + command + " ...)," +
		" or pass --accept-stale-binary to use this binary's plan knowingly, marked degraded"}
}

// staleBinaryGate is the AFP-V0-9730 judgement for an affected form whose
// document is not an affected-plan/1 receipt (`affected jobs`, `affected
// audit`; AFP-V0-11033): the self-binary-stale refusal unless accept
// (--accept-stale-binary) is set, else the degradation members the document
// carries and, when stdout and stderr are not one stream (AFP-V0-871), the
// stderr notice. A fresh binary, or one Corvint cannot judge, returns nothing.
func staleBinaryGate(ctx context.Context, root string, accept bool, command string, stdout, stderr io.Writer) ([]string, map[string]string, error) {
	freshness := selfBinaryStale(ctx, root)
	if freshness.Code == "" {
		return nil, nil, nil
	}
	if freshness.Code == selfBinaryStaleCode && !accept {
		return nil, nil, selfBinaryStaleRefusal(freshness, command)
	}
	notice := selfBinaryNotice(freshness)
	if !sharedOutputStream(stdout, stderr) {
		_, _ = fmt.Fprintf(stderr, "corvint: DEGRADED %s: %s\n", freshness.Code, notice)
	}
	return []string{freshness.Code}, map[string]string{freshness.Code: notice}, nil
}

// binaryStaleAgainst compares the Git commit stamped into info with HEAD at
// root, as read or, when read is nil, with one rev-parse: equal commits are
// fresh; otherwise one bounded tree diff of the non-test Go source and module
// files between the commit and that HEAD decides. A failed read, or one that
// used up the deadline, is unverified. It judges nothing for a binary without
// a Git stamp (a -buildvcs=false or release build), or for a repository whose
// module is not the binary's own.
func binaryStaleAgainst(ctx context.Context, root string, info *debug.BuildInfo, read *headRead) binaryFreshness {
	commit := producerFrom(version, build, info).Commit
	if commit == producerUnknown || info.Main.Path == "" {
		return binaryFreshness{}
	}
	if module, err := golang.ReadModulePath(root); err != nil || module != info.Main.Path {
		return binaryFreshness{}
	}
	gitExecutable, err := exec.LookPath("git")
	if err != nil {
		return binaryFreshness{}
	}
	unverified := binaryFreshness{Code: selfBinaryUnverifiedCode, Detail: fmt.Sprintf("this binary was built from commit %s, which could not be compared with HEAD here (the commit is absent, Git failed or the %s deadline expired); if the commit is absent, rebuild it from this checkout (go install ./cmd/corvint)", shortRevision(commit), selfBinaryDiffDeadline)}
	budget, head := selfBinaryDiffDeadline, ""
	if read != nil {
		budget, head = budget-read.elapsed, read.revision
		if head == "" || budget <= 0 {
			return unverified
		}
	}
	deadline, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	if read == nil {
		resolved, err := hermeticGitCommand(deadline, gitExecutable, root, "rev-parse", "--verify", "--quiet", "HEAD^{commit}").Output()
		if err != nil {
			return unverified
		}
		head = strings.TrimSpace(string(resolved))
	}
	if head == commit {
		return binaryFreshness{}
	}
	command := hermeticGitCommand(deadline, gitExecutable, root, "diff", "--name-only", "-z", "--no-renames", commit, head, "--",
		":(glob)**/*.go", ":(exclude,glob)**/*_test.go", ":(exclude,glob)**/testdata/**", "go.mod", "go.sum")
	var output bytes.Buffer
	command.Stdout = &limitedWriter{buffer: &output, limit: selfBinaryDiffBytes}
	if err := command.Run(); err != nil {
		return unverified
	}
	truncated := output.Len() == selfBinaryDiffBytes
	paths, count := diffPaths(output.Bytes(), truncated)
	if !truncated && len(paths) != 0 {
		if built, ok := mainBuildDirectories(deadline, root, info.Main.Path, info.Path); ok {
			paths = inMainBuild(paths, built)
			count = fmt.Sprint(len(paths))
		}
	}
	if len(paths) == 0 {
		return binaryFreshness{}
	}
	shown := paths[:min(len(paths), selfBinaryPathsShown)]
	more := ""
	if len(paths) > len(shown) {
		more = fmt.Sprintf(" (+%d more)", len(paths)-len(shown))
	}
	return binaryFreshness{Code: selfBinaryStaleCode, Detail: fmt.Sprintf("this binary was built from commit %s and %s Go source paths differ at HEAD: %s%s; rebuild it from this checkout (go install ./cmd/corvint)", shortRevision(commit), count, strings.Join(shown, ", "), more)}
}

// diffPaths splits NUL-separated diff output. When the output bound truncated
// it, the last path may be partial: it is dropped and the count reads
// "at least N".
func diffPaths(output []byte, truncated bool) ([]string, string) {
	paths := strings.FieldsFunc(string(output), func(r rune) bool { return r == 0 })
	if truncated && len(paths) > 0 {
		paths = paths[:len(paths)-1]
		return paths, fmt.Sprintf("at least %d", len(paths))
	}
	return paths, fmt.Sprint(len(paths))
}

func shortRevision(revision string) string { return revision[:min(len(revision), 12)] }

// limitedWriter keeps the first limit bytes and discards the rest, so an
// unexpectedly large diff cannot grow memory.
type limitedWriter struct {
	buffer *bytes.Buffer
	limit  int
}

func (writer *limitedWriter) Write(data []byte) (int, error) {
	if room := writer.limit - writer.buffer.Len(); room > 0 {
		writer.buffer.Write(data[:min(len(data), room)])
	}
	return len(data), nil
}

// mainBuildDirectories lists the repository-relative directories of the
// packages the main package mainPath reaches through imports inside module, as
// they stand on disk at root: every non-test .go file counts whatever its build
// constraints, so the set covers every platform's build (TSP-V0-722). It
// answers ok false, and the caller then counts every changed path, when the main
// package is not in module or has no Go file here, a go.work file or a go.mod
// replace directive may bring in other source, a file does not parse, the
// directory bound is exceeded or the deadline expires.
func mainBuildDirectories(ctx context.Context, root, module, mainPath string) (map[string]bool, bool) {
	start, ok := moduleDirectory(module, mainPath)
	if !ok {
		return nil, false
	}
	manifest, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil || bytes.Contains(manifest, []byte("replace")) {
		return nil, false
	}
	if _, err := os.Lstat(filepath.Join(root, "go.work")); !os.IsNotExist(err) {
		return nil, false
	}
	seen := map[string]bool{start: true}
	queue := []string{start}
	fileSet := token.NewFileSet()
	for len(queue) != 0 {
		if ctx.Err() != nil || len(seen) > selfBinaryGraphDirectories {
			return nil, false
		}
		directory := queue[0]
		queue = queue[1:]
		entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(directory)))
		if err != nil {
			return nil, false
		}
		files := 0
		for _, entry := range entries {
			name := entry.Name()
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || entry.IsDir() {
				continue
			}
			files++
			file, err := parser.ParseFile(fileSet, filepath.Join(root, filepath.FromSlash(directory), name), nil, parser.ImportsOnly)
			if err != nil {
				return nil, false
			}
			for _, spec := range file.Imports {
				value, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					return nil, false
				}
				if dependency, inside := moduleDirectory(module, value); inside && !seen[dependency] {
					seen[dependency] = true
					queue = append(queue, dependency)
				}
			}
		}
		if files == 0 && directory == start {
			return nil, false
		}
	}
	return seen, true
}

// moduleDirectory is the repository-relative directory of importPath inside
// module, whose go.mod is at the root.
func moduleDirectory(module, importPath string) (string, bool) {
	if importPath == module {
		return ".", true
	}
	rest, inside := strings.CutPrefix(importPath, module+"/")
	return rest, inside && rest != ""
}

// inMainBuild keeps the changed paths the main build compiles: the module files
// and the Go files of a directory in built.
func inMainBuild(paths []string, built map[string]bool) []string {
	kept := paths[:0:0]
	for _, changed := range paths {
		if changed == "go.mod" || changed == "go.sum" || built[path.Dir(changed)] {
			kept = append(kept, changed)
		}
	}
	return kept
}

// sharedOutputStream reports whether stdout and stderr are the same pipe or
// regular file, as after 2>&1, so a line written to stderr would land inside
// the stdout document (AFP-V0-871). A terminal is never shared here: a person
// reading both streams parses nothing.
func sharedOutputStream(stdout, stderr io.Writer) bool {
	out, ok := stdout.(*os.File)
	if !ok {
		return false
	}
	errFile, ok := stderr.(*os.File)
	if !ok {
		return false
	}
	outInfo, err := out.Stat()
	if err != nil || outInfo.Mode()&os.ModeCharDevice != 0 {
		return false
	}
	errInfo, err := errFile.Stat()
	return err == nil && os.SameFile(outInfo, errInfo)
}

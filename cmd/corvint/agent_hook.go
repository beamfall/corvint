// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Beamfall/corvint/internal/agenthook"
	"github.com/Beamfall/corvint/internal/appflows"
	"github.com/Beamfall/corvint/internal/contextindex"
	"github.com/Beamfall/corvint/internal/groupreap"
	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/procprofile"
	"github.com/Beamfall/corvint/internal/sessiontest"
)

const (
	// agentPlannerGrace is how long a planner past its deadline may take to stop its own children.
	agentPlannerGrace = 150 * time.Millisecond
	// agentPlannerBytes bounds one planner or Git answer.
	agentPlannerBytes = 64 << 20
	// agentOutsidePaths bounds the recorded edits planned one by one.
	agentOutsidePaths = 256
)

// agentPlanner is the `corvint affected` child a hook reads. The planner is a process of its
// own because a budget must be able to stop it. Tests replace it.
var agentPlanner = func(ctx context.Context, args ...string) (*exec.Cmd, error) {
	executable, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return exec.CommandContext(ctx, executable, args...), nil
}

// agentBudget replaces the event budgets of AGT-V1-015 in tests.
var agentBudget func(agenthook.Kind) time.Duration

// agentErrorCode is the form of a refusal code this binary prints.
var agentErrorCode = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// agentHookRequested reports whether arguments call `agent hook`, however wrong the options
// before the command are. Exit 2 makes Claude Code and Codex hold the turn open or drop the
// prompt, so no failure of such a call may reach the host as an exit code (AGT-V1-003).
func agentHookRequested(arguments []string) bool {
	for index, argument := range arguments[:max(0, len(arguments)-1)] {
		if argument == "agent" && arguments[index+1] == "hook" {
			return agentHostCall(arguments[index+2:])
		}
		if !strings.HasPrefix(argument, "-") && !agentOptionValue(arguments, index) {
			return false
		}
	}
	return false
}

// agentOptionValue reports whether the word at index may be the value of the option before it.
// Only --root is known to take one. After another option a command name is the command.
func agentOptionValue(arguments []string, index int) bool {
	if index == 0 || !strings.HasPrefix(arguments[index-1], "-") {
		return false
	}
	return arguments[index-1] == "--root" || !slices.Contains(topLevelCommands, arguments[index])
}

// agentHostCall reports whether a host may have sent args, the words after `agent hook`. Only a
// call with undefined options and nothing else is not a host's: a registration has an event and
// the options the hook defines.
func agentHostCall(args []string) bool {
	return len(args) == 0 || slices.ContainsFunc(args, func(argument string) bool {
		name, _, _ := splitWitnessFlag(argument)
		return !strings.HasPrefix(argument, "-") || name == "--host" || name == "--supported"
	})
}

// runAgentHook is `corvint agent hook` (AGT-V1-003). The exit code is 0. Only a call with nothing
// but undefined options, which no host makes, exits 2 like every command (CMP-V1-003). A command
// line it cannot read is explained on stderr, and stdin is not read.
func runAgentHook(ctx context.Context, root string, args []string, stdin io.Reader, stdout, stderr io.Writer) (code int) {
	// A Go panic exits with 2, which a host reads as a block.
	defer func() {
		if problem := recover(); problem != nil {
			// The value is not printed: it may hold file content.
			inventoryRefuse(stderr, agenthook.ReasonInternalError, "corvint agent hook failed inside")
			code = 0
		}
	}()
	if os.Getenv(agenthook.KillSwitch) == "off" {
		return 0
	}
	options, positionals, problem := agentOptions(args, []string{"--host", "--supported"}, nil)
	switch {
	case problem != "":
	case len(positionals) != 1:
		problem = "agent hook needs exactly one EVENT"
	case options["--host"] == "":
		problem = "agent hook needs --host"
	}
	if problem != "" {
		refusal := agentRefuse(stderr, problem)
		if agentHostCall(args) {
			return 0
		}
		return refusal
	}
	request := agenthook.Request{Event: positionals[0], Host: options["--host"]}
	if text := options["--supported"]; text != "" {
		supported, err := agenthook.ParseRange(text)
		if err != nil {
			agentRefuse(stderr, "--supported: "+err.Error())
			return 0
		}
		request.Supported = &supported
	}
	agenthook.Runner{
		Getenv: os.Getenv, Now: time.Now, Version: version, CacheDir: os.UserCacheDir,
		Open: func(ctx context.Context, directory string) (agenthook.Repository, error) {
			return openAgentRepository(ctx, root, directory)
		},
		Budget: agentBudget,
	}.Run(ctx, request, stdin, stdout)
	return 0
}

// agentTopLevel is the working tree holding directory, or empty when no directory above it
// holds a .git entry.
func agentTopLevel(ctx context.Context, directory string) (string, error) {
	directory, err := normalizeRoot(directory)
	if err != nil {
		return "", err
	}
	for parent := directory; ; parent = filepath.Dir(parent) {
		if _, err := os.Lstat(filepath.Join(parent, ".git")); err == nil {
			break
		}
		if parent == filepath.Dir(parent) {
			return "", nil
		}
	}
	git, err := exec.LookPath("git")
	if err != nil {
		return "", err
	}
	output, err := agentGit(ctx, git, directory, nil, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	return normalizeRoot(strings.TrimSuffix(string(output), "\n"))
}

func openAgentRepository(ctx context.Context, root, directory string) (agenthook.Repository, error) {
	var top string
	var err error
	if root != "" {
		top, err = resolveExplicitRoot(root)
	} else {
		top, err = agentTopLevel(ctx, cmp.Or(directory, "."))
	}
	if err != nil {
		return nil, &agenthook.CodedError{Code: agenthook.ReasonRepository, Err: err}
	}
	if top == "" {
		return nil, nil
	}
	git, err := exec.LookPath("git")
	if err != nil {
		return nil, &agenthook.CodedError{Code: agenthook.ReasonRepository, Err: err}
	}
	return agentRepository{root: top, git: git}, nil
}

// agentRepository answers a hook from Git, the planner, the index header and the receipts. It
// writes nothing.
type agentRepository struct{ root, git string }

func (r agentRepository) Root() string { return r.root }

func (r agentRepository) output(ctx context.Context, args ...string) ([]byte, error) {
	return agentGit(ctx, r.git, r.root, nil, args...)
}

// agentGit runs one Git read in a process group of its own, so that ending ctx, or leaving
// this process, ends the read and everything it started (AGT-V1-015).
func agentGit(ctx context.Context, git, directory string, stdin io.Reader, args ...string) ([]byte, error) {
	command := hermeticGitCommand(ctx, git, directory, args...)
	command.Stdin = stdin
	stdout := agentBuffer{limit: agentPlannerBytes}
	command.Stdout = &stdout
	groupreap.Contain(command)
	err := groupreap.Run(command)
	return stdout.data.Bytes(), err
}

// commit is the full ID of the commit revision names.
func (r agentRepository) commit(ctx context.Context, revision string) (string, error) {
	output, err := r.output(ctx, "rev-parse", "--verify", "--quiet", revision+"^{commit}")
	if err != nil {
		return "", err
	}
	commit := strings.TrimSpace(string(output))
	if !validGitObjectID(commit) {
		return "", errors.New("git named no commit")
	}
	return commit, nil
}

func (r agentRepository) Head(ctx context.Context) (string, error) {
	head, err := r.commit(ctx, "HEAD")
	if err == nil {
		return head, nil
	}
	// HEAD names a branch that does not exist: there is no commit yet. Anything else is a failure.
	branch, symbolic := r.output(ctx, "symbolic-ref", "--quiet", "HEAD")
	if symbolic != nil {
		return "", err
	}
	var exit *exec.ExitError
	_, missing := r.output(ctx, "show-ref", "--verify", "--quiet", strings.TrimSpace(string(branch)))
	if ctx.Err() == nil && errors.As(missing, &exit) && exit.ExitCode() == 1 {
		return "", nil
	}
	return "", err
}

func (r agentRepository) Index(ctx context.Context) string {
	_, reason, err := contextindex.SnapshotFreshness(ctx, r.root)
	switch {
	case err != nil:
		return "unavailable"
	case reason == "matching":
		return "fresh"
	case reason == "absent":
		return "absent"
	case strings.HasPrefix(reason, "missing"):
		return "stale"
	}
	return "unavailable"
}

func (r agentRepository) Changes(ctx context.Context, start string, recorded []string) (agenthook.Changes, error) {
	dirty, err := affected.DirtyPaths(ctx, r.git, r.root)
	if err != nil {
		return agenthook.Changes{}, err
	}
	var committed []string
	if start != "" {
		if _, err := r.commit(ctx, start); err != nil {
			return agenthook.Changes{}, &agenthook.CodedError{Code: agenthook.ReasonStartUnavailable, Err: err}
		}
		if committed, err = affected.RangePaths(ctx, r.git, r.root, start); err != nil {
			return agenthook.Changes{}, err
		}
	}
	changes := agenthook.Changes{Paths: affected.NormalizePaths(slices.Concat(committed, dirty))}
	if changes.Outside, err = r.outside(ctx, changes.Paths, recorded); err != nil {
		return agenthook.Changes{}, err
	}
	changes.Digest = agentTreeDigest(r.root, start, slices.Concat(changes.Paths, changes.Outside))
	if head, err := r.Head(ctx); err == nil && head != "" {
		if tree, err := r.output(ctx, "rev-parse", "--verify", "--quiet", head+"^{tree}"); err == nil {
			// A directory in the dirty set cannot be bound, so no receipt covers this tree.
			if source, err := sessiontest.Identify(r.root, head, strings.TrimSpace(string(tree)), dirty); err == nil {
				changes.Source = &source
			}
		}
	}
	return changes, ctx.Err()
}

// outside returns the recorded paths that Git does not report as changed although it cannot vouch
// for them: ignored files, also when they are gone again, and tracked files with the
// assume-unchanged or skip-worktree bit. An edit that was undone is dropped, and so is a file that
// Git would have reported and that is gone again.
func (r agentRepository) outside(ctx context.Context, changed, recorded []string) ([]string, error) {
	candidates := affected.NormalizePaths(recorded)
	candidates = slices.DeleteFunc(candidates, func(path string) bool {
		_, found := slices.BinarySearch(changed, path)
		return found
	})
	unmodified, tracked := map[string]bool{}, map[string]bool{}
	for batch := range slices.Chunk(candidates, agentOutsidePaths) {
		listed, err := r.output(ctx, append([]string{"--literal-pathspecs", "ls-files", "-v", "-z", "--"}, batch...)...)
		if err != nil {
			return nil, err
		}
		for entry := range strings.SplitSeq(string(listed), "\x00") {
			if tag, path, found := strings.Cut(entry, " "); found {
				tracked[path], unmodified[path] = true, tag == "H"
			}
		}
	}
	candidates = slices.DeleteFunc(candidates, func(path string) bool { return unmodified[path] })
	var gone []string
	for _, path := range candidates {
		if _, err := os.Lstat(filepath.Join(r.root, filepath.FromSlash(path))); err != nil && !tracked[path] {
			gone = append(gone, path)
		}
	}
	reported := map[string]bool{}
	for batch := range slices.Chunk(gone, agentOutsidePaths) {
		// check-ignore has no literal mode. The "./", which it repeats, keeps a name from being read as pathspec magic.
		listed, err := agentGit(ctx, r.git, r.root, strings.NewReader("./"+strings.Join(batch, "\x00./")), "check-ignore", "-z", "--stdin")
		var exit *exec.ExitError
		if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) {
			// Git cannot tell, as for a path behind a link, so these edits stay.
			continue
		}
		ignored := strings.Split(string(listed), "\x00")
		for _, path := range batch {
			reported[path] = !slices.Contains(ignored, "./"+path)
		}
	}
	candidates = slices.DeleteFunc(candidates, func(path string) bool { return reported[path] })
	if len(candidates) > agentOutsidePaths {
		return nil, &agenthook.CodedError{Code: agenthook.ReasonPathsIncomplete}
	}
	return candidates, nil
}

// agentTreeDigest names the bytes of every changed path. It is a hash, so the session state it
// is stored in says nothing about their content.
func agentTreeDigest(root, start string, paths []string) string {
	sum := sha256.New()
	fmt.Fprintf(sum, "%s\n", start)
	for _, path := range paths {
		digest := "unreadable"
		if identity, err := sessiontest.Identify(root, "", "", []string{path}); err == nil {
			digest = identity.Paths[0].Digest
		} else if info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(path))); err == nil {
			// A nested repository has no digest. Its change time still tells most edits apart.
			digest = fmt.Sprintf("unbound:%d:%d", info.Size(), info.ModTime().UnixNano())
		}
		fmt.Fprintf(sum, "%q %s\n", path, digest)
	}
	return hex.EncodeToString(sum.Sum(nil))
}

// agentPlanAnswer is the part of affected-plan/1 a report needs.
type agentPlanAnswer struct {
	Selected []struct {
		Unit  string `json:"unitId"`
		Test  string `json:"test"`
		Dirty string `json:"dirtyPath"`
	} `json:"selectedFlat"`
	Verdict *struct {
		Scope   string `json:"scope"`
		Reason  string `json:"reason"`
		Unknown []struct {
			Reason string `json:"reason"`
		} `json:"unknown"`
	} `json:"selectionVerdict"`
}

func (r agentRepository) Plan(ctx context.Context, base string) (agenthook.Plan, error) {
	plan, err := r.plan(ctx, "--base", base)
	plan.Base = base
	return plan, err
}

func (r agentRepository) PlanPaths(ctx context.Context, paths []string) (agenthook.Plan, error) {
	return r.plan(ctx, agentPathArguments([]string{"--worktree"}, paths)...)
}

func agentPathArguments(args, paths []string) []string {
	for _, path := range paths {
		args = append(args, "--path", path)
	}
	return args
}

func (r agentRepository) plan(ctx context.Context, args ...string) (agenthook.Plan, error) {
	var answer agentPlanAnswer
	if err := r.affected(ctx, &answer, args...); err != nil {
		return agenthook.Plan{}, err
	}
	if answer.Verdict == nil {
		return agenthook.Plan{}, &agenthook.CodedError{Code: agenthook.ReasonPlanInvalid}
	}
	var plan agenthook.Plan
	switch answer.Verdict.Scope {
	case sessiontest.VerdictFull:
		plan.Full = cmp.Or(answer.Verdict.Reason, agenthook.ReasonPlanInvalid)
	case sessiontest.VerdictNarrowed:
	default:
		return agenthook.Plan{}, &agenthook.CodedError{Code: agenthook.ReasonPlanInvalid}
	}
	for _, unknown := range answer.Verdict.Unknown {
		plan.Unknown = append(plan.Unknown, unknown.Reason)
	}
	for _, selected := range answer.Selected {
		plan.Tests = append(plan.Tests, agenthook.Test{Unit: selected.Unit, Name: selected.Test, Path: selected.Dirty})
	}
	return plan, nil
}

func (r agentRepository) PathUnits(ctx context.Context, paths []string) (map[string][]string, error) {
	type unit struct {
		ID string `json:"unitId"`
	}
	var answer struct {
		Shared []unit `json:"sharedUnboundedReaders"`
		Paths  []struct {
			Path      string `json:"path"`
			Shared    int    `json:"sharedSelected"`
			Additions []unit `json:"additions"`
		} `json:"paths"`
	}
	if err := r.affected(ctx, &answer, agentPathArguments([]string{"--worktree", "--by-path"}, paths)...); err != nil {
		return nil, err
	}
	units := map[string][]string{}
	for _, entry := range answer.Paths {
		selected := entry.Additions
		if entry.Shared > 0 {
			selected = slices.Concat(selected, answer.Shared)
		}
		units[entry.Path] = []string{}
		for _, unit := range selected {
			units[entry.Path] = append(units[entry.Path], unit.ID)
		}
	}
	return units, nil
}

// affected runs `corvint affected ARGS` on the working tree and decodes its answer.
func (r agentRepository) affected(ctx context.Context, answer any, args ...string) error {
	command, err := agentPlanner(ctx, append([]string{"--root", r.root, "affected"}, args...)...)
	if err != nil {
		return &agenthook.CodedError{Code: agenthook.ReasonPlanFailed, Err: err}
	}
	if command.Env == nil {
		command.Env = os.Environ()
	}
	command.Env = procprofile.ChildEnvironment(command.Env)
	stdout, stderr := agentBuffer{limit: agentPlannerBytes}, agentBuffer{limit: agenthook.MaxPayloadBytes}
	command.Stdin, command.Stdout, command.Stderr = nil, &stdout, &stderr
	if err := runAgentPlanner(command); err != nil {
		code := agenthook.ReasonPlanFailed
		var refusal struct {
			Code string `json:"code"`
		}
		if json.Unmarshal(stderr.data.Bytes(), &refusal) == nil && len(refusal.Code) <= 64 && agentErrorCode.MatchString(refusal.Code) {
			code = refusal.Code
		}
		return &agenthook.CodedError{Code: code, Err: err}
	}
	if err := json.Unmarshal(stdout.data.Bytes(), answer); err != nil {
		return &agenthook.CodedError{Code: agenthook.ReasonPlanInvalid, Err: err}
	}
	return nil
}

func (r agentRepository) Receipts(ctx context.Context) ([]agenthook.Record, error) {
	store, err := appflows.RunEvidenceStore(ctx, r.root)
	if err != nil {
		return nil, err
	}
	// The log comes first, so a run that is stored between the two reads counts as newer. Without
	// it the order of a damaged record is lost, and the record then counts as the newest.
	log, _ := readBoundedFile(filepath.Join(store.Dir, "log.jsonl"), 64<<20)
	snapshot, err := store.Read()
	if err != nil {
		return nil, err
	}
	if err := r.accountable(ctx); err != nil {
		return nil, err
	}
	return agenthook.DecodeRecords(log, snapshot, sessiontest.GoUnitDir(r.root), testTool()), nil
}

// accountable refuses a working tree that holds a submodule, an ignored nested repository or a
// tracked file Git was told not to look at. A receipt records the commit and the changed paths
// Git reports, so such a file may have changed since the run and the receipt would still look
// current. The same is true of an ignored file, but there the owner chose to count the receipt
// and to say that ignored files were not checked (AGT-V1-014, V1-5840).
func (r agentRepository) accountable(ctx context.Context) error {
	unbound := &agenthook.CodedError{Code: agenthook.ReasonReceiptsNotAccountable}
	list := []string{"ls-files", "--others", "--ignored", "--exclude-standard", "-z"}
	// --directory keeps Git out of large ignored trees, so a repository nested deeper in an
	// ignored directory is part of the ignored files that were not checked.
	outside, err := r.output(ctx, append(slices.Clone(list), "--directory", "--no-empty-directory", "--", ":(top)", ":(top,exclude).corvint")...)
	if err != nil {
		return err
	}
	own, err := r.output(ctx, append(slices.Clone(list), "--", ":(top).corvint")...)
	if err != nil {
		return err
	}
	for path := range strings.SplitSeq(string(outside)+string(own), "\x00") {
		if strings.HasSuffix(path, "/") {
			if _, err := os.Lstat(filepath.Join(r.root, filepath.FromSlash(path), ".git")); err == nil {
				return unbound
			}
		}
	}
	tracked, err := r.output(ctx, "ls-files", "--stage", "-v", "-z")
	if err != nil {
		return err
	}
	for entry := range strings.SplitSeq(strings.TrimSuffix(string(tracked), "\x00"), "\x00") {
		// H is a file Git compares with the index. 100 and 120 are a file and a symlink.
		if entry != "" && !strings.HasPrefix(entry, "H 100") && !strings.HasPrefix(entry, "H 120") {
			return unbound
		}
	}
	return nil
}

// agentBuffer keeps a child's output and fails the write that passes limit.
type agentBuffer struct {
	data  bytes.Buffer
	limit int
}

func (b *agentBuffer) Write(data []byte) (int, error) {
	if b.data.Len()+len(data) > b.limit {
		return 0, errors.New("the output is over the limit")
	}
	return b.data.Write(data)
}

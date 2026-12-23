// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"os/exec"
	"strings"

	"github.com/Beamfall/corvint/internal/gokernel"
	"github.com/Beamfall/corvint/internal/testrunner/killswitch"
)

// The step that settles each refusal of a review that repeating the same call cannot change
// (DMF-V1-010, RVE-V1-010).
const (
	reviewNextDirty           = "commit, ignore or remove the paths the message lists, then call again"
	reviewNextBaseUnknown     = "pass as base the full id of a commit this repository has; fetch the commit first if it is missing"
	reviewNextBaseNotAncestor = "pass as base a commit that is an ancestor of HEAD, such as the output of git merge-base origin/main HEAD"
	reviewNextShallow         = "fetch the full history with git fetch --unshallow, then call again"
	reviewNextGrafts          = "remove info/grafts from the Git directory, then call again"
	reviewNextSelection       = "correct or unset " + killswitch.Env + " in the server's environment, then restart corvint mcp"
	reviewNextTestCommands    = "correct the test command declaration the message names and commit it, then call again"
	reviewNextOwnership       = "run corvint mcp as the user that owns the repository"
	reviewNextWorkspace       = "run corvint review --base FULL_SHA --no-workspace in the repository"
	reviewNextWorkspaceFile   = "correct or remove the workspace declaration the message names, commit the change if the file is tracked, then call again"
)

// reviewNext is the step that settles err, the refusal a review wrote, or "" when the same call may
// succeed later. A refusal it does not know is one of those: it never claims that a call is hopeless
// without having seen why.
func reviewNext(ctx context.Context, in reviewInvocation, err error) string {
	var refusal *gokernel.Error
	if !errors.As(err, &refusal) {
		return ""
	}
	switch refusal.Code {
	case killswitch.CodeUnknown:
		return reviewNextSelection
	case "test-commands-invalid":
		return reviewNextTestCommands
	case "repository-ownership-refused":
		return reviewNextOwnership
	case "workspace-unsupported":
		return reviewNextWorkspace
	case "workspace-invalid":
		return reviewNextWorkspaceFile
	case reviewUnsupported:
	default:
		return ""
	}
	switch message := refusal.Message; {
	case strings.HasPrefix(message, "dirty worktree or status drift: "):
		return reviewNextDirty
	case message == "base must be an ancestor of target":
		return reviewNextBaseNotAncestor
	case message == "unsupported ancestry metadata: shallow":
		return reviewNextShallow
	case message == "unsupported ancestry metadata: info/grafts":
		return reviewNextGrafts
	case message == "git-read-failed":
		return reviewBaseNext(ctx, in)
	}
	return ""
}

// reviewBaseNext tells a base that Git cannot use from a Git read that failed for another reason:
// both reach the caller as git-read-failed. Only Git's own answer about the base settles it.
func reviewBaseNext(ctx context.Context, in reviewInvocation) string {
	git, err := exec.LookPath("git")
	if err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, affectedRevisionDeadline)
	defer cancel()
	commit := in.Base + "^{commit}"
	lookup := hermeticGitCommand(ctx, git, in.Root, "cat-file", "--batch-check")
	lookup.Stdin = strings.NewReader(commit + "\n")
	raw, err := lookup.Output()
	if err != nil {
		return ""
	}
	if strings.TrimSpace(string(raw)) == commit+" missing" {
		return reviewNextBaseUnknown
	}
	// Exit 1 is Git's answer "not an ancestor"; any other failure is no answer.
	var exit *exec.ExitError
	if err := hermeticGitCommand(ctx, git, in.Root, "merge-base", "--is-ancestor", commit, "HEAD").Run(); errors.As(err, &exit) && exit.ExitCode() == 1 {
		return reviewNextBaseNotAncestor
	}
	return ""
}

// reviewToolRefusal is err as the tool reports it: the command's refusal, without the advice to pass
// --no-workspace, which a tool call cannot carry. reviewNext names the command that takes it.
func reviewToolRefusal(err error) error {
	var refusal *gokernel.Error
	if !errors.As(err, &refusal) || refusal.Code != "workspace-unsupported" {
		return err
	}
	reported := *refusal
	reported.Message = strings.Replace(reported.Message, noWorkspaceHint("review"), "", 1)
	return &reported
}

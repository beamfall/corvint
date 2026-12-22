package mutate

import (
	"context"
	"errors"
	"os/exec"
	"time"

	"github.com/Beamfall/corvint/internal/groupreap"
)

// This file is the seam a sibling runner (internal/liveverify/pymutate) uses
// to judge claims on the same exported copy: the export directory, the
// sandbox prefix, the scratch reset, the bounded output, and the
// process-group kill are this package's and are reached only through these
// methods. Nothing here is used by the Go runner itself.

// Dir is the directory holding the exported revision, or "" when the host
// has no sandbox. The runner that
// mutates a file there must restore it after every mutant.
func (exported *Export) Dir() string { return exported.space.export }

// Unsandboxed is non-empty when the host has no sandbox, and says why; a
// sibling runner reports Unsupported with it and runs nothing, and Run
// refuses. Dir still holds the revision when the launcher refused to nest.
func (exported *Export) Unsandboxed() string { return exported.unsandboxed }

// Run executes argv inside the host sandbox from dir with exactly
// environment, after emptying the scratch directory, and kills the run's
// process group afterwards whatever happened. It reports the bounded
// combined output, whether the per-run timeout (not the caller's context)
// ended the run, and the command's error.
func (exported *Export) Run(ctx context.Context, timeout time.Duration, dir string, environment []string, argv ...string) (string, bool, error) {
	if exported.unsandboxed != "" {
		return exported.unsandboxed, false, errors.New("mutate: " + exported.unsandboxed)
	}
	if err := resetScratch(exported.space); err != nil {
		return err.Error(), false, err
	}
	commandCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	confined := append(append([]string{}, exported.space.prefix...), argv...)
	command := exec.CommandContext(commandCtx, confined[0], confined[1:]...)
	command.Dir = dir
	command.Env = environment
	output := &boundedBuffer{limit: outputLimit}
	command.Stdout, command.Stderr = output, output
	configureProcess(command)
	err := groupreap.Run(command)
	timedOut := commandCtx.Err() != nil && ctx.Err() == nil
	return output.String(), timedOut, err
}

// LauncherRefused reports whether output is nothing but the sandbox launcher's
// own refusal line (TCQ-V0-059, TCQ-V0-064). The launcher then exits 1, which
// a runner that reads verdicts from exit statuses must not take for its test
// tool's own status: nothing ran.
func LauncherRefused(output string) bool { return launcherRefused(output) != nil }

// Scratch is the one directory the sandbox lets a run write, emptied before
// every Run; a sibling runner points the interpreter's temporary files at it.
func (exported *Export) Scratch() string { return exported.space.scratch }

// PassthroughEnvironment copies the named host variables that are set.
func PassthroughEnvironment(names []string) []string { return passthroughEnvironment(names) }

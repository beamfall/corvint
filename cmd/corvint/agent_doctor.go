// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"io"
	"os"
	"os/exec"
	"slices"

	"github.com/Beamfall/corvint/internal/agenthook"
)

// runAgentDoctor is `corvint agent doctor` (AGT-V1-009). It only reads.
func runAgentDoctor(ctx context.Context, root string, args []string, stdout, stderr io.Writer) int {
	options, positionals, problem := agentOptions(args, []string{"--host", "--package", "--agent-version"}, []string{"--json"})
	switch {
	case problem != "":
	case len(positionals) != 0:
		problem = "agent doctor takes no argument"
	case options["--host"] != "" && !slices.Contains(agenthook.Hosts(), options["--host"]):
		problem = "--host is not claude-code, codex, opencode or pi"
	}
	if problem != "" {
		return agentRefuse(stderr, problem)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		emitError(stderr, argumentError("agent doctor needs the home directory: "+err.Error()))
		return 2
	}
	top := ""
	if root != "" {
		if top, err = resolveExplicitRoot(root); err != nil {
			emitError(stderr, err)
			return 2
		}
	} else if found, err := agentTopLevel(ctx, "."); err == nil {
		top = found
	}
	report := agenthook.Doctor{
		Version: version, Getenv: os.Getenv, Home: home, Root: top,
		Installed: func(command string) bool {
			_, err := exec.LookPath(command)
			return err == nil
		},
		PackageDirectory: options["--package"], Host: options["--host"], AgentVersion: options["--agent-version"],
	}.Run()
	if options["--json"] != "" {
		if code := agentEmit(stdout, stderr, report); code != 0 {
			return code
		}
	} else if _, err := io.WriteString(stdout, report.Text()); err != nil {
		emitError(stderr, err)
		return 2
	}
	if !report.OK {
		return 1
	}
	return 0
}

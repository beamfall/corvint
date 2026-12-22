// SPDX-License-Identifier: Apache-2.0

//go:build !darwin && !linux

package main

import (
	"os/exec"

	"github.com/Beamfall/corvint/internal/docsenvelope"
)

// runAgentPlanner runs command. When the command's context ends, the planner is asked to stop
// and is killed after agentPlannerGrace. Its descendants cannot be found on this platform.
func runAgentPlanner(command *exec.Cmd) error {
	docsenvelope.StopOnCancel(command, agentPlannerGrace)
	return command.Run()
}

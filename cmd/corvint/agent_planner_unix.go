// SPDX-License-Identifier: Apache-2.0

//go:build darwin || linux

package main

import (
	"os/exec"
	"syscall"
	"time"

	"github.com/Beamfall/corvint/internal/groupreap"
)

// runAgentPlanner runs command in a process group of its own and leaves nothing of it behind
// (AGT-V1-015). When the command's context ends, the planner is asked to stop, which makes it
// end the Git reads it leads in groups of their own. After agentPlannerGrace it is killed with
// them.
func runAgentPlanner(command *exec.Cmd) error {
	ended := make(chan struct{})
	defer close(ended)
	command.Cancel = func() error {
		err := command.Process.Signal(syscall.SIGTERM)
		time.AfterFunc(agentPlannerGrace, func() {
			select {
			case <-ended:
			default:
				killAgentPlanner(command)
			}
		})
		return err
	}
	_, err := groupreap.RunContained(command)
	return err
}

// killAgentPlanner kills the planner and its children, each with the process group it leads. The
// planner is stopped first: it can then start no child, and it cannot reap one, so each child's
// ID still names that child when the signal is sent, and a plain kill cannot reach another
// process. This holds because the planner does not ignore SIGCHLD: if it did, the kernel would
// reap an ended child at once and could give its ID away. RunContained kills the planner's own
// group.
func killAgentPlanner(command *exec.Cmd) {
	planner := command.Process.Pid
	if command.Process.Signal(syscall.SIGSTOP) != nil {
		return
	}
	// The stop takes effect a moment after the signal. A planner that ends instead is
	// RunContained's to clean up.
	for range 20 {
		table, err := groupreap.ReadProcessTable()
		if err != nil || table[planner].State == groupreap.StateZombie {
			break
		}
		if table[planner].State != groupreap.StateStopped {
			time.Sleep(time.Millisecond)
			continue
		}
		for _, child := range table {
			if child.PPID != planner {
				continue
			}
			if child.PGID == child.PID {
				_ = syscall.Kill(-child.PID, syscall.SIGKILL)
			}
			_ = syscall.Kill(child.PID, syscall.SIGKILL)
		}
		break
	}
	_ = command.Process.Kill()
}

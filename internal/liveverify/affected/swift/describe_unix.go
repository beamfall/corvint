// SPDX-License-Identifier: Apache-2.0

//go:build unix

package swift

import (
	"os/exec"
	"syscall"
)

// describeProcessGroup starts describe in a new session, so its process
// group is its own and it has no controlling terminal: manifest code cannot
// open the caller's terminal to print a prompt or control sequences outside
// the captured output (SATS-V0-766). The whole group is killed on timeout,
// so a toolchain child cannot outlive it.
func describeProcessGroup(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	command.Cancel = func() error {
		return syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
	}
}

// describeKillGroup kills what is left of describe's process group once
// describe has exited, successfully or not, so a manifest's background child
// does not outlive the plan.
func describeKillGroup(command *exec.Cmd) {
	if command.Process != nil {
		_ = syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
	}
}

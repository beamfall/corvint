// SPDX-License-Identifier: Apache-2.0

//go:build unix

package swift

import (
	"os/exec"
	"syscall"
)

// describeProcessGroup starts describe in its own process group and kills
// the whole group on timeout, so a toolchain child cannot outlive it.
func describeProcessGroup(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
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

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

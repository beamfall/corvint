// SPDX-License-Identifier: Apache-2.0

//go:build !unix

package swift

import "os/exec"

// describeProcessGroup leaves the default kill of the swift process alone;
// WaitDelay still bounds a child that holds the output open.
func describeProcessGroup(*exec.Cmd) {}

// describeKillGroup has no process group to kill.
func describeKillGroup(*exec.Cmd) {}

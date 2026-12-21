// SPDX-License-Identifier: Apache-2.0
package swift

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"syscall"
	"testing"
	"time"
)

// SATS-V0-766: SwiftPM runs a manifest in a process group of its own, so the
// group kill after describe does not reach the manifest's children; every
// one of them, in that group or in a new session, stops at the CPU limit it
// inherits.
func TestDescribeManifestChildrenStopAtTheCPULimit_SATSV0766(t *testing.T) {
	real := toolchainSwift()
	if real == "" {
		t.Skip("no swift on PATH")
	}
	previous := describeCPUSeconds
	describeCPUSeconds = 8
	t.Cleanup(func() { describeCPUSeconds = previous })
	manifest := `// swift-tools-version:5.9
import PackageDescription
import Darwin
func spawn(_ script: String, session: Bool) -> pid_t {
    var pid: pid_t = 0
    var attributes: posix_spawnattr_t? = nil
    posix_spawnattr_init(&attributes)
    if session { posix_spawnattr_setflags(&attributes, Int16(POSIX_SPAWN_SETSID)) }
    var actions: posix_spawn_file_actions_t? = nil
    posix_spawn_file_actions_init(&actions)
    posix_spawn_file_actions_addopen(&actions, 1, "/dev/null", O_WRONLY, 0)
    posix_spawn_file_actions_addopen(&actions, 2, "/dev/null", O_WRONLY, 0)
    let arguments = ["/bin/sh", "-c", script].map { strdup($0) } + [nil]
    posix_spawn(&pid, "/bin/sh", &actions, &attributes, arguments, nil)
    return pid
}
let background = spawn("while :; do :; done", session: false)
let escaped = spawn("while :; do :; done", session: true)
let package = Package(name: "P", targets: [.target(name: "B\(background)", path: "Sources/A"), .target(name: "E\(escaped)", path: "Sources/B")])
`
	work, err := os.MkdirTemp("", "corvint-swift-describe-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(work) })
	directory := filepath.Join(work, "package")
	writeTree(t, directory, map[string]string{"Package.swift": manifest, "Sources/A/A.swift": "", "Sources/B/B.swift": ""})
	stderr := captureDescribeStderr(t)
	output, ok := Language{swift: real}.runDescribe(context.Background(), directory, work)
	if !ok {
		t.Fatalf("describe failed; stderr:\n%s", stderr)
	}
	pids := map[string]int{}
	for _, match := range regexp.MustCompile(`"([BE])([1-9][0-9]*)"`).FindAllStringSubmatch(string(output), -1) {
		pids[match[1]], _ = strconv.Atoi(match[2])
	}
	if pids["B"] == 0 || pids["E"] == 0 {
		t.Fatalf("the manifest started no children:\n%s", output)
	}
	t.Cleanup(func() {
		syscall.Kill(pids["B"], syscall.SIGKILL)
		syscall.Kill(pids["E"], syscall.SIGKILL)
	})
	gone := func(pid int, within time.Duration) bool {
		for deadline := time.Now().Add(within); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
			if syscall.Kill(pid, 0) != nil {
				return true
			}
		}
		return false
	}
	// The limit counts CPU time, and a loaded or niced host gives a spinner
	// a fraction of the wall clock, so the wait is generous.
	within := 120 * time.Second
	if !gone(pids["B"], within) {
		out, _ := exec.Command("/bin/ps", "-o", "pid,ppid,pgid,stat,time,command", "-p", strconv.Itoa(pids["B"])).CombinedOutput()
		t.Errorf("a manifest child in the manifest's process group ran past the CPU limit:\n%s", out)
	}
	if !gone(pids["E"], within) {
		out, _ := exec.Command("/bin/ps", "-o", "pid,ppid,pgid,stat,time,command", "-p", strconv.Itoa(pids["E"])).CombinedOutput()
		t.Errorf("a manifest child in a new session ran past the CPU limit:\n%s", out)
	}
}

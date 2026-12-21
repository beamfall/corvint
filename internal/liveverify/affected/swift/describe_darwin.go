// SPDX-License-Identifier: Apache-2.0
package swift

import (
	"os"
	"strconv"
)

// describeSandboxExec is the macOS sandbox runner describe runs under.
const describeSandboxExec = "/usr/bin/sandbox-exec"

// describeWritable names extra paths the describe sandbox lets the toolchain
// write; only tests set it, for a fake toolchain's record file.
var describeWritable []string

// describeUnconfined is read only off macOS, where describe has no sandbox.
var describeUnconfined bool

// describeSandbox wraps describe in a sandbox that denies the network and any
// write outside work (SATS-V0-766). SwiftPM recreates its ~/.swiftpm links
// from the account's home directory whatever HOME says, so without the
// sandbox describe does not run and the caller keeps the static scan.
// SwiftPM's own manifest sandbox cannot nest inside this one, so it is
// turned off; this sandbox is the stricter of the two.
func describeSandbox(swift string, arguments []string, work string) (string, []string, bool) {
	if _, err := os.Stat(describeSandboxExec); err != nil {
		return "", nil, false
	}
	writable := `(subpath ` + strconv.Quote(work) + `) (literal "/dev/null") (literal "/dev/tty") (literal "/dev/dtracehelper")`
	for _, extra := range describeWritable {
		writable += ` (subpath ` + strconv.Quote(extra) + `)`
	}
	profile := `(version 1)(allow default)(deny network*)(deny file-write* (require-not (require-any ` + writable + `)))`
	wrapped := append([]string{"-p", profile, swift, arguments[0], "--disable-sandbox"}, arguments[1:]...)
	return describeSandboxExec, wrapped, true
}

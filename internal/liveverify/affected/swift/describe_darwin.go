// SPDX-License-Identifier: Apache-2.0
package swift

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// describeSandboxExec is the macOS sandbox runner describe runs under.
const describeSandboxExec = "/usr/bin/sandbox-exec"

// describeWritable names extra paths the describe sandbox lets the toolchain
// write; only tests set it, for a fake toolchain's record file.
var describeWritable []string

// describeUnconfined is read only off macOS, where describe has no sandbox.
var describeUnconfined bool

// describeSupported reports whether describe can run here: on macOS only
// under sandbox-exec, so without it the caller keeps the static scan and
// writes no temporary copy.
func describeSupported() bool {
	_, err := os.Stat(describeSandboxExec)
	return err == nil
}

// describeSandbox wraps describe in a sandbox that denies the network, any
// write outside work and any read of file contents under the users' home
// directories or the temporary directory other than work and the toolchain
// (SATS-V0-766). Manifest code runs in that process, and what it reads can
// return in target names and so in the plan, so a credential file stays out
// of its reach. SwiftPM recreates its ~/.swiftpm links from the account's
// home directory whatever HOME says, so without the sandbox describe does
// not run and the caller keeps the static scan. SwiftPM's own manifest
// sandbox cannot nest inside this one, so it is turned off; this sandbox is
// the stricter of the two.
func describeSandbox(swift string, arguments []string, work string) (string, []string, bool) {
	if !describeSupported() {
		return "", nil, false
	}
	writable := `(subpath ` + strconv.Quote(work) + `) (literal "/dev/null") (literal "/dev/tty") (literal "/dev/dtracehelper")`
	readable := `(subpath ` + strconv.Quote(work) + `)`
	for _, extra := range describeWritable {
		writable += ` (subpath ` + strconv.Quote(extra) + `)`
		readable += ` (subpath ` + strconv.Quote(extra) + `)`
	}
	private := []string{"/Users"}
	for _, directory := range []string{os.Getenv("HOME"), os.TempDir()} {
		if resolved, err := filepath.EvalSymlinks(directory); err == nil {
			directory = resolved
		}
		if filepath.IsAbs(directory) && filepath.Dir(directory) != directory {
			private = append(private, directory)
		}
	}
	// A toolchain installed inside one of those directories stays readable:
	// the directory that holds its usr/bin/swift. Only that layout counts,
	// so a swift elsewhere under a home directory opens nothing more, and one
	// outside them (/usr/bin, Xcode) is readable already.
	if resolved, err := filepath.EvalSymlinks(swift); err == nil && strings.HasSuffix(resolved, "/usr/bin/swift") {
		toolchain := filepath.Dir(filepath.Dir(filepath.Dir(resolved)))
		for _, directory := range private {
			if inside, err := filepath.Rel(directory, toolchain); err == nil && inside != "." && filepath.IsLocal(inside) {
				readable += ` (subpath ` + strconv.Quote(toolchain) + `)`
				break
			}
		}
	}
	denied := ""
	for _, directory := range private {
		denied += ` (subpath ` + strconv.Quote(directory) + `)`
	}
	profile := `(version 1)(allow default)(deny network*)` +
		`(deny file-write* (require-not (require-any ` + writable + `)))` +
		`(deny file-read-data (require-all (require-any` + denied + `) (require-not (require-any ` + readable + `))))`
	wrapped := append([]string{"-p", profile, swift, arguments[0], "--disable-sandbox"}, arguments[1:]...)
	return describeSandboxExec, wrapped, true
}

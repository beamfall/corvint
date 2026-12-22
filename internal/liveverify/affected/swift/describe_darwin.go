// SPDX-License-Identifier: Apache-2.0
package swift

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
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

// describeSystemReadable lists what describe may read besides its own
// directory and the toolchain: the system, the developer tools, the Xcode
// license preferences, the dyld and xcode-select state under /private/var/db,
// and xcrun's lookup cache, without which each xcrun call rescans the
// developer directory.
const describeSystemReadable = `(literal "/") (subpath "/System") (subpath "/usr") (subpath "/bin") (subpath "/sbin") (subpath "/dev") ` +
	`(subpath "/Library/Developer") (subpath "/Library/Preferences") (subpath "/private/var/db") ` +
	describeXcrunCacheFilter

// describeXcrunCacheFilter lets xcrun read and refresh its lookup cache, which
// it keeps outside describe's directory whatever TMPDIR says.
const describeXcrunCacheFilter = `(regex #"` + describeXcrunCache + `")`

// describeSandbox wraps describe in a sandbox that denies the network, any
// write outside work but to xcrun's lookup cache, and any read of file contents outside work, the
// toolchain, the developer directory and the system (SATS-V0-766). Manifest
// code runs in that process, and what it reads can return in target names
// and so in the plan, so no file of the user's stays in its reach. SwiftPM
// recreates its ~/.swiftpm links from the account's home directory whatever
// HOME says, so without the sandbox describe does not run and the caller
// keeps the static scan. SwiftPM's own manifest sandbox cannot nest inside
// this one, so it is turned off; this sandbox is the stricter of the two.
func describeSandbox(swift string, arguments []string, work string) (string, []string, bool) {
	if !describeSupported() {
		return "", nil, false
	}
	writable := `(subpath ` + strconv.Quote(work) + `) (literal "/dev/null") (literal "/dev/dtracehelper") ` + describeXcrunCacheFilter
	readable := describeSystemReadable + ` (subpath ` + strconv.Quote(work) + `)`
	for _, extra := range describeWritable {
		writable += ` (subpath ` + strconv.Quote(extra) + `)`
		readable += ` (subpath ` + strconv.Quote(extra) + `)`
	}
	for _, directory := range describeToolchainDirectories(swift) {
		readable += ` (subpath ` + strconv.Quote(directory) + `)`
	}
	// Signals reach only processes in this sandbox, describe's own tree, so a
	// manifest cannot stop the planner or another job of the same user.
	profile := `(version 1)(allow default)(deny network*)(deny signal)(allow signal (target same-sandbox))` +
		`(deny file-write* (require-not (require-any ` + writable + `)))` +
		`(deny file-read-data (require-not (require-any ` + readable + `)))`
	// SwiftPM runs the manifest in a process group of its own, and a manifest
	// child can start a new session, so the group kill that follows describe
	// does not reach every descendant, and the sandbox cannot refuse a fork to
	// the manifest alone. Every descendant inherits this CPU limit, so none
	// computes past describe's timeout, and the profile keeps any survivor
	// from the network, the user's files and other processes. $0 and "$@"
	// carry swift and its arguments, never shell text.
	limit := "ulimit -t " + strconv.Itoa(describeCPUSeconds) + ` && exec "$0" "$@"`
	wrapped := append([]string{"-p", profile, "/bin/sh", "-c", limit, swift, arguments[0], "--disable-sandbox"}, arguments[1:]...)
	return describeSandboxExec, wrapped, true
}

// describeToolchainDirectories names the directories describe's toolchain is
// read from: the root that holds the resolved swift's usr/bin/swift, and the
// developer directory xcrun uses, widened to
// its enclosing .app bundle. A directory that is the root or holds the home
// directory is left out, so an odd layout opens no user files; describe then
// fails and the static scan applies.
// describeDeveloperDirectory is the developer directory xcrun uses:
// DEVELOPER_DIR, else what xcode-select reports, else the link xcode-select
// keeps (/var/select/developer_dir on macOS 14 and later,
// /var/db/xcode_select_link before). It is "" when none names one.
func describeDeveloperDirectory() string {
	if developer := os.Getenv("DEVELOPER_DIR"); developer != "" {
		return developer
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "/usr/bin/xcode-select", "-p")
	command.Env = []string{"PATH=/usr/bin:/bin"}
	if output, err := command.Output(); err == nil {
		if developer := strings.TrimSpace(string(output)); filepath.IsAbs(developer) {
			return developer
		}
	}
	for _, link := range []string{"/private/var/select/developer_dir", "/private/var/db/xcode_select_link"} {
		if developer, err := os.Readlink(link); err == nil && filepath.IsAbs(developer) {
			return developer
		}
	}
	return ""
}

func describeToolchainDirectories(swift string) []string {
	var directories []string
	if resolved, err := filepath.EvalSymlinks(swift); err == nil && strings.HasSuffix(resolved, "/usr/bin/swift") {
		directories = append(directories, filepath.Dir(filepath.Dir(filepath.Dir(resolved))))
	}
	if resolved, err := filepath.EvalSymlinks(describeDeveloperDirectory()); err == nil {
		if index := strings.Index(resolved, ".app/"); index >= 0 {
			resolved = resolved[:index+len(".app")]
		}
		directories = append(directories, resolved)
	}
	home, _ := filepath.EvalSymlinks(os.Getenv("HOME"))
	kept := directories[:0]
	for _, directory := range directories {
		if !filepath.IsAbs(directory) || filepath.Dir(directory) == directory {
			continue
		}
		if home != "" {
			if inside, err := filepath.Rel(directory, home); err == nil && filepath.IsLocal(inside) {
				continue
			}
		}
		kept = append(kept, directory)
	}
	return kept
}

// toolchainShim and toolchainXcrun are the /usr/bin shim that runs the
// selected toolchain's swift, and the tool that finds it; tests replace both.
var (
	toolchainShim  = "/usr/bin/swift"
	toolchainXcrun = "/usr/bin/xcrun"
)

// toolchainCompilerIdentity names the compiler the /usr/bin/swift shim runs:
// the shim and the xcode-select choice stay the same when Xcode or the
// Command Line Tools update in place, so the graph cache also keys on the
// path, size and modification time of the swift and swift-frontend xcrun
// finds. It returns nil for a swift that is not the shim, which ToolchainIdentity
// already names by its own file (SATS-V0-766).
func toolchainCompilerIdentity(resolved string) []string {
	if resolved != toolchainShim {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, toolchainXcrun, "--no-cache", "--find", "swift") //nolint:gosec // G204: a fixed tool and fixed arguments, no shell.
	command.Env = []string{"PATH=/usr/bin:/bin"}
	for _, name := range []string{"DEVELOPER_DIR", "TOOLCHAINS", "SDKROOT"} {
		if value, set := os.LookupEnv(name); set {
			command.Env = append(command.Env, name+"="+value)
		}
	}
	output, err := command.Output()
	compiler := strings.TrimSpace(string(output))
	if err != nil || !filepath.IsAbs(compiler) {
		return []string{"compiler=unknown"}
	}
	identity := []string{"compiler=" + compiler}
	for _, name := range []string{compiler, filepath.Join(filepath.Dir(compiler), "swift-frontend")} {
		if resolved, err := filepath.EvalSymlinks(name); err == nil {
			identity = append(identity, "compiler-file="+resolved)
			identity = append(identity, toolchainFileIdentity(resolved)...)
		}
	}
	return identity
}

// SPDX-License-Identifier: Apache-2.0
package swift

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Beamfall/corvint/internal/execfile"
	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/cfamily"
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
    let arguments: [UnsafeMutablePointer<CChar>?] = [strdup("/bin/sh"), strdup("-c"), strdup(script), nil]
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

// SATS-V0-766: on a host whose xcrun cache is empty, xcrun asks xcodebuild
// for the toolchain, which loads frameworks /System links into
// /Library/Apple/System; the describe sandbox lets that lookup finish.
func TestDescribeSandboxFindsTheToolchainWithoutTheXcrunCache_SATSV0766(t *testing.T) {
	lookup := []string{"--no-cache", "--sdk", "macosx", "--find", "swift"}
	want, err := exec.Command(toolchainXcrun, lookup...).Output()
	if err != nil {
		t.Skip("xcrun finds no swift outside the sandbox")
	}
	work, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(work, "lookup")
	if err := execfile.WriteFile(script, []byte("#!/bin/sh\nexec "+toolchainXcrun+" "+strings.Join(lookup, " ")+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	name, arguments, ok := describeSandbox(script, []string{"package"}, work)
	if !ok {
		t.Skip("no sandbox-exec")
	}
	command := exec.Command(name, arguments...)
	command.Env = append(describeEnvironment(), "HOME="+work, "TMPDIR="+work+"/")
	var stderr strings.Builder
	command.Stderr = &stderr
	output, err := command.Output()
	if err != nil || string(output) != string(want) {
		t.Fatalf("xcrun in the describe sandbox found %q, want %q: %v\n%s", output, want, err, stderr.String())
	}
}

// describeSessionHelper is the variable that turns the test binary into a
// fake swift that records its session id in the file the variable names.
const describeSessionHelper = "CORVINT_DESCRIBE_SESSION_RECORD"

// TestDescribeSessionHelper is not a test: run as describe's swift, it
// records the session it runs in.
func TestDescribeSessionHelper(t *testing.T) {
	record := os.Getenv(describeSessionHelper)
	if record == "" {
		return
	}
	session, err := syscall.Getsid(0)
	if err != nil {
		os.Exit(2)
	}
	if err := os.WriteFile(record, []byte(strconv.Itoa(session)), 0o600); err != nil {
		os.Exit(3)
	}
	os.Stdout.WriteString("{}\n")
	os.Exit(0)
}

// SATS-V0-766: describe runs in a session of its own, so manifest code has
// no controlling terminal and cannot write to the caller's, and the sandbox
// grants no write to /dev/tty.
func TestDescribeRunsWithoutTheCallersTerminal_SATSV0766(t *testing.T) {
	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	previous, previousUnconfined := describeWritable, describeUnconfined
	describeWritable, describeUnconfined = []string{directory}, true
	t.Cleanup(func() { describeWritable, describeUnconfined = previous, previousUnconfined })
	record := filepath.Join(directory, "session")
	script := "#!/bin/sh\nexec env " + describeSessionHelper + "=" + strconv.Quote(record) + " " + strconv.Quote(binary) + " -test.run='^TestDescribeSessionHelper$'\n"
	executable := filepath.Join(directory, "swift")
	if err := execfile.WriteFile(executable, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, ok := (Language{swift: executable}).runDescribe(context.Background(), directory, t.TempDir()); !ok {
		t.Fatal("describe failed")
	}
	body, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	own, err := syscall.Getsid(0)
	if err != nil {
		t.Fatal(err)
	}
	if session, err := strconv.Atoi(string(body)); err != nil || session == own {
		t.Fatalf("describe ran in session %q, the caller's is %d", body, own)
	}
	_, arguments, ok := describeSandbox(executable, []string{"package", "describe"}, directory)
	if !ok {
		t.Skip("no sandbox on this host")
	}
	for _, argument := range arguments {
		if regexp.MustCompile(`\(literal "/dev/tty"\)`).MatchString(argument) {
			t.Fatalf("the sandbox profile grants /dev/tty: %s", argument)
		}
	}
}

// inDescribeSandbox runs a shell script with the name as $name under the
// profile describe gets. The script takes swift's place.
func inDescribeSandbox(t *testing.T, script, name string) error {
	t.Helper()
	work, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(work, "script")
	if err := os.WriteFile(file, []byte("name=${2:-"+filepath.Join(work, "own")+"}\n"+script+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	command, arguments, ok := describeSandbox("/bin/sh", []string{file, name}, work)
	if !ok {
		t.Skip("no sandbox on this host")
	}
	for _, argument := range arguments {
		writes, _, found := strings.Cut(argument, "(deny file-read-data")
		if found && (strings.Contains(writes, "xcrun") || strings.Contains(writes, "/Library/")) {
			t.Errorf("the write clause names more than describe's own directory: %s", writes)
		}
	}
	return exec.Command(command, arguments...).Run()
}

// SATS-V0-766: the profile lets describe read xcrun's lookup cache and write
// neither it nor the temporary file xcrun would replace it with, since that
// file names the tools every later xcrun of the user runs.
func TestDescribeCannotWriteTheXcrunCache_SATSV0766(t *testing.T) {
	const write = `: > "$name"`
	if err := inDescribeSandbox(t, write, ""); err != nil {
		t.Fatalf("the sandbox refused a write below its work directory: %v", err)
	}
	output, err := exec.Command("/usr/bin/getconf", "DARWIN_USER_TEMP_DIR").Output()
	if err != nil {
		t.Fatal(err)
	}
	directory, err := filepath.EvalSymlinks(strings.TrimSpace(string(output)))
	if err != nil {
		t.Fatal(err)
	}
	// The name has the form of xcrun's temporary file and is this test's own.
	temporary := filepath.Join(directory, "xcrun_db-"+strconv.Itoa(10_000_000+os.Getpid()))
	if _, err := os.Lstat(temporary); !os.IsNotExist(err) {
		t.Skipf("%s exists: %v", temporary, err)
	}
	if err := inDescribeSandbox(t, write, temporary); err == nil {
		_ = os.Remove(temporary)
		t.Errorf("the sandbox let describe write %s", temporary)
	}
}

// SATS-V0-766: below /Library/Apple the profile lets describe read
// MobileDevice.framework and Mercury.framework, which xcodebuild loads, and
// nothing beside them.
func TestDescribeReadsOnlyTwoFrameworksBelowLibraryApple_SATSV0766(t *testing.T) {
	const read = `exec /bin/cat "$name" > /dev/null`
	const frameworks = "/Library/Apple/System/Library/PrivateFrameworks/"
	const property = ".framework/Resources/Info.plist"
	allowed := map[string]bool{}
	for _, name := range []string{"MobileDevice", "Mercury"} {
		file := frameworks + name + property
		allowed[file] = true
		if _, err := os.ReadFile(file); err != nil {
			t.Skipf("no %s.framework on this host: %v", name, err)
		}
		if err := inDescribeSandbox(t, read, file); err != nil {
			t.Errorf("the sandbox refused to read %s.framework: %v", name, err)
		}
	}
	files, err := filepath.Glob(frameworks + "*" + property)
	if err != nil {
		t.Fatal(err)
	}
	siblings := 0
	for _, file := range files {
		if _, err := os.ReadFile(file); err != nil || allowed[file] {
			continue
		}
		siblings++
		if err := inDescribeSandbox(t, read, file); err == nil {
			t.Errorf("the sandbox let describe read %s", file)
		}
	}
	if siblings == 0 {
		t.Skip("no other framework beside the two on this host")
	}
}

// SATS-V0-770: with the real toolchain, one C target makes describe hand the
// local package back to the scanner, which cannot read its product list. The
// change still reaches the test behind the product, as it does without it.
func TestDescribeFallbackReachesUnreadProducts_SATSV0770(t *testing.T) {
	language := Described()
	if language.swift == "" {
		t.Skip("no Swift toolchain")
	}
	for name, extra := range map[string]string{"all Swift": "", "with a C target": ".target(name: \"CPart\"), "} {
		root := productFixture(t, `.product(name: "P", package: "Local")`, localPath, "")
		writeTree(t, root, map[string]string{
			"Sources/ObjC/O.swift": "public let o = 1\n",
			"Local/Package.swift": "// swift-tools-version:5.9\nimport PackageDescription\nlet names = [\"Inner\"]\nlet package = Package(name: \"LocalName\", products: [.library(name: \"P\", targets: names)], targets: [" +
				extra + ".target(name: \"Inner\"), .testTarget(name: \"InnerTests\", dependencies: [\"Inner\"])])\n",
			"Package.swift": "// swift-tools-version:5.9\n" + readFixture(t, root, "Package.swift"),
		})
		if err := os.RemoveAll(filepath.Join(root, "Sources/ObjC/include")); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(filepath.Join(root, "Sources/ObjC/O.m")); err != nil {
			t.Fatal(err)
		}
		if extra != "" {
			writeTree(t, root, map[string]string{"Local/Sources/CPart/include/C.h": "int c(void);\n", "Local/Sources/CPart/C.c": "int c(void) { return 1; }\n"})
		}
		graph, err := affected.Build(context.Background(), root, language, cfamily.New())
		if err != nil {
			t.Fatal(err)
		}
		plan := affected.Select(graph, []string{"Local/Sources/Inner/I.swift"})
		selected := slices.ContainsFunc(plan.Selected, func(selection affected.Selection) bool { return selection.UnitID == "swift:spm:./KitTests" })
		if !selected {
			t.Errorf("%s: KitTests is missing from %+v, unknown %+v", name, plan.Selected, plan.Unknown)
		}
		// The scanner's entry shows which of the two read the package.
		if scanned := bears(plan, FrontierUnresolvedDependency); scanned != (extra != "") {
			t.Errorf("%s: unknown %+v", name, plan.Unknown)
		}
	}
}

// SPDX-License-Identifier: Apache-2.0
package swift

import (
	"bytes"
	"context"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Beamfall/corvint/internal/execfile"
	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// writeTree writes files under root.
func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// unitsByID returns the plugin's units of root keyed by id.
func unitsByID(t *testing.T, language Language, root string) (map[string]affected.Unit, []string) {
	t.Helper()
	result, err := language.Units(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	units := map[string]affected.Unit{}
	for _, unit := range result.Units {
		units[unit.ID] = unit
	}
	return units, result.Frontier
}

// edges returns a unit's import edges, test imports included.
func edges(unit affected.Unit) []string {
	return append(append([]string{}, unit.Imports...), unit.TestImports...)
}

// SATS-V0-765: an outer package whose target compiles a nested package's
// sources is an ordinary layout across packages, so both targets keep only
// the generic overlap entry, not the package-wide one.
func TestCrossPackageOverlapIsNotPackageWide_SATSV0765(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"Package.swift":                    "import PackageDescription\nlet package = Package(name: \"Outer\", targets: [.target(name: \"Outer\", path: \"Nested/Sources/Inner\")])\n",
		"Nested/Package.swift":             "import PackageDescription\nlet package = Package(name: \"Nested\", targets: [.target(name: \"Inner\")])\n",
		"Nested/Sources/Inner/Inner.swift": "public let inner = 1\n",
	})
	units, _ := unitsByID(t, Language{}, root)
	seen := 0
	for id, unit := range units {
		if id != "swift:spm:./Outer" && id != "swift:spm:Nested/Inner" {
			continue
		}
		seen++
		if slices.Contains(unit.Frontier, FrontierPackageOverlap) {
			t.Errorf("%s bears the package overlap entry across packages: %q", id, unit.Frontier)
		}
	}
	if seen != 2 {
		t.Fatalf("units %v, want swift:spm:./Outer and swift:spm:Nested/Inner", slices.Sorted(maps.Keys(units)))
	}
}

// SATS-V0-765: two targets of one package that share a path bear the
// package overlap entry even when a target of an outer package claimed that
// path first, and the outer target keeps only the generic entry.
func TestPackageOverlapSurvivesAnEarlierOuterClaim_SATSV0765(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"Package.swift":         "import PackageDescription\nlet package = Package(name: \"Outer\", targets: [.target(name: \"Outer\", path: \"Nested/Shared\")])\n",
		"Nested/Package.swift":  "import PackageDescription\nlet package = Package(name: \"Nested\", targets: [.target(name: \"A\", path: \"Shared\"), .target(name: \"B\", path: \"Shared\")])\n",
		"Nested/Shared/X.swift": "public let x = 1\n",
	})
	units, _ := unitsByID(t, Language{}, root)
	for id, want := range map[string][]string{
		"swift:spm:./Outer":  {FrontierOverlappingMembership},
		"swift:spm:Nested/A": {FrontierOverlappingMembership, FrontierPackageOverlap},
		"swift:spm:Nested/B": {FrontierOverlappingMembership, FrontierPackageOverlap},
	} {
		unit, ok := units[id]
		if !ok {
			t.Fatalf("no unit %s in %v", id, slices.Sorted(maps.Keys(units)))
		}
		if !slices.Equal(unit.Frontier, want) {
			t.Errorf("%s frontier %q, want %q", id, unit.Frontier, want)
		}
	}
}

// SATS-V0-765: two SwiftPM targets compiling one path bear the package
// overlap entry; a SwiftPM launcher that locates a built product but names
// no executable bears the unresolved-launch entry, while one that names its
// executable target links it and bears nothing.
func TestPackageWideEntries_SATSV0765(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"Overlap/Package.swift": `import PackageDescription
let package = Package(name: "Overlap", targets: [
    .target(name: "A", path: "Shared"), .target(name: "B", path: "Shared"),
    .testTarget(name: "ATests", dependencies: ["A"]),
])
`,
		"Overlap/Shared/S.swift":         "public let s = 1\n",
		"Overlap/Tests/ATests/A.swift":   "import XCTest\n@testable import A\nfinal class ATests: XCTestCase { func testA() {} }\n",
		"Launch/Package.swift":           "import PackageDescription\nlet package = Package(name: \"Launch\", targets: [.testTarget(name: \"LTests\")])\n",
		"Launch/Tests/LTests/L.swift":    "import XCTest\nfinal class LTests: XCTestCase {\n  func testRun() throws {\n    let process = Process()\n    process.executableURL = productsDirectory.appendingPathComponent(name)\n  }\n}\n",
		"Linked/Package.swift":           "import PackageDescription\nlet package = Package(name: \"Linked\", targets: [.executableTarget(name: \"tool\"), .testTarget(name: \"KTests\")])\n",
		"Linked/Sources/tool/main.swift": "print(1)\n",
		"Linked/Tests/KTests/K.swift":    "import XCTest\nfinal class KTests: XCTestCase {\n  func testRun() throws {\n    let process = Process()\n    process.executableURL = productsDirectory.appendingPathComponent(\"tool\")\n  }\n}\n",
	})
	units, _ := unitsByID(t, Language{}, root)
	for id, want := range map[string][]string{
		"swift:spm:Overlap/A":     {FrontierOverlappingMembership, FrontierPackageOverlap},
		"swift:spm:Overlap/B":     {FrontierOverlappingMembership, FrontierPackageOverlap},
		"swift:spm:Launch/LTests": {FrontierUnresolvedLaunch},
		"swift:spm:Linked/KTests": nil,
	} {
		if got := units[id].Frontier; !slices.Equal(got, want) {
			t.Errorf("%s frontier %q, want %q", id, got, want)
		}
	}
	if !slices.Contains(edges(units["swift:spm:Linked/KTests"]), "swift:spm:Linked/tool") {
		t.Errorf("KTests does not link tool: %q", edges(units["swift:spm:Linked/KTests"]))
	}
	for _, entry := range []string{FrontierPackageOverlap, FrontierUnresolvedLaunch, FrontierNonTestTargetTests, FrontierDynamicTestDiscovery} {
		if !PackageWideEntry(entry) {
			t.Errorf("%s is not package-wide", entry)
		}
	}
	if PackageWideEntry(FrontierOverlappingMembership) {
		t.Error("generic overlap is package-wide")
	}
	if directory, ok := PackageDirectory("swift:spm:./A"); !ok || directory != "." {
		t.Errorf("PackageDirectory = %q %v", directory, ok)
	}
}

// computedManifest declares its targets through a map the scanner cannot
// read, so only SwiftPM's describe resolves it.
const computedManifest = `// swift-tools-version: 5.9
import PackageDescription
let names = ["A"]
let package = Package(name: "Computed", targets: names.map { .target(name: $0) } + [
    .testTarget(name: "ATests", dependencies: ["A"]),
])
`

const computedDescribe = `{"name": "Computed", "path": "/ignored", "products": [],
 "targets": [
  {"name": "ATests", "path": "Tests/ATests", "type": "test", "sources": ["ATests.swift"], "target_dependencies": ["A"], "product_dependencies": []},
  {"name": "A", "path": "Sources/A", "type": "library", "sources": ["A.swift"], "target_dependencies": [], "product_dependencies": []}
 ]}`

// fakeSwift writes an executable that records its arguments, the paths it
// was given through the environment, and the non-empty files of its
// --package-path, then prints output and exits with code. Its record
// directory is writable inside the macOS describe sandbox.
func fakeSwift(t *testing.T, output string, code int) (string, string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("a shell script stands in for swift")
	}
	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	previous, previousUnconfined := describeWritable, describeUnconfined
	describeWritable, describeUnconfined = []string{directory}, true
	t.Cleanup(func() { describeWritable, describeUnconfined = previous, previousUnconfined })
	record := filepath.Join(directory, "record")
	payload := filepath.Join(directory, "payload")
	if err := os.WriteFile(payload, []byte(output), 0o644); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\necho \"$@\" > '" + record + "'\necho \"HOME=$HOME XDG_CACHE_HOME=$XDG_CACHE_HOME CLANG_MODULE_CACHE_PATH=$CLANG_MODULE_CACHE_PATH TMPDIR=$TMPDIR\" >> '" + record + "'\nwhile [ $# -gt 0 ]; do if [ \"$1\" = --package-path ]; then (cd \"$2\" && find . -type f -size +0 | sort) >> '" + record + "'; fi; shift; done\ncat '" + payload + "'\nexit " + string(rune('0'+code)) + "\n"
	executable := filepath.Join(directory, "swift")
	if err := execfile.WriteFile(executable, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return executable, record
}

// SATS-V0-766: with a toolchain, a manifest the scanner cannot read is
// resolved through describe, run on a copy outside the repository with a
// temporary scratch path and no manifest cache; the copy keeps manifest
// content and empties every other Swift file.
func TestDescribedPackage_SATSV0766(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"Package.swift":             computedManifest,
		"Sources/A/A.swift":         "public let a = 1\n",
		"Tests/ATests/ATests.swift": "import XCTest\n@testable import A\nfinal class ATests: XCTestCase { func testA() {} }\n",
	})
	_, scanned := unitsByID(t, Language{}, root)
	if !slices.Contains(scanned, FrontierManifestUnresolved) {
		t.Fatalf("scanner resolved the computed manifest: %q", scanned)
	}
	executable, record := fakeSwift(t, computedDescribe, 0)
	units, frontier := unitsByID(t, Language{swift: executable}, root)
	if slices.Contains(frontier, FrontierManifestUnresolved) {
		t.Fatalf("described package still unresolved: %q", frontier)
	}
	tests := units["swift:spm:./ATests"]
	if !slices.Equal(tests.Tests, []string{"Tests/ATests/ATests.swift"}) || !slices.Contains(edges(tests), "swift:spm:./A") {
		t.Fatalf("ATests %+v", tests)
	}
	recorded, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(recorded)), "\n")
	args := strings.Fields(lines[0])
	scratch := args[slices.Index(args, "--scratch-path")+1]
	work := filepath.Dir(scratch)
	if strings.HasPrefix(scratch, root) || !strings.Contains(lines[0], "--manifest-cache none describe --type json") {
		t.Fatalf("describe args %q", lines[0])
	}
	// Every path SwiftPM and the toolchain write lies in the temporary
	// directory: SwiftPM's caches, configuration and security state, the
	// module cache, HOME and TMPDIR.
	for _, flag := range []string{"--cache-path", "--config-path", "--security-path"} {
		if index := slices.Index(args, flag); index < 0 || filepath.Dir(args[index+1]) != work {
			t.Fatalf("%s outside %s: %q", flag, work, lines[0])
		}
	}
	for _, variable := range strings.Fields(lines[1]) {
		name, value, _ := strings.Cut(variable, "=")
		if !strings.HasPrefix(value, work+string(filepath.Separator)) {
			t.Fatalf("%s=%q outside %s", name, value, work)
		}
	}
	if !slices.Equal(lines[2:], []string{"./Package.swift"}) {
		t.Fatalf("non-empty files in the copy %q, want only the manifest", lines[2:])
	}
	if _, err := os.Stat(work); !os.IsNotExist(err) {
		t.Fatalf("temporary describe directory kept: %v", err)
	}
}

// SATS-V0-766: a failing describe, output that is not the package JSON, or a
// described source the repository lacks leaves the static scan.
func TestDescribeFailureFallsBack_SATSV0766(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"Package.swift":             "import PackageDescription\nlet package = Package(name: \"P\", targets: [.target(name: \"A\"), .testTarget(name: \"ATests\", dependencies: [\"A\"])])\n",
		"Sources/A/A.swift":         "public let a = 1\n",
		"Tests/ATests/ATests.swift": "import XCTest\n@testable import A\nfinal class ATests: XCTestCase { func testA() {} }\n",
	})
	want, wantFrontier := unitsByID(t, Language{}, root)
	for name, fake := range map[string]struct {
		output string
		code   int
	}{
		"exit":    {computedDescribe, 1},
		"garbage": {"not json", 0},
		"missing": {strings.ReplaceAll(computedDescribe, `"A.swift"`, `"Gone.swift"`), 0},
		"plugin":  {strings.ReplaceAll(computedDescribe, `"library"`, `"plugin"`), 0},
	} {
		executable, _ := fakeSwift(t, fake.output, fake.code)
		got, frontier := unitsByID(t, Language{swift: executable}, root)
		if !slices.Equal(frontier, wantFrontier) || len(got) != len(want) {
			t.Fatalf("%s: frontier %q units %d, want %q %d", name, frontier, len(got), wantFrontier, len(want))
		}
		for id, unit := range want {
			if !slices.Equal(got[id].Tests, unit.Tests) || !slices.Equal(edges(got[id]), edges(unit)) {
				t.Fatalf("%s: %s %+v, want %+v", name, id, got[id], unit)
			}
		}
	}
}

// SATS-V0-766, invariant 4: a real describe leaves the repository, ignored
// files included, unmodified; on macOS it runs under a sandbox that denies
// the network, so a fetch would fail the plan back to the scanner.
func TestDescribeLeavesRepositoryUnmodified_SATSV0766(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("describe runs only under the macOS sandbox")
	}
	real := toolchainSwift()
	if real == "" {
		t.Skip("no swift on PATH")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"Package.swift":             computedManifest,
		"Sources/A/A.swift":         "public let a = 1\n",
		"Tests/ATests/ATests.swift": "import XCTest\n@testable import A\nfinal class ATests: XCTestCase { func testA() {} }\n",
		".gitignore":                ".build/\n",
		".build/keep":               "ignored\n",
	})
	git := func(args ...string) string {
		command := exec.Command("git", append([]string{"-C", root}, args...)...)
		command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("git %q: %v\n%s", args, err, output)
		}
		return string(output)
	}
	git("init", "-q")
	git("add", "-A")
	git("-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "maintenance.auto=false", "-c", "gc.auto=0", "commit", "-q", "-m", "fixture")
	before := git("status", "--porcelain", "--ignored", "--untracked-files=all")
	// Off macOS SwiftPM takes its home from HOME; describe must point it
	// into its own temporary directory, so this one stays empty. On macOS
	// the describe sandbox refuses every write outside that directory.
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	stderr := captureDescribeStderr(t)
	language := Language{swift: real}
	units, frontier := unitsByID(t, language, root)
	if slices.Contains(frontier, FrontierManifestUnresolved) || units["swift:spm:./A"].ID == "" {
		t.Fatalf("describe did not resolve the package: frontier %q\nstderr:\n%s", frontier, stderr)
	}
	if after := git("status", "--porcelain", "--ignored", "--untracked-files=all"); after != before {
		t.Fatalf("git status --ignored changed:\nbefore %q\nafter  %q", before, after)
	}
	if entries, err := os.ReadDir(filepath.Join(root, ".build")); err != nil || len(entries) != 1 {
		t.Fatalf(".build changed: %v %v", entries, err)
	}
	if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
		t.Fatalf("describe wrote to HOME: %v %v", entries, err)
	}
}

// SATS-V0-766: a described manifest, or any manifest variant of its
// package, that reads the environment, SwiftPM's Context or the file system
// may describe another package in the copy, so it stays unresolved.
func TestDescribedManifestReadsStayUnresolved_SATSV0766(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"context":      {"Package.swift": strings.Replace(computedManifest, "let names", "let gitState = Context.gitInformation\nlet names", 1)},
		"filemanager":  {"Package.swift": strings.Replace(computedManifest, "let names", "let listed = FileManager.default.subpaths(atPath: \"Sources\")\nlet names", 1)},
		"datacontents": {"Package.swift": strings.Replace(computedManifest, "let names", "let deps = (try? Data(contentsOf: URL(filePath: \"deps.json\"))) ?? Data()\nlet names", 1)},
		"stringurl":    {"Package.swift": strings.Replace(computedManifest, "let names", "let deps = (try? String(contentsOf: URL(filePath: \"deps.txt\"), encoding: .utf8)) ?? \"\"\nlet names", 1)},
		"posix":        {"Package.swift": strings.Replace(computedManifest, "let names", "let handle = fopen(\"deps.txt\", \"r\")\nlet names", 1)},
		"interpolated": {"Package.swift": strings.Replace(computedManifest, "let names", "let env = \"\\(ProcessInfo.processInfo.environment)\"\nlet names", 1)},
		"variant":      {"Package.swift": computedManifest, "Package@swift-5.9.swift": strings.Replace(computedManifest, "let names", "let env = ProcessInfo.processInfo.environment\nlet names", 1)},
	} {
		root := t.TempDir()
		files["Sources/A/A.swift"] = "public let a = 1\n"
		files["Tests/ATests/ATests.swift"] = "import XCTest\n@testable import A\nfinal class ATests: XCTestCase { func testA() {} }\n"
		writeTree(t, root, files)
		executable, _ := fakeSwift(t, computedDescribe, 0)
		_, frontier := unitsByID(t, Language{swift: executable}, root)
		if !slices.Contains(frontier, FrontierManifestUnresolved) {
			t.Fatalf("%s: frontier %q, want %s", name, frontier, FrontierManifestUnresolved)
		}
	}
}

// SATS-V0-766: a describe that hangs, with a child that holds its output
// open, is killed with its process group at the timeout and falls back.
func TestDescribeTimeoutKillsTheProcessGroup_SATSV0766(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a shell script stands in for swift")
	}
	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(directory, "swift")
	if err := execfile.WriteFile(executable, []byte("#!/bin/sh\nsleep 30 &\nsleep 30\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	previous, previousUnconfined := describeTimeout, describeUnconfined
	describeTimeout, describeUnconfined = 200*time.Millisecond, true
	t.Cleanup(func() { describeTimeout, describeUnconfined = previous, previousUnconfined })
	started := time.Now()
	if _, ok := (Language{swift: executable}).runDescribe(context.Background(), directory, t.TempDir()); ok {
		t.Fatal("a hung describe succeeded")
	}
	if elapsed := time.Since(started); elapsed > 10*time.Second {
		t.Fatalf("describe returned after %s, want the timeout", elapsed)
	}
}

// SATS-V0-766: describe inherits only the allowlisted variables, so a
// credential in the planner's environment never reaches manifest code, and
// a cancelled plan stops describe at once rather than at the timeout.
func TestDescribeEnvironmentAndCancellation_SATSV0766(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a shell script stands in for swift")
	}
	t.Setenv("CORVINT_DESCRIBE_SECRET", "leaked")
	executable, record := fakeSwift(t, computedDescribe, 0)
	directory := filepath.Dir(executable)
	script := "#!/bin/sh\nenv > '" + record + "'\n"
	if err := execfile.WriteFile(executable, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, ok := (Language{swift: executable}).runDescribe(context.Background(), directory, t.TempDir()); !ok {
		t.Fatal("describe failed")
	}
	environment, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(environment), "CORVINT_DESCRIBE_SECRET") {
		t.Fatalf("describe inherited an unlisted variable:\n%s", environment)
	}
	if !strings.Contains(string(environment), "PATH=") {
		t.Fatalf("describe lost PATH:\n%s", environment)
	}
	if err := execfile.WriteFile(executable, []byte("#!/bin/sh\nsleep 30\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	started := time.Now()
	if _, ok := (Language{swift: executable}).runDescribe(ctx, directory, t.TempDir()); ok {
		t.Fatal("a cancelled describe succeeded")
	}
	if elapsed := time.Since(started); elapsed > 10*time.Second {
		t.Fatalf("cancelled describe returned after %s", elapsed)
	}
}

// SATS-V0-766: off macOS no sandbox confines manifest code, so describe
// does not run and a computed manifest stays unresolved.
func TestDescribeRefusedWithoutSandbox_SATSV0766(t *testing.T) {
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		t.Skip("off-macOS unix behaviour")
	}
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"Package.swift":             computedManifest,
		"Sources/A/A.swift":         "public let a = 1\n",
		"Tests/ATests/ATests.swift": "import XCTest\n@testable import A\nfinal class ATests: XCTestCase { func testA() {} }\n",
	})
	executable, record := fakeSwift(t, computedDescribe, 0)
	describeUnconfined = false
	_, frontier := unitsByID(t, Language{swift: executable}, root)
	if !slices.Contains(frontier, FrontierManifestUnresolved) {
		t.Fatalf("frontier %q, want %s", frontier, FrontierManifestUnresolved)
	}
	if _, err := os.Stat(record); !os.IsNotExist(err) {
		t.Fatalf("describe ran without a sandbox: %v", err)
	}
}

// SATS-V0-766: the sandbox opens xcrun's lookup cache and the temporary file
// xcrun renames to it, and no other name beside them.
func TestDescribeXcrunCacheNames_SATSV0766(t *testing.T) {
	pattern := regexp.MustCompile(describeXcrunCache)
	const directory = "/private/var/folders/ab/cd_ef0/T/"
	for _, name := range []string{directory + "xcrun_db", directory + "xcrun_db-RSqFQ7sY"} {
		if !pattern.MatchString(name) {
			t.Errorf("%s is refused", name)
		}
	}
	for _, name := range []string{
		directory + "xcrun_db-", directory + "xcrun_db-RSqFQ7s", directory + "xcrun_db-RSqFQ7sYY",
		directory + "xcrun_db-RSqF_7sY", directory + "xcrun_db-RSqF/7sY", directory + "xcrun_db/x",
		directory + "xcrun_dbs", directory + "axcrun_db", directory + "sub/xcrun_db",
		"/private/var/folders/ab/cd_ef0/C/xcrun_db", "/private/var/folders/ab/T/xcrun_db",
		"/Users/x/private/var/folders/ab/cd_ef0/T/xcrun_db", directory + "secret",
	} {
		if pattern.MatchString(name) {
			t.Errorf("%s is allowed", name)
		}
	}
}

// TestDescribeSandboxDeniesPrivateReads_SATSV0766 runs the real toolchain on
// a manifest that names its targets after files outside the package: the
// sandbox denies the reads, so the content never reaches the plan.
func TestDescribeSandboxDeniesPrivateReads_SATSV0766(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("describe runs only under the macOS sandbox")
	}
	real := toolchainSwift()
	if real == "" {
		t.Skip("no swift on PATH")
	}
	// One secret in os.TempDir and one in t.TempDir, which lies elsewhere
	// when GOTMPDIR or TMPDIR point off /Users: the sandbox allows reads only
	// of its own directory, the toolchain and the system, wherever a file is.
	private, err := os.MkdirTemp("", "corvint-swift-private-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(private) })
	secrets := []string{filepath.Join(private, "secret.txt"), filepath.Join(t.TempDir(), "secret.txt")}
	manifest := "// swift-tools-version:5.9\nimport PackageDescription\nimport Foundation\nvar targets: [Target] = []\n"
	for index, secret := range secrets {
		if err := os.WriteFile(secret, []byte("Leaked"), 0o600); err != nil {
			t.Fatal(err)
		}
		manifest += "targets.append(.target(name: (try? String(contentsOfFile: " + strconv.Quote(secret) +
			", encoding: .utf8)) ?? \"Denied" + strconv.Itoa(index) + "\", path: \"Sources/A" + strconv.Itoa(index) + "\"))\n"
	}
	manifest += "let package = Package(name: \"P\", targets: targets)\n"
	work, err := os.MkdirTemp("", "corvint-swift-describe-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(work) })
	// As in describePackage, the package copy sits inside work.
	directory := filepath.Join(work, "package")
	writeTree(t, directory, map[string]string{
		"Package.swift":      manifest,
		"Sources/A0/A.swift": "",
		"Sources/A1/A.swift": "",
	})
	stderr := captureDescribeStderr(t)
	output, ok := Language{swift: real}.runDescribe(context.Background(), directory, work)
	if !ok {
		t.Fatalf("describe failed; stderr:\n%s", stderr)
	}
	if strings.Contains(string(output), "Leaked") || !strings.Contains(string(output), `"Denied0"`) || !strings.Contains(string(output), `"Denied1"`) {
		t.Fatalf("describe read a private file:\n%s", output)
	}
}

// SATS-V0-766: a manifest cannot signal a process outside describe's own
// tree, so it cannot stop the planner or another job of the same user.
func TestDescribeSandboxDeniesOutsideSignals_SATSV0766(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("describe runs only under the macOS sandbox")
	}
	real := toolchainSwift()
	if real == "" {
		t.Skip("no swift on PATH")
	}
	bystander := exec.Command("/bin/sleep", "120")
	if err := bystander.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		bystander.Process.Kill()
		bystander.Wait()
	})
	manifest := "// swift-tools-version:5.9\nimport PackageDescription\nimport Darwin\n" +
		"let sent = kill(" + strconv.Itoa(bystander.Process.Pid) + ", SIGKILL) == 0\n" +
		"let package = Package(name: \"P\", targets: [.target(name: sent ? \"Sent\" : \"Denied\", path: \"Sources/A\")])\n"
	work, err := os.MkdirTemp("", "corvint-swift-describe-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(work) })
	directory := filepath.Join(work, "package")
	writeTree(t, directory, map[string]string{"Package.swift": manifest, "Sources/A/A.swift": ""})
	stderr := captureDescribeStderr(t)
	output, ok := Language{swift: real}.runDescribe(context.Background(), directory, work)
	if !ok {
		t.Fatalf("describe failed; stderr:\n%s", stderr)
	}
	if !strings.Contains(string(output), `"Denied"`) {
		t.Fatalf("describe signalled a process outside its tree:\n%s", output)
	}
	if err := bystander.Process.Signal(syscall.Signal(0)); err != nil {
		t.Fatalf("the bystander process is gone: %v", err)
	}
}

// captureDescribeStderr collects describe's standard error for the rest of
// the test, so a failure with a real toolchain says why.
func captureDescribeStderr(t *testing.T) *bytes.Buffer {
	t.Helper()
	var stderr bytes.Buffer
	previous := describeStderr
	describeStderr = &stderr
	t.Cleanup(func() { describeStderr = previous })
	return &stderr
}

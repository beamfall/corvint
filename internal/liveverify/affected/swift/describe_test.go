// SPDX-License-Identifier: Apache-2.0
package swift

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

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

// fakeSwift writes an executable that records its arguments and the files
// of its --package-path, prints output and exits with code.
func fakeSwift(t *testing.T, output string, code int) (string, string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("a shell script stands in for swift")
	}
	directory := t.TempDir()
	record := filepath.Join(directory, "record")
	payload := filepath.Join(directory, "payload")
	if err := os.WriteFile(payload, []byte(output), 0o644); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\necho \"$@\" > '" + record + "'\nwhile [ $# -gt 0 ]; do if [ \"$1\" = --package-path ]; then (cd \"$2\" && find . -type f -size +0 | sort) >> '" + record + "'; fi; shift; done\ncat '" + payload + "'\nexit " + string(rune('0'+code)) + "\n"
	executable := filepath.Join(directory, "swift")
	if err := os.WriteFile(executable, []byte(script), 0o755); err != nil {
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
	if strings.HasPrefix(scratch, root) || !strings.Contains(lines[0], "--manifest-cache none describe --type json") {
		t.Fatalf("describe args %q", lines[0])
	}
	if !slices.Equal(lines[1:], []string{"./Package.swift"}) {
		t.Fatalf("non-empty files in the copy %q, want only the manifest", lines[1:])
	}
	if _, err := os.Stat(scratch); !os.IsNotExist(err) {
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
	git("-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "-m", "fixture")
	before := git("status", "--porcelain", "--ignored", "--untracked-files=all")
	language := Language{swift: real}
	if sandbox, err := exec.LookPath("sandbox-exec"); err == nil && runtime.GOOS == "darwin" {
		wrapper := filepath.Join(t.TempDir(), "swift")
		// SwiftPM sandboxes manifest evaluation itself, which cannot nest
		// inside this sandbox, so the wrapper turns SwiftPM's off.
		script := "#!/bin/sh\nfirst=$1\nshift\nexec '" + sandbox + "' -p '(version 1)(allow default)(deny network*)' '" + real + "' \"$first\" --disable-sandbox \"$@\"\n"
		if err := os.WriteFile(wrapper, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		language.swift = wrapper
	}
	units, frontier := unitsByID(t, language, root)
	if slices.Contains(frontier, FrontierManifestUnresolved) || units["swift:spm:./A"].ID == "" {
		t.Fatalf("describe did not resolve the package: frontier %q", frontier)
	}
	if after := git("status", "--porcelain", "--ignored", "--untracked-files=all"); after != before {
		t.Fatalf("git status --ignored changed:\nbefore %q\nafter  %q", before, after)
	}
	if entries, err := os.ReadDir(filepath.Join(root, ".build")); err != nil || len(entries) != 1 {
		t.Fatalf(".build changed: %v %v", entries, err)
	}
}

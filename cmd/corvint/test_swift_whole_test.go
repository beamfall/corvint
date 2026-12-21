// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/swift"
	"github.com/Beamfall/corvint/internal/sessiontest"
)

// swiftWholeArgvs plans dirty over the Swift graph of root with the
// swiftTargets selector and the package-wide rule, and returns the argv of
// each invocation.
func swiftWholeArgvs(t *testing.T, root string, files map[string]string, dirty ...string) ([][]string, map[string][]string) {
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
	graph, err := affected.Build(context.Background(), root, swift.Language{})
	if err != nil {
		t.Fatal(err)
	}
	plan := affected.Select(graph, dirty)
	declared := sessiontest.Declared{GoEnv: []string{}, GoFlags: []string{},
		SwiftTargets: &sessiontest.SwiftTargets{Argv: []string{"swift", "test"}},
		Languages:    []sessiontest.LanguageCommand{{Language: "swift", Argv: []string{"make", "test"}}}}
	input := sessiontest.Input{ShardCount: 1, RunnerProfile: sessiontest.ProfileLocal, GraphDigest: graph.Digest(),
		Declared: declared, GoSelection: "NOTHING no Go change", SwiftWholePackages: testSwiftWholePackages(graph)}
	for _, selected := range plan.Selected {
		input.Selected = append(input.Selected, selected.UnitID)
	}
	for _, unknown := range plan.Unknown {
		input.Unknown = append(input.Unknown, sessiontest.Unknown{Reason: unknown.Reason, Detail: unknown.Detail})
	}
	manifest, err := sessiontest.Build(input)
	if err != nil {
		t.Fatal(err)
	}
	var argvs [][]string
	for _, planned := range sessiontest.Invocations(manifest, declared, 0, root, "") {
		argvs = append(argvs, planned.Argv)
	}
	return argvs, input.SwiftWholePackages
}

// swiftPackageFixture is one package with target A and its test ATests,
// plus extra manifest targets and files.
func swiftPackageFixture(files map[string]string, directory, targets string, extra map[string]string) {
	files[directory+"/Package.swift"] = "// swift-tools-version: 5.9\nimport PackageDescription\nlet package = Package(name: \"P\", targets: [\n" +
		"    .target(name: \"A\"), .testTarget(name: \"ATests\", dependencies: [\"A\"]),\n" + targets + "])\n"
	files[directory+"/Sources/A/A.swift"] = "public let a = 1\n"
	files[directory+"/Tests/ATests/ATests.swift"] = "import XCTest\n@testable import A\nfinal class ATests: XCTestCase { func testA() {} }\n"
	for name, body := range extra {
		files[directory+"/"+name] = body
	}
}

// STR-V0-8709, SATS-V0-765: a change to target A selects ATests in every
// package; the package with no heuristic-dependent entry runs it filtered,
// and each package whose unreached targets carry one entry kind (overlap
// within the package, an unresolved process launch, tests in a non-test
// target as a re-exported framework declares them, dynamic registration)
// runs whole, with no filter. An unresolved manifest, a plugin-wide entry,
// runs the declared swift command.
func TestSwiftWholePackages_STRV08709(t *testing.T) {
	files := map[string]string{}
	swiftPackageFixture(files, "Clean", "", nil)
	swiftPackageFixture(files, "Overlap", "    .target(name: \"B\", path: \"Shared\"), .target(name: \"C\", path: \"Shared\"),\n",
		map[string]string{"Shared/S.swift": "public let s = 1\n"})
	swiftPackageFixture(files, "Launch", "    .testTarget(name: \"LTests\"),\n",
		map[string]string{"Tests/LTests/L.swift": "import XCTest\nfinal class LTests: XCTestCase {\n  func testRun() {\n    let process = Process()\n    process.executableURL = productsDirectory.appendingPathComponent(name)\n  }\n}\n"})
	swiftPackageFixture(files, "Exported", "    .target(name: \"Helpers\"),\n",
		map[string]string{"Sources/Helpers/H.swift": "@_exported import Testing\n@Test func helper() {}\n"})
	swiftPackageFixture(files, "Dynamic", "    .testTarget(name: \"DTests\"),\n",
		map[string]string{"Tests/DTests/D.swift": "import XCTest\nfinal class DTests: XCTestCase {\n  static var allTests = [(\"testD\", testD)]\n  func testD() {}\n}\n"})
	dirty := []string{}
	for _, directory := range []string{"Clean", "Overlap", "Launch", "Exported", "Dynamic"} {
		dirty = append(dirty, directory+"/Sources/A/A.swift")
	}
	argvs, whole := swiftWholeArgvs(t, t.TempDir(), files, dirty...)
	wantWhole := map[string]string{
		"Overlap":  swift.FrontierPackageOverlap,
		"Launch":   swift.FrontierUnresolvedLaunch,
		"Exported": swift.FrontierNonTestTargetTests,
		"Dynamic":  swift.FrontierDynamicTestDiscovery,
	}
	if len(whole) != len(wantWhole) {
		t.Fatalf("whole packages %q, want %q", whole, wantWhole)
	}
	for directory, entry := range wantWhole {
		if !slices.Contains(whole[directory], entry) {
			t.Fatalf("package %s entries %q, want %s", directory, whole[directory], entry)
		}
	}
	want := [][]string{{"swift", "test", "--package-path", "Clean", "--filter", `^(ATests)\.`}}
	for _, directory := range []string{"Dynamic", "Exported", "Launch", "Overlap"} {
		want = append(want, []string{"swift", "test", "--package-path", directory})
	}
	slices.SortFunc(argvs, func(a, b []string) int { return strings.Compare(strings.Join(a, " "), strings.Join(b, " ")) })
	slices.SortFunc(want, func(a, b []string) int { return strings.Compare(strings.Join(a, " "), strings.Join(b, " ")) })
	if !slices.EqualFunc(argvs, want, slices.Equal) {
		t.Fatalf("argv %q, want %q", argvs, want)
	}

	unresolved := map[string]string{}
	swiftPackageFixture(unresolved, "Plugin", "    .plugin(name: \"Gen\", capability: .buildTool()),\n", nil)
	argvs, _ = swiftWholeArgvs(t, t.TempDir(), unresolved, "Plugin/Sources/A/A.swift")
	if !slices.ContainsFunc(argvs, func(argv []string) bool { return slices.Equal(argv, []string{"make", "test"}) }) ||
		slices.ContainsFunc(argvs, func(argv []string) bool { return slices.Contains(argv, "--filter") }) {
		t.Fatalf("unresolved manifest argv %q, want the declared swift command and no filter", argvs)
	}
}

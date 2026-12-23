// SPDX-License-Identifier: Apache-2.0
package swift

import (
	"context"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/golang"
)

// AFP-V0-511: a manifest conditional compilation block binds only `.swift` paths, so a dirty
// path no plugin owns drops it; dynamic test discovery binds the runner, so a Makefile keeps it while a
// Go-hosted testdata file drops it; the retired exclusion-evidence reason appears nowhere (SATS-V0-762);
// a dirty YAML file, which the plugin reads as metadata, keeps every entry.
func TestFrontierReachHoldsForUnownedPaths_AFPV0511(t *testing.T) {
	root := t.TempDir()
	write(t, root, "go.mod", "module example.com/fixture\n\ngo 1.22\n")
	write(t, root, "pkg/pkg.go", "package pkg\n")
	write(t, root, "pkg/pkg_test.go", "package pkg\n")
	write(t, root, "Package.swift", "import PackageDescription\nlet package = Package(name: \"Fixture\", targets: [.target(name: \"Core\"), .testTarget(name: \"CoreTests\", dependencies: [\"Core\"])])\n#if os(Linux)\nlet linuxOnly = true\n#endif\n")
	write(t, root, "Sources/Core/Core.swift", "#if DEBUG\nimport Foundation\n#endif\npublic let core = 1\n")
	write(t, root, "Tests/CoreTests/CoreTests.swift", "import XCTest\n@testable import Core\nfinal class DynamicTests: XCTestCase {\n    override class var defaultTestSuite: XCTestSuite { XCTestSuite(name: \"generated\") }\n}\n")
	before, err := New().Units(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	all := []string{FrontierConditionalCompilation, FrontierDynamicTestDiscovery}
	if fmt.Sprint(before.Frontier) != fmt.Sprint([]string{FrontierConditionalCompilation}) || fmt.Sprint(observedFrontier(before)) != fmt.Sprint(all) {
		t.Fatalf("plugin frontier = %v, observed = %v", before.Frontier, observedFrontier(before))
	}
	write(t, root, "Makefile", "all:\n\tswift test\n")
	write(t, root, "pkg/testdata/cases.json", `[{"name": "a"}]`)
	after, err := New().Units(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("unowned paths changed the observation:\n%+v\n%+v", before, after)
	}
	graph, err := affected.Build(context.Background(), root, golang.New(), New())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		dirty string
		want  []string
	}{
		{"Makefile", []string{FrontierDynamicTestDiscovery}},
		{"pkg/testdata/cases.json", []string{}},
		{"ci/pipeline.yml", all},
		{"Sources/Core/Core.swift", all},
	} {
		plan := affected.Select(graph, []string{tc.dirty})
		got := []string{}
		for _, unknown := range plan.Unknown {
			if unknown.Reason == affected.UnknownLanguageFrontier {
				got = append(got, unknown.Detail)
			}
		}
		if fmt.Sprint(got) != fmt.Sprint(tc.want) {
			t.Errorf("dirty %s: frontier %v, want %v", tc.dirty, got, tc.want)
		}
	}
}

// SATS-V0-764: an entry whose site is one target bears only for a plan that
// reaches that target, or on a path that would keep it plugin-wide. C's
// source #if, its conditional target dependency and the revision-pinned
// package hide no edge, so they raise nothing; CTests' dynamic discovery is
// CTests' own entry. A change to A reaches A and its dependent B, never CTests,
// so the plan selects ATests and BTests with no unknown; a change to C, the
// manifest or an unowned runner file keeps the entry. A local package outside
// the root and a manifest #if stay plugin-wide.
func TestSiteScopedFrontiersBearOnlyWhenReached_SATSV0764(t *testing.T) {
	root := t.TempDir()
	write(t, root, "Package.swift", `import PackageDescription
let package = Package(name: "Fixture",
  dependencies: [.package(url: "https://example.com/acme/Remote.git", revision: "0123abcd")],
  targets: [
    .target(name: "A"),
    .target(name: "B", dependencies: ["A"]),
    .target(name: "C", dependencies: [.product(name: "Remote", package: "Remote", condition: .when(platforms: [.iOS]))]),
    .testTarget(name: "ATests", dependencies: ["A"]),
    .testTarget(name: "BTests", dependencies: ["B"]),
    .testTarget(name: "CTests", dependencies: ["C"]),
  ])
`)
	write(t, root, "Sources/A/A.swift", "public let a = 1\n")
	write(t, root, "Sources/B/B.swift", "import A\npublic let b = a\n")
	write(t, root, "Sources/C/C.swift", "#if canImport(UIKit)\nimport UIKit\n#endif\npublic let c = 3\n")
	write(t, root, "Tests/ATests/ATests.swift", "import XCTest\n@testable import A\nfinal class ATests: XCTestCase { func testA() {} }\n")
	write(t, root, "Tests/BTests/BTests.swift", "import XCTest\n@testable import B\nfinal class BTests: XCTestCase { func testB() {} }\n")
	write(t, root, "Tests/CTests/CTests.swift", "import XCTest\n@testable import C\nfinal class CTests: XCTestCase {\n    override class var defaultTestSuite: XCTestSuite { XCTestSuite(name: \"generated\") }\n}\n")
	result, err := New().Units(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Frontier) != 0 {
		t.Fatalf("plugin frontier = %v, want every entry on its site target", result.Frontier)
	}
	byUnit := map[string]string{}
	for _, unit := range result.Units {
		byUnit[unit.ID] = fmt.Sprint(unit.Frontier)
	}
	if got, want := byUnit["swift:spm:./C"], fmt.Sprint([]string(nil)); got != want {
		t.Fatalf("C frontier = %s, want %s", got, want)
	}
	if got, want := byUnit["swift:spm:./CTests"], fmt.Sprint([]string{FrontierDynamicTestDiscovery}); got != want {
		t.Fatalf("CTests frontier = %s, want %s", got, want)
	}
	graph, err := affected.Build(context.Background(), root, New())
	if err != nil {
		t.Fatal(err)
	}
	frontier := func(dirty string) []string {
		got := []string{}
		for _, unknown := range affected.Select(graph, []string{dirty}).Unknown {
			if unknown.Reason == affected.UnknownLanguageFrontier {
				got = append(got, unknown.Detail)
			}
		}
		return got
	}
	if got := frontier("Sources/A/A.swift"); len(got) != 0 {
		t.Fatalf("a change to A bears %v, want no entry of C", got)
	}
	selected := []string{}
	for _, unit := range affected.Select(graph, []string{"Sources/A/A.swift"}).Selected {
		selected = append(selected, unit.UnitID)
	}
	if fmt.Sprint(selected) != fmt.Sprint([]string{"swift:spm:./ATests", "swift:spm:./BTests"}) {
		t.Fatalf("a change to A selects %v", selected)
	}
	for _, dirty := range []string{"Sources/C/C.swift", "Package.swift", "Makefile"} {
		if got := frontier(dirty); !reflect.DeepEqual(got, []string{FrontierDynamicTestDiscovery}) {
			t.Fatalf("a change to %s bears %v, want CTests' dynamic discovery", dirty, got)
		}
	}

	// A local package outside the root may depend back on this repository,
	// so it stays plugin-wide; so does a manifest #if outside every target.
	write(t, root, "Package.swift", `import PackageDescription
let package = Package(name: "Fixture",
  dependencies: [.package(path: "../Sibling")],
  targets: [.target(name: "A"), .testTarget(name: "ATests", dependencies: ["A"])])
#if os(Linux)
package.targets.append(.target(name: "Linux"))
#endif
`)
	result, err = New().Units(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{FrontierConditionalCompilation, FrontierCrossRepositoryPackage + ":../Sibling"} {
		if !contains(result.Frontier, want) {
			t.Fatalf("plugin frontier = %v, missing %s", result.Frontier, want)
		}
	}

	// A condition outside every target declaration stays plugin-wide, and a
	// declaration mutated after Package(...) is an unscanned manifest even
	// when the appended dependency looks like a conditioned target.
	write(t, root, "Package.swift", `import PackageDescription
let linuxOnly: TargetDependencyCondition = .when(platforms: [.linux])
let package = Package(name: "Fixture",
  targets: [.target(name: "A"), .testTarget(name: "ATests", dependencies: ["A"])])
`)
	result, err = New().Units(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if !contains(result.Frontier, FrontierConditionalCompilation) {
		t.Fatalf("plugin frontier = %v, want a condition outside every target", result.Frontier)
	}
	write(t, root, "Package.swift", `import PackageDescription
let extra: Target.Dependency = .target(name: "A", condition: .when(platforms: [.linux]))
let package = Package(name: "Fixture",
  targets: [.target(name: "A"), .testTarget(name: "ATests")])
package.targets[1].dependencies.append(extra)
`)
	result, err = New().Units(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if !contains(result.Frontier, FrontierManifestUnresolved) {
		t.Fatalf("plugin frontier = %v, want the mutated manifest unresolved", result.Frontier)
	}
}

// SATS-V0-764: a non-test target that declares tests carries a site entry, so
// a change that reaches it keeps the plan UNKNOWN: its tests run in KitTests
// under the module name Kit, which a KitTests filter would not match. A test
// that starts a process gets an edge to each executable target it names, so a
// change to the tool selects it; a launcher that names no tool (GitTests runs
// git) gains no edge, and a change elsewhere stays narrow.
func TestRuntimeAndForeignTestSites_SATSV0764(t *testing.T) {
	root := t.TempDir()
	write(t, root, "Package.swift", `import PackageDescription
let package = Package(name: "Fixture",
  targets: [
    .target(name: "Kit"),
    .target(name: "Other"),
    .target(name: "ToolCore"),
    .executableTarget(name: "tool", dependencies: ["ToolCore"]),
    .testTarget(name: "KitTests", dependencies: ["Kit"]),
    .testTarget(name: "OtherTests", dependencies: ["Other"]),
    .testTarget(name: "ToolTests"),
    .testTarget(name: "GitTests"),
  ])
`)
	write(t, root, "Sources/Kit/Kit.swift", "public let kit = 1\n")
	write(t, root, "Sources/Kit/SharedCase.swift", "import class XCTest.XCTestCase\nopen class SharedCase: XCTestCase { func testShared() {} }\n")
	write(t, root, "Sources/Other/Other.swift", "// func testLooksLikeATest() and Process() in a comment\npublic let other = 2\n")
	write(t, root, "Sources/ToolCore/Core.swift", "public let core = 3\n")
	write(t, root, "Sources/tool/main.swift", "import ToolCore\nprint(core)\n")
	write(t, root, "Tests/KitTests/KitTests.swift", "import XCTest\n@testable import Kit\nfinal class KitTests: SharedCase { func testKit() {} }\n")
	write(t, root, "Tests/OtherTests/OtherTests.swift", "import XCTest\n@testable import Other\nfinal class OtherTests: XCTestCase { func testOther() {} }\n")
	write(t, root, "Tests/ToolTests/ToolTests.swift", "import XCTest\nimport Foundation\nfinal class ToolTests: XCTestCase { func testRun() throws { let p = Process(); p.executableURL = URL(fileURLWithPath: \"tool\") } }\n")
	write(t, root, "Tests/GitTests/GitTests.swift", "import XCTest\nimport Foundation\n// launches tool? no: only git\nfinal class GitTests: XCTestCase { func testGit() throws { let p = Process(); p.arguments = [\"git\", \"status\", \"--tooling\"] } }\n")
	result, err := New().Units(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Frontier) != 0 {
		t.Fatalf("plugin frontier = %v, want site entries only", result.Frontier)
	}
	byUnit := map[string]string{}
	for _, unit := range result.Units {
		byUnit[unit.ID] = fmt.Sprint(unit.Frontier)
	}
	for id, want := range map[string][]string{
		"swift:spm:./Kit":   {FrontierNonTestTargetTests},
		"swift:spm:./tool":  nil,
		"swift:spm:./Other": nil,
	} {
		if got := byUnit[id]; got != fmt.Sprint(want) {
			t.Fatalf("%s frontier = %s, want %v", id, got, want)
		}
	}
	graph, err := affected.Build(context.Background(), root, New())
	if err != nil {
		t.Fatal(err)
	}
	for dirty, want := range map[string]struct {
		frontier string
		selected []string
	}{
		"Sources/Kit/Kit.swift":       {FrontierNonTestTargetTests, nil},
		"Sources/tool/main.swift":     {"", []string{"swift:spm:./ToolTests"}},
		"Sources/ToolCore/Core.swift": {"", []string{"swift:spm:./ToolTests"}},
		"Sources/Other/Other.swift":   {"", []string{"swift:spm:./OtherTests"}},
	} {
		plan := affected.Select(graph, []string{dirty})
		got := ""
		for _, unknown := range plan.Unknown {
			if unknown.Reason == affected.UnknownLanguageFrontier {
				got = unknown.Detail
			}
		}
		if got != want.frontier {
			t.Fatalf("a change to %s bears %q, want %q (unknown %+v)", dirty, got, want.frontier, plan.Unknown)
		}
		if want.selected == nil {
			continue
		}
		selected := []string{}
		for _, unit := range plan.Selected {
			selected = append(selected, unit.UnitID)
		}
		if !reflect.DeepEqual(selected, want.selected) {
			t.Fatalf("a change to %s selects %v, want %v", dirty, selected, want.selected)
		}
	}
}

// SATS-V0-764: a test launches an executable by its product name, so a
// launcher that names only the product reaches the target behind it, also
// when an imported helper target starts the process, and a regular target
// with a main.swift is an executable named after itself; a
// target whose paths another target claimed keeps its dependency edges, so
// a change to its dependency still reaches the tests that import it and
// bears the overlap entry there.
func TestProductNamesAndClaimedTargetsKeepEdges_SATSV0764(t *testing.T) {
	root := t.TempDir()
	write(t, root, "Package.swift", `import PackageDescription
let package = Package(name: "Fixture",
  products: [
    .executable(name: "probe-cli", targets: ["ToolMain"]),
  ],
  targets: [
    .target(name: "Core"),
    .target(name: "A", path: "Shared"),
    .target(name: "B", dependencies: ["Core"], path: "Shared"),
    .executableTarget(name: "ToolMain", dependencies: ["Core"]),
    .testTarget(name: "CoreTests", dependencies: ["Core"]),
    .testTarget(name: "BTests", dependencies: ["B"]),
    .testTarget(name: "CLITests"),
    .target(name: "Runner"),
    .testTarget(name: "HelperCLITests", dependencies: ["Runner"]),
    .target(name: "legacy-tool", dependencies: ["Core"]),
    .testTarget(name: "LegacyCLITests"),
  ])
`)
	write(t, root, "Sources/Core/Core.swift", "public let core = 1\n")
	write(t, root, "Shared/Shared.swift", "public let shared = 2\n")
	write(t, root, "Sources/ToolMain/main.swift", "import Core\nprint(core)\n")
	write(t, root, "Tests/CoreTests/CoreTests.swift", "import XCTest\n@testable import Core\nfinal class CoreTests: XCTestCase { func testCore() {} }\n")
	write(t, root, "Tests/BTests/BTests.swift", "import XCTest\n@testable import B\nfinal class BTests: XCTestCase { func testB() {} }\n")
	write(t, root, "Tests/CLITests/CLITests.swift", "import XCTest\nimport Foundation\nfinal class CLITests: XCTestCase { func testRun() throws { let p = Process(); p.arguments = [\"probe-cli\"] } }\n")
	write(t, root, "Sources/legacy-tool/main.swift", "import Core\nprint(core)\n")
	write(t, root, "Tests/LegacyCLITests/LegacyCLITests.swift", "import XCTest\nimport Foundation\nfinal class LegacyCLITests: XCTestCase { func testRun() { let p = Process(); p.arguments = [\"legacy-tool\"] } }\n")
	write(t, root, "Sources/Runner/Runner.swift", "import Foundation\npublic func runTool(_ name: String) { let p = Process(); p.arguments = [name] }\n")
	write(t, root, "Tests/HelperCLITests/HelperCLITests.swift", "import XCTest\nimport Runner\nfinal class HelperCLITests: XCTestCase { func testRun() { runTool(\"probe-cli\") } }\n")
	graph, err := affected.Build(context.Background(), root, New())
	if err != nil {
		t.Fatal(err)
	}
	plan := affected.Select(graph, []string{"Sources/Core/Core.swift"})
	// B shares Shared/ with A, so reaching B alone bears the overlap entry and
	// the full Swift command runs; within one package it also bears the
	// package-wide overlap entry of SATS-V0-765; no other entry bears.
	overlap := false
	for _, unknown := range plan.Unknown {
		if unknown.Reason != affected.UnknownLanguageFrontier {
			continue
		}
		if !strings.HasPrefix(unknown.Detail, FrontierOverlappingMembership+":2 targets compile Shared/Shared.swift (targets of one package): ") && unknown.Detail != FrontierPackageOverlap {
			t.Fatalf("a change to Core bears %+v", unknown)
		}
		overlap = true
	}
	if !overlap {
		t.Fatal("reaching either target of one package that shares a path must bear the overlapping-membership entry")
	}
	selected := []string{}
	for _, unit := range plan.Selected {
		selected = append(selected, unit.UnitID)
	}
	sort.Strings(selected)
	want := []string{"swift:spm:./BTests", "swift:spm:./CLITests", "swift:spm:./CoreTests", "swift:spm:./HelperCLITests", "swift:spm:./LegacyCLITests"}
	if !reflect.DeepEqual(selected, want) {
		t.Fatalf("a change to Core selects %v, want %v", selected, want)
	}
}

// SATS-V0-764: an executable product clause that is not a literal name and
// target list leaves a launch edge unknown, so the manifest stays a plugin
// entry.
func TestUnreadableExecutableProductIsPluginWide_SATSV0764(t *testing.T) {
	names, ok := executableProducts(`products: [.executable(name: "a", targets: ["A", "B"]), .executable (name: "b", targets: ["C"])]`)
	if !ok || !reflect.DeepEqual(names, map[string][]string{"A": {"a"}, "B": {"a"}, "C": {"b"}}) {
		t.Fatalf("literal products = %v %v", names, ok)
	}
	for _, manifest := range []string{
		`products: [.executable(name: toolName, targets: ["A"])]`,
		`products: [.executable(name: "a", targets: shared)]`,
		`products: [.executable(name: "a", targets: ["A"] + extra)]`,
		`products: [.executable(name: "a", targets: ["A", other])]`,
		`products: [.executable (name: toolName, targets: ["A"])]`,
	} {
		if _, ok := executableProducts(manifest); ok {
			t.Fatalf("%s read as literal", manifest)
		}
	}
}

// SATS-V0-764: a test declared through a re-exported framework still marks a
// non-test target, and a member assignment after a declaration makes the
// manifest unresolved; the looser `func test` form needs a direct import.
func TestReexportedTestsAndAssignedMembersFailClosed_SATSV0764(t *testing.T) {
	cases := []struct {
		code string
		want bool
	}{
		{"import Facade\n@Test func shared() {}\n", true},
		{"import Facade\nfinal class Shared: XCTestCase {}\n", true},
		{"import Facade\npublic func testConnection() {}\n", false},
		{"import XCTest\nfunc testShared() {}\n", true},
		{"public struct Plain {}\n", false},
	}
	for _, testCase := range cases {
		root := t.TempDir()
		write(t, root, "Sources/Support/Support.swift", testCase.code)
		if got := declaresTests(affected.DiskSource(root), []string{"Sources/Support/Support.swift"}); got != testCase.want {
			t.Errorf("declaresTests(%q) = %v, want %v", testCase.code, got, testCase.want)
		}
	}
	for code, want := range map[string]bool{
		"let extra = Target.testTarget(name: \"ExtraTests\")\nextra.dependencies = [\"Core\"]\n": true,
		"extra.dependencies += [\"Core\"]\n":                                                     true,
		"extra.swiftSettings.append(.define(\"X\"))\n":                                           true,
		"package.targets.append(extra)\n":                                                        true,
		"let package = Package(name: \"P\", targets: [.target(name: \"Core\")])\n":               false,
		"if ProcessInfo.processInfo.environment == nil {}\n":                                     false,
	} {
		if got := manifestMutated(swiftCodeMask(code)); got != want {
			t.Errorf("manifestMutated(%q) = %v, want %v", code, got, want)
		}
	}
}

// SATS-V0-764: two targets that share a module name can make the merged import
// graph cyclic. The launcher answer must not depend on where the cycle is cut:
// every target that reaches a process start links the executable it names.
func TestLauncherReachIsCompleteAcrossAnImportCycle_SATSV0764(t *testing.T) {
	// Map order decides which import of A is visited first.
	for range 64 {
		candidates := []candidate{
			{module: "A", rawImports: map[string]bool{"B": true, "C": true}},
			{module: "B", rawImports: map[string]bool{"A": true}, launches: "tool"},
			{module: "C", rawImports: map[string]bool{}, spawns: true},
			{module: "tool", rawImports: map[string]bool{}, executable: true},
		}
		linkExecutables(candidates)
		if !candidates[1].rawImports["tool"] {
			t.Fatal("B imports A, which imports the process helper C, but B has no edge to the tool it names")
		}
	}
}

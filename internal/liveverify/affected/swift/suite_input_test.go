// SPDX-License-Identifier: Apache-2.0
package swift

import (
	"context"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/golang"
	"github.com/Beamfall/corvint/internal/liveverify/affected/python"
)

// suiteInputFixture lays out a repository that holds both a root SwiftPM
// package (Kit, KitTests) and an Xcode project (Fixture.xcodeproj) with its
// embedded workspace's package pins, as the Beamfall Apple repository does
// (V1-5788).
func suiteInputFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	write(t, root, "Package.swift", `
import PackageDescription
let package = Package(name: "Fixture", targets: [
    .target(name: "Kit"),
    .testTarget(name: "KitTests", dependencies: ["Kit"]),
])
`)
	write(t, root, "Package.resolved", "{\"pins\":[],\"version\":2}\n")
	write(t, root, "Sources/Kit/Kit.swift", "public struct Kit {}\n")
	write(t, root, "Tests/KitTests/KitTests.swift", "import XCTest\n@testable import Kit\nfinal class KitTests: XCTestCase { func testKit() {} }\n")
	write(t, root, "App/Core.swift", "public struct Core {}\n")
	write(t, root, "Tests/CoreTests.swift", "import XCTest\n@testable import Core\nfinal class CoreTests: XCTestCase { func testCore() {} }\n")
	write(t, root, "UITests/AppUITests.swift", "import XCTest\n@testable import Core\nfinal class AppUITests: XCTestCase { func testLaunch() { _ = XCUIApplication() } }\n")
	write(t, root, "Fixture.xcodeproj/project.pbxproj", pbxFixture)
	write(t, root, "Fixture.xcodeproj/project.xcworkspace/xcshareddata/swiftpm/Package.resolved", "{\"pins\":[],\"version\":2}\n")
	write(t, root, "Fixture.xcodeproj/xcshareddata/xcschemes/Core.xcscheme", schemeFixture("BBBBBBBBBBBBBBBBBBBBBBBB"))
	write(t, root, "Fixture.xcodeproj/xcshareddata/xcschemes/UI.xcscheme", schemeFixture("CCCCCCCCCCCCCCCCCCCCCCCC"))
	write(t, root, "Spike/Package.resolved", "{\"pins\":[],\"version\":2}\n")
	write(t, root, "project.yml", "name: Fixture\n")
	return root
}

func unknownsOf(plan affected.Plan, reason string) []string {
	var details []string
	for _, entry := range plan.Unknown {
		if entry.Reason == reason {
			details = append(details, entry.Detail)
		}
	}
	return details
}

// SATS-V0-013: a Swift-only change to a SwiftPM source selects its owning
// test target, and no path is unowned.
func TestSwiftSourceChangeInMixedLayoutSelectsOwningTarget(t *testing.T) {
	graph, err := affected.Build(context.Background(), suiteInputFixture(t), New())
	if err != nil {
		t.Fatal(err)
	}
	plan := affected.Select(graph, []string{"Sources/Kit/Kit.swift"})
	if got, want := plan.SelectedTests(), []string{"Tests/KitTests/KitTests.swift"}; !equal(got, want) {
		t.Fatalf("selected=%v want=%v", got, want)
	}
	if unowned := unknownsOf(plan, affected.UnknownUnownedDirtyPath); len(unowned) != 0 {
		t.Fatalf("unowned=%v", unowned)
	}
}

// SATS-V0-013: the SwiftPM and Xcode package pins and the Xcode project file
// are declared Swift suite inputs, never UNOWNED_DIRTY_PATH; a pin file of an
// unobserved package and an XcodeGen spec stay unowned (fail-closed).
func TestSwiftSuiteInputsAttributeMetadataToTheSwiftSuite(t *testing.T) {
	graph, err := affected.Build(context.Background(), suiteInputFixture(t), New())
	if err != nil {
		t.Fatal(err)
	}
	inputs := []string{
		"Fixture.xcodeproj/project.pbxproj",
		"Fixture.xcodeproj/project.xcworkspace/xcshareddata/swiftpm/Package.resolved",
		"Package.resolved",
	}
	for _, path := range inputs {
		plan := affected.Select(graph, []string{path})
		if unowned := unknownsOf(plan, affected.UnknownUnownedDirtyPath); len(unowned) != 0 {
			t.Fatalf("%s: unowned=%v", path, unowned)
		}
		if !contains(unknownsOf(plan, affected.UnknownLanguageFrontier), "swift:"+affected.FrontierSuiteInput+":"+path) {
			t.Fatalf("%s: unknown=%+v", path, plan.Unknown)
		}
		if plan.Scope != affected.ScopeUnknown {
			t.Fatalf("%s: scope=%s", path, plan.Scope)
		}
	}
	for _, path := range []string{"Spike/Package.resolved", "project.yml", "Other.xcodeproj/project.pbxproj"} {
		plan := affected.Select(graph, []string{path})
		if got := unknownsOf(plan, affected.UnknownUnownedDirtyPath); !equal(got, []string{path}) {
			t.Fatalf("%s: unowned=%v unknown=%+v", path, got, plan.Unknown)
		}
	}
}

// SATS-V0-013: with Go tests in the repository the Go attribution of
// AFP-V0-012 still decides an unowned path, so the pin file stays
// UNOWNED_DIRTY_PATH.
func TestSwiftSuiteInputDefersToGoAttribution(t *testing.T) {
	root := suiteInputFixture(t)
	write(t, root, "go.mod", "module example.com/fixture\n\ngo 1.22\n")
	write(t, root, "tool/tool.go", "package tool\n\nfunc Tool() {}\n")
	write(t, root, "tool/tool_test.go", "package tool\n\nimport \"testing\"\n\nfunc TestTool(t *testing.T) { Tool() }\n")
	graph, err := affected.Build(context.Background(), root, golang.New(), New())
	if err != nil {
		t.Fatal(err)
	}
	plan := affected.Select(graph, []string{"Package.resolved"})
	if got := unknownsOf(plan, affected.UnknownUnownedDirtyPath); !equal(got, []string{"Package.resolved"}) {
		t.Fatalf("unowned=%v unknown=%+v", got, plan.Unknown)
	}
}

func TestSuiteInputDeclaration(t *testing.T) {
	language := New()
	cases := []struct {
		path, id string
		want     bool
	}{
		{"Package.resolved", "swift:spm:./Kit", true},
		{"Package.resolved", "swift:spm:./Kit/KitTests", false},
		{"Package.resolved", "swift:spm:Spike/Kit", false},
		{"Spike/Package.resolved", "swift:spm:Spike/Probe", true},
		{"Fixture.xcodeproj/project.pbxproj", "swift:xcode:Fixture.xcodeproj/Core", true},
		{"Fixture.xcodeproj/project.xcworkspace/xcshareddata/swiftpm/Package.resolved", "swift:xcode:Fixture.xcodeproj/Core/CoreTests", true},
		{"Fixture.xcodeproj/project.pbxproj", "swift:xcode:Other.xcodeproj/Core", false},
		{"Fixture.xcodeproj/project.pbxproj", "swift:spm:./Kit", false},
		{"Fixture.xcworkspace/xcshareddata/swiftpm/Package.resolved", "swift:xcode:Fixture.xcodeproj/Core", false},
		{"project.pbxproj", "swift:xcode:Fixture.xcodeproj/Core", false},
	}
	for _, c := range cases {
		if got := language.SuiteInput(c.path, c.id); got != c.want {
			t.Errorf("SuiteInput(%q, %q)=%v want %v", c.path, c.id, got, c.want)
		}
	}
}

// SATS-V0-013: a suite input runs the suite of every other tested language as
// well, so a Python test that reads the pin file by a computed name, with no
// frontier of its own, is never skipped.
func TestSwiftSuiteInputRunsEveryOtherTestedSuite(t *testing.T) {
	root := suiteInputFixture(t)
	write(t, root, "tools/test_pins.py", "import json\n\ndef test_pins():\n    json.load(open('Package.' + 'resolved'))\n")
	graph, err := affected.Build(context.Background(), root, New(), python.New())
	if err != nil {
		t.Fatal(err)
	}
	plan := affected.Select(graph, []string{"Package.resolved"})
	if unowned := unknownsOf(plan, affected.UnknownUnownedDirtyPath); len(unowned) != 0 {
		t.Fatalf("unowned=%v", unowned)
	}
	frontiers := unknownsOf(plan, affected.UnknownLanguageFrontier)
	for _, want := range []string{"swift:suite-input:Package.resolved", "python:suite-input:Package.resolved"} {
		if !contains(frontiers, want) {
			t.Fatalf("missing %s in %v", want, frontiers)
		}
	}
}

// SATS-V0-013: a project declaration outranks the plugin's suite-input claim,
// so a pin file the repository declares as documentation keeps that class.
func TestSwiftSuiteInputDefersToProjectDeclaration(t *testing.T) {
	root := suiteInputFixture(t)
	write(t, root, ".corvint/documentation-paths.json", "{\"profile\":\"corvint-documentation-paths/0\",\"paths\":[\"Spike/\",\"project.yml\"]}\n")
	write(t, root, "Spike/Package.swift", "import PackageDescription\nlet package = Package(name: \"Spike\", targets: [.target(name: \"Spike\"), .testTarget(name: \"SpikeTests\", dependencies: [\"Spike\"])])\n")
	write(t, root, "Spike/Sources/Spike/Spike.swift", "public struct Spike {}\n")
	write(t, root, "Spike/Tests/SpikeTests/SpikeTests.swift", "import XCTest\n@testable import Spike\nfinal class SpikeTests: XCTestCase { func testSpike() {} }\n")
	graph, err := affected.Build(context.Background(), root, New())
	if err != nil {
		t.Fatal(err)
	}
	plan := affected.Select(graph, []string{"Spike/Package.resolved"})
	if contains(unknownsOf(plan, affected.UnknownLanguageFrontier), "swift:suite-input:Spike/Package.resolved") {
		t.Fatalf("declared documentation became a suite input: %+v", plan.Unknown)
	}
}

// SATS-V0-013: with no Swift unit that has tests, nothing runs a declared
// suite, so the pin file stays UNOWNED_DIRTY_PATH.
func TestSwiftSuiteInputNeedsATestedUnit(t *testing.T) {
	root := t.TempDir()
	write(t, root, "Package.swift", "import PackageDescription\nlet package = Package(name: \"Lib\", targets: [.target(name: \"Lib\")])\n")
	write(t, root, "Package.resolved", "{\"pins\":[],\"version\":2}\n")
	write(t, root, "Sources/Lib/Lib.swift", "public struct Lib {}\n")
	graph, err := affected.Build(context.Background(), root, New())
	if err != nil {
		t.Fatal(err)
	}
	plan := affected.Select(graph, []string{"Package.resolved"})
	if got := unknownsOf(plan, affected.UnknownUnownedDirtyPath); !equal(got, []string{"Package.resolved"}) {
		t.Fatalf("unowned=%v unknown=%+v", got, plan.Unknown)
	}
}

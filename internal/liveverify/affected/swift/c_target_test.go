// SPDX-License-Identifier: Apache-2.0
package swift

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/cfamily"
)

// cTargetFixture is a package whose Swift targets reach Swift code only
// through C, C++ and Objective-C targets, beside an unrelated Swift target.
func cTargetFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"Package.swift": `
import PackageDescription
let package = Package(name: "Mixed", targets: [
    .target(name: "Base"),
    .target(name: "CLib"),
    .target(name: "CxxLib", dependencies: ["CLib"], path: "Native/Cxx", publicHeadersPath: "api"),
    .target(name: "ObjCLib", dependencies: [.target(name: "Base")]),
    .systemLibrary(name: "CSys", pkgConfig: "sys"),
    .executableTarget(name: "ctool"),
    .target(name: "inferred"),
    .target(name: "Plain", dependencies: ["CLib"]),
    .target(name: "Deep", dependencies: ["CxxLib", "ObjCLib"]),
    .target(name: "Wrap", dependencies: ["CSys"]),
    .target(name: "Alone"),
    .testTarget(name: "PlainTests", dependencies: ["Plain"]),
    .testTarget(name: "DeepTests", dependencies: ["Deep"]),
    .testTarget(name: "WrapTests", dependencies: ["Wrap"]),
    .testTarget(name: "ToolTests"),
    .testTarget(name: "AloneTests", dependencies: ["Alone"]),
])
`,
		"Sources/Base/Base.swift":           "public let base = 1\n",
		"Sources/CLib/include/CLib.h":       "int c_value(void);\n",
		"Sources/CLib/CLib.c":               "#include \"CLib.h\"\nint c_value(void) { return 1; }\n",
		"Native/Cxx/api/Cxx.hpp":            "int cxx_value();\n",
		"Native/Cxx/Cxx.cpp":                "#include \"Cxx.hpp\"\nint cxx_value() { return 1; }\n",
		"Sources/ObjCLib/include/ObjCLib.h": "@interface Thing\n@end\n",
		"Sources/ObjCLib/ObjCLib.m":         "#import \"ObjCLib.h\"\n@implementation Thing\n@end\n",
		"Sources/CSys/shim.h":               "#include <sys.h>\n",
		"Sources/CSys/module.modulemap":     "module CSys { header \"shim.h\" }\n",
		"Sources/ctool/main.c":              "int main(void) { return 0; }\n",
		"Sources/inferred/main.c":           "int main(void) { return 0; }\n",
		"Sources/Plain/Plain.swift":         "import CLib\npublic let plain = c_value()\n",
		"Sources/Deep/Deep.swift":           "public let deep = 1\n",
		"Sources/Wrap/Wrap.swift":           "import CSys\npublic let wrap = 1\n",
		"Sources/Alone/Alone.swift":         "public let alone = 1\n",
		"Tests/PlainTests/PlainTests.swift": "import Testing\n@Test func plain() {}\n",
		"Tests/DeepTests/DeepTests.swift":   "import Testing\n@Test func deep() {}\n",
		"Tests/WrapTests/WrapTests.swift":   "import Testing\n@Test func wrap() {}\n",
		"Tests/ToolTests/ToolTests.swift":   "import Foundation\nimport Testing\n@Test func tool() { let p = Process(); p.arguments = [\"ctool\", \"inferred\"] }\n",
		"Tests/AloneTests/AloneTests.swift": "import Testing\n@Test func alone() {}\n",
	})
	return root
}

// selectedSwift plans dirty with the Swift and C-family plugins and returns
// the selected Swift units and the plan.
func selectedSwift(t *testing.T, root string, dirty ...string) ([]string, affected.Plan) {
	t.Helper()
	graph, err := affected.Build(context.Background(), root, New(), cfamily.New())
	if err != nil {
		t.Fatal(err)
	}
	plan := affected.Select(graph, dirty)
	var selected []string
	for _, selection := range plan.Selected {
		if strings.HasPrefix(selection.UnitID, "swift:") {
			selected = append(selected, selection.UnitID)
		}
	}
	slices.Sort(selected)
	return selected, plan
}

// SATS-V0-770: a SwiftPM target written in C, C++ or Objective-C keeps its
// dependency edges and its files, so a change to one of its headers or
// sources, or to a Swift target it depends on, selects the Swift tests
// behind it and no unrelated one.
func TestCFamilyTargetsKeepDependencyEdges_SATSV0770(t *testing.T) {
	root := cTargetFixture(t)
	for dirty, want := range map[string][]string{
		"Sources/CLib/include/CLib.h":       {"swift:spm:./DeepTests", "swift:spm:./PlainTests"},
		"Sources/CLib/CLib.c":               {"swift:spm:./DeepTests", "swift:spm:./PlainTests"},
		"Native/Cxx/api/Cxx.hpp":            {"swift:spm:./DeepTests"},
		"Native/Cxx/Cxx.cpp":                {"swift:spm:./DeepTests"},
		"Sources/ObjCLib/include/ObjCLib.h": {"swift:spm:./DeepTests"},
		"Sources/ObjCLib/ObjCLib.m":         {"swift:spm:./DeepTests"},
		"Sources/Base/Base.swift":           {"swift:spm:./DeepTests"},
		"Sources/CSys/shim.h":               {"swift:spm:./WrapTests"},
		"Sources/ctool/main.c":              {"swift:spm:./ToolTests"},
		"Sources/inferred/main.c":           {"swift:spm:./ToolTests"},
		"Sources/Alone/Alone.swift":         {"swift:spm:./AloneTests"},
	} {
		if got, plan := selectedSwift(t, root, dirty); !slices.Equal(got, want) {
			t.Errorf("%s selected %q, want %q (unknown %+v)", dirty, got, want, plan.Unknown)
		}
	}
}

// SATS-V0-770: no change to a C-family target drops to a silent empty
// selection, and an unparsed dependency of one stays UNKNOWN.
func TestCFamilyTargetUncertaintyStaysUnknown_SATSV0770(t *testing.T) {
	root := cTargetFixture(t)
	for dirty, want := range map[string]string{
		"Sources/CLib/include/Deleted.h": affected.UnknownUnindexedSourcePath,
		"Sources/CSys/module.modulemap":  affected.UnknownUnownedDirtyPath,
	} {
		_, plan := selectedSwift(t, root, dirty)
		if !slices.ContainsFunc(plan.Unknown, func(unknown affected.Unknown) bool { return unknown.Reason == want && unknown.Detail == dirty }) {
			t.Errorf("%s: unknown %+v lacks %s", dirty, plan.Unknown, want)
		}
	}
	outside := t.TempDir()
	writeTree(t, outside, map[string]string{
		"Package.swift":            "import PackageDescription\nlet package = Package(name: \"P\", targets: [.target(name: \"CLib\", path: \"../CLib\"), .testTarget(name: \"KitTests\", dependencies: [\"CLib\"])])\n",
		"Tests/KitTests/Kit.swift": "import Testing\n@Test func kit() {}\n",
	})
	_, plan := selectedSwift(t, outside, "Tests/KitTests/Kit.swift")
	if got := unknownsOf(plan, affected.UnknownLanguageFrontier); !slices.Contains(got, FrontierManifestUnresolved) {
		t.Errorf("a target outside the root: unknown %q lacks %s", got, FrontierManifestUnresolved)
	}
	for name, dependencies := range map[string]string{"computed": "extra", "concatenated": "[\"Base\"] + extra", "called": "[make()]"} {
		unparsed := t.TempDir()
		writeTree(t, unparsed, map[string]string{
			"Package.swift":               "import PackageDescription\nlet package = Package(name: \"P\", targets: [.target(name: \"CLib\", dependencies: " + dependencies + "), .target(name: \"Kit\", dependencies: [\"CLib\"]), .testTarget(name: \"KitTests\", dependencies: [\"Kit\"])])\n",
			"Sources/CLib/include/CLib.h": "int c_value(void);\n",
			"Sources/Base/Base.swift":     "public let base = 1\n",
			"Sources/Kit/Kit.swift":       "public let kit = 1\n",
			"Tests/KitTests/Kit.swift":    "import Testing\n@Test func kit() {}\n",
		})
		_, plan := selectedSwift(t, unparsed, "Sources/Kit/Kit.swift")
		if got := unknownsOf(plan, affected.UnknownLanguageFrontier); !slices.Contains(got, FrontierManifestUnresolved) {
			t.Errorf("%s: unknown %q lacks %s", name, got, FrontierManifestUnresolved)
		}
	}
}

// SATS-V0-770: an Objective-C test target has no Swift test the plan could
// select, so a change that reaches it bears a named entry instead of leaving
// it out silently, and an unrelated change does not.
func TestObjectiveCTestTargetIsANamedFrontier_SATSV0770(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"Package.swift": `
import PackageDescription
let package = Package(name: "Mixed", targets: [
    .target(name: "Kit"),
    .target(name: "Other"),
    .testTarget(name: "KitObjCTests", dependencies: ["Kit"]),
    .testTarget(name: "OtherTests", dependencies: ["Other"]),
    .testTarget(name: "EmptyTests", dependencies: ["Other"], path: "Tests/OtherTests", sources: ["Empty.swift"]),
])
`,
		"Sources/Kit/Kit.swift":         "public let kit = 1\n",
		"Sources/Other/Other.swift":     "public let other = 1\n",
		"Tests/KitObjCTests/KitTests.m": "@import XCTest;\n@interface KitTests : XCTestCase\n@end\n",
		"Tests/OtherTests/Other.swift":  "import Testing\n@Test func other() {}\n",
	})
	_, reached := selectedSwift(t, root, "Sources/Kit/Kit.swift")
	if got := unknownsOf(reached, affected.UnknownLanguageFrontier); !slices.ContainsFunc(got, func(detail string) bool {
		return strings.HasPrefix(detail, FrontierFrameworkUnresolved)
	}) {
		t.Errorf("a change below an Objective-C test target has unknown %q", got)
	}
	selected, unrelated := selectedSwift(t, root, "Sources/Other/Other.swift")
	if !slices.Equal(selected, []string{"swift:spm:./OtherTests"}) || len(unrelated.Unknown) != 0 {
		t.Errorf("an unrelated change selected %q with unknown %+v", selected, unrelated.Unknown)
	}
}

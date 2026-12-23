// SPDX-License-Identifier: Apache-2.0
package swift

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// reaches fails unless changing dirty selects the test unit, or leaves the
// plan with an unknown when orUnknown is set.
func reaches(t *testing.T, name, root, dirty, test string, orUnknown bool) {
	t.Helper()
	got, plan := selectedSwift(t, root, dirty)
	if slices.Contains(got, test) || orUnknown && len(plan.Unknown) != 0 {
		return
	}
	t.Errorf("%s: changing %s selected %q, unknown %+v, want %s", name, dirty, got, plan.Unknown, test)
}

const farPackage = `.product(name: "P", package: "Local")`

// SATS-V0-770: a product list the scanner cannot read names no target, so a
// change to any target of that package reaches the target that depends on the
// product. The entry on that target cannot say so: it bears only on a plan
// that reaches the target, and the missing edge was the only way there.
func TestUnreadProductsReachTheirDependents_SATSV0770(t *testing.T) {
	const kitTests, inner = "swift:spm:./KitTests", "Local/Sources/Inner/I.swift"
	products := map[string]string{
		"computed targets":     `products: [.library(name: "P", targets: names)], `,
		"concatenated targets": `products: [.library(name: "P", targets: ["Inner"] + more)], `,
		"computed target":      `products: [.library(name: "P", targets: ["Hidden", inner])], `,
		"interpolated product": `products: [.library(name: "\(p)", targets: ["Inner"])], `,
		"interpolated target":  `products: [.library(name: "P", targets: ["\(i)"])], `,
		"computed list":        `products: extra, `,
		"unlisted product":     `products: [.library(name: "Q", targets: ["Inner"])], `,
		"unknown target":       `products: [.library(name: "P", targets: ["Gone"])], `,
	}
	for name, list := range products {
		root := productFixture(t, farPackage, localPath, list)
		reaches(t, name, root, inner, kitTests, false)
		if _, plan := selectedSwift(t, root, inner); !bears(plan, FrontierUnresolvedDependency) {
			t.Errorf("%s: the unplaced dependency bears no entry", name)
		}
		if got, plan := selectedSwift(t, root, "Sources/Alone/Alone.swift"); !slices.Equal(got, []string{"swift:spm:./AloneTests"}) || bears(plan, FrontierUnresolvedDependency) {
			t.Errorf("%s: an unrelated change selected %q, unknown %+v", name, got, plan.Unknown)
		}

		noTests := productFixture(t, farPackage, localPath, list)
		writeTree(t, noTests, map[string]string{"Local/Package.swift": "import PackageDescription\nlet package = Package(name: \"LocalName\", " + list + "targets: [.target(name: \"Inner\")])\n"})
		reaches(t, name+", Local without tests", noTests, inner, kitTests, false)

		// A Swift target that never imports the module, and a C target beside
		// Inner, which is what makes describe fall back to the scanner.
		swiftTarget := productFixture(t, farPackage, localPath, list)
		writeTree(t, swiftTarget, map[string]string{
			"Sources/ObjC/O.swift": "public let o = 1\n",
			"Local/Package.swift": "import PackageDescription\nlet package = Package(name: \"LocalName\", " + list +
				"targets: [.target(name: \"CPart\"), .target(name: \"Inner\")])\n",
			"Local/Sources/CPart/C.c": "int c(void) { return 1; }\n",
		})
		reaches(t, name+", Swift dependent", swiftTarget, inner, kitTests, false)
		reaches(t, name+", C target", swiftTarget, "Local/Sources/CPart/C.c", kitTests, false)
	}
	for name, fixture := range map[string][2]string{
		"product with no package": {`.product(name: "P")`, localPath},
		"plain name":              {`"P"`, localPath},
		"beside a remote":         {`.product(name: "P")`, remoteURL + ", " + localPath},
		"beside one outside":      {`.product(name: "P")`, `.package(path: "../Other"), ` + localPath},
		"unknown package":         {`.product(name: "P", package: "Renamed")`, localPath},
	} {
		reaches(t, name, productFixture(t, fixture[0], fixture[1], products["computed targets"]), inner, kitTests, false)
	}
	computed := productFixture(t, `.product(name: "P")`, `.package(path: local)`, innerProducts)
	if _, plan := selectedSwift(t, computed, "Sources/Alone/Alone.swift"); !bears(plan, FrontierManifestUnresolved) {
		t.Errorf("a package clause that was not read: unknown %+v", plan.Unknown)
	}
	if _, plan := selectedSwift(t, computed, "Sources/ObjC/O.m"); !bears(plan, FrontierUnresolvedDependency) {
		t.Errorf("its dependent: unknown %+v", plan.Unknown)
	}
	reaches(t, "computed package", productFixture(t, `.product(name: "P")`, `.package(path: local)`, products["computed targets"]), inner, kitTests, false)
}

// SATS-V0-770: describe prints a product dependency without its package, so a
// described root still reaches every target of a local package it cannot read.
func TestDescribedDependencyOnUnreadProducts_SATSV0770(t *testing.T) {
	root := productFixture(t, farPackage, localPath, `products: [.library(name: "P", targets: names)], `)
	writeTree(t, root, map[string]string{"Sources/ObjC/O.swift": "public let o = 1\n"})
	manifest := strings.ReplaceAll(readFixture(t, root, "Package.swift"), farPackage, "far")
	writeTree(t, root, map[string]string{"Package.swift": manifest})
	executable, _ := fakeSwift(t, `{"name":"Root","dependencies":[{"identity":"local","type":"fileSystem","path":"Local"}],"targets":[`+
		`{"name":"ObjC","type":"library","path":"Sources/ObjC","sources":["O.swift"],"product_dependencies":["P"]},`+
		`{"name":"Kit","type":"library","path":"Sources/Kit","sources":["Kit.swift"],"target_dependencies":["ObjC"]},`+
		`{"name":"KitTests","type":"test","path":"Tests/KitTests","sources":["KitTests.swift"],"target_dependencies":["Kit"]}]}`, 0)
	units, _ := unitsByID(t, Language{swift: executable}, root)
	if got := edges(units["swift:spm:./ObjC"]); !slices.Contains(got, "swift:spm:Local/Inner") {
		t.Errorf("ObjC edges %q lack Local/Inner", got)
	}
}

// SATS-V0-770: a macro target passes a change of its own dependencies on to
// the targets that use it, though its own files stay unmapped.
func TestMacroTargetsPassDependenciesOn_SATSV0770(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"Package.swift": `import PackageDescription
let package = Package(name: "P", targets: [
    .target(name: "Lib"), .target(name: "Alone"),
    .macro(name: "Macros", dependencies: ["Lib"]),
    .target(name: "Uses", dependencies: ["Macros"]),
    .testTarget(name: "UsesTests", dependencies: ["Uses"]), .testTarget(name: "AloneTests", dependencies: ["Alone"])])
`,
		"Sources/Lib/L.swift":      "public let l = 1\n",
		"Sources/Alone/A.swift":    "public let a = 1\n",
		"Sources/Macros/M.swift":   "import Lib\nlet m = 1\n",
		"Sources/Uses/U.swift":     "public let u = 1\n",
		"Tests/UsesTests/U.swift":  "import Testing\n@Test func u() {}\n",
		"Tests/AloneTests/A.swift": "import Testing\n@Test func a() {}\n",
	})
	reaches(t, "macro", root, "Sources/Lib/L.swift", "swift:spm:./UsesTests", false)
	if got, _ := selectedSwift(t, root, "Sources/Alone/A.swift"); !slices.Equal(got, []string{"swift:spm:./AloneTests"}) {
		t.Errorf("an unrelated change selected %q", got)
	}
	if _, plan := selectedSwift(t, root, "Sources/Macros/M.swift"); len(plan.Unknown) == 0 {
		t.Error("a change to the macro itself is silent")
	}
	declaration := strings.Replace(previewReadsA, `"A"`, `"Macros"`, 1)
	writeTree(t, root, map[string]string{"Preview/Mac/App.swift": "let a = 1\n", UnmappedSourcesPath: declaration})
	if _, plan := selectedSwift(t, root, "Sources/Alone/A.swift"); !bears(plan, FrontierUnmappedDeclaration) {
		t.Errorf("a declaration that reads a macro was accepted: unknown %+v", plan.Unknown)
	}

	// The macro is one of the targets behind a product list that was not read.
	behind := productFixture(t, farPackage, localPath, "")
	writeTree(t, behind, map[string]string{
		"Local/Package.swift": `import PackageDescription
let package = Package(name: "LocalName", products: extra, dependencies: [.package(path: "../Deep")],
    targets: [.macro(name: "Macros", dependencies: [.product(name: "D", package: "Deep")])])
`,
		"Local/Sources/Macros/M.swift": "let m = 1\n",
		"Deep/Package.swift":           "import PackageDescription\nlet package = Package(name: \"Deep\", products: [.library(name: \"D\", targets: [\"DeepLib\"])], targets: [.target(name: \"DeepLib\")])\n",
		"Deep/Sources/DeepLib/D.swift": "public let d = 1\n",
	})
	reaches(t, "macro of a local package", behind, "Deep/Sources/DeepLib/D.swift", "swift:spm:./KitTests", false)

	manifest := strings.Replace(readFixture(t, root, "Package.swift"), `.macro(name: "Macros"`, `.macro(name: macros`, 1)
	writeTree(t, root, map[string]string{"Package.swift": manifest})
	if _, plan := selectedSwift(t, root, "Sources/Lib/L.swift"); !bears(plan, FrontierManifestUnresolved) {
		t.Errorf("a computed macro name: unknown %+v", plan.Unknown)
	}
}

// SATS-V0-770: a launcher that locates a product by a name built at run time
// is reached by a change to any executable, and bears its entry then.
func TestUnresolvedLauncherIsReachedByExecutables_SATSV0770(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"Package.swift":           "import PackageDescription\nlet package = Package(name: \"P\", targets: [.executableTarget(name: \"tool\"), .testTarget(name: \"LTests\")])\n",
		"Sources/tool/main.swift": "print(1)\n",
		"Tests/LTests/L.swift":    "import XCTest\nfinal class LTests: XCTestCase {\n  func testRun() throws {\n    let process = Process()\n    process.executableURL = productsDirectory.appendingPathComponent(name)\n  }\n}\n",
	})
	reaches(t, "launcher", root, "Sources/tool/main.swift", "swift:spm:./LTests", false)
	if _, plan := selectedSwift(t, root, "Sources/tool/main.swift"); !bears(plan, FrontierUnresolvedLaunch) {
		t.Errorf("unknown %+v", plan.Unknown)
	}
}

// SATS-V0-770: a C-family file that cannot be read may name the executable it
// starts, so a change to that executable is unknown.
func TestUnreadableLauncherIsPluginWide_SATSV0770(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"Package.swift":           "import PackageDescription\nlet package = Package(name: \"P\", targets: [.executableTarget(name: \"tool\"), .target(name: \"Runner\"), .testTarget(name: \"RTests\", dependencies: [\"Runner\"])])\n",
		"Sources/tool/main.swift": "print(1)\n",
		"Sources/Runner/R.m":      strings.Repeat("\n", affected.MaxSourceBytes+1),
		"Tests/RTests/R.swift":    "import Testing\n@Test func r() {}\n",
	})
	if _, plan := selectedSwift(t, root, "Sources/tool/main.swift"); !bears(plan, FrontierUnreadableSource) {
		t.Errorf("unknown %+v lacks %s", plan.Unknown, FrontierUnreadableSource)
	}
}

// SATS-V0-770: a comment inside a package clause does not hide that it leads
// outside the repository.
func TestCommentedOutsidePackageIsNamed_SATSV0770(t *testing.T) {
	for _, clause := range []string{`.package(path: "../Other")`, `.package( /* c */ path: "../Other")`, ".package( // c\n path: \"../Other\")"} {
		root := productFixture(t, `.product(name: "X", package: "Other")`, clause, innerProducts)
		if _, plan := selectedSwift(t, root, "Sources/Alone/Alone.swift"); !bears(plan, FrontierCrossRepositoryPackage) {
			t.Errorf("%s: unknown %+v", clause, plan.Unknown)
		}
	}
}

// xcodeChain is a project whose Swift framework Lib reaches the Swift test
// bundle AppTests only through Middle, a target with no Swift file. Alone and
// AloneTests are unrelated.
func xcodeChain(t *testing.T, middle, extra string) string {
	t.Helper()
	const pbx = `
#01 = { isa = PBXProject; mainGroup = #02; };
#02 = { isa = PBXGroup; children = (#10, #11, #12, #13, #14, #15, ); sourceTree = "<group>"; };
#10 = { isa = PBXFileReference; path = Lib.swift; sourceTree = "<group>"; };
#11 = { isa = PBXFileReference; path = AppTests.swift; sourceTree = "<group>"; };
#12 = { isa = PBXFileReference; path = "O.m"; sourceTree = "<group>"; };
#13 = { isa = PBXFileReference; path = Alone.swift; sourceTree = "<group>"; };
#14 = { isa = PBXFileReference; path = AloneTests.swift; sourceTree = "<group>"; };
#15 = { isa = PBXFileReference; path = Gone.m; sourceTree = "<group>"; };
#16 = { isa = PBXFileReference; path = Lib.framework; sourceTree = BUILT_PRODUCTS_DIR; };
#17 = { isa = PBXReferenceProxy; path = Far.framework; sourceTree = BUILT_PRODUCTS_DIR; };
#20 = { isa = PBXBuildFile; fileRef = #10; };
#21 = { isa = PBXBuildFile; fileRef = #11; };
#22 = { isa = PBXBuildFile; fileRef = #12; };
#23 = { isa = PBXBuildFile; fileRef = #13; };
#24 = { isa = PBXBuildFile; fileRef = #14; };
#25 = { isa = PBXBuildFile; fileRef = #15; };
#26 = { isa = PBXBuildFile; fileRef = #16; };
#27 = { isa = PBXBuildFile; fileRef = #17; };
#30 = { isa = PBXSourcesBuildPhase; files = (#20, ); };
#31 = { isa = PBXSourcesBuildPhase; files = (#21, ); };
#32 = { isa = PBXSourcesBuildPhase; files = (#22, ); };
#33 = { isa = PBXSourcesBuildPhase; files = (#23, ); };
#34 = { isa = PBXSourcesBuildPhase; files = (#24, ); };
#35 = { isa = PBXSourcesBuildPhase; files = (#25, ); };
#36 = { isa = PBXFrameworksBuildPhase; files = (#26, ); };
#37 = { isa = PBXFrameworksBuildPhase; files = (#27, ); };
#40 = { isa = PBXNativeTarget; name = Lib; buildPhases = (#30, ); dependencies = (); productReference = #16; productType = "com.apple.product-type.framework"; };
#42 = { isa = PBXNativeTarget; name = AppTests; buildPhases = (#31, ); dependencies = (#51, ); productType = "com.apple.product-type.bundle.unit-test"; };
#43 = { isa = PBXNativeTarget; name = Alone; buildPhases = (#33, ); dependencies = (); productType = "com.apple.product-type.framework"; };
#44 = { isa = PBXNativeTarget; name = AloneTests; buildPhases = (#34, ); dependencies = (#53, ); productType = "com.apple.product-type.bundle.unit-test"; };
#50 = { isa = PBXTargetDependency; target = #40; };
#51 = { isa = PBXTargetDependency; target = #41; };
#52 = { isa = PBXTargetDependency; name = Far; targetProxy = #90; };
#53 = { isa = PBXTargetDependency; target = #43; };
#54 = { isa = XCSwiftPackageProductDependency; productName = Unknown; };
`
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"App.xcodeproj/project.pbxproj": strings.ReplaceAll(pbx+middle+"\n"+extra, "#", xcodeID),
		"Lib.swift":                     "public let lib = 1\n",
		"O.m":                           "int o(void) { return 1; }\n",
		"Alone.swift":                   "public let alone = 1\n",
		"AppTests.swift":                "import XCTest\nfinal class AppTests: XCTestCase { func testApp() {} }\n",
		"AloneTests.swift":              "import XCTest\nfinal class AloneTests: XCTestCase { func testAlone() {} }\n",
		"Local/Package.swift":           "import PackageDescription\nlet package = Package(name: \"Local\", " + innerProducts + "targets: [.target(name: \"Inner\")])\n",
		"Local/Sources/Inner/I.swift":   "public let inner = 1\n",
		"Far.xcodeproj/project.pbxproj": strings.ReplaceAll(`
#01 = { isa = PBXProject; mainGroup = #02; };
#02 = { isa = PBXGroup; children = (#10, ); sourceTree = "<group>"; };
#10 = { isa = PBXFileReference; path = Far.swift; sourceTree = "<group>"; };
#20 = { isa = PBXBuildFile; fileRef = #10; };
#30 = { isa = PBXSourcesBuildPhase; files = (#20, ); };
#40 = { isa = PBXNativeTarget; name = Far; buildPhases = (#30, ); dependencies = (); productType = "com.apple.product-type.framework"; };
`, "#", "BBBBBBBBBBBBBBBBBBBBBB"),
		"Far.swift": "public let far = 1\n",
	})
	return root
}

const (
	xcodeID       = "AAAAAAAAAAAAAAAAAAAAAA"
	objcFramework = `#41 = { isa = PBXNativeTarget; name = ObjC; buildPhases = (#32, ); dependencies = (#50, ); productType = "com.apple.product-type.framework"; };`
)

// SATS-V0-770: an Xcode target with no Swift file passes a change on, so the
// Swift tests behind it are selected and unrelated ones are not.
func TestXcodeTargetWithoutSwiftKeepsTheChain_SATSV0770(t *testing.T) {
	const appTests = "swift:xcode:App.xcodeproj/AppTests"
	for name, fixture := range map[string]struct{ middle, dirty string }{
		"Objective-C framework":   {objcFramework, "Lib.swift"},
		"its own source":          {objcFramework, "O.m"},
		"aggregate target":        {`#41 = { isa = PBXAggregateTarget; name = All; buildPhases = (); dependencies = (#50, ); };`, "Lib.swift"},
		"legacy target":           {`#41 = { isa = PBXLegacyTarget; name = Tool; buildPhases = (); dependencies = (#50, ); };`, "Lib.swift"},
		"linked product":          {`#41 = { isa = PBXNativeTarget; name = ObjC; buildPhases = (#32, #36, ); dependencies = (); productType = "com.apple.product-type.framework"; };`, "Lib.swift"},
		"other project":           {`#41 = { isa = PBXNativeTarget; name = ObjC; buildPhases = (#32, ); dependencies = (#52, ); productType = "com.apple.product-type.framework"; };`, "Far.swift"},
		"other project's product": {`#41 = { isa = PBXNativeTarget; name = ObjC; buildPhases = (#32, #37, ); dependencies = (); productType = "com.apple.product-type.framework"; };`, "Far.swift"},
		"unknown local product":   {`#41 = { isa = PBXNativeTarget; name = ObjC; buildPhases = (#32, ); dependencies = (); packageProductDependencies = (#54, ); productType = "com.apple.product-type.framework"; };`, "Local/Sources/Inner/I.swift"},
		"shared target name": {`#41 = { isa = PBXNativeTarget; name = Lib; buildPhases = (#32, ); dependencies = (#50, ); productType = "com.apple.product-type.framework"; };
#45 = { isa = PBXNativeTarget; name = Lib; buildPhases = (); dependencies = (); productType = "com.apple.product-type.framework"; };`, "Lib.swift"},
	} {
		root := xcodeChain(t, fixture.middle, "")
		reaches(t, name, root, fixture.dirty, appTests, false)
		if _, plan := selectedSwift(t, root, "Alone.swift"); bears(plan, FrontierDynamicTestDiscovery) != (name == "legacy target") ||
			name == "legacy target" && !bears(plan, FrontierDynamicTestDiscovery+":Tool:external build tool") {
			t.Errorf("%s: unknown %+v", name, plan.Unknown)
		}
		if got, _ := selectedSwift(t, root, "Alone.swift"); !slices.Equal(got, []string{"swift:xcode:App.xcodeproj/AloneTests"}) {
			t.Errorf("%s: an unrelated change selected %q", name, got)
		}
	}
}

// SATS-V0-770: an Objective-C test bundle has no Swift test to select, so the
// plan that reaches it says so, and a C-family source no target is known to
// compile stays unknown.
func TestXcodeObjectiveCUncertaintyIsNamed_SATSV0770(t *testing.T) {
	const bundle = `#46 = { isa = PBXNativeTarget; name = ObjCTests; buildPhases = (#32, ); dependencies = (#50, ); productType = "com.apple.product-type.bundle.unit-test"; };`
	root := xcodeChain(t, objcFramework, bundle)
	if _, plan := selectedSwift(t, root, "Lib.swift"); !bears(plan, FrontierFrameworkUnresolved) {
		t.Errorf("Objective-C test bundle: unknown %+v", plan.Unknown)
	}
	if _, plan := selectedSwift(t, root, "Alone.swift"); bears(plan, FrontierFrameworkUnresolved) {
		t.Errorf("an unrelated change bears it: %+v", plan.Unknown)
	}
	gone := xcodeChain(t, strings.Replace(objcFramework, "#32", "#35", 1), "")
	if _, plan := selectedSwift(t, gone, "O.m"); len(plan.Unknown) == 0 {
		t.Error("a change to a source outside the target is silent")
	}
}

// SATS-V0-770: the C-family sources of an Xcode target give one canonical
// list, whatever the order of their object ids and however often a file is
// referenced. Otherwise the whole graph is refused.
func TestXcodeCFamilySourcesAreCanonical_SATSV0770(t *testing.T) {
	const framework = `#41 = { isa = PBXNativeTarget; name = ObjC; buildPhases = (#38, ); dependencies = (#50, ); productType = "com.apple.product-type.framework"; };
#60 = { isa = PBXBuildFile; fileRef = #61; };
#62 = { isa = PBXBuildFile; fileRef = #63; };
#38 = { isa = PBXSourcesBuildPhase; files = (#60, #62, ); };
`
	for name, second := range map[string]string{"ids out of path order": "A.m", "two references to one file": "B.m"} {
		root := xcodeChain(t, framework+`#61 = { isa = PBXFileReference; path = B.m; sourceTree = SOURCE_ROOT; };
#63 = { isa = PBXFileReference; path = `+second+`; sourceTree = SOURCE_ROOT; };`, "")
		writeTree(t, root, map[string]string{"A.m": "int a;\n", "B.m": "int b;\n"})
		for _, dirty := range []string{"Lib.swift", second} {
			reaches(t, name, root, dirty, "swift:xcode:App.xcodeproj/AppTests", false)
		}
	}
}

// SATS-V0-770: a manifest may declare a name twice, in two #if branches. The
// graph is still built, and a change behind either declaration reaches the
// target that uses the name.
func TestRepeatedPackageTargetsAreOneUnit_SATSV0770(t *testing.T) {
	const (
		library = `.target(name: "Part", dependencies: ["Inner"], path: "Part")`
		binary  = `.binaryTarget(name: "Part", path: "Part.xcframework")`
		macro   = `.macro(name: "Part", dependencies: ["Inner"])`
		swift   = `.target(name: "Part", path: "SwiftPart")`
	)
	for name, pair := range map[string][2]string{
		"binary and C":    {binary, library},
		"C and binary":    {library, binary},
		"C twice":         {library, `.target(name: "Part", dependencies: [.product(name: "Gone", package: "Gone")], path: "Other")`},
		"Swift and C":     {swift, library},
		"macro twice":     {macro, `.macro(name: "Part")`},
		"macro and C":     {macro, `.target(name: "Part", path: "Other")`},
		"binary, plain":   {library, `.binaryTarget(name: "Part", url: "https://example.invalid/p.zip", checksum: "0")`},
		"macro and Swift": {macro, swift},
	} {
		root := t.TempDir()
		writeTree(t, root, map[string]string{
			"Package.swift": "import PackageDescription\nvar targets: [Target] = []\n#if os(Linux)\ntargets = [" + pair[0] + "]\n#else\ntargets = [" + pair[1] + "]\n#endif\n" +
				`let package = Package(name: "Kit", targets: targets + [.target(name: "Inner"), .testTarget(name: "KitTests", dependencies: ["Part"])])` + "\n",
			"Sources/Inner/I.swift":  "public let inner = 1\n",
			"Part/p.c":               "int p;\n",
			"Other/o.c":              "int o;\n",
			"Part.xcframework/p.h":   "int p;\n",
			"SwiftPart/P.swift":      "public let part = 1\n",
			"Tests/KitTests/K.swift": "import XCTest\nfinal class KitTests: XCTestCase { func testKit() {} }\n",
		})
		reaches(t, name, root, "Sources/Inner/I.swift", "swift:spm:./KitTests", false)
		if name != "C twice" {
			continue
		}
		reaches(t, name, root, "Part/p.c", "swift:spm:./KitTests", false)
		reaches(t, name, root, "Other/o.c", "swift:spm:./KitTests", false)
		if _, plan := selectedSwift(t, root, "Other/o.c"); !bears(plan, FrontierUnresolvedDependency) {
			t.Errorf("%s: unknown %+v, want the second declaration's unplaced product", name, plan.Unknown)
		}
	}
}

// SATS-V0-770: a built product named by a plain file reference reaches the
// targets that make a product of that file name, in every project. One that no
// target makes is an unknown, and still reaches what it may mean.
func TestXcodeProductsAreMatchedByFileName_SATSV0770(t *testing.T) {
	const (
		appTests = "swift:xcode:App.xcodeproj/AppTests"
		linking  = `#41 = { isa = PBXNativeTarget; name = ObjC; buildPhases = (#32, #38, ); dependencies = (); productType = "com.apple.product-type.framework"; };
`
		tool = `#47 = { isa = PBXLegacyTarget; name = Tool; buildPhases = (); dependencies = (#50, ); };`
		link = `#38 = { isa = PBXFrameworksBuildPhase; files = (#60, ); };
#60 = { isa = PBXBuildFile; fileRef = #61; };
#61 = { isa = PBXFileReference; path = %; };
`
	)
	for name, fixture := range map[string]struct {
		middle, reference, dirty string
		placed                   bool
		lib                      string // what Lib records, when not Lib.framework
	}{
		"other project's product":   {linking, "Far.framework; sourceTree = BUILT_PRODUCTS_DIR", "Far.swift", true, ""},
		"in a directory":            {linking, "PackageFrameworks/Far.framework; sourceTree = BUILT_PRODUCTS_DIR", "Far.swift", true, ""},
		"second reference":          {linking, "Lib.framework; sourceTree = BUILT_PRODUCTS_DIR", "Lib.swift", true, ""},
		"Swift tests, no import":    {"", "Far.framework; sourceTree = BUILT_PRODUCTS_DIR", "Far.swift", true, ""},
		"no such product":           {linking, "Gone.framework; sourceTree = BUILT_PRODUCTS_DIR", "Far.swift", false, ""},
		"Swift tests, no product":   {"", "Gone.framework; sourceTree = BUILT_PRODUCTS_DIR", "Far.swift", false, ""},
		"perhaps an unrecorded one": {linking + tool, "libgone.a; sourceTree = BUILT_PRODUCTS_DIR", "Lib.swift", false, ""},
		"only its own":              {"", "AppTests.xctest; sourceTree = BUILT_PRODUCTS_DIR", "Far.swift", false, ""},
		"a setting in the link":     {"", `"$(LIB).framework"; sourceTree = BUILT_PRODUCTS_DIR`, "Lib.swift", false, ""},
		"a setting in the record":   {"", "Lib.framework; sourceTree = BUILT_PRODUCTS_DIR", "Lib.swift", false, `"$(TARGET_NAME).framework"`},
		"another name for Lib":      {"", "Lib-Debug.framework; sourceTree = BUILT_PRODUCTS_DIR", "Lib.swift", false, ""},
		"a system framework":        {"", "System/Library/Frameworks/UIKit.framework; sourceTree = SDKROOT", "AppTests.swift", true, ""},
		"a developer framework":     {"", "Library/Frameworks/XCTest.framework; sourceTree = DEVELOPER_DIR", "AppTests.swift", true, ""},
	} {
		root := xcodeChain(t, fixture.middle, strings.Replace(link, "%", fixture.reference, 1))
		app, far := readFixture(t, root, "App.xcodeproj/project.pbxproj"), readFixture(t, root, "Far.xcodeproj/project.pbxproj")
		if fixture.lib != "" {
			app = strings.Replace(app, "16 = { isa = PBXFileReference; path = Lib.framework;", "16 = { isa = PBXFileReference; path = "+fixture.lib+";", 1)
		}
		// Every target but Tool records its product.
		for index, target := range []string{"ObjC", "AppTests", "Alone", "AloneTests"} {
			id := fmt.Sprintf("%s7%d", xcodeID, index)
			app = strings.Replace(app, "name = "+target+";", "name = "+target+"; productReference = "+id+";", 1) +
				"\n" + id + " = { isa = PBXFileReference; path = " + target + ".xctest; sourceTree = BUILT_PRODUCTS_DIR; };\n"
		}
		if fixture.middle == "" {
			app = strings.Replace(app, "31, ); dependencies = ("+xcodeID+"51, );", "31, "+xcodeID+"38, ); dependencies = ();", 1)
		}
		const farID = "BBBBBBBBBBBBBBBBBBBBBB"
		far = strings.Replace(far, "name = Far;", "name = Far; productReference = "+farID+"16;", 1) +
			farID + "16 = { isa = PBXFileReference; path = Far.framework; sourceTree = BUILT_PRODUCTS_DIR; };\n"
		writeTree(t, root, map[string]string{"App.xcodeproj/project.pbxproj": app, "Far.xcodeproj/project.pbxproj": far})
		reaches(t, name, root, fixture.dirty, appTests, false)
		// AppTests always bears the entry for ObjC, a target without Swift.
		if _, plan := selectedSwift(t, root, fixture.dirty); fixture.middle == "" && bears(plan, FrontierUnresolvedDependency) == fixture.placed {
			t.Errorf("%s: placed %v, unknown %+v", name, fixture.placed, plan.Unknown)
		}
		// Only an unplaced product may be a package's.
		if got, _ := selectedSwift(t, root, "Local/Sources/Inner/I.swift"); slices.Contains(got, appTests) == fixture.placed {
			t.Errorf("%s: placed %v, a package's change selected %q", name, fixture.placed, got)
		}
		// Only an unplaced product may be Alone's under another name.
		want := []string{"swift:xcode:App.xcodeproj/AloneTests"}
		if !fixture.placed {
			want = append(want, appTests)
		}
		if got, plan := selectedSwift(t, root, "Alone.swift"); !slices.Equal(got, want) || bears(plan, FrontierUnresolvedDependency) == fixture.placed {
			t.Errorf("%s: placed %v, a change to Alone selected %q, unknown %+v", name, fixture.placed, got, plan.Unknown)
		}
	}
}

// SATS-V0-770: another target that records the linked file name does not hide a
// target of the same project that may make the product too.
func TestAMatchKeepsTheProjectsOwnProducts_SATSV0770(t *testing.T) {
	const (
		appTests = "swift:xcode:App.xcodeproj/AppTests"
		farID    = "BBBBBBBBBBBBBBBBBBBBBB"
		link     = `#38 = { isa = PBXFrameworksBuildPhase; files = (#60, ); };
#60 = { isa = PBXBuildFile; fileRef = #61; };
#61 = { isa = PBXFileReference; path = Lib.framework; sourceTree = BUILT_PRODUCTS_DIR; };
`
	)
	for _, own := range []bool{false, true} {
		for _, row := range []struct {
			maker, recorded string
			reached         bool
		}{
			{"Lib", "", true},
			{"Lib", `"$(PRODUCT_NAME).framework"`, true},
			{"Lib", `"${PRODUCT_NAME}.framework"`, true},
			{"Lib", "lib.framework", true},
			{"Lib", "Lib.a", true},
			{"Lib", "Other.framework", true}, // SATS-V0-796: by the target's name
			// Kit is not named after the linked file, so its name adds no edge.
			// The two build settings also leave its names open (SATS-V0-796);
			// only mayMake reaches the other three.
			{"Kit", "", true},
			{"Kit", `"$(PRODUCT_NAME).framework"`, true},
			{"Kit", `"${PRODUCT_NAME}.framework"`, true},
			{"Kit", "lib.framework", true},
			{"Kit", "LIB.a", true},
			{"Kit", "Other.framework", false},
		} {
			recorded, reached := row.recorded, row.reached
			name := fmt.Sprintf("%s records %q, own project matches %v", row.maker, recorded, own)
			root := xcodeChain(t, "", link)
			app, far := readFixture(t, root, "App.xcodeproj/project.pbxproj"), readFixture(t, root, "Far.xcodeproj/project.pbxproj")
			app = strings.Replace(app, "31, ); dependencies = ("+xcodeID+"51, );", "31, "+xcodeID+"38, ); dependencies = ();", 1)
			app = strings.Replace(app, "name = Lib;", "name = "+row.maker+";", 1)
			if recorded == "" {
				app = strings.Replace(app, "productReference = "+xcodeID+"16; ", "", 1)
			} else {
				app = strings.Replace(app, "16 = { isa = PBXFileReference; path = Lib.framework;", "16 = { isa = PBXFileReference; path = "+recorded+";", 1)
			}
			alone, matching := "Alone.framework", "Far.swift"
			if own {
				alone, matching = "Lib.framework", "Alone.swift"
			} else {
				far = strings.Replace(far, "name = Far;", "name = Far; productReference = "+farID+"16;", 1) +
					farID + "16 = { isa = PBXFileReference; path = Lib.framework; sourceTree = BUILT_PRODUCTS_DIR; };\n"
			}
			for id, target := range map[string]string{"70": "Alone", "71": "AloneTests"} {
				product := alone
				if target == "AloneTests" {
					product = "AloneTests.xctest"
				}
				app = strings.Replace(app, "name = "+target+";", "name = "+target+"; productReference = "+xcodeID+id+";", 1) +
					"\n" + xcodeID + id + " = { isa = PBXFileReference; path = " + product + "; sourceTree = BUILT_PRODUCTS_DIR; };\n"
			}
			writeTree(t, root, map[string]string{"App.xcodeproj/project.pbxproj": app, "Far.xcodeproj/project.pbxproj": far})
			reaches(t, name, root, matching, appTests, false)
			got, plan := selectedSwift(t, root, "Lib.swift")
			if slices.Contains(got, appTests) != reached || bears(plan, FrontierUnresolvedDependency) {
				t.Errorf("%s: a change to Lib.swift selected %q, unknown %+v, want AppTests %v", name, got, plan.Unknown, reached)
			}
			// A target that records an unrelated name stays unreached.
			if got, _ := selectedSwift(t, root, "Alone.swift"); slices.Contains(got, appTests) != own {
				t.Errorf("%s: a change to Alone selected %q", name, got)
			}
		}
	}
}

func readFixture(t *testing.T, root, relative string) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relative)))
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

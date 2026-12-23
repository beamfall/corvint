// SPDX-License-Identifier: Apache-2.0
package swift

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// bears reports whether a plan has a language frontier entry of this kind.
func bears(plan affected.Plan, entry string) bool {
	return slices.ContainsFunc(unknownsOf(plan, affected.UnknownLanguageFrontier), func(detail string) bool {
		return detail == entry || strings.HasPrefix(detail, entry+":") || strings.HasPrefix(detail, entry+" ")
	})
}

// productFixture is a root package whose Objective-C target depends, by the
// entry given, on a product of the local package below Local whose name is not
// its target's. No Swift import records either edge.
func productFixture(t *testing.T, dependency, packages, products string) string {
	t.Helper()
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"Package.swift": "import PackageDescription\nlet package = Package(name: \"Root\", dependencies: [" + packages + "], targets: [\n" +
			".target(name: \"ObjC\", dependencies: [" + dependency + "]),\n" +
			".target(name: \"Kit\", dependencies: [\"ObjC\"]),\n.target(name: \"Alone\"),\n" +
			".testTarget(name: \"KitTests\", dependencies: [\"Kit\"]),\n.testTarget(name: \"AloneTests\", dependencies: [\"Alone\"])])\n",
		"Sources/ObjC/include/O.h":          "int o(void);\n",
		"Sources/ObjC/O.m":                  "int o(void) { return 1; }\n",
		"Sources/Kit/Kit.swift":             "public let kit = 1\n",
		"Sources/Alone/Alone.swift":         "public let alone = 1\n",
		"Tests/KitTests/KitTests.swift":     "import Testing\n@Test func kit() {}\n",
		"Tests/AloneTests/AloneTests.swift": "import Testing\n@Test func alone() {}\n",
		"Local/Package.swift": "import PackageDescription\nlet package = Package(name: \"LocalName\", " + products +
			"targets: [.target(name: \"Inner\"), .testTarget(name: \"InnerTests\", dependencies: [\"Inner\"])])\n",
		"Local/Sources/Inner/I.swift":          "public let inner = 1\n",
		"Local/Tests/InnerTests/ITests.swift":  "import Testing\n@Test func inner() {}\n",
		"Local/Tests/InnerTests/Helpers.swift": "let helper = 1\n",
	})
	return root
}

const (
	localPath     = `.package(path: "Local")`
	remoteURL     = `.package(url: "https://example.com/org/Far.git", from: "1.0.0")`
	innerProducts = `products: [.library(name: "P", targets: ["Inner"])], `
)

// SATS-V0-770: a dependency on a product of a local package reaches the
// targets of the product, whatever it is called and however the entry names
// it, and bears no entry.
func TestLocalPackageProductsReachTheirTargets_SATSV0770(t *testing.T) {
	want := []string{"swift:spm:./KitTests", "swift:spm:Local/InnerTests"}
	for name, fixture := range map[string][3]string{
		"by package directory": {`.product(name: "P", package: "Local")`, localPath, innerProducts},
		"by package name":      {`.product(name: "P", package: "LocalName")`, localPath, innerProducts},
		"by label":             {`.product(name: "P", package: "Label")`, `.package(name: "Label", path: "./Local")`, innerProducts},
		"beside a remote":      {`.product(name: "P", package: "Local", condition: .when(platforms: [.macOS]))`, remoteURL + ", " + localPath, innerProducts},
		"by plain name":        {`"P"`, localPath, innerProducts},
		"typed product":        {`.product(name: "P", package: "Local")`, localPath, `products: [.library(name: "P", type: .dynamic, targets: ["Inner"])], `},
	} {
		root := productFixture(t, fixture[0], fixture[1], fixture[2])
		got, plan := selectedSwift(t, root, "Local/Sources/Inner/I.swift")
		if !slices.Equal(got, want) || len(plan.Unknown) != 0 {
			t.Errorf("%s: selected %q with unknown %+v, want %q", name, got, plan.Unknown, want)
		}
	}
}

// SATS-V0-770: a dependency name that names nothing observed and no remote
// package's product bears a named entry on the plans that reach its target,
// and on no other.
func TestUnplacedDependencyIsANamedFrontier_SATSV0770(t *testing.T) {
	for name, fixture := range map[string]struct {
		dependency, packages, products string
		raised                         bool
	}{
		"remote product":               {`.product(name: "FarKit", package: "Far")`, remoteURL, "", false},
		"remote product by label":      {`.product(name: "FarKit", package: "Lbl")`, `.package(name: "Lbl", url: "https://example.com/org/Far", from: "1.0.0")`, "", false},
		"registry product":             {`.product(name: "FarKit", package: "org.far")`, `.package(id: "org.far", from: "1.0.0")`, "", false},
		"remote product by plain name": {`"Far"`, remoteURL, "", false},
		"plain name of no package":     {`"Gone"`, "", "", true},
		"plain name beside a remote":   {`"Gone"`, remoteURL, "", true},
		"undeclared package":           {`.product(name: "FarKit", package: "Other")`, remoteURL, "", true},
		"unlisted local product":       {`.product(name: "Q", package: "Local")`, localPath, innerProducts, true},
		"no local products":            {`.product(name: "P", package: "Local")`, localPath, "", true},
		"computed local products":      {`.product(name: "P", package: "Local")`, localPath, "products: extra, ", true},
		"computed product list tail":   {`.product(name: "P", package: "Local")`, localPath, `products: [.library(name: "P", targets: ["Inner"])] + extra, `, true},
		"local package over a remote":  {`.product(name: "Q", package: "Local")`, localPath + `, .package(url: "https://example.com/org/Local", from: "1.0.0")`, innerProducts, true},
		"computed product entry":       {`.product(name: "P", package: "Local")`, localPath, `products: [.library(name: "P", targets: ["Inner"]), make()], `, true},
		"computed product targets":     {`.product(name: "P", package: "Local")`, localPath, `products: [.library(name: "P", targets: names)], `, true},
		"product of an unseen target":  {`.product(name: "P", package: "Local")`, localPath, `products: [.library(name: "P", targets: ["Hidden"])], `, true},
		"absent local package":         {`.product(name: "P", package: "Missing")`, `.package(path: "Missing")`, innerProducts, true},
		"computed package path":        {`.product(name: "P", package: "Local")`, `.package(path: directory)`, innerProducts, true},
	} {
		root := productFixture(t, fixture.dependency, fixture.packages, fixture.products)
		if _, plan := selectedSwift(t, root, "Sources/ObjC/O.m"); bears(plan, FrontierUnresolvedDependency) != fixture.raised {
			t.Errorf("%s: unknown %+v, want the entry %t", name, plan.Unknown, fixture.raised)
		}
		if got, plan := selectedSwift(t, root, "Sources/Alone/Alone.swift"); bears(plan, FrontierUnresolvedDependency) || !slices.Equal(got, []string{"swift:spm:./AloneTests"}) {
			t.Errorf("%s: an unrelated change selected %q with unknown %+v", name, got, plan.Unknown)
		}
	}
}

// SATS-V0-770: a Swift target's declared dependency names are placed too, and
// a macro target, which the graph has no unit for, is not, whatever another
// package calls its targets.
func TestSwiftTargetDependenciesArePlaced_SATSV0770(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"Package.swift": `
import PackageDescription
let package = Package(name: "P", targets: [
    .macro(name: "Macros"),
    .binaryTarget(name: "Far", url: "https://example.com/f.zip", checksum: "0"),
    .binaryTarget(name: "Near", path: "Near.xcframework"),
    .target(name: "Uses", dependencies: ["Macros"]),
    .target(name: "Gone", dependencies: ["Missing"]),
    .target(name: "Binary", dependencies: ["Far", .target(name: "Near")]),
    .testTarget(name: "UsesTests", dependencies: ["Uses"]),
    .testTarget(name: "GoneTests", dependencies: ["Gone"]),
    .testTarget(name: "BinaryTests", dependencies: ["Binary"]),
])
`,
		"Sources/Macros/M.swift":       "let macros = 1\n",
		"Other/Package.swift":          "import PackageDescription\nlet package = Package(name: \"Other\", targets: [.target(name: \"Macros\")])\n",
		"Other/Sources/Macros/N.swift": "public let namesake = 1\n",
		"Sources/Uses/U.swift":         "public let uses = 1\n",
		"Sources/Gone/G.swift":         "public let gone = 1\n",
		"Sources/Binary/B.swift":       "public let binary = 1\n",
		"Near.xcframework/Headers/N.h": "int n(void);\n",
		"Tests/UsesTests/U.swift":      "import Testing\n@Test func uses() {}\n",
		"Tests/GoneTests/G.swift":      "import Testing\n@Test func gone() {}\n",
		"Tests/BinaryTests/B.swift":    "import Testing\n@Test func binary() {}\n",
	})
	for dirty, raised := range map[string]bool{"Sources/Uses/U.swift": true, "Sources/Gone/G.swift": true, "Sources/Binary/B.swift": false} {
		if _, plan := selectedSwift(t, root, dirty); bears(plan, FrontierUnresolvedDependency) != raised {
			t.Errorf("%s: unknown %+v, want the entry %t", dirty, plan.Unknown, raised)
		}
	}
	if got, plan := selectedSwift(t, root, "Near.xcframework/Headers/N.h"); !slices.Equal(got, []string{"swift:spm:./BinaryTests"}) {
		t.Errorf("a binary target's header selected %q with unknown %+v", got, plan.Unknown)
	}
}

// SATS-V0-766, SATS-V0-770: describe names a product dependency without its
// package, so the products it reports place the name.
func TestDescribedProductsPlaceDependencies_SATSV0770(t *testing.T) {
	targets, _, _, ok := parseDescribed([]byte(`{"name":"D","products":[{"name":"P","targets":["Inner"],"type":{"library":["automatic"]}}],
"targets":[{"name":"Inner","path":"Sources/Inner","sources":["I.swift"],"type":"library","module_type":"SwiftTarget"},
{"name":"Kit","path":"Sources/Kit","sources":["K.swift"],"type":"library","module_type":"SwiftTarget","target_dependencies":["Inner"],"product_dependencies":["Far"]}]}`),
		".", map[string]bool{"Sources/Inner/I.swift": true, "Sources/Kit/K.swift": true})
	if !ok || len(targets) != 2 {
		t.Fatalf("describe output refused: %+v", targets)
	}
	observed := &observedPackage{}
	observed.describedProducts(targets)
	if !observed.productsRead || !maps.EqualFunc(observed.products, map[string][]string{"P": {"Inner"}}, slices.Equal[[]string]) {
		t.Errorf("products %+v", observed.products)
	}
	if want := []declaredDependency{{name: "Inner"}, {name: "Far", product: true}}; !slices.Equal(targets[1].declared, want) {
		t.Errorf("declared %+v, want %+v", targets[1].declared, want)
	}
}

// SATS-V0-770: an Xcode target's dependency on a target with no Swift source,
// on another project's target or on an unobserved local product bears the
// entry; a Swift target and a remote product do not.
func TestXcodeDependenciesArePlaced_SATSV0770(t *testing.T) {
	const id = "AAAAAAAAAAAAAAAAAAAAAA"
	project := func(target string) string {
		return `
` + id + `01 = { isa = PBXProject; mainGroup = ` + id + `02; };
` + id + `02 = { isa = PBXGroup; children = (` + id + `10, ` + id + `11, ); sourceTree = "<group>"; };
` + id + `10 = { isa = PBXFileReference; path = App.swift; sourceTree = "<group>"; };
` + id + `11 = { isa = PBXFileReference; path = Lib.swift; sourceTree = "<group>"; };
` + id + `20 = { isa = PBXBuildFile; fileRef = ` + id + `10; };
` + id + `21 = { isa = PBXBuildFile; fileRef = ` + id + `11; };
` + id + `30 = { isa = PBXSourcesBuildPhase; files = (` + id + `20, ); };
` + id + `31 = { isa = PBXSourcesBuildPhase; files = (` + id + `21, ); };
` + id + `40 = { isa = PBXNativeTarget; name = Lib; buildPhases = (` + id + `31, ); dependencies = (); productType = "com.apple.product-type.framework"; };
` + id + `41 = { isa = PBXNativeTarget; name = ObjC; buildPhases = (); dependencies = (); productType = "com.apple.product-type.framework"; };
` + id + `50 = { isa = PBXTargetDependency; target = ` + id + `40; };
` + id + `51 = { isa = PBXTargetDependency; target = ` + id + `41; };
` + id + `52 = { isa = PBXTargetDependency; name = Other; targetProxy = ` + id + `90; };
` + id + `60 = { isa = XCSwiftPackageProductDependency; package = ` + id + `70; productName = Far; };
` + id + `61 = { isa = XCSwiftPackageProductDependency; productName = P; };
` + id + `62 = { isa = XCSwiftPackageProductDependency; productName = Q; };
` + id + `63 = { isa = PBXTargetDependency; productRef = ` + id + `62; };
` + id + `70 = { isa = XCRemoteSwiftPackageReference; repositoryURL = "https://example.com/far"; };
` + id + `80 = { isa = PBXNativeTarget; name = App; buildPhases = (` + id + `30, ); ` + target + ` productType = "com.apple.product-type.application"; };
`
	}
	for name, fixture := range map[string]struct {
		target string
		raised bool
	}{
		"Swift target":            {"dependencies = (" + id + "50, );", false},
		"Objective-C target":      {"dependencies = (" + id + "51, );", true},
		"other project":           {"dependencies = (" + id + "52, );", true},
		"remote product":          {"dependencies = (); packageProductDependencies = (" + id + "60, );", false},
		"local product":           {"dependencies = (); packageProductDependencies = (" + id + "61, );", false},
		"unknown local product":   {"dependencies = (); packageProductDependencies = (" + id + "62, );", true},
		"product as a dependency": {"dependencies = (" + id + "63, );", true},
	} {
		root := t.TempDir()
		writeTree(t, root, map[string]string{
			"App.xcodeproj/project.pbxproj": project(fixture.target),
			"App.swift":                     "let app = 1\n",
			"Lib.swift":                     "public let lib = 1\n",
			"Local/Package.swift":           "import PackageDescription\nlet package = Package(name: \"Local\", " + innerProducts + "targets: [.target(name: \"Inner\")])\n",
			"Local/Sources/Inner/I.swift":   "public let inner = 1\n",
		})
		units, _ := unitsByID(t, New(), root)
		app, found := units["swift:xcode:App.xcodeproj/App"]
		if !found {
			t.Fatalf("%s: no App unit in %+v", name, units)
		}
		if got := slices.Contains(app.Frontier, FrontierUnresolvedDependency); got != fixture.raised {
			t.Errorf("%s: frontier %q, want the entry %t", name, app.Frontier, fixture.raised)
		}
		if name == "local product" && !slices.Contains(app.Imports, "swift:spm:Local/Inner") {
			t.Errorf("%s: imports %q lack the product's target", name, app.Imports)
		}
	}
}

// SATS-V0-770: a target with no path is looked for where SwiftPM looks: below
// the first default directory that exists, or in it when it is the only
// target of its kind. A test target with no Swift source there bears the
// entry of a framework the plan cannot run.
func TestTargetsUseSwiftPMDefaultDirectories_SATSV0770(t *testing.T) {
	const manifest = "import PackageDescription\nlet package = Package(name: \"P\", targets: [.target(name: \"C\"), .target(name: \"Kit\", dependencies: [\"C\"]), .testTarget(name: \"KitTests\", dependencies: [\"Kit\"])])\n"
	for name, fixture := range map[string]struct{ c, kit, tests string }{
		"Sources":                 {"Sources/C/C.c", "Sources/Kit/K.swift", "Tests/KitTests/K.m"},
		"Source":                  {"Source/C/C.c", "Source/Kit/K.swift", "Tests/KitTests/K.m"},
		"src":                     {"src/C/C.c", "src/Kit/K.swift", "Tests/KitTests/K.m"},
		"srcs":                    {"srcs/C/C.c", "srcs/Kit/K.swift", "Tests/KitTests/K.m"},
		"tests beside sources":    {"Sources/C/C.c", "Sources/Kit/K.swift", "Sources/KitTests/K.m"},
		"the only test target":    {"Sources/C/C.c", "Sources/Kit/K.swift", "Tests/K.m"},
		"tests below src, no dir": {"src/C/C.c", "src/Kit/K.swift", "src/KitTests/K.m"},
	} {
		root := t.TempDir()
		writeTree(t, root, map[string]string{"Package.swift": manifest, fixture.c: "int c(void) { return 1; }\n",
			fixture.kit: "public let kit = 1\n", fixture.tests: "@import XCTest;\n@interface K : XCTestCase\n@end\n"})
		for _, dirty := range []string{fixture.c, fixture.kit} {
			if _, plan := selectedSwift(t, root, dirty); !bears(plan, FrontierFrameworkUnresolved) || bears(plan, FrontierManifestUnresolved) {
				t.Errorf("%s: %s has unknown %+v, want only %s", name, dirty, plan.Unknown, FrontierFrameworkUnresolved)
			}
		}
	}
	single := t.TempDir()
	writeTree(t, single, map[string]string{
		"Package.swift": "import PackageDescription\nlet package = Package(name: \"P\", targets: [.target(name: \"C\"), .testTarget(name: \"CTests\", dependencies: [\"C\"])])\n",
		"Sources/C.c":   "int c(void) { return 1; }\n",
		"Tests/T.swift": "import Testing\n@Test func c() {}\n",
	})
	if got, plan := selectedSwift(t, single, "Sources/C.c"); !slices.Equal(got, []string{"swift:spm:./CTests"}) || bears(plan, FrontierManifestUnresolved) {
		t.Errorf("a target that is the whole directory: selected %q with unknown %+v", got, plan.Unknown)
	}
}

// SATS-V0-770: a target whose directory is not in the tree has unknown files,
// so every plan bears the manifest entry instead of taking it for empty.
func TestAMissingTargetDirectoryIsNotEmpty_SATSV0770(t *testing.T) {
	for name, fixture := range map[string]struct {
		target, frontier string
		test             bool
	}{
		"test target":             {`.testTarget(name: "GoneTests", dependencies: ["Kit"])`, FrontierFrameworkUnresolved, true},
		"test target with path":   {`.testTarget(name: "GoneTests", dependencies: ["Kit"], path: "Gone")`, FrontierFrameworkUnresolved, true},
		"target":                  {`.target(name: "Gone")`, "", false},
		"name in another case":    {`.target(name: "KIT")`, "", false},
		"target outside the root": {`.target(name: "Gone", path: "../Gone")`, "", false},
	} {
		root := t.TempDir()
		writeTree(t, root, map[string]string{
			"Package.swift":           "import PackageDescription\nlet package = Package(name: \"P\", targets: [.target(name: \"Kit\"), .testTarget(name: \"KitTests\", dependencies: [\"Kit\"]), " + fixture.target + "])\n",
			"Sources/Kit/K.swift":     "public let kit = 1\n",
			"Tests/KitTests/K.swift":  "import Testing\n@Test func kit() {}\n",
			"Tests/KitTests/K2.swift": "let k2 = 1\n",
		})
		got, plan := selectedSwift(t, root, "Sources/Kit/K.swift")
		if !bears(plan, FrontierManifestUnresolved) || bears(plan, FrontierFrameworkUnresolved) != fixture.test {
			t.Errorf("%s: selected %q with unknown %+v", name, got, plan.Unknown)
		}
	}
}

// SATS-V0-770: a C-family target that starts a process reaches the executable
// target its source or a header of it names, as a Swift target does.
func TestCFamilyLaunchersReachTheExecutable_SATSV0770(t *testing.T) {
	for name, fixture := range map[string]struct {
		source, header string
		want           []string
	}{
		"posix_spawn":  {`void run(void) { posix_spawn(0, "tool", 0, 0, 0, 0); }`, "void run(void);", []string{"swift:spm:./KitTests"}},
		"execv":        {`void run(void) { execv("tool", 0); }`, "void run(void);", []string{"swift:spm:./KitTests"}},
		"popen":        {`void run(void) { popen("tool --x", "r"); }`, "void run(void);", []string{"swift:spm:./KitTests"}},
		"NSTask":       {`void run(void) { NSTask *t; t.launchPath = @"tool"; }`, "void run(void);", []string{"swift:spm:./KitTests"}},
		"name in a .h": {`void run(void) { system(TOOL); }`, `#define TOOL "tool"`, []string{"swift:spm:./KitTests"}},
		"code in a .h": {`void run(void) { go("tool"); }`, `#define go(x) system(x)`, []string{"swift:spm:./KitTests"}},
		"no launch":    {`const char *name = "tool";`, "void run(void);", nil},
		"another name": {`void run(void) { system("other"); }`, "void run(void);", nil},
	} {
		root := t.TempDir()
		writeTree(t, root, map[string]string{
			"Package.swift":             "import PackageDescription\nlet package = Package(name: \"P\", targets: [.executableTarget(name: \"tool\"), .target(name: \"Run\"), .testTarget(name: \"KitTests\", dependencies: [\"Run\"])])\n",
			"Sources/tool/main.swift":   "print(1)\n",
			"Sources/Run/include/Run.h": fixture.header + "\n",
			"Sources/Run/Run.m":         "#include \"Run.h\"\n" + fixture.source + "\n",
			"Tests/KitTests/K.swift":    "import Testing\n@Test func kit() {}\n",
		})
		if got, plan := selectedSwift(t, root, "Sources/tool/main.swift"); !slices.Equal(got, fixture.want) {
			t.Errorf("%s: selected %q, want %q (unknown %+v)", name, got, fixture.want, plan.Unknown)
		}
	}
}

// SATS-V0-770: a C-family file that cannot be read may hide a launch, so its
// target says so when a change reaches it.
func TestUnreadableCFamilySourceIsANamedFrontier_SATSV0770(t *testing.T) {
	root := cTargetFixture(t)
	if _, plan := selectedSwift(t, root, "Sources/CLib/include/CLib.h"); bears(plan, FrontierUnreadableSource) {
		t.Fatalf("control: unknown %+v", plan.Unknown)
	}
	writeTree(t, root, map[string]string{"Sources/CLib/Big.c": strings.Repeat("\n", affected.MaxSourceBytes+1)})
	if _, plan := selectedSwift(t, root, "Sources/CLib/include/CLib.h"); !bears(plan, FrontierUnreadableSource) {
		t.Errorf("unknown %+v lacks %s", plan.Unknown, FrontierUnreadableSource)
	}
}

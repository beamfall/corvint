// SPDX-License-Identifier: Apache-2.0
package swift

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// sharedTarget is one target of sharedProject: its files, the targets it
// depends on, extra fields of the build file of a source, the files of its
// resources phase, and the file name of its product.
type sharedTarget struct {
	name    string
	files   []string
	needs   []string
	fields  map[string]string
	copies  []string
	product string
}

// sharedTargets are three frameworks, two of which compile Shared.swift, and
// the test target of each.
func sharedTargets() []sharedTarget {
	return []sharedTarget{
		{name: "First", files: []string{"First.swift", "Shared.swift"}},
		{name: "Second", files: []string{"Second.swift", "Shared.swift"}},
		{name: "Third", files: []string{"Third.swift"}},
		{name: "FirstTests", files: []string{"FirstTests.swift"}, needs: []string{"First"}},
		{name: "SecondTests", files: []string{"SecondTests.swift"}, needs: []string{"Second"}},
		{name: "ThirdTests", files: []string{"ThirdTests.swift"}, needs: []string{"Third"}},
	}
}

// sharedProject writes App.xcodeproj with one scheme per test target. extra is
// further project objects, and files replaces or adds repository files.
func sharedProject(t *testing.T, targets []sharedTarget, extra string, files map[string]string) string {
	t.Helper()
	tree := map[string]string{}
	ids := map[string]string{}
	id := func(kind, name string) string {
		key := kind + " " + name
		if ids[key] == "" {
			ids[key] = fmt.Sprintf("%024X", 0x1000+len(ids))
		}
		return ids[key]
	}
	var objects, references strings.Builder
	seen := map[string]bool{}
	for _, target := range targets {
		var builds, needs string
		for _, file := range target.files {
			if !seen[file] {
				seen[file] = true
				references.WriteString(id("file", file) + ", ")
				fmt.Fprintf(&objects, "%s = { isa = PBXFileReference; path = %s; sourceTree = \"<group>\"; };\n", id("file", file), file)
				tree[file] = "public let value = 1\n"
				if strings.HasSuffix(file, "Tests.swift") {
					tree[file] = "import Testing\n@Test func value() {}\n"
				}
			}
			build := id("build "+target.name, file)
			builds += build + ", "
			fmt.Fprintf(&objects, "%s = { isa = PBXBuildFile; fileRef = %s; %s };\n", build, id("file", file), target.fields[file])
		}
		for _, need := range target.needs {
			dependency := id("dependency "+target.name, need)
			needs += dependency + ", "
			fmt.Fprintf(&objects, "%s = { isa = PBXTargetDependency; target = %s; };\n", dependency, id("target", need))
		}
		var copies, product string
		for _, file := range target.copies {
			if !seen[file] {
				seen[file] = true
				references.WriteString(id("file", file) + ", ")
				fmt.Fprintf(&objects, "%s = { isa = PBXFileReference; path = %s; sourceTree = \"<group>\"; };\n", id("file", file), file)
			}
			copies += id("copy "+target.name, file) + ", "
			fmt.Fprintf(&objects, "%s = { isa = PBXBuildFile; fileRef = %s; };\n", id("copy "+target.name, file), id("file", file))
		}
		fmt.Fprintf(&objects, "%s = { isa = PBXResourcesBuildPhase; files = (%s); };\n", id("resources", target.name), copies)
		if target.product != "" {
			product = "productReference = " + id("product", target.name) + "; "
			fmt.Fprintf(&objects, "%s = { isa = PBXFileReference; path = %s; sourceTree = BUILT_PRODUCTS_DIR; };\n", id("product", target.name), target.product)
		}
		kind := "framework"
		if strings.HasSuffix(target.name, "Tests") {
			kind = "bundle.unit-test"
			tree["App.xcodeproj/xcshareddata/xcschemes/"+target.name+".xcscheme"] =
				strings.ReplaceAll(schemeFixture(id("target", target.name)), "Fixture.xcodeproj", "App.xcodeproj")
		}
		fmt.Fprintf(&objects, "%s = { isa = PBXSourcesBuildPhase; files = (%s); };\n", id("phase", target.name), builds)
		fmt.Fprintf(&objects, "%s = { isa = PBXNativeTarget; buildPhases = (%s, %s, ); dependencies = (%s); %sname = %s; productType = \"com.apple.product-type.%s\"; };\n",
			id("target", target.name), id("phase", target.name), id("resources", target.name), needs, product, target.name, kind)
	}
	fmt.Fprintf(&objects, "%s = { isa = PBXProject; mainGroup = %s; };\n", id("project", ""), id("group", ""))
	fmt.Fprintf(&objects, "%s = { isa = PBXGroup; children = (%s); sourceTree = \"<group>\"; };\n", id("group", ""), references.String()+strings.Repeat("F", 24)+", ")
	tree["App.xcodeproj/project.pbxproj"] = "{ objects = {\n" + objects.String() + extra + "}; }\n"
	for name, body := range files {
		tree[name] = body
	}
	root := t.TempDir()
	writeTree(t, root, tree)
	return root
}

// testTarget is the unit id of a test target of sharedProject.
func testTarget(name string) string { return "swift:xcode:App.xcodeproj/" + name + "/" + name }

// narrows checks that a change to dirty selects exactly want and that nothing
// widens the plan.
func narrows(t *testing.T, root, dirty string, want ...string) {
	t.Helper()
	got, plan := selectedSwift(t, root, dirty)
	if !slices.Equal(got, want) || plan.Scope != affected.ScopeBounded {
		t.Errorf("changing %s selected %q, want %q; scope %s, unknown %+v", dirty, got, want, plan.Scope, plan.Unknown)
	}
}

// overlapEntries lists the overlap entries that widen a plan.
func overlapEntries(plan affected.Plan) []string {
	var entries []string
	for _, detail := range unknownsOf(plan, affected.UnknownLanguageFrontier) {
		if strings.HasPrefix(detail, FrontierOverlappingMembership) {
			entries = append(entries, detail)
		}
	}
	return entries
}

// SATS-V0-792: a file two targets compile belongs to both, so a change to it
// selects the tests of both and not those of a third; a change to a file of
// one of them still selects only that one's tests.
func TestSharedFileSelectsTheTestsOfBothTargets_SATSV0792(t *testing.T) {
	root := sharedProject(t, sharedTargets(), "", nil)
	first, second, third := testTarget("FirstTests"), testTarget("SecondTests"), testTarget("ThirdTests")
	narrows(t, root, "Shared.swift", first, second)
	narrows(t, root, "First.swift", first)
	narrows(t, root, "Second.swift", second)
	narrows(t, root, "Third.swift", third)
}

// SATS-V0-792: a test file two test targets compile selects both.
func TestSharedTestFileSelectsBothTargets_SATSV0792(t *testing.T) {
	targets := sharedTargets()
	targets[3].files = append(targets[3].files, "CommonTests.swift")
	targets[4].files = append(targets[4].files, "CommonTests.swift")
	root := sharedProject(t, targets, "", nil)
	narrows(t, root, "CommonTests.swift", testTarget("FirstTests"), testTarget("SecondTests"))
}

// SATS-V0-792: a file in two modules is two compilations. An import resolves
// to the module it names, so the tests that import one home of a shared file
// are not reached through the other.
func TestImportOfASharedFileResolvesToTheNamedModule_SATSV0792(t *testing.T) {
	targets := sharedTargets()
	targets[4].needs = nil
	root := sharedProject(t, targets, "", map[string]string{
		"SecondTests.swift": "import Testing\n@testable import Second\n@Test func value() {}\n",
	})
	units, _ := unitsByID(t, Language{}, root)
	if got, want := edges(units[testTarget("SecondTests")]), []string{"swift:xcode:App.xcodeproj/Second"}; !slices.Equal(got, want) {
		t.Fatalf("SecondTests imports %q, want %q", got, want)
	}
	narrows(t, root, "First.swift", testTarget("FirstTests"))
	narrows(t, root, "Shared.swift", testTarget("FirstTests"), testTarget("SecondTests"))
}

// SATS-V0-792: SwiftPM targets of two packages, and a SwiftPM and an Xcode
// target, share a file the same way. A literal exclusion the plugin applied
// leaves the file to the targets that compile it.
func TestSharedFileAcrossBuildSystems_SATSV0792(t *testing.T) {
	manifest := `import PackageDescription
let package = Package(name: "Kit", targets: [
  .target(name: "Kit", path: ".", exclude: [%s], sources: ["Shared.swift", "Kit.swift"]),
  .testTarget(name: "KitTests", dependencies: ["Kit"], path: "KitTests"),
])
`
	files := map[string]string{
		"Package.swift":           fmt.Sprintf(manifest, `"KitTests"`),
		"Kit.swift":               "public let kit = 1\n",
		"KitTests/KitTests.swift": "import Testing\n@testable import Kit\n@Test func kit() {}\n",
	}
	kit, first, second := "swift:spm:./KitTests", testTarget("FirstTests"), testTarget("SecondTests")
	narrows(t, sharedProject(t, sharedTargets(), "", files), "Shared.swift", kit, first, second)

	files["Package.swift"] = fmt.Sprintf(manifest, `"KitTests", "Shared.swift"`)
	narrows(t, sharedProject(t, sharedTargets(), "", files), "Shared.swift", first, second)
}

// SATS-V0-793: a shared membership that is conditional keeps the whole suite,
// and its entry names the file, the reason and the targets. A file one target
// compiles is not affected.
func TestUnprovenSharedMembershipKeepsTheWholeSuite_SATSV0793(t *testing.T) {
	config := func(fields string) string {
		return strings.Repeat("F", 24) + " = { isa = PBXFileReference; path = App.xcconfig; sourceTree = \"<group>\"; };\n" +
			strings.Repeat("E", 24) + " = { isa = XCBuildConfiguration; " + fields + " name = Debug; };\n"
	}
	base := "baseConfigurationReference = " + strings.Repeat("F", 24) + ";"
	for name, test := range map[string]struct {
		field, extra, xcconfig, reason string
	}{
		"platform filter":           {field: "platformFilter = ios;", reason: "platform filter"},
		"platform filters":          {field: "platformFilters = (ios, macos, );", reason: "platform filter"},
		"excluded sources":          {extra: config(`buildSettings = { EXCLUDED_SOURCE_FILE_NAMES = "Shar*"; };`), reason: "excluded source setting"},
		"included sources":          {extra: config(`buildSettings = { "INCLUDED_SOURCE_FILE_NAMES[sdk=macosx*]" = "*"; };`), reason: "excluded source setting"},
		"configuration file":        {extra: config(base), xcconfig: "EXCLUDED_SOURCE_FILE_NAMES = Shared.swift\n", reason: "configuration file"},
		"configuration includes":    {extra: config(base), xcconfig: "#include \"Other.xcconfig\"\n", reason: "configuration file"},
		"configuration missing":     {extra: config("baseConfigurationReference = " + strings.Repeat("D", 24) + ";"), reason: "configuration file"},
		"configuration in a folder": {extra: config("baseConfigurationReferenceAnchor = " + strings.Repeat("D", 24) + ";"), reason: "configuration file"},
		"configuration by path":     {extra: config("baseConfigurationReferenceRelativePath = App.xcconfig;"), reason: "configuration file"},
	} {
		t.Run(name, func(t *testing.T) {
			targets := sharedTargets()
			targets[1].fields = map[string]string{"Shared.swift": test.field}
			root := sharedProject(t, targets, test.extra, map[string]string{"App.xcconfig": test.xcconfig})
			selected, plan := selectedSwift(t, root, "Shared.swift")
			want := []string{FrontierOverlappingMembership + ":2 targets compile Shared.swift (" + test.reason +
				"): swift:xcode:App.xcodeproj/First, swift:xcode:App.xcodeproj/Second"}
			if got := overlapEntries(plan); !slices.Equal(got, want) {
				t.Errorf("entries %q, want %q", got, want)
			}
			if want := []string{testTarget("FirstTests"), testTarget("SecondTests")}; !slices.Equal(selected, want) {
				t.Errorf("selected %q, want %q", selected, want)
			}
			// Each claimant bears the entry, an unowned path bears every
			// entry, and an unrelated target bears none.
			for dirty, bearing := range map[string]bool{"First.swift": true, "Second.swift": true, "notes.txt": true, "Third.swift": false} {
				if _, plan := selectedSwift(t, root, dirty); (len(overlapEntries(plan)) != 0) != bearing {
					t.Errorf("changing %s: entries %q, bearing %v", dirty, overlapEntries(plan), bearing)
				}
			}
		})
	}
}

// SATS-V0-793: a configuration file that was read and selects no source is no
// condition.
func TestReadConfigurationFileIsNoCondition_SATSV0793(t *testing.T) {
	extra := strings.Repeat("F", 24) + " = { isa = PBXFileReference; path = App.xcconfig; sourceTree = \"<group>\"; };\n" +
		strings.Repeat("E", 24) + " = { isa = XCBuildConfiguration; baseConfigurationReference = " + strings.Repeat("F", 24) + "; name = Debug; };\n"
	root := sharedProject(t, sharedTargets(), extra, map[string]string{"App.xcconfig": "SWIFT_VERSION = 6.0\n"})
	narrows(t, root, "Shared.swift", testTarget("FirstTests"), testTarget("SecondTests"))
}

// SATS-V0-793: a synchronized folder has exceptions the plugin does not read,
// so a target that shares a file and uses one keeps the whole suite.
func TestSynchronizedFolderKeepsTheWholeSuite_SATSV0793(t *testing.T) {
	root := sharedProject(t, sharedTargets(), strings.Repeat("E", 24)+
		" = { isa = PBXNativeTarget; buildPhases = (); fileSystemSynchronizedGroups = ("+strings.Repeat("D", 24)+", ); dependencies = (); name = Folder; productType = \"com.apple.product-type.framework\"; };\n", nil)
	for _, dirty := range []string{"Shared.swift", "Third.swift"} {
		if _, plan := selectedSwift(t, root, dirty); !bears(plan, FrontierXcodeProjectUnresolved) {
			t.Errorf("changing %s: unknown %+v", dirty, plan.Unknown)
		}
	}
}

// SATS-V0-793: more targets than one path may have keep the whole suite. The
// first keeps the path, and each names the file.
func TestTooManySharedTargetsKeepTheWholeSuite_SATSV0793(t *testing.T) {
	for _, count := range []int{32, 33} {
		var targets []sharedTarget
		for index := range count {
			targets = append(targets, sharedTarget{name: fmt.Sprintf("Kit%02d", index), files: []string{"Shared.swift"}})
		}
		targets = append(targets, sharedTarget{name: "KitTests", files: []string{"KitTests.swift"}, needs: []string{targets[count-1].name}})
		root := sharedProject(t, targets, "", nil)
		if count == 32 {
			narrows(t, root, "Shared.swift", testTarget("KitTests"))
			continue
		}
		units, _ := unitsByID(t, Language{}, root)
		owners := 0
		for _, target := range targets[:count] {
			unit := units["swift:xcode:App.xcodeproj/"+target.name]
			owners += len(unit.Sources)
			if len(unit.Frontier) != 1 || !strings.HasPrefix(unit.Frontier[0], FrontierOverlappingMembership+":33 targets compile Shared.swift (too many targets): ") ||
				!strings.HasSuffix(unit.Frontier[0], "/Kit31 and 1 more") {
				t.Fatalf("%s: frontier %q", target.name, unit.Frontier)
			}
		}
		if owners != 1 {
			t.Errorf("%d targets own the path, want 1", owners)
		}
		if _, plan := selectedSwift(t, root, "Shared.swift"); len(overlapEntries(plan)) == 0 {
			t.Errorf("unknown %+v", plan.Unknown)
		}
	}
}

// SATS-V0-793: a target names a bounded number of files; the bare entry
// stands for the others.
func TestNamedOverlapsAreBounded_SATSV0793(t *testing.T) {
	var files []string
	filters := map[string]string{}
	for index := range 66 {
		file := fmt.Sprintf("Shared%02d.swift", index)
		files = append(files, file)
		filters[file] = "platformFilter = ios;"
	}
	root := sharedProject(t, []sharedTarget{{name: "First", files: files, fields: filters}, {name: "Second", files: files}}, "", nil)
	units, _ := unitsByID(t, Language{}, root)
	for _, id := range []string{"swift:xcode:App.xcodeproj/First", "swift:xcode:App.xcodeproj/Second"} {
		if frontier := units[id].Frontier; len(frontier) != 65 || frontier[0] != FrontierOverlappingMembership || len(units[id].Sources) != 66 {
			t.Errorf("%s: %d entries, first %q, %d sources", id, len(frontier), frontier[0], len(units[id].Sources))
		}
	}
}

// SATS-V0-793: a target with more files than a unit may list owns none of the
// shared ones, as before, and the entry says why.
func TestTooManyFilesKeepTheFirstOwner_SATSV0793(t *testing.T) {
	many := []string{"Shared.swift"}
	for index := range affected.MaxPathsPerUnit {
		many = append(many, fmt.Sprintf("Many%05d.swift", index))
	}
	candidates := []candidate{
		{unit: affected.Unit{ID: "swift:xcode:App.xcodeproj/First", Sources: []string{"Shared.swift"}}},
		{unit: affected.Unit{ID: "swift:xcode:App.xcodeproj/Second", Sources: many}},
	}
	units, _ := materialize(candidates, map[string]bool{})
	want := []string{FrontierOverlappingMembership + ":2 targets compile Shared.swift (too many files): swift:xcode:App.xcodeproj/First, swift:xcode:App.xcodeproj/Second"}
	if len(units[0].Sources) != 1 || len(units[1].Sources) != affected.MaxPathsPerUnit || !slices.Equal(units[0].Frontier, want) || !slices.Equal(units[1].Frontier, want) {
		t.Errorf("%d and %d sources, frontier %q and %q", len(units[0].Sources), len(units[1].Sources), units[0].Frontier, units[1].Frontier)
	}
}

// SATS-V0-793: no character of a file name adds a field to its entry.
func TestOverlapEntryIsPlainText_SATSV0793(t *testing.T) {
	candidates := []candidate{{unit: affected.Unit{ID: "swift:spm:./A"}}, {unit: affected.Unit{ID: "swift:spm:Kit/B"}}}
	got := overlapEntry(candidates, []int{0, 1}, "a:b`c\\d\n\xff.swift", []string{"platform filter"})
	if want := FrontierOverlappingMembership + ":2 targets compile a_b_c_d__.swift (platform filter): swift:spm:./A, swift:spm:Kit/B"; got != want {
		t.Errorf("entry %q, want %q", got, want)
	}
}

// SATS-V0-793: the exception set of a synchronized folder may give its files to
// a target that does not list the folder, so the folder's objects keep the
// whole suite whether or not a target lists it.
func TestSynchronizedFolderWithoutAListingTarget_SATSV0793(t *testing.T) {
	third := regexp.MustCompile(`([0-9A-F]{24}) = \{ isa = PBXNativeTarget;[^}]*name = Third;`)
	for name, object := range map[string]string{
		"exception set": "isa = PBXFileSystemSynchronizedBuildFileExceptionSet; membershipExceptions = (Shared.swift, ); target = THIRD;",
		"folder":        "isa = PBXFileSystemSynchronizedRootGroup; path = Folder; sourceTree = \"<group>\";",
	} {
		t.Run(name, func(t *testing.T) {
			root := sharedProject(t, sharedTargets(), strings.Repeat("E", 24)+" = { "+object+" };\n", nil)
			project := filepath.Join(root, "App.xcodeproj", "project.pbxproj")
			body, err := os.ReadFile(project)
			if err != nil {
				t.Fatal(err)
			}
			id := third.FindSubmatch(body)
			if id == nil {
				t.Fatal("the project has no target Third")
			}
			writeTree(t, root, map[string]string{"App.xcodeproj/project.pbxproj": strings.Replace(string(body), "THIRD", string(id[1]), 1)})
			if _, plan := selectedSwift(t, root, "Shared.swift"); !bears(plan, FrontierXcodeProjectUnresolved) {
				t.Errorf("unknown %+v", plan.Unknown)
			}
		})
	}
}

// SATS-V0-795: a target that copies a Swift file as a resource reads it, so a
// change to the file selects its tests beside those of the targets that
// compile it. One that is not found keeps the whole suite.
func TestCopiedSwiftFileReachesTheTarget_SATSV0795(t *testing.T) {
	first, second, third := testTarget("FirstTests"), testTarget("SecondTests"), testTarget("ThirdTests")
	targets := sharedTargets()
	targets[5].copies = []string{"Shared.swift"}
	root := sharedProject(t, targets, "", nil)
	narrows(t, root, "Shared.swift", first, second, third)
	narrows(t, root, "Third.swift", third)

	// A folder reference copies every file below it.
	targets = sharedTargets()
	targets[0].files = append(targets[0].files, "Shapes/Round/Circle.swift")
	targets[5].copies = []string{"Shapes"}
	narrows(t, sharedProject(t, targets, "", nil), "Shapes/Round/Circle.swift", first, third)

	targets = sharedTargets()
	targets[5].copies = []string{"Missing.swift"}
	if _, plan := selectedSwift(t, sharedProject(t, targets, "", nil), "Shared.swift"); !bears(plan, FrontierXcodeProjectUnresolved) {
		t.Errorf("unknown %+v", plan.Unknown)
	}
}

// SATS-V0-796: two platform targets make one framework, and a test imports it
// by the name of the product, which is the name of neither target. The project
// declares no dependency, so the import is the only edge.
func TestImportByProductNameReachesEachMaker_SATSV0796(t *testing.T) {
	targets := []sharedTarget{
		{name: "KitiOS", files: []string{"Shared.swift", "Phone.swift"}, product: "Kit.framework"},
		{name: "KitmacOS", files: []string{"Shared.swift", "Desk.swift"}, product: "Kit.framework"},
		{name: "Other", files: []string{"Other.swift"}, product: "Other.framework"},
		{name: "MacTests", files: []string{"MacTests.swift"}, product: "MacTests.xctest"},
		{name: "OtherTests", files: []string{"OtherTests.swift"}, needs: []string{"Other"}, product: "OtherTests.xctest"},
	}
	root := sharedProject(t, targets, "", map[string]string{"MacTests.swift": "import Testing\nimport Kit\n@Test func value() {}\n"})
	for _, dirty := range []string{"Shared.swift", "Desk.swift", "Phone.swift"} {
		narrows(t, root, dirty, testTarget("MacTests"))
	}
	narrows(t, root, "Other.swift", testTarget("OtherTests"))
}

// SPDX-License-Identifier: Apache-2.0
package swift

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// link makes symbolic links in root, each path to the text of its link.
func link(t *testing.T, root string, links map[string]string) {
	t.Helper()
	for name, target := range links {
		location := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(location), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.FromSlash(target), location); err != nil {
			t.Skipf("no symbolic links here: %v", err)
		}
	}
}

const (
	oneTests = "swift:spm:One/OneTests"
	twoTests = "swift:spm:Two/TwoTests"
)

// twoPackages writes the packages One and Two, each a target with its tests.
// fields are further fields of the target Two.
func twoPackages(t *testing.T, fields string, files, links map[string]string) string {
	t.Helper()
	tree := map[string]string{}
	for _, name := range []string{"One", "Two"} {
		extra := ""
		if name == "Two" {
			extra = fields
		}
		tree[name+"/Package.swift"] = "import PackageDescription\nlet package = Package(name: \"" + name + "\", targets: [\n" +
			"  .target(name: \"" + name + "\"" + extra + "),\n  .testTarget(name: \"" + name + "Tests\", dependencies: [\"" + name + "\"]),\n])\n"
		tree[name+"/Sources/"+name+"/"+name+".swift"] = "public let value = 1\n"
		tree[name+"/Tests/"+name+"Tests/"+name+"Tests.swift"] = "import Testing\n@testable import " + name + "\n@Test func value() {}\n"
	}
	for name, body := range files {
		tree[name] = body
	}
	root := t.TempDir()
	writeTree(t, root, tree)
	link(t, root, links)
	return root
}

// climb is a link text that goes up levels directories. It is built so that the
// text is not read as a lookup of the repository root (AFP-V0-021).
func climb(levels int) string {
	return strings.TrimSuffix(strings.Repeat(strings.Repeat(".", 2)+"/", levels), "/")
}

// SATS-V0-794: SwiftPM compiles what a link in a target's directory leads to,
// so the target owns the file at the end of the link beside the targets that
// name it directly.
func TestLinkedSourceBelongsToTheTarget_SATSV0794(t *testing.T) {
	files := map[string]string{
		"Kit/Package.swift":                 "import PackageDescription\nlet package = Package(name: \"Kit\", targets: [\n  .target(name: \"Kit\"),\n  .testTarget(name: \"KitTests\", dependencies: [\"Kit\"]),\n])\n",
		"Kit/Tests/KitTests/KitTests.swift": "import Testing\n@testable import Kit\n@Test func kit() {}\n",
	}
	for name, links := range map[string]map[string]string{
		"file":                      {"Kit/Sources/Kit/Shared.swift": "../../../Shared.swift"},
		"chain":                     {"Kit/Sources/Kit/Shared.swift": "../../../Links/Shared.swift", "Links/Shared.swift": "../Shared.swift"},
		"chain through a directory": {"Kit/Sources/Kit/Shared.swift": "../../../Links/Here/Shared.swift", "Links/Here": climb(1)},
		"another name":              {"Kit/Sources/Kit/Renamed.swift": "../../../Shared.swift"},
	} {
		t.Run(name, func(t *testing.T) {
			root := sharedProject(t, sharedTargets(), "", files)
			link(t, root, links)
			narrows(t, root, "Shared.swift", "swift:spm:Kit/KitTests", testTarget("FirstTests"), testTarget("SecondTests"))
			narrows(t, root, "Third.swift", testTarget("ThirdTests"))
		})
	}
}

// SATS-V0-794: a link to a directory gives the target every Swift file below
// it, the link itself is a path no target owns, and a target of one package
// that reads another's file through a link needs no second visible target.
func TestLinkedDirectoryBelongsToTheTarget_SATSV0794(t *testing.T) {
	root := twoPackages(t, "", map[string]string{"One/Sources/One/Deep/More.swift": "let more = 1\n"},
		map[string]string{"Two/Sources/Two/Linked": "../../../One/Sources/One"})
	narrows(t, root, "One/Sources/One/One.swift", oneTests, twoTests)
	narrows(t, root, "One/Sources/One/Deep/More.swift", oneTests, twoTests)
	narrows(t, root, "Two/Sources/Two/Two.swift", twoTests)
	if _, plan := selectedSwift(t, root, "Two/Sources/Two/Linked"); len(plan.Unknown) == 0 {
		t.Error("a change to the link itself is silent")
	}

	// Another file behind the link reaches the target through its owner.
	root = twoPackages(t, "", map[string]string{"One/Sources/One/data.json": "{}\n"},
		map[string]string{"Two/Sources/Two/Linked": "../../../One/Sources/One"})
	units, _ := unitsByID(t, Language{}, root)
	if got := units["swift:spm:Two/Two"].PathImports; !slices.Equal(got, []string{"One/Sources/One/data.json"}) {
		t.Errorf("path imports %q", got)
	}

	root = twoPackages(t, "", nil, map[string]string{"Two/Tests/TwoTests/One.swift": "../../../One/Sources/One/One.swift"})
	narrows(t, root, "One/Sources/One/One.swift", oneTests, twoTests)
}

// SATS-V0-794: `sources` and `exclude` decide by the path of the link.
func TestLinkOutsideTheTargetSources_SATSV0794(t *testing.T) {
	links := map[string]string{"Two/Sources/Two/Linked.swift": "../../../One/Sources/One/One.swift"}
	for fields, want := range map[string][]string{
		`, exclude: ["Linked.swift"]`:              {oneTests},
		`, sources: ["Two.swift"]`:                 {oneTests},
		`, sources: ["Two.swift", "Linked.swift"]`: {oneTests, twoTests},
	} {
		narrows(t, twoPackages(t, fields, nil, links), "One/Sources/One/One.swift", want...)
	}
	root := twoPackages(t, `, sources: ["Two.swift", "Linked/One.swift"]`, nil, map[string]string{"Two/Sources/Two/Linked": "../../../One/Sources/One"})
	narrows(t, root, "One/Sources/One/One.swift", oneTests, twoTests)
}

// SATS-V0-794: a link in a target's directory whose Swift files the plugin
// cannot place keeps the whole suite, whatever file changes.
func TestUnplacedLinkKeepsTheWholeSuite_SATSV0794(t *testing.T) {
	outside := t.TempDir()
	writeTree(t, outside, map[string]string{"Away/Away.swift": "let away = 1\n"})
	files := map[string]string{"Notes/plain.txt": "text\n", "Shapes/Shape.swift.txt": "text\n",
		".hidden/Hidden.swift": "let hidden = 1\n", "Nested/Package.swift": "import PackageDescription\nlet package = Package(name: \"Nested\")\n"}
	for name, links := range map[string]map[string]string{
		"dangling file":           {"Two/Sources/Two/Gone.swift": "Missing.swift"},
		"dangling directory":      {"Two/Sources/Two/Gone": "../Missing"},
		"cycle":                   {"Two/Sources/Two/Gone.swift": "Gone.swift"},
		"file outside":            {"Two/Sources/Two/Away.swift": outside + "/Away/Away.swift"},
		"directory outside":       {"Two/Sources/Two/Away": outside + "/Away"},
		"chain that leaves":       {"Two/Sources/Two/Away": "../../../Links/Away", "Links/Away": outside + "/Away"},
		"directory with a leaver": {"Two/Sources/Two/Linked": "../../../Notes", "Notes/Away.swift": outside + "/Away/Away.swift"},
		"no Swift name":           {"Two/Sources/Two/Linked.txt": "../../../One/Sources/One/One.swift"},
		"no Swift file":           {"Two/Sources/Two/Linked.swift": "../../../Notes/plain.txt"},
		"default directory":       {"Two/Source": "../One/Sources"},
		"unlisted directory":      {"Two/Sources/Two/Linked": "../../../.hidden"},
		"unlisted file":           {"Two/Sources/Two/Linked.swift": "../../../.hidden/Hidden.swift"},
		"Swift name, directory":   {"Two/Sources/Two/Linked.swift": "../../../One/Sources/One"},
		"directory with manifest": {"Two/Sources/Two/Linked": "../../../Nested"},
	} {
		t.Run(name, func(t *testing.T) {
			root := twoPackages(t, "", files, links)
			for _, dirty := range []string{"One/Sources/One/One.swift", "Two/Sources/Two/Two.swift"} {
				if _, plan := selectedSwift(t, root, dirty); !bears(plan, FrontierSymlinkedSource) {
					t.Errorf("changing %s: scope %s, unknown %+v", dirty, plan.Scope, plan.Unknown)
				}
			}
		})
	}
}

// SATS-V0-794: a link no target reads raises nothing when what it leads to is
// in the graph by its real path. A Swift name that leads nowhere is unmapped.
func TestLinkOutsideEveryTarget_SATSV0794(t *testing.T) {
	root := twoPackages(t, "", map[string]string{"AGENTS.md": "text\n"}, map[string]string{
		"CLAUDE.md": "AGENTS.md", "Current": "One/Sources", "Links/One.swift": "../One/Sources/One/One.swift", "Links/Gone": "../Missing"})
	narrows(t, root, "One/Sources/One/One.swift", oneTests)
	root = twoPackages(t, "", nil, map[string]string{"Links/Gone.swift": "Missing.swift"})
	if _, plan := selectedSwift(t, root, "One/Sources/One/One.swift"); !bears(plan, FrontierUnmappedSource) {
		t.Errorf("unknown %+v", plan.Unknown)
	}
}

// SATS-V0-794: a linked manifest or project is one the walk does not read.
func TestLinkedManifestKeepsTheWholeSuite_SATSV0794(t *testing.T) {
	for name, want := range map[string]string{
		"Three/Package.swift":             FrontierManifestUnresolved,
		"Three/Package@swift-6.0.swift":   FrontierManifestUnresolved,
		"Three.xcodeproj":                 FrontierXcodeProjectUnresolved,
		"Three.xcodeproj/project.pbxproj": FrontierXcodeProjectUnresolved,
	} {
		root := twoPackages(t, "", nil, map[string]string{name: "Elsewhere"})
		if _, plan := selectedSwift(t, root, "One/Sources/One/One.swift"); !bears(plan, want) {
			t.Errorf("%s: unknown %+v", name, plan.Unknown)
		}
	}
}

// SATS-V0-794: a target without Swift, a macro and a binary target cover their
// whole directory, so only a link that leaves it hides a file from them.
func TestLinkInATargetWithoutSwift_SATSV0794(t *testing.T) {
	files := map[string]string{
		"Two/Sources/CLib/include/CLib.h": "int one(void);\n", "Two/Sources/CLib/CLib.c": "int one(void) { return 1; }\n",
		"Two/Sources/Mac/Mac.swift":           "let macro = 1\n",
		"Two/Bin.xcframework/A/Headers/Bin.h": "int bin(void);\n",
		"Other/Other.h":                       "int other(void);\n",
		"Two/Sources/CLib/notes.txt":          "int notes(void);\n",
		"Two/Sources/CLib/.made/Made.h":       "int made(void);\n",
	}
	declare := `), .target(name: "CLib"), .binaryTarget(name: "Bin", path: "Bin.xcframework"), .macro(name: "Mac"`
	for name, test := range map[string]struct {
		path, target string
		leaves       bool
	}{
		"C inside":        {"Two/Sources/CLib/include/Alias.h", "CLib.h", false},
		"C leaves":        {"Two/Sources/CLib/include/Other.h", "../../../../Other/Other.h", true},
		"C renames":       {"Two/Sources/CLib/include/Notes.h", "../notes.txt", true},
		"C unlisted":      {"Two/Sources/CLib/include/Made.h", "../.made/Made.h", true},
		"C dangles":       {"Two/Sources/CLib/include/Other.h", "Gone.h", true},
		"binary inside":   {"Two/Bin.xcframework/Current", "A", false},
		"binary leaves":   {"Two/Bin.xcframework/Current", "../../Other", true},
		"macro leaves":    {"Two/Sources/Mac/Other.swift", "../../../One/Sources/One/One.swift", true},
		"another's place": {"Two/Extra", "../Other", false},
	} {
		t.Run(name, func(t *testing.T) {
			root := twoPackages(t, declare, files, map[string]string{test.path: test.target})
			if _, plan := selectedSwift(t, root, "One/Sources/One/One.swift"); bears(plan, FrontierSymlinkedSource) != test.leaves {
				t.Errorf("entry wanted %v, unknown %+v", test.leaves, plan.Unknown)
			}
		})
	}
	// The directory of a macro that holds only a link is that macro's all the same.
	linked := twoPackages(t, `), .target(name: "Twin"), .macro(name: "Mac"`, map[string]string{"Two/Sources/Twin/Twin.swift": "let twin = 1\n"},
		map[string]string{"Two/Sources/Mac/Mac.swift": "../../../One/Sources/One/One.swift"})
	if _, plan := selectedSwift(t, linked, "One/Sources/One/One.swift"); !bears(plan, FrontierSymlinkedSource) || bears(plan, FrontierManifestUnresolved) {
		t.Errorf("unknown %+v", plan.Unknown)
	}
	// A binary target below a link is not at the path its declaration says.
	root := twoPackages(t, `), .binaryTarget(name: "Bin", path: "Linked/Bin.xcframework"`,
		map[string]string{"Other/Bin.xcframework/Bin.h": "int bin(void);\n"}, map[string]string{"Two/Linked": "../Other"})
	if _, plan := selectedSwift(t, root, "One/Sources/One/One.swift"); !bears(plan, FrontierSymlinkedSource) {
		t.Errorf("unknown %+v", plan.Unknown)
	}
}

// SATS-V0-794: a regular target is an executable by the name of the link.
func TestLinkedMainFileMakesAnExecutable_SATSV0794(t *testing.T) {
	for name, test := range map[string]struct {
		files, links map[string]string
	}{
		"Swift": {map[string]string{"Entry/Start.swift": "print(1)\n"}, map[string]string{"Two/Sources/Tool/main.swift": "../../../Entry/Start.swift"}},
		"C":     {map[string]string{"Two/Sources/Tool/start.c": "int main(void) { return 0; }\n"}, map[string]string{"Two/Sources/Tool/main.c": "start.c"}},
	} {
		t.Run(name, func(t *testing.T) {
			test.files["One/Tests/OneTests/OneTests.swift"] = "import Foundation\nimport Testing\n@Test func run() { let task = Process(); task.arguments = [\"Tool\"] }\n"
			root := twoPackages(t, `), .target(name: "Tool"`, test.files, test.links)
			units, _ := unitsByID(t, Language{}, root)
			if got := edges(units[oneTests]); !slices.Contains(got, "swift:spm:Two/Tool") {
				t.Errorf("edges %q", got)
			}
		})
	}
}

// SATS-V0-794: two targets of one package that share a file through a link
// keep the entry of SATS-V0-765, although SwiftPM accepts them: never silent.
func TestLinkBetweenTargetsOfOnePackage_SATSV0794(t *testing.T) {
	root := twoPackages(t, `), .target(name: "Twin"`, map[string]string{"Two/Sources/Twin/Twin.swift": "let twin = 1\n"},
		map[string]string{"Two/Sources/Twin/Two.swift": "../Two/Two.swift"})
	if _, plan := selectedSwift(t, root, "Two/Sources/Two/Two.swift"); !bears(plan, FrontierPackageOverlap) {
		t.Errorf("unknown %+v", plan.Unknown)
	}
}

// SATS-V0-794: a linked flow or manifest is an external test all the same.
func TestLinkedHarness_SATSV0794(t *testing.T) {
	for path, want := range map[string]string{
		"maestro/flow.yaml":  FrontierMaestroExternal,
		"maestro":            FrontierMaestroExternal,
		".maestro":           FrontierMaestroExternal,
		".maestro/flow.yaml": FrontierMaestroExternal,
		"e2e/package.json":   FrontierAppiumExternal,
	} {
		for _, target := range []string{"gone", map[bool]string{true: "One/deps.txt", false: "../One/deps.txt"}[filepath.Dir(path) == "."]} {
			root := twoPackages(t, "", map[string]string{"One/deps.txt": "appium\n"}, map[string]string{path: target})
			_, plan := selectedSwift(t, root, "One/Sources/One/One.swift")
			// A file named `maestro` is neither a flow nor a directory of them.
			if want := path != "maestro" || target == "gone"; !want {
				continue
			}
			if !bears(plan, want) {
				t.Errorf("%s to %s: unknown %+v", path, target, plan.Unknown)
			}
		}
	}
}

// SATS-V0-794: a package dependency through a link names the package by a path
// the walk does not have, so a change behind it is never silent. The unresolved
// package path raised an unknown before links were read too; this keeps it so.
func TestPackageBehindALink_SATSV0794(t *testing.T) {
	for name, links := range map[string]map[string]string{
		"package":        {"One/Local": "../Two"},
		"above packages": {"One/Local": "../Group/Two", "Group": "."},
	} {
		t.Run(name, func(t *testing.T) {
			root := twoPackages(t, "", map[string]string{
				"One/Package.swift": "import PackageDescription\nlet package = Package(name: \"One\", dependencies: [.package(path: \"Local\")], targets: [\n" +
					"  .target(name: \"One\", dependencies: [.product(name: \"Kit\", package: \"Local\")]),\n  .testTarget(name: \"OneTests\", dependencies: [\"One\"]),\n])\n",
				"Two/Package.swift": "import PackageDescription\nlet package = Package(name: \"Two\", products: [.library(name: \"Kit\", targets: [\"Two\"])], targets: [\n" +
					"  .target(name: \"Two\"),\n  .testTarget(name: \"TwoTests\", dependencies: [\"Two\"]),\n])\n",
			}, links)
			selected, plan := selectedSwift(t, root, "Two/Sources/Two/Two.swift")
			if !slices.Contains(selected, oneTests) && len(plan.Unknown) == 0 {
				t.Errorf("selected %q without an unknown", selected)
			}
		})
	}
}

// SATS-V0-794: a run-script phase that names a link, or a path below one,
// proves nothing, and no declaration vouches for it.
func TestRunScriptPhaseNamingALink_SATSV0794(t *testing.T) {
	for name, test := range map[string]struct {
		script, read string
		links        map[string]string
	}{
		"file":            {`"cat Alias.json"`, "Config/list.json", map[string]string{"Alias.json": "Other.swift"}},
		"below directory": {`"cat Linked/new.json"`, "Config/list.json", map[string]string{"Linked": "Config"}},
		"covered":         {`"true"`, "Config/", map[string]string{"Config/Alias.json": "../Other.swift"}},
	} {
		t.Run(name, func(t *testing.T) {
			proven := phaseProject{app: sandboxOn, phase: provenPhase, script: test.script}.write(t)
			bearsExactly(t, proven, "Other.swift")
			link(t, proven, test.links)
			if name != "covered" {
				bearsExactly(t, proven, "Other.swift", generateEntry)
			}

			root := phaseProject{phase: `alwaysOutOfDate = 1;`, script: test.script}.write(t)
			declare(t, root, declaredPhaseText(`"target":"CoreTests","phase":"Generate","sha256":"`+phaseDigest(t, root, "App.xcodeproj/project.pbxproj")+`","reads":["`+test.read+`"],"reason":"It stamps the bundle."`))
			bearsExactly(t, root, "Other.swift")
			link(t, root, test.links)
			bearsExactly(t, root, "Other.swift", generateEntry)
		})
	}
}

// SATS-V0-794: an Xcode file reference names the path of a link, which is no
// file of the tree, in the sources phase, in the resources phase and for a C
// file of a target without Swift.
func TestXcodeReferenceThroughALink_SATSV0794(t *testing.T) {
	targets := sharedTargets()
	targets[5].copies = []string{"Linked/Third.swift"}
	root := sharedProject(t, targets, "", nil)
	if err := os.RemoveAll(filepath.Join(root, "Linked")); err != nil {
		t.Fatal(err)
	}
	link(t, root, map[string]string{"Linked": "."})
	if _, plan := selectedSwift(t, root, "Shared.swift"); !bears(plan, FrontierXcodeProjectUnresolved) {
		t.Errorf("a copied file: unknown %+v", plan.Unknown)
	}

	targets = sharedTargets()
	targets[5].copies = []string{"Linked"}
	targets[0].files = append(targets[0].files, "Shapes/Circle.swift")
	root = sharedProject(t, targets, "", nil)
	narrows(t, root, "Third.swift", testTarget("ThirdTests"))
	link(t, root, map[string]string{"Linked": "Shapes"})
	if _, plan := selectedSwift(t, root, "Third.swift"); !bears(plan, FrontierSymlinkedSource) {
		t.Errorf("a copied folder: unknown %+v", plan.Unknown)
	}

	targets = sharedTargets()
	targets = append(targets, sharedTarget{name: "Native", files: []string{"Linked/native.c"}})
	root = sharedProject(t, targets, "", nil)
	narrows(t, root, "Third.swift", testTarget("ThirdTests"))
	if err := os.RemoveAll(filepath.Join(root, "Linked")); err != nil {
		t.Fatal(err)
	}
	link(t, root, map[string]string{"Linked": "Elsewhere"})
	if _, plan := selectedSwift(t, root, "Third.swift"); !bears(plan, FrontierSymlinkedSource) {
		t.Errorf("a C file: unknown %+v", plan.Unknown)
	}

	root = sharedProject(t, targets, "", map[string]string{"native.txt": "text\n"})
	if err := os.Remove(filepath.Join(root, "Linked", "native.c")); err != nil {
		t.Fatal(err)
	}
	link(t, root, map[string]string{"Linked/native.c": "../native.txt"})
	if _, plan := selectedSwift(t, root, "Third.swift"); !bears(plan, FrontierSymlinkedSource) {
		t.Errorf("a linked C file: unknown %+v", plan.Unknown)
	}
}

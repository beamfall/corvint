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

// The tests of this file build every combination of a few shapes and compare
// each plan with an answer that comes from somewhere else: the file system for
// a link, and a table of the names Xcode gives for a module.

// readsThrough returns the files a reader of location gets, as the paths they
// really have. The file system resolves every link on the way.
func readsThrough(t *testing.T, root, location string) map[string]bool {
	t.Helper()
	reads := map[string]bool{}
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	var visit func(string)
	visit = func(name string) {
		resolved, err := filepath.EvalSymlinks(name)
		if err != nil || seen[resolved] {
			return
		}
		seen[resolved] = true
		if entries, err := os.ReadDir(resolved); err == nil {
			for _, entry := range entries {
				visit(resolved + "/" + entry.Name())
			}
			return
		}
		if relative, err := filepath.Rel(real, resolved); err == nil {
			reads[filepath.ToSlash(relative)] = true
		}
	}
	visit(real + "/" + location)
	return reads
}

// linkShapes are the ways a copied folder may lead to a source of a target,
// below a directory that holds Real.swift unless a link takes its place. The
// links lead to Shared.swift, Src/Shared.swift and Src/Deep/Deep.swift.
var linkShapes = map[string]map[string]string{
	"none":                      {},
	"file":                      {"Fix/Alias.swift": "../Shared.swift"},
	"file of another name":      {"Fix/notes.txt": "../Shared.swift"},
	"directory":                 {"Fix/Sub": "../Src"},
	"nested file":               {"Fix/A/B/Alias.swift": "../../../Src/Deep/Deep.swift"},
	"nested directory":          {"Fix/A/B/Sub": "../../../Src/Deep"},
	"folder":                    {"Fix": "Src"},
	"chain of files":            {"Fix/Alias.swift": "../Hop.swift", "Hop.swift": "Shared.swift"},
	"chain of directories":      {"Fix": "Hop", "Hop": "Src"},
	"chain through a directory": {"Fix/Alias.swift": "../Hop/Deep.swift", "Hop": "Src/Deep"},
	"link behind a link":        {"Fix": "Other", "Other/Alias.swift": "../Shared.swift"},
	"inside":                    {"Fix/Alias.swift": "Real.swift"},
	"up from a link":            {"Fix": "Src/Deep"},
	"dangling beside a file":    {"Fix/Gone.swift": "../Gone.swift", "Fix/Alias.swift": "../Shared.swift"},
}

// SATS-V0-795, SATS-V0-794: whatever a target copies, a change to a file the
// copy holds selects the target's tests or leaves the plan unknown, in every
// phase that copies and whatever the links between are.
func TestEveryCopiedLinkIsReachedOrUnknown_SATSV0795(t *testing.T) {
	sources := []string{"Shared.swift", "Src/Shared.swift", "Src/Deep/Deep.swift", "Fix/Real.swift"}
	read, bounded := 0, 0
	for name, links := range linkShapes {
		for _, reference := range []string{"Fix", "Fix/Sub", "Fix/A", "Fix/Alias.swift", "Fix/notes.txt", "Fix/Deep", "Fix/Deep.swift", "Fix/../Shared.swift", "."} {
			for _, phase := range []string{"PBXResourcesBuildPhase", "PBXCopyFilesBuildPhase", "PBXFrameworksBuildPhase", "PBXSourcesBuildPhase"} {
				if phase == "PBXSourcesBuildPhase" && !strings.HasSuffix(reference, ".swift") {
					continue
				}
				targets := sharedTargets()
				targets[0].files = []string{"First.swift"}
				for _, source := range sources {
					if source != "Fix/Real.swift" || links["Fix"] == "" {
						targets[0].files = append(targets[0].files, source)
					}
				}
				targets[5].copies = []string{reference}
				root := sharedProject(t, targets, "", nil)
				edit(t, root, "PBXResourcesBuildPhase", phase)
				link(t, root, links)
				got := readsThrough(t, root, reference)
				for _, dirty := range targets[0].files {
					selected, plan := selectedSwift(t, root, dirty)
					reached := slices.Contains(selected, testTarget("ThirdTests"))
					if got[dirty] {
						read++
						if !reached && plan.Scope == affected.ScopeBounded {
							t.Errorf("%s, %s of %s: a change to %s selected only %q", name, phase, reference, dirty, selected)
						}
					} else if !reached && plan.Scope == affected.ScopeBounded {
						bounded++
					}
				}
			}
		}
	}
	// Neither an answer that names no file nor a plan that is always unknown
	// proves anything.
	if read < 100 || bounded < 100 {
		t.Errorf("%d changes to a copied file and %d bounded plans for another", read, bounded)
	}
}

// SATS-V0-794: the same for the resources a SwiftPM target declares, inside
// and outside its `sources:`.
func TestEveryResourceLinkIsReachedOrUnknown_SATSV0794(t *testing.T) {
	const directory = "Two/Sources/Two/"
	read, bounded := 0, 0
	for name, links := range linkShapes {
		moved := map[string]string{}
		for from, to := range links {
			// The shape stands in the target Two and leads to files of One.
			target := filepath.ToSlash(filepath.Join(filepath.Dir(from), to))
			if _, hop := links[target]; !hop && !strings.HasPrefix(target, "Fix/") && target != "Other" {
				target = "../../../One/Sources/One/" + target
			}
			relative, err := filepath.Rel(filepath.Dir(from), target)
			if err != nil {
				t.Fatal(err)
			}
			moved[directory+from] = filepath.ToSlash(relative)
		}
		for _, resources := range []string{`[.copy("Fix")]`, `[.process("Fix/Sub"), .process("Fix/A")]`, `[.copy("Fix/Alias.swift")]`, `[.copy("Fix/notes.txt")]`,
			`[.process("Fix", localization: .base), ]`, `[Resource.embedInCode("Fix")]`, `[.copy("Fix/Deep")]`, `[.copy("Fix/../Shared.swift")]`, `names`, `[rule]`, `[.copy("Fix")] + more`} {
			for _, fields := range []string{`, sources: ["Two.swift"], resources: ` + resources, `, resources: ` + resources} {
				files := map[string]string{}
				for _, source := range []string{"Shared.swift", "Src/Shared.swift", "Src/Deep/Deep.swift"} {
					files["One/Sources/One/"+source] = "let one = 1\n"
				}
				root := twoPackages(t, fields, files, moved)
				got := map[string]bool{}
				paths := stringLiterals(resources)
				if len(paths) == 0 {
					paths = []string{"Fix"}
				}
				for _, value := range paths {
					for file := range readsThrough(t, root, directory+value) {
						got[file] = true
					}
				}
				for dirty := range files {
					selected, plan := selectedSwift(t, root, dirty)
					reached := slices.Contains(selected, twoTests)
					if got[dirty] {
						read++
						if !reached && plan.Scope == affected.ScopeBounded {
							t.Errorf("%s,%s: a change to %s selected only %q", name, fields, dirty, selected)
						}
					} else if !reached && plan.Scope == affected.ScopeBounded {
						bounded++
					}
				}
			}
		}
	}
	if read < 100 || bounded < 50 {
		t.Errorf("%d changes to a resource and %d bounded plans for another file", read, bounded)
	}
}

// edit replaces text in the project file of root.
func edit(t *testing.T, root, old, replacement string) {
	t.Helper()
	name := filepath.Join(root, "App.xcodeproj", "project.pbxproj")
	body, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), old) {
		t.Fatalf("the project has no %q", old)
	}
	if err := os.WriteFile(name, []byte(strings.ReplaceAll(string(body), old, replacement)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// configured gives owner, the text that opens a project object's fields, a
// build configuration with fields.
func configured(t *testing.T, root, owner, fields string) {
	t.Helper()
	list, configuration := fmt.Sprintf("%024X", 0xA000+len(owner)), fmt.Sprintf("%024X", 0xB000+len(owner))
	edit(t, root, owner, "buildConfigurationList = "+list+"; "+owner)
	edit(t, root, "{ objects = {\n", "{ objects = {\n"+
		list+" = { isa = XCConfigurationList; buildConfigurations = ("+configuration+", ); };\n"+
		configuration+" = { isa = XCBuildConfiguration; "+fields+" name = Debug; };\n")
}

// configurationFile is the build configuration field that names App.xcconfig,
// which moduleProject gives this id.
const configurationFile = "baseConfigurationReference = FFFFFFFFFFFFFFFFFFFFFFFF; buildSettings = { };"

// namedProduct is one way a project names what the target KitmacOS makes.
type namedProduct struct {
	reference string
	// target and project are fields of the build configurations, and file is
	// the text of App.xcconfig.
	target, project, file string
	// module is the name Xcode gives the module, or one it may give when the
	// project does not say.
	module string
	// settled is set when the project says it in plain text.
	settled bool
	// unread is set when the plugin does not know every setting of KitmacOS,
	// so KitmacOS may read any target.
	unread bool
	// alone leaves out the file the target shares with KitiOS, whose own
	// entry would hide a missing one.
	alone bool
}

func (product namedProduct) write(t *testing.T, imports string) string {
	t.Helper()
	targets := []sharedTarget{
		{name: "KitiOS", files: []string{"Shared.swift", "Phone.swift"}, product: "Phone.framework"},
		{name: "KitmacOS", files: []string{"Shared.swift", "Desk.swift"}, product: product.reference},
		{name: "Other", files: []string{"Other.swift"}, product: "Other.framework"},
		{name: "MacTests", files: []string{"MacTests.swift"}, product: "MacTests.xctest"},
		{name: "OtherTests", files: []string{"OtherTests.swift"}, needs: []string{"Other"}, product: "OtherTests.xctest"},
	}
	if product.alone {
		targets[1].files = []string{"Desk.swift"}
	}
	extra := strings.Repeat("F", 24) + " = { isa = PBXFileReference; path = App.xcconfig; sourceTree = \"<group>\"; };\n"
	files := map[string]string{"MacTests.swift": "import Testing\n" + imports + "\n@Test func value() {}\n", "OtherTests.swift": "import Testing\nimport Other\n@Test func value() {}\n"}
	if product.file != "" {
		files["App.xcconfig"] = product.file
	}
	root := sharedProject(t, targets, extra, files)
	if product.target == noConfigurations {
		edit(t, root, "name = KitmacOS; productType", noConfigurations+"name = KitmacOS; productType")
	} else if product.target != "" {
		configured(t, root, "name = KitmacOS; productType", product.target)
	}
	if product.project != "" {
		configured(t, root, "mainGroup = ", product.project)
	}
	return root
}

// noConfigurations is a configuration list that the project does not hold.
const noConfigurations = "buildConfigurationList = EEEEEEEEEEEEEEEEEEEEEEEE; "

func settings(text string) string { return "buildSettings = { " + text + " };" }

var namedProducts = map[string]namedProduct{
	"framework":                   {reference: "Kit.framework", module: "Kit", settled: true},
	"static library":              {reference: "libKit.a", module: "Kit", settled: true},
	"dynamic library":             {reference: "libKit.dylib", module: "Kit", settled: true},
	"target name":                 {reference: "KitmacOS.framework", module: "KitmacOS", settled: true},
	"other characters":            {reference: `"My-Kit 2.framework"`, module: "My_Kit_2", settled: true},
	"leading digit":               {reference: "Sheet.framework", target: settings(`PRODUCT_NAME = 3Kit;`), module: "_Kit", settled: true},
	"no reference":                {module: "Kit"},
	"no reference, own name":      {module: "KitmacOS"},
	"variable reference":          {reference: `"$(PRODUCT_NAME).framework"`, module: "Kit"},
	"variable and a setting":      {reference: `"$(PRODUCT_NAME).framework"`, target: settings(`PRODUCT_NAME = Kit;`), module: "Kit", settled: true},
	"product name":                {reference: "Sheet.framework", target: settings(`PRODUCT_NAME = Kit;`), module: "Kit", settled: true},
	"product name alone":          {target: settings(`PRODUCT_NAME = "Kit";`), module: "Kit", settled: true},
	"product name of the target":  {target: settings(`PRODUCT_NAME = "$(TARGET_NAME)";`), module: "KitmacOS", settled: true},
	"product name, conditional":   {reference: "Sheet.framework", target: settings(`PRODUCT_NAME = Sheet; "PRODUCT_NAME[sdk=macosx*]" = Kit;`), module: "Kit", settled: true},
	"product name of the project": {reference: "Sheet.framework", project: settings(`PRODUCT_NAME = Kit;`), module: "Kit", settled: true},
	"product name, variable":      {reference: "Sheet.framework", target: settings(`PRODUCT_NAME = "$(BRAND)";`), module: "Kit"},
	"module name":                 {reference: "KitmacOS.framework", target: settings(`PRODUCT_MODULE_NAME = Kit;`), module: "Kit", settled: true},
	"module name, conditional":    {reference: "KitmacOS.framework", target: settings(`"PRODUCT_MODULE_NAME[sdk=macosx*][arch=*]" = Kit;`), module: "Kit", settled: true},
	"module name of the product":  {reference: "Sheet.framework", target: settings(`PRODUCT_NAME = My; PRODUCT_MODULE_NAME = "$(PRODUCT_NAME:c99extidentifier)Kit";`), module: "MyKit", settled: true},
	"module name, variable":       {reference: "KitmacOS.framework", target: settings(`PRODUCT_MODULE_NAME = "${BRAND}Kit";`), module: "MyKit"},
	"compiler flag":               {reference: "KitmacOS.framework", target: settings(`OTHER_SWIFT_FLAGS = "-module-name Kit";`), module: "Kit"},
	"target name set":             {target: settings(`PRODUCT_NAME = "$(TARGET_NAME)"; TARGET_NAME = Kit;`), module: "Kit"},
	"file":                        {reference: "KitmacOS.framework", target: configurationFile, file: "PRODUCT_NAME = Kit // the product\n", module: "Kit", settled: true},
	"file, conditional":           {reference: "KitmacOS.framework", target: configurationFile, file: "PRODUCT_MODULE_NAME[sdk=macosx*] = Kit\n", module: "Kit", settled: true},
	"file of the project":         {reference: "KitmacOS.framework", project: configurationFile, file: "PRODUCT_MODULE_NAME=Kit", module: "Kit", settled: true},
	"file with an include":        {reference: "KitmacOS.framework", target: configurationFile, file: "#include? \"Brand.xcconfig\"\n", module: "Kit", unread: true},
	"file not found":              {reference: "KitmacOS.framework", target: configurationFile, module: "Kit", unread: true},
	"file by an anchor":           {reference: "KitmacOS.framework", target: "baseConfigurationReferenceAnchor = EEEEEEEEEEEEEEEEEEEEEEEE; baseConfigurationReferenceRelativePath = App.xcconfig; buildSettings = { };", module: "Kit", unread: true},
	"list not found":              {reference: "KitmacOS.framework", target: noConfigurations, module: "Kit", unread: true},
	"inherited value":             {reference: "Kit.framework", target: settings(`PRODUCT_NAME = "$(inherited)";`), module: "Kit", settled: true},
}

// SATS-V0-796: whatever names the module of a target, a change to the target
// selects the tests that import it or leaves the plan unknown. No target
// declares a dependency, so the import is the only edge.
func TestEveryModuleNameIsReachedOrUnknown_SATSV0796(t *testing.T) {
	for name, product := range namedProducts {
		t.Run(name, func(t *testing.T) {
			reachesItsImporters(t, product, "Shared.swift", "Desk.swift")
			product.alone = true
			reachesItsImporters(t, product, "Desk.swift")
		})
	}
}

func reachesItsImporters(t *testing.T, product namedProduct, sources ...string) {
	t.Helper()
	for _, spelling := range []string{"import %s", "@testable import %s", "@preconcurrency import %s", "internal import struct %s.Value", "#if canImport(%[1]s)\nimport %[1]s\n#endif"} {
		root := product.write(t, fmt.Sprintf(spelling, product.module))
		for _, dirty := range sources {
			selected, plan := selectedSwift(t, root, dirty)
			if !slices.Contains(selected, testTarget("MacTests")) && plan.Scope == affected.ScopeBounded {
				t.Errorf("%q: a change to %s selected only %q", spelling, dirty, selected)
			}
			if product.settled && plan.Scope != affected.ScopeBounded {
				t.Errorf("%q: a change to %s is unknown: %+v", spelling, dirty, plan.Unknown)
			}
		}
		if product.project != "" {
			// Every target of the project may have this name.
			continue
		}
		if product.settled {
			narrows(t, root, "Phone.swift")
		}
		if product.unread {
			reachesUnreadCode(t, root, "Other.swift", testTarget("OtherTests"))
			continue
		}
		narrows(t, root, "Other.swift", testTarget("OtherTests"))
	}
}

// reachesUnreadCode checks that a change to dirty selects MacTests, which may
// read any target, besides want, and that the plan says why.
func reachesUnreadCode(t *testing.T, root, dirty string, want ...string) {
	t.Helper()
	selected, plan := selectedSwift(t, root, dirty)
	if !slices.Equal(selected, append([]string{testTarget("MacTests")}, want...)) || !bears(plan, FrontierXcodeModuleUnresolved) || plan.Scope == affected.ScopeBounded {
		t.Errorf("a change to %s: selected %q, scope %s, unknown %+v", dirty, selected, plan.Scope, plan.Unknown)
	}
}

// SATS-V0-796: an import no known module answers raises the entry when a
// target has a name the project leaves open, and none when every name is
// settled or the import is one of the toolchain's.
func TestUnmatchedImportRaisesTheEntry_SATSV0796(t *testing.T) {
	for name, want := range map[string]bool{"variable reference": true, "no reference": true, "compiler flag": true, "static library": false} {
		product := namedProducts[name]
		for imports, matters := range map[string]bool{"import Remote": true, "import XCTest\nimport Foundation": false} {
			_, plan := selectedSwift(t, product.write(t, imports), "MacTests.swift")
			if got := bears(plan, FrontierXcodeModuleUnresolved); got != (want && matters) {
				t.Errorf("%s, %q: entry %t, unknown %+v", name, imports, got, plan.Unknown)
			}
		}
	}
	// A target that builds no product makes no module.
	root := namedProducts["static library"].write(t, "import Remote")
	edit(t, root, "{ objects = {\n", "{ objects = {\nCCCCCCCCCCCCCCCCCCCCCCCC = { isa = PBXAggregateTarget; buildPhases = (); dependencies = (); name = Script; };\n")
	if _, plan := selectedSwift(t, root, "MacTests.swift"); plan.Scope != affected.ScopeBounded {
		t.Errorf("aggregate target: unknown %+v", plan.Unknown)
	}
	// A module alias makes any import mean any module.
	product := namedProducts["static library"]
	product.project = settings(`SWIFT_MODULE_ALIASES = "Remote=Kit";`)
	if _, plan := selectedSwift(t, product.write(t, "import Remote"), "Desk.swift"); !bears(plan, FrontierXcodeModuleUnresolved) {
		t.Errorf("alias: unknown %+v", plan.Unknown)
	}
}

// SATS-V0-796: a target that has the imported name does not hide another whose
// name the project leaves open.
func TestOpenNameBesideAMatch_SATSV0796(t *testing.T) {
	for name, product := range namedProducts {
		if product.settled || product.reference == "" && product.target == "" {
			continue
		}
		root := product.write(t, "import Other")
		if selected, plan := selectedSwift(t, root, "Desk.swift"); !slices.Contains(selected, testTarget("MacTests")) && plan.Scope == affected.ScopeBounded {
			t.Errorf("%s: selected only %q", name, selected)
		}
	}
}

// SATS-V0-796: a linked product is found by the name its target gives it, also
// when another target's reference has the same file name.
func TestLinkedProductByItsSetting_SATSV0796(t *testing.T) {
	for name, product := range namedProducts {
		if product.module != "Kit" || product.reference == "" && product.target == "" || strings.Contains(product.target+product.project+product.file, "MODULE_NAME") {
			continue
		}
		root := product.write(t, "")
		edit(t, root, "Phone.framework", "Kit.framework")
		edit(t, root, "{ isa = PBXResourcesBuildPhase; files = ();", "{ isa = PBXFrameworksBuildPhase; files = (CCCCCCCCCCCCCCCCCCCCCCCC, );")
		edit(t, root, "{ objects = {\n", "{ objects = {\nCCCCCCCCCCCCCCCCCCCCCCCC = { isa = PBXBuildFile; fileRef = DDDDDDDDDDDDDDDDDDDDDDDD; };\n"+
			"DDDDDDDDDDDDDDDDDDDDDDDD = { isa = PBXFileReference; path = Kit.framework; sourceTree = BUILT_PRODUCTS_DIR; };\n")
		if selected, plan := selectedSwift(t, root, "Desk.swift"); !slices.Contains(selected, testTarget("MacTests")) && plan.Scope == affected.ScopeBounded {
			t.Errorf("%s: selected only %q", name, selected)
		}
	}
}

// SATS-V0-796: a declared directory cannot leave out a target whose product
// name one of its files imports.
func TestDeclaredDirectoryImportsAProduct_SATSV0796(t *testing.T) {
	for name, product := range namedProducts {
		root := product.write(t, "")
		writeTree(t, root, map[string]string{
			"Preview/App.swift": "import " + product.module + "\n",
			"Preview/verify.sh": "#!/bin/sh\n",
			UnmappedSourcesPath: `{"profile":"corvint-swift-unmapped-sources/0","directories":[{"directory":"Preview/","reads":["Other"],"command":"Preview/verify.sh","reason":"The script copies it."}]}`,
		})
		if _, entries, _ := swiftEntries(t, root, "Desk.swift"); len(entries) == 0 {
			t.Errorf("%s: a change to the imported target bears no entry", name)
		}
	}
}

// SATS-V0-795: a project whose paths start in another directory places none of
// its files.
func TestProjectDirectoryElsewhereIsUnknown_SATSV0795(t *testing.T) {
	root := sharedProject(t, sharedTargets(), "", nil)
	edit(t, root, "mainGroup = ", "projectDirPath = Sub; mainGroup = ")
	if _, plan := selectedSwift(t, root, "First.swift"); !bears(plan, FrontierXcodeProjectUnresolved) {
		t.Errorf("unknown %+v", plan.Unknown)
	}
}

// SATS-V0-795: a copied reference the project does not place may be any file.
func TestUnplacedCopyIsUnknown_SATSV0795(t *testing.T) {
	for tree, want := range map[string]bool{"SOURCE_ROOT_OF_ANOTHER": true, "BUILT_PRODUCTS_DIR": false, "SDKROOT": false, "DEVELOPER_DIR": false} {
		targets := sharedTargets()
		targets[5].copies = []string{"Fix"}
		root := sharedProject(t, targets, "", nil)
		edit(t, root, `path = Fix; sourceTree = "<group>"`, `path = Fix; sourceTree = `+tree)
		if _, plan := selectedSwift(t, root, "First.swift"); bears(plan, FrontierXcodeProjectUnresolved) != want {
			t.Errorf("%s: unknown %+v", tree, plan.Unknown)
		}
	}
}

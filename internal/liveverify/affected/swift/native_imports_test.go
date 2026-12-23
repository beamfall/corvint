// SPDX-License-Identifier: Apache-2.0
package swift

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// kitProject holds two targets that make the module Kit and share a file, a
// test target without a declared dependency on them, and a target with its own
// tests that is part of nothing else.
func kitProject(t *testing.T, tests []string, more []sharedTarget, files map[string]string) string {
	t.Helper()
	targets := append([]sharedTarget{
		{name: "KitiOS", files: []string{"Shared.swift", "Phone.swift"}, product: "Kit.framework"},
		{name: "KitmacOS", files: []string{"Shared.swift", "Desk.swift"}, product: "Kit.framework"},
		{name: "Other", files: []string{"Other.swift"}, product: "Other.framework"},
		{name: "MacTests", files: append([]string{"MacTests.swift"}, tests...), product: "MacTests.xctest"},
		{name: "OtherTests", files: []string{"OtherTests.swift"}, needs: []string{"Other"}, product: "OtherTests.xctest"},
	}, more...)
	return sharedProject(t, targets, "", files)
}

// importer is a file that names Kit, and the files around it.
type importer struct {
	tests []string
	files map[string]string
	// setting is a build setting of MacTests.
	setting string
	// unread is set when MacTests may read any target, and foreign when it
	// names a module that no known target makes. The plan is then unknown.
	unread, foreign bool
}

var nativeImporters = map[string]importer{
	"module import":         {tests: []string{"Old.m"}, files: map[string]string{"Old.m": "@import Kit;\n"}},
	"submodule import":      {tests: []string{"Old.mm"}, files: map[string]string{"Old.mm": "@import /* the kit */ Kit.Swift;\n"}},
	"import below a line":   {tests: []string{"Old.m"}, files: map[string]string{"Old.m": "@import\n  Kit;\n"}},
	"generated header":      {tests: []string{"Old.m"}, files: map[string]string{"Old.m": "#import <Kit/Kit-Swift.h>\n"}},
	"quoted header":         {tests: []string{"Old.mm"}, files: map[string]string{"Old.mm": "#  include /* x */ \"Kit-Swift.h\"\n"}},
	"joined lines":          {tests: []string{"Old.m"}, files: map[string]string{"Old.m": "@import Ki\\\nt;\n"}},
	"pragma":                {tests: []string{"Old.c"}, files: map[string]string{"Old.c": "#pragma clang module import Kit\n"}},
	"listed header":         {tests: []string{"Old.m", "Old.h"}, files: map[string]string{"Old.m": "int old;\n", "Old.h": "@import Kit;\n"}},
	"header of the tree":    {tests: []string{"Old.m"}, files: map[string]string{"Old.m": "#import \"sub/Old.h\"\n", "Deep/sub/Old.h": "#import \"Next.h\"\n", "Else/Next.h": "@import Kit;\n"}},
	"angle header":          {tests: []string{"Old.m"}, files: map[string]string{"Old.m": "#import <Old.h>\n", "Deep/Old.h": "@import Kit;\n"}},
	"included source":       {tests: []string{"Old.m"}, files: map[string]string{"Old.m": "#include \"Body.txt\"\n", "Deep/Body.txt": "@import Kit;\n"}},
	"macro names the file":  {tests: []string{"Old.m"}, files: map[string]string{"Old.m": "#define A <Mine.h>\n#import A\n"}, unread: true},
	"header not found":      {tests: []string{"Old.m"}, files: map[string]string{"Old.m": "#import \"Gone.h\"\n"}, unread: true},
	"header in a build":     {tests: []string{"Old.m"}, files: map[string]string{"Old.m": "#import <build/Mine.h>\n"}, unread: true},
	"bridging header":       {files: map[string]string{"Bridge.h": "@import Kit;\n"}, setting: `SWIFT_OBJC_BRIDGING_HEADER = "$(SRCROOT)/Bridge.h";`},
	"bridging header, gone": {files: map[string]string{}, setting: `SWIFT_OBJC_BRIDGING_HEADER = Bridge.h;`, unread: true},
	"prefix header":         {tests: []string{"Old.m"}, files: map[string]string{"Old.m": "int old;\n", "Old.pch": "#import <Kit/Kit-Swift.h>\n"}, setting: `GCC_PREFIX_HEADER = Old.pch;`},
	"linker flag":           {files: map[string]string{}, setting: `OTHER_LDFLAGS = "-framework Kit ${MORE}";`},
	"library flag":          {files: map[string]string{}, setting: `OTHER_LDFLAGS = "-lKit";`},
	"module map":            {tests: []string{"Old.m"}, files: map[string]string{"Old.m": "@import Shim;\n", "Deep/module.modulemap": "module Shim { umbrella \"all\" }\n", "Deep/all/Extra.h": "@import Kit;\n"}, foreign: true},
	"module map, in Swift":  {files: map[string]string{"MacTests.swift": "import Shim\nimport Testing\n@Test func value() {}\n", "Deep/module.modulemap": "module Shim { umbrella \"all\" }\n", "Deep/all/Extra.h": "@import Kit;\n"}},
	"module map in a flag":  {files: map[string]string{"Deep/shim.map": "module Shim { umbrella \"all\" }\n", "Deep/all/Extra.h": "@import Kit;\n"}, setting: `OTHER_SWIFT_FLAGS = "-Xcc -fmodule-map-file=Deep/shim.map";`},
	"skipped search path":   {tests: []string{"Old.m"}, files: map[string]string{"Old.m": "#import <Mine/Mine.h>\n"}, setting: `HEADER_SEARCH_PATHS = "$(SRCROOT)/vendor";`, unread: true},
}

// SATS-V0-796: a C-family file, a header it reaches or a build setting names a
// module as an import does. No target declares a dependency.
func TestNativeCodeReachesTheModulesItNames_SATSV0796(t *testing.T) {
	for name, importer := range nativeImporters {
		t.Run(name, func(t *testing.T) {
			root := kitProject(t, importer.tests, nil, importer.files)
			if importer.setting != "" {
				configured(t, root, "name = MacTests; productType", settings(importer.setting))
			}
			for _, dirty := range []string{"Shared.swift", "Desk.swift"} {
				selected, plan := selectedSwift(t, root, dirty)
				if !slices.Contains(selected, testTarget("MacTests")) {
					t.Errorf("a change to %s selected only %q", dirty, selected)
				}
				if unknown := plan.Scope != affected.ScopeBounded; unknown != (importer.unread || importer.foreign) {
					t.Errorf("a change to %s: scope %s, unknown %+v", dirty, plan.Scope, plan.Unknown)
				}
			}
			if importer.unread {
				reachesUnreadCode(t, root, "Other.swift", testTarget("OtherTests"))
				return
			}
			narrows(t, root, "Other.swift", testTarget("OtherTests"))
		})
	}
}

// SATS-V0-796: a C-family file that is read and names nothing here leaves the
// plan as narrow as before.
func TestNativeCodeWithoutAModule_SATSV0796(t *testing.T) {
	root := kitProject(t, []string{"Old.m"}, nil, map[string]string{"Old.m": "#import <Foundation/Foundation.h>\n#include <stdio.h>\nint old;\n"})
	narrows(t, root, "Shared.swift")
	narrows(t, root, "Desk.swift")
}

// SATS-V0-796: a framework without Swift passes the module on, in the project
// that shares a file and in one that does not.
func TestNativeFrameworkBetweenModules_SATSV0796(t *testing.T) {
	for _, body := range []string{"@import Kit;\n", "#import <Kit/Kit-Swift.h>\n"} {
		wrap := []sharedTarget{{name: "Wrap", files: []string{"Wrap.m"}, product: "Wrap.framework"}}
		root := kitProject(t, nil, wrap, map[string]string{"Wrap.m": body, "MacTests.swift": "import Testing\nimport Wrap\n@Test func value() {}\n"})
		for _, dirty := range []string{"Shared.swift", "Desk.swift", "Wrap.m"} {
			narrowsSwift(t, root, dirty, testTarget("MacTests"))
		}
		narrows(t, root, "Other.swift", testTarget("OtherTests"))
	}
}

// SATS-V0-796: the flags of one build file, and a build rule, which may write
// any source.
func TestBuildFileFlagsAndRules_SATSV0796(t *testing.T) {
	flags := func(value string) string {
		root := kitProject(t, nil, nil, map[string]string{"Old.m": "int old;\n", "Mine.h": "@import Kit;\n"})
		targets := []sharedTarget{
			{name: "KitiOS", files: []string{"Shared.swift", "Phone.swift"}, product: "Kit.framework"},
			{name: "KitmacOS", files: []string{"Shared.swift", "Desk.swift"}, product: "Kit.framework"},
			{name: "MacTests", files: []string{"MacTests.swift", "Old.m"}, fields: map[string]string{"Old.m": value}, product: "MacTests.xctest"},
		}
		if value == "" {
			return root
		}
		return sharedProject(t, targets, "", map[string]string{"Old.m": "int old;\n", "Mine.h": "@import Kit;\n"})
	}
	narrows(t, flags(""), "Desk.swift")
	narrows(t, flags(`settings = {COMPILER_FLAGS = "-include Mine.h"; };`), "Desk.swift", testTarget("MacTests"))
	narrows(t, flags(`settings = {COMPILER_FLAGS = "-fmodule-map-file=x -framework Kit"; };`), "Desk.swift", testTarget("MacTests"))
	root := kitProject(t, nil, nil, nil)
	edit(t, root, "name = MacTests; productType", "name = MacTests; buildRules = ("+strings.Repeat("E", 24)+", ); productType")
	if selected, plan := selectedSwift(t, root, "Desk.swift"); !slices.Contains(selected, testTarget("MacTests")) || !bears(plan, FrontierXcodeModuleUnresolved) {
		t.Errorf("a build rule: selected %q, unknown %+v", selected, plan.Unknown)
	}
	reachesUnreadCode(t, root, "Other.swift", testTarget("OtherTests"))
}

// SATS-V0-774: a test depends on a target by an import too, so the run-script
// phases of such a target count, and those of a target no test reaches do not.
func TestRunScriptPhaseOfAnImportedTarget_SATSV0774(t *testing.T) {
	phase := strings.Repeat("D", 24)
	script := phase + ` = { isa = PBXShellScriptBuildPhase; name = Generate; shellPath = /bin/sh; shellScript = "cat Other.swift > out"; };` + "\n"
	for importer, want := range map[string]bool{"import Kit": true, "import Wrap": true, "": false} {
		root := sharedProject(t, []sharedTarget{
			{name: "KitiOS", files: []string{"Shared.swift", "Phone.swift"}, product: "Kit.framework"},
			{name: "KitmacOS", files: []string{"Shared.swift", "Desk.swift"}, product: "Kit.framework"},
			{name: "Wrap", files: []string{"Wrap.m"}, product: "Wrap.framework"},
			{name: "Other", files: []string{"Other.swift"}, product: "Other.framework"},
			{name: "MacTests", files: []string{"MacTests.swift"}, product: "MacTests.xctest"},
		}, script, map[string]string{"Wrap.m": "@import Kit;\n", "MacTests.swift": importer + "\nimport Testing\n@Test func value() {}\n"})
		body, err := os.ReadFile(filepath.Join(root, "App.xcodeproj", "project.pbxproj"))
		if err != nil {
			t.Fatal(err)
		}
		before, _, _ := strings.Cut(string(body), "name = KitmacOS;")
		start := strings.LastIndex(before, "buildPhases = (")
		old := before[start:]
		edit(t, root, old, strings.Replace(old, "buildPhases = (", "buildPhases = ("+phase+", ", 1))
		if _, plan := selectedSwift(t, root, "Other.swift"); bears(plan, FrontierDynamicTestDiscovery+":KitmacOS:Generate") != want {
			t.Errorf("%q: unknown %+v", importer, plan.Unknown)
		}
	}
}

// SATS-V0-774: the test, or the target that a test target depends on, may
// belong to another project and hold no Swift.
func TestRunScriptPhaseReachedFromAnotherProject_SATSV0774(t *testing.T) {
	phase := strings.Repeat("D", 24)
	script := phase + ` = { isa = PBXShellScriptBuildPhase; name = Gen; shellPath = /bin/sh; shellScript = "cat In.swift > out"; };` + "\n"
	wrap := []string{"Wrap"}
	for name, fixture := range map[string]struct {
		needs             []string
		test, swift, tool string
		want              bool
	}{
		"module import":       {test: "@import XCTest;\n@import Kit;\n", want: true},
		"generated header":    {test: "#import <Kit/Kit-Swift.h>\n", want: true},
		"declared dependency": {needs: wrap, test: "@import XCTest;\n", swift: "import Kit\n", want: true},
		"no dependency":       {test: "@import XCTest;\n", swift: "import Kit\n"},
		"no test":             {test: "@import XCTest;\n", tool: "@import Kit;\n"},
	} {
		t.Run(name, func(t *testing.T) {
			other := sharedProject(t, []sharedTarget{
				{name: "Wrap", files: []string{"Wrap.swift"}, product: "Wrap.framework"},
				{name: "Tool", files: []string{"Tool.m"}, product: "Tool.framework"},
				{name: "TwoTests", files: []string{"Two.m"}, needs: fixture.needs, product: "TwoTests.xctest"},
			}, "", nil)
			two, err := os.ReadFile(filepath.Join(other, "App.xcodeproj", "project.pbxproj"))
			if err != nil {
				t.Fatal(err)
			}
			root := sharedProject(t, []sharedTarget{
				{name: "Kit", files: []string{"Desk.swift"}, product: "Kit.framework"},
				{name: "Reader", files: []string{"In.swift"}, product: "Reader.framework"},
			}, script, map[string]string{
				"B/Two.xcodeproj/project.pbxproj": string(two), "B/Two.m": fixture.test, "B/Wrap.swift": fixture.swift, "B/Tool.m": fixture.tool,
			})
			body, err := os.ReadFile(filepath.Join(root, "App.xcodeproj", "project.pbxproj"))
			if err != nil {
				t.Fatal(err)
			}
			before, _, _ := strings.Cut(string(body), "name = Kit;")
			old := before[strings.LastIndex(before, "buildPhases = ("):]
			edit(t, root, old, strings.Replace(old, "buildPhases = (", "buildPhases = ("+phase+", ", 1))
			_, plan := selectedSwift(t, root, "In.swift")
			if got := bears(plan, FrontierDynamicTestDiscovery+":Kit:Gen"); got != fixture.want || fixture.want && plan.Scope == affected.ScopeBounded {
				t.Errorf("entry %v, want %v; scope %s, unknown %+v", got, fixture.want, plan.Scope, plan.Unknown)
			}
		})
	}
}

// unreadCode is what MacTests reads and the plugin does not know, in a project
// where every module name is settled and no two targets share a source.
var unreadCode = map[string]importer{
	"header in a skipped directory":     {tests: []string{"Old.m"}, files: map[string]string{"Old.m": "#import \"Glue.h\"\n", "vendor/Glue.h": "@import Kit;\n"}},
	"bridging header, skipped":          {files: map[string]string{"vendor/Bridge.h": "@import Kit;\n"}, setting: `SWIFT_OBJC_BRIDGING_HEADER = "vendor/Bridge.h";`},
	"search path, skipped":              {tests: []string{"Old.m"}, files: map[string]string{"Old.m": "#import <Glue.h>\n", "vendor/include/Glue.h": "@import Kit;\n"}, setting: `HEADER_SEARCH_PATHS = "$(SRCROOT)/vendor/include";`},
	"quoted header, gone":               {tests: []string{"Old.m"}, files: map[string]string{"Old.m": "#import \"Gone.h\"\n"}},
	"bridging header, gone":             {files: map[string]string{}, setting: `SWIFT_OBJC_BRIDGING_HEADER = Gone.h;`},
	"macro names the file":              {tests: []string{"Old.m"}, files: map[string]string{"Old.m": "#define A <Mine.h>\n#import A\n"}},
	"listed source, gone":               {tests: []string{"Gone.m"}},
	"settings file may include one":     {files: map[string]string{"App.xcconfig": "#include? \"Local.xcconfig\"\n"}, setting: configurationFile},
	"settings file includes a gone one": {files: map[string]string{"App.xcconfig": "#include \"Gone.xcconfig\"\n"}, setting: configurationFile},
}

// SATS-V0-796: a target that reads what is not known bears the entry, whatever
// the other targets are, and a change to any of them reaches it.
func TestUnreadCodeAmongSettledNames_SATSV0796(t *testing.T) {
	project := func(t *testing.T, code importer) string {
		root := sharedProject(t, []sharedTarget{
			{name: "Kit", files: []string{"Desk.swift"}, product: "Kit.framework"},
			{name: "MacTests", files: append([]string{"MacTests.swift"}, code.tests...), product: "MacTests.xctest"},
		}, strings.Repeat("F", 24)+" = { isa = PBXFileReference; path = App.xcconfig; sourceTree = \"<group>\"; };\n", code.files)
		if code.setting == configurationFile {
			configured(t, root, "name = MacTests; productType", configurationFile)
		} else if code.setting != "" {
			configured(t, root, "name = MacTests; productType", settings(code.setting))
		}
		return root
	}
	for name, code := range unreadCode {
		t.Run(name, func(t *testing.T) {
			root := project(t, code)
			if slices.Contains(code.tests, "Gone.m") {
				if err := os.Remove(filepath.Join(root, "Gone.m")); err != nil {
					t.Fatal(err)
				}
			}
			reachesUnreadCode(t, root, "MacTests.swift")
			reachesUnreadCode(t, root, "Desk.swift")
		})
	}
	// A name that no known target makes gives the entry but no edge.
	root := project(t, importer{tests: []string{"Old.m"}, files: map[string]string{"Old.m": "@import Elsewhere;\n"}})
	if _, plan := selectedSwift(t, root, "MacTests.swift"); !bears(plan, FrontierXcodeModuleUnresolved) {
		t.Errorf("a foreign import: unknown %+v", plan.Unknown)
	}
	narrowsSwift(t, root, "Desk.swift")
	// Code that is read and names nothing here gives neither.
	root = project(t, importer{tests: []string{"Old.m"}, files: map[string]string{"Old.m": "#import <Foundation/Foundation.h>\n"}})
	narrows(t, root, "MacTests.swift", testTarget("MacTests"))
	narrows(t, root, "Desk.swift")
}

// SATS-V0-794: a listed C-family source may be a link the walk skips.
func TestNativeSourceIsALinkTheWalkSkips_SATSV0794(t *testing.T) {
	targets := append(sharedTargets(), sharedTarget{name: "Old", files: []string{"vendor/Old.m"}})
	root := sharedProject(t, targets, "", map[string]string{"Real.m": "int old;\n"})
	if err := os.Remove(filepath.Join(root, "vendor", "Old.m")); err != nil {
		t.Fatal(err)
	}
	link(t, root, map[string]string{"vendor/Old.m": "../Real.m"})
	if _, plan := selectedSwift(t, root, "Shared.swift"); !bears(plan, FrontierSymlinkedSource) {
		t.Errorf("unknown %+v", plan.Unknown)
	}
}

// SATS-V0-796: an included file may be a link.
func TestNativeIncludeOfALink_SATSV0796(t *testing.T) {
	root := kitProject(t, []string{"Old.m"}, nil, map[string]string{"Old.m": "#include \"Body.txt\"\n", "Deep/Real.dat": "@import Kit;\n"})
	link(t, root, map[string]string{"Body.txt": "Deep/Real.dat"})
	narrows(t, root, "Desk.swift", testTarget("MacTests"))
	// A header may stand behind a link that leads out of the tree.
	root = kitProject(t, []string{"Old.m"}, nil, map[string]string{"Old.m": "#import <Mine/Mine.h>\n"})
	link(t, root, map[string]string{"Headers": "../Elsewhere"})
	if selected, plan := selectedSwift(t, root, "Desk.swift"); !slices.Contains(selected, testTarget("MacTests")) || !bears(plan, FrontierXcodeModuleUnresolved) {
		t.Errorf("selected %q, unknown %+v", selected, plan.Unknown)
	}
}

// SATS-V0-796: settings that are not read may name any module.
func TestSettingsNotFound_SATSV0796(t *testing.T) {
	root := kitProject(t, nil, nil, nil)
	configured(t, root, "name = MacTests; productType", "baseConfigurationReference = "+strings.Repeat("E", 24)+"; buildSettings = { };")
	if selected, plan := selectedSwift(t, root, "Desk.swift"); !slices.Contains(selected, testTarget("MacTests")) || !bears(plan, FrontierXcodeModuleUnresolved) {
		t.Errorf("selected %q, unknown %+v", selected, plan.Unknown)
	}
}

// SATS-V0-796: a setting may stand in a file that the settings file includes.
func TestSettingsFileIncludesAnother_SATSV0796(t *testing.T) {
	root := kitProject(t, nil, nil, map[string]string{"App.xcconfig": "#include \"Common.xcconfig\"\n", "Deep/Common.xcconfig": "OTHER_LDFLAGS = -framework Kit\n"})
	edit(t, root, "{ objects = {\n", "{ objects = {\n"+strings.Repeat("F", 24)+" = { isa = PBXFileReference; path = App.xcconfig; sourceTree = \"<group>\"; };\n")
	configured(t, root, "name = MacTests; productType", configurationFile)
	if selected, plan := selectedSwift(t, root, "Desk.swift"); !slices.Contains(selected, testTarget("MacTests")) {
		t.Errorf("selected %q, unknown %+v", selected, plan.Unknown)
	}
}

// SATS-V0-796: a C-family target of a package names a module too.
func TestNativePackageTargetImports_SATSV0796(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"Two/Package.swift":                "import PackageDescription\nlet package = Package(name: \"Two\", targets: [.target(name: \"Kit\"), .target(name: \"Old\"), .testTarget(name: \"OldTests\", dependencies: [\"Old\"])])\n",
		"Two/Sources/Kit/Kit.swift":        "public let value = 1\n",
		"Two/Sources/Old/Old.m":            "@import Kit;\n",
		"Two/Sources/Old/include/Old.h":    "int old;\n",
		"Two/Tests/OldTests/OldTest.swift": "import Old\nimport Testing\n@Test func value() {}\n",
	})
	narrowsSwift(t, root, "Two/Sources/Kit/Kit.swift", "swift:spm:Two/OldTests")
}

// narrowsSwift is narrows for a change whose plan may also select no Swift.
func narrowsSwift(t *testing.T, root, dirty string, want ...string) {
	t.Helper()
	if got, plan := selectedSwift(t, root, dirty); !slices.Equal(got, want) || len(overlapEntries(plan)) != 0 {
		t.Errorf("changing %s selected %q, want %q; unknown %+v", dirty, got, want, plan.Unknown)
	}
}

// SATS-V0-796: a C-family import that no known target makes may mean a target
// whose module name is open.
func TestNativeImportOfAnOpenName_SATSV0796(t *testing.T) {
	for name, body := range map[string]string{"module": "@import Brand;\n", "header": "#import <Brand/Brand-Swift.h>\n", "generated header": "#import \"Brand-Swift.h\"\n"} {
		root := kitProject(t, []string{"Old.m"}, nil, map[string]string{"Old.m": body})
		configured(t, root, "name = KitmacOS; productType", settings(`PRODUCT_NAME = "$(BRAND)";`))
		if selected, plan := selectedSwift(t, root, "Desk.swift"); !slices.Contains(selected, testTarget("MacTests")) || !bears(plan, FrontierXcodeModuleUnresolved) {
			t.Errorf("%s: selected %q, unknown %+v", name, selected, plan.Unknown)
		}
		narrows(t, root, "Other.swift", testTarget("OtherTests"))
	}
}

var swiftImports = map[string]string{
	"plain":                    "import Kit",
	"behind a semicolon":       "import Foundation; import Kit",
	"behind a comment":         "/* licence */ import Kit",
	"behind a long comment":    "/* licence\n * of the file */ import Kit",
	"behind a nested comment":  "import /* a /* b */ c */ Kit",
	"comment inside":           "import /* x */ Kit",
	"modifier first":           "internal @testable import Kit",
	"attributes":               "@_spi(Some) @preconcurrency public import Kit",
	"attribute without blank":  "@_spi(Some)import Kit",
	"declaration":              "import struct Kit.Value",
	"declaration on two lines": "import struct\n  Kit.Value",
	"name on the next line":    "import\n  Kit",
	"line comment inside":      "import // the kit\n  Kit",
	"a NUL as the blank":       "import\x00Kit",
	"a NUL among blanks":       "import struct \x00 Kit.Value",
	"operator":                 "import func Kit.+",
	"backquotes":               "import `Kit`",
	"carriage returns":         "import Foundation\rimport Kit\r",
	"no blank before a tab":    "import\tKit",
	"condition on one line":    "#if os(macOS)\n#else\nlet a = 1; import Kit\n#endif",
}

// SATS-V0-796: every way Swift spells an import counts, wherever it stands.
func TestSwiftImportSpellings_SATSV0796(t *testing.T) {
	for name, spelling := range swiftImports {
		t.Run(name, func(t *testing.T) {
			root := kitProject(t, nil, nil, map[string]string{"MacTests.swift": spelling + "\nimport Testing\n@Test func value() {}\n"})
			narrows(t, root, "Shared.swift", testTarget("MacTests"))
			narrows(t, root, "Desk.swift", testTarget("MacTests"))
			narrows(t, root, "Other.swift", testTarget("OtherTests"))
		})
	}
	for _, text := range []string{"important Kit", "reimport Kit", "let imported = Kit", "import"} {
		if got := importedNames(text); len(got) != 0 {
			t.Errorf("%q imports %q", text, got)
		}
	}
	if got := importedNames("import actor Kit.Value\nimport macro\nimport class Pack.C"); !slices.Equal(got, []string{"actor", "Kit", "macro", "import", "Pack"}) {
		t.Errorf("declarations: %q", got)
	}
}

// SATS-V0-796: a SwiftPM target `my-kit` is imported as `my_kit`.
func TestPackageModuleWithAHyphen_SATSV0796(t *testing.T) {
	root := kitProject(t, nil, nil, map[string]string{
		"MacTests.swift":                 "import Testing\nimport my_kit\n@Test func value() {}\n",
		"Package.swift":                  "import PackageDescription\nlet package = Package(name: \"P\", targets: [.target(name: \"my-kit\")])\n",
		"Sources/my-kit/Value.swift":     "public let value = 1\n",
		"Sources/my-kit/More/More.swift": "public let more = 1\n",
	})
	narrows(t, root, "Sources/my-kit/Value.swift", testTarget("MacTests"))
}

// SATS-V0-796: settings files with other blanks, line ends and marks.
func TestSettingSpellings_SATSV0796(t *testing.T) {
	for name, text := range map[string]string{
		"blank before a condition": "PRODUCT_NAME [sdk=macosx*] = Kit\n",
		"blank between conditions": "PRODUCT_NAME[sdk=macosx*] [arch=arm64] = Kit\n",
		"byte order mark":          "\ufeffPRODUCT_NAME = Kit\n",
		"carriage returns":         "// brand\rPRODUCT_NAME = Kit\rOTHER = 1\r",
		"another spelling":         "PRODUCT_NAME\\\n = Kit\n",
		"two bytes a character":    strings.Join(strings.Split("PRODUCT_NAME = Kit\n", ""), "\x00"),
	} {
		product := namedProduct{reference: "Sheet.framework", target: configurationFile, file: text, module: "Kit"}
		for _, alone := range []bool{false, true} {
			product.alone = alone
			root := product.write(t, "import Kit")
			if selected, plan := selectedSwift(t, root, "Desk.swift"); !slices.Contains(selected, testTarget("MacTests")) && plan.Scope == affected.ScopeBounded {
				t.Errorf("%s: a change to Desk.swift selected only %q", name, selected)
			}
		}
	}
	root := namedProduct{reference: `"Kit\U00e9.framework"`}.write(t, "import Kité")
	if selected, plan := selectedSwift(t, root, "Desk.swift"); !slices.Contains(selected, testTarget("MacTests")) && plan.Scope == affected.ScopeBounded {
		t.Errorf("an escaped reference: selected only %q", selected)
	}
}

// skipped are directories that the source walk does not descend.
var skipped = []string{"vendor", "dist", "build", "target", ".gen", "vendor/deep/.er"}

// SATS-V0-794: a link in a directory the source walk skips still belongs to
// the folder that an Xcode target copies.
func TestCopiedFolderWithALinkTheWalkSkips_SATSV0794(t *testing.T) {
	for _, directory := range append(slices.Clone(skipped), "sub") {
		targets := sharedTargets()
		targets[5].copies = []string{"Fix"}
		targets[0].files = append(targets[0].files, "Shapes/Circle.swift")
		root := sharedProject(t, targets, "", map[string]string{"Fix/data.txt": "1\n"})
		narrows(t, root, "Shared.swift", testTarget("FirstTests"), testTarget("SecondTests"))
		link(t, root, map[string]string{"Fix/" + directory + "/S.swift": strings.Repeat("../", strings.Count(directory, "/")+2) + "Shared.swift"})
		if _, plan := selectedSwift(t, root, "Shared.swift"); !bears(plan, FrontierSymlinkedSource) {
			t.Errorf("%s: unknown %+v", directory, plan.Unknown)
		}
	}
}

// SATS-V0-794: the copied folder may itself have such a name, be a link in one,
// or lead to one through a directory link.
func TestCopiedFolderOfASkippedName_SATSV0794(t *testing.T) {
	for name, fixture := range map[string]struct {
		copied string
		links  map[string]string
	}{
		"folder":              {"build", map[string]string{"build/S.swift": "../Shared.swift"}},
		"folder below":        {"vendor/Fix", map[string]string{"vendor/Fix/S.swift": "../../Shared.swift"}},
		"folder below a link": {"vendor/Fix", map[string]string{"vendor/Fix": "../Shapes"}},
		"directory link":      {"Fix", map[string]string{"Fix/vendor/All": "../../Shapes"}},
	} {
		targets := sharedTargets()
		targets[5].copies = []string{fixture.copied}
		targets[0].files = append(targets[0].files, "Shapes/Circle.swift")
		root := sharedProject(t, targets, "", nil)
		link(t, root, fixture.links)
		for _, dirty := range []string{"Shared.swift", "Shapes/Circle.swift"} {
			if _, plan := selectedSwift(t, root, dirty); !bears(plan, FrontierSymlinkedSource) {
				t.Errorf("%s, %s: unknown %+v", name, dirty, plan.Unknown)
			}
		}
	}
}

// SATS-V0-794: a link in such a directory below a SwiftPM target selects the
// tests of the target or leaves the plan unknown.
func TestPackageLinkTheWalkSkips_SATSV0794(t *testing.T) {
	for _, directory := range append(slices.Clone(skipped), "plain") {
		up := strings.Repeat("../", strings.Count(directory, "/")+4)
		root := twoPackages(t, "", nil, map[string]string{"Two/Sources/Two/" + directory + "/One.swift": up + "One/Sources/One/One.swift"})
		selected, plan := selectedSwift(t, root, "One/Sources/One/One.swift")
		if !slices.Contains(selected, "swift:spm:Two/TwoTests") && plan.Scope == affected.ScopeBounded {
			t.Errorf("%s: selected only %q", directory, selected)
		}
		narrows(t, twoPackages(t, "", nil, nil), "One/Sources/One/One.swift", "swift:spm:One/OneTests")
	}
	// A linked directory holds such a directory in turn.
	root := twoPackages(t, "", map[string]string{"Else/more.txt": "1\n"},
		map[string]string{"Two/Sources/Two/Ext": "../../../Else", "Else/vendor/One.swift": "../../One/Sources/One/One.swift"})
	if selected, plan := selectedSwift(t, root, "One/Sources/One/One.swift"); !slices.Contains(selected, "swift:spm:Two/TwoTests") && plan.Scope == affected.ScopeBounded {
		t.Errorf("a directory behind a link: selected only %q", selected)
	}
	for _, fields := range []string{`, sources: ["Main"], resources: [.copy("Fix")]`, `, sources: ["Main"], resources: [.process("Fix")]`} {
		root := twoPackages(t, fields, map[string]string{"Two/Sources/Two/Main/Two.swift": "public let two = 1\n", "Two/Sources/Two/Fix/data.txt": "1\n"},
			map[string]string{"Two/Sources/Two/Fix/build/One.swift": "../../../../../One/Sources/One/One.swift"})
		if err := os.Remove(filepath.Join(root, "Two", "Sources", "Two", "Two.swift")); err != nil {
			t.Fatal(err)
		}
		selected, plan := selectedSwift(t, root, "One/Sources/One/One.swift")
		if !slices.Contains(selected, "swift:spm:Two/TwoTests") && plan.Scope == affected.ScopeBounded {
			t.Errorf("resources: selected only %q", selected)
		}
	}
}

// SATS-V0-794: a C-family target reads the links of such a directory too.
func TestNativePackageLinkTheWalkSkips_SATSV0794(t *testing.T) {
	root := twoPackages(t, "", map[string]string{"Two/Sources/Two/two.c": "int two;\n", "Two/Sources/Two/include/two.h": "extern int two;\n"},
		map[string]string{"Two/Sources/Two/vendor/One.swift": "../../../../One/Sources/One/One.swift"})
	if err := os.Remove(filepath.Join(root, "Two", "Sources", "Two", "Two.swift")); err != nil {
		t.Fatal(err)
	}
	selected, plan := selectedSwift(t, root, "One/Sources/One/One.swift")
	if !slices.Contains(selected, "swift:spm:Two/TwoTests") && plan.Scope == affected.ScopeBounded {
		t.Errorf("selected only %q", selected)
	}
}

// SATS-V0-794: a run-script phase that names a directory may read a link in it
// that the walk skips.
func TestRunScriptReadsALinkTheWalkSkips_SATSV0794(t *testing.T) {
	links := readLinksOf(t, map[string]string{"Fix/data.txt": "1\n", "Shared.swift": "\n"}, map[string]string{"Fix/vendor/S.swift": "../../Shared.swift"})
	for name, texts := range map[string][]string{"a path a text names": {"cat Fix/vendor/S.swift"}, "a directory a text names": {"cp -R ./Fix out"}} {
		if !links.named(texts, nil) {
			t.Errorf("%s: no link", name)
		}
	}
	if !links.named(nil, []string{"Fix/"}) {
		t.Error("a declared directory: no link")
	}
	if links.named([]string{"cat Shared.swift"}, []string{"Shared.swift"}) {
		t.Error("a file beside it: a link")
	}
}

type readTree struct {
	root      *affected.Source
	links     linkedSources
	everyFile []string
}

func readLinksOf(t *testing.T, files, links map[string]string) readTree {
	t.Helper()
	directory := t.TempDir()
	writeTree(t, directory, files)
	link(t, directory, links)
	root := affected.DiskSource(directory)
	found, err := readLinks(root)
	if err != nil {
		t.Fatal(err)
	}
	everyFile, err := root.Files(func(_, _ string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	return readTree{root, found, everyFile}
}

func (tree readTree) named(texts, reads []string) bool {
	return tree.links.named(tree.root, tree.everyFile, texts, ".", reads, true)
}

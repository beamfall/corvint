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

const (
	previewCheck  = "swift:unmapped-source:Preview/Mac/:check=Preview/Mac/verify.sh"
	previewReadsA = `{"profile":"corvint-swift-unmapped-sources/0","directories":[
  {"directory":"Preview/Mac/","reads":["A"],"command":"Preview/Mac/verify.sh","reason":"The script copies A."}]}`
)

// unmappedFixture is a package where A depends on B, C is independent, and
// Preview/Mac holds a script's sources outside every target. One of them
// reads A without importing it, as sources compiled into one module do.
func unmappedFixture(t *testing.T, declaration string) string {
	t.Helper()
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"Package.swift": `
import PackageDescription
let package = Package(name: "App", targets: [
    .target(name: "A", dependencies: ["B"]),
    .target(name: "B"),
    .target(name: "C"),
    .target(name: "my-kit"),
    .testTarget(name: "ATests", dependencies: ["A"]),
    .testTarget(name: "BTests", dependencies: ["B"]),
    .testTarget(name: "CTests", dependencies: ["C"]),
])
`,
		"Sources/A/A.swift":           "import B\npublic let a = b\n",
		"Sources/B/B.swift":           "public let b = 1\n",
		"Sources/C/C.swift":           "public let c = 1\n",
		"Sources/my-kit/Kit.swift":    "public let kit = 1\n",
		"Tests/ATests/ATests.swift":   "import Testing\n@Test func a() {}\n",
		"Tests/BTests/BTests.swift":   "import Testing\n@Test func b() {}\n",
		"Tests/CTests/CTests.swift":   "import Testing\n@Test func c() {}\n",
		"Preview/Mac/App.swift":       "import SwiftUI\nimport A\nlet shown = a\n",
		"Preview/Mac/parts/Cut.swift": "let cut = a\n",
		"Preview/Mac/verify.sh":       "#!/bin/sh\n",
	})
	if declaration != "" {
		writeTree(t, root, map[string]string{UnmappedSourcesPath: declaration})
	}
	return root
}

// swiftEntries plans dirty and returns the selected Swift units, the Swift
// frontier entries that bear, and the plan.
func swiftEntries(t *testing.T, root string, dirty ...string) ([]string, []string, affected.Plan) {
	t.Helper()
	selected, plan := selectedSwift(t, root, dirty...)
	entries := []string{}
	for _, unknown := range plan.Unknown {
		if unknown.Reason == affected.UnknownLanguageFrontier && strings.HasPrefix(unknown.Detail, "swift:") {
			entries = append(entries, unknown.Detail)
		}
	}
	slices.Sort(entries)
	return selected, entries, plan
}

func assertEntries(t *testing.T, root, dirty string, want ...string) {
	t.Helper()
	_, got, _ := swiftEntries(t, root, dirty)
	if !slices.Equal(got, want) {
		t.Errorf("a change to %s bears %q, want %q", dirty, got, want)
	}
}

// SATS-V0-773: a declared directory bears only when the plan reaches a
// module it reads, and then names the project's check.
func TestDeclaredDirectoryBearsOnlyWhenItsReadsAreReached_SATSV0773(t *testing.T) {
	undeclared := unmappedFixture(t, "")
	declared := unmappedFixture(t, previewReadsA)
	cTests := []string{"swift:spm:./CTests"}

	selected, entries, _ := swiftEntries(t, undeclared, "Sources/C/C.swift")
	if !slices.Equal(selected, cTests) || !slices.Equal(entries, []string{FrontierUnmappedSource}) {
		t.Fatalf("undeclared: selected %q, entries %q", selected, entries)
	}
	selected, entries, plan := swiftEntries(t, declared, "Sources/C/C.swift")
	if !slices.Equal(selected, cTests) || len(entries) != 0 || len(plan.Unknown) != 0 {
		t.Errorf("a change outside the reads: selected %q, unknown %+v, want only %q", selected, plan.Unknown, cTests)
	}
	assertEntries(t, declared, "Sources/A/A.swift", previewCheck)
	selected, entries, _ = swiftEntries(t, declared, "Sources/B/B.swift")
	if !slices.Equal(selected, []string{"swift:spm:./ATests", "swift:spm:./BTests"}) || !slices.Equal(entries, []string{previewCheck}) {
		t.Errorf("a change behind the reads: selected %q, entries %q", selected, entries)
	}
	assertEntries(t, declared, "Sources/my-kit/Kit.swift")
	// The declaration steers which entries bear, and an unowned path keeps
	// every path-open entry, as the plugin-wide form would.
	assertEntries(t, declared, UnmappedSourcesPath, previewCheck)
	assertEntries(t, declared, "Package.swift", previewCheck)
	assertEntries(t, declared, "Preview/Mac/verify.sh", previewCheck)
	// A steering path is one no other rule covers: a plan with a Swift
	// change and the declaration bears the entry the Swift change alone
	// does not.
	if _, entries, _ := swiftEntries(t, declared, "Sources/C/C.swift", UnmappedSourcesPath); !slices.Equal(entries, []string{previewCheck}) {
		t.Errorf("a changed declaration bears %q", entries)
	}
	if !New().ResolutionInput(UnmappedSourcesPath) || New().ResolutionInput(".corvint/other.json") {
		t.Error("only the declaration is a resolution input below .corvint/")
	}
}

// SATS-V0-773: the declaration says what a directory reads, not who reads
// the directory, so a changed file inside keeps its own unknown.
func TestChangeInsideDeclaredDirectoryKeepsItsUnknown_SATSV0773(t *testing.T) {
	root := unmappedFixture(t, previewReadsA)
	for _, dirty := range []string{"Preview/Mac/App.swift", "Preview/Mac/parts/Cut.swift"} {
		_, entries, plan := swiftEntries(t, root, dirty)
		if !slices.Equal(entries, []string{previewCheck}) {
			t.Errorf("%s bears %q, want the check", dirty, entries)
		}
		if !slices.ContainsFunc(plan.Unknown, func(unknown affected.Unknown) bool {
			return unknown.Reason == affected.UnknownUnindexedSourcePath && unknown.Detail == dirty
		}) {
			t.Errorf("%s lost its unindexed-path unknown: %+v", dirty, plan.Unknown)
		}
	}
	units, frontier := unitsByID(t, New(), root)
	unit := units["swift:unmapped:Preview/Mac/"]
	if len(frontier) != 0 || len(unit.Sources)+len(unit.Tests) != 0 || !slices.Equal(unit.Imports, []string{"swift:spm:./A"}) {
		t.Errorf("unit = %+v, plugin frontier %q", unit, frontier)
	}
}

// SATS-V0-773: files no entry covers keep the plugin-wide entry. A
// version-specific manifest below a declared directory is one of them.
func TestUncoveredUnmappedSourceStaysPluginWide_SATSV0773(t *testing.T) {
	for _, extra := range []string{"Preview/Phone/App.swift", "Preview/MacOther.swift", "Preview/Mac/Package@swift-6.0.swift"} {
		root := unmappedFixture(t, previewReadsA)
		writeTree(t, root, map[string]string{extra: "let x = 1\n"})
		assertEntries(t, root, "Sources/C/C.swift", FrontierUnmappedSource)
		assertEntries(t, root, "Sources/A/A.swift", FrontierUnmappedSource, previewCheck)
	}
	root := unmappedFixture(t, `{"profile":"corvint-swift-unmapped-sources/0","directories":[
  {"directory":"Preview/Mac/","reads":["A"],"command":"mac","reason":"r"},
  {"directory":"Preview/Phone/","reads":["B","C"],"command":"phone","reason":"r"}]}`)
	writeTree(t, root, map[string]string{"Preview/Phone/App.swift": "let x = c\n"})
	assertEntries(t, root, "Sources/C/C.swift", "swift:unmapped-source:Preview/Phone/:check=phone")
	assertEntries(t, root, "Sources/A/A.swift", "swift:unmapped-source:Preview/Mac/:check=mac")
	assertEntries(t, root, "Sources/B/B.swift", "swift:unmapped-source:Preview/Mac/:check=mac", "swift:unmapped-source:Preview/Phone/:check=phone")
}

// SATS-V0-772: a module name two packages share reads both targets.
func TestSharedModuleNameReadsEveryTarget_SATSV0772(t *testing.T) {
	root := unmappedFixture(t, previewReadsA)
	writeTree(t, root, map[string]string{
		"Other/Package.swift":     "import PackageDescription\nlet package = Package(name: \"Other\", targets: [.target(name: \"A\")])\n",
		"Other/Sources/A/A.swift": "public let a = 2\n",
	})
	assertEntries(t, root, "Other/Sources/A/A.swift", previewCheck)
	assertEntries(t, root, "Sources/A/A.swift", previewCheck)
	assertEntries(t, root, "Sources/C/C.swift")
}

// SATS-V0-772: any defect refuses the whole declaration, keeps the
// plugin-wide entry and names the defect without the refused input.
func TestDefectiveDeclarationKeepsThePluginWideEntry_SATSV0772(t *testing.T) {
	entry := func(directory, reads, command, reason string) string {
		return `{"directory":"` + directory + `","reads":[` + reads + `],"command":"` + command + `","reason":"` + reason + `"}`
	}
	file := func(entries ...string) string {
		return `{"profile":"corvint-swift-unmapped-sources/0","directories":[` + strings.Join(entries, ",") + `]}`
	}
	good := entry("Preview/Mac/", `"A"`, "c", "r")
	long := strings.Repeat("x", 513)
	many := make([]string, 257)
	for index := range many {
		many[index] = good
	}
	for name, test := range map[string]struct{ declaration, defect string }{
		"not json":            {"nope", "malformed file"},
		"trailing data":       {file(good) + "{}", "malformed file"},
		"unknown member":      {`{"profile":"corvint-swift-unmapped-sources/0","extra":1,"directories":[` + good + `]}`, "malformed file"},
		"unknown entry field": {file(strings.Replace(good, `"command"`, `"check":"x","command"`, 1)), "malformed file"},
		"duplicate member":    {file(strings.Replace(good, `"command"`, `"reads":["A"],"command"`, 1)), "malformed file"},
		"oversized":           {file(good) + strings.Repeat(" ", 64<<10), "unreadable file"},
		"profile":             {strings.Replace(file(good), "sources/0", "sources/1", 1), "unknown profile"},
		"no entry":            {file(), "entry count"},
		"too many entries":    {file(many...), "entry count"},
		"no trailing slash":   {file(entry("Preview/Mac", `"A"`, "c", "r")), "directories[0]: invalid directory"},
		"root":                {file(entry("/", `"A"`, "c", "r")), "directories[0]: invalid directory"},
		"dot":                 {file(entry("./", `"A"`, "c", "r")), "directories[0]: invalid directory"},
		"parent":              {file(entry("../Preview/", `"A"`, "c", "r")), "directories[0]: invalid directory"},
		"corvint":             {file(entry(".corvint/x/", `"A"`, "c", "r")), "directories[0]: invalid directory"},
		"control character":   {file(entry(`Preview/Mac\u0007/`, `"A"`, "c", "r")), "directories[0]: invalid directory"},
		"nested":              {file(entry("Preview/", `"A"`, "c", "r"), good), "directories[1]: unsorted or nested directory"},
		"repeated":            {file(good, good), "directories[1]: unsorted or nested directory"},
		"unsorted":            {file(good, entry("Other/", `"A"`, "c", "r")), "directories[1]: unsorted or nested directory"},
		"no command":          {file(entry("Preview/Mac/", `"A"`, " ", "r")), "directories[0]: invalid command or reason"},
		"no reason":           {file(entry("Preview/Mac/", `"A"`, "c", "")), "directories[0]: invalid command or reason"},
		"command newline":     {file(entry("Preview/Mac/", `"A"`, `c\nd`, "r")), "directories[0]: invalid command or reason"},
		"command backquote":   {file(entry("Preview/Mac/", `"A"`, "`c`", "r")), "directories[0]: invalid command or reason"},
		"command length":      {file(entry("Preview/Mac/", `"A"`, long, "r")), "directories[0]: invalid command or reason"},
		"no module":           {file(entry("Preview/Mac/", ``, "c", "r")), "directories[0]: no module"},
		"unsorted modules":    {file(entry("Preview/Mac/", `"C","A"`, "c", "r")), "directories[0]: unsorted or empty module name"},
		"empty module":        {file(entry("Preview/Mac/", `""`, "c", "r")), "directories[0]: unsorted or empty module name"},
		"unknown module":      {file(entry("Preview/Mac/", `"A","Gone"`, "c", "r")), "directories[0]: unknown module"},
		"covers nothing":      {file(entry("Gone/", `"A"`, "c", "r"), good), "directories[0]: covers no unmapped file"},
		"covers a target":     {file(good, entry("Sources/", `"A"`, "c", "r")), "directories[1]: covers no unmapped file"},
		"undeclared import":   {file(entry("Preview/Mac/", `"C"`, "c", "r")), "directories[0]: undeclared import"},
	} {
		t.Run(name, func(t *testing.T) {
			root := unmappedFixture(t, test.declaration)
			units, frontier := unitsByID(t, New(), root)
			want := []string{FrontierUnmappedDeclaration + ":" + test.defect, FrontierUnmappedSource}
			if !slices.Equal(frontier, want) {
				t.Errorf("plugin frontier = %q, want %q", frontier, want)
			}
			for id := range units {
				if strings.HasPrefix(id, "swift:unmapped:") {
					t.Errorf("a refused declaration kept unit %s", id)
				}
			}
			assertEntries(t, root, "Sources/C/C.swift", want...)
		})
	}
}

// SATS-V0-772: every import form that names a repository module is held
// against the declaration; an external module is not.
func TestUndeclaredImportFormsRefuse_SATSV0772(t *testing.T) {
	for source, refused := range map[string]bool{
		"import Foundation\nimport A\n":                  false,
		"let note = \"see import C\"\n":                  false,
		"import C\n":                                     true,
		"import B\n":                                     true, // A depends on B, and the entry must still say so.
		"@testable import C\n":                           true,
		"import struct C.Thing\n":                        true,
		"import A; import C\n":                           true,
		"/* shared */ import C\n":                        true,
		"#if DEBUG\nimport C\n#endif\n":                  true,
		"import my_kit\n":                                true,
		"let quote = /\"/\nimport C\nlet other = \"\"\n": true,
	} {
		root := unmappedFixture(t, previewReadsA)
		writeTree(t, root, map[string]string{"Preview/Mac/Extra.swift": source})
		want := []string{}
		if refused {
			want = []string{FrontierUnmappedDeclaration + ":directories[0]: undeclared import", FrontierUnmappedSource}
		}
		if _, frontier := unitsByID(t, New(), root); !slices.Equal(frontier, want) {
			t.Errorf("%q: plugin frontier = %q, want %q", source, frontier, want)
		}
	}
}

// SATS-V0-772: an import the check cannot read whole refuses the declaration,
// so no spelling hides a module, and text that is no import does not.
func TestEveryImportSpellingIsReadOrRefused_SATSV0772(t *testing.T) {
	const undeclared, unreadable = "undeclared import", "unreadable import"
	for source, defect := range map[string]string{
		"import `C`\n":                                       undeclared,
		"import struct `C`.Thing\n":                          undeclared,
		"import `my_kit`\n":                                  undeclared,
		"import `my-kit`\n":                                  undeclared,
		"import actor C.Worker\n":                            undeclared,
		"import macro C.Stringify\n":                         undeclared,
		"import C.Sub\n":                                     undeclared,
		"import C // why\n":                                  undeclared,
		"import C /* why */\n":                               undeclared,
		"import A\rimport C\r":                               undeclared,
		"@_spi(X) @preconcurrency public import C\n":         undeclared,
		"/*\n*/ import C\n":                                  undeclared,
		"let quote = /\"/\n/* x */ import C\nlet o = \"\"\n": undeclared,
		"import /* x */ C\n":                                 unreadable,
		"import\nC\n":                                        unreadable,
		"import\vC\n":                                        unreadable,
		"import /*\n*/ C\n":                                  unreadable,
		"import C /**/ .Sub\n":                               undeclared,
		"import distributed C.Thing\n":                       unreadable,
		"import A import C\n":                                unreadable,
		"let a = 1 /*\n*/ import C\n":                        undeclared,
		"@_spi(\nX) import C\n":                              unreadable,
		"import func C.+\n":                                  unreadable,
		"import Foundation // import C\n":                    "",
		"import struct Foundation.URL\n":                     "",
		"import Foundation.NSURL /* why */\n":                "",
		"// import C\n":                                      "",
		"let note = \"import C\"\n":                          "",
		"let mode = Mode.import\nlet importC = `import`\n":   "",
		"#if canImport(C)\n#endif\n":                         "",
		"use(import: 1)\n":                                   "",
	} {
		root := unmappedFixture(t, previewReadsA)
		writeTree(t, root, map[string]string{"Preview/Mac/Extra.swift": source})
		want := []string{}
		if defect != "" {
			want = []string{FrontierUnmappedDeclaration + ":directories[0]: " + defect, FrontierUnmappedSource}
		}
		if _, frontier := unitsByID(t, New(), root); !slices.Equal(frontier, want) {
			t.Errorf("%q: plugin frontier = %q, want %q", source, frontier, want)
		}
	}
}

// NGI-V0-980: the shared import reader takes a quoted name and every kind.
func TestImportedModulesReadQuotedNamesAndEveryKind_SATSV0772(t *testing.T) {
	var got []string
	for _, imported := range ImportedModules("import `Kit`\nimport actor Work.Worker\nimport macro Mac.M\nimport Café\nimport actor\n") {
		got = append(got, imported.Module)
	}
	if want := []string{"Kit", "Work", "Mac", "Café", "actor"}; !slices.Equal(got, want) {
		t.Errorf("modules %q, want %q", got, want)
	}
	if name := moduleIdentifier("3d-kit"); name != moduleIdentifier("_3d_kit") || name == moduleIdentifier("d_kit") {
		t.Errorf("a target name that is no identifier folds to %q", name)
	}
}

// SATS-V0-772: a covered file the plugin cannot read refuses the
// declaration, and a repository without unmapped files raises nothing.
func TestUnreadableAndIdleDeclarations_SATSV0772(t *testing.T) {
	root := unmappedFixture(t, previewReadsA)
	big := make([]byte, affected.MaxSourceBytes+1)
	if err := os.WriteFile(filepath.Join(root, "Preview/Mac/Big.swift"), big, 0o644); err != nil {
		t.Fatal(err)
	}
	_, frontier := unitsByID(t, New(), root)
	if want := []string{FrontierUnmappedDeclaration + ":directories[0]: unreadable source", FrontierUnmappedSource}; !slices.Equal(frontier, want) {
		t.Errorf("unreadable source: plugin frontier = %q, want %q", frontier, want)
	}
	linked := unmappedFixture(t, previewReadsA)
	outside := filepath.Join(t.TempDir(), "elsewhere")
	if err := os.Rename(filepath.Join(linked, ".corvint"), outside); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(linked, ".corvint")); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}
	if _, frontier := unitsByID(t, New(), linked); !slices.Equal(frontier, []string{FrontierUnmappedDeclaration + ":unreadable file", FrontierUnmappedSource}) {
		t.Errorf("a declaration behind a linked directory: plugin frontier = %q", frontier)
	}
	idle := unmappedFixture(t, "not even json")
	if err := os.RemoveAll(filepath.Join(idle, "Preview")); err != nil {
		t.Fatal(err)
	}
	if _, frontier := unitsByID(t, New(), idle); len(frontier) != 0 {
		t.Errorf("no unmapped file: plugin frontier = %q, want none", frontier)
	}
}

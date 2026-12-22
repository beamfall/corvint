// SPDX-License-Identifier: Apache-2.0
package sessiontest

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/swift"
)

// swiftTargetSession plans dirty through the Swift plugin and builds the
// session manifest with the declared full command and, when targets is
// non-nil, the swiftTargets selector.
func swiftTargetSession(t *testing.T, root string, targets *SwiftTargets, profile string, dirty ...string) (Manifest, Declared) {
	t.Helper()
	graph, err := affected.Build(context.Background(), root, swift.New())
	if err != nil {
		t.Fatal(err)
	}
	plan := affected.Select(graph, dirty)
	declared := Declared{GoEnv: []string{}, GoFlags: []string{}, SwiftTargets: targets,
		Languages: []LanguageCommand{{Language: "swift", Argv: []string{"make", "test"}}}}
	input := Input{ShardCount: 1, RunnerProfile: profile, GraphDigest: graph.Digest(), Declared: declared, GoSelection: "NOTHING no Go change"}
	for _, selected := range plan.Selected {
		input.Selected = append(input.Selected, selected.UnitID)
	}
	for _, unknown := range plan.Unknown {
		input.Unknown = append(input.Unknown, Unknown{Reason: unknown.Reason, Detail: unknown.Detail})
	}
	manifest, err := Build(input)
	if err != nil {
		t.Fatal(err)
	}
	return manifest, declared
}

// SATS-V0-762, SATS-V0-763, STR-V0-8708: in a package where B depends on A
// and C stands alone, a change to A runs ATests and BTests through one
// filtered `swift test`, never CTests; a nested package gets its own
// --package-path; a Package.swift change, the ci profile, an Xcode target or
// an absent selector runs the declared full command.
func TestSwiftTargetSelection_SATSV0763(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		"Package.swift": `import PackageDescription
let package = Package(name: "Fixture", targets: [
    .target(name: "A"), .target(name: "B", dependencies: ["A"]), .target(name: "C"),
    .testTarget(name: "ATests", dependencies: ["A"]),
    .testTarget(name: "BTests", dependencies: ["B"]),
    .testTarget(name: "CTests", dependencies: ["C"]),
])
`,
		"Sources/A/A.swift":           "public let a = 1\n",
		"Sources/B/B.swift":           "import A\npublic let b = a\n",
		"Sources/C/C.swift":           "public let c = 3\n",
		"Tests/ATests/ATests.swift":   "import XCTest\n@testable import A\nfinal class ATests: XCTestCase { func testA() {} }\n",
		"Tests/BTests/BTests.swift":   "import Testing\n@testable import B\n@Test func b() {}\n",
		"Tests/CTests/CTests.swift":   "import XCTest\n@testable import C\nfinal class CTests: XCTestCase { func testC() {} }\n",
		"Nested/Package.swift":        "import PackageDescription\nlet package = Package(name: \"Nested\", targets: [.target(name: \"N\"), .testTarget(name: \"NTests\", dependencies: [\"N\"])])\n",
		"Nested/Sources/N/N.swift":    "public let n = 1\n",
		"Nested/Tests/NTests/N.swift": "import XCTest\n@testable import N\nfinal class NTests: XCTestCase { func testN() {} }\n",
	} {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	selector := &SwiftTargets{Argv: []string{"env", "SWIFT_MODULE_CACHE_PATH=/tmp/c", "swift", "test"}}
	argvs := func(m Manifest, declared Declared) [][]string {
		var out [][]string
		for _, planned := range Invocations(m, declared, 0, root, "") {
			out = append(out, planned.Argv)
		}
		return out
	}

	m, declared := swiftTargetSession(t, root, selector, ProfileLocal, "Sources/A/A.swift", "Nested/Sources/N/N.swift")
	want := [][]string{
		{"env", "SWIFT_MODULE_CACHE_PATH=/tmp/c", "swift", "test", "--filter", `^(ATests|BTests)\.`},
		{"env", "SWIFT_MODULE_CACHE_PATH=/tmp/c", "swift", "test", "--package-path", "Nested", "--filter", `^(NTests)\.`},
	}
	if got := argvs(m, declared); m.Scope != ScopeNarrowed || !slices.EqualFunc(got, want, slices.Equal) {
		t.Fatalf("change to A: scope %s argv %q, want %q", m.Scope, got, want)
	}

	full := []string{"make", "test"}
	for _, tc := range []struct {
		name    string
		targets *SwiftTargets
		profile string
		dirty   string
	}{
		{"manifest change", selector, ProfileLocal, "Package.swift"},
		{"ci profile", selector, ProfileCI, "Sources/A/A.swift"},
		{"no selector", nil, ProfileLocal, "Sources/A/A.swift"},
	} {
		m, declared := swiftTargetSession(t, root, tc.targets, tc.profile, tc.dirty)
		got := argvs(m, declared)
		if tc.profile == ProfileCI {
			if slices.ContainsFunc(m.Units, func(u Unit) bool { return u.Unit != "declared:swift" }) {
				t.Fatalf("%s: units %+v", tc.name, m.Units)
			}
			continue
		}
		if !slices.ContainsFunc(got, func(argv []string) bool { return slices.Equal(argv, full) }) ||
			slices.ContainsFunc(got, func(argv []string) bool { return slices.Contains(argv, "--filter") }) {
			t.Fatalf("%s: scope %s argv %q, want the full command %q and no filter", tc.name, m.Scope, got, full)
		}
	}
}

// STR-V0-8708: an Xcode unit among the selection, or a target that is not a
// plain identifier (or starts with a digit, which SwiftPM renames), sends swift
// to its full command.
func TestSwiftTargetPlacementFallsBackToFullCommand_STRV08708(t *testing.T) {
	for _, selected := range [][]string{
		{"swift:spm:./ATests", "swift:xcode:App.xcodeproj/App/AppTests"},
		{"swift:spm:./My-Tests"},
		{"swift:spm:./1Tests"},
	} {
		m := Manifest{}
		languages := map[string]bool{}
		m.placeSwiftTargets(selected, nil, languages)
		if !languages["swift"] || len(m.Units) != 0 {
			t.Fatalf("%q: languages %v units %+v", selected, languages, m.Units)
		}
	}
	if err := swiftTargetsDeclaration(SwiftTargets{Argv: []string{"swift", "test"}}, BuiltInDeclared()); err == nil {
		t.Fatal("swiftTargets without a swift full command was admitted")
	}
}

// STR-V0-8708: the declaration file carries the swiftTargets member, and
// refuses it without a swift full command or with an empty argv.
func TestSwiftTargetsDeclarationMember_STRV08708(t *testing.T) {
	declared := ParseCommands([]byte(`{"profile": "corvint-test-commands/0", "languages": {"swift": ["make", "test"]}, "swiftTargets": {"argv": ["swift", "test"]}}`))
	if declared.Unreadable != "" || declared.SwiftTargets == nil || !slices.Equal(declared.SwiftTargets.Argv, []string{"swift", "test"}) {
		t.Fatalf("declared %+v", declared)
	}
	for _, raw := range []string{
		`{"profile": "corvint-test-commands/0", "swiftTargets": {"argv": ["swift", "test"]}}`,
		`{"profile": "corvint-test-commands/0", "languages": {"swift": ["make", "test"]}, "swiftTargets": {"argv": []}}`,
		`{"profile": "corvint-test-commands/0", "languages": {"swift": ["make", "test"]}, "swiftTargets": {"argv": ["swift test"]}}`,
	} {
		if declared := ParseCommands([]byte(raw)); declared.Unreadable == "" {
			t.Fatalf("admitted %s", raw)
		}
	}
}

// STR-V0-8709: a selected target of a package that runs whole places the
// package's unfiltered unit once, beside the filtered targets of other
// packages.
func TestSwiftWholePackage_STRV08709(t *testing.T) {
	m := Manifest{}
	languages := map[string]bool{}
	m.placeSwiftTargets([]string{"swift:spm:./ATests", "swift:spm:./BTests", "swift:spm:Nested/NTests"},
		map[string][]string{".": {"swift:unresolved-process-launch"}}, languages)
	if languages["swift"] || len(m.Units) != 2 || m.Units[0].Unit != SwiftPackageUnitPrefix+"." ||
		!strings.Contains(m.Units[0].Reason, "swift:unresolved-process-launch") {
		t.Fatalf("languages %v units %+v", languages, m.Units)
	}
	declared := Declared{GoEnv: []string{}, GoFlags: []string{}, SwiftTargets: &SwiftTargets{Argv: []string{"swift", "test"}}}
	var got [][]string
	for _, planned := range Invocations(m, declared, 0, t.TempDir(), "") {
		got = append(got, planned.Argv)
	}
	want := [][]string{{"swift", "test"}, {"swift", "test", "--package-path", "Nested", "--filter", `^(NTests)\.`}}
	if !slices.EqualFunc(got, want, slices.Equal) {
		t.Fatalf("argv %q, want %q", got, want)
	}
}

func TestSwiftTargetEffectTier(t *testing.T) {
	targets := &SwiftTargets{Argv: []string{"swift", "test"}}
	for _, tc := range []struct {
		name    string
		targets *SwiftTargets
		units   []string
		whole   map[string][]string
		tier    string
	}{
		{"filtered target", targets, []string{"swift:spm:./KitTests"}, nil, "file"},
		{"no selector", nil, []string{"swift:spm:./KitTests"}, nil, "full"},
		{"whole package", targets, []string{"swift:spm:./KitTests"}, map[string][]string{".": {"manifest changed"}}, "full"},
		{"mixed frameworks", targets, []string{"swift:spm:./KitTests", "swift:xcode:Other"}, nil, "full"},
	} {
		input := Input{GoSelection: "NOTHING no Go change", RunnerProfile: ProfileLocal,
			Declared: Declared{SwiftTargets: tc.targets}, Selected: tc.units, SwiftWholePackages: tc.whole}
		if got := input.SelectionVerdict().Runners; !slices.Equal(got, []RunnerVerdict{{Runner: "swift", Tier: tc.tier}}) {
			t.Errorf("%s: tiers %+v, want %s", tc.name, got, tc.tier)
		}
	}
}

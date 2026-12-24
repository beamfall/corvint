// SPDX-License-Identifier: Apache-2.0
package swift

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

const (
	generateEntry = FrontierDynamicTestDiscovery + ":CoreTests:Generate"
	otherTests    = "swift:xcode:App.xcodeproj/OtherTests"
	coreTests     = "swift:xcode:App.xcodeproj/CoreTests"
	// provenPhase declares every input and output, so with the sandbox on
	// Xcode refuses it any other repository file.
	provenPhase = `inputPaths = ("$(SRCROOT)/Config/list.json", Core.swift, ); outputPaths = ("$(DERIVED_FILE_DIR)/Generated.swift", );`
	sandboxOn   = `ENABLE_USER_SCRIPT_SANDBOXING = YES;`
)

// phaseProject is an Xcode project whose CoreTests runs the script phase
// "Generate". Other and OtherTests are unrelated to it.
type phaseProject struct {
	phase          string // the phase's fields besides isa and name
	script         string // its shellScript, quoted; empty is a plain command
	target, app    string // build settings of CoreTests and of the project
	debug          string // the project's Debug settings, when they differ from app
	config         string // extra fields of the target's configurations
	project        string // extra fields of the PBXProject
	owner          string // the target the phase belongs to, CoreTests by default
	directory      string // where the project stands, the root by default
	files          map[string]string
	phases, extra  string // further phase ids of the owner, and further objects
	name           string // the phase's name field, `name = Generate;` by default
	shell          string // the phase's shellPath, /bin/sh by default
	testDependency string
}

func (project phaseProject) write(t *testing.T) string {
	t.Helper()
	fallback := func(value, otherwise string) string {
		if value == "" {
			return otherwise
		}
		return value
	}
	phases := map[string]string{fallback(project.owner, "CoreTests"): "#60, " + project.phases}
	pbx := strings.NewReplacer(
		"@PHASE", project.phase,
		"@NAME", fallback(project.name, "name = Generate;"),
		"@SCRIPT", fallback(project.script, `"generate"`),
		"@SHELL", fallback(project.shell, "/bin/sh"),
		"@TARGET", project.target,
		"@APP", project.app,
		"@DEBUG", fallback(project.debug, project.app),
		"@CONFIG", project.config,
		"@PROJECT", project.project,
		"@CORETESTS", phases["CoreTests"],
		"@CORE", phases["Core"],
		"@OTHER", phases["Other"],
		"@EXTRA", project.extra,
		"@DEPENDENCY", project.testDependency,
	).Replace(`
#01 = { isa = PBXProject; @PROJECT buildConfigurationList = #70; mainGroup = #02; };
#02 = { isa = PBXGroup; children = (#10, #11, #12, #13, ); sourceTree = "<group>"; };
#10 = { isa = PBXFileReference; path = Core.swift; sourceTree = "<group>"; };
#11 = { isa = PBXFileReference; path = CoreTests.swift; sourceTree = "<group>"; };
#12 = { isa = PBXFileReference; path = Other.swift; sourceTree = "<group>"; };
#13 = { isa = PBXFileReference; path = OtherTests.swift; sourceTree = "<group>"; };
#20 = { isa = PBXBuildFile; fileRef = #10; };
#21 = { isa = PBXBuildFile; fileRef = #11; };
#22 = { isa = PBXBuildFile; fileRef = #12; };
#23 = { isa = PBXBuildFile; fileRef = #13; };
#30 = { isa = PBXSourcesBuildPhase; files = (#20, ); };
#31 = { isa = PBXSourcesBuildPhase; files = (#21, ); };
#32 = { isa = PBXSourcesBuildPhase; files = (#22, ); };
#33 = { isa = PBXSourcesBuildPhase; files = (#23, ); };
#40 = { isa = PBXNativeTarget; buildConfigurationList = #71; buildPhases = (#30, @CORE); dependencies = (); name = Core; productType = "com.apple.product-type.framework"; };
#41 = { isa = PBXNativeTarget; buildConfigurationList = #71; buildPhases = (@CORETESTS #31, ); dependencies = (#50, @DEPENDENCY); name = CoreTests; productType = "com.apple.product-type.bundle.unit-test"; };
#42 = { isa = PBXNativeTarget; buildPhases = (#32, @OTHER); dependencies = (); name = Other; productType = "com.apple.product-type.framework"; };
#43 = { isa = PBXNativeTarget; buildPhases = (#33, ); dependencies = (#51, ); name = OtherTests; productType = "com.apple.product-type.bundle.unit-test"; };
#50 = { isa = PBXTargetDependency; target = #40; };
#51 = { isa = PBXTargetDependency; target = #42; };
#60 = { isa = PBXShellScriptBuildPhase; @PHASE @NAME shellPath = @SHELL; shellScript = @SCRIPT; };
#70 = { isa = XCConfigurationList; buildConfigurations = (#72, #73, ); };
#71 = { isa = XCConfigurationList; buildConfigurations = (#74, #75, ); };
#72 = { isa = XCBuildConfiguration; buildSettings = { @DEBUG }; name = Debug; };
#73 = { isa = XCBuildConfiguration; buildSettings = { @APP }; name = Release; };
#74 = { isa = XCBuildConfiguration; @CONFIG buildSettings = { PRODUCT_NAME = "$(TARGET_NAME)"; @TARGET }; name = Debug; };
#75 = { isa = XCBuildConfiguration; @CONFIG buildSettings = { PRODUCT_NAME = "$(TARGET_NAME)"; @TARGET }; name = Release; };
@EXTRA
`)
	root := t.TempDir()
	files := map[string]string{
		"App.xcodeproj/project.pbxproj": strings.ReplaceAll(pbx, "#", xcodeID),
		"Core.swift":                    "public let core = 1\n",
		"CoreTests.swift":               "import XCTest\nfinal class CoreTests: XCTestCase { func testCore() {} }\n",
		"Other.swift":                   "public let other = 1\n",
		"OtherTests.swift":              "import XCTest\nfinal class OtherTests: XCTestCase { func testOther() {} }\n",
		"Config/list.json":              "{}\n",
		"Config/inputs.xcfilelist":      "# inputs\n\n$(SRCROOT)/Config/list.json\n",
		"Config/outputs.xcfilelist":     "$(DERIVED_FILE_DIR)/Generated.swift\n",
	}
	for name, body := range project.files {
		files[name] = body
	}
	if project.directory != "" {
		moved := make(map[string]string, len(files))
		for name, body := range files {
			if name != RunScriptPhasesPath {
				name = project.directory + "/" + name
			}
			moved[name] = body
		}
		files = moved
	}
	writeTree(t, root, files)
	return root
}

// discoveryEntries returns the dynamic-test-discovery entries plan bears.
func discoveryEntries(plan affected.Plan) []string {
	entries := []string{}
	for _, detail := range unknownsOf(plan, affected.UnknownLanguageFrontier) {
		if strings.HasPrefix(detail, FrontierDynamicTestDiscovery) {
			entries = append(entries, detail)
		}
	}
	slices.Sort(entries)
	return entries
}

// bearsExactly plans a change to dirty and requires want, and nothing else,
// as its dynamic-test-discovery entries.
func bearsExactly(t *testing.T, root, dirty string, want ...string) []string {
	t.Helper()
	selected, plan := selectedSwift(t, root, dirty)
	if got := discoveryEntries(plan); !slices.Equal(got, append([]string{}, want...)) {
		t.Errorf("changing %s: entries %q, want %q", dirty, got, want)
	}
	return selected
}

// SATS-V0-774: the entry names the target and the phase that raised it, so a
// reader knows which build phase to look at.
func TestRunScriptPhaseEntryNamesItsTargetAndPhase_SATSV0774(t *testing.T) {
	legacy := "#45 = { isa = PBXLegacyTarget; buildPhases = (); buildToolPath = /usr/bin/make; dependencies = (); name = Tool; };\n" +
		"#52 = { isa = PBXTargetDependency; target = #45; };"
	for name, test := range map[string]struct {
		project phaseProject
		want    []string
	}{
		"test target":       {phaseProject{}, []string{generateEntry}},
		"dependency target": {phaseProject{owner: "Core"}, []string{FrontierDynamicTestDiscovery + ":Core:Generate"}},
		"unnamed phase":     {phaseProject{name: " "}, []string{FrontierDynamicTestDiscovery + ":CoreTests:Run Script"}},
		"a name in the script is no phase name": {phaseProject{name: " ", script: `"name = Wrong;"`},
			[]string{FrontierDynamicTestDiscovery + ":CoreTests:Run Script"}},
		"separators in the name": {phaseProject{name: "name = \"+Gen: a/b `c`\\n\";"},
			[]string{FrontierDynamicTestDiscovery + ":CoreTests:_Gen_ a_b _c__"}},
		"two phases": {phaseProject{phases: "#61, ", extra: `#61 = { isa = PBXShellScriptBuildPhase; name = Stamp; shellScript = stamp; };`},
			[]string{generateEntry, FrontierDynamicTestDiscovery + ":CoreTests:Stamp"}},
		"legacy target": {phaseProject{testDependency: "#52, ", extra: legacy},
			[]string{generateEntry, FrontierDynamicTestDiscovery + ":Tool:external build tool"}},
	} {
		t.Run(name, func(t *testing.T) { bearsExactly(t, test.project.write(t), "Other.swift", test.want...) })
	}
}

// SATS-V0-774: a phase whose inputs are not all known keeps the whole Swift
// suite, even for a change its target cannot reach.
func TestUnprovenRunScriptPhaseKeepsTheWholeSuite_SATSV0774(t *testing.T) {
	outputs := `outputPaths = ("$(DERIVED_FILE_DIR)/Generated.swift", );`
	input := func(value string) string { return `inputPaths = (` + value + `, ); ` + outputs }
	for name, project := range map[string]phaseProject{
		"no inputs":                   {app: sandboxOn, phase: outputs},
		"empty inputs":                {app: sandboxOn, phase: `inputPaths = ( ); ` + outputs},
		"no outputs":                  {app: sandboxOn, phase: `inputPaths = (Core.swift, );`},
		"output in the repository":    {app: sandboxOn, phase: `inputPaths = (Core.swift, ); outputPaths = ("$(SRCROOT)/Other.swift", );`},
		"output by a relative path":   {app: sandboxOn, phase: `inputPaths = (Core.swift, ); outputPaths = (Other.swift, );`},
		"output that climbs":          {app: sandboxOn, phase: `inputPaths = (Core.swift, ); outputPaths = ("$(DERIVED_FILE_DIR)/../../x", );`},
		"always out of date":          {app: sandboxOn, phase: `alwaysOutOfDate = 1; ` + provenPhase},
		"dependency file":             {app: sandboxOn, phase: `dependencyFile = "$(DERIVED_FILE_DIR)/x.d"; ` + provenPhase},
		"unknown build variable":      {app: sandboxOn, phase: input(`"$(BUILT_PRODUCTS_DIR)/Core"`)},
		"variable inside the path":    {app: sandboxOn, phase: input(`"$(SRCROOT)/$(NAME)/list.json"`)},
		"variable with an operator":   {app: sandboxOn, phase: input(`"$(SRCROOT:standardizepath)/Core.swift"`)},
		"absolute input":              {app: sandboxOn, phase: input(`"/etc/hosts"`)},
		"input outside the project":   {app: sandboxOn, phase: input(`"$(SRCROOT)/../x"`)},
		"missing input":               {app: sandboxOn, phase: input(`"$(SRCROOT)/Config/none.json"`)},
		"directory input":             {app: sandboxOn, phase: input(`"$(SRCROOT)/Config"`)},
		"input by another case":       {app: sandboxOn, phase: input(`"$(SRCROOT)/config/list.json"`)},
		"one of two inputs unknown":   {app: sandboxOn, phase: input(`Core.swift, "$(NAME)"`)},
		"missing input list":          {app: sandboxOn, phase: `inputFileListPaths = ("$(SRCROOT)/Config/none.xcfilelist", ); ` + outputs},
		"unknown entry in the list":   {app: sandboxOn, phase: `inputFileListPaths = ("$(SRCROOT)/Config/inputs.xcfilelist", ); ` + outputs, files: map[string]string{"Config/inputs.xcfilelist": "Core.swift\n$(NAME)/x\n"}},
		"empty output list":           {app: sandboxOn, phase: `inputPaths = (Core.swift, ); outputFileListPaths = ("$(SRCROOT)/Config/outputs.xcfilelist", );`, files: map[string]string{"Config/outputs.xcfilelist": "# none\n"}},
		"sandbox not set":             {phase: provenPhase},
		"sandbox off":                 {app: `ENABLE_USER_SCRIPT_SANDBOXING = NO;`, phase: provenPhase},
		"sandbox off in the target":   {app: sandboxOn, target: `ENABLE_USER_SCRIPT_SANDBOXING = NO;`, phase: provenPhase},
		"sandbox inherited by name":   {app: sandboxOn, target: `ENABLE_USER_SCRIPT_SANDBOXING = "$(inherited)";`, phase: provenPhase},
		"sandbox off in one build":    {app: sandboxOn, debug: `ENABLE_USER_SCRIPT_SANDBOXING = NO;`, phase: provenPhase},
		"conditional sandbox":         {app: sandboxOn, target: `"ENABLE_USER_SCRIPT_SANDBOXING[sdk=macosx*]" = NO;`, phase: provenPhase},
		"configuration file":          {app: sandboxOn, config: `baseConfigurationReference = #10;`, phase: provenPhase},
		"redirected source root":      {app: sandboxOn, target: `SRCROOT = "/tmp";`, phase: provenPhase},
		"redirected derived files":    {app: sandboxOn + ` DERIVED_FILE_DIR = "$(SRCROOT)/Generated";`, phase: provenPhase},
		"project directory path":      {app: sandboxOn, project: `projectDirPath = Sub;`, phase: provenPhase},
		"project below the root":      {app: sandboxOn, phase: provenPhase, directory: "Sub"},
		"undeclared program":          {app: sandboxOn, phase: provenPhase, script: `"$SRCROOT/bin/tool Core.swift"`, files: map[string]string{"bin/tool": "\x00"}},
		"program after cd":            {app: sandboxOn, phase: provenPhase, script: `"cd bin && ./tool"`, files: map[string]string{"bin/tool": "\x00"}},
		"hidden file":                 {app: sandboxOn, phase: provenPhase, script: `"test -e .flag"`, files: map[string]string{"bin/.flag": ""}},
		"name with a blank":           {app: sandboxOn, phase: provenPhase, script: `"'$SRCROOT/bin/my tool'"`, files: map[string]string{"bin/my tool": "\x00"}},
		"undeclared directory":        {app: sandboxOn, phase: provenPhase, script: `"$SRCROOT/bin/$NAME"`, files: map[string]string{"bin/tool": "\x00"}},
		"program named by an input":   {app: sandboxOn, phase: provenPhase, files: map[string]string{"Config/list.json": "[\"bin/tool\"]", "bin/tool": "\x00"}},
		"shell in the repository":     {app: sandboxOn, phase: provenPhase, shell: `"$(SRCROOT)/bin/sh"`},
		"phase text this cannot read": {app: sandboxOn, phase: `inputPaths = (Core.swift, ; ); ` + provenPhase},
		"repeated field":              {app: sandboxOn, phase: `inputPaths = ("$(NAME)", ); ` + provenPhase},
	} {
		t.Run(name, func(t *testing.T) {
			root, other := project.write(t), "Other.swift"
			if project.directory != "" {
				other = project.directory + "/" + other
			}
			bearsExactly(t, root, other, generateEntry)
		})
	}
}

// SATS-V0-774: a symlink is no file of the tree, so it proves no input.
func TestRunScriptPhaseInputBehindASymlinkIsUnproven_SATSV0774(t *testing.T) {
	root := phaseProject{app: sandboxOn, phase: `inputPaths = (Linked.json, ); outputPaths = ("$(DERIVED_FILE_DIR)/x", );`}.write(t)
	if err := os.Symlink("Config/list.json", filepath.Join(root, "Linked.json")); err != nil {
		t.Skip(err)
	}
	bearsExactly(t, root, "Other.swift", generateEntry)
}

// SATS-V0-775: a phase whose every input the project file declares, and that
// Xcode's sandbox holds to them, bears only when a change touches an input.
func TestProvenRunScriptPhaseBearsOnlyOnItsInputs_SATSV0775(t *testing.T) {
	list := `inputFileListPaths = ("$(PROJECT_DIR)/Config/inputs.xcfilelist", ); outputFileListPaths = ("$SRCROOT/Config/outputs.xcfilelist", );`
	for name, test := range map[string]struct {
		project phaseProject
		entry   string
		inputs  []string
	}{
		"in the project":      {phaseProject{app: sandboxOn, phase: provenPhase}, generateEntry, []string{"Config/list.json", "Core.swift"}},
		"in the target":       {phaseProject{target: sandboxOn, phase: provenPhase}, generateEntry, []string{"Config/list.json", "Core.swift"}},
		"target over project": {phaseProject{app: `ENABLE_USER_SCRIPT_SANDBOXING = NO;`, target: sandboxOn, phase: provenPhase}, generateEntry, []string{"Core.swift"}},
		"never out of date":   {phaseProject{app: sandboxOn, phase: `alwaysOutOfDate = 0; ` + provenPhase}, generateEntry, []string{"Core.swift"}},
		"file lists": {phaseProject{app: sandboxOn, phase: list}, generateEntry,
			[]string{"Config/list.json", "Config/inputs.xcfilelist", "Config/outputs.xcfilelist"}},
		"dependency target": {phaseProject{owner: "Core", app: sandboxOn, phase: provenPhase}, FrontierDynamicTestDiscovery + ":Core:Generate", []string{"Config/list.json"}},
	} {
		t.Run(name, func(t *testing.T) {
			root := test.project.write(t)
			if selected := bearsExactly(t, root, "Other.swift"); !slices.Contains(selected, otherTests) || slices.Contains(selected, coreTests) {
				t.Errorf("an unrelated change selected %q", selected)
			}
			// The target's own tests are selected by its edges, not by the phase.
			if selected := bearsExactly(t, root, "CoreTests.swift"); !slices.Contains(selected, coreTests) {
				t.Errorf("a change of the tests selected %q", selected)
			}
			for _, input := range test.inputs {
				if selected := bearsExactly(t, root, input, test.entry); !slices.Contains(selected, coreTests) {
					t.Errorf("changing the input %s selected %q", input, selected)
				}
			}
			// The project file decides what the inputs are.
			bearsExactly(t, root, "App.xcodeproj/project.pbxproj", test.entry)
		})
	}
}

// SATS-V0-775: one proven phase does not vouch for another one.
func TestProvenRunScriptPhaseDoesNotCoverAnother_SATSV0775(t *testing.T) {
	root := phaseProject{app: sandboxOn, phase: provenPhase, phases: "#61, ",
		extra: `#61 = { isa = PBXShellScriptBuildPhase; name = Stamp; shellScript = stamp; };`}.write(t)
	bearsExactly(t, root, "Other.swift", FrontierDynamicTestDiscovery+":CoreTests:Stamp")
}

// SATS-V0-775: the sandbox lets a script list the directories above an input,
// so a file that appears there bears although another target owns it, and a
// change of its content does not.
func TestProvenRunScriptPhaseBearsOnAListingAboveAnInput_SATSV0775(t *testing.T) {
	root := phaseProject{app: sandboxOn, phase: provenPhase, files: map[string]string{"Config/Far.swift": "public let far = 1\n"},
		extra: `#14 = { isa = PBXFileReference; path = Config/Far.swift; sourceTree = SOURCE_ROOT; };
#24 = { isa = PBXBuildFile; fileRef = #14; };
#34 = { isa = PBXSourcesBuildPhase; files = (#24, ); };
#46 = { isa = PBXNativeTarget; buildPhases = (#34, ); dependencies = (); name = Far; productType = "com.apple.product-type.framework"; };`}.write(t)
	graph, err := affected.Build(context.Background(), root, New())
	if err != nil {
		t.Fatal(err)
	}
	for status, want := range map[affected.ChangeStatus][]string{affected.ChangeAdded: {generateEntry}, affected.ChangeModified: {}} {
		dirty := map[string]affected.ChangeStatus{"Config/Far.swift": status}
		if got := discoveryEntries(affected.Select(graph.WithChangeStatus(dirty), []string{"Config/Far.swift"})); !slices.Equal(got, want) {
			t.Errorf("%v: entries %q, want %q", status, got, want)
		}
	}
}

// declare writes a run-script declaration into the project at root.
func declare(t *testing.T, root, body string) {
	t.Helper()
	writeTree(t, root, map[string]string{RunScriptPhasesPath: body})
}

// declaredPhaseText is a declaration of phases, each the entry's members after
// its project.
func declaredPhaseText(phases ...string) string {
	return `{"profile":"` + RunScriptPhasesProfile + `","phases":[{"project":"App.xcodeproj",` + strings.Join(phases, `},{"project":"App.xcodeproj",`) + `}]}`
}

// phaseDigest is the digest a declaration of the fixture's phase #60 pins.
func phaseDigest(t *testing.T, root, project string) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(project)))
	if err != nil {
		t.Fatal(err)
	}
	objects, _ := parsePBXObjects(string(body))
	digest := sha256.Sum256([]byte(objects[xcodeID+"60"]))
	return hex.EncodeToString(digest[:])
}

// SATS-V0-776: a phase the project file does not prove bears only on the reads
// the project declares for it, a directory with every path below it.
func TestDeclaredRunScriptPhaseBearsOnlyOnItsReads_SATSV0776(t *testing.T) {
	stamp := phaseProject{phase: `alwaysOutOfDate = 1; inputPaths = ("$(TARGET_BUILD_DIR)/Info.plist", );`,
		script: `"/bin/sh \"$SRCROOT/script/stamp.sh\"\n"`, files: map[string]string{"script/stamp.sh": "true\n"}}
	for name, test := range map[string]struct {
		project phaseProject
		reads   string
		inputs  []string
	}{
		"a file and a directory": {stamp, `"Config/","script/stamp.sh"`, []string{"Config/list.json", "Config/new.json", "script/stamp.sh"}},
		"no reads":               {phaseProject{phase: `alwaysOutOfDate = 1;`}, ``, nil},
		"over a proof":           {phaseProject{app: sandboxOn, phase: provenPhase}, `"Config/list.json","Core.swift","CoreTests.swift"`, []string{"CoreTests.swift"}},
	} {
		t.Run(name, func(t *testing.T) {
			root := test.project.write(t)
			bearsExactly(t, root, "Config/list.json", generateEntry)
			declare(t, root, declaredPhaseText(`"target":"CoreTests","phase":"Generate","sha256":"`+phaseDigest(t, root, "App.xcodeproj/project.pbxproj")+`","reads":[`+test.reads+`],"reason":"It stamps the bundle."`))
			if selected := bearsExactly(t, root, "Other.swift"); !slices.Contains(selected, otherTests) || slices.Contains(selected, coreTests) {
				t.Errorf("an unrelated change selected %q", selected)
			}
			for _, input := range test.inputs {
				if selected := bearsExactly(t, root, input, generateEntry); !slices.Contains(selected, coreTests) {
					t.Errorf("changing the read %s selected %q", input, selected)
				}
			}
			// Either file decides which entries bear.
			bearsExactly(t, root, RunScriptPhasesPath, generateEntry)
			bearsExactly(t, root, "App.xcodeproj/project.pbxproj", generateEntry)
		})
	}
}

// SATS-V0-777: a declaration with any defect narrows nothing and names the
// defect.
func TestDefectiveRunScriptDeclarationNarrowsNothing_SATSV0777(t *testing.T) {
	project := phaseProject{phase: `inputPaths = (Core.swift, ); inputFileListPaths = (Config/inputs.xcfilelist, );`, script: `"$PROJECT_DIR/script/run.sh"`,
		phases: "#61, #62, #63, ", files: map[string]string{"script/run.sh": "true\n"},
		extra: `#61 = { isa = PBXShellScriptBuildPhase; name = Twin; shellScript = one; };
#62 = { isa = PBXShellScriptBuildPhase; name = Twin; shellScript = two; };
#63 = { isa = PBXShellScriptBuildPhase; name = Broken; shellScript = "a"; shellScript = "b"; };`}
	root := project.write(t)
	digest := phaseDigest(t, root, "App.xcodeproj/project.pbxproj")
	const reads = `"Config/inputs.xcfilelist","Config/list.json","Core.swift","script/run.sh"`
	entry := func(phase, digest, reads, reason string) string {
		return `"target":"CoreTests","phase":"` + phase + `","sha256":"` + digest + `","reads":` + reads + `,"reason":"` + reason + `"`
	}
	good := entry("Generate", digest, "["+reads+"]", "why")
	broken := sha256.Sum256([]byte(` isa = PBXShellScriptBuildPhase; name = Broken; shellScript = "a"; shellScript = "b"; `))
	every := []string{FrontierDynamicTestDiscovery + ":CoreTests:Broken", generateEntry, FrontierDynamicTestDiscovery + ":CoreTests:Twin"}
	refusal := func(plan affected.Plan) []string {
		return slices.DeleteFunc(unknownsOf(plan, affected.UnknownLanguageFrontier), func(detail string) bool {
			return !strings.HasPrefix(detail, FrontierRunScriptDeclaration)
		})
	}
	declare(t, root, declaredPhaseText(good))
	if _, plan := selectedSwift(t, root, "Other.swift"); len(refusal(plan)) != 0 || slices.Contains(discoveryEntries(plan), generateEntry) {
		t.Fatalf("a sound declaration: refusal %q, entries %q", refusal(plan), discoveryEntries(plan))
	}
	for name, test := range map[string]struct{ body, defect string }{
		"not JSON":           {`{`, "malformed file"},
		"unknown member":     {strings.Replace(declaredPhaseText(good), `"phases"`, `"extra":1,"phases"`, 1), "malformed file"},
		"other profile":      {strings.Replace(declaredPhaseText(good), "/0", "/1", 1), "unknown profile"},
		"no phases":          {`{"profile":"` + RunScriptPhasesProfile + `","phases":[]}`, "entry count"},
		"oversized":          {strings.Repeat(" ", maxPhaseDeclarationBytes+1), "unreadable file"},
		"repeated phase":     {declaredPhaseText(good, good), "phases[1]: unsorted or repeated phase"},
		"no such phase":      {declaredPhaseText(entry("Other", digest, "["+reads+"]", "why")), "phases[0]: no such phase of a test target or a dependency"},
		"ambiguous phase":    {declaredPhaseText(entry("Twin", digest, "[]", "why")), "phases[0]: ambiguous phase"},
		"no reason":          {declaredPhaseText(entry("Generate", digest, "["+reads+"]", "")), "phases[0]: invalid reason"},
		"changed phase":      {declaredPhaseText(entry("Generate", strings.Repeat("0", 64), "["+reads+"]", "why")), "phases[0]: sha256 of the phase is " + digest},
		"no reads member":    {declaredPhaseText(entry("Generate", digest, "null", "why")), "phases[0]: missing or oversized reads"},
		"unsorted reads":     {declaredPhaseText(entry("Generate", digest, `["Core.swift","Config/list.json"]`, "why")), "phases[0]: invalid, unsorted or repeated read"},
		"read that climbs":   {declaredPhaseText(entry("Generate", digest, `["../x"]`, "why")), "phases[0]: invalid, unsorted or repeated read"},
		"read of no file":    {declaredPhaseText(entry("Generate", digest, `["Config/none.json"]`, "why")), "phases[0]: read names no file"},
		"directory as file":  {declaredPhaseText(entry("Generate", digest, `["Config"]`, "why")), "phases[0]: read names no file"},
		"unreadable phase":   {declaredPhaseText(entry("Broken", hex.EncodeToString(broken[:]), "[]", "why")), "phases[0]: unreadable phase"},
		"missing input":      {declaredPhaseText(entry("Generate", digest, `["Config/","script/run.sh"]`, "why")), "phases[0]: undeclared path that the phase names"},
		"missing list":       {declaredPhaseText(entry("Generate", digest, `["Config/list.json","Core.swift","script/run.sh"]`, "why")), "phases[0]: undeclared path that the phase names"},
		"missing list entry": {declaredPhaseText(entry("Generate", digest, `["Config/inputs.xcfilelist","Core.swift","script/run.sh"]`, "why")), "phases[0]: undeclared path that the phase names"},
		"missing script":     {declaredPhaseText(entry("Generate", digest, `["Config/","Core.swift"]`, "why")), "phases[0]: undeclared path that the phase names"},
	} {
		t.Run(name, func(t *testing.T) {
			declare(t, root, test.body)
			_, plan := selectedSwift(t, root, "Other.swift")
			if got := discoveryEntries(plan); !slices.Equal(got, every) {
				t.Errorf("entries %q, want %q", got, every)
			}
			if got := refusal(plan); !slices.Equal(got, []string{FrontierRunScriptDeclaration + ":" + test.defect}) {
				t.Errorf("refusal %q, want %q", got, test.defect)
			}
		})
	}
}

// SATS-V0-777: a project below the root names its paths from its own
// directory, and the declaration names them from the root.
func TestDeclaredRunScriptPhaseOfANestedProject_SATSV0777(t *testing.T) {
	root := phaseProject{phase: `inputPaths = ("$(SRCROOT)/Core.swift", );`, directory: "Sub"}.write(t)
	digest := phaseDigest(t, root, "Sub/App.xcodeproj/project.pbxproj")
	body := func(read string) string {
		return `{"profile":"` + RunScriptPhasesProfile + `","phases":[{"project":"Sub/App.xcodeproj","target":"CoreTests","phase":"Generate","sha256":"` +
			digest + `","reads":["` + read + `"],"reason":"why"}]}`
	}
	declare(t, root, body("Sub/Config/"))
	bearsExactly(t, root, "Sub/Other.swift", generateEntry)
	declare(t, root, body("Sub/Core.swift"))
	bearsExactly(t, root, "Sub/Other.swift")
	bearsExactly(t, root, "Sub/Core.swift", generateEntry)
}

// SATS-V0-775: a proof reads project objects whole or not at all.
func TestPlistReader_SATSV0775(t *testing.T) {
	for text, want := range map[string]map[string]any{
		``:                                     {},
		`a = b; /* c = d; */ "e f" = "\"g\\";`: {"a": "b", "e f": `"g\`},
		"a = (b, \"c\\n\", ); // x\n d = { };": {"a": []any{"b", "c\n"}, "d": map[string]any{}},
		`a = (b, (c));`:                        {"a": []any{"b", []any{"c"}}},
	} {
		if got, ok := pbxObject(text).dictionary(); !ok || !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %v %v, want %v", text, got, ok, want)
		}
	}
	for _, text := range []string{`a`, `a = ;`, `a = b`, `a = b; a = c;`, `a = (b c);`, `a = "b;`, `a = "\U0041";`, `a = "\`, `a = 'b';`,
		`a = <00>;`, `} b = c;`, `a = b; }`, `/* a = b;`, "a = b; // c", `a = ` + strings.Repeat("(", 99) + strings.Repeat(")", 99) + `;`} {
		if got, ok := pbxObject(text).dictionary(); ok {
			t.Errorf("%q read as %v", text, got)
		}
	}
}

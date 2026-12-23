// Package swift is the Swift implementation of the affected-selection
// language seam.
//
// A unit is one SwiftPM or Xcode target. That is the smallest common unit both
// XCTest and Swift Testing can address without runtime discovery. XCUITest
// bundles remain separate Xcode targets, so UI tests are never folded into a
// unit-test bundle. The plugin reads manifests, project files, schemes, and
// Swift imports as source text; it never invokes Xcode, and invokes SwiftPM
// only for the read-only `swift package describe` of SATS-V0-766.
package swift

import (
	"context"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// Frontier reasons this plugin can raise.
const (
	FrontierUnreadableSource       = "swift:unreadable-source"
	FrontierManifestUnresolved     = "swift:package-manifest-unresolved"
	FrontierXcodeProjectUnresolved = "swift:xcode-project-unresolved"
	FrontierXcodeSchemeUnresolved  = "swift:xcode-test-scheme-unresolved"
	FrontierXcodeUIHostUnresolved  = "swift:xcuitest-app-host-unresolved"
	// FrontierConditionalCompilation is raised only for a manifest #if or a
	// condition outside every target declaration (SATS-V0-764): imports
	// under a source #if and conditional target dependencies are kept as
	// unconditional edges (SATS-V0-008).
	FrontierConditionalCompilation = "swift:conditional-compilation"
	FrontierDynamicTestDiscovery   = "swift:dynamic-test-discovery"
	FrontierFrameworkUnresolved    = "swift:test-framework-unresolved"
	FrontierUnmappedSource         = "swift:unmapped-source"
	FrontierOverlappingMembership  = "swift:overlapping-target-membership"
	// FrontierPackageOverlap is the site entry of two SwiftPM targets that
	// compile one path (SATS-V0-765): SwiftPM rejects that within one
	// package, so the manifest was misread.
	FrontierPackageOverlap = "swift:package-overlapping-membership"
	// FrontierUnresolvedLaunch is the site entry of a SwiftPM launcher that
	// locates a built product through productsDirectory but names no
	// executable the graph links (SATS-V0-765).
	FrontierUnresolvedLaunch = "swift:unresolved-process-launch"
	// FrontierNonTestTargetTests is the site entry of a non-test target whose
	// files declare XCTest or Swift Testing tests (SATS-V0-764): they run
	// inside every dependent test bundle under that target's module name,
	// which a filter on the test targets' own names does not match.
	FrontierNonTestTargetTests = "swift:tests-in-non-test-target"
	// FrontierAmbiguousImport is retired (SATS-V0-764): an ambiguous module
	// gets an edge to every candidate target, so it is no longer raised.
	FrontierAmbiguousImport = "swift:module-import-ambiguous"
	FrontierAppiumExternal  = "swift:appium-external-test-body"
	FrontierMaestroExternal = "swift:maestro-yaml-flow"
	// FrontierCrossRepositoryPackage prefixes the frontier of a SwiftPM
	// dependency on another repository's working copy or revision, suffixed
	// with its local path or url@revision (V1-2055).
	FrontierCrossRepositoryPackage = "swift:cross-repository-package"
	// FrontierExclusionContract is the retired permanent exclusion frontier
	// (SATS-V0-762); it is no longer raised and stays named for old plans.
	FrontierExclusionContract = "swift:exclusion-evidence-unrepresentable"
)

var (
	stringPattern     = regexp.MustCompile(`"((?:\\.|[^"\\])*)"`)
	importPattern     = regexp.MustCompile(`(?m)^\s*(?:@[A-Za-z_][A-Za-z0-9_]*(?:\([^\n]*\))?\s+)*(?:(?:private|fileprivate|internal|package|public|open)\s+)?import\s+(?:(?:typealias|struct|class|enum|protocol|let|var|func|actor|macro)\s+)?\x60?([\p{L}_][\p{L}\p{N}_]*)`)
	testingPattern    = regexp.MustCompile(`(?m)@(?:Testing\.)?Test\b`)
	xctestPattern     = regexp.MustCompile(`(?m)(?:\bXCTestCase\b|\bXCT[A-Za-z0-9_]*\s*\()`)
	xctestDeclPattern = regexp.MustCompile(`(?m)(?:\b(?:class|final\s+class)\s+[A-Za-z_][A-Za-z0-9_]*[^\n{]*:\s*[^\n{]*\bXCTestCase\b|\bfunc\s+test[A-Za-z0-9_]*)`)
	// xctestCasePattern matches an XCTestCase subclass declaration alone,
	// without the `func test` form, which plain library code also uses.
	xctestCasePattern = regexp.MustCompile(`(?m)\b(?:class|final\s+class)\s+[A-Za-z_][A-Za-z0-9_]*[^\n{]*:\s*[^\n{]*\bXCTestCase\b`)
	// memberMutationPattern matches an assignment to, or an in-place change
	// of, a member of a declared value, such as `extra.dependencies = [...]`.
	memberMutationPattern = regexp.MustCompile(`\b[A-Za-z_][A-Za-z0-9_]*(?:\s*\.\s*[A-Za-z_][A-Za-z0-9_]*)+\s*(?:\+=|-=|=(?:[^=]|$)|\.\s*(?:append|insert|remove)[A-Za-z]*\s*\()`)
	dynamicTestPattern    = regexp.MustCompile(`(?m)\b(?:defaultTestSuite|testInvocations|allTests|XCTMain|XCTestSuite\s*\(|addTest\s*\()`)
	objectStartPattern    = regexp.MustCompile(`(?m)^\s*([A-Fa-f0-9]{8,32})\s*(?:/\*.*?\*/\s*)?=\s*\{`)
	identifierPattern     = regexp.MustCompile(`[A-Fa-f0-9]{24}`)
	attributePattern      = regexp.MustCompile(`([A-Za-z][A-Za-z0-9]*)\s*=\s*"([^"]*)"`)
)

// Language observes Swift targets under one repository root. The zero value
// reads manifests with the static scanner alone; New adds SwiftPM's describe
// when a toolchain is on PATH (SATS-V0-766).
type Language struct {
	// swift is the `swift` executable describe runs; empty runs none.
	swift string
}

// New returns the Swift language plugin, reading manifests with the static
// scanner only.
func New() Language { return Language{} }

// Described returns the Swift language plugin that reads each SwiftPM
// manifest through the toolchain's describe when `swift` is on PATH
// (SATS-V0-766). Only test selection uses it: path impact, indexing and the
// other readers keep the scanner, so no read pays a manifest compile.
func Described() Language { return Language{swift: toolchainSwift()} }

// Name is the plugin namespace.
func (Language) Name() string { return "swift" }

// Owns reports whether a path is Swift source text. YAML flows and other
// external E2E bodies are observed as frontier evidence but never claimed.
func (Language) Owns(relative string) bool { return strings.HasSuffix(relative, ".swift") }

// Units observes every statically resolvable SwiftPM and Xcode target.
func (language Language) Units(ctx context.Context, root string) (affected.Result, error) {
	return language.UnitsSource(affected.DiskSourceContext(ctx, root))
}

// UnitsSource reads only the explicitly supplied source universe.
func (language Language) UnitsSource(root *affected.Source) (affected.Result, error) {
	files, err := root.Files(func(_, name string) bool { return strings.HasSuffix(name, ".swift") })
	if err != nil {
		return affected.Result{}, err
	}
	metadata, err := root.Files(affected.ByName(metadataFile))
	if err != nil {
		return affected.Result{}, err
	}
	everyFile, err := root.Files(func(_, _ string) bool { return true })
	if err != nil {
		return affected.Result{}, err
	}
	links, err := readLinks(root)
	if err != nil {
		return affected.Result{}, err
	}
	frontier := map[string]bool{}
	candidates := make([]candidate, 0, 64)
	var packages []*observedPackage
	manifestPaths := filterPaths(metadata, func(value string) bool { return path.Base(value) == "Package.swift" })
	for _, manifest := range manifestPaths {
		observed, from, observeErr := language.observePackage(root, manifest, files, links, frontier)
		if observeErr != nil {
			return affected.Result{}, observeErr
		}
		candidates = append(candidates, observed...)
		if from != nil {
			packages = append(packages, from)
		}
	}
	projectPaths := filterPaths(metadata, func(value string) bool { return path.Base(value) == "project.pbxproj" })
	var projects []observedProject
	for _, project := range projectPaths {
		observed, from, observeErr := observeProject(root, project, files, metadata, links, frontier)
		if observeErr != nil {
			return affected.Result{}, observeErr
		}
		candidates = append(candidates, observed...)
		projects = append(projects, from)
	}
	detectExternalHarnesses(root, metadata, frontier)
	links.harnesses(root, frontier)
	candidates = mergeRepeated(candidates)
	linkModules(candidates, packages)
	linkNative(candidates, &nativeScan{root: root, links: links, everyFile: everyFile})
	linkProducts(candidates)
	linkDeclared(candidates, packages)
	linkExecutables(candidates)
	var phases []runScriptPhase
	for _, project := range projects {
		scripted := project.scripted(projects, candidates)
		phases = append(phases, runScriptPhases(root, project.bundle, scripted, project.objects, everyFile, links, frontier)...)
	}
	candidates, err = linkRunScriptPhases(root, candidates, phases, links, frontier)
	if err != nil {
		return affected.Result{}, err
	}
	// SATS-V0-762: unselected test targets are module-level exclusions of
	// the parsed target graph, so no permanent exclusion frontier is raised;
	// every unparsed structure above still adds its own frontier.
	units, claimed := materialize(candidates, frontier)
	manifestSet := make(map[string]bool, len(manifestPaths))
	for _, manifest := range manifestPaths {
		manifestSet[manifest] = true
	}
	unmapped := filterPaths(files, func(file string) bool { return !claimed[file] && !manifestSet[file] })
	unmapped = append(unmapped, links.report(manifestPaths, frontier)...)
	modules := make(map[string][]string, len(candidates))
	var open []string
	for _, candidate := range candidates {
		if candidate.partial {
			continue
		}
		for _, name := range uniqueSorted(append([]string{candidate.module}, candidate.modules...)) {
			modules[name] = append(modules[name], candidate.unit.ID)
		}
		if candidate.project != "" && candidate.evidence != moduleNamed {
			open = append(open, candidate.unit.ID)
		}
	}
	for _, unit := range declaredDirectories(root, unmapped, modules, frontier) {
		// A covered file may import a target whose module name is not settled.
		unit.Imports = uniqueSorted(append(unit.Imports, open...))
		units = append(units, unit)
	}
	sort.Slice(units, func(left, right int) bool { return units[left].ID < units[right].ID })
	return affected.Result{Units: units, Frontier: sortedKeys(frontier)}, nil
}

type candidate struct {
	unit       affected.Unit
	module     string
	rawImports map[string]bool
	priority   int
	// frontier holds the entries whose site is this target (SATS-V0-764):
	// they bear only when a plan reaches the unit.
	frontier map[string]bool
	// executable marks a SwiftPM executable target; launches holds the
	// comment-free text of a target whose code starts a process, empty
	// otherwise: see linkExecutables.
	executable bool
	// launchNames are the executable product names that run this target,
	// besides its own name.
	launchNames []string
	// launches is the target's comment-free text, string literals kept, and
	// spawns whether that text starts a process in code.
	launches string
	spawns   bool
	// declared are the target's declared dependencies and from the package
	// that declares them, nil for an Xcode target: see linkDeclared.
	declared []declaredDependency
	from     *observedPackage
	// partial marks a unit that carries edges only, for a target whose files
	// no plugin fully reads: a macro target, or an Xcode target without Swift
	// files. Nothing is placed or declared by its name (SATS-V0-770).
	partial bool
	// project is the bundle of an Xcode target, empty for a SwiftPM one, and
	// target its object id there.
	project string
	target  string
	// conditional says, for a path, why the target may leave it out of some
	// builds (SATS-V0-793).
	conditional map[string]string
	// product is the file name of an Xcode target's product, empty when the
	// project does not say it, and links the file names of the built products
	// it uses that no target of its project is recorded to make: see
	// linkProducts.
	product string
	links   []string
	// modules are the module names an Xcode target may have, and evidence
	// says whether they are all it may have. imports are the names its
	// sources import, and aliased whether one may mean a module of another
	// name: see linkModules.
	modules  []string
	evidence moduleEvidence
	imports  map[string]bool
	aliased  bool
	// native is what the target compiles or reads besides Swift: see
	// linkNative.
	native nativeCode
	// locates reports whether the target's code uses XCTest's
	// productsDirectory to find a built product (SATS-V0-765).
	locates bool
}

// processLaunchPattern matches code that starts a process or locates a
// built product to start: Foundation's Process/NSTask, posix_spawn, and
// XCTest's productsDirectory.
var processLaunchPattern = regexp.MustCompile(`\b(?:Process\s*[(.]|NSTask\b|executableURL\b|launchPath\b|posix_spawnp?\b|productsDirectory\b)`)

// productsDirectoryPattern matches XCTest's productsDirectory in code.
var productsDirectoryPattern = regexp.MustCompile(`\bproductsDirectory\b`)

// launchedText returns the comment-free text, string literals kept, of
// files, whether any of them starts a process in code, and whether any
// locates a built product through productsDirectory.
func launchedText(root *affected.Source, files []string) (string, bool, bool) {
	var text strings.Builder
	launches, locates := false, false
	for _, relative := range files {
		body, err := root.Read(relative)
		if err != nil {
			continue
		}
		code := swiftCodeMask(string(body))
		launches = launches || processLaunchPattern.MatchString(code)
		locates = locates || productsDirectoryPattern.MatchString(code)
		text.WriteString(swiftWithoutComments(string(body)))
		text.WriteByte('\n')
	}
	return text.String(), launches, locates
}

// hasMainFile reports whether files hold a top-level main.swift: SwiftPM
// infers an executable product, named after the target, for a regular
// `.target` with one (SATS-V0-764).
func hasMainFile(files []string) bool {
	for _, file := range files {
		if path.Base(file) == "main.swift" {
			return true
		}
	}
	return false
}

// linkExecutables gives a target that starts a process, or imports a target
// that does (a helper that takes the tool name as an argument), an edge to
// each SwiftPM executable target whose name its code or string literals
// mention (SATS-V0-764): a test may run a built tool by name through a
// process, an edge no import records, so a change that reaches the tool
// reaches the tests that could launch it. A name computed at run time is a
// known unknown.
func linkExecutables(candidates []candidate) {
	var executables []candidate
	for _, candidate := range candidates {
		if candidate.executable {
			executables = append(executables, candidate)
		}
	}
	// launching is computed over the import edges before any executable edge
	// is added below, so a launch edge never makes its target a launcher. It
	// runs to a fixpoint because targets that share a module name can merge
	// into an import cycle, which a memoized walk would answer too early.
	launching := map[string]bool{}
	for grew := true; grew; {
		grew = false
		for _, candidate := range candidates {
			if launching[candidate.module] {
				continue
			}
			reaches := candidate.spawns
			for imported := range candidate.rawImports {
				reaches = reaches || launching[imported]
			}
			if reaches {
				launching[candidate.module], grew = true, true
			}
		}
	}
	for index, candidate := range candidates {
		if !launching[candidate.module] || candidate.launches == "" {
			continue
		}
		linked := false
		for _, executable := range executables {
			if executable.module == candidate.module {
				continue
			}
			for _, name := range append([]string{executable.module}, executable.launchNames...) {
				if mentionsName(candidate.launches, name) {
					candidate.rawImports[executable.module] = true
					linked = true
					break
				}
			}
		}
		// SATS-V0-765: a SwiftPM launcher that locates a built product but
		// names no executable the graph links launches a product this graph
		// cannot see; its package runs unfiltered (STR-V0-8709).
		if candidate.locates && !linked && strings.HasPrefix(candidate.unit.ID, "swift:spm:") {
			if candidate.frontier == nil {
				candidates[index].frontier = map[string]bool{}
			}
			candidates[index].frontier[FrontierUnresolvedLaunch] = true
			// The entry bears only on a plan that reaches the launcher, so a
			// change to any executable must reach it (SATS-V0-770).
			for _, executable := range executables {
				candidate.rawImports[executable.module] = true
			}
		}
	}
}

var (
	executableProductPattern = regexp.MustCompile(`\.executable\s*\(\s*name:\s*"([^"\\]+)"\s*,\s*targets:\s*\[([^\]]*)\]\s*\)`)
	quotedNamePattern        = regexp.MustCompile(`"([^"\\]+)"`)
	executableCallPattern    = regexp.MustCompile(`\.executable\s*\(`)
)

// executableProducts maps each target to the `.executable(name:targets:)`
// product names that run it, and reports false when an executable product
// clause is not a literal name and a literal target list.
func executableProducts(manifest string) (map[string][]string, bool) {
	text := swiftWithoutComments(manifest)
	names := map[string][]string{}
	matches := executableProductPattern.FindAllStringSubmatch(text, -1)
	if len(matches) != len(executableCallPattern.FindAllStringIndex(text, -1)) {
		return names, false
	}
	for _, match := range matches {
		if strings.Trim(quotedNamePattern.ReplaceAllString(match[2], ""), " \t\r\n,") != "" {
			return names, false
		}
		for _, target := range quotedNamePattern.FindAllStringSubmatch(match[2], -1) {
			names[target[1]] = append(names[target[1]], match[1])
		}
	}
	return names, true
}

// mentionsName reports whether name occurs in text as a whole identifier.
func mentionsName(text, name string) bool {
	for offset := 0; ; {
		index := strings.Index(text[offset:], name)
		if index < 0 {
			return false
		}
		start, end := offset+index, offset+index+len(name)
		if (start == 0 || !identifierByte(text[start-1])) && (end == len(text) || !identifierByte(text[end])) {
			return true
		}
		offset = start + 1
	}
}

func identifierByte(char byte) bool {
	return char == '_' || char >= '0' && char <= '9' || char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z'
}

type packageTarget struct {
	kind string
	name string
	// conditions counts the `.when(` and `condition:` sites in the target
	// declaration (SATS-V0-764).
	conditions   int
	path         string
	dependencies []string
	declared     []declaredDependency
	// products are the products describe reports the target in.
	products []string
	sources  []string
	exclude  []string
	// resources are the declared resource paths, or the whole target directory
	// when the list is not one of literal paths.
	resources []string
}

func (language Language) observePackage(root *affected.Source, manifest string, swiftFiles []string, links linkedSources, frontier map[string]bool) ([]candidate, *observedPackage, error) {
	body, err := root.Read(manifest)
	if err != nil {
		frontier[FrontierManifestUnresolved] = true
		return nil, nil, nil
	}
	manifestCode := swiftCodeMask(string(body))
	if strings.Contains(manifestCode, ".plugin(") || strings.Contains(manifestCode, "plugins:") {
		frontier[FrontierManifestUnresolved] = true
	}
	if slices.ContainsFunc(stringLiterals(string(body)), links.climbs) {
		frontier[FrontierSymlinkedSource] = true
	}
	targets, complete := scanPackageTargets(string(body))
	// SATS-V0-766: SwiftPM's own reading of the manifest, when a toolchain
	// is present, replaces the scan's targets, kinds, files, dependencies
	// and executable products; its absence or failure keeps the scan.
	described, describedFiles, describedProducts, describedReads, describedOK := language.describePackage(root, manifest, swiftFiles)
	if describedOK {
		if describedReads {
			frontier[FrontierManifestUnresolved] = true
		}
	} else if !complete || manifestMutated(manifestCode) {
		// SATS-V0-764: a declaration mutated after Package(...) (an appended
		// target or dependency) is invisible to the scan, and a condition on
		// it would otherwise be counted as an in-target condition below.
		frontier[FrontierManifestUnresolved] = true
	}
	// SATS-V0-764: a manifest #if can change the target set, and a condition
	// outside every target declaration can change a product or package, so
	// both stay plugin entries. A condition inside a target declaration only
	// narrows dependencies and settings the graph keeps unconditionally, so it
	// hides no edge and raises nothing.
	inTargets := 0
	for _, target := range targets {
		inTargets += target.conditions
	}
	if strings.Contains(manifestCode, "#if") || manifestConditions(manifestCode) > inTargets {
		frontier[FrontierConditionalCompilation] = true
	}
	// SATS-V0-764: a local package outside the root may be a working copy
	// that depends back on this repository, so it stays a plugin entry. A
	// revision pin, like a version requirement, is fixed content that cannot
	// depend back on this repository: it hides no reader of a change here, and
	// a change to the pin is a change to the manifest.
	for _, dependency := range crossRepositoryPackages(manifest, string(body)) {
		frontier[FrontierCrossRepositoryPackage+":"+dependency] = true
	}
	// SATS-V0-764: a test launches an executable by its product name, which
	// may differ from the target's; a product clause this cannot read leaves
	// a launch edge unknown, so it stays a plugin entry.
	productNames, productsRead := executableProducts(string(body))
	if describedOK {
		targets, productNames = described, describedProducts
	} else if !productsRead {
		frontier[FrontierManifestUnresolved] = true
	}
	everyFile, err := root.Files(func(_, _ string) bool { return true })
	if err != nil {
		return nil, nil, err
	}
	packageDirectory := path.Dir(manifest)
	from := readPackage(manifest, string(body))
	if describedOK {
		from.describedProducts(targets)
	}
	candidates := from.binaryTargets(root, string(body), everyFile, links, frontier)
	macrosRead := true
	if !describedOK {
		var macros []candidate
		macros, macrosRead = from.macroTargets(root, string(body), targets, everyFile, links, frontier)
		candidates = append(candidates, macros...)
	}
	if !macrosRead || !from.packagesRead {
		// SATS-V0-770: no target can bear this, because the edge a change
		// would reach that target by is the one that was not read.
		frontier[FrontierManifestUnresolved] = true
	}
	for _, local := range from.locals {
		// The raw text above misses a clause with a comment in it.
		if local.outside() {
			frontier[FrontierCrossRepositoryPackage+":"+local.written] = true
		}
	}
	for _, target := range targets {
		from.targets[target.name] = true
		targetRoot, found := packageTargetRoot(packageDirectory, target, targets, links.below(everyFile))
		targetFiles := describedFiles[target.name]
		if !describedOK {
			targetFiles = packageTargetFiles(targetRoot, target, swiftFiles)
		}
		links, followed := links, true
		if targetRoot != "" {
			links, followed = links.all(root, everyFile, targetRoot)
		}
		if !followed {
			frontier[FrontierSymlinkedSource] = true
		}
		linked, linkedOthers, linkedMain, placed := links.packageFiles(targetRoot, target)
		targetFiles = uniqueSorted(slices.Concat(targetFiles, linked))
		if len(targetFiles) == 0 {
			observed := nonSwiftTarget(root, packageDirectory, targetRoot, target, productNames[target.name], everyFile, links, frontier)
			observed.from = from
			if !found {
				// The target's files are unknown, so a change to one of
				// them names no target (SATS-V0-770).
				frontier[FrontierManifestUnresolved] = true
				if target.kind == "testTarget" {
					observed.frontier[FrontierFrameworkUnresolved] = true
				}
			}
			candidates = append(candidates, observed)
			continue
		}
		if !placed {
			frontier[FrontierSymlinkedSource] = true
		}
		local := map[string]bool{}
		id := "swift:spm:" + packageDirectory + "/" + target.name
		unit := affected.Unit{ID: id, PathImports: linkedOthers}
		if target.kind == "testTarget" {
			unit.Tests, unit.Sources = splitTestFiles(root, targetFiles, false, frontier)
		} else {
			unit.Sources = targetFiles
			if declaresTests(root, targetFiles) {
				local[FrontierNonTestTargetTests] = true
			}
		}
		rawImports := make(map[string]bool, len(target.dependencies)+8)
		for _, dependency := range target.dependencies {
			rawImports[dependency] = true
		}
		inspectSwiftFiles(root, targetFiles, rawImports, frontier, local)
		launches, spawns, locates := launchedText(root, targetFiles)
		candidates = append(candidates, candidate{unit: unit, module: target.name, rawImports: rawImports, priority: 0, frontier: local, declared: target.declared, from: from,
			executable:  target.kind == "executableTarget" || len(productNames[target.name]) != 0 || (target.kind == "target" && (linkedMain || hasMainFile(targetFiles))),
			launchNames: productNames[target.name], launches: launches, spawns: spawns, locates: locates})
	}
	return candidates, from, nil
}

// cFamilySources are the sources SwiftPM compiles in a target without Swift.
var cFamilySources = []string{".c", ".cc", ".cpp", ".cxx", ".c++", ".m", ".mm", ".s"}

// cFamilyHeaders are the files those sources include.
var cFamilyHeaders = []string{".h", ".hh", ".hpp", ".hxx", ".h++", ".inc", ".def", ".inl", ".ipp", ".tpp"}

// cLaunchPattern matches C-family code that starts a process (SATS-V0-770), as
// processLaunchPattern does for Swift.
var cLaunchPattern = regexp.MustCompile(`\b(?:posix_spawnp?|exec(?:l|lp|le|v|vp|ve|vP|vpe|veat)|v?fork|system|popen|NSTask|launchPath|executableURL)\b`)

// nonSwiftTarget observes a target that compiles no Swift file (SATS-V0-770):
// a C, C++ or Objective-C target, or a system library. The C-family plugin
// owns its files, so the unit keeps no path; it keeps the target's declared
// dependencies and an edge to every unit that owns a file below the target
// directory, so a change to one of its headers reaches the Swift targets that
// import it. The whole directory counts, whatever `sources`, `exclude` or
// `publicHeadersPath` say: too much there only widens a selection.
//
// A target whose directory was not found keeps its dependencies and no files.
func nonSwiftTarget(root *affected.Source, packageDirectory, targetRoot string, target packageTarget, launchNames, everyFile []string, links linkedSources, frontier map[string]bool) candidate {
	observed := candidate{module: target.name, rawImports: make(map[string]bool, len(target.dependencies)), declared: target.declared,
		executable: target.kind == "executableTarget" || len(launchNames) != 0, launchNames: launchNames,
		frontier: map[string]bool{},
		unit:     affected.Unit{ID: "swift:spm:" + packageDirectory + "/" + target.name}}
	for _, dependency := range target.dependencies {
		observed.rawImports[dependency] = true
	}
	if targetRoot == "" {
		return observed
	}
	below := ""
	if targetRoot != "." {
		below = targetRoot + "/"
	}
	observed.unit.PathImports = []string{below + "..."}
	if links.leave(targetRoot) {
		frontier[FrontierSymlinkedSource] = true
	}
	isMain := func(file string) bool {
		stem, _, _ := strings.Cut(path.Base(file), ".")
		return target.kind == "target" && stem == "main"
	}
	for _, link := range links {
		observed.executable = observed.executable || within(link.path, targetRoot) && isMain(link.path)
	}
	compiles := false
	var text strings.Builder
	for _, file := range everyFile {
		if !strings.HasPrefix(file, below) {
			continue
		}
		extension := strings.ToLower(path.Ext(file))
		source := slices.Contains(cFamilySources, extension)
		compiles = compiles || source
		// SwiftPM builds a regular target with a C-family main file as an
		// executable, as it does for main.swift.
		observed.executable = observed.executable || isMain(file)
		if !source && !slices.Contains(cFamilyHeaders, extension) {
			continue
		}
		body, err := root.Read(file)
		if err != nil {
			// It may start a process, and a change to the executable reaches
			// this target only by that name, so every plan bears the entry.
			frontier[FrontierUnreadableSource] = true
			observed.frontier[FrontierUnreadableSource] = true
			continue
		}
		// Comments stay in the text: too many names only add an edge.
		observed.spawns = observed.spawns || cLaunchPattern.Match(body)
		observed.native.files = append(observed.native.files, file)
		text.Write(body)
		text.WriteByte('\n')
	}
	observed.launches = text.String()
	if target.kind == "testTarget" && compiles {
		// Its Objective-C tests are no Swift unit's tests, so a plan that
		// reaches it cannot select them and must say so.
		observed.frontier[FrontierFrameworkUnresolved] = true
	}
	return observed
}

// packagePathPattern matches a literal local `.package(path:)` dependency.
var packagePathPattern = regexp.MustCompile(`\.package\(\s*(?:name:\s*"[^"]*"\s*,\s*)?path:\s*"([^"\n]+)"`)

// crossRepositoryPackages names the manifest's local path dependencies outside
// the root, as written (V1-2055): a working copy of another repository whose
// changes this graph cannot see and that may depend back on this one. A
// remote package, pinned to a revision or required by version, range or
// branch, is an ordinary dependency (SATS-V0-764).
func crossRepositoryPackages(manifest, text string) []string {
	var dependencies []string
	for _, match := range packagePathPattern.FindAllStringSubmatch(text, -1) {
		if local := path.Join(path.Dir(manifest), match[1]); path.IsAbs(match[1]) || local == ".." || strings.HasPrefix(local, "../") {
			dependencies = append(dependencies, match[1])
		}
	}
	return dependencies
}

// manifestConditions counts the platform and trait condition sites in
// masked manifest code.
func manifestConditions(code string) int {
	return strings.Count(code, ".when(") + strings.Count(code, "condition:")
}

func scanPackageTargets(text string) ([]packageTarget, bool) {
	kinds := map[string]bool{"target": true, "executableTarget": true, "testTarget": true, "systemLibrary": true}
	targets := make([]packageTarget, 0, 16)
	complete := true
	mask := swiftCodeMask(text)
	for offset := 0; offset < len(text); {
		kind, start, ok := nextTargetCall(mask, offset, kinds)
		if !ok {
			break
		}
		body, end, balanced := balancedCall(text, start)
		if !balanced {
			return targets, false
		}
		target, parsed := parsePackageTarget(kind, body)
		if parsed {
			targets = append(targets, target)
		} else {
			complete = false
		}
		offset = end
	}
	if strings.Contains(text, ".testTarget") && len(targets) == 0 {
		complete = false
	}
	return targets, complete
}

func swiftCodeMask(text string) string {
	return swiftLexicalMask(text, true)
}

func swiftWithoutComments(text string) string {
	return swiftLexicalMask(text, false)
}

func swiftLexicalMask(text string, maskStrings bool) string {
	masked := []byte(text)
	inString := false
	escaped := false
	lineComment := false
	blockDepth := 0
	for index := 0; index < len(masked); index++ {
		char := masked[index]
		if lineComment {
			if char == '\n' {
				lineComment = false
			} else {
				masked[index] = ' '
			}
			continue
		}
		if blockDepth > 0 {
			masked[index] = ' '
			if index+1 < len(masked) && text[index:index+2] == "/*" {
				blockDepth++
				masked[index+1] = ' '
				index++
			} else if index+1 < len(masked) && text[index:index+2] == "*/" {
				blockDepth--
				masked[index+1] = ' '
				index++
			}
			continue
		}
		if inString {
			if maskStrings {
				masked[index] = ' '
			}
			if escaped {
				escaped = false
			} else if char == '\\' {
				escaped = true
			} else if char == '"' {
				inString = false
			}
			continue
		}
		if index+1 < len(masked) && text[index:index+2] == "//" {
			masked[index], masked[index+1] = ' ', ' '
			lineComment = true
			index++
			continue
		}
		if index+1 < len(masked) && text[index:index+2] == "/*" {
			masked[index], masked[index+1] = ' ', ' '
			blockDepth = 1
			index++
			continue
		}
		if char == '"' {
			if maskStrings {
				masked[index] = ' '
			}
			inString = true
		}
	}
	return string(masked)
}

func nextTargetCall(text string, offset int, kinds map[string]bool) (string, int, bool) {
	for offset < len(text) {
		cut := strings.IndexByte(text[offset:], '.')
		if cut < 0 {
			return "", 0, false
		}
		start := offset + cut + 1
		end := start
		for end < len(text) && (text[end] == '_' || text[end] >= 'A' && text[end] <= 'Z' || text[end] >= 'a' && text[end] <= 'z') {
			end++
		}
		kind := text[start:end]
		cursor := end
		for cursor < len(text) && (text[cursor] == ' ' || text[cursor] == '\t' || text[cursor] == '\n' || text[cursor] == '\r') {
			cursor++
		}
		if kinds[kind] && cursor < len(text) && text[cursor] == '(' {
			return kind, cursor, true
		}
		offset = end
	}
	return "", 0, false
}

func balancedCall(text string, open int) (string, int, bool) {
	depth := 0
	inString := false
	escaped := false
	lineComment := false
	blockDepth := 0
	for index := open; index < len(text); index++ {
		char := text[index]
		if lineComment {
			if char == '\n' {
				lineComment = false
			}
			continue
		}
		if blockDepth > 0 {
			if index+1 < len(text) && text[index:index+2] == "/*" {
				blockDepth++
				index++
			} else if index+1 < len(text) && text[index:index+2] == "*/" {
				blockDepth--
				index++
			}
			continue
		}
		if inString {
			if escaped {
				escaped = false
			} else if char == '\\' {
				escaped = true
			} else if char == '"' {
				inString = false
			}
			continue
		}
		if index+1 < len(text) && text[index:index+2] == "//" {
			lineComment = true
			index++
			continue
		}
		if index+1 < len(text) && text[index:index+2] == "/*" {
			blockDepth = 1
			index++
			continue
		}
		switch char {
		case '"':
			inString = true
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return text[open+1 : index], index + 1, true
			}
		}
	}
	return "", len(text), false
}

func parsePackageTarget(kind, body string) (packageTarget, bool) {
	body = swiftWithoutComments(body)
	target := packageTarget{kind: kind, conditions: manifestConditions(swiftCodeMask(body))}
	name, present, literal := stringScalarField(body, "name")
	if !present || !literal || name == "" {
		return packageTarget{}, false
	}
	target.name = name
	if value, pathPresent, pathLiteral := stringScalarField(body, "path"); pathPresent {
		if !pathLiteral {
			return packageTarget{}, false
		}
		// An empty path is the package directory, not the default.
		target.path = path.Clean(value)
	}
	complete := true
	for _, field := range []string{"dependencies", "sources", "exclude"} {
		values, present, literal := stringListField(body, field)
		if present && !literal {
			complete = false
		}
		switch field {
		case "dependencies":
			target.dependencies = values
			target.declared = dependencyList(body)
		case "sources":
			target.sources = values
		case "exclude":
			target.exclude = values
		}
	}
	if content, present, literal := listField(body, "resources"); present {
		target.resources = resourcePaths(content)
		if !literal || target.resources == nil {
			target.resources = []string{"."}
		}
	}
	return target, complete
}

// resourcePaths returns the paths of a `resources:` list, or nil unless every
// entry is a rule call that opens with one literal path.
func resourcePaths(content string) []string {
	paths := []string{}
	for _, entry := range splitTopLevel(content) {
		if entry = strings.TrimSpace(entry); entry == "" {
			continue
		}
		open := strings.IndexByte(entry, '(')
		if open < 0 {
			return nil
		}
		arguments, end, balanced := balancedCall(entry, open)
		first := splitTopLevel(arguments)
		if !balanced || strings.TrimSpace(entry[end:]) != "" || len(first) == 0 || !staticStringList(first[0]) || len(stringLiterals(first[0])) != 1 {
			return nil
		}
		paths = append(paths, stringLiterals(first[0])...)
	}
	return paths
}

func stringScalarField(text, name string) (string, bool, bool) {
	pattern := regexp.MustCompile(`^` + regexp.QuoteMeta(name) + `\s*:`)
	for _, field := range splitTopLevel(text) {
		field = strings.TrimSpace(field)
		location := pattern.FindStringIndex(field)
		if location == nil {
			continue
		}
		cursor := skipSwiftSpace(field, location[1])
		if cursor >= len(field) || field[cursor] != '"' {
			return "", true, false
		}
		match := stringPattern.FindStringSubmatchIndex(field[cursor:])
		if match == nil || match[0] != 0 {
			return "", true, false
		}
		end := cursor + match[1]
		if skipSwiftSpace(field, end) != len(field) {
			return "", true, false
		}
		value, err := strconv.Unquote(field[cursor:end])
		return value, true, err == nil
	}
	return "", false, true
}

func skipSwiftSpace(text string, cursor int) int {
	for cursor < len(text) && (text[cursor] == ' ' || text[cursor] == '\t' || text[cursor] == '\n' || text[cursor] == '\r') {
		cursor++
	}
	return cursor
}

func stringListField(text, name string) ([]string, bool, bool) {
	content, present, literal := listField(text, name)
	if !present || !literal {
		return nil, present, literal
	}
	literal = staticStringList(content)
	if name == "dependencies" {
		literal = staticDependencyList(content)
	}
	return stringLiterals(content), true, literal
}

// listField returns the text inside the brackets of a labelled list, whether
// the label is present, and whether its value is one bracketed list.
func listField(text, name string) (string, bool, bool) {
	pattern := regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\s*:`)
	location := pattern.FindStringIndex(text)
	if location == nil {
		return "", false, true
	}
	cursor := location[1]
	for cursor < len(text) && (text[cursor] == ' ' || text[cursor] == '\t' || text[cursor] == '\n' || text[cursor] == '\r') {
		cursor++
	}
	if cursor >= len(text) || text[cursor] != '[' {
		return "", true, false
	}
	end, ok := balancedSquare(text, cursor)
	if !ok {
		return "", true, false
	}
	tail := end
	for tail < len(text) && (text[tail] == ' ' || text[tail] == '\t' || text[tail] == '\n' || text[tail] == '\r') {
		tail++
	}
	if tail < len(text) && text[tail] != ',' {
		return "", true, false
	}
	return text[cursor+1 : end-1], true, true
}

func staticStringList(text string) bool {
	remaining := strings.Trim(swiftCodeMask(text), " \t\r\n,")
	if remaining != "" {
		return false
	}
	for _, literal := range stringPattern.FindAllString(text, -1) {
		if _, err := strconv.Unquote(literal); err != nil || strings.Contains(literal, `\(`) {
			return false
		}
	}
	return true
}

func staticDependencyList(text string) bool {
	for _, entry := range splitTopLevel(text) {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if entry[0] == '"' {
			match := stringPattern.FindStringIndex(entry)
			if match == nil || match[0] != 0 || strings.TrimSpace(entry[match[1]:]) != "" {
				return false
			}
			if _, err := strconv.Unquote(entry[:match[1]]); err != nil || strings.Contains(entry[:match[1]], `\(`) {
				return false
			}
			continue
		}
		if entry[0] != '.' {
			return false
		}
		open := strings.IndexByte(entry, '(')
		if open < 0 {
			return false
		}
		callee := strings.TrimSpace(entry[:open])
		if callee != ".target" && callee != ".product" && callee != ".byName" {
			return false
		}
		_, end, ok := balancedCall(entry, open)
		if !ok || strings.TrimSpace(entry[end:]) != "" {
			return false
		}
		for _, label := range []string{"name", "package"} {
			pattern := regexp.MustCompile(`\b` + label + `\s*:`)
			for _, location := range pattern.FindAllStringIndex(entry, -1) {
				cursor := skipSwiftSpace(entry, location[1])
				if cursor >= len(entry) || entry[cursor] != '"' {
					return false
				}
				match := stringPattern.FindStringIndex(entry[cursor:])
				if match == nil || match[0] != 0 {
					return false
				}
				literal := entry[cursor : cursor+match[1]]
				if _, err := strconv.Unquote(literal); err != nil || strings.Contains(literal, `\(`) {
					return false
				}
				tail := skipSwiftSpace(entry, cursor+match[1])
				if tail >= len(entry) || entry[tail] != ',' && entry[tail] != ')' {
					return false
				}
			}
		}
	}
	return true
}

func splitTopLevel(text string) []string {
	parts := make([]string, 0, 8)
	start := 0
	parenDepth := 0
	bracketDepth := 0
	inString := false
	escaped := false
	for index := 0; index < len(text); index++ {
		char := text[index]
		if inString {
			if escaped {
				escaped = false
			} else if char == '\\' {
				escaped = true
			} else if char == '"' {
				inString = false
			}
			continue
		}
		switch char {
		case '"':
			inString = true
		case '(':
			parenDepth++
		case ')':
			parenDepth--
		case '[':
			bracketDepth++
		case ']':
			bracketDepth--
		case ',':
			if parenDepth == 0 && bracketDepth == 0 {
				parts = append(parts, text[start:index])
				start = index + 1
			}
		}
	}
	return append(parts, text[start:])
}

func balancedSquare(text string, open int) (int, bool) {
	depth := 0
	inString := false
	escaped := false
	for index := open; index < len(text); index++ {
		char := text[index]
		if inString {
			if escaped {
				escaped = false
			} else if char == '\\' {
				escaped = true
			} else if char == '"' {
				inString = false
			}
			continue
		}
		if char == '"' {
			inString = true
			continue
		}
		if char == '[' {
			depth++
		} else if char == ']' {
			depth--
			if depth == 0 {
				return index + 1, true
			}
		}
	}
	return len(text), false
}

func stringLiterals(text string) []string {
	values := make([]string, 0, 8)
	for _, match := range stringPattern.FindAllStringSubmatch(text, -1) {
		value, err := strconv.Unquote(`"` + match[1] + `"`)
		if err == nil {
			values = append(values, value)
		}
	}
	return values
}

// sourceDirectories and testDirectories are the directories SwiftPM looks in
// for a target with no declared path; it takes the first that exists.
var (
	sourceDirectories = []string{"Sources", "Source", "src", "srcs"}
	testDirectories   = append([]string{"Tests"}, sourceDirectories...)
)

// packageTargetRoot returns the repository-relative directory of a target and
// whether the tree holds it (SATS-V0-770): the declared path, or below the
// first default directory that exists the one named after the target, or that
// directory itself when no other target shares it. A directory outside the
// root, or that holds no file, is not found.
func packageTargetRoot(packageDirectory string, target packageTarget, targets []packageTarget, everyFile []string) (string, bool) {
	find := func(directory string) (string, bool) {
		directory = joinRelative(packageDirectory, directory)
		if directory == "." {
			return directory, true
		}
		index := sort.SearchStrings(everyFile, directory+"/")
		if !affected.ValidRelativePath(directory) || index == len(everyFile) || !strings.HasPrefix(everyFile[index], directory+"/") {
			return "", false
		}
		return directory, true
	}
	if target.path != "" {
		return find(target.path)
	}
	test, sharing := target.kind == "testTarget", 0
	for _, other := range targets {
		if (other.kind == "testTarget") == test {
			sharing++
		}
	}
	directories := sourceDirectories
	if test {
		directories = testDirectories
	}
	for _, directory := range directories {
		if _, exists := find(directory); !exists {
			continue
		}
		if named, exists := find(path.Join(directory, target.name)); exists {
			return named, true
		}
		if sharing == 1 {
			return find(directory)
		}
		break
	}
	return "", false
}

// packageTargetFiles returns the Swift files a target compiles below its
// directory; an unknown directory has none.
func packageTargetFiles(targetRoot string, target packageTarget, swiftFiles []string) []string {
	if targetRoot == "" {
		return nil
	}
	wanted := make([]string, 0, len(target.sources))
	for _, source := range target.sources {
		wanted = append(wanted, joinRelative(targetRoot, source))
	}
	excluded := make([]string, 0, len(target.exclude))
	for _, value := range target.exclude {
		excluded = append(excluded, joinRelative(targetRoot, value))
	}
	matched := make([]string, 0, 32)
	for _, file := range swiftFiles {
		if len(wanted) != 0 && !hasPathPrefix(file, wanted) {
			continue
		}
		if len(wanted) == 0 && targetRoot != "." && !strings.HasPrefix(file, targetRoot+"/") {
			continue
		}
		if hasPathPrefix(file, excluded) {
			continue
		}
		matched = append(matched, file)
	}
	return matched
}

// xcodeTargetKinds are the kinds of Xcode target. An aggregate or legacy
// target compiles nothing itself but passes a dependency on.
var xcodeTargetKinds = []string{"PBXNativeTarget", "PBXAggregateTarget", "PBXLegacyTarget"}

// observeProject returns a unit for each target of an Xcode project. A target
// with no Swift file keeps its dependency edges and its C-family sources'
// (SATS-V0-770); without the unit a change would stop at it silently.
func observeProject(root *affected.Source, project string, swiftFiles, metadata []string, links linkedSources, frontier map[string]bool) ([]candidate, observedProject, error) {
	body, err := root.Read(project)
	if err != nil {
		frontier[FrontierXcodeProjectUnresolved] = true
		return nil, observedProject{}, nil
	}
	objects, complete := parsePBXObjects(string(body))
	if !complete {
		frontier[FrontierXcodeProjectUnresolved] = true
	}
	projectBundle := path.Dir(project)
	projectRoot := path.Dir(projectBundle)
	everyFile, err := root.Files(func(_, _ string) bool { return true })
	if err != nil {
		return nil, observedProject{}, err
	}
	schemes := projectSchemes(root, projectBundle, metadata, objects, frontier)
	fileRefs := map[string]pbxObject{}
	buildRefs := map[string]string{}
	sourcePhases := map[string][]string{}
	dependencies := map[string]string{}
	groupParents := map[string]string{}
	mainGroups := map[string]bool{}
	productTargets := map[string]string{}
	targetNames := map[string]int{}
	var projectConfigurations []string
	for id, object := range objects {
		if strings.HasPrefix(object.field("isa"), "PBXFileSystemSynchronized") {
			// Xcode decides what such a folder gives a target, and the folder's
			// exception set may name a target that does not list the folder.
			frontier[FrontierXcodeProjectUnresolved] = true
		}
		switch object.field("isa") {
		case "PBXFileReference":
			fileRefs[id] = object
		case "PBXBuildFile":
			buildRefs[id] = object.fieldID("fileRef")
		case "PBXSourcesBuildPhase":
			sourcePhases[id] = object.listIDs("files")
		case "PBXTargetDependency":
			dependencies[id] = object.fieldID("target")
		case "PBXGroup", "PBXVariantGroup":
			for _, child := range object.listIDs("children") {
				if previous, exists := groupParents[child]; exists && previous != id {
					frontier[FrontierXcodeProjectUnresolved] = true
					continue
				}
				groupParents[child] = id
			}
		case "PBXNativeTarget", "PBXAggregateTarget", "PBXLegacyTarget":
			targetNames[object.field("name")]++
			if product := object.fieldID("productReference"); product != "" {
				productTargets[product] = object.field("name")
			}
		case "PBXProject":
			if mainGroup := object.fieldID("mainGroup"); mainGroup != "" {
				mainGroups[mainGroup] = true
			}
			projectConfigurations = append(projectConfigurations, object.fieldID("buildConfigurationList"))
			if object.field("projectDirPath") != "" {
				// The paths of the project start elsewhere.
				frontier[FrontierXcodeProjectUnresolved] = true
			}
		}
	}
	locate := func(fileRef string) (string, bool) {
		return locateProjectFile(projectRoot, links, fileRef, fileRefs, groupParents, mainGroups, objects)
	}
	resolveFile := func(fileRef string) (string, bool) {
		location, ok := locate(fileRef)
		return location, ok && slices.Contains(everyFile, location)
	}
	settings := sourceSettingsCondition(root, string(body), objects, resolveFile)
	// swiftTree holds the Swift files and the directories above them.
	swiftTree := slices.Clone(swiftFiles)
	for _, file := range swiftFiles {
		for parent := path.Dir(file); parent != "."; parent = path.Dir(parent) {
			swiftTree = append(swiftTree, parent)
		}
	}
	swiftTree = uniqueSorted(swiftTree)
	candidates := make([]candidate, 0, 32)
	// A run-script phase of a target in scripted is a build step whose inputs
	// may be unknown, not test registration inside one target: a change it
	// reads may reach no unit the plan selects (SATS-V0-774).
	scripted := map[string]bool{}
	for id, object := range objects {
		if !slices.Contains(xcodeTargetKinds, object.field("isa")) {
			continue
		}
		name := object.field("name")
		if name == "" {
			frontier[FrontierXcodeProjectUnresolved] = true
			continue
		}
		paths := make([]string, 0, 32)
		conditional := map[string]string{}
		var nativeFiles []string
		// A rule may write any source.
		native := nativeCode{unread: len(object.listIDs("buildRules")) != 0}
		for _, phase := range object.listIDs("buildPhases") {
			for _, build := range sourcePhases[phase] {
				fileRef := buildRefs[build]
				if flags := objects[build]; strings.Contains(string(flags), "COMPILER_FLAGS") {
					native.settings += settingValues(string(flags))
				}
				declared := fileRefs[fileRef].field("path")
				if declared == "" {
					declared = fileRefs[fileRef].field("name")
				}
				if declared == "" {
					frontier[FrontierXcodeProjectUnresolved] = true
					continue
				}
				if !strings.HasSuffix(strings.Trim(declared, `"`), ".swift") {
					if slices.Contains(cFamilySources, strings.ToLower(path.Ext(declared))) {
						nativeFiles = append(nativeFiles, fileRef)
					}
					location, located := locate(fileRef)
					listed := filterPaths(everyFile, func(file string) bool { return within(file, location) })
					for _, link := range links {
						if within(link.path, location) {
							listed = append(listed, link.files...)
						}
					}
					native.files = append(native.files, listed...)
					native.unread = native.unread || !located || len(listed) == 0
					continue
				}
				resolved, ok := locate(fileRef)
				if !ok || !slices.Contains(swiftFiles, resolved) {
					frontier[FrontierXcodeProjectUnresolved] = true
					continue
				}
				paths = append(paths, resolved)
				if condition := platformCondition(objects[build]); condition != "" {
					conditional[resolved] = condition
				} else if settings != "" && conditional[resolved] == "" {
					conditional[resolved] = settings
				}
			}
		}
		paths = uniqueSorted(paths)
		if len(object.listIDs("fileSystemSynchronizedGroups")) != 0 {
			frontier[FrontierXcodeProjectUnresolved] = true
		}
		partial := len(paths) == 0
		productType := strings.Trim(object.field("productType"), `"`)
		isUI := strings.HasSuffix(productType, ".bundle.ui-testing")
		isTest := isUI || strings.HasSuffix(productType, ".bundle.unit-test") || strings.HasSuffix(productType, ".bundle.ocunit-test")
		local := map[string]bool{}
		if isTest {
			scripted[id] = true
		}
		scheme := ""
		if values := schemes[id]; len(values) != 0 {
			scheme = values[0]
		}
		if isTest && scheme == "" {
			// SATS-V0-764: the target is modelled; only its runner is not.
			local[FrontierXcodeSchemeUnresolved] = true
		}
		identity := "swift:xcode:" + projectBundle + "/"
		if scheme != "" {
			identity += scheme + "/"
		}
		identity += name
		unit := affected.Unit{ID: identity}
		switch {
		case partial:
			if targetNames[name] > 1 {
				// Two targets may share a name, and a unit id may not.
				unit.ID += "/" + id
			}
			if isTest {
				// Its tests are no Swift unit's, so a plan that reaches it
				// cannot select them and must say so.
				local[FrontierFrameworkUnresolved] = true
			}
			for _, fileRef := range uniqueSorted(nativeFiles) {
				// A change to a source that is not found is UNKNOWN by the
				// C-family plugin's permanent entry, or as an unowned path.
				if resolved, ok := resolveFile(fileRef); ok {
					unit.PathImports = append(unit.PathImports, resolved)
				} else if location, located := locate(fileRef); located && links.leaveAny(root, everyFile, location) || !located && len(links) != 0 {
					frontier[FrontierSymlinkedSource] = true
				}
			}
		case isTest:
			unit.Tests, unit.Sources = splitTestFiles(root, paths, isUI, frontier)
		default:
			unit.Sources = paths
		}
		rawImports := make(map[string]bool, 8)
		uiHostResolved := false
		declared := projectDependencies(object, objects)
		for _, dependency := range object.listIDs("dependencies") {
			if targetID := dependencies[dependency]; targetID != "" {
				if target, known := objects[targetID]; known {
					rawImports[target.field("name")] = true
					scripted[targetID] = true
					if strings.HasSuffix(strings.Trim(target.field("productType"), `"`), ".application") {
						uiHostResolved = true
					}
				}
			}
		}
		var linkedProducts []string
		for _, phase := range object.listIDs("buildPhases") {
			// Xcode finds a dependency from a linked or copied product too.
			copies := objects[phase].field("isa") != "PBXSourcesBuildPhase"
			for _, build := range objects[phase].listIDs("files") {
				product := buildRefs[build]
				if file, known := fileRefs[product]; known && copies {
					// The target reads a Swift file it only copies (SATS-V0-795).
					location, located := locate(product)
					switch {
					case !located && !slices.Contains(toolDirectories, file.field("sourceTree")):
						frontier[FrontierXcodeProjectUnresolved] = true
					case !located:
					case location == ".":
						unit.PathImports = append(unit.PathImports, "...")
					case strings.HasSuffix(location, ".swift"):
						if !slices.Contains(swiftFiles, location) {
							frontier[FrontierXcodeProjectUnresolved] = true
						}
						unit.PathImports = append(unit.PathImports, location)
					case slices.Contains(swiftTree, location):
						unit.PathImports = append(unit.PathImports, location+"/...")
					}
					if located {
						found, followed := links.all(root, everyFile, location)
						if !followed || found.hideSwift(location) {
							frontier[FrontierSymlinkedSource] = true
						}
					}
				}
				if target := productTargets[product]; target != "" {
					if target != name {
						rawImports[target] = true
					}
				} else if fileRefs[product].field("sourceTree") == "BUILT_PRODUCTS_DIR" {
					linkedProducts = append(linkedProducts, productFile(fileRefs[product]))
				}
				if objects[product].field("isa") == "PBXReferenceProxy" {
					declared = append(declared, declaredDependency{})
				}
			}
		}
		// Object ids follow no path order, and two may mean one file.
		unit.PathImports = uniqueSorted(unit.PathImports)
		if isUI && !uiHostResolved && !partial {
			frontier[FrontierXcodeUIHostUnresolved] = true
		}
		imports := map[string]bool{}
		inspectSwiftFiles(root, paths, imports, frontier, local)
		maps.Copy(rawImports, imports)
		product := productFile(fileRefs[object.fieldID("productReference")])
		naming := readModuleSettings(root, objects, append([]string{object.fieldID("buildConfigurationList")}, projectConfigurations...), resolveFile)
		modules, evidence := naming.names(name, product)
		if object.field("isa") != "PBXNativeTarget" {
			// Only a native target makes a module.
			modules, evidence = nil, moduleNamed
		}
		modules = uniqueSorted(append(modules, naming.headers...))
		for _, phase := range object.listIDs("buildPhases") {
			native.headers = native.headers || objects[phase].field("isa") == "PBXHeadersBuildPhase" && len(objects[phase].listIDs("files")) != 0
		}
		native.configure(root, everyFile, naming)
		launches, spawns, _ := launchedText(root, paths)
		candidates = append(candidates, candidate{unit: unit, module: name, rawImports: rawImports, priority: 1, frontier: local, declared: declared, partial: partial, project: projectBundle, target: id, conditional: conditional,
			product: product, links: linkedProducts,
			modules: modules, evidence: evidence, imports: imports, aliased: naming.aliased, native: native,
			launches: launches, spawns: spawns})
	}
	return candidates, observedProject{bundle: projectBundle, depended: scripted, objects: objects}, nil
}

// productFile returns the file name of a product reference, or empty.
func productFile(reference pbxObject) string {
	declared := reference.field("path")
	if declared == "" {
		declared = reference.field("name")
	}
	return declared[strings.LastIndexByte(declared, '/')+1:]
}

// projectDependencies returns what an Xcode target declares it depends on: its
// target dependencies and its package products. A dependency on another
// project's target has an empty name, which nothing observed matches.
func projectDependencies(target pbxObject, objects map[string]pbxObject) []declaredDependency {
	var declared []declaredDependency
	product := func(id string) {
		object := objects[id]
		remote := objects[object.fieldID("package")].field("isa") == "XCRemoteSwiftPackageReference"
		declared = append(declared, declaredDependency{name: object.field("productName"), product: true, remote: remote})
	}
	for _, id := range target.listIDs("dependencies") {
		dependency := objects[id]
		if reference := dependency.fieldID("productRef"); reference != "" {
			product(reference)
			continue
		}
		declared = append(declared, declaredDependency{name: objects[dependency.fieldID("target")].field("name")})
	}
	for _, id := range target.listIDs("packageProductDependencies") {
		product(id)
	}
	return declared
}

type pbxObject string

func parsePBXObjects(text string) (map[string]pbxObject, bool) {
	objects := make(map[string]pbxObject, 256)
	complete := true
	for _, location := range objectStartPattern.FindAllStringSubmatchIndex(text, -1) {
		id := text[location[2]:location[3]]
		open := strings.IndexByte(text[location[0]:location[1]], '{') + location[0]
		end, ok := balancedBraces(text, open)
		if !ok {
			complete = false
			continue
		}
		observed := pbxObject(text[open+1 : end-1])
		previous, exists := objects[id]
		if !exists || previous.field("isa") == "" && observed.field("isa") != "" {
			objects[id] = observed
		}
	}
	return objects, complete
}

func balancedBraces(text string, open int) (int, bool) {
	depth := 0
	inString := false
	escaped := false
	for index := open; index < len(text); index++ {
		char := text[index]
		if inString {
			if escaped {
				escaped = false
			} else if char == '\\' {
				escaped = true
			} else if char == '"' {
				inString = false
			}
			continue
		}
		if char == '"' {
			inString = true
			continue
		}
		if char == '{' {
			depth++
		} else if char == '}' {
			depth--
			if depth == 0 {
				return index + 1, true
			}
		}
	}
	return len(text), false
}

func (object pbxObject) field(name string) string {
	pattern := regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\s*=\s*("(?:\\.|[^"\\])*"|[^;]+);`)
	match := pattern.FindStringSubmatch(string(object))
	if len(match) == 0 {
		return ""
	}
	value := strings.TrimSpace(match[1])
	if strings.HasPrefix(value, `"`) {
		if decoded, err := strconv.Unquote(value); err == nil {
			return decoded
		}
	}
	return value
}

func (object pbxObject) fieldID(name string) string {
	match := identifierPattern.FindString(object.field(name))
	return match
}

func (object pbxObject) listIDs(name string) []string {
	pattern := regexp.MustCompile(`(?s)\b` + regexp.QuoteMeta(name) + `\s*=\s*\((.*?)\);`)
	match := pattern.FindStringSubmatch(string(object))
	if len(match) == 0 {
		return nil
	}
	return identifierPattern.FindAllString(match[1], -1)
}

func projectSchemes(root *affected.Source, projectBundle string, metadata []string, objects map[string]pbxObject, frontier map[string]bool) map[string][]string {
	result := make(map[string][]string)
	for _, relative := range metadata {
		if !strings.HasSuffix(relative, ".xcscheme") {
			continue
		}
		if !strings.Contains(relative, "/xcshareddata/xcschemes/") {
			continue
		}
		body, err := root.Read(relative)
		if err != nil {
			frontier[FrontierXcodeSchemeUnresolved] = true
			continue
		}
		if !strings.Contains(string(body), "container:"+projectBundle) && !strings.Contains(string(body), "container:"+path.Base(projectBundle)) {
			continue
		}
		scheme := strings.TrimSuffix(path.Base(relative), ".xcscheme")
		for _, targetID := range testableBlueprints(string(body)) {
			if _, known := objects[targetID]; known {
				result[targetID] = append(result[targetID], scheme)
			}
		}
	}
	for target := range result {
		result[target] = uniqueSorted(result[target])
	}
	return result
}

func testableBlueprints(text string) []string {
	values := make([]string, 0, 8)
	for offset := 0; ; {
		start := strings.Index(text[offset:], "<TestableReference")
		if start < 0 {
			break
		}
		start += offset
		end := strings.Index(text[start:], "</TestableReference>")
		if end < 0 {
			break
		}
		block := text[start : start+end]
		headerEnd := strings.IndexByte(block, '>')
		if headerEnd < 0 {
			break
		}
		header := block[:headerEnd]
		skipped := false
		for _, match := range attributePattern.FindAllStringSubmatch(header, -1) {
			if match[1] == "skipped" && strings.EqualFold(match[2], "YES") {
				skipped = true
			}
		}
		if skipped {
			offset = start + end + len("</TestableReference>")
			continue
		}
		for _, match := range attributePattern.FindAllStringSubmatch(block, -1) {
			if match[1] == "BlueprintIdentifier" {
				values = append(values, match[2])
				break
			}
		}
		offset = start + end + len("</TestableReference>")
	}
	return uniqueSorted(values)
}

// toolDirectories are the source trees outside the repository: what a build or
// Xcode itself puts there is no source file.
var toolDirectories = []string{"BUILT_PRODUCTS_DIR", "SDKROOT", "DEVELOPER_DIR"}

// locateProjectFile returns the path a file reference names, whether or not
// something stands there, or false when the project does not place it in its own
// directory or the path climbs out of a link.
func locateProjectFile(projectRoot string, links linkedSources, fileRef string, fileRefs map[string]pbxObject, groupParents map[string]string, mainGroups map[string]bool, objects map[string]pbxObject) (string, bool) {
	file, known := fileRefs[fileRef]
	if !known {
		return "", false
	}
	declared := file.field("path")
	if declared == "" {
		declared = file.field("name")
	}
	if declared == "" {
		return "", false
	}
	components := []string{declared}
	sourceTree := file.field("sourceTree")
	current := fileRef
	seen := map[string]bool{fileRef: true}
	for sourceTree == "" || sourceTree == "<group>" {
		parent, exists := groupParents[current]
		if !exists {
			if !mainGroups[current] {
				return "", false
			}
			break
		}
		if seen[parent] {
			return "", false
		}
		seen[parent] = true
		group := objects[parent]
		if component := group.field("path"); component != "" {
			components = append([]string{component}, components...)
		}
		sourceTree = group.field("sourceTree")
		current = parent
	}
	if sourceTree != "" && sourceTree != "<group>" && sourceTree != "SOURCE_ROOT" {
		return "", false
	}
	return joinRelative(projectRoot, path.Join(components...)), !links.climbs(strings.Join(components, "/"))
}

// inspectSwiftFiles adds every import of files, in every #if branch, to
// imports, so a source #if hides no edge and raises nothing (SATS-V0-764).
// Dynamic test discovery is an entry of the target the files belong to,
// local: it can only matter to a plan that reaches the target.
func inspectSwiftFiles(root *affected.Source, files []string, imports map[string]bool, frontier, local map[string]bool) {
	for _, relative := range files {
		body, err := root.Read(relative)
		if err != nil {
			frontier[FrontierUnreadableSource] = true
			continue
		}
		text := string(body)
		code := swiftCodeMask(text)
		for _, name := range importedNames(text) {
			imports[name] = true
			if strings.Contains(strings.ToLower(name), "appium") {
				frontier[FrontierAppiumExternal] = true
			}
		}
		if dynamicTestPattern.MatchString(code) || hasDynamicParameterizedTest(text) {
			local[FrontierDynamicTestDiscovery] = true
		}
	}
}

func hasDynamicParameterizedTest(text string) bool {
	mask := swiftCodeMask(text)
	for offset := 0; offset < len(mask); {
		location := testingPattern.FindStringIndex(mask[offset:])
		if location == nil {
			return false
		}
		open := offset + location[1]
		for open < len(mask) && (mask[open] == ' ' || mask[open] == '\t' || mask[open] == '\n' || mask[open] == '\r') {
			open++
		}
		if open >= len(mask) || mask[open] != '(' {
			offset = open
			continue
		}
		body, end, ok := balancedCall(text, open)
		if !ok {
			return true
		}
		argument := strings.Index(body, "arguments:")
		if argument >= 0 {
			value := strings.TrimSpace(body[argument+len("arguments:"):])
			if !literalArgumentArray(value) {
				return true
			}
		}
		offset = end
	}
	return false
}

func literalArgumentArray(value string) bool {
	if value == "" || value[0] != '[' {
		return false
	}
	end, ok := balancedSquare(value, 0)
	if !ok {
		return false
	}
	inside := value[1 : end-1]
	if strings.Contains(inside, `\(`) {
		return false
	}
	mask := swiftCodeMask(inside)
	identifier := regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)
	for _, location := range identifier.FindAllStringIndex(mask, -1) {
		token := mask[location[0]:location[1]]
		if token == "true" || token == "false" || token == "nil" {
			continue
		}
		if location[0] > 0 && mask[location[0]-1] == '.' {
			continue
		}
		return false
	}
	remainder := strings.TrimSpace(value[end:])
	if remainder == "" {
		return true
	}
	if !strings.HasPrefix(remainder, ",") {
		return false
	}
	remainder = strings.TrimSpace(remainder[1:])
	if strings.HasPrefix(remainder, "[") {
		return literalArgumentArray(remainder)
	}
	return strings.HasPrefix(remainder, ".")
}

// declaresTests reports whether any of files declares an XCTest case or a
// Swift Testing test in code (comments and strings masked). A `@Test`
// attribute or an XCTestCase subclass counts without a direct import of its
// framework, which another module may re-export (`@_exported import`); the
// looser `func test` form counts only beside a direct XCTest import. An
// unreadable file is left to inspectSwiftFiles, which raises
// FrontierUnreadableSource.
func declaresTests(root *affected.Source, files []string) bool {
	for _, relative := range files {
		body, err := root.Read(relative)
		if err != nil {
			continue
		}
		code := swiftCodeMask(string(body))
		imported := map[string]bool{}
		for _, name := range importedNames(code) {
			imported[name] = true
		}
		if testingPattern.MatchString(code) || xctestCasePattern.MatchString(code) {
			return true
		}
		if imported["XCTest"] && xctestDeclPattern.MatchString(code) {
			return true
		}
	}
	return false
}

func splitTestFiles(root *affected.Source, files []string, ui bool, frontier map[string]bool) ([]string, []string) {
	frameworkKnown := ui
	tests := make([]string, 0, len(files))
	sources := make([]string, 0, len(files))
	for _, relative := range files {
		body, err := root.Read(relative)
		if err != nil {
			sources = append(sources, relative)
			continue
		}
		text := string(body)
		swiftTesting := strings.Contains(text, "import Testing") && testingPattern.MatchString(text)
		xctest := strings.Contains(text, "import XCTest") && xctestDeclPattern.MatchString(text)
		if swiftTesting {
			frameworkKnown = true
		}
		if strings.Contains(text, "import XCTest") || xctestPattern.MatchString(text) {
			frameworkKnown = true
		}
		if swiftTesting || xctest || dynamicTestPattern.MatchString(text) {
			tests = append(tests, relative)
		} else {
			sources = append(sources, relative)
		}
	}
	if !frameworkKnown || len(tests) == 0 {
		frontier[FrontierFrameworkUnresolved] = true
	}
	return tests, sources
}

func materialize(candidates []candidate, frontier map[string]bool) ([]affected.Unit, map[string]bool) {
	sort.Slice(candidates, func(left, right int) bool {
		if candidates[left].priority != candidates[right].priority {
			return candidates[left].priority < candidates[right].priority
		}
		return candidates[left].unit.ID < candidates[right].unit.ID
	})
	claimed := shareMemberships(candidates)
	modules := make(map[string][]string, len(candidates))
	for _, candidate := range candidates {
		modules[candidate.module] = append(modules[candidate.module], candidate.unit.ID)
	}
	units := make([]affected.Unit, 0, len(candidates))
	for _, candidate := range candidates {
		edges := make(map[string]bool, len(candidate.rawImports))
		for module := range candidate.rawImports {
			// SATS-V0-764: an ambiguous module gets an edge to every
			// candidate below, so it hides no reader and raises nothing.
			targets := modules[module]
			for _, target := range targets {
				if target != candidate.unit.ID {
					edges[target] = true
				}
			}
		}
		candidate.unit.Imports = sortedKeys(edges)
		candidate.unit.Frontier = sortedKeys(candidate.frontier)
		units = append(units, candidate.unit)
	}
	sort.Slice(units, func(left, right int) bool { return units[left].ID < units[right].ID })
	return units, claimed
}

func detectExternalHarnesses(root *affected.Source, metadata []string, frontier map[string]bool) {
	for _, relative := range metadata {
		base := strings.ToLower(path.Base(relative))
		if strings.HasSuffix(base, ".yaml") || strings.HasSuffix(base, ".yml") {
			if strings.Contains(strings.ToLower(relative), "maestro") {
				frontier[FrontierMaestroExternal] = true
			}
			continue
		}
		if !appiumManifest(base) {
			continue
		}
		body, err := root.Read(relative)
		if err == nil && strings.Contains(strings.ToLower(string(body)), "appium") {
			frontier[FrontierAppiumExternal] = true
		}
	}
	maestroRoot := ".maestro"
	entries := 0
	_ = root.Walk(maestroRoot, func(current string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		entries++
		if entries > affected.MaxWalkEntries {
			frontier[FrontierMaestroExternal] = true
			return fs.SkipAll
		}
		if entry.Type()&fs.ModeSymlink != 0 || entry.Type().IsRegular() && (strings.HasSuffix(entry.Name(), ".yaml") || strings.HasSuffix(entry.Name(), ".yml")) {
			frontier[FrontierMaestroExternal] = true
		}
		return nil
	})
}

func metadataFile(name string) bool {
	lower := strings.ToLower(name)
	return name == "Package.swift" || name == "project.pbxproj" || strings.HasSuffix(name, ".xcscheme") ||
		strings.HasSuffix(lower, ".yaml") || strings.HasSuffix(lower, ".yml") || appiumManifest(lower)
}

func appiumManifest(name string) bool {
	switch name {
	case "package.json", "pyproject.toml", "requirements.txt", "pom.xml", "build.gradle", "build.gradle.kts", "gemfile", "packages.config", "composer.json", "appium.yml", "appium.yaml", ".appiumrc":
		return true
	default:
		return strings.HasSuffix(name, ".csproj") || strings.HasSuffix(name, ".fsproj")
	}
}

func joinRelative(base, value string) string {
	joined := path.Clean(path.Join(base, value))
	if joined == "." {
		return "."
	}
	return strings.TrimPrefix(joined, "./")
}

func hasPathPrefix(value string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if value == prefix || strings.HasPrefix(value, prefix+"/") {
			return true
		}
	}
	return false
}

func filterPaths(values []string, keep func(string) bool) []string {
	filtered := make([]string, 0, len(values))
	for _, value := range values {
		if keep(value) {
			filtered = append(filtered, value)
		}
	}
	return filtered
}

func uniqueSorted(values []string) []string {
	set := make(map[string]bool, len(values))
	for _, value := range values {
		if value != "" {
			set[value] = true
		}
	}
	return sortedKeys(set)
}

func sortedKeys[Value any](values map[string]Value) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// manifestMutated reports whether the manifest changes the package or a
// declared value after its declaration, for example
// `package.targets.append(...)` or `extra.dependencies = ["Core"]`
// (SATS-V0-764): the scan reads only the declarations.
func manifestMutated(code string) bool {
	if memberMutationPattern.MatchString(code) {
		return true
	}
	for _, member := range []string{"package.targets", "package.dependencies", "package.products", ".dependencies.append", ".dependencies +="} {
		if strings.Contains(code, member) {
			return true
		}
	}
	return false
}

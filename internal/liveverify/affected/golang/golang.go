// Package golang is the Go implementation of the affected-selection language
// seam.
//
// A unit is one directory of Go files, which is exactly one Go package. Import
// edges are read from source text with the standard parser in imports-only
// mode; the Go toolchain is never executed, so the graph can be rebuilt on a
// dirty worktree with no build cache and no module download.
//
// The observed modules are the root module, or every module a root go.work
// lists. Each module is walked under its own module path, so a unit identity is
// always an import path and an edge between two workspace modules resolves the
// same way an edge inside one module does.
package golang

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"io/fs"
	"maps"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"

	"github.com/Beamfall/corvint/internal/cem/gomodpath"
	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// Frontier reasons this plugin can raise.
const (
	// FrontierBuildConstraint reports a package with a file under a //go:build
	// constraint or a GOOS/GOARCH file-name suffix. Every variant's imports
	// are edges here, so the closure is a superset of each variant's; the
	// reason is the unit's own and bears only on a plan with a dirty path in
	// the package's directory or an ancestor, where its files, go.mod and
	// build configuration live and its variant set can change; a change
	// elsewhere reaches every variant through the same union edges, and one
	// run exercises the same host variant whatever it selects (AFP-V0-580 as
	// amended by TSP-V0-001).
	FrontierBuildConstraint = "go:build-constraint-variants"
	// FrontierUnparsedSource reports a file the parser rejected.
	FrontierUnparsedSource = "go:unparsed-source"
	// FrontierCgo reports cgo, whose C side carries edges Go source cannot show.
	FrontierCgo = "go:cgo-frontier"
	// FrontierModulePath reports that an observed module's path could not be
	// read, which makes every import into that module unresolvable. In a tree
	// with no module at all it is the entry of each package outside one
	// (AFP-V0-900), so it bears only on a plan that reaches that package.
	FrontierModulePath = "go:module-path-unresolved"
	// FrontierNestedModule reports a go.mod below the root that no go.work use
	// directive lists and whose manifest does not rule out an import of an
	// observed module. Its packages belong to a module path this plugin did not
	// observe, so they are absent from the graph (V1-0867).
	FrontierNestedModule = "go:nested-module-frontier"
	// FrontierIncludedDirectoryWalkBounded reports an opted-in build directory
	// whose independent entry bound was exhausted.
	FrontierIncludedDirectoryWalkBounded = "go:included-directory-walk-bounded"
	// FrontierWorkspaceModuleOutsideRoot reports a go.work use directive that
	// names a directory outside the root. That module cannot be observed, so
	// its packages and every import edge into them are absent from the graph.
	FrontierWorkspaceModuleOutsideRoot = "go:workspace-module-outside-root"
	// FrontierWorkspaceUnparsed reports a root go.work the strict manifest
	// reader refuses. Its use set is unknown, so only the root module is
	// observed and every other module's packages are absent (AFP-V0-190).
	FrontierWorkspaceUnparsed = "go:workspace-unparsed"
	// FrontierSymlinkedSource is the unit frontier of a package with a
	// symlinked .go file whose target this plugin cannot attribute: one that
	// does not resolve to a regular .go file inside the root, or lies in a
	// directory outside the package's module or one the go tool ignores. The
	// build compiles that target, so an edge the graph cannot show may reach
	// the package (TSP-V0-721).
	FrontierSymlinkedSource = "go:symlinked-source-unattributed"
)

// maxPathTokens bounds one package's distinct path tokens. A package over it
// keeps none and is marked PathTokensBounded (AFP-V0-021); tests lower it.
var maxPathTokens = affected.MaxPathsPerUnit

// The path-token lexicon of tools/gate-affected-select (AFP-V0-012): printf
// verbs are removed, then every run of path characters is one token.
var printfVerb = regexp.MustCompile(`%[-+# 0-9.*]*[a-zA-Z%]`)

// module is one go.mod directory. Listed modules are observed; an unlisted one
// is a frontier. Path is empty when the manifest declares no readable module
// path, and unit identities then fall back to repository-relative directories.
type module struct {
	dir    string
	path   string
	listed bool
	// absent marks the root of a tree that has no module (AFP-V0-900).
	absent bool
}

// Language observes Go packages under one module root.
type Language struct{}

// New returns the Go language plugin.
func New() Language { return Language{} }

// Name is the plugin namespace.
func (Language) Name() string { return "go" }

// WorkspaceOutsideRootRoute is the route AFP-V0-761 names for
// FrontierWorkspaceModuleOutsideRoot: affected plans one checkout, so the
// sibling is planned in its own checkout and the edges between the two are
// the cross-repository route's declared relations.
const WorkspaceOutsideRootRoute = "affected plans one repository root and does not follow a go.work use outside it: run corvint affected in that module's own checkout for its change, and declare its Go API relations to this repository for corvint breakage --manifest (BKM-V0) to see which dependents here a sibling change touches"

// FrontierRoute names the supported route past a frontier reason
// (AFP-V0-761), or nothing.
func (Language) FrontierRoute(reason string) string {
	if reason == FrontierWorkspaceModuleOutsideRoot {
		return WorkspaceOutsideRootRoute
	}
	return ""
}

// ReadsAnyPath reports that Go units carry path tokens and rule (d) reads, so a
// unit this plugin could not observe may read any dirty path (V1-0289).
func (Language) ReadsAnyPath() bool { return true }

// Owns reports whether a path is Go source text. A file below a testdata
// directory is fixture data, which the go tool never builds, so a change to it
// is an unowned data path rather than a package source. Owns sees only the
// repository-relative path, so it also disowns an unindexed file of a workspace
// module that lies below testdata; the plan is UNKNOWN either way.
func (Language) Owns(relative string) bool {
	return strings.HasSuffix(relative, ".go") && !inTestdata(relative)
}

// Units observes every Go package in the repository rooted at root: the root
// module alone, or every module a root go.work lists.
func (language Language) Units(ctx context.Context, root string) (affected.Result, error) {
	return language.UnitsSource(affected.DiskSourceContext(ctx, root))
}

// includedDirectories admits first-party build directories and hidden source
// directories (the "." marker, AZU-V0-005) through the bounded source walk.
var includedDirectories = []string{"build", "dist", "target", "."}

// hiddenSourcePath reports a path below a directory whose name starts with
// `.` or `_`: source the hidden-directory marker newly admits (AZU-V0-005).
func hiddenSourcePath(relative string) bool {
	directory := path.Dir(relative)
	if directory == "." {
		return false
	}
	for _, component := range strings.Split(directory, "/") {
		if strings.HasPrefix(component, ".") || strings.HasPrefix(component, "_") {
			return true
		}
	}
	return false
}

// packageSourceFiles is the single Go source walk that graph construction and
// HiddenSourcePaths share. Only the strict core declaration parser may exclude
// hidden output; an invalid declaration holds nothing.
func packageSourceFiles(root *affected.Source) (files, manifests []string, bounded bool, err error) {
	declared := affected.DeclaredNonSourceHolds(root)
	named := func(name string) bool { return strings.HasSuffix(name, ".go") || name == "go.mod" }
	claim := func(relative, name string) bool {
		return named(name) &&
			!(hiddenSourcePath(relative) && declared(relative))
	}
	observed, bounded, err := root.FilesIncluding(claim, includedDirectories...)
	if err != nil {
		return nil, nil, false, err
	}
	// AFP-V0-008, V1-5793, V1-5822: a bounded subtree, such as a warm SwiftPM
	// `.build` or a cache below a hidden directory, hides Go only if some
	// file this walk did not observe is named like Go source. An unbounded
	// name-only walk that finds none proves the view exact; any finding or
	// failure keeps the frontier.
	if bounded {
		complete, completeErr := root.IncludedNamesComplete(named, claim, observed, includedDirectories...)
		if completeErr != nil {
			return nil, nil, false, completeErr
		}
		bounded = !complete
	}
	for _, relative := range observed {
		if path.Base(relative) == "go.mod" {
			manifests = append(manifests, relative)
		} else {
			files = append(files, relative)
		}
	}
	return files, manifests, bounded, nil
}

// HiddenSourcePaths is the Go source below a `.` or `_` directory that this
// plugin indexes and `./...` skips (AZU-V0-005): the same bounded walk and
// declared non-source filter as UnitsSource, outside testdata, sorted. A
// session runner with no graph universe uses it to confirm that `go test
// ./...` skips no Go source (AZU-V0-9923). A bounded walk is an error,
// because it cannot show that the set is complete.
func HiddenSourcePaths(root *affected.Source) ([]string, error) {
	observed, _, bounded, err := packageSourceFiles(root)
	if err != nil {
		return nil, err
	}
	if bounded {
		return nil, errors.New(FrontierIncludedDirectoryWalkBounded)
	}
	hidden := []string{}
	var declared func(string) bool
	for _, relative := range observed {
		if !hiddenSourcePath(relative) || ignoredByGo(path.Dir(relative)) {
			continue
		}
		if declared == nil {
			declared = affected.DeclaredNonSourceHolds(root)
		}
		if !declared(relative) {
			hidden = append(hidden, relative)
		}
	}
	return hidden, nil
}

// UnitsSource reads only the explicitly supplied source universe.
func (language Language) UnitsSource(root *affected.Source) (affected.Result, error) {
	frontier := map[string]bool{}
	files, manifests, includedDirectoryBounded, err := packageSourceFiles(root)
	if err != nil {
		return affected.Result{}, err
	}
	if includedDirectoryBounded {
		frontier[FrontierIncludedDirectoryWalkBounded] = true
	}
	if len(files) == 0 && len(manifests) == 0 {
		_, statErr := root.Stat("go.work")
		if errors.Is(statErr, fs.ErrNotExist) {
			return affected.Result{Frontier: sortedKeys(frontier)}, nil
		}
		if statErr != nil {
			return affected.Result{}, statErr
		}
	}
	modules, evidence, err := observeModules(root, manifests, frontier)
	if err != nil {
		return affected.Result{}, err
	}
	directories, owners := groupByDirectory(files, modules)
	units := make([]affected.Unit, 0, len(directories))
	unitDirectories := make([]string, 0, len(directories))
	contingents := make([][]contingentRead, 0, len(directories))
	commands := make(map[string]string)
	imports := make(map[string]map[string]bool, len(directories))
	testImports := make(map[string]map[string]bool, len(directories))
	ordered := sortedKeys(directories)
	observedDirectories := language.observeDirectories(root, owners, directories, ordered, packageDirectories(ordered, manifests))
	embedding := make(map[int]directoryEmbeds)
	for offset, directory := range ordered {
		observation := observedDirectories[offset]
		for reason := range observation.frontier {
			frontier[reason] = true
		}
		unit, importPaths, testImportPaths, err := observation.unit, observation.imports, observation.testImports, observation.err
		if err != nil {
			return affected.Result{}, err
		}
		if unit.ID == "" {
			continue
		}
		units = append(units, unit)
		unitDirectories = append(unitDirectories, directory)
		contingents = append(contingents, observation.contingent)
		if len(observation.embeds.production)+len(observation.embeds.tests) != 0 {
			embedding[len(units)-1] = observation.embeds
		}
		if observation.command {
			commands[directory] = unit.ID
		}
		imports[unit.ID] = importPaths
		testImports[unit.ID] = testImportPaths
	}
	observedUnits := len(units)
	if err := resolveEmbeds(root, units, unitDirectories, embedding, manifests); err != nil {
		return affected.Result{}, err
	}
	for _, dependent := range dependentModuleUnits(root, files, modules, evidence, frontier) {
		if _, taken := imports[dependent.unit.ID]; taken {
			frontier[FrontierNestedModule] = true
			continue
		}
		units = append(units, dependent.unit)
		imports[dependent.unit.ID] = dependent.imports
	}
	resolve(units, imports, testImports, modulePaths(modules))
	applyReadScopes(root, units[:observedUnits], unitDirectories, frontier)
	listed := goListUnits(root, units[:observedUnits], unitDirectories, owners)
	applyContingentReads(units[:observedUnits], contingents, listed)
	applyGatedLocators(root, units[:observedUnits], unitDirectories, frontier)
	applyBinaryExecs(root, units[:observedUnits], unitDirectories, owners, commands, frontier, listed)
	// A read this plugin tolerates (an unparsed file, an invalid declaration)
	// may be an immutable source's fatal failure; surface it rather than a
	// partial unit set (V1-1416, DLT-V0-002).
	if err := root.Err(); err != nil {
		return affected.Result{}, err
	}
	unobserved := unobservedModules(evidence, modules)
	return affected.Result{Units: units, Frontier: sortedKeys(frontier), Unobserved: unobserved, Runnable: runnableModules(root, evidence, unobserved)}, nil
}

// runnableModules lists the unobserved nested modules that no observed
// module builds (AFP-V0-650): the AFP-V0-031 evidence closed the frontier,
// or left it open only in the dependent direction (AFP-V0-582). The module's
// own `go test ./...`, run from its directory, then covers every change to
// its files. A module the observed side requires or replaces, one whose
// manifest cannot be read and parsed, one under a go.work, one judged
// while an observed manifest is unreadable, or one another unlisted module
// draws in through a directory replacement (or judged while a nested
// manifest that could do so is unreadable) is not runnable and keeps the
// AFP-V0-191 unobserved-directory frontier.
func runnableModules(root *affected.Source, evidence []nestedModule, unobserved []string) []string {
	directories := make([]string, 0, len(unobserved))
	for _, judged := range evidence {
		directory := path.Dir(judged.Manifest)
		// go test ./... stops at nested go.mod files. A skipped checkout
		// cannot certify coverage of an explicit change beneath it.
		if root.SkippedCheckout(directory) {
			continue
		}
		if (judged.Open == "" || judged.Dependent) && judged.Drawn == "" && slices.Contains(unobserved, directory) {
			directories = append(directories, directory)
		}
	}
	sort.Strings(directories)
	return slices.Compact(directories)
}

// resolveEmbeds sets each embedding unit's production and test EmbedFiles
// separately (AFP-V0-3350) from its directives'
// patterns against every file the walk lists (AFP-V0-600). The listing is the
// same shared walk the Go files came from, so a file the walk skips is never
// claimed and stays owned by none.
func resolveEmbeds(root *affected.Source, units []affected.Unit, unitDirectories []string, embedding map[int]directoryEmbeds, manifests []string) error {
	if len(embedding) == 0 {
		return nil
	}
	moduleRoots := make(map[string]bool, len(manifests))
	for _, manifest := range manifests {
		moduleRoots[path.Dir(manifest)] = true
	}
	// AZU-V0-005: only actual embed targets claim a walked filename. Hidden
	// metadata outside every pattern need not be representable as evidence.
	files, _, err := root.FilesIncluding(func(relative, _ string) bool {
		for offset, patterns := range embedding {
			// An embed pattern cannot name a file outside its package
			// directory (the same prefix embedTargets uses), so skip it.
			if directory := unitDirectories[offset]; directory != "." && !strings.HasPrefix(relative, directory+"/") {
				continue
			}
			if len(embedTargets(unitDirectories[offset], patterns.production, []string{relative}, moduleRoots)) != 0 ||
				len(embedTargets(unitDirectories[offset], patterns.tests, []string{relative}, moduleRoots)) != 0 {
				return true
			}
		}
		return false
	}, includedDirectories...)
	if err != nil {
		return err
	}
	sort.Strings(files)
	for offset, patterns := range embedding {
		if targets := embedTargets(unitDirectories[offset], patterns.production, files, moduleRoots); len(targets) <= affected.MaxPathsPerUnit {
			units[offset].EmbedFiles = targets
		}
		if targets := embedTargets(unitDirectories[offset], patterns.tests, files, moduleRoots); len(targets) <= affected.MaxPathsPerUnit {
			units[offset].TestEmbedFiles = targets
		}
	}
	return nil
}

// unobservedModules lists the nested module directories whose files no unit
// declares (AFP-V0-191): every unlisted module below the root that contains no
// observed module. The root and a directory holding an observed module are
// left out, since an unindexed file there may belong to an observed module.
func unobservedModules(evidence []nestedModule, modules map[string]module) []string {
	directories := make([]string, 0, len(evidence))
	for _, judged := range evidence {
		directory := path.Dir(judged.Manifest)
		if directory == "." {
			continue
		}
		holdsObserved := false
		for _, owner := range modules {
			if owner.listed && (owner.dir == directory || strings.HasPrefix(owner.dir, directory+"/")) {
				holdsObserved = true
				break
			}
		}
		if !holdsObserved {
			directories = append(directories, directory)
		}
	}
	sort.Strings(directories)
	return slices.Compact(directories)
}

// directoryEmbeds keeps production and test directives separate (AFP-V0-3350).
type directoryEmbeds struct {
	production, tests []string
}

// directoryObservation is one observeDirectory result with the frontier
// reasons that directory raised.
type directoryObservation struct {
	unit                 affected.Unit
	imports, testImports map[string]bool
	frontier             map[string]bool
	command              bool
	// embeds holds separately scoped //go:embed patterns.
	embeds directoryEmbeds
	// contingent holds the location-source reads that wait for the go list
	// proof (AFP-V0-3664).
	contingent []contingentRead
	err        error
}

// observeDirectories observes every directory in order. A disk source reads
// files concurrently, so its directories are observed by a bounded pool; each
// result lands at its directory's offset and the caller merges them in order,
// so the units, edges and frontier are those of the serial pass.
func (language Language) observeDirectories(root *affected.Source, owners map[string]module, directories map[string][]string, ordered, packages []string) []directoryObservation {
	observations := make([]directoryObservation, len(ordered))
	aliases := &readKindAliases{}
	observe := func(offset int) {
		directory := ordered[offset]
		observation := &observations[offset]
		observation.frontier = map[string]bool{}
		observation.unit, observation.imports, observation.testImports, observation.command, observation.embeds, observation.err = language.observeDirectory(root, owners[directory], directory, directories[directory], packages, observation.frontier, aliases, &observation.contingent)
	}
	workers := min(runtime.GOMAXPROCS(0), observeWorkers, len(ordered))
	if !root.ConcurrentReads() || workers < 2 {
		for offset := range ordered {
			observe(offset)
		}
		return observations
	}
	var next atomic.Int64
	var pending sync.WaitGroup
	for range workers {
		pending.Add(1)
		go func() {
			defer pending.Done()
			for offset := int(next.Add(1)) - 1; offset < len(ordered); offset = int(next.Add(1)) - 1 {
				observe(offset)
			}
		}()
	}
	pending.Wait()
	return observations
}

// observeWorkers bounds the directories observed at once.
const observeWorkers = 8

// observeDirectory turns one directory of Go files into one unit plus the raw
// import path sets its non-test files and its test files declare, and reports
// whether a non-test file declares package main (a command, AFP-V0-037). It
// also returns production and test //go:embed patterns separately; a
// file whose directives do not parse contributes none (AFP-V0-600).
func (Language) observeDirectory(root *affected.Source, owner module, directory string, files, packages []string, frontier map[string]bool, aliases *readKindAliases, contingent *[]contingentRead) (affected.Unit, map[string]bool, map[string]bool, bool, directoryEmbeds, error) {
	sources := make([]string, 0, len(files))
	tests := make([]string, 0, len(files))
	importPaths := make(map[string]bool, 16)
	testImportPaths := make(map[string]bool, 16)
	names := make(map[string]bool, 16)
	globs := make(map[string]bool)
	embeds, testEmbeds, constrained, command := false, false, false, false
	var patterns directoryEmbeds
	var reads unboundedReads
	var leafReads []string
	var kindReads unboundedReads
	var kindLeafReads []string
	var sourceReads []sourceRead
	moves := false
	linkListings := map[string][]fs.DirEntry{}
	fileSet := token.NewFileSet()
	// The disk walk drops a symlinked .go file, though the build compiles its
	// target as one of this package's files: read the target under the link's
	// name and depend on the target's own package (TSP-V0-721).
	targets, unattributed, linked := linkedSources(root, owner, directory)
	files = append(slices.Clip(files), slices.Sorted(maps.Keys(targets))...)
	for _, relative := range files {
		readPath := relative
		if target, ok := targets[relative]; ok {
			readPath = target
		}
		body, err := root.Read(readPath)
		if err != nil {
			frontier[FrontierUnparsedSource] = true
			continue
		}
		// A variant is a file only some builds compile: a //go:build line or
		// a GOOS/GOARCH file-name suffix (AFP-V0-580).
		constrained = constrained || hasPlatformSuffix(relative) || hasBuildConstraint(body)
		file, err := parser.ParseFile(fileSet, relative, body, parser.ImportsOnly)
		if err != nil {
			frontier[FrontierUnparsedSource] = true
			continue
		}
		isTest := strings.HasSuffix(relative, "_test.go")
		command = command || (!isTest && file.Name.Name == "main")
		if bytes.Contains(body, []byte(embedDirective)) {
			target := &patterns.production
			if isTest {
				testEmbeds = true
				target = &patterns.tests
			} else {
				embeds = true
			}
			if parsed, ok := embedPatterns(body); ok && validEmbedPatterns(parsed) {
				*target = append(*target, parsed...)
			} else {
				// Invalid test directives are as uncertain as production ones.
				frontier[FrontierUnparsedSource] = true
			}
		}
		declared := importPaths
		if isTest {
			declared = testImportPaths
		}
		for _, spec := range file.Imports {
			value, unquoteErr := strconv.Unquote(spec.Path.Value)
			if unquoteErr != nil {
				frontier[FrontierUnparsedSource] = true
				continue
			}
			if value == "C" {
				frontier[FrontierCgo] = true
				continue
			}
			declared[value] = true
		}
		scan := pathTokens(body[importsEnd(fileSet, file):], owner.path, file.Imports)
		kinds := testReadKinds(relative, body)
		if len(kinds) > 0 {
			targets, complete := aliases.read(root)
			if !complete {
				kinds = nil
			} else {
				for _, target := range targets {
					globs[target] = true
				}
			}
		}
		for _, glob := range kinds {
			globs[glob] = true
		}
		fileReads, fileLeafReads := &reads, &leafReads
		if len(kinds) > 0 {
			fileReads, fileLeafReads = &kindReads, &kindLeafReads
		}
		moves = moves || scan.movesDirectory
		if scan.err != nil && !ignoredByGo(directory) {
			frontier[FrontierUnparsedSource] = true
			reads.mark(relative+" does not tokenize", isTest)
		}
		for _, call := range scan.calls {
			if kinds == nil || len(kinds) > 0 {
				fileReads.mark(relative+" calls "+call, isTest)
			}
		}
		for _, glob := range literalGlobs(directory, body, file.Imports) {
			globs[glob] = true
		}
		for _, name := range scan.tokens {
			if !scan.fixtureOnly(name, isTest) && (kinds == nil || len(kinds) > 0) {
				// AFP-V0-9450: a literal can cross directory or file aliases.
				// Keep the written token as well as every resolved dependency.
				if links, uncertain := literalLinks(root, directory, name, linkListings); uncertain {
					fileReads.mark(relative+" has an unresolved symbolic-link read", isTest)
				} else {
					for _, target := range links {
						pattern := literalLinkGlob(target)
						globs[pattern] = true
						// A literal may name a directory consumed by ReadDir/Walk.
						// Keep its descendants as the ordinary literal rule does.
						if target == "." {
							pattern = ""
						}
						globs[pattern+"/**"] = true
					}
				}
			}
			if !scan.fixtureOnly(name, isTest) {
				names[name] = true
			}
			reason := escapesPackage(directory, name, isTest)
			switch {
			case kinds != nil && len(kinds) == 0:
			case reason == "":
			case leafPattern(directory, name, isTest, packages):
				*fileLeafReads = append(*fileLeafReads, relative+" "+reason)
			default:
				fileReads.mark(relative+" "+reason, isTest)
			}
		}
		// A location source is marked after every literal and locator reason
		// of the unit, so a unit those already hold keeps naming them
		// (AFP-V0-3663). A source whose only unproven use is the directory of
		// a command waits for the go list proof (AFP-V0-3664,
		// applyContingentReads). A source is no lexical reason, so a
		// `fixtures` declaration (AFP-V0-9005) keeps it; under `.go go.mod`
		// (AFP-V0-9000) it is one of the file's reasons the declared globs
		// replace (AFP-V0-3660).
		every, everyDotted := qualifiedImports(file.Imports, func(string) bool { return true })
		uses := locationSourceUses(body, every, everyDotted)
		for _, source := range sortedKeys(uses) {
			reason := relative + " " + locationSourceReason(source)
			if kinds != nil || locationHolds(uses[source]) {
				sourceReads = append(sourceReads, sourceRead{target: fileReads, reason: reason, test: isTest})
				continue
			}
			read := contingentRead{reason: reason, relative: relative, test: isTest}
			for _, use := range uses[source] {
				read.commands = append(read.commands, use.Commands...)
			}
			*contingent = append(*contingent, read)
		}
		if isTest {
			tests = append(tests, relative)
			continue
		}
		sources = append(sources, relative)
	}
	// A leaf pattern reaches only the package directory while the package's
	// commands run there: a package that moves the working directory keeps
	// rule (d) for it (AFP-V0-2542).
	if moves {
		for _, reason := range leafReads {
			reads.mark(reason, true)
		}
		for _, reason := range kindLeafReads {
			kindReads.mark(reason, true)
		}
	}
	for _, read := range sourceReads {
		read.target.mark(read.reason, read.test)
	}
	if len(sources) == 0 && len(tests) == 0 {
		return affected.Unit{}, nil, nil, false, directoryEmbeds{}, nil
	}
	sort.Strings(sources)
	sort.Strings(tests)
	bounded := len(names) > maxPathTokens || len(globs) > maxPathTokens
	if bounded {
		// AFP-V0-9000: suppress lexical reads only while the complete
		// package dependency union survives, including other files' globs.
		if kindReads.reason != "" {
			reads.mark(kindReads.reason, true)
		}
		names, globs = nil, nil
	}
	for link, target := range targets {
		dependency := linkedImportPath(owner, directory, target)
		switch {
		case dependency == "":
		case strings.HasSuffix(link, "_test.go"):
			testImportPaths[dependency] = true
		default:
			importPaths[dependency] = true
		}
	}
	var unitFrontier []string
	var frontierBears string
	if constrained {
		unitFrontier = []string{FrontierBuildConstraint}
		frontierBears = affected.FrontierBearsOnOwnFiles
		// A symlinked .go file compiles a target outside this directory, so
		// the unit's own files are not all here: the frontier bears on every
		// plan, as it does when the directory cannot be listed (TSP-V0-002).
		if linked {
			frontierBears = ""
		}
	}
	if unattributed {
		unitFrontier = append(unitFrontier, FrontierSymlinkedSource)
		frontierBears = ""
	}
	if owner.absent {
		unitFrontier = append(unitFrontier, FrontierModulePath)
		frontierBears = ""
	}
	// A command's root locator reaches every unit that runs the command; a
	// rule (d) chain skips only the build-only edges of `go vet` and `go
	// list` (AFP-V0-2951).
	return affected.Unit{ID: unitID(owner, directory), Sources: sources, Tests: tests, PathTokens: sortedKeys(names), PathGlobs: globSlice(globs), PathTokensBounded: bounded, Embeds: embeds, TestEmbeds: testEmbeds, UnboundedReads: reads.reason, LocatesRoot: reads.locatesRoot, Frontier: unitFrontier, FrontierBears: frontierBears}, importPaths, testImportPaths, command, patterns, nil
}

// linkedSources maps each symlinked .go entry of directory whose target it can
// attribute to that target's repository-relative path, and reports whether any
// entry is unattributable (a listing failure, a target that is not a regular
// .go file inside the root, or one in a directory the go tool ignores or outside
// owner's module) and whether directory holds any such link (TSP-V0-721).
func linkedSources(root *affected.Source, owner module, directory string) (map[string]string, bool, bool) {
	links, err := root.LinkedEntries(directory, func(name string) bool { return strings.HasSuffix(name, ".go") })
	if err != nil {
		return nil, true, true
	}
	targets := make(map[string]string, len(links))
	unattributed := false
	for _, link := range links {
		target, ok := root.LinkTarget(link)
		if !ok || !strings.HasSuffix(target, ".go") || ignoredByGo(path.Dir(target)) || !inModule(path.Dir(target), owner.dir) {
			unattributed = true
			continue
		}
		targets[link] = target
	}
	return targets, unattributed, len(links) > 0
}

// linkedImportPath is the import path of the package holding a symlink's
// target, or "" when the target lies in the linking directory itself, whose
// unit already owns it.
func linkedImportPath(owner module, directory, target string) string {
	targetDirectory := path.Dir(target)
	if targetDirectory == directory {
		return ""
	}
	return strings.TrimPrefix(unitID(owner, targetDirectory), "go:")
}

// inModule reports whether directory lies in the module rooted at moduleDir.
func inModule(directory, moduleDir string) bool {
	return moduleDir == "." || directory == moduleDir || strings.HasPrefix(directory, moduleDir+"/")
}

// platformNames are the GOOS and GOARCH values a file-name suffix constrains
// to (go/build's syslist).
var platformNames = map[string]bool{
	"aix": true, "android": true, "darwin": true, "dragonfly": true, "freebsd": true, "hurd": true,
	"illumos": true, "ios": true, "js": true, "linux": true, "nacl": true, "netbsd": true,
	"openbsd": true, "plan9": true, "solaris": true, "wasip1": true, "windows": true, "zos": true,
	"386": true, "amd64": true, "amd64p32": true, "arm": true, "armbe": true, "arm64": true,
	"arm64be": true, "loong64": true, "mips": true, "mipsle": true, "mips64": true,
	"mips64le": true, "mips64p32": true, "mips64p32le": true, "ppc": true, "ppc64": true,
	"ppc64le": true, "riscv": true, "riscv64": true, "s390": true, "s390x": true, "sparc": true,
	"sparc64": true, "wasm": true,
}

// hasPlatformSuffix reports a file name the go tool builds only for some
// GOOS or GOARCH: one whose stem, past its first "_" and without a "_test"
// suffix, ends "_GOOS", "_GOARCH" or "_GOOS_GOARCH" (go/build's
// goodOSArchFile). Such a file is a variant as a //go:build line makes one.
func hasPlatformSuffix(relative string) bool {
	stem := strings.TrimSuffix(path.Base(relative), ".go")
	underscore := strings.Index(stem, "_")
	if underscore < 0 {
		return false
	}
	parts := strings.Split(stem[underscore:], "_")
	if last := len(parts) - 1; last > 0 && parts[last] == "test" {
		parts = parts[:last]
	}
	return len(parts) > 1 && platformNames[parts[len(parts)-1]]
}

// globSlice is the sorted globs, nil when there are none, so a unit without
// one keeps its graph digest.
func globSlice(globs map[string]bool) []string {
	if len(globs) == 0 {
		return nil
	}
	return sortedKeys(globs)
}

// ignoredByGo reports fixture directories that cannot hold indexed packages.
// Dot and underscore packages are explicitly addressed source (AZU-V0-005).
func ignoredByGo(directory string) bool { return inTestdata(directory) }

// importsEnd is the byte offset just past a file's import declarations, which
// are the only declarations an imports-only parse keeps. An import path is an
// edge, never a path token.
func importsEnd(fileSet *token.FileSet, file *ast.File) int {
	end := file.Name.End()
	for _, decl := range file.Decls {
		end = decl.End()
	}
	return fileSet.Position(end).Offset
}

// fileScan is what one lexing pass over a file's body after its imports
// yields: its path tokens, its root-locating calls, and any lexical error.
// fixture holds each token that only literals on a line carrying
// FixturePathMarker hold (AFP-V0-551). movesDirectory reports a change of the
// working directory a command runs in (directoryMove, AFP-V0-2542).
type fileScan struct {
	tokens         []string
	calls          []string
	err            error
	fixture        map[string]bool
	movesDirectory bool
}

// FixturePathMarker is the per-literal fixture marker of ASD-V0-895: a test
// file's string literal that starts or ends on a line carrying this comment is
// a path written into or compared against a temporary repository and names no
// read. A token only such literals of a test file hold is no path token of the
// unit, so it selects no PATH_LITERAL_READER (AFP-V0-551); a token any
// unmarked literal of the file also holds stays, and the marked literal still
// counts toward the unit's unbounded-read reasons.
const FixturePathMarker = "//corvint:fixture-path"

// fixtureOnly reports whether a test file's token is one fileScan.fixture
// holds.
func (scan fileScan) fixtureOnly(name string, isTest bool) bool {
	return isTest && scan.fixture[name]
}

// pathTokens lexes body for the path tokens of every string literal, with the
// owning module's import path rewritten to a path anchored at that module's
// directory (AFP-V0-021, the AFP-V0-012 lexicon), and for calls of a
// root-locating function under the local name the file's imports gave it
// (AFP-V0-012 rule (d)).
func pathTokens(body []byte, modulePath string, imports []*ast.ImportSpec) fileScan {
	aliases, dotImported := rootLocatorImports(imports)
	joins, _ := qualifiedImports(imports, func(importPath string) bool {
		_, join := pathJoinFuncs[importPath]
		return join
	})
	comparisonOnly, joined, components := comparisonOnlyLocators(body, aliases, joins)
	// AFP-V0-9810: a literal joined only to a test-scoped temporary root
	// names a fixture outside every checkout, not a repository read.
	every, _ := qualifiedImports(imports, func(string) bool { return true })
	for offset := range tempJoinComponents(body, every) {
		if components == nil {
			components = map[int]bool{}
		}
		components[offset] = true
	}
	metadata := testMetadataLiterals(body, imports)
	var scan fileScan
	// A bounded join's root-anchored token names what the join reads
	// (AFP-V0-2950); it is no literal, so no fixture marker applies to it.
	scan.tokens = append(scan.tokens, joined...)
	var lexer scanner.Scanner
	source := token.NewFileSet().AddFile("", -1, len(body))
	lexer.Init(source, body, func(_ token.Position, message string) { scan.err = errors.New(message) }, scanner.ScanComments)
	previous := [2]lexicalToken{}
	var literals []scannedLiteral
	var markers map[int]bool
	// Most files have no fixture marker. Retain per-literal locations only
	// when a marker could occur; the lexer still decides which are comments.
	// The scanner strips carriage returns from comments, so a raw-byte miss
	// cannot rule out a marker when the body contains a carriage return.
	fixtures := bytes.Contains(body, []byte(FixturePathMarker)) || bytes.IndexByte(body, '\r') >= 0
	var move directoryMove
	for {
		position, kind, text := lexer.Scan()
		if kind == token.EOF {
			scan.fixture = fixtureTokens(literals, markers)
			scan.movesDirectory = move.moved
			return scan
		}
		if kind == token.COMMENT {
			if strings.TrimSpace(text) == FixturePathMarker {
				if markers == nil {
					markers = map[int]bool{}
				}
				markers[source.Line(position)] = true
			}
			continue
		}
		move.observe(kind, text)
		if kind == token.IDENT && !comparisonOnly[source.Offset(position)] {
			scan.calls = append(scan.calls, rootLocatorCall(previous, text, aliases, dotImported)...)
		}
		previous = [2]lexicalToken{previous[1], {kind: kind, text: text}}
		if kind != token.STRING {
			continue
		}
		value, err := strconv.Unquote(text)
		if err != nil || components[source.Offset(position)] || metadata[source.Offset(position)] {
			continue
		}
		start := len(scan.tokens)
		scan.tokens = appendLiteralTokens(scan.tokens, value, modulePath)
		if fixtures {
			literals = append(literals, scannedLiteral{tokens: scan.tokens[start:], start: source.Line(position), end: source.Line(position + token.Pos(len(text)-1))})
		}
	}
}

// scannedLiteral is one string literal's tokens with its first and last line.
type scannedLiteral struct {
	tokens     []string
	start, end int
}

// fixtureTokens returns the tokens only literals starting or ending on a
// marker line hold, nil without a marker (AFP-V0-551, ASD-V0-895).
func fixtureTokens(literals []scannedLiteral, markers map[int]bool) map[string]bool {
	if len(markers) == 0 {
		return nil
	}
	marked, blocked := map[string]bool{}, map[string]bool{}
	for _, item := range literals {
		for _, value := range item.tokens {
			if markers[item.start] || markers[item.end] {
				marked[value] = true
			} else {
				blocked[value] = true
			}
		}
	}
	for value := range blocked {
		delete(marked, value)
	}
	return marked
}

// literalTokens is the AFP-V0-021 lexicon over one unquoted string literal. A
// rewrite only ever adds a token beside the written one (AFP-V0-506,
// AFP-V0-2242): a literal with a backslash after a parent component (`..\x`)
// also yields the tokens of its parentBackslash rewrite, so `foo..\notes`
// holds the written `foo..` and `notes` and the climbing `foo../notes`.
func literalTokens(value, modulePath string) []string {
	return appendLiteralTokens(nil, value, modulePath)
}

// appendLiteralTokens appends literalTokens(value, modulePath) to tokens, so
// a file's literals can share one backing array.
func appendLiteralTokens(tokens []string, value, modulePath string) []string {
	if strings.Contains(value, "%") {
		value = printfVerb.ReplaceAllString(value, verbMark)
	}
	start := len(tokens)
	tokens = spelledTokens(tokens, value, modulePath)
	rewritten := parentBackslash.Replace(value)
	if rewritten == value {
		return tokens
	}
	seen := make(map[string]bool, len(tokens)-start)
	for _, name := range tokens[start:] {
		seen[name] = true
	}
	for _, name := range spelledTokens(nil, rewritten, modulePath) {
		if !seen[name] {
			seen[name] = true
			tokens = append(tokens, name)
		}
	}
	return tokens
}

// spelledTokens appends every spelling literalTokens keeps for each
// path-shaped run of value. A `/` directly after `<` closes a markup tag
// (`</script>`), so the tag name is also a lone name token (AFP-V0-505); the
// HTML-escaped `&lt;/script&gt;` closes one too (AFP-V0-840). The anchored
// spelling stays beside it, as in gateselect's lexicon (AFP-V0-2242).
func spelledTokens(tokens []string, value, modulePath string) []string {
	for offset := 0; offset < len(value); {
		if !pathCharacter(value[offset]) {
			offset++
			continue
		}
		start := offset
		for offset < len(value) && pathCharacter(value[offset]) {
			offset++
		}
		end := offset
		tokens = appendSpellings(tokens, value, start, end, modulePath)
		if value[start] == '/' && end > start+1 && (start > 0 && value[start-1] == '<' || closesEscapedTag(value, start)) {
			tokens = appendSpellings(tokens, value, start+1, end, modulePath)
		}
	}
	return tokens
}

// appendSpellings appends the run value[start:end] as written and, for an
// import path under modulePath, its "/"-anchored path too (AFP-V0-2242).
func appendSpellings(tokens []string, value string, start, end int, modulePath string) []string {
	name := value[start:end]
	tokens = append(tokens, wholeShortEnds(name, value, start, end))
	if anchored := rootAnchored(name, modulePath); anchored != name {
		tokens = append(tokens, wholeShortEnds(anchored, value, start, end))
	}
	return tokens
}

// pathCharacter is exactly the ASCII class [A-Za-z0-9._~@+/-] of AFP-V0-021.
// Walking it directly avoids allocating a regexp match index for every token.
func pathCharacter(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' ||
		c == '.' || c == '_' || c == '~' || c == '@' || c == '+' || c == '/' || c == '-'
}

// closesEscapedTag reports a `/` at index directly after the HTML entity
// `&lt;`, in any letter case: the escaped closing tag an HTML test asserts
// (AFP-V0-840, V1-3207).
func closesEscapedTag(value string, index int) bool {
	return index >= len("&lt;") && strings.EqualFold(value[index-len("&lt;"):index], "&lt;")
}

// parentBackslash rewrites a backslash after a parent component (`..\x`) to
// the slash a Windows-style path means, so the whole climbing path is a token
// too; literalTokens keeps the written tokens beside it, a bare `..` among
// them, because the literal may be split at the backslash (AFP-V0-506).
var parentBackslash = strings.NewReplacer(`..\`, `../`)

// verbMark stands in for a removed printf verb: like the literal's own ends, a
// verb is where another value joins the literal.
const verbMark = "\x00"

// wholeShortEnds marks an outer component of one or two characters of a
// multi-component token as whole when the literal itself delimits it with an
// ASCII byte (V1-1818): "./" before a first one and "/" after a last one, so
// the `s/a` of `"sed 's/a b'"` becomes `./s/a/` and names only a path with `s`
// and `a` as whole components. A component at the literal's start or end, or
// beside a printf verb, may join another value (`"docs/a" + "lpha.go"`), and one
// beside a non-ASCII byte may continue the same name, so either stays a
// fragment that matches by suffix or prefix.
func wholeShortEnds(name, value string, start, end int) string {
	first := strings.IndexByte(name, '/')
	if first < 0 {
		return name
	}
	last := strings.LastIndexByte(name, '/')
	second := name[first+1:]
	if next := strings.IndexByte(second, '/'); next >= 0 {
		second = second[:next]
	}
	penultimate := name[:last]
	if previous := strings.LastIndexByte(penultimate, '/'); previous >= 0 {
		penultimate = penultimate[previous+1:]
	}
	wholeFirst := short(name[:first]) && runComponent(second) && delimited(value, start-1)
	wholeLast := short(name[last+1:]) && runComponent(penultimate) && delimited(value, end)
	if wholeFirst {
		name = "./" + name
	}
	if wholeLast {
		name += "/"
	}
	return name
}

// runComponent reports a component the matcher keeps in a component run.
func runComponent(component string) bool {
	return component != "" && component != "." && component != ".."
}

func short(component string) bool {
	return runComponent(component) && len(component) < 3
}

// delimited reports an ASCII byte of value at index that is not a verb mark.
func delimited(value string, index int) bool {
	return index >= 0 && index < len(value) && value[index] < utf8.RuneSelf && value[index] != verbMark[0]
}

// FilePathTokens is the AFP-V0-021 lexicon over one Go file, as
// observeDirectory reads it: the path tokens of every string literal after the
// file's import declarations, with an import path under modulePath rewritten to
// a "/"-anchored directory. A file that does not parse or lex is an error.
func FilePathTokens(name string, body []byte, modulePath string) ([]string, error) {
	fileSet := token.NewFileSet()
	file, err := parser.ParseFile(fileSet, name, body, parser.ImportsOnly)
	if err != nil {
		return nil, err
	}
	scan := pathTokens(body[importsEnd(fileSet, file):], modulePath, nil)
	return scan.tokens, scan.err
}

// rootAnchored rewrites an import path under the module to its directory
// relative to the module's own directory, with a leading slash; the module path
// itself is "/". Matching ignores the anchor, so a workspace module's paths
// still name its files by their trailing components.
func rootAnchored(name, modulePath string) string {
	if modulePath == "" {
		return name
	}
	if name == modulePath {
		return "/"
	}
	if rest, under := strings.CutPrefix(name, modulePath+"/"); under {
		return "/" + rest
	}
	return name
}

// resolve rewrites each unit's raw Go import paths into the unit identities
// this graph knows. An import outside every observed module is an external
// dependency and is dropped: it cannot be a dirty repository path. An import
// under an observed module that names no unit, such as a deleted package, is
// kept as an edge to that absent unit, so a dirty path in the deleted
// package's directory can still reach its importers (V1-0340). A path the
// unit's non-test files also import is an ordinary edge, never a test-only one.
func resolve(units []affected.Unit, imports, testImports map[string]map[string]bool, modules []string) {
	byImportPath := make(map[string]string, len(units))
	for _, unit := range units {
		byImportPath[strings.TrimPrefix(unit.ID, "go:")] = unit.ID
	}
	for index := range units {
		unit := &units[index]
		unit.Imports = resolved(unit.ID, imports[unit.ID], nil, byImportPath, modules)
		testOnly := resolved(unit.ID, testImports[unit.ID], imports[unit.ID], byImportPath, modules)
		if len(testOnly) != 0 {
			unit.TestImports = testOnly
		}
	}
}

// resolved maps raw import paths not in skip to sorted unit identities other
// than self: a known unit, or an absent one under an observed module.
func resolved(self string, paths, skip map[string]bool, byImportPath map[string]string, modules []string) []string {
	edges := make([]string, 0, len(paths))
	for value := range paths {
		target, known := byImportPath[value]
		if !known && underModule(value, modules) {
			target, known = "go:"+value, true
		}
		if !known || target == self || skip[value] {
			continue
		}
		edges = append(edges, target)
	}
	sort.Strings(edges)
	return edges
}

// modulePaths lists the readable paths of the observed modules.
func modulePaths(modules map[string]module) []string {
	paths := make([]string, 0, len(modules))
	for _, owner := range modules {
		if owner.listed && owner.path != "" {
			paths = append(paths, owner.path)
		}
	}
	return paths
}

func underModule(importPath string, modules []string) bool {
	for _, modulePath := range modules {
		if importPath == modulePath || strings.HasPrefix(importPath, modulePath+"/") {
			return true
		}
	}
	return false
}

// unitID is the import path of the package in directory, which lies inside its
// owning module. Without a module path the repository-relative directory is the
// only identity available.
func unitID(owner module, directory string) string {
	if owner.path == "" {
		return "go:" + directory
	}
	return "go:" + path.Join(owner.path, relativeTo(directory, owner.dir))
}

func relativeTo(directory, moduleDir string) string {
	if moduleDir == "." {
		return directory
	}
	if directory == moduleDir {
		return "."
	}
	return strings.TrimPrefix(directory, moduleDir+"/")
}

// observeModules maps every go.mod directory to its module. The observed set is
// the root module, or the go.work use set when the root declares one; the
// packages of a go.mod outside that set are dropped from the graph rather than
// attributed to the module above them, and that module is a frontier unless
// its manifest shows it cannot import an observed module (V1-0867). The
// per-module evidence names every nested manifest read and why it stays open.
func observeModules(root *affected.Source, manifests []string, frontier map[string]bool) (map[string]module, []nestedModule, error) {
	listed, err := workspaceDirectories(root, frontier)
	if err != nil {
		return nil, nil, err
	}
	modules := make(map[string]module, len(listed)+len(manifests))
	outside := false
	for _, directory := range listed {
		modulePath, err := readModuleSourcePath(root, directory)
		if err != nil {
			if directory == "." && moduleAbsent(root, err) {
				outside = true
			} else {
				frontier[FrontierModulePath] = true
			}
		}
		modules[directory] = module{dir: directory, path: modulePath, listed: true}
	}
	nested := make([]string, 0, len(manifests))
	for _, manifest := range manifests {
		directory := path.Dir(manifest)
		if _, known := modules[directory]; known {
			continue
		}
		if fixtureOfObservedModule(directory, modules) {
			continue
		}
		nested = append(nested, directory)
		modules[directory] = module{dir: directory}
	}
	if outside && len(nested) != 0 {
		// A nested module's imports are judged against the observed module
		// paths, and there is none to judge against.
		frontier[FrontierModulePath] = true
	} else if outside {
		modules["."] = module{dir: ".", listed: true, absent: true}
	}
	evidence := nestedModules(root, nested, modules)
	for _, judged := range evidence {
		if judged.Open != "" && !judged.Dependent {
			frontier[FrontierNestedModule] = true
		}
	}
	return modules, evidence, nil
}

// moduleAbsent reports whether neither the root nor any directory above it
// holds a go.mod or a go.work, so the root's Go files belong to no module
// (AFP-V0-900). readErr is why the root go.mod was not read. A manifest that
// exists and cannot be read, a symbolic link to nothing included, is no
// absence, and neither is a failed lookup.
func moduleAbsent(root *affected.Source, readErr error) bool {
	if !errors.Is(readErr, fs.ErrNotExist) {
		return false
	}
	if _, err := root.Stat("go.work"); !errors.Is(err, fs.ErrNotExist) {
		return false
	}
	links, err := root.LinkedEntries(".", func(name string) bool { return name == "go.mod" || name == "go.work" })
	return err == nil && len(links) == 0 && root.AbsentAbove("go.mod", "go.work")
}

// workspaceDirectories lists the module directories the root's go.work uses,
// or the root alone when there is no go.work. The go.work is read with the
// strict manifest reader the nested-module decision uses (V1-0874), so the two
// never disagree about the use set: a go.work that reader refuses (over-size,
// unreadable, or outside the grammar it admits) observes the root alone and
// raises FrontierWorkspaceUnparsed. A directory outside the root cannot be
// observed; it is skipped and raised as a frontier.
func workspaceDirectories(root *affected.Source, frontier map[string]bool) ([]string, error) {
	_, err := root.Stat("go.work")
	if errors.Is(err, fs.ErrNotExist) {
		return []string{"."}, nil
	}
	if err != nil {
		return nil, err
	}
	work, reason := readManifest(root, "go.work", true)
	if reason != "" {
		frontier[FrontierWorkspaceUnparsed] = true
		return []string{"."}, nil
	}
	directories := make([]string, 0, len(work.uses))
	for _, use := range work.uses {
		directories = appendUse(directories, use, frontier)
	}
	if len(directories) == 0 {
		return []string{"."}, nil
	}
	return directories, nil
}

func appendUse(directories []string, value string, frontier map[string]bool) []string {
	cleaned := path.Clean(filepath.ToSlash(value))
	if cleaned == "." || affected.ValidRelativePath(cleaned) {
		return append(directories, cleaned)
	}
	frontier[FrontierWorkspaceModuleOutsideRoot] = true
	return directories
}

// enclosingModule finds the nearest module at or above directory and reports
// whether it is one this plugin observes.
func enclosingModule(directory string, modules map[string]module) (module, bool) {
	for {
		owner, known := modules[directory]
		if known {
			return owner, owner.listed
		}
		if directory == "." {
			return module{}, false
		}
		directory = path.Dir(directory)
	}
}

// readModulePath extracts the module path from go.mod without importing the
// module tooling.
func readModulePath(root string) (string, error) {
	return readModuleSourcePath(affected.DiskSource(root), ".")
}

// ReadModulePath is readModulePath: the root module path an attribution over
// this graph's import paths needs (STR-V0-002).
func ReadModulePath(root string) (string, error) { return readModulePath(root) }

// GoverningWorkspace names the go.work the go tool uses from directory, a
// repository-relative directory: the nearest one at or above it inside root,
// as a repository-relative path, with the repository-relative directories its
// use directives list (AFP-V0-469). workspace is "" when there is none; reason
// says why an existing one could not be read within the manifest bound.
func GoverningWorkspace(root, directory string) (workspace string, uses []string, reason string) {
	source := affected.DiskSource(root)
	for current := path.Clean(directory); ; current = path.Dir(current) {
		name := path.Join(current, "go.work")
		if _, err := source.Stat(name); !errors.Is(err, fs.ErrNotExist) {
			work, why := readManifest(source, name, true)
			if why != "" {
				return name, nil, why
			}
			for _, use := range work.uses {
				uses = append(uses, path.Join(current, filepath.ToSlash(use)))
			}
			return name, uses, ""
		}
		if current == "." || current == "/" {
			return "", nil, ""
		}
	}
}

func readModuleSourcePath(root *affected.Source, directory string) (string, error) {
	body, err := root.Read(path.Join(directory, "go.mod"))
	if err != nil {
		return "", err
	}
	// A path the go tool refuses to unquote is uncertainty (V1-0873).
	module, err := gomodpath.Declared(body)
	if err != nil {
		return "", fmt.Errorf("%w: %w", affected.ErrInvalidLanguage, err)
	}
	if module != "" {
		return module, nil
	}
	return "", fmt.Errorf("%w: go.mod declares no module path", affected.ErrInvalidLanguage)
}

// hasBuildConstraint reports a //go:build line in the file header. Its presence
// means the observed graph may differ from the graph a different GOOS, GOARCH,
// or tag set would produce, which is a frontier rather than an error.
func hasBuildConstraint(body []byte) bool {
	for _, line := range strings.Split(string(body), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "package ") {
			return false
		}
		if strings.HasPrefix(trimmed, "//go:build") {
			return true
		}
	}
	return false
}

// groupByDirectory buckets files by directory and names the module each
// directory belongs to. A directory inside an unlisted module, outside every
// module, or below a testdata directory of its module is dropped.
func groupByDirectory(files []string, modules map[string]module) (map[string][]string, map[string]module) {
	directories := make(map[string][]string, 256)
	owners := make(map[string]module, 256)
	for _, file := range files {
		directory := path.Dir(file)
		owner, observed := enclosingModule(directory, modules)
		if !observed {
			continue
		}
		if inTestdata(relativeTo(directory, owner.dir)) {
			continue
		}
		directories[directory] = append(directories[directory], file)
		owners[directory] = owner
	}
	return directories, owners
}

// fixtureOfObservedModule reports whether a go.mod directory lies below a
// testdata directory of an observed module. The go tool ignores testdata, so
// such a manifest is fixture data, not a nested module frontier.
func fixtureOfObservedModule(directory string, modules map[string]module) bool {
	owner, observed := enclosingModule(path.Dir(directory), modules)
	return observed && inTestdata(relativeTo(directory, owner.dir))
}

// inTestdata reports whether any component of a slash-separated relative path
// is testdata, the directory name the go tool never treats as a package.
func inTestdata(relative string) bool {
	for _, component := range strings.Split(relative, "/") {
		if component == "testdata" {
			return true
		}
	}
	return false
}

func sortedKeys[Value any](values map[string]Value) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

package affected

import (
	"context"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/Beamfall/corvint/internal/cem/gomodpath"
)

// The driver claimant (AZU-V0-001) owns every build or CI driver input: make
// files at any depth and GitHub Actions workflow and action files. Its units
// are make targets and workflow jobs; its edges are the literal paths, Go
// package patterns and make targets their recipes and steps run.
const (
	DriverNamespace = "driver"
	// FrontierDriverComputedInvocation marks a recipe or step whose command,
	// interpreter or sourced file is computed, so what it runs is unknown.
	FrontierDriverComputedInvocation = "driver:computed-invocation"
	// FrontierDriverUnparsableFile marks the single unit of a driver file
	// outside the subset the claimant reads.
	FrontierDriverUnparsableFile = "driver:unparsable-file"
	// SelectionKindDriverTarget selects one make target, run with Argv.
	SelectionKindDriverTarget = "DRIVER_TARGET"
	// SelectionKindCIJob selects one workflow job, left to CI.
	SelectionKindCIJob = "CI_JOB"
	// WitnessFrontierSite names a make target or workflow job selected
	// because it invokes a computed name (AZU-V0-001, AZU-V0-003).
	WitnessFrontierSite = "FRONTIER_SITE"
	// driverTreeReadGlob uses the existing anchored ancestor-glob relation
	// to retain every repository path, including new files (AFP-V0-9401).
	driverTreeReadGlob = "/*"
)

// driverSites selects, on every plan with a dirty path, each make target or
// workflow job whose recipe or step invokes a computed name, and the driver
// units that depend on it. The hidden edge of a computed invocation starts at
// that target or job, so whatever path it binds, only the site and its
// dependents can observe the change; selecting them discharges the
// driver:computed-invocation entry, which frontierUnknowns then leaves out
// for a reached unit. A plan of declared data alone still selects them: a
// computed name can run a check that reads such a path.
func (graph *Graph) driverSites(reached map[string]Witness, followed map[string]bool, dirty []string) {
	if len(dirty) == 0 {
		return
	}
	var queue []string
	unbounded := graph.unboundedDirty(dirty)
	for _, id := range graph.order {
		frontier := graph.units[id].Frontier
		// A file-set reader's callers also observe the read, even when the
		// dirty file already has a tested owner. Generic terminal readers
		// do not propagate in that case (AFP-V0-9402).
		if _, hit := reached[id]; hit && slices.Contains(graph.units[id].PathGlobs, driverTreeReadGlob) && strings.HasPrefix(id, DriverNamespace+":") {
			queue = append(queue, id)
		}
		// An unparsable file can hide any execution edge. Reach its fallback
		// on every change not covered by the project's no-unbounded-reader
		// proof, so its uncertainty cannot disappear with that edge.
		computed := slices.Contains(frontier, FrontierDriverComputedInvocation)
		if computed || len(unbounded) > 0 && slices.Contains(frontier, FrontierDriverUnparsableFile) {
			if _, hit := reached[id]; !hit {
				changed := dirty[0]
				if !computed {
					changed = unbounded[0]
				}
				reached[id] = Witness{Kind: WitnessFrontierSite, DirtyPath: changed, Via: []string{id}}
			}
			queue = append(queue, id)
		}
	}
	visited := make(map[string]bool, len(queue))
	for len(queue) != 0 {
		id := queue[0]
		queue = queue[1:]
		if visited[id] {
			continue
		}
		visited[id] = true
		followed[id] = true
		for _, dependent := range graph.dependents[id] {
			if _, hit := reached[dependent]; !hit {
				reached[dependent] = Witness{Kind: WitnessDependency, DirtyPath: reached[id].DirtyPath, Via: append(slices.Clone(reached[id].Via), dependent)}
			}
			queue = append(queue, dependent)
		}
	}
}

// DriverInput reports a path a build or CI executor outside every language
// plugin runs as its own configuration (AFP-V0-601): a make file at any
// depth, or a GitHub Actions workflow or action definition. The driver
// claimant owns exactly these paths (AZU-V0-001).
func DriverInput(path string) bool {
	if driverMakeName(path[strings.LastIndex(path, "/")+1:]) {
		return true
	}
	return strings.HasPrefix(path, ".github/workflows/") || strings.HasPrefix(path, ".github/actions/")
}

// Driver is the built-in driver claimant (AZU-V0-001).
type Driver struct{}

// RegisteredDriver is the registered provider set's driver. Its namespace is
// already part of frozen graph identities, including trees without driver
// files (AZU-V0-8905). Driver remains optional for explicit provider sets.
type RegisteredDriver struct{ Driver }

// Name is the claimant's namespace.
func (Driver) Name() string { return DriverNamespace }

// Owns claims every driver input.
func (Driver) Owns(path string) bool { return DriverInput(path) }

// FrontierDirection classifies driver frontier reasons (AZU-V0-003):
// FrontierDriverComputedInvocation is OUTBOUND because its hidden edge starts
// at the site target or job, which driverSites selects with its dependents.
// Every other driver reason, including FrontierDriverUnparsableFile, stays
// INBOUND.
func (Driver) FrontierDirection(reason string) string {
	if reason == FrontierDriverComputedInvocation {
		return FrontierOutbound
	}
	return FrontierInbound
}

// Units observes the repository rooted at root.
func (driver Driver) Units(ctx context.Context, root string) (Result, error) {
	return driver.UnitsSource(DiskSourceContext(ctx, root))
}

// driverRegistry holds every parsed driver file while units are built.
type driverRegistry struct {
	source    *Source
	module    string
	makes     map[string]*driverMakeFile
	makeOrder []string
	workflows map[string]*driverWorkflow
	actions   map[string]string
	fileUnits map[string][]string
	allMake   []string
	// reasons, when non-nil, receives each computed site's sorted reasons
	// (AFP-V0-9620). Diagnostics only; units never carry it.
	reasons map[string][]string
	// unresolved, when non-nil, receives each unit whose commands or make
	// goals did not resolve (the builder's runOpen), with the sorted
	// reasons (NCM-V1-019), as opposed to a unit whose evaluated commands
	// resolved but read what the graph does not bound. A make edit's reach
	// reads it (NCM-V1-013).
	unresolved map[string][]string
	// selectors, when non-nil, receives each unit's go package selectors,
	// one MakeSelectors per scanned text that names any (NCM-V1-013,
	// V1-5552). Only a make edit's reach sets it.
	selectors map[string][]MakeSelectors
	// instances names, for each make file, the targets no explicit rule
	// names that a make edit's reach instantiates one pattern rule for
	// (NCM-V1-016). Only the reach sets it.
	instances map[string][]string
}

// UnitsSource observes the driver files through source.
func (Driver) UnitsSource(source *Source) (Result, error) {
	return driverUnitsSource(source, nil)
}

// driverUnitsSource is UnitsSource that also records, in reasons when it is
// non-nil, why each computed site is one (AFP-V0-9620).
func driverUnitsSource(source *Source, reasons map[string][]string) (Result, error) {
	return driverUnitsObserved(source, reasons, nil, nil, nil)
}

// driverUnitsObserved is driverUnitsSource that also records, in unresolved
// when it is non-nil, each unit whose invocations did not resolve, and adds
// a unit for each target of instances that instantiates one pattern rule of
// its make file (NCM-V1-016). Only a make edit's reach passes either.
func driverUnitsObserved(source *Source, reasons map[string][]string, unresolved map[string][]string, selectors map[string][]MakeSelectors, instances map[string][]string) (Result, error) {
	makeFiles, err := source.Files(ByName(driverMakeName))
	if err != nil {
		return Result{}, err
	}
	workflowFiles, err := source.FilesUnder(".github/workflows", func(name string) bool {
		return strings.HasSuffix(name, ".yml") || strings.HasSuffix(name, ".yaml")
	})
	if err != nil {
		return Result{}, err
	}
	actionFiles, err := source.FilesUnder(".github/actions", func(name string) bool {
		return name == "action.yml" || name == "action.yaml"
	})
	if err != nil {
		return Result{}, err
	}
	registry := &driverRegistry{
		source:     source,
		makes:      map[string]*driverMakeFile{},
		workflows:  map[string]*driverWorkflow{},
		actions:    map[string]string{},
		fileUnits:  map[string][]string{},
		reasons:    reasons,
		unresolved: unresolved,
		selectors:  selectors,
		instances:  instances,
	}
	if body, readErr := source.Read("go.mod"); readErr == nil {
		registry.module = driverModulePath(body)
	} else if fatal := source.Err(); fatal != nil {
		return Result{}, fatal
	}
	bodies := map[string][]byte{}
	for _, file := range slices.Concat(makeFiles, workflowFiles, actionFiles) {
		body, err := source.Read(file)
		if err != nil {
			return Result{}, err
		}
		bodies[file] = body
	}
	sort.Strings(makeFiles)
	for _, file := range makeFiles {
		parsed := parseDriverMake(file, bodies[file])
		parsed.source = source
		registry.makes[file] = parsed
		registry.makeOrder = append(registry.makeOrder, file)
		if parsed.unparsable {
			registry.fileUnits[file] = []string{driverMakeUnitID(file, "*")}
		} else {
			ids := make([]string, 0, len(parsed.order))
			for _, target := range parsed.order {
				ids = append(ids, driverMakeUnitID(file, target))
			}
			sort.Strings(ids)
			registry.fileUnits[file] = ids
		}
		registry.allMake = append(registry.allMake, registry.fileUnits[file]...)
	}
	for _, file := range workflowFiles {
		workflow := parseDriverWorkflow(file, bodies[file])
		registry.workflows[file] = workflow
		if workflow.unparsable {
			registry.fileUnits[file] = []string{driverWorkflowUnitID(file, "*")}
			continue
		}
		ids := make([]string, 0, len(workflow.jobs))
		for _, job := range workflow.jobs {
			ids = append(ids, driverWorkflowUnitID(file, job))
		}
		sort.Strings(ids)
		registry.fileUnits[file] = ids
	}
	for _, file := range actionFiles {
		registry.actions[path.Dir(file)] = file
	}
	units := make([]Unit, 0, len(registry.allMake)+len(workflowFiles)*4)
	for _, file := range registry.makeOrder {
		units = append(units, registry.makeUnits(registry.makes[file], bodies[file])...)
	}
	for _, file := range workflowFiles {
		units = append(units, registry.workflowUnits(registry.workflows[file], bodies[file])...)
	}
	for _, file := range actionFiles {
		units = append(units, registry.actionUnit(file, bodies[file]))
	}
	sort.Slice(units, func(i, j int) bool { return units[i].ID < units[j].ID })
	return Result{Units: units}, nil
}

func driverModulePath(body []byte) string {
	module, _ := gomodpath.Declared(body)
	return module
}

// driverUnitBuilder collects one unit's edges. evaluated marks a make target
// whose expansion resolved what was once retained as ambiguous, and
// uncertified a command whose reads the graph does not bound: together they
// keep the target a computed site (AFP-V0-3122).
type driverUnitBuilder struct {
	id          string
	imports     map[string]bool
	paths       map[string]bool
	buildPaths  map[string]bool
	tokens      map[string]bool
	computed    bool
	evaluated   bool
	uncertified bool
	// runOpen marks a unit whose run set did not resolve: computed for any
	// reason but a literal environment prefix of a resolved command
	// (NCM-V1-017), which leaves the unit computed for the planner but
	// names what it runs. A make edit's reach reads it as unresolved and
	// prints openBy, which names why (NCM-V1-019).
	runOpen bool
	openBy  map[string]bool
	// reasons names why computed was set (AFP-V0-9620), for diagnostics.
	reasons map[string]bool
	// evaluatedBy and uncertifiedBy name what set evaluated and uncertified
	// (AZU-V0-611), for diagnostics only.
	evaluatedBy   map[string]bool
	uncertifiedBy map[string]bool
	readsTree     bool
	// selectors are the go package selectors of the scans merged into the
	// unit (NCM-V1-013, V1-5552), for a make edit's reach only.
	selectors []MakeSelectors
	// caller is the make file whose recipes the unit runs, nil for any
	// other unit: what it exports reaches a make its recipes call
	// (NCM-V1-019).
	caller *driverMakeFile
}

func newDriverUnitBuilder(id string) *driverUnitBuilder {
	return &driverUnitBuilder{id: id, imports: map[string]bool{}, paths: map[string]bool{}, buildPaths: map[string]bool{}, tokens: map[string]bool{}}
}

// markComputed marks the unit a computed invocation for reason.
func (b *driverUnitBuilder) markComputed(reason string) {
	b.computed = true
	b.open(reason)
	if b.reasons == nil {
		b.reasons = map[string]bool{}
	}
	b.reasons[reason] = true
}

// open leaves the unit's run set open for reason (NCM-V1-019).
func (b *driverUnitBuilder) open(reason string) {
	b.runOpen = true
	if b.openBy == nil {
		b.openBy = map[string]bool{}
	}
	b.openBy[reason] = true
}

func (b *driverUnitBuilder) importAll(ids []string) {
	for _, id := range ids {
		b.imports[id] = true
	}
}

func (b *driverUnitBuilder) addTokens(text string) {
	for _, token := range driverPathTokens(text) {
		b.tokens[token] = true
	}
}

// readPaths retains filesystem dependencies even when expansion drops the value.
func (b *driverUnitBuilder) readPaths(paths []string) {
	for _, value := range paths {
		b.paths[value] = true
		b.tokens[value] = true
		b.tokens["/"+value+"/"] = true
	}
}

// merge folds a shell scan into the unit, its make calls resolved.
func (b *driverUnitBuilder) merge(registry *driverRegistry, scan *driverScan) {
	// A run set the scan leaves open stays open even when the text is no
	// computed site: it runs a command whose own execution the scan does not
	// follow (NCM-V1-019).
	b.runOpen = b.runOpen || scan.runOpen
	driverMergeReasons(&b.openBy, scan.openBy)
	if scan.computed {
		b.computed = true
		driverMergeReasons(&b.reasons, scan.reasons)
	}
	if scan.uncertified {
		b.uncertified = true
		driverMergeReasons(&b.uncertifiedBy, scan.uncertifiedBy)
	}
	if scan.readsTree {
		b.readsTree = true
	}
	if group := scan.makeSelectors(); group != nil {
		b.selectors = append(b.selectors, group)
	}
	for token := range scan.tokens {
		b.tokens[token] = true
	}
	for value := range scan.paths {
		b.paths[value] = true
	}
	for value := range scan.buildPaths {
		b.buildPaths[value] = true
	}
	for _, call := range scan.makes {
		ids, modelled := registry.resolveMake(call)
		if !modelled {
			// A make file the driver does not model runs what it likes
			// (NCM-V1-019).
			b.open("make:unmodelled-file:" + driverReasonWord(driverJoin(call.Dir, call.File)))
		}
		b.importAll(ids)
		// NCM-V1-019: a variable the calling file exports is in the
		// environment of the make it calls, where it overrides a `?=`
		// default and passes on to every make that one calls. Only a call
		// of the same file reads the values the scan already unions.
		if b.caller != nil && len(b.caller.exportedNames) != 0 {
			if file, _ := registry.makeFile(call); file != b.caller.path {
				for _, name := range b.caller.exportedNames {
					b.open("make:exported-variable:" + driverReasonWord(name))
				}
			}
		}
	}
}

func (b *driverUnitBuilder) unit() Unit {
	delete(b.imports, b.id)
	unit := Unit{
		ID:               b.id,
		Sources:          []string{},
		Tests:            []string{},
		Imports:          driverSorted(b.imports),
		PathImports:      driverSorted(b.paths),
		BuildPathImports: driverSorted(b.buildPaths),
		PathTokens:       driverSorted(b.tokens),
	}
	if len(unit.PathImports) == 0 {
		unit.PathImports = nil
	}
	if len(unit.BuildPathImports) == 0 {
		unit.BuildPathImports = nil
	}
	if len(unit.PathTokens) == 0 {
		unit.PathTokens = nil
	}
	if b.computed || b.evaluated && b.uncertified {
		unit.Frontier = []string{FrontierDriverComputedInvocation}
	} else if b.readsTree {
		// Existing computed sites already retain every path and their
		// callers. Preserve that fallback and its witness; a literal
		// enumerator instead records the actual read dependency.
		unit.PathGlobs = []string{driverTreeReadGlob}
	}
	return unit
}

// unit builds the builder's unit and records why it is a computed site.
func (registry *driverRegistry) unit(b *driverUnitBuilder) Unit {
	if registry.unresolved != nil && b.runOpen {
		registry.unresolved[b.id] = driverSorted(b.openBy)
	}
	if registry.selectors != nil && len(b.selectors) != 0 {
		registry.selectors[b.id] = b.selectors
	}
	unit := b.unit()
	if registry.reasons != nil && slices.Contains(unit.Frontier, FrontierDriverComputedInvocation) {
		reasons := driverSorted(b.reasons)
		if !b.computed {
			// AZU-V0-611: an evaluated, uncertified site names what was
			// evaluated and what the scan could not bound.
			reasons = append(reasons, "make:evaluated-uncertified")
			for _, name := range driverSorted(b.evaluatedBy) {
				reasons = append(reasons, "make:evaluated:"+name)
			}
			for _, reason := range driverSorted(b.uncertifiedBy) {
				reasons = append(reasons, "make:uncertified:"+reason)
			}
		}
		registry.reasons[b.id] = reasons
	}
	return unit
}

func driverSorted(set map[string]bool) []string {
	values := make([]string, 0, len(set))
	for value := range set {
		if value != "" {
			values = append(values, value)
		}
	}
	sort.Strings(values)
	return values
}

// scanBoth scans text with the working directory cwd and, when that is not
// the root, with the root as well: the directory an executor runs it from is
// not always the file's own.
func (registry *driverRegistry) scanBoth(text, cwd string) *driverScan {
	scan := newDriverScan()
	scan.source = registry.source
	scan.scanShell(text, cwd, registry.module)
	if cwd != "." {
		scan.scanShell(text, ".", registry.module)
	}
	return scan
}

// scanBothOutput is scanBoth for a make `$(shell ...)` script, whose standard
// output make substitutes into the makefile's text (AFP-V0-2956).
func (registry *driverRegistry) scanBothOutput(text, cwd string) *driverScan {
	scan := newDriverScan()
	scan.source = registry.source
	scan.scanShellOutput(text, cwd, registry.module)
	if cwd != "." {
		scan.scanShellOutput(text, ".", registry.module)
	}
	return scan
}

// resolveMake names the units one make invocation can run. A computed
// directory or file reaches every make unit; a computed or unknown goal every
// unit of the file it names. modelled is false for a make file the driver
// does not model, whose run set the reach cannot follow (NCM-V1-019).
func (registry *driverRegistry) resolveMake(call driverMakeCall) (ids []string, modelled bool) {
	if call.Unbounded {
		return registry.allMake, true
	}
	file, parsed := registry.makeFile(call)
	if parsed == nil {
		return nil, false
	}
	all := registry.fileUnits[file]
	if parsed.unparsable || call.Computed {
		return all, true
	}
	goals := call.Targets
	if len(goals) == 0 {
		if parsed.defaultGoal == "" || driverDynamic(parsed.defaultGoal) {
			return all, true
		}
		goals = strings.Fields(parsed.defaultGoal)
	}
	ids = make([]string, 0, len(goals))
	for _, goal := range goals {
		if _, known := parsed.rules[goal]; !known {
			return all, true
		}
		ids = append(ids, driverMakeUnitID(file, goal))
		for _, pattern := range parsed.order {
			if parsed.rules[pattern].pattern && driverPatternMatches(pattern, goal) {
				ids = append(ids, driverMakeUnitID(file, pattern))
			}
		}
	}
	return ids, true
}

// makeFile names the make file a bounded make invocation reads and its
// parse, nil when the driver does not model it, and "" for an unbounded call.
func (registry *driverRegistry) makeFile(call driverMakeCall) (string, *driverMakeFile) {
	if call.Unbounded {
		return "", nil
	}
	file := ""
	if call.File != "" {
		file = driverJoin(call.Dir, call.File)
	} else {
		for _, name := range []string{"GNUmakefile", "makefile", "Makefile"} {
			candidate := driverJoin(call.Dir, name)
			if _, present := registry.makes[candidate]; present {
				file = candidate
				break
			}
		}
	}
	return file, registry.makes[file]
}

// makeUnits builds one unit per rule of a parsed make file, or the single
// unparsable-file unit.
func (registry *driverRegistry) makeUnits(parsed *driverMakeFile, body []byte) []Unit {
	if parsed.unparsable {
		builder := newDriverUnitBuilder(driverMakeUnitID(parsed.path, "*"))
		builder.addTokens(string(body))
		unit := builder.unit()
		unit.Frontier = []string{FrontierDriverUnparsableFile}
		return []Unit{unit}
	}
	// What every target shares: the remainder's text, the recipes of rules
	// whose targets are special or computed, every `$(shell ...)` the
	// variables run while make reads the file, and the included files.
	shared := newDriverUnitBuilder("")
	shared.caller = parsed
	shared.addTokens(strings.Join(parsed.remainder, "\n"))
	fileExpander := parsed.expander(map[string]string{})
	for _, name := range driverSortedKeys(parsed.vars) {
		for _, value := range parsed.vars[name] {
			fileExpander.expandAll(value)
		}
	}
	for _, line := range parsed.remainder {
		fileExpander.expandAll(line)
	}
	// AZU-V0-610: a value make never runs is no invocation (AFP-V0-3120),
	// so expanding every value and remainder line above collects only the
	// commands and reads they hold; a value resolves something for a target
	// only where that target's own text, or make reading the file
	// (parseTime), expands it. Only the remainder recipes below run for
	// every target.
	fileExpander.evaluated, fileExpander.evaluatedBy = false, nil
	// AFP-V0-3120: a variable value make never runs is no invocation. Only
	// an ambiguous `$(shell ...)` command or remainder recipe, which run for
	// every target, makes every target of the file a computed site; an
	// ambiguous value a recipe references makes that recipe's target one. A
	// bare reference line that can expand to any text, which make reads as
	// more make file, keeps every target a site as well. Make expands such a
	// line where it reads it (AFP-V0-3125).
	ambiguous, uncertified := false, false
	var uncertifiedBy map[string]bool
	for _, event := range parsed.events {
		if event.kind == driverEventAssign && !driverMakeSupportedAssignment(event) {
			ambiguous = true
		}
	}
	for index, statement := range parsed.statements {
		expander := parsed.expanderAt(parsed.statementAt[index])
		for _, variant := range expander.expandAll(statement) {
			ambiguous = ambiguous || strings.TrimSpace(variant) != ""
		}
		ambiguous = ambiguous || expander.ambiguous
	}
	for _, recipe := range parsed.remainderRecipes {
		fileExpander.ambiguous = false
		for _, line := range fileExpander.expandAll(driverRecipeLine(recipe)) {
			shared.addTokens(line)
			scan := registry.scanBoth(line, parsed.dir)
			uncertified = uncertified || scan.uncertified
			driverMergeReasons(&uncertifiedBy, scan.uncertifiedBy)
			shared.merge(registry, scan)
		}
		ambiguous = ambiguous || fileExpander.ambiguous
	}
	for _, script := range fileExpander.shells {
		shared.merge(registry, registry.scanBothOutput(script, parsed.dir))
	}
	// AFP-V0-3127: make runs every `$(shell ...)` and `!=` command it reaches
	// while reading the file before it builds any target, so a command whose
	// reads the graph does not bound leaves every target uncertified.
	parse := parsed.parseTime()
	for _, script := range parse.shells {
		scan := registry.scanBothOutput(script, parsed.dir)
		uncertified = uncertified || scan.uncertified
		driverMergeReasons(&uncertifiedBy, scan.uncertifiedBy)
		shared.merge(registry, scan)
	}
	exportsCertified := parsed.exportsCertified()
	if !exportsCertified {
		shared.markComputed("make:export-uncertified")
		driverMergeReasons(&uncertifiedBy, map[string]bool{"make:export-uncertified": true})
	}
	recipeShellCertified := parsed.recipeShellCertified()
	if !recipeShellCertified {
		driverMergeReasons(&uncertifiedBy, map[string]bool{"make:recipe-shell-uncertified": true})
		// NCM-V1-019 (V1-5551): make hands every recipe line to that
		// program, which runs what it likes, so no target's run set
		// resolves; the planner's site is unchanged.
		shared.open("make:recipe-shell-uncertified")
	}
	// NCM-V1-019 (V1-5561): an assignment to MAKEFLAGS, MFLAGS,
	// GNUMAKEFLAGS or MAKEOVERRIDES, in any form and for any target, can pass
	// a variable override to every make a recipe runs, and to make's own run,
	// which the scan does not model: no target of the file resolves.
	for _, name := range driverSorted(parsed.flagAssignments) {
		shared.open("make:makeflags-assignment:" + name)
	}
	uncertified = uncertified || !exportsCertified || !recipeShellCertified
	shared.readPaths(fileExpander.readPaths)
	shared.readPaths(parse.readPaths)
	var included []*driverMakeFile
	seenInclude := map[string]bool{parsed.path: true}
	var collectIncludes func(file *driverMakeFile)
	collectIncludes = func(file *driverMakeFile) {
		for index, include := range file.includes {
			expander := file.expanderAt(file.includeAt[index])
			for _, expanded := range expander.expandAll(include) {
				if file == parsed {
					shared.addTokens(expanded)
				}
				for _, word := range strings.Fields(expanded) {
					if driverDynamic(word) || strings.ContainsAny(word, "*?[") {
						continue
					}
					for _, candidate := range driverVariants(parsed.dir, word) {
						if inc, present := registry.makes[candidate]; present && !seenInclude[candidate] {
							seenInclude[candidate] = true
							included = append(included, inc)
							collectIncludes(inc)
						}
					}
				}
			}
		}
	}
	if len(parsed.includes) != 0 {
		// AFP-V0-3121/3122: importing targets does not evaluate included
		// assignments or other statements in this file's environment. No
		// include form is certified until those ordered effects are modeled,
		// including files with no targets and optional/computed includes.
		// Retain make:include so every target stays a frontier site, without
		// importing every target of an included file into unrelated targets.
		shared.markComputed("make:include")
		driverMergeReasons(&uncertifiedBy, map[string]bool{"make:include": true})
		uncertified = true
		collectIncludes(parsed)
	}
	if ambiguous {
		shared.markComputed("make:file-ambiguous")
	}
	if fileExpander.shellAmbiguous || parse.shellAmbiguous {
		shared.markComputed("make:shell-ambiguous")
	}
	// A `$(shell ...)` in a recursive value runs only where a recipe expands
	// it, which certifies it for that recipe's target; one make runs while
	// reading the file, and a remainder recipe, can run for any target.
	shared.evaluated = fileExpander.evaluated || parse.evaluated
	driverMergeReasons(&shared.evaluatedBy, fileExpander.evaluatedBy)
	driverMergeReasons(&shared.evaluatedBy, parse.evaluatedBy)
	// The file's commands run for every target (AFP-V0-3127); a `$(shell
	// ...)` of a recursive value runs only where a recipe expands it, so
	// its scan above left uncertified alone and leaves these reasons too.
	shared.uncertified, shared.uncertifiedBy = uncertified, uncertifiedBy
	all := registry.fileUnits[parsed.path]
	units := make([]Unit, 0, len(parsed.order))
	// build is one target's unit. instance, when not empty, names the
	// pattern rule rule is, instantiated for target with auto (NCM-V1-016);
	// it is otherwise empty and rule is target's own rule.
	build := func(target string, rule *driverMakeRule, auto map[string]string, instance string) Unit {
		builder := newDriverUnitBuilder(driverMakeUnitID(parsed.path, target))
		builder.caller = parsed
		builder.computed, builder.runOpen = shared.computed, shared.runOpen
		driverMergeReasons(&builder.openBy, shared.openBy)
		driverMergeReasons(&builder.reasons, shared.reasons)
		builder.readsTree = shared.readsTree
		builder.selectors = slices.Clone(shared.selectors)
		builder.evaluated, builder.uncertified = shared.evaluated, shared.uncertified
		driverMergeReasons(&builder.evaluatedBy, shared.evaluatedBy)
		driverMergeReasons(&builder.uncertifiedBy, shared.uncertifiedBy)
		builder.importAll(driverSorted(shared.imports))
		for value := range shared.paths {
			builder.paths[value] = true
		}
		for value := range shared.buildPaths {
			builder.buildPaths[value] = true
		}
		for value := range shared.tokens {
			builder.tokens[value] = true
		}
		builder.addTokens(strings.Join(rule.block, "\n"))
		pattern := rule.pattern && instance == ""
		expander := parsed.expander(auto)
		// Each complete expansion of the prerequisites is one alternative
		// for the automatic variables; their words together are the edges.
		// Make expands each prerequisite line where it reads it
		// (AFP-V0-3125), so the alternatives are every combination of each
		// line's expansions.
		var prerequisites []string
		expander.autoChoices = map[string][]string{}
		combinations := []string{""}
		for index, line := range rule.prereqs {
			lineExpander := parsed.expander(auto)
			lineExpander.limit = rule.prereqAt[index]
			variants := lineExpander.expandAll(line)
			if lineExpander.ambiguous {
				builder.markComputed("make:prerequisite-ambiguous")
			}
			builder.evaluated = builder.evaluated || lineExpander.evaluated
			driverMergeReasons(&builder.evaluatedBy, lineExpander.evaluatedBy)
			next := make([]string, 0, len(combinations)*len(variants))
			for _, combination := range combinations {
				for _, variant := range variants {
					next = append(next, combination+" "+variant)
				}
			}
			if len(next) > driverMaxVariants {
				builder.markComputed("make:prerequisite-variants")
				next = next[:driverMaxVariants]
			}
			combinations = next
		}
		for _, variant := range combinations {
			words := slices.DeleteFunc(strings.Fields(variant), func(word string) bool { return word == "|" })
			for _, word := range words {
				if !slices.Contains(prerequisites, word) {
					prerequisites = append(prerequisites, word)
				}
			}
			if pattern {
				continue
			}
			first := driverComputed
			if len(words) > 0 {
				first = words[0]
			}
			joined := strings.Join(words, " ")
			for name, value := range map[string]string{"<": first, "^": joined, "+": joined, "?": joined} {
				if !slices.Contains(expander.autoChoices[name], value) {
					expander.autoChoices[name] = append(expander.autoChoices[name], value)
				}
			}
		}
		builder.addTokens(strings.Join(prerequisites, " "))
		for _, word := range prerequisites {
			registry.prerequisite(builder, parsed, included, word, all)
		}
		for _, other := range parsed.order {
			if parsed.rules[other].pattern && other != target && other != instance && driverPatternMatches(other, target) {
				builder.imports[driverMakeUnitID(parsed.path, other)] = true
			}
		}
		for _, inc := range included {
			if inc.unparsable {
				continue
			}
			for _, other := range inc.order {
				if inc.rules[other].pattern && driverPatternMatches(other, target) {
					builder.imports[driverMakeUnitID(inc.path, other)] = true
				}
			}
		}
		// AFP-V0-3121: every complete expansion of a recipe line is scanned,
		// so a computed name whose alternatives are all literal resolves
		// into their edges and leaves no computed site.
		for _, recipe := range rule.recipe {
			for _, line := range expander.expandAll(driverRecipeLine(recipe)) {
				builder.addTokens(line)
				builder.merge(registry, registry.scanBoth(line, parsed.dir))
			}
		}
		for _, script := range expander.shells {
			builder.merge(registry, registry.scanBothOutput(script, parsed.dir))
		}
		builder.readPaths(expander.readPaths)
		if expander.ambiguous {
			builder.markComputed("make:recipe-ambiguous")
		}
		builder.evaluated = builder.evaluated || expander.evaluated
		driverMergeReasons(&builder.evaluatedBy, expander.evaluatedBy)
		// AFP-V0-3600: an evaluated target whose every make value can reach
		// only a GOCACHE value runs literal text, so the AFP-V0-3122 hedge
		// guards no missed alternative. Only a whole-tree reader (AFP-V0-9401)
		// qualifies: every dirty path selects it and its dependents through
		// its file-set edge, so no read outside its recorded edges, which
		// the hedge also covers (AFP-V0-9051), can be missed. It keeps the
		// proof's edges too.
		if builder.evaluated && builder.uncertified && builder.readsTree && !builder.computed && !shared.evaluated && !shared.uncertified {
			if scans, ok := registry.evaluatedCacheOnly(parsed, rule, target); ok {
				builder.evaluated = false
				for _, scan := range scans {
					builder.merge(registry, scan)
				}
			}
		}
		return registry.unit(builder)
	}
	for _, target := range parsed.order {
		rule := parsed.rules[target]
		auto := map[string]string{"@": target, "@D": path.Dir(target), "@F": path.Base(target)}
		if rule.pattern {
			auto = map[string]string{}
		}
		units = append(units, build(target, rule, auto, ""))
	}
	for _, target := range registry.instances[parsed.path] {
		if pattern, stem, ok := parsed.instance(target); ok {
			auto := map[string]string{"@": target, "@D": path.Dir(target), "@F": path.Base(target), "*": stem, "*D": path.Dir(stem), "*F": path.Base(stem)}
			units = append(units, build(target, parsed.rules[pattern], auto, pattern))
		}
	}
	return units
}

// instance returns the one pattern rule of the file that target, named by no
// explicit rule, instantiates, and its stem (NCM-V1-016). There is none when
// an explicit rule names target, when no pattern rule or more than one
// matches it, or when the match is outside the modeled subset: a pattern
// rule with prerequisites (a `%` in them takes the stem), a `::` pattern
// rule, or a pattern with no slash matched against a target in a directory,
// which make matches against the target's file name alone.
func (parsed *driverMakeFile) instance(target string) (string, string, bool) {
	if _, explicit := parsed.rules[target]; explicit || target == "" || strings.ContainsAny(target, "%$") {
		return "", "", false
	}
	found := ""
	for _, name := range parsed.order {
		if rule := parsed.rules[name]; rule.pattern && driverPatternMatches(name, target) {
			if found != "" {
				return "", "", false
			}
			found = name
		}
	}
	if found == "" {
		return "", "", false
	}
	rule := parsed.rules[found]
	if rule.doubleColon || !strings.Contains(found, "/") && strings.Contains(target, "/") {
		return "", "", false
	}
	for _, line := range rule.prereqs {
		if strings.TrimSpace(line) != "" {
			return "", "", false
		}
	}
	prefix, suffix, _ := strings.Cut(found, "%")
	return found, target[len(prefix) : len(target)-len(suffix)], true
}

// prerequisite adds the edge one prerequisite word names: a computed word
// every unit of the file and its statically included make files, a target or a
// pattern rule matching it that unit, and any other word the owner of the file
// it names.
func (registry *driverRegistry) prerequisite(builder *driverUnitBuilder, parsed *driverMakeFile, included []*driverMakeFile, word string, all []string) {
	if driverDynamic(word) {
		builder.importAll(all)
		for _, inc := range included {
			builder.importAll(registry.fileUnits[inc.path])
		}
		return
	}
	matched := false
	matchFile := func(file *driverMakeFile) {
		if file.unparsable {
			return
		}
		if _, known := file.rules[word]; known {
			builder.imports[driverMakeUnitID(file.path, word)] = true
			matched = true
		}
		for _, pattern := range file.order {
			if file.rules[pattern].pattern && driverPatternMatches(pattern, word) {
				builder.imports[driverMakeUnitID(file.path, pattern)] = true
				matched = true
			}
		}
	}
	matchFile(parsed)
	for _, inc := range included {
		matchFile(inc)
	}
	if matched || strings.ContainsAny(word, "%*?[") {
		return
	}
	for _, candidate := range driverVariants(parsed.dir, word) {
		if ValidRelativePath(candidate) {
			builder.paths[candidate] = true
		}
	}
}

// driverRecipeLine drops a recipe line's leading `@`, `-` and `+` prefixes.
func driverRecipeLine(recipe string) string {
	return strings.TrimLeft(recipe, " \t@-+")
}

func driverSortedKeys(values map[string][]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// workflowUnits builds one unit per job of a parsed workflow, or the single
// unparsable-file unit.
func (registry *driverRegistry) workflowUnits(workflow *driverWorkflow, body []byte) []Unit {
	if workflow.unparsable {
		builder := newDriverUnitBuilder(driverWorkflowUnitID(workflow.path, "*"))
		builder.addTokens(driverExpressions(string(body)))
		unit := builder.unit()
		unit.Frontier = []string{FrontierDriverUnparsableFile}
		return []Unit{unit}
	}
	remainderTokens := driverPathTokens(driverExpressions(workflow.remainder))
	topDirectory := workflow.root.get("defaults").get("run").get("working-directory").text()
	topShell := workflow.root.get("defaults").get("run").get("shell").text()
	jobs := workflow.root.get("jobs")
	units := make([]Unit, 0, len(workflow.jobs))
	for _, job := range workflow.jobs {
		node := jobs.get(job)
		jobEnv := driverEnvNames(map[string]bool{}, workflow.root.get("env"), node.get("env"), node.get("container").get("env"))
		builder := newDriverUnitBuilder(driverWorkflowUnitID(workflow.path, job))
		for _, token := range remainderTokens {
			builder.tokens[token] = true
		}
		builder.addTokens(driverExpressions(workflow.blocks[job]))
		for _, needed := range node.get("needs").strings() {
			builder.imports[driverWorkflowUnitID(workflow.path, needed)] = true
		}
		registry.uses(builder, node.get("uses").text())
		directory := node.get("defaults").get("run").get("working-directory").text()
		if directory == "" {
			directory = topDirectory
		}
		shell := node.get("defaults").get("run").get("shell").text()
		if shell == "" {
			shell = topShell
		}
		prefixes := map[string]bool{}
		for _, value := range []string{directory, topDirectory} {
			if value != "" {
				prefixes[value] = true
			}
		}
		steps := node.get("steps")
		if steps != nil && !steps.isSeq {
			builder.markComputed("workflow:steps-not-sequence")
		}
		literalOutputs := driverLiteralOutputSteps(steps)
		if steps != nil && steps.isSeq {
			for _, step := range steps.items {
				uses := step.get("uses").text()
				if strings.HasPrefix(uses, "actions/checkout") {
					if value := step.get("with").get("path").text(); value != "" {
						prefixes[value] = true
					}
				}
				if value := step.get("working-directory").text(); value != "" {
					prefixes[value] = true
				}
			}
			for _, step := range steps.items {
				// Flow maps remain scalars in the YAML subset (AZU-V0-9703).
				// Preserve the job as a computed site instead of skipping it.
				if !step.isMap {
					builder.markComputed("workflow:step-not-map")
				}
				registry.uses(builder, step.get("uses").text())
				script := step.get("run").text()
				if script == "" {
					continue
				}
				cwd := step.get("working-directory").text()
				if cwd == "" {
					cwd = directory
				}
				cwd = driverWorkflowDirectory(cwd)
				stepShell := step.get("shell").text()
				if stepShell == "" {
					stepShell = shell
				}
				registry.runStep(builder, driverOutputExpressions(script, literalOutputs), cwd, stepShell, driverEnvNames(jobEnv, step.get("env")))
			}
		}
		registry.stripPrefixes(builder, prefixes)
		units = append(units, registry.unit(builder))
	}
	return units
}

// driverEnvNames returns the lower-cased names of base and of each env
// block. It returns nil, unknown, when base is nil or a block is present but
// not a plain mapping: a computed env may export any name (AFP-V0-9623).
func driverEnvNames(base map[string]bool, blocks ...*driverYAML) map[string]bool {
	if base == nil {
		return nil
	}
	names := make(map[string]bool, len(base))
	for name := range base {
		names[name] = true
	}
	for _, block := range blocks {
		if block == nil {
			continue
		}
		if !block.isMap {
			return nil
		}
		for _, key := range block.keys {
			names[strings.ToLower(key)] = true
		}
	}
	return names
}

// driverWorkflowDirectory turns a step's working directory into a scan cwd:
// a computed or absolute one is unknown ("").
func driverWorkflowDirectory(value string) string {
	value = driverExpressions(value)
	if value == "" {
		return "."
	}
	if driverDynamic(value) || strings.HasPrefix(value, "/") {
		return ""
	}
	joined := driverJoin(".", value)
	return joined
}

// driverStepShellOptions are the words of GitHub's own bash and sh shell
// templates, which leave the step's narrowing intact (AFP-V0-9628).
var driverStepShellOptions = map[string]bool{"{0}": true, "--noprofile": true, "--norc": true, "-e": true, "-eo": true, "pipefail": true}

// runStep scans one run script, raw before its `${{ }}` expressions are
// replaced. A shell other than sh or bash is read for its literals only and
// marks the step computed. env holds, lower-cased, every name the workflow's
// own env blocks export to the step, and is nil when those are unknown.
func (registry *driverRegistry) runStep(builder *driverUnitBuilder, raw, cwd, shell string, env map[string]bool) {
	script := driverExpressions(raw)
	builder.addTokens(script)
	interpreter := strings.Fields(shell)
	if len(interpreter) > 0 && interpreter[0] != "bash" && interpreter[0] != "sh" {
		builder.markComputed("workflow:shell-unmodelled")
	}
	if lower := strings.ToLower(raw); strings.Contains(lower, "github_env") || strings.Contains(lower, "github_path") ||
		strings.Contains(lower, "github.env") || strings.Contains(lower, "github.path") {
		// AFP-V0-9626: a write to either file changes the environment or
		// command path of the job's later steps, however the script names it.
		builder.markComputed("workflow:github-env-file")
	}
	for _, option := range interpreter[min(1, len(interpreter)):] {
		if !driverStepShellOptions[option] {
			// AFP-V0-9628: an option such as -a or -o allexport exports
			// every assignment; no narrowing applies to the step.
			env = nil
		}
	}
	scan := newDriverScan()
	scan.source = registry.source
	scan.envKnown, scan.envNames = env != nil, env
	scan.scanShell(script, cwd, registry.module)
	if cwd != "." {
		scan.scanShell(script, ".", registry.module)
	}
	builder.merge(registry, scan)
}

// uses adds the edge a job- or step-level `uses:` names: a local reusable
// workflow's jobs or a local action's unit.
func (registry *driverRegistry) uses(builder *driverUnitBuilder, value string) {
	if !strings.HasPrefix(value, "./") {
		return
	}
	target := path.Clean(strings.TrimPrefix(value, "./"))
	builder.tokens[target] = ValidRelativePath(target)
	if !ValidRelativePath(target) {
		delete(builder.tokens, target)
		builder.markComputed("workflow:uses-invalid")
		return
	}
	if ids, present := registry.fileUnits[target]; present {
		builder.importAll(ids)
		return
	}
	if _, present := registry.actions[target]; present {
		builder.imports[driverActionUnitID(target)] = true
	} else {
		// AZU-V0-9853: unresolved local actions, including those outside
		// .github/actions, may run checks anywhere in the repository.
		builder.markComputed("workflow:uses-unresolved")
	}
}

// stripPrefixes adds, for each path import or build path import under a
// directory the job checks out into or runs from, the same path relative to
// the repository root: the job's workspace may hold the repository at that
// directory.
func (registry *driverRegistry) stripPrefixes(builder *driverUnitBuilder, prefixes map[string]bool) {
	for prefix := range prefixes {
		clean := driverJoin(".", driverExpressions(prefix))
		if clean == "" || clean == "." || driverDynamic(clean) {
			continue
		}
		for _, paths := range []map[string]bool{builder.paths, builder.buildPaths} {
			for value := range paths {
				switch {
				case value == clean+"/...":
					paths["..."] = true
				case strings.HasPrefix(value, clean+"/"):
					paths[strings.TrimPrefix(value, clean+"/")] = true
				}
			}
		}
	}
}

func driverActionUnitID(directory string) string {
	return DriverNamespace + ":action:" + directory
}

// actionUnit builds a local action's unit: its run steps scanned and its
// whole text read for literals.
func (registry *driverRegistry) actionUnit(file string, body []byte) Unit {
	directory := path.Dir(file)
	builder := newDriverUnitBuilder(driverActionUnitID(directory))
	builder.addTokens(driverExpressions(string(body)))
	root, _, err := parseDriverYAML(string(body))
	if err != nil {
		unit := builder.unit()
		unit.Frontier = []string{FrontierDriverUnparsableFile}
		return unit
	}
	steps := root.get("runs").get("steps")
	if steps != nil && !steps.isSeq {
		builder.markComputed("workflow:steps-not-sequence")
	}
	literalOutputs := driverLiteralOutputSteps(steps)
	if steps != nil && steps.isSeq {
		for _, step := range steps.items {
			// AZU-V0-9852: use the workflow's fallback for unsupported steps.
			if !step.isMap {
				builder.markComputed("workflow:step-not-map")
			}
			registry.uses(builder, step.get("uses").text())
			if script := step.get("run").text(); script != "" {
				cwd := driverWorkflowDirectory(step.get("working-directory").text())
				// The caller's step env is unknown here (AFP-V0-9623).
				registry.runStep(builder, driverOutputExpressions(script, literalOutputs), cwd, step.get("shell").text(), nil)
			}
		}
	}
	if using := root.get("runs").get("using").text(); using != "" && using != "composite" {
		// A JavaScript or container action runs files of its own directory.
		builder.paths[directory+"/..."] = true
	}
	return registry.unit(builder)
}

// DriverRevision is one driver file's content at the plan's base and in the
// working tree, which attributes its diff to targets and jobs (AZU-V0-001).
type DriverRevision struct {
	Base       []byte
	Head       []byte
	BaseExists bool
	HeadExists bool
}

// WithDriverContent returns a copy of the graph that attributes a dirty
// driver file's diff with the given revisions. A dirty driver file without
// one selects every unit of the file.
func (graph *Graph) WithDriverContent(revisions map[string]DriverRevision) *Graph {
	copied := *graph
	copied.driverContent = revisions
	return &copied
}

// driverIndex maps each driver file to its units, and each local action
// directory to its unit.
func (graph *Graph) driverIndex() map[string][]string {
	index := map[string][]string{}
	for _, id := range graph.order {
		file, ok := driverUnitFile(id)
		if ok {
			index[file] = append(index[file], id)
		}
	}
	return index
}

// driverUnitFile is the file (or, for an action, the directory) a driver
// unit comes from.
func driverUnitFile(id string) (string, bool) {
	rest, ok := strings.CutPrefix(id, DriverNamespace+":")
	if !ok {
		return "", false
	}
	switch {
	case strings.HasPrefix(rest, "make:"):
		file, _, _ := strings.Cut(strings.TrimPrefix(rest, "make:"), "#")
		return file, true
	case strings.HasPrefix(rest, "ci:"):
		file, _, _ := strings.Cut(strings.TrimPrefix(rest, "ci:"), "#")
		return file, true
	case strings.HasPrefix(rest, "action:"):
		return strings.TrimPrefix(rest, "action:"), true
	}
	return "", false
}

// driverSeed seeds the driver units a dirty driver input changes and reports
// whether the claimant accounted for the path (AZU-V0-001). A hunk inside a
// target's or job's text seeds that unit; any other change, a file either
// side of which is outside the parsed subset, or a file without revisions
// seeds every unit of the file. A deleted file or a removed target or job
// seeds every driver unit. A path with no unit that is not a deletion is not
// accounted for, so it stays an unindexed source path.
func (graph *Graph) driverSeed(path string, seeds map[string]Witness) bool {
	if _, present := graph.claimants[DriverNamespace]; !present || !DriverInput(path) {
		return false
	}
	revision, known := graph.driverContent[path]
	ids := graph.driverFiles[path]
	if len(ids) == 0 {
		if action := graph.driverAction(path); action != "" {
			ids = []string{action}
		}
	}
	add := func(id string) {
		if _, already := seeds[id]; !already {
			seeds[id] = Witness{Kind: WitnessDirectSource, DirtyPath: path, Via: []string{id}}
		}
	}
	all := func(values []string) bool {
		for _, id := range values {
			add(id)
		}
		return true
	}
	// A deleted file or a removed target or job leaves whatever invoked it
	// unresolved in the head graph, so every driver unit is selected.
	every := func() bool {
		for _, id := range graph.order {
			if strings.HasPrefix(id, DriverNamespace+":") {
				add(id)
			}
		}
		return true
	}
	if known && !revision.HeadExists {
		if !revision.BaseExists {
			return len(ids) != 0 && all(ids)
		}
		return every()
	}
	if len(ids) == 0 {
		return false
	}
	if !known || !revision.BaseExists || strings.HasPrefix(path, ".github/actions/") {
		return all(ids)
	}
	var base, head map[string]string
	var baseRest, headRest string
	var baseOK, headOK bool
	if strings.HasPrefix(path, ".github/workflows/") {
		base, baseRest, baseOK = driverWorkflowBlocks(path, revision.Base)
		head, headRest, headOK = driverWorkflowBlocks(path, revision.Head)
	} else {
		base, baseRest, baseOK = driverMakeBlocks(path, revision.Base)
		head, headRest, headOK = driverMakeBlocks(path, revision.Head)
	}
	if !baseOK || !headOK || baseRest != headRest {
		return all(ids)
	}
	for id := range base {
		if _, kept := head[id]; !kept {
			return every()
		}
	}
	for _, id := range ids {
		if text, present := head[id]; !present || base[id] != text {
			add(id)
		}
	}
	return true
}

// driverAction is the unit of the local action whose directory holds path.
func (graph *Graph) driverAction(path string) string {
	for directory := relativeDirectory(path); directory != "." && directory != ".github/actions"; directory = relativeDirectory(directory) {
		id := driverActionUnitID(directory)
		if _, present := graph.units[id]; present {
			return id
		}
	}
	return ""
}

func driverWorkflowBlocks(file string, body []byte) (map[string]string, string, bool) {
	workflow := parseDriverWorkflow(file, body)
	if workflow.unparsable {
		return nil, "", false
	}
	blocks := make(map[string]string, len(workflow.blocks))
	for job, text := range workflow.blocks {
		blocks[driverWorkflowUnitID(file, job)] = text
	}
	return blocks, workflow.remainder, true
}

// driverSelectable reports a driver unit a plan can select: an explicit make
// target or a parsed workflow job.
func driverSelectable(id string) bool {
	rest, ok := strings.CutPrefix(id, DriverNamespace+":")
	if !ok {
		return false
	}
	_, target, found := strings.Cut(rest, "#")
	if !found || target == "*" {
		return false
	}
	return strings.HasPrefix(rest, "ci:") || strings.HasPrefix(rest, "make:") && !strings.Contains(target, "%")
}

// driverSelection is the selection of a reached driver unit: a make target
// with the argv that runs it, or a workflow job left to CI.
func (graph *Graph) driverSelection(id string, witness Witness) (Selection, bool) {
	if !driverSelectable(id) {
		return Selection{}, false
	}
	rest := strings.TrimPrefix(id, DriverNamespace+":")
	selection := Selection{UnitID: id, Tests: []string{}, Witness: witness}
	if file, ok := strings.CutPrefix(rest, "ci:"); ok {
		workflow, job, _ := strings.Cut(file, "#")
		selection.Kind, selection.Workflow, selection.Job = SelectionKindCIJob, workflow, job
		return selection, true
	}
	file, target, _ := strings.Cut(strings.TrimPrefix(rest, "make:"), "#")
	directory, base := path.Dir(file), path.Base(file)
	argv := []string{"make"}
	if directory != "." {
		argv = append(argv, "-C", directory)
	}
	if graph.driverDefaultFile(directory) != file {
		argv = append(argv, "-f", base)
	}
	selection.Kind, selection.Argv = SelectionKindDriverTarget, append(argv, target)
	return selection, true
}

// driverDefaultFile is the make file GNU make reads in directory when none is
// named.
func (graph *Graph) driverDefaultFile(directory string) string {
	for _, name := range []string{"GNUmakefile", "makefile", "Makefile"} {
		candidate := name
		if directory != "." {
			candidate = directory + "/" + name
		}
		if len(graph.driverFiles[candidate]) != 0 {
			return candidate
		}
	}
	return ""
}

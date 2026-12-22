package affected

import (
	"github.com/Beamfall/corvint/internal/repopath"

	json "encoding/json/v2"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Witness kinds. Every selected unit names exactly one machine-checkable
// witness, per LPCV-V0-013.
const (
	WitnessDirectSource = "DIRECT_SOURCE_CHANGE"
	WitnessDirectTest   = "DIRECT_TEST_CHANGE"
	WitnessDependency   = "DEPENDENCY_PATH"
	// WitnessPathLiteralReader names a unit whose own files carry a string
	// literal naming a dirty path no plugin owns (AFP-V0-021).
	WitnessPathLiteralReader = "PATH_LITERAL_READER"
	// WitnessPathGlobReader names a unit whose own files pass a literal glob
	// pattern, named in Witness.Glob, that matches a dirty path (AFP-V0-401).
	WitnessPathGlobReader = "PATH_GLOB_READER"
	// WitnessEnclosingPackage names a Go package whose directory encloses a
	// dirty path no Go file of it declares: a fixture, an embedded asset, or
	// other data its tests or build may read (V1-0340, AFP-V0-012 rule (b)).
	WitnessEnclosingPackage = "ENCLOSING_PACKAGE"
	// WitnessUnboundedReader names a unit whose reads no literal bounds, so it
	// is selected on any dirty path (AFP-V0-012 rule (d)).
	WitnessUnboundedReader = "UNBOUNDED_READER"
	// WitnessDeclaredReadScope names a unit whose declared read scope holds a
	// dirty path (AFP-V0-023).
	WitnessDeclaredReadScope = "DECLARED_READ_SCOPE"
	// WitnessAdvisoryConstant names a unit reached through at least one
	// advisory edge, such as a Ruby constant reference that autoloading maps
	// to the dirty unit (RUBY-AFFECTED-V0-009): the dependency is inferred
	// from a naming convention, not from an explicit load.
	WitnessAdvisoryConstant = "ADVISORY_CONSTANT_REFERENCE"
	// WitnessRouteDispatch names a unit reached through at least one
	// route-dispatch edge (Unit.RouteDispatchImports), such as a Rails
	// request spec reaching a controller it names by no constant
	// (RUBY-AFFECTED-V0-049).
	WitnessRouteDispatch = "ROUTE_DISPATCH_BOOT"
)

// Exclusion reasons. Every eligible unit that is not selected carries one,
// per LPCV-V0-014.
const (
	ExcludedNoDependencyPath = "NO_DEPENDENCY_PATH_TO_DIRTY_UNIT"
)

// Widening reasons. Any of these makes the plan's scope UNKNOWN, per
// LPCV-V0-016: uncertainty widens rather than disappearing.
const (
	// UnknownUnindexedSourcePath reports a dirty path a language plugin claims
	// as its own source text but which no unit declares. A new file, a rename,
	// or an excluded build variant produces this.
	UnknownUnindexedSourcePath = "UNINDEXED_SOURCE_PATH"
	// UnknownUnownedDirtyPath reports a dirty path no plugin claims. Build
	// configuration, generators, fixtures, and data files land here: they may
	// affect any unit, so the exclusion set cannot be justified.
	UnknownUnownedDirtyPath = "UNOWNED_DIRTY_PATH"
	// UnknownLanguageFrontier reports that a plugin could not resolve part of
	// its own graph exactly.
	UnknownLanguageFrontier = "LANGUAGE_FRONTIER"
	// UnknownNoSelectableTest reports a changed unit (one owning a dirty path)
	// that no selectable test checks under its plugin's rule (AFP-V0-020).
	UnknownNoSelectableTest = "NO_SELECTABLE_TEST"
	// UnknownUnselectedBinaryConsumer reports a file the project declares as
	// running the built binary of a Go command this change reaches, when no
	// selected unit carries it as a test (AFP-V0-762).
	UnknownUnselectedBinaryConsumer = "UNSELECTED_BINARY_CONSUMER"
)

// Scope axes, per the LPCV result-axis rule. Selection produces scope only;
// execution status and currency belong to the runtime provider and the caller.
const (
	ScopeBounded = "BOUNDED"
	ScopeUnknown = "UNKNOWN"
)

// Witness is the reason one unit entered the plan.
//
// Via is the dependency chain from the unit that directly contains DirtyPath to
// the selected unit, inclusive at both ends. For a direct change it holds one
// element.
type Witness struct {
	Kind      string   `json:"kind"`
	DirtyPath string   `json:"dirtyPath"`
	Via       []string `json:"via"`
	// Cause is set on an UNBOUNDED_READER witness only: the unit whose own
	// file or unresolved runtime edge makes the selected unit's reads
	// unbounded, and why (AFP-V0-192, CIN-V1-941).
	Cause *UnboundedCause `json:"cause,omitempty"`
	// Glob is set on a PATH_GLOB_READER witness only: the unit's literal glob
	// pattern that matches DirtyPath (AFP-V0-401), and on a
	// DECLARED_TEST_OWNER witness: the owner pattern (AFP-V0-2482).
	Glob string `json:"glob,omitempty"`
	// ReadScope names the project declaration and matching entry (TSP-V0-1062).
	ReadScope *ReadScopeCause `json:"readScope,omitempty"`
	// link holds the chain by reference while the selector runs, in place of
	// Via (V1-2979, AFP-V0-641); see via.go.
	link *viaLink
}

// MarshalJSON labels the representative unbounded dirty path as any path (TSP-V0-7303).
func (witness Witness) MarshalJSON() ([]byte, error) {
	type wire Witness
	return json.Marshal(struct {
		wire
		AnyDirtyPath bool `json:"anyDirtyPath,omitzero"`
	}{wire: wire(witness), AnyDirtyPath: witness.Kind == WitnessUnboundedReader})
}

// ReadScopeCause explains a declared reader, including implicit own-subtree reads.
type ReadScopeCause struct {
	Declaration string `json:"declaration"`
	Entry       string `json:"entry"`
}

// UnboundedCause names why an UNBOUNDED_READER unit can read any dirty path:
// Unit is the unit itself, or the root-locating unit it depends on or whose
// dependent its tests import, and Reads is that unit's unboundedReads or its
// unresolved runtime-edge degradation (CIN-V1-941).
type UnboundedCause struct {
	Unit  string `json:"unit"`
	Reads string `json:"reads"`
}

// TierFlow identifies selection from accepted flow evidence (LEV-V1-009).
const TierFlow = "flow"

// Selection is one unit whose tests the plan requires.
type Selection struct {
	// LEV-V1-009/010: populated by the default evidence reader; an exact
	// result is never claimed by a plan before execution.
	Tier     string   `json:"tier,omitempty"`
	Exact    *bool    `json:"exact,omitempty"`
	Instance string   `json:"instance,omitempty"`
	Reason   string   `json:"reason,omitempty"`
	Rank     []string `json:"rank,omitempty"`

	Kind    string   `json:"kind,omitempty"`
	Run     []string `json:"run,omitempty"`
	UnitID  string   `json:"unitId"`
	Tests   []string `json:"tests"`
	Witness Witness  `json:"witness"`
	// Kind is SelectionKindDriverTarget or SelectionKindCIJob for a driver
	// unit (AZU-V0-001), empty for a unit whose Tests the runner runs.
	// Argv runs a selected make target from the repository root.
	Argv []string `json:"argv,omitempty"`
	// Workflow and Job name a selected workflow job, left to CI.
	Workflow string `json:"workflow,omitempty"`
	Job      string `json:"job,omitempty"`
	// Flows names, for a DECLARED_CONSUMER bound to flows, the bound flows
	// the change reaches (AFU-V1-1651); omitted for every other selection.
	Flows []string `json:"flows,omitempty"`
	// TestKind is the declared test kind, unit, integration, e2e or UNKNOWN
	// (APK-V0-002); present only when the repository declares its flows.
	TestKind string `json:"testKind,omitempty"`
}

// Exclusion is a bounded certificate for one eligible unit the plan did not
// select. It names the inspected universe and the condition that invalidates
// it. It is never a claim that the unit's tests cannot fail.
type Exclusion struct {
	UnitID       string `json:"unitId"`
	Reason       string `json:"reason"`
	Universe     string `json:"universe"`
	Invalidation string `json:"invalidation"`
}

// Unknown is one widening reason together with the input that raised it.
type Unknown struct {
	Reason string `json:"reason"`
	Detail string `json:"detail"`
	// Hint is optional operator guidance that never changes selection or
	// scope; Detail stays the bare value consumers key on (AFP-V0-494).
	Hint string `json:"hint,omitempty"`
}

// Plan is the selection result: what to verify, what was deliberately left out
// and why, and what could not be justified at all.
type Plan struct {
	// FullInstances carries execution fallbacks independently of display tiers.
	// It is private planning state, never part of the affected wire contract.
	FullInstances map[string]string `json:"-"`

	GraphDigest string   `json:"graphDigest"`
	Dirty       []string `json:"dirty"`
	// GoChanges explains stopped compile propagation (AFP-V0-3323).
	GoChanges []GoChange `json:"goChanges,omitempty"`
	// Deleted names, in Dirty order, each dirty path absent from the tree
	// the graph was observed from: a file the change deletes or renames
	// away (AFP-V0-2206). The caller fills it; it is omitted when no dirty
	// path is absent and in a sparse checkout, where an absent path may lie
	// outside the cone (AFP-V0-821).
	Deleted  []string    `json:"deleted,omitempty"`
	Scope    string      `json:"scope"`
	Selected []Selection `json:"selected"`
	Excluded []Exclusion `json:"excluded"`
	Unknown  []Unknown   `json:"unknown"`
	// Uncovered states proven coverage gaps without widening selection (AZU-V0-006).
	Uncovered []Unknown `json:"uncovered,omitempty"`
	// NonSource names the dirty paths classified as task state (AFP-V0-088),
	// declared documentation (AFP-V0-160) or declared runtime-readers data
	// (AFP-V0-602), not source: the TASK_STORE_PROJECTION group first, then
	// the DECLARED_DOCUMENTATION group, then one DECLARED_RUNTIME_READERS
	// group per declared entry, then the CORVINT_DECLARATION group of a
	// declaration itself (AFP-V0-443). It is omitted when empty.
	NonSource []NonSource `json:"nonSource,omitempty"`
	// FrontierSites counts the repository's frontier sites by reason,
	// whether or not this dirty set reaches them, so progress toward a
	// bounded scope can be measured (AFP-V0-381). It is omitted when the
	// repository has no frontier.
	FrontierSites map[string]int `json:"frontierSites,omitempty"`
	// FrontierExcluded names each plugin whose graph frontier this plan
	// leaves out of Unknown because the change reaches only terminal units of
	// it, with the reasons left out and those units (AFP-V0-560). It is
	// omitted when no frontier is left out.
	FrontierExcluded []FrontierExclusion `json:"frontierExcluded,omitempty"`
	// GoAdditive holds the additive-change record of each Go package the
	// golang plugin examined, NARROWED or FALLBACK with its reason
	// (ADN-V0-001). It is omitted when the graph carries no record.
	GoAdditive []GoAdditive `json:"goAdditive,omitempty"`
	// GoAdditiveExcluded holds each unit with tests the plan leaves out only
	// because a NARROWED record pruned the import edges it would be reached
	// through (ADN-V0-005). These units are in neither Selected nor Excluded:
	// plan.excluded[].reason and .invalidation are closed enumerations
	// (CCF-V1-007 (d)), so the narrowing is carried in this optional member
	// instead (CCF-V1-006). It is omitted when no unit is left out this way.
	GoAdditiveExcluded []GoAdditiveExclusion `json:"goAdditiveExcluded,omitempty"`
	// FrontierBearers names, for each LANGUAGE_FRONTIER entry of Unknown,
	// what made it bear: the participating plugin, the reached or narrowed
	// unit with the witness that reached it, the plugin raised by a dirty
	// path no plugin owns, or the plugin left out only by the terminal rule
	// (TSP-V0-942). It restates Unknown and never changes selection or
	// scope; it is omitted when no frontier bears.
	FrontierBearers []FrontierBearer `json:"frontierBearers,omitempty"`
	// MustRun names every declared must-run unit the plan selects whatever
	// reaches it, sorted by unit then entry (AFP-V0-2484). It is omitted
	// when none is declared or nothing is dirty.
	MustRun []MustRun `json:"mustRun,omitempty"`
	// DeclaredOwners names every unit an owner pattern selects for the plan,
	// whatever reached it first, sorted by unit then pattern (AFP-V0-2489).
	// It is omitted when no owner matches a dirty path.
	DeclaredOwners []DeclaredOwner `json:"declaredOwners,omitempty"`
	// E2EOmitted names each flow-bound declared consumer the plan leaves
	// out, with the reviewed flow links that explain every changed path
	// reaching its commands (AFU-V1-1653); omitted when none is left out.
	E2EOmitted []E2EOmission `json:"e2eOmitted,omitempty"`
	// E2E is the E2E test selection of a repository that declares its flows
	// (APK-V0-001); omitted without the declaration.
	E2E *E2EPlan `json:"e2e,omitempty"`
	// ChangeStatusNarrowed names each unit the plan does not select only
	// because change status narrowed a name-listing read or a name-only walk,
	// with the gate and the dirty paths' statuses (AFP-V0-11054). It is
	// reporting only and omitted when no unit was dropped.
	ChangeStatusNarrowed []StatusNarrowing `json:"changeStatusNarrowed,omitempty"`
}

// FrontierBearer is one source that made the frontier entry Detail bear on a
// plan (TSP-V0-942). Via is one of the FrontierBearer* constants. Language
// names the plugin for a plugin-level source and Unit the unit for a
// unit-level one; Witness and DirtyPath are the reaching witness's kind and
// dirty path for a reached unit, and DirtyPath the first unowned path for an
// unowned-path source. An OMITTED entry closes a detail whose unit sources
// exceed MaxFrontierBearerUnits, with Count the number left out.
type FrontierBearer struct {
	Detail    string `json:"detail"`
	Via       string `json:"via"`
	Language  string `json:"language,omitempty"`
	Unit      string `json:"unit,omitempty"`
	Witness   string `json:"witness,omitempty"`
	DirtyPath string `json:"dirtyPath,omitempty"`
	Count     int    `json:"count,omitempty"`
}

// The FrontierBearer.Via values (TSP-V0-942).
const (
	FrontierBearerParticipating = "PARTICIPATING_PLUGIN"
	FrontierBearerReachedUnit   = "REACHED_UNIT"
	FrontierBearerNarrowedUnit  = "NARROWED_READER"
	FrontierBearerUnownedPath   = "UNOWNED_DIRTY_PATH"
	FrontierBearerTerminal      = "CROSS_LANGUAGE_ENTRY"
	FrontierBearerOmitted       = "OMITTED"
)

// MaxFrontierBearerUnits bounds the unit sources FrontierBearers lists per
// frontier entry; the rest are counted in one OMITTED entry (TSP-V0-942).
const MaxFrontierBearerUnits = 16

// FrontierExclusion records one plugin whose graph frontier a plan does not
// name: no dirty path is that plugin's or unowned, and every reached unit of it
// is a terminal selection, so no edge the frontier hides can carry the change
// further (AFP-V0-560).
type FrontierExclusion struct {
	Language string   `json:"language"`
	Reason   string   `json:"reason"`
	Frontier []string `json:"frontier"`
	Units    []string `json:"units"`
}

// FrontierExclusionReason explains terminal exclusions without unowned paths.
const FrontierExclusionReason = "no dirty path is this plugin's or unowned, and the change reaches its units only as reader or binary-exec selections the traversal does not continue from, so no edge its frontier hides can change this plan"

// Select computes the plan for one dirty path set.
//
// The traversal is a breadth-first sweep over reverse dependency edges from
// every unit that directly contains a dirty path, except a Go unit whose dirty
// paths are all its own test files, which is selected alone (AFP-V0-036).
// Breadth-first order plus
// sorted expansion makes the witness for each reached unit the shortest chain,
// broken by the lexicographically smallest dirty path, so the plan is
// deterministic for fixed inputs (LPCV-V0-019).
//
// A unit is traversed whether or not it declares tests; it is selected only if
// it declares at least one, because a unit with no tests contributes no check.
// A changed unit that no selectable test checks is named in Uncovered after
// caller inspection (AZU-V0-006), or Unknown when inbound callers are unresolved;
// untestedRules holds each plugin's initial rule (AFP-V0-020).
// Every dirty path also selects the units whose path literals name it
// (AFP-V0-021); an unowned path stays unknown all the same, except a Tasks
// store projection path no unit names, which is classified as task state in
// plan.NonSource instead (AFP-V0-088), and a path the repository declares as
// documentation, whose readers are selected and which is listed there too
// (AFP-V0-160), and the declaration itself when no unit names it (AFP-V0-443).
//
// Selected units are emitted in the AFP-V0-007 order: witness chain length
// ascending, shared directory prefix with the witness's dirty path descending,
// unit id ascending. Exclusions stay in unit id order.
//
// Every selected witness carries its whole chain in Via; SelectLinked is the
// same plan with the chains shared by reference (AFP-V0-641).
func Select(graph *Graph, dirty []string) Plan {
	plan := selectPlan(graph, dirty)
	plan.MaterializeVia()
	return plan
}

// selectPlan is Select with the witness chains the traversal built still held
// by reference (SelectLinked).
func selectPlan(graph *Graph, dirty []string) Plan {
	normalized := NormalizePaths(dirty)
	plan := Plan{
		GraphDigest: graph.digest,
		Dirty:       normalized,
		GoChanges:   graph.goChanges(normalized),
		Scope:       ScopeBounded,
		Selected:    []Selection{},
		Excluded:    []Exclusion{},
		Unknown:     []Unknown{},
	}
	reached, seeds, unknown, narrowed, reads, carried, followed, additive, rebuilt := graph.reach(normalized, true)
	graph.driverSites(reached, followed, normalized)
	plan.GoAdditive = additiveSummary(additive)
	through := graph.additiveExclusions(normalized, additive)
	plan.NonSource, unknown = graph.taskState(unknown)
	documentation, unknown := graph.documentationPaths(unknown)
	plan.NonSource = append(plan.NonSource, documentation...)
	runtimeReaders, unknown := graph.runtimeReaderPaths(unknown)
	plan.NonSource = append(plan.NonSource, runtimeReaders...)
	nonSource, unknown := graph.nonSourcePaths(unknown)
	owned, unknown := graph.ownedPaths(unknown)
	declaration, unknown := graph.declarationPath(unknown)
	// AFP-V0-2488: an owner-declared path stays unowned for the frontier rules,
	// so a declaration never removes a LANGUAGE_FRONTIER entry.
	frontierNonSource := append(slices.Clip(plan.NonSource), declaration...)
	// A declared non-source path, like an owned one, stays unowned for the
	// frontier rules, so it still bears the AFP-V0-511 cascade (AZU-V0-002).
	plan.NonSource = append(plan.NonSource, nonSource...)
	plan.NonSource = append(plan.NonSource, owned...)
	plan.NonSource = append(plan.NonSource, declaration...)
	// Each bearing OUTBOUND or PACKAGE_RUNNABLE entry selects its site units
	// (frontierSiteClosure), which can reach further units and make further
	// plugins take part, so the bearing frontier is recomputed to a fixed
	// point (AZU-V0-003); every round reaches or follows a new unit, so the
	// loop is bounded by the unit count.
	frontier, excluded, bearers, involved, closable := graph.frontierUnknowns(reached, narrowed, reads, carried, followed, normalized, frontierNonSource)
	for graph.frontierSiteClosure(closable, reached, carried, followed, normalized) {
		frontier, excluded, bearers, involved, closable = graph.frontierUnknowns(reached, narrowed, reads, carried, followed, normalized, frontierNonSource)
	}
	plan.Unknown = append(frontier, unknown...)
	plan.FrontierExcluded = excluded
	plan.FrontierBearers = bearers
	plan.Unknown = append(plan.Unknown, graph.tokenBounds(reached, normalized)...)
	plan.Unknown = append(plan.Unknown, graph.gatedLocatorsChanged(normalized)...)
	if _, closed := graph.inboundRevisionPaths(normalized); !closed {
		plan.Unknown = append(plan.Unknown, foreignCallersChanged(normalized)...)
	}
	plan.Unknown = append(plan.Unknown, shellReadScopesChanged(normalized)...)
	plan.MustRun = graph.mustRunOf(reached, normalized)
	plan.DeclaredOwners = graph.declaredOwnersOf(normalized)
	plan.Unknown = append(plan.Unknown, shellTestInputsChanged(normalized)...)
	plan.Unknown = append(plan.Unknown, graph.symlinkTargets(normalized)...)
	graph.selectOwnershipAudit(&plan, reached, normalized)
	coverageReaders := make(map[string]map[string]Witness)
	// AZU-V0-006: the coverage proof counts a caller only when this plan runs
	// its tests (a reached non-driver unit is selected below, and one reached
	// only by the ownership audit runs that audit alone) or its declared
	// consumers (selectDeclaredConsumers runs those of a rebuilt command).
	runs := func(id string) bool {
		witness, hit := reached[id]
		_, built := rebuilt[id]
		return hit && witness.Kind != WitnessOwnershipAudit && len(graph.units[id].Tests) != 0 || built && strings.HasPrefix(id, "go:") && len(graph.units[id].ExecConsumerRuns) != 0
	}
	narrowedOut := func(id string) bool {
		_, hit := reached[id]
		_, additiveOnly := through[id]
		return !hit && additiveOnly
	}
	// One goStructure scan per plan, shared by every comment-only check.
	var structureDone bool
	var structureChanged, structureTraversed, structureEnclosing map[string]Witness
	structure := func() (map[string]Witness, map[string]Witness, map[string]Witness) {
		if !structureDone {
			structureChanged, structureTraversed, structureEnclosing = graph.goStructure(graph.compilingPaths(normalized))
			structureDone = true
		}
		return structureChanged, structureTraversed, structureEnclosing
	}
	for _, id := range graph.order {
		unit := graph.units[id]
		if _, changed := seeds[id]; changed && graph.untested(id) && !graph.commentOnlyUnit(id, seeds[id], normalized, structure) {
			gap, uncertain := graph.coverageGap(id, seeds[id], reached, normalized, coverageReaders, runs, narrowedOut)
			if uncertain {
				plan.Unknown = append(plan.Unknown, Unknown{Reason: UnknownNoSelectableTest, Detail: id})
			} else if gap {
				plan.Uncovered = append(plan.Uncovered, Unknown{Reason: UnknownNoSelectableTest, Detail: id})
			}
		}
		if strings.HasPrefix(id, DriverNamespace+":") {
			// A reached make target or workflow job is selected whatever
			// reached it; a driver unit is never excluded (AZU-V0-001).
			if witness, hit := reached[id]; hit {
				if selection, ok := graph.driverSelection(id, witness); ok {
					plan.Selected = append(plan.Selected, selection)
				}
			}
			continue
		}
		if len(unit.Tests) == 0 {
			continue
		}
		witness, hit := reached[id]
		if narrowedBy, additiveOnly := through[id]; !hit && additiveOnly {
			plan.GoAdditiveExcluded = append(plan.GoAdditiveExcluded, GoAdditiveExclusion{
				UnitID:       id,
				Through:      narrowedBy,
				Universe:     graph.digest,
				Invalidation: GoAdditiveInvalidation,
			})
			continue
		}
		if !hit {
			plan.Excluded = append(plan.Excluded, Exclusion{
				UnitID:       id,
				Reason:       ExcludedNoDependencyPath,
				Universe:     graph.digest,
				Invalidation: "NEW_DEPENDENCY_EDGE_OR_DIRTY_PATH",
			})
			continue
		}
		plan.Selected = append(plan.Selected, Selection{
			UnitID:  id,
			Tests:   append([]string(nil), unit.Tests...),
			Witness: witness,
		})
	}
	for i := range plan.Selected {
		selection := &plan.Selected[i]
		if selection.Witness.Kind == WitnessOwnershipAudit {
			selection.Tests = []string{OwnershipAuditTestPath}
			selection.Argv = []string{"go", "test", "-run", "^(" + OwnershipAuditTest + ")$", strings.TrimPrefix(selection.UnitID, "go:")}
		}
	}
	plan.Selected = graph.selectDeclaredConsumers(rebuilt, plan.Selected)
	graph.rank(plan.Selected)
	plan.Unknown = append(plan.Unknown, graph.unselectedConsumers(reached, rebuilt, plan.Selected)...)
	graph.ownershipHints(plan.Unknown)
	graph.symlinkHints(plan.Unknown)
	instructionHints(plan.Unknown)
	driverInputHints(plan.Unknown)
	plan.FrontierSites = graph.planFrontierSites(involved, plan.Unknown)
	if len(plan.Unknown) != 0 {
		plan.Scope = ScopeUnknown
	}
	plan.ChangeStatusNarrowed = graph.statusNarrowed(plan)
	return plan
}

// reach computes the reached universe once for Select and ReachedUnitIDs, so
// the delta unit denominator cannot drift from the selected plan. followed
// holds the units whose dependents the plan walks: every unit a reverse
// dependency traversal expands, from the dirty paths' owners, from a
// test-less reader of an unowned or untested path (AFP-V0-495, AZU-V0-006),
// and on any dirty path from a root locator (AFP-V0-012 rule (d)). A test user, exec user, path reader,
// own-reason unbounded reader or scoped reader is selected without its
// dependents (AFP-V0-581). carried holds the units testlessReaderUsers
// traversed (AFP-V0-560).
//
// ownTests false leaves out the step that selects a test-only Go unit for its
// own changed test files, so the caller sees only what else reached it
// (ReachedBeyondOwnTests). No later step propagates from that step's entries:
// builtCommands runs before it, and the readers and test-less reader steps
// expand only from paths and readers, so dropping it changes no other unit.
//
// additive holds the ADN-V0-001 records with their final states.
//
// rebuilt holds the witnesses whose build the change reaches: those the
// dependency traversal walks to and those an enclosed path reaches, before a
// later step replaces a unit's witness with its own test change
// (AFP-V0-762).
func (graph *Graph) reach(normalized []string, ownTests bool) (reached, seeds map[string]Witness, unknown []Unknown, narrowed, reads, carried, followed map[string]bool, additive []GoAdditive, rebuilt map[string]Witness) {
	seeds, unknown = graph.seed(normalized)
	compiling := graph.compilingPaths(normalized)
	compileSeeds, _ := graph.seed(compiling)
	changed, traversed, enclosing := graph.goStructure(compiling)
	contained := graph.testOnlyGoUnits(compileSeeds, compiling, changed, traversed)
	mergeWitnesses(seeds, changed)
	start := make(map[string]Witness, len(seeds)+len(traversed))
	mergeWitnesses(start, compileSeeds)
	mergeWitnesses(start, changed)
	mergeWitnesses(start, traversed)
	for id := range contained {
		delete(start, id)
	}
	// A package's tests do not affect ordinary importers, but drivers run
	// those tests. Start at their direct driver callers and follow from there.
	for _, id := range sortedKeys(contained) {
		for _, caller := range graph.dependents[id] {
			if strings.HasPrefix(caller, DriverNamespace+":") {
				addWitness(start, caller, Witness{Kind: WitnessDependency, DirtyPath: compileSeeds[id].DirtyPath, link: compileSeeds[id].extended(caller)})
			}
		}
	}
	reached, allowed, additive := graph.additiveTraverse(start, traversed, enclosing, normalized)
	followed = make(map[string]bool, len(reached))
	rebuilt = make(map[string]Witness, len(reached)+len(enclosing))
	for id, witness := range reached {
		followed[id] = true
		rebuilt[id] = witness
	}
	mergeWitnesses(rebuilt, enclosing)
	unbounded := graph.unboundedDirty(normalized)
	if len(unbounded) != 0 {
		for id := range graph.locatorReach {
			followed[id] = true
		}
	}
	built := graph.builtCommands(reached, enclosing)
	graph.testUsersOf(reached, allowed)
	if ownTests {
		for id := range contained {
			reached[id] = compileSeeds[id]
		}
	}
	mergeWitnesses(reached, enclosing)
	graph.execUsersOf(reached, built)
	graph.importGraphReadersOf(reached, normalized)
	// Keep the owning package cheap and conservative, but add it only after
	// compile/exec propagation. Byte readers below still see every dirty path.
	for _, relative := range normalized {
		if id, owned := graph.owner[relative]; owned && graph.goCommentOnly[relative] && strings.HasPrefix(id, "go:") && (ownTests || !strings.HasSuffix(relative, "_test.go")) {
			addWitness(reached, id, Witness{Kind: WitnessDirectSource, DirtyPath: relative, Via: []string{id}})
		}
	}
	narrowed, reads = graph.readers(reached, normalized)
	carried = graph.testlessReaderUsers(reached, normalized, followed)
	graph.commentSourceReadersOf(reached, normalized, followed)
	graph.unboundedReadersOf(reached, unbounded)
	graph.scopedReadersOf(reached, normalized)
	for id := range graph.deletedScriptObserversOf(reached, normalized, followed) {
		if carried == nil {
			carried = make(map[string]bool)
		}
		carried[id] = true
	}
	graph.existenceReadersOf(reached, normalized)
	graph.ownersOf(reached, normalized)
	graph.testEmbedReadersOf(reached, normalized)
	graph.inboundRuntimeCallers(reached, followed, normalized)
	graph.inboundRevisionCallers(reached, followed, normalized)
	// The widening is independent of dirty-path ownership and semantic pruning.
	// Even a changed holder test or a newly analyzable source keeps the whole closure.
	if len(normalized) != 0 {
		for id, witness := range graph.runtimeWidening {
			witness.DirtyPath = normalized[0]
			reached[id] = witness
			followed[id] = true
			// An unresolved edge cannot prove that a command's build is
			// unaffected, even when the dirty path is only a holder test.
			// Carry the whole closure into runnable consumers and warnings.
			rebuilt[id] = witness
		}
	}
	return reached, seeds, unknown, narrowed, reads, carried, followed, additive, rebuilt
}

func relativeDirectory(relative string) string {
	index := strings.LastIndex(relative, "/")
	if index < 0 {
		return "."
	}
	return relative[:index]
}

// rank orders selections in place by the three AFP-V0-007 keys: the length of
// the witness chain (reverse-dependency distance from the dirty path), then the
// unit's proximity to the witness's dirty path (longer shared directory prefix
// first), then unit id. Every key is a function of the graph and the dirty set,
// so the order is as deterministic as the plan itself.
func (graph *Graph) rank(selected []Selection) {
	proximity := make(map[string]int, len(selected))
	for _, selection := range selected {
		proximity[selection.UnitID] = graph.proximity(selection)
	}
	sort.SliceStable(selected, func(i, j int) bool {
		left, right := selected[i], selected[j]
		if left.Witness.ViaLength() != right.Witness.ViaLength() {
			return left.Witness.ViaLength() < right.Witness.ViaLength()
		}
		if proximity[left.UnitID] != proximity[right.UnitID] {
			return proximity[left.UnitID] > proximity[right.UnitID]
		}
		return left.UnitID < right.UnitID
	})
}

// proximity is the longest run of leading directory components any of the
// unit's sources or tests shares with the witness's dirty path.
func (graph *Graph) proximity(selection Selection) int {
	dirty := directoryComponents(selection.Witness.DirtyPath)
	unit := graph.units[selection.UnitID]
	longest := 0
	for _, owned := range unit.Sources {
		longest = max(longest, sharedPrefix(directoryComponents(owned), dirty))
	}
	for _, owned := range unit.Tests {
		longest = max(longest, sharedPrefix(directoryComponents(owned), dirty))
	}
	return longest
}

// directoryComponents splits the directory part of a canonical relative path;
// a path at the repository root has none.
func directoryComponents(value string) []string {
	slash := strings.LastIndex(value, "/")
	if slash < 0 {
		return nil
	}
	return strings.Split(value[:slash], "/")
}

func sharedPrefix(left, right []string) int {
	count := 0
	for count < len(left) && count < len(right) && left[count] == right[count] {
		count++
	}
	return count
}

// seed maps every dirty path to the unit that declares it, and reports the
// paths that could not be mapped. A unit's witness is its smallest dirty
// source path, else its smallest dirty test path, so a unit that propagates to
// its dependents names a path that can reach them (AFP-V0-036).
func (graph *Graph) seed(dirty []string) (map[string]Witness, []Unknown) {
	seeds := make(map[string]Witness)
	unknown := make([]Unknown, 0)
	var packages map[string]string
	fixtureClaims := map[string]bool{}
	for _, path := range dirty {
		id, owned := graph.owner[path]
		if !owned {
			if path == GatedRootLocatorsPath {
				// TSP-V0-608: a bounded declaration edit seeds the packages
				// whose entries changed; the path keeps its own
				// classification below, and an unbounded edit its unknown.
				if gated, closed := graph.gatedLocatorSeeds(); closed {
					for seed, witness := range gated {
						if _, already := seeds[seed]; !already {
							seeds[seed] = witness
						}
					}
				}
			}
			// A path inside a runnable unobserved directory also names that
			// directory's own test root, whether or not a plugin claims it
			// (AFP-V0-650); the observed side's selection is unchanged.
			module, inModule := graph.unobservedModule(path)
			if graph.driverSeed(path, seeds) {
				// The driver claimant attributes the change to its targets
				// and jobs (AZU-V0-001); readers of the file are selected as
				// before.
				if inModule {
					unknown = append(unknown, module)
				}
				continue
			}
			if packages == nil {
				packages = graph.goPackageDirectories()
			}
			entry := graph.unownedUnknown(path, packages, fixtureClaims)
			// AFP-V0-9013, AFP-V0-9311: reader confinement proves data attribution,
			// not that an omitted compiled source has no missing dependency edges.
			if entry.Reason == UnknownUnownedDirtyPath && graph.goReadData(path, packages) {
				// Every unit that can read it is selected (AFP-V0-600,
				// AFP-V0-601); it stays unowned for frontierUnknowns.
				if inModule {
					unknown = append(unknown, module)
				}
				continue
			}
			if graph.admittedDeletion(path, packages) {
				// Rule (a) selects its base package and that package's
				// importers (AFP-V0-620, AFP-V0-2610), or the importers of
				// its deleted package (AFP-V0-821); a deleted fixture's
				// readers and hosting package are selected by rules (b)
				// and (c) (AFP-V0-2740). A path
				// inside a runnable unobserved directory still names that
				// directory's test root, as the read-data branch does.
				if inModule {
					unknown = append(unknown, module)
				}
				continue
			}
			if inModule && entry != module {
				unknown = append(unknown, module)
			}
			unknown = append(unknown, entry)
			unknown = append(unknown, graph.suiteInputCompanions(entry)...)
			continue
		}
		kind := graph.witnessKind(id, path)
		if existing, already := seeds[id]; already && (existing.Kind != WitnessDirectTest || kind != WitnessDirectSource) {
			continue
		}
		seeds[id] = Witness{Kind: kind, DirtyPath: path, Via: []string{id}}
	}
	return seeds, unknown
}

// testOnlyGoUnits names the Go units every dirty path of which is one of the
// unit's own declared `_test.go` files, and which no structural rule also
// changes (AFP-V0-036). Go compiles a test file only into its own package's
// test binary, and no other package can import it, so such a unit is selected
// for its own tests and is not a traversal root: neither its importers nor the
// units whose tests import it are reached through it. Every other plugin, an
// unindexed test path (rule (a)) and a data path (rule (b)) keep the
// conservative traversal; path readers are attributed per dirty path as before.
func (graph *Graph) testOnlyGoUnits(seeds map[string]Witness, dirty []string, changed, traversed map[string]Witness) map[string]bool {
	contained := make(map[string]bool)
	for id, witness := range seeds {
		if strings.HasPrefix(id, "go:") && witness.Kind == WitnessDirectTest {
			contained[id] = true
		}
	}
	for _, path := range dirty {
		id, owned := graph.owner[path]
		if owned && (!strings.HasSuffix(path, "_test.go") || graph.witnessKind(id, path) != WitnessDirectTest) {
			delete(contained, id)
		}
	}
	for id := range changed {
		delete(contained, id)
	}
	for id := range traversed {
		delete(contained, id)
	}
	return contained
}

// frontierUnknowns names, in reason order, the frontier of every participating
// plugin, the unit frontier of every reached unit (V1-0289) and of every
// narrowed reader (AFP-V0-072(4)) whose bearing condition holds
// (AFP-V0-581). A dirty path no plugin owns also
// raises, from every other plugin, each frontier entry whose hidden edge could
// bind that path, and every entry of a plugin that reads the path as an input
// to its resolution (AFP-V0-511). A clean plan names none. It also returns, in
// language order, the plugins left out only because the change reaches
// nothing of them but terminal units, with the graph frontier reasons no other
// source names (AFP-V0-560); an unowned path normally promotes terminal
// readers to participation. Newly tracked fixtures with selected Go hosts
// instead retain the per-reason unowned-path proof (AZU-V0-9901). A unit the plan follows the dependents of
// (AFP-V0-581) is no terminal selection. It last returns, for each named
// entry, the sources that made it bear (TSP-V0-942).
func (graph *Graph) frontierUnknowns(reached map[string]Witness, narrowed, reads, carried, followed map[string]bool, dirty []string, nonSource []NonSource) ([]Unknown, []FrontierExclusion, []FrontierBearer, []string, []Unknown) {
	reasons := make(map[string]bool)
	sources := make(map[string][]FrontierBearer)
	bear := func(source FrontierBearer) {
		sources[source.Detail] = append(sources[source.Detail], source)
	}
	involved, unowned, terminal := graph.participants(reached, carried, followed, dirty, nonSource)
	dirtyPaths, unownedPaths := splitPaths(dirty), splitPaths(unowned)
	siteScopedHints := make(map[string]string)
	readerHints := make(map[string]string)
	participating := make(map[string]bool, len(involved))
	// A participating plugin's entry whose every site lies in a hosted
	// `testdata` directory the change neither touches nor reaches, and whose
	// reason binds only the plugin's own paths or its runner configuration,
	// is closed by the fixture's Go host instead of bearing (AZU-V0-211); a
	// dirty resolution input of the plugin turns the rule off for it.
	hosted := graph.hostedFixtures(reached, carried, followed, dirty)
	fixtureClosed := make(map[string][]string)
	hostedBy := make(map[string]map[string]bool)
	for _, name := range involved {
		participating[name] = true
		steered := graph.steeredBy(name, dirty)
		for _, reason := range graph.frontierBy[name] {
			if !steered && !graph.entryNamesAny(name, reason, dirtyPaths) {
				if verdict := graph.frontierEntryVerdict(name, reason, hosted, reached, followed, dirty, false); verdict.closed && verdict.fixture {
					fixtureClosed[name] = append(fixtureClosed[name], reason)
					if hostedBy[name] == nil {
						hostedBy[name] = make(map[string]bool)
					}
					for _, host := range verdict.hosts {
						hostedBy[name][host] = true
					}
					continue
				}
			}
			reasons[reason] = true
			if graph.sourceOnlyBare(name, reason) {
				readerHints[reason] = graph.unownedReaderHint(name, reached, dirty, unownedPaths)
			}
			bear(FrontierBearer{Detail: reason, Via: FrontierBearerParticipating, Language: name})
		}
	}
	for id, witness := range reached {
		if graph.frontierBears(id, witness, followed, reads) && graph.ownFilesBear(id, dirty) {
			for _, reason := range graph.units[id].Frontier {
				if reason == FrontierDriverComputedInvocation {
					// A reached site is selected with its dependents, which
					// is every unit the hidden edge can reach (driverSites).
					continue
				}
				reasons[reason] = true
				bear(FrontierBearer{Detail: reason, Via: FrontierBearerReachedUnit, Unit: id, Witness: witness.Kind, DirtyPath: witness.DirtyPath})
			}
		}
	}
	// A site-scoped unit entry bears wherever its plugin-wide form would bear
	// without a reached unit (SATS-V0-764): every entry on a dirty resolution
	// input, and an entry the unowned-path rule keeps on a dirty path no
	// plugin owns. It is named with the plugin, as a plugin entry would be.
	siteHint := ""
	if len(unowned) > 0 {
		siteHint = unownedFrontierHint(unowned)
	}
	for _, name := range graph.languages {
		if !graph.siteScoped[name] {
			continue
		}
		steered := graph.steeredBy(name, dirty)
		if !steered && len(unowned) == 0 {
			continue
		}
		closed := graph.hostedFixtureDirectories(unowned)
		if graph.listsBelowAny(name, closed) {
			closed = nil
		}
		// steeredBy tests paths one at a time, so a steered plugin has a
		// steering path and an unsteered one has an unowned path.
		path := graph.steeringPath(name, dirty, unowned)
		for _, id := range graph.unitIDs(name) {
			for _, reason := range graph.units[id].Frontier {
				if !steered && (!graph.bearsOnUnowned(name, reason, closed, unownedPaths) || graph.unownedOutsideRunnerSite(name, reason, unownedPaths)) {
					continue
				}
				bear(FrontierBearer{Detail: reason, Via: FrontierBearerUnownedPath, Language: name, DirtyPath: path})
				if !reasons[reason] {
					reasons[reason] = true
					if !steered {
						siteScopedHints[reason] = siteHint
					}
				}
			}
		}
	}
	for id := range narrowed {
		// A narrowed reader is unreached. Reached, it would be a path reader,
		// whose frontier bears whatever the plan follows (AFP-V0-581 (2)), so
		// the narrowing removes no entry (AFP-V0-072(4)). An own-files
		// frontier bears on the same dirty paths whatever reached the unit.
		if !graph.ownFilesBear(id, dirty) {
			continue
		}
		for _, reason := range graph.units[id].Frontier {
			reasons[reason] = true
			bear(FrontierBearer{Detail: reason, Via: FrontierBearerNarrowedUnit, Unit: id})
		}
	}
	// An entry of a plugin that owns no dirty path and reaches no changed
	// unit bears only through a path no plugin owns (AFP-V0-511); its Hint
	// names that path, so the count is explained (AFP-V0-929).
	hints := make(map[string]string)
	for reason, hint := range siteScopedHints {
		hints[reason] = hint
	}
	for reason, hint := range readerHints {
		hints[reason] = hint
	}
	if len(unowned) > 0 {
		fixtures := graph.hostedFixtureDirectories(unowned)
		hint := unownedFrontierHint(unowned)
		for _, name := range graph.languages {
			if participating[name] {
				continue
			}
			closed := fixtures
			if graph.listsBelowAny(name, fixtures) {
				closed = nil
			}
			steered := graph.readsResolutionInput(name, unowned)
			for _, entry := range graph.frontierBy[name] {
				if !steered && !graph.entryNamesAny(name, entry, unownedPaths) {
					verdict := graph.frontierEntryVerdict(name, entry, hosted, reached, followed, dirty, false)
					if verdict.closed && verdict.fixture {
						fixtureClosed[name] = append(fixtureClosed[name], entry)
						if hostedBy[name] == nil {
							hostedBy[name] = make(map[string]bool)
						}
						for _, host := range verdict.hosts {
							hostedBy[name][host] = true
						}
						continue
					}
				}
				if steered || (graph.bearsOnUnowned(name, entry, closed, unownedPaths) && !graph.unownedOutsideRunnerSite(name, entry, unownedPaths)) {
					bear(FrontierBearer{Detail: entry, Via: FrontierBearerUnownedPath, Language: name, DirtyPath: unowned[0]})
					if !reasons[entry] {
						reasons[entry] = true
						hints[entry] = hint
						if graph.sourceOnlyBare(name, entry) {
							hints[entry] += unboundedReadHint(graph.frontierSitesBy[name][entry])
						}
					}
				}
			}
		}
	}
	// A plugin left out only by the terminal rule still names the entries
	// that stand for a runtime edge from another plugin's code into its units,
	// which no traversal can see, unless a declared runtime edge models the
	// entry's site (AFP-V0-818, AFP-V0-819). A dirty set of declared data
	// alone changes no plugin's code, so no such edge carries it (AFP-V0-987).
	if changesCode(dirty, nonSource) {
		for name := range terminal {
			for _, entry := range graph.crossLanguageEntries(name) {
				reasons[entry] = true
				bear(FrontierBearer{Detail: entry, Via: FrontierBearerTerminal, Language: name})
			}
		}
	}
	for _, name := range graph.languages {
		route, names := graph.claimants[name].(FrontierRoute)
		if !names {
			continue
		}
		for _, entry := range graph.frontierBy[name] {
			if text := route.FrontierRoute(entry); reasons[entry] && text != "" {
				hints[entry] = strings.TrimPrefix(hints[entry]+"; "+text, "; ")
			}
		}
	}
	unknown := make([]Unknown, 0, len(reasons))
	// A plan with a dirty path no plugin owns stays UNKNOWN whatever the
	// frontier says, so no selection can close an entry on it (AZU-V0-212).
	var closable []Unknown
	for _, reason := range sortedKeys(reasons) {
		if id := graph.inboundRuntimeSite(reason); id != "" {
			if _, selected := reached[id]; selected {
				delete(sources, reason)
				continue
			}
		}
		// An OUTBOUND entry whose site units the plan selects with their
		// dependents, and a PACKAGE_RUNNABLE entry whose runnable site units
		// it selects, are discharged (AZU-V0-003, AZU-V0-008): the
		// selections are what the hidden edge could reach.
		name, _, _ := strings.Cut(reason, ":")
		if closed, hint := graph.frontierSiteClosed(name, reason, hosted, reached, followed, dirty, len(unowned) == 0); closed {
			delete(sources, reason)
			continue
		} else if hint != "" {
			hints[reason] = strings.TrimPrefix(hints[reason]+"; "+hint, "; ")
		}
		entry := Unknown{Reason: UnknownLanguageFrontier, Detail: reason, Hint: hints[reason]}
		unknown = append(unknown, entry)
		if len(unowned) == 0 && slices.Contains(graph.frontierBy[name], reason) {
			closable = append(closable, entry)
		}
	}
	// Runtime degradation always bears on its reached test holders. Add its
	// entry and sources together so the ordinary ordering and cap also apply.
	for _, edge := range graph.degradedRuntimeEdges {
		detail := runtimeEdgeDegradation(edge)
		unknown = append(unknown, Unknown{Reason: UnknownLanguageFrontier, Detail: detail})
		for id, witness := range reached {
			if slices.ContainsFunc(graph.units[id].Tests, func(p string) bool {
				return runtimeEdgeHolds(edge.Tests, p)
			}) {
				bear(FrontierBearer{Detail: detail, Via: FrontierBearerReachedUnit,
					Unit: id, Witness: witness.Kind, DirtyPath: witness.DirtyPath})
			}
		}
	}
	var excluded []FrontierExclusion
	names := make([]string, 0, len(terminal))
	for name := range terminal {
		names = append(names, name)
	}
	sort.Strings(names)
	fixtureHosts := graph.ownershipFixtureHosts(unowned, reached)
	for _, name := range names {
		left := make([]string, 0, len(graph.frontierBy[name]))
		for _, reason := range graph.frontierBy[name] {
			if !reasons[reason] {
				left = append(left, reason)
			}
		}
		if len(left) == 0 {
			continue
		}
		sort.Strings(left)
		units := terminal[name]
		sort.Strings(units)
		reason := FrontierExclusionReason
		if len(fixtureHosts) > 0 {
			reason = graph.ownershipFixtureExclusionReason(name, fixtureHosts, left)
		}
		excluded = append(excluded, FrontierExclusion{Language: name, Reason: reason, Frontier: left, Units: units})
	}
	for _, name := range sortedKeys(func() map[string]bool {
		set := make(map[string]bool, len(fixtureClosed))
		for name := range fixtureClosed {
			set[name] = true
		}
		return set
	}()) {
		left := fixtureClosed[name]
		sort.Strings(left)
		excluded = append(excluded, FrontierExclusion{Language: name, Reason: HostedFixtureExclusionReason, Frontier: left, Units: sortedKeys(hostedBy[name])})
	}
	return unknown, excluded, frontierBearerList(sources), involved, closable
}

// frontierBearerList orders each entry's sources (by Via, Language, Unit,
// Witness, DirtyPath), drops duplicates and keeps at most
// MaxFrontierBearerUnits unit sources per entry, counting the rest in one
// OMITTED entry (TSP-V0-942).
func frontierBearerList(sources map[string][]FrontierBearer) []FrontierBearer {
	var list []FrontierBearer
	details := make([]string, 0, len(sources))
	for detail := range sources {
		details = append(details, detail)
	}
	sort.Strings(details)
	for _, detail := range details {
		entries := sources[detail]
		sort.Slice(entries, func(i, j int) bool {
			a, b := entries[i], entries[j]
			if a.Via != b.Via {
				return a.Via < b.Via
			}
			if a.Language != b.Language {
				return a.Language < b.Language
			}
			if a.Unit != b.Unit {
				return a.Unit < b.Unit
			}
			if a.Witness != b.Witness {
				return a.Witness < b.Witness
			}
			return a.DirtyPath < b.DirtyPath
		})
		units, omitted := 0, 0
		for index, entry := range entries {
			if index > 0 && entry == entries[index-1] {
				continue
			}
			if entry.Unit != "" {
				if units == MaxFrontierBearerUnits {
					omitted++
					continue
				}
				units++
			}
			list = append(list, entry)
		}
		if omitted != 0 {
			list = append(list, FrontierBearer{Detail: detail, Via: FrontierBearerOmitted, Count: omitted})
		}
	}
	return list
}

// unownedFrontierHint is the Hint of a frontier entry that bears only
// because a dirty path is owned by no plugin (AFP-V0-929): the first such path
// in byte order and how many more there are.
func unownedFrontierHint(unowned []string) string {
	more := ""
	if len(unowned) > 1 {
		more = fmt.Sprintf(" (and %d more UNOWNED_DIRTY_PATH)", len(unowned)-1)
	}
	return "bears only because no plugin owns the dirty path " + strconv.Quote(unowned[0]) + more + ": this plugin owns no dirty path and reaches no changed unit"
}

// changesCode reports whether a dirty path is not declared data: every path
// outside the TASK_STORE_PROJECTION, DECLARED_DOCUMENTATION and
// DECLARED_RUNTIME_READERS groups may be another plugin's code, which an
// end-to-end runtime edge could carry into a terminal unit (AFP-V0-818). A
// declared runtime-readers path is read only by the units the reader rules
// select, by the repository's declaration (AFP-V0-602), and a task-state or
// documentation path by no test, so a dirty set of such paths alone reaches
// no runtime edge (AFP-V0-987). A Corvint declaration still changes what
// the plugins model, so it counts as code here.
func changesCode(dirty []string, nonSource []NonSource) bool {
	data := make(map[string]bool)
	for _, group := range nonSource {
		switch group.Class {
		case ClassTaskStoreProjection, ClassDeclaredDocumentation, ClassDeclaredRuntimeReaders:
			for _, path := range group.Paths {
				data[path] = true
			}
		}
	}
	for _, path := range dirty {
		if !data[path] {
			return true
		}
	}
	return false
}

// frontierBears reports whether unit id's Frontier bears on a plan that
// reached it with this witness and followed set: always (V1-0289), or only
// when the plan follows its dependents or the unit's own code reads a dirty
// path (AFP-V0-581). A path reader's own code may read the path, so what the
// unit does can change with it and the hidden edges from its dependents bear;
// a plan that follows no dependents of it is where the frontier is the only
// thing that names them. Whether it reads one is decided by its own literals
// and globs, not by which witness won: reads holds each unit reached first
// some other way whose own literal or glob also names a dirty path. The
// selections that concern only the unit's tests (a test user, a declared-scope
// reader, an own-reason unbounded reader that does not locate the root, an
// executable user) leave it unnamed when it reads no dirty path.
func (graph *Graph) frontierBears(id string, witness Witness, followed, reads map[string]bool) bool {
	if graph.units[id].FrontierBears != FrontierBearsOnDependents || followed[id] || reads[id] {
		return true
	}
	return witness.Kind == WitnessPathLiteralReader || witness.Kind == WitnessPathGlobReader
}

// ownFilesBear reports whether unit id's Frontier can bear on a plan with
// this dirty set under its FrontierBears value: always, unless the value is
// FrontierBearsOnOwnFiles, which bears only when a dirty path lies directly in
// the unit's own directory or in one of its ancestors (TSP-V0-001). The unit's
// directory holds every file of a Go package, so it is where a file is added,
// deleted or gains or loses a build constraint; an ancestor holds the module
// and workspace manifests and the build configuration that choose the
// toolchain and tags. A change anywhere else changes no file the variants are
// chosen from. A unit with no file has no directory to scope by, so its
// frontier always bears.
func (graph *Graph) ownFilesBear(id string, dirty []string) bool {
	unit := graph.units[id]
	if unit.FrontierBears != FrontierBearsOnOwnFiles {
		return true
	}
	files := append(append([]string(nil), unit.Sources...), unit.Tests...)
	if len(files) == 0 {
		return true
	}
	directory := relativeDirectory(files[0])
	for _, dirtyPath := range dirty {
		parent := relativeDirectory(dirtyPath)
		if parent == "." || parent == directory || strings.HasPrefix(directory, parent+"/") {
			return true
		}
	}
	return false
}

// participants lists the plugins a plan with this dirty set takes part in: one
// that owns a dirty path or a unit the change propagates through, and one whose
// units read any path. It also returns, sorted, every dirty path owned by
// none, since a path no plugin claims may be an edge any plugin could not
// resolve; frontierUnknowns asks each remaining plugin which of its frontier
// entries could bind such a path (AFP-V0-511). A path classified as task state
// or declared documentation is no such edge, so it involves no plugin
// (AFP-V0-088, AFP-V0-160). An empty dirty set changes nothing a frontier could
// hide an edge from, so no plugin takes part in it (V1-2126). A unit reached
// only as a terminal selection (terminalWitness) that no traversal carried the
// change through (carried) and whose dependents the plan does not follow
// (followed, AFP-V0-581) involves no plugin: the third result maps each
// plugin left out that way to those units (AFP-V0-560). Once a dirty path is
// owned by none, the terminal rule is off and such a plugin takes part, as a
// plugin with a reached unit does under AFP-V0-511 (3): the AFP-V0-560
// soundness argument needs an unowned path to make every reached plugin take
// part. AZU-V0-9901 permits terminal status for tracked fixture membership
// changes with selected Go hosts, while preserving each unowned-path proof.
// An admitted deletion (admittedDeletion: AFP-V0-2610, AFP-V0-821,
// AFP-V0-2740, AFP-V0-2749) is listed among the unowned paths although
// claimantsOf names its claimant, which still takes part. Hosted Swift
// manifests also keep both obligations after metadata reclassification.
func (graph *Graph) participants(reached map[string]Witness, carried, followed map[string]bool, dirty []string, nonSource []NonSource) (involved, unowned []string, terminal map[string][]string) {
	if len(dirty) == 0 {
		return nil, nil, nil
	}
	names := make(map[string]bool)
	terminal = make(map[string][]string)
	for id, witness := range reached {
		name, _, _ := strings.Cut(id, ":")
		// An unbounded reader keeps its plugin whatever its witness: the
		// AFP-V0-560 argument covers only readers whose reads are bounded.
		// One whose tests alone run a root-locating command reads nothing
		// unbounded with its own code: it is terminal as a BINARY_EXEC
		// runner is (AFP-V0-2991). terminalReach is the one statement of
		// the rule, shared with the hosted-fixture rule (AZU-V0-211).
		if graph.terminalReach(id, witness, carried, followed) {
			terminal[name] = append(terminal[name], id)
			continue
		}
		names[name] = true
	}
	for _, name := range graph.languages {
		if reader, reads := graph.claimants[name].(PathReader); reads && reader.ReadsAnyPath() {
			names[name] = true
		}
	}
	taskState := make(map[string]bool)
	for _, group := range nonSource {
		for _, path := range group.Paths {
			taskState[path] = true
		}
	}
	paths := make(map[string]bool)
	var packages map[string]string
	for _, path := range dirty {
		if taskState[path] {
			continue
		}
		claimed := graph.claimantsOf(path)
		if len(claimed) == 0 {
			paths[path] = true
		} else if _, owned := graph.owner[path]; !owned {
			// An admitted deletion (a deleted Go source, Go package or
			// fixture: AFP-V0-2610, AFP-V0-821, AFP-V0-2740, AFP-V0-2749)
			// raises no UNINDEXED_SOURCE_PATH although a plugin's Owns claims
			// it, so it stays unowned here: every other plugin's unowned-path
			// checks still see it. The claimant takes part as the owner of a
			// dirty path. Hosted Swift manifests keep the same dual obligation
			// when their source claim is reclassified as fixture metadata.
			if packages == nil {
				packages = graph.goPackageDirectories()
			}
			if graph.admittedDeletion(path, packages) || slices.Contains(claimed, "swift") && graph.hostedSwiftManifest(path, packages) {
				paths[path] = true
			}
		}
		for _, name := range claimed {
			names[name] = true
		}
	}
	// Keep every unowned path for frontierUnknowns to classify per plugin
	// and reason. A selected Go fixture host cannot close a computed reader
	// in another language or an undeclared FrontierReach (AZU-V0-9901).
	frontierPaths := sortedKeys(paths)
	if len(frontierPaths) > 0 && len(graph.ownershipFixtureHosts(frontierPaths, reached)) == 0 {
		for name := range terminal {
			names[name] = true
		}
		terminal = nil
	}
	for name := range names {
		delete(terminal, name)
	}
	return sortedKeys(names), frontierPaths, terminal
}

// hostedFixtureDirectories returns, for the dirty paths no plugin owns, the
// `testdata` directories they lie below when a Go unit hosts every one of them
// (AFP-V0-446's hosting rule); it returns nil as soon as one path is no such
// fixture, because the Go-fixture rule then holds for none of the plan.
func (graph *Graph) hostedFixtureDirectories(unowned []string) []string {
	packages := graph.goPackageDirectories()
	directories := make(map[string]bool, len(unowned))
	for _, path := range unowned {
		directory := fixtureDirectory(path)
		if directory == "" || !graph.goUnitAbove(directory, packages) {
			return nil
		}
		directories[directory] = true
	}
	return sortedKeys(directories)
}

// bearsOnUnowned reports whether one frontier entry of a plugin that neither
// owns a dirty path nor reaches a changed unit could still hide an edge to a
// dirty path no plugin owns (AFP-V0-511). It fails closed: an entry is dropped
// only when the plugin declares its reason source-bound, or declares it
// fixture-closed while every unowned path lies in one of the given Go-hosted
// `testdata` directories, below which the plugin lists no path, and the entry
// locates no site there. A `+N` bound hides sites the rule cannot inspect, so
// it is kept.
func (graph *Graph) bearsOnUnowned(name, entry string, fixtures []string, unowned []splitPath) bool {
	fields := strings.SplitN(entry, ":", 4)
	if len(fields) < 2 {
		return true
	}
	reason := fields[0] + ":" + fields[1]
	if graph.sourceBound[name][reason] {
		if len(fields) == 2 {
			// Source-only resolution proves a bare reason cannot bind a
			// foreign path, independently of site records (AFP-V0-511).
			// The sites a plugin records for such a reason are the files
			// whose own reads it cannot bound, and any of them may open the
			// path (SATS-V0-771).
			if graph.sourceOnlyBare(name, reason) {
				return len(graph.frontierSitesBy[name][reason]) != 0
			}
		}
		return graph.entryNamesAny(name, entry, unowned)
	}
	if !graph.fixtureClosed[name][reason] || len(fixtures) == 0 {
		return true
	}
	site := ""
	if len(fields) > 2 {
		site = fields[2]
	}
	if strings.HasPrefix(site, "+") {
		return true
	}
	for _, directory := range fixtures {
		if strings.HasPrefix(site, directory+"/") {
			return true
		}
	}
	return false
}

// sourceOnlyBare reports a bare entry whose reason the plugin declares both
// source-bound and source-only (AFP-V0-511).
func (graph *Graph) sourceOnlyBare(name, entry string) bool {
	only, declares := graph.claimants[name].(SourceOnlyFrontiers)
	return declares && graph.sourceBound[name][entry] && slices.Contains(only.SourceOnlyFrontiers(), entry)
}

// hintedReaders bounds the reader files or units one Hint names.
const hintedReaders = 3

// unownedReaderHint names the units of a plugin that owns no dirty path whose
// own literal names a dirty path no plugin owns, so an entry that bears because
// of them says which unit reads what (SATS-V0-771). It is empty otherwise.
func (graph *Graph) unownedReaderHint(name string, reached map[string]Witness, dirty []string, unowned []splitPath) string {
	for _, path := range dirty {
		if slices.Contains(graph.claimantsOf(path), name) {
			return ""
		}
	}
	var readers []string
	for _, id := range graph.unitIDs(name) {
		witness, selected := reached[id]
		if !selected || witness.Kind != WitnessPathLiteralReader {
			continue
		}
		if slices.ContainsFunc(unowned, func(path splitPath) bool { return path.path == witness.DirtyPath }) {
			readers = append(readers, id+" names "+strconv.Quote(witness.DirtyPath))
		}
	}
	if len(readers) == 0 {
		return ""
	}
	return "this plugin owns no dirty path, but a unit names one that no plugin owns: " + boundedList(readers)
}

// unboundedReadHint names the files that may open a path their text does not
// show, which keep a source-only entry on every unowned path (SATS-V0-771).
func unboundedReadHint(sites []string) string {
	if len(sites) == 0 {
		return ""
	}
	return "; it may be read by a file that opens a path its text does not show: " + boundedList(sites)
}

// boundedList joins the first hintedReaders items and counts the rest.
func boundedList(items []string) string {
	if len(items) <= hintedReaders {
		return strings.Join(items, ", ")
	}
	return fmt.Sprintf("%s (and %d more)", strings.Join(items[:hintedReaders], ", "), len(items)-hintedReaders)
}

// entryNamesAny preserves a source-bound site's explicit reads before applying
// the declaration's negative proof (AZU-V1-960). Alias targets live in the
// unit's tokens; overflow entries use the complete site record. A located
// site with no owner, a missing site record, or a bounded token set cannot
// prove absence of a read. Only nonempty, owned site lists with complete token sets can.
func (graph *Graph) entryNamesAny(name, entry string, dirty []splitPath) bool {
	sites := graph.frontierEntrySites(name, entry)
	if len(sites) == 0 {
		return true
	}
	for _, site := range sites {
		file := graph.siteFile(site)
		id, owned := graph.owner[file]
		if !owned || graph.units[id].PathTokensBounded {
			return true
		}
		tokens := graph.unitPathTokens(id)
		// Display tokens also retain unresolved literal references that an
		// adapter did not put in its path-token index.
		var displayed []pathToken
		if _, token, found := strings.Cut(site, "`"); found {
			if token, _, closed := strings.Cut(token, "`"); closed {
				displayed = []pathToken{newPathToken(token)}
			}
		}
		for _, path := range dirty {
			if path.path == file || namesAnyShaped(tokens, path.parts, path.shape, false) || namesAnyShaped(displayed, path.parts, path.shape, false) {
				return true
			}
		}
	}
	return false
}

// unownedOutsideRunnerSite proves that every unowned path is outside a
// located, fixture-closed runner site's hidden edges (AFP-V0-2600). This is
// used only for a plugin with no dirty source, reached unit or resolution
// input. Its modelled read/dependency edges have therefore already been
// checked. The remaining hidden edge binds a runner, the plugin's own units
// or an ancestor configuration, as FrontierReach declares. Unknown sites,
// driver inputs and unhosted fixtures retain the conservative floor.
func (graph *Graph) unownedOutsideRunnerSite(name, entry string, unowned []splitPath) bool {
	fields := strings.SplitN(entry, ":", 4)
	if len(fields) < 3 || !graph.ancestorBound[name][fields[0]+":"+fields[1]] {
		return false
	}
	site := fields[2]
	if !strings.HasPrefix(graph.owner[site], name+":") {
		return false
	}
	directory := relativeDirectory(site)
	for _, split := range unowned {
		dirtyPath := split.path
		if DriverInput(dirtyPath) {
			return false
		}
		if fixtureDirectory(dirtyPath) != "" {
			fixtures := graph.hostedFixtureDirectories([]string{dirtyPath})
			if len(fixtures) == 0 || graph.listsBelowAny(name, fixtures) || graph.bearsOnUnowned(name, entry, fixtures, unowned) {
				return false
			}
			continue
		}
		parent := relativeDirectory(dirtyPath)
		if parent == "." || parent == directory || strings.HasPrefix(directory, parent+"/") {
			return false
		}
	}
	return len(unowned) != 0
}

// readsResolutionInput reports whether the named plugin reads one of the dirty
// paths no plugin owns as an input to its own resolution (AFP-V0-511): a
// manifest, build or runner configuration it scans without owning. A change
// there may rebind any site, so the plugin's whole frontier is kept, as it is
// when the plugin declares no FrontierReach at all.
func (graph *Graph) readsResolutionInput(name string, unowned []string) bool {
	reach, declares := graph.claimants[name].(FrontierReach)
	if !declares {
		return true
	}
	for _, path := range unowned {
		if reach.ResolutionInput(path) {
			return true
		}
	}
	return false
}

// steeredBy reports whether a dirty path the plugin's units do not own is a
// resolution input of the plugin (FrontierReach.ResolutionInput): a manifest
// or configuration whose change may rebind any site the plugin resolved, so
// the hosted-fixture rule and the site closure keep every entry of the plugin
// (AZU-V0-211). A path one of the plugin's units owns is source, not an
// input, whatever its name; a plugin without the declaration is steered by
// every dirty path it does not own.
func (graph *Graph) steeredBy(name string, dirty []string) bool {
	reach, declares := graph.claimants[name].(FrontierReach)
	for _, path := range dirty {
		if id, owned := graph.owner[path]; owned && strings.HasPrefix(id, name+":") {
			continue
		}
		if !declares || reach.ResolutionInput(path) {
			return true
		}
	}
	return false
}

// steeringPath names the dirty path a site-scoped entry bears on: the first
// resolution input that steers the plugin, else the first unowned path.
func (graph *Graph) steeringPath(name string, dirty, unowned []string) string {
	for _, path := range dirty {
		if graph.steeredBy(name, []string{path}) {
			return path
		}
	}
	return unowned[0]
}

// unitIDs returns the named plugin's unit ids in sorted order.
func (graph *Graph) unitIDs(name string) []string {
	ids := make([]string, 0, 16)
	for id := range graph.units {
		if strings.HasPrefix(id, name+":") {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

// listsBelowAny reports whether any unit of the named plugin lists a path
// below one of the directories.
func (graph *Graph) listsBelowAny(name string, directories []string) bool {
	for path, id := range graph.owner {
		if !strings.HasPrefix(id, name+":") {
			continue
		}
		for _, directory := range directories {
			if strings.HasPrefix(path, directory+"/") {
				return true
			}
		}
	}
	return false
}

// terminalWitness reports whether a reached unit is a selection the traversal
// does not continue from (AFP-V0-560): a literal or glob reader (AFP-V0-021,
// AFP-V0-401), a declared read scope (AFP-V0-023), a binary-exec runner
// (AFP-V0-037) or an import-graph reader (AFP-V0-2201), or a declared
// runtime caller selected for its tests alone (FRONTIER_SITE, AZU-V0-210); a
// frontier site whose dependents the plan walks (driverSites) is followed, so
// the caller never counts it as terminal. The caller still counts one that testlessReaderUsers traversed
// (AFP-V0-495). An unbounded reader is no terminal selection: the unbounded set
// is the traversal closure of the root locators (unboundedReaders), so a hidden
// edge into a locator would widen it.
func terminalWitness(witness Witness) bool {
	switch witness.Kind {
	case WitnessPathLiteralReader, WitnessPathGlobReader, WitnessDeclaredReadScope, WitnessDeclaredExistenceReader, WitnessBinaryExec, WitnessImportGraphReader, WitnessDeclaredTestOwner, WitnessFrontierSite, WitnessDeletedScriptObserver:
		return true
	}
	return false
}

// claimantsOf lists the plugins that own path: the namespace of the unit that
// declares it, and every plugin whose Owns claims it. A file a Go package
// embeds or other attributed read data (goReadData, AFP-V0-600, AFP-V0-601)
// is claimed by none: it stays an unowned path for every frontier rule. An
// admitted deletion (admittedDeletion, AFP-V0-2749) keeps its claimant here;
// participants lists it as unowned as well.
func (graph *Graph) claimantsOf(path string) []string {
	// Project-declared output with no indexed owner is data even when its
	// filename looks like source (AZU-V0-9921). Keep it unowned for frontier
	// rules, so path-open frontiers and actual readers still bear.
	if graph.declaredUnindexedOutput(path) {
		return nil
	}
	claimed := make([]string, 0, 1)
	if id, owned := graph.owner[path]; owned {
		name, _, _ := strings.Cut(id, ":")
		claimed = append(claimed, name)
	}
	for _, name := range graph.languages {
		if graph.claimants[name].Owns(path) {
			claimed = append(claimed, name)
		}
	}
	return claimed
}

// goReadData reports whether a dirty path no unit lists is data whose every
// possible reader the plan selects, so it raises no UNOWNED_DIRTY_PATH
// (AFP-V0-600, AFP-V0-601). Two things must hold. The path is a file a Go
// package embeds (AFP-V0-600), a file below a `testdata` directory a Go unit
// hosts (AFP-V0-446), a file a Go unit's declared read scope names by an entry
// or a declared subtree, or a file in the subtree of a Go unit whose read
// scope is declared (AFP-V0-023). And no test process can read it unseen
// (confinedReaders): every unit of the graph is a Go unit, and each one with
// tests either encloses the path, so rule (b) selects it (goDataRule), or has
// a declared read scope, whose CI confinement fails it on any read the
// declaration leaves out and whose scope selects it on any read it names. A
// reader by a computed path, in any language, is then impossible; without
// that, one can exist that no rule names. A build or CI driver input
// (driverInput) is never attributed, embedded or not: an executor outside the
// graph consumes it. A task store projection or declared documentation path is
// left to its own non-source class (AFP-V0-088, AFP-V0-160), which
// reclassifies its UNOWNED entry. The path stays unowned for claimantsOf and
// every frontier rule either way.
func (graph *Graph) goReadData(path string, packages map[string]string) bool {
	if _, goGraph := graph.claimants["go"]; !goGraph || DriverInput(path) || IsTaskStoreProjectionPath(path) || graph.declaredDocumentation(path) {
		return false
	}
	return graph.namedGoReadData(path, packages) && graph.confinedReaders(path, packages)
}

// namedGoReadData reports whether a rule the plan applies names a Go reader of
// path: an embed, a hosted fixture or a declared read scope (goReadData).
func (graph *Graph) namedGoReadData(path string, packages map[string]string) bool {
	if len(graph.embedded[path]) != 0 {
		return true
	}
	if directory := fixtureDirectory(path); directory != "" && graph.goUnitAbove(directory, packages) {
		return true
	}
	for _, id := range graph.order {
		unit := graph.units[id]
		if !unit.ReadScoped || !strings.HasPrefix(id, "go:") {
			continue
		}
		files := append(append([]string(nil), unit.Sources...), unit.Tests...)
		if len(files) == 0 {
			continue
		}
		if directory := relativeDirectory(files[0]); directory != "." && strings.HasPrefix(path, directory+"/") {
			return true
		}
		for _, entry := range unit.ReadScope {
			if path == entry || (strings.HasSuffix(entry, "/") && strings.HasPrefix(path, entry)) {
				return true
			}
		}
	}
	return false
}

// confinedReaders reports whether every test process of the graph either is
// selected for path by rule (b) or runs confined to a declared read scope
// (goReadData): every unit is a Go unit, and each one with tests is a package
// enclosing path or has a declared read scope. One unit of another plugin, or
// one undeclared Go package elsewhere with tests, may read path through a
// computed name no rule resolves, so the answer is then false.
func (graph *Graph) confinedReaders(path string, packages map[string]string) bool {
	enclosing := make(map[string]bool)
	for directory := relativeDirectory(path); ; directory = relativeDirectory(directory) {
		if id, present := packages[directory]; present {
			enclosing[id] = true
		}
		if directory == "." {
			break
		}
	}
	for _, id := range graph.order {
		if strings.HasPrefix(id, DriverNamespace+":") {
			// A driver unit's reads are those of the commands it runs,
			// which the graph models (AZU-V0-001); the baseline without the
			// claimant ignored the same executors.
			continue
		}
		if !strings.HasPrefix(id, "go:") {
			return false
		}
		unit := graph.units[id]
		if len(unit.Tests) != 0 && !unit.ReadScoped && !enclosing[id] {
			return false
		}
	}
	return true
}

// unownedUnknown distinguishes a dirty path some plugin claims as its own
// source text — an unindexed source file — from a path no plugin claims at
// all. A claimed path at or below a directory that plugin reported as
// unobserved is that plugin's frontier instead: the file is known to lie
// outside the observed graph, not merely to be missing from it (AFP-V0-191).
// A fixture-only claim (fixtureOnlyClaim, AFP-V0-2440) is no source claim:
// with no other claimant the path stays UNOWNED_DIRTY_PATH, and its hint
// names the plugins whose claim was set aside.
func (graph *Graph) unownedUnknown(path string, packages map[string]string, memo map[string]bool) Unknown {
	if graph.declaredUnindexedOutput(path) {
		return Unknown{Reason: UnknownUnownedDirtyPath, Detail: path}
	}
	reason := UnknownUnownedDirtyPath
	var fixtureOnly []string
	for _, name := range graph.languages {
		if graph.claimants[name] == nil || !graph.claimants[name].Owns(path) {
			continue
		}
		if directory, ok := underDirectory(path, graph.unobserved[name]); ok {
			category := FrontierUnobservedDirectory
			if slices.Contains(graph.runnable[name], directory) {
				category = FrontierUnobservedModule
			}
			return Unknown{Reason: UnknownLanguageFrontier, Detail: name + ":" + category + ":" + directory + ":" + path}
		}
		// AFP-V0-9310: a hosted Package.swift keeps the source claim and
		// FULL; it was admitted as fixture data only under the permanent
		// Swift suite obligation SATS-V0-762 retired. Do not fall through to
		// fixtureOnlyClaim.
		if name == "swift" && graph.hostedSwiftManifest(path, packages) {
			reason = UnknownUnindexedSourcePath
			continue
		}
		if graph.fixtureOnlyClaim(name, path, packages, memo) {
			fixtureOnly = append(fixtureOnly, name)
			continue
		}
		reason = UnknownUnindexedSourcePath
	}
	if reason == UnknownUnownedDirtyPath && len(fixtureOnly) == 0 {
		if entry, ok := graph.suiteInputUnknown(path); ok {
			return entry
		}
	}
	entry := Unknown{Reason: reason, Detail: path}
	if reason == UnknownUnownedDirtyPath && len(fixtureOnly) > 0 {
		entry.Hint = "claimed only as fixture data by " + strings.Join(fixtureOnly, ", ") + ": the path lies below " +
			fixtureDirectory(path) + ", a testdata directory a Go unit hosts, below which that plugin lists no path (AFP-V0-2440)"
	}
	return entry
}

// SuiteInputs is implemented by a plugin that declares unowned paths, such as a
// dependency pin file or a build project, whose change can rebind only its own
// observed units (SATS-V0-013). SuiteInput reports whether a change to path can
// rebind unit id.
type SuiteInputs interface {
	SuiteInput(path, id string) bool
}

// FrontierSuiteInput is the LANGUAGE_FRONTIER category of a dirty path a
// plugin declares as a suite input: "namespace:suite-input:<path>"
// (SATS-V0-013).
const FrontierSuiteInput = "suite-input"

// suiteInputUnknown attributes an unowned dirty path to the declared suite of
// the plugin that declares it a suite input of at least one of its observed
// units, when that plugin also has a unit with tests (SATS-V0-013). The entry
// is a LANGUAGE_FRONTIER of that plugin, which `corvint test` turns into the
// plugin's declared suite; suiteInputCompanions adds the suite of every other
// tested language, so only Go, which this rule never admits, can narrow away.
// It is only the entry that changes: participants still lists the path as
// unowned, so every path-open frontier of any plugin, a shell script that
// reads the project file included, still bears on it.
//
// The rule stands aside, keeping UNOWNED_DIRTY_PATH, when the repository has
// a Go unit with tests, so that the AFP-V0-012 Go attribution still decides
// whether a Go test may read the path (RNC-V1-004), and when the repository
// itself declares the path as documentation, a runtime-reader input or
// non-source, so project authority outranks the plugin's declaration
// (AFP-V0-160, AFP-V0-602, AZU-V0-002).
func (graph *Graph) suiteInputUnknown(path string) (Unknown, bool) {
	if !graph.anySuiteInputs() {
		return Unknown{}, false
	}
	tested, goTested := graph.testedLanguages()
	if goTested || graph.declaredDocumentation(path) || graph.runtimeReaderEntry(path) >= 0 || graph.nonSourceEntry(path) >= 0 {
		return Unknown{}, false
	}
	for _, name := range graph.languages {
		declares, ok := graph.claimants[name].(SuiteInputs)
		if !ok || !slices.Contains(tested, name) {
			continue
		}
		for _, id := range graph.order {
			if strings.HasPrefix(id, name+":") && declares.SuiteInput(path, id) {
				return Unknown{Reason: UnknownLanguageFrontier, Detail: name + ":" + FrontierSuiteInput + ":" + path,
					Hint: "a declared " + name + " suite input of " + id + ": the declared " + name +
						" suite and every other tested language's suite run, and every plugin's path-open frontier still bears on the path (SATS-V0-013)"}, true
			}
		}
	}
	return Unknown{}, false
}

// anySuiteInputs reports whether some plugin declares suite inputs, so a
// repository with none pays nothing for the rule.
func (graph *Graph) anySuiteInputs() bool {
	return slices.ContainsFunc(graph.languages, func(name string) bool {
		_, ok := graph.claimants[name].(SuiteInputs)
		return ok
	})
}

// suiteInputCompanions returns, for a suite-input entry of one language, one
// suite-input entry for every other language with an observed unit that has
// tests, so a test of that language that reads the path by a computed name,
// with no frontier of its own, still runs (SATS-V0-013). Any other entry has
// no companions.
func (graph *Graph) suiteInputCompanions(entry Unknown) []Unknown {
	if entry.Reason != UnknownLanguageFrontier {
		return nil
	}
	name, rest, ok := strings.Cut(entry.Detail, ":")
	path, isInput := strings.CutPrefix(rest, FrontierSuiteInput+":")
	if !ok || !isInput {
		return nil
	}
	var companions []Unknown
	tested, _ := graph.testedLanguages()
	for _, other := range tested {
		if other != name {
			companions = append(companions, Unknown{Reason: UnknownLanguageFrontier, Detail: other + ":" + FrontierSuiteInput + ":" + path,
				Hint: "the " + other + " suite runs for a declared " + name + " suite input: a " + other + " test may read it (SATS-V0-013)"})
		}
	}
	return companions
}

// testedLanguages returns, in graph.languages order, each language with an
// observed unit that has tests, and whether a Go unit has tests.
func (graph *Graph) testedLanguages() ([]string, bool) {
	has := make(map[string]bool)
	for _, id := range graph.order {
		if name, _, ok := strings.Cut(id, ":"); ok && len(graph.units[id].Tests) != 0 {
			has[name] = true
		}
	}
	var tested []string
	for _, name := range graph.languages {
		if has[name] && name != "go" {
			tested = append(tested, name)
		}
	}
	return tested, has["go"]
}

// hostedSwiftManifest is the closed metadata path form admitted by AFP-V0-9310.
// The claimant remains involved; other languages must still see its path as
// unowned so that computed and undeclared frontier forms fail closed.
func (graph *Graph) hostedSwiftManifest(path string, packages map[string]string) bool {
	directory := fixtureDirectory(path)
	return strings.HasSuffix(path, "/Package.swift") && directory != "" && graph.goUnitAbove(directory, packages)
}

// fixtureOnlyClaim reports whether the named plugin's claim on path is a
// fixture-only claim (AFP-V0-2440): the plugin is not Go, the path lies below
// a `testdata` directory a Go unit hosts (AFP-V0-446's hosting rule), and the
// plugin lists no path below that directory, so no unit of the plugin there
// can be missing the file (the AFP-V0-511 fixture condition). The Go toolchain
// builds and runs nothing below `testdata`; the hosting package's tests read
// the file as bytes, which rules (b) to (d) attribute as they do an unowned
// path. memo caches the per-plugin, per-directory answer for one plan.
func (graph *Graph) fixtureOnlyClaim(name, path string, packages map[string]string, memo map[string]bool) bool {
	directory := fixtureDirectory(path)
	if name == "go" || directory == "" || !graph.goUnitAbove(directory, packages) {
		return false
	}
	key := name + "\x00" + directory
	if answer, known := memo[key]; known {
		return answer
	}
	answer := !graph.listsBelowAny(name, []string{directory})
	memo[key] = answer
	return answer
}

// FrontierUnobservedDirectory is the LANGUAGE_FRONTIER detail category of a
// dirty path inside a directory its plugin owns but does not observe; the
// detail is "namespace:unobserved-directory:<directory>:<path>" (AFP-V0-191).
const FrontierUnobservedDirectory = "unobserved-directory"

// FrontierUnobservedModule is the LANGUAGE_FRONTIER detail category of a
// dirty path inside an unobserved directory its plugin reported as runnable:
// "namespace:unobserved-module:<directory>:<path>" (AFP-V0-650). The plan
// stays UNKNOWN, because no unit of the directory is indexed; `corvint test`
// admits it only by running the directory's own test root.
const FrontierUnobservedModule = "unobserved-module"

// unobservedModule returns the unobserved-module frontier of path when the
// longest unobserved directory holding it, for some plugin, is one that
// plugin reported as runnable (AFP-V0-650). A deeper unobserved directory
// that is not runnable wins, so a nested module inside a runnable one keeps
// its own frontier.
func (graph *Graph) unobservedModule(path string) (Unknown, bool) {
	for _, name := range graph.languages {
		if directory, ok := underDirectory(path, graph.unobserved[name]); ok && slices.Contains(graph.runnable[name], directory) {
			return Unknown{Reason: UnknownLanguageFrontier, Detail: name + ":" + FrontierUnobservedModule + ":" + directory + ":" + path}, true
		}
	}
	return Unknown{}, false
}

// underDirectory returns the longest of the sorted directories that path lies
// below, and whether there is one.
func underDirectory(path string, directories []string) (string, bool) {
	found := ""
	for _, directory := range directories {
		if strings.HasPrefix(path, directory+"/") && len(directory) > len(found) {
			found = directory
		}
	}
	return found, found != ""
}

func (graph *Graph) witnessKind(id, path string) string {
	for _, test := range graph.units[id].Tests {
		if test == path {
			return WitnessDirectTest
		}
	}
	return WitnessDirectSource
}

// untestedRules names, per plugin, when a changed unit has no selectable test
// (AFP-V0-020). Go tests are package-scoped, so a package is untested when it
// declares none of its own. Every other plugin may keep tests in the unit itself
// or in units that depend on it, so a unit is untested when no unit it reaches,
// itself included, declares a test.
var untestedRules = map[string]func(*Graph, string) bool{
	"go":            func(graph *Graph, id string) bool { return len(graph.units[id].Tests) == 0 },
	DriverNamespace: func(graph *Graph, id string) bool { return graph.driverUntested(id) },
}

// driverUntested reports a driver unit that is no make target or workflow job
// and that no such unit or test reaches along reverse edges (AZU-V0-001).
func (graph *Graph) driverUntested(id string) bool {
	seen := map[string]bool{id: true}
	queue := []string{id}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if driverSelectable(current) || graph.testReach[current] {
			return false
		}
		for _, dependent := range graph.dependents[current] {
			if !seen[dependent] {
				seen[dependent] = true
				queue = append(queue, dependent)
			}
		}
	}
	return true
}

func (graph *Graph) untested(id string) bool {
	rule, own := untestedRules[strings.SplitN(id, ":", 2)[0]]
	if own {
		return rule(graph, id)
	}
	return !graph.testReach[id]
}

// traverse walks reverse dependency edges breadth-first from the seeds. Each
// reached unit's chain is one link onto its parent's, so a chain is never
// copied (V1-2979, AFP-V0-641). A unit in allowed is a narrowed additive
// change whose import edges lead only to the importers its set holds
// (ADN-V0-003); nil follows every edge.
func (graph *Graph) traverse(seeds map[string]Witness, allowed map[string]map[string]bool) map[string]Witness {
	return graph.traverseWhere(seeds, allowed, nil)
}

// The edge classes a dependency walk follows, in the order traverseWhere
// takes them at each depth. traversalEdges is the one list of them: every
// walk that follows code takes its classes from it, and so does additive
// narrowing's check that a narrowed package is reached through another
// changed unit (reachedThrough), so a class one of them follows cannot be
// missing from the other (AFP-V0-3142).
const (
	classImport = iota
	classAdvisory
	classRouteDispatch
	classCodeRun
)

// traversalEdges returns the reverse edge maps of the walk's classes, indexed
// by class: a unit's importers, advisory importers, route-dispatch importers,
// and the units whose code may run its built binary (codeRunners).
func (graph *Graph) traversalEdges() []map[string][]string {
	return []map[string][]string{
		classImport:        graph.dependents,
		classAdvisory:      graph.advisory,
		classRouteDispatch: graph.routed,
		classCodeRun:       graph.codeRunners,
	}
}

// traverseWhere is traverse with follow deciding, for each edge from a
// reached unit to one of its dependents, whether the walk takes it; nil
// follows every edge.
//
// After the three import classes at each depth the walk takes a fourth: the
// edge from a reached command to each unit whose code may run its built
// binary (codeRunners), with a BINARY_EXEC witness. Such a unit runs the
// command's code as an importer runs an import's, so its own importers and
// runners run it too, and the walk continues from it (AFP-V0-2991,
// AFP-V0-2993). A unit whose tests alone run the binary is no dependent: the
// caller adds it one edge past the walk (execUsersOf, testRunnersOf).
func (graph *Graph) traverseWhere(seeds map[string]Witness, allowed map[string]map[string]bool, follow func(id, dependent string) bool) map[string]Witness {
	classes := graph.traversalEdges()
	reached := make(map[string]Witness, len(seeds))
	frontier := make([]string, 0, len(seeds))
	for id := range seeds {
		seed := seeds[id]
		seed.link, seed.Via = seed.chainLink(), nil
		reached[id] = seed
		frontier = append(frontier, id)
	}
	sort.Strings(frontier)
	for len(frontier) != 0 {
		next := make([]string, 0, len(frontier))
		// Explicit import edges are taken before advisory ones, and those
		// before route-dispatch ones, at each depth, so a unit reached
		// several ways keeps the most specific witness. A chain with a
		// route-dispatch edge is ROUTE_DISPATCH_BOOT, else one with an
		// advisory edge is ADVISORY_CONSTANT_REFERENCE (RUBY-AFFECTED-V0-049).
		for class, edges := range classes {
			for _, id := range frontier {
				for _, dependent := range edges[id] {
					if _, seen := reached[dependent]; seen || (allowed != nil && !graph.follows(allowed, class, id, dependent)) || (follow != nil && !follow(id, dependent)) {
						continue
					}
					parent := reached[id]
					kind := WitnessDependency
					switch {
					case class == classCodeRun:
						kind = WitnessBinaryExec
					case class == classRouteDispatch || parent.Kind == WitnessRouteDispatch:
						kind = WitnessRouteDispatch
					case class == classAdvisory || parent.Kind == WitnessAdvisoryConstant:
						kind = WitnessAdvisoryConstant
					}
					reached[dependent] = Witness{
						Kind:      kind,
						DirtyPath: parent.DirtyPath,
						link:      parent.extended(dependent),
					}
					next = append(next, dependent)
				}
			}
		}
		sort.Strings(next)
		frontier = next
	}
	return reached
}

// testUsersOf adds every unit whose tests alone import a reached unit. The test
// user is selected one edge past the reached unit and is never expanded further:
// its importers do not compile its tests. Reached units are visited by witness
// length, then id, so each test user takes the shortest chain. A narrowed
// additive change's test users are limited to its allowed set (ADN-V0-003).
func (graph *Graph) testUsersOf(reached map[string]Witness, allowed map[string]map[string]bool) {
	ids := make([]string, 0, len(reached))
	for id := range reached {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		left, right := reached[ids[i]].ViaLength(), reached[ids[j]].ViaLength()
		if left != right {
			return left < right
		}
		return ids[i] < ids[j]
	})
	for _, id := range ids {
		parent := reached[id]
		set, narrowed := allowed[id]
		for _, user := range graph.testUsers[id] {
			if _, seen := reached[user]; seen || (narrowed && !set[user]) {
				continue
			}
			reached[user] = Witness{
				Kind:      WitnessDependency,
				DirtyPath: parent.DirtyPath,
				link:      parent.extended(user),
			}
		}
	}
}

// testRunnersOf adds, one edge past each unit in from, every unit whose tests
// alone run that unit's built binary (testRunners), with a BINARY_EXEC
// witness, and never expands it: its code and its importers run nothing of
// the command (AFP-V0-2991). Units are visited by witness length, then id,
// so each runner takes the shortest chain; a unit already reached keeps its
// witness.
func (graph *Graph) testRunnersOf(reached map[string]Witness, from map[string]bool) {
	ids := make([]string, 0, len(from))
	for id := range from {
		if _, hit := reached[id]; hit && len(graph.testRunners[id]) != 0 {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool {
		left, right := reached[ids[i]].ViaLength(), reached[ids[j]].ViaLength()
		if left != right {
			return left < right
		}
		return ids[i] < ids[j]
	})
	for _, id := range ids {
		parent := reached[id]
		for _, user := range graph.testRunners[id] {
			if _, seen := reached[user]; seen {
				continue
			}
			reached[user] = Witness{
				Kind:      WitnessBinaryExec,
				DirtyPath: parent.DirtyPath,
				link:      parent.extended(user),
			}
		}
	}
}

// NormalizePaths sorts and deduplicates a dirty path set and drops anything not
// in canonical repository-relative form (repopath.Normalize).
func NormalizePaths(values []string) []string { return repopath.Normalize(values) }

// Canonical returns the deterministic JSON body of a plan. This is the receipt
// payload an agent consumes and a digest may be taken over.
func (plan Plan) Canonical() ([]byte, error) {
	return json.Marshal(plan, json.Deterministic(true))
}

// SelectedTests flattens the plan's selected tests into one sorted path list.
func (plan Plan) SelectedTests() []string {
	tests := make([]string, 0, len(plan.Selected))
	for _, selection := range plan.Selected {
		tests = append(tests, selection.Tests...)
	}
	sort.Strings(tests)
	return tests
}

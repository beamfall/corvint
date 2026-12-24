package affected

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// Graph is the composed dependency graph over every participating language.
//
// A graph is immutable once built. Its digest covers every unit, every edge,
// and every frontier reason, so two graphs with the same digest select
// identically and a plan can name the exact universe it inspected.
type Graph struct {
	units map[string]Unit
	order []string
	// tokens is derived once from the immutable units, shared by every plan
	// and selection-input copy of this graph. It is not part of the wire data.
	tokens [][]pathToken
	// contentTokens holds, in graph.order, each unit's path tokens less its
	// NameListings, nil for a unit with none: a dirty path whose change
	// status cannot change a listing is matched against these (AFP-V0-9962).
	contentTokens [][]pathToken
	// status is each dirty path's change status, a plan input set by
	// WithChangeStatus (AFP-V0-9960); an absent path is ChangeUnknown.
	status map[string]ChangeStatus
	// symlinks is the tree's symbolic links (AFP-V0-9965), nil when the
	// caller gave none. It is a selection input only.
	symlinks *Symlinks
	owner    map[string]string
	// coOwners maps a path several units of a SharedMemberships plugin
	// declare to the units after the one owner holds, in unit order
	// (SATS-V0-790).
	coOwners map[string][]string
	// embedded maps each file a unit's production or test embeds list to those units, in
	// unit order (AFP-V0-600).
	embedded   map[string][]string
	dependents map[string][]string
	advisory   map[string][]string
	routed     map[string][]string
	testUsers  map[string][]string
	execUsers  map[string][]string
	// codeRunners maps a command to the units whose code may run its
	// binary (Execs less TestOnlyExecs), and testRunners to the units whose
	// tests alone run it: a rule (d) closure follows the first like an
	// import edge and adds the second one level past it, like a test user
	// (AFP-V0-2991).
	codeRunners map[string][]string
	testRunners map[string][]string
	// buildOnly maps a unit to the dependents whose only edge to it is a
	// build path import (`go vet`, `go list`; AFP-V0-2951): a rule (d) chain
	// does not take that edge.
	buildOnly map[string]map[string]bool
	testReach map[string]bool
	// launchOnly maps a unit to the Python modules whose only edge to it is a
	// path import (AFP-V0-884), and provenReach is testReach without those
	// edges and without the imports of a shell file (AFP-V0-788).
	launchOnly  map[string]map[string]bool
	provenReach map[string]bool
	unbounded   []string
	// causes names, for each unbounded reader, the unit whose own reason
	// makes it one (AFP-V0-192).
	causes map[string]string
	// chains holds, for each unbounded reader, the unit ids from its cause to
	// itself along the import edges that make it one (AFP-V0-500).
	chains map[string][]string
	// locatorReach holds the root locators and the units their dependency
	// edges reach: on any dirty path the plan follows these units'
	// dependents (AFP-V0-581).
	locatorReach map[string]bool
	// runnerOnly holds the unbounded readers whose only reason is that their
	// tests alone run a reached command's binary (testRunnersOf): their own
	// code reads nothing unbounded, so, like a BINARY_EXEC runner, such a
	// unit is a terminal selection (AFP-V0-2991, AFP-V0-560).
	runnerOnly map[string]bool
	// namesOnly holds the unbounded readers whose own reads are name
	// listings alone (Unit.UnboundedNamesOnly) and that no root locator
	// reaches: rule (d) selects them only for a dirty path whose change
	// status can change a listing (AFP-V0-9963).
	namesOnly  map[string]bool
	claimants  map[string]Language
	languages  []string
	frontier   []string
	frontierBy map[string][]string
	// frontierSitesBy holds each plugin's Result.FrontierSites: every located
	// site per plugin-wide reason, so a `+N` entry can be located
	// (AZU-V0-212). It is no part of the digest.
	frontierSitesBy map[string]map[string][]string
	// frontierReadersBy holds each plugin's Result.FrontierReaders
	// (SATS-V0-771).
	frontierReadersBy map[string]map[string]string
	// openImports holds every plugin's Result.OpenImports by importing file.
	// It is no part of the digest.
	openImports map[string][]OpenImport
	// sourceBound and fixtureClosed hold each plugin's FrontierReach
	// declaration by reason (AFP-V0-511); a plugin absent from both is
	// path-open throughout. They classify plugin code, not the observed
	// repository, so they are no part of the digest.
	sourceBound   map[string]map[string]bool
	fixtureClosed map[string]map[string]bool
	ancestorBound map[string]map[string]bool
	// siteScoped names the plugins whose unit frontier entries also bear
	// like plugin entries on an unowned path or resolution input
	// (SiteScopedFrontiers, SATS-V0-764).
	siteScoped map[string]bool
	// sites counts the repository's frontier sites by plugin and reason
	// (AFP-V0-381, AFP-V0-2406).
	sites map[string]map[string]int
	// promoted marks each fixture unit whose own frontier no Go unit hosts, so
	// it was raised to its plugin's frontier again (AFP-V0-446).
	promoted map[string]bool
	digest   string
	// documentation is the repository's declared documentation entries
	// (AFP-V0-160), sorted; it is part of the digest when present.
	documentation []string
	// runtimeEdges is the repository's declared runtime edges (AFP-V0-819).
	runtimeEdges         []RuntimeEdge
	degradedRuntimeEdges []RuntimeEdge
	runtimeWidening      map[string]Witness
	// runtimeReaders is the repository's declared runtime-readers entries
	// (AFP-V0-602), sorted by path; it is part of the digest when present.
	runtimeReaders []RuntimeReader
	// nonSource is the repository's declared non-source entries
	// (AZU-V0-002), sorted by path; it is part of the digest when present.
	nonSource []NonSourcePath
	// existenceReaders is the repository's declared existence readers with
	// their manifest names (AFP-V0-980), sorted by package; it is part of the
	// digest when present. existenceUnits maps each entry's package to its
	// Go unit.
	existenceReaders []ExistenceReader
	existenceUnits   map[string]string
	// testSelection is the repository's declared test owners and must-run
	// tests (AFP-V0-2480); it is part of the digest when present. ownerUnits
	// maps each owner pattern to its resolved units and mustRun lists the
	// resolved must-run units (AFP-V0-2482 to AFP-V0-2484).
	testSelection *testSelection
	ownerUnits    map[string][]string
	mustRun       []MustRun
	// treeReaderDrivers maps each driver unit a declared whole-tree reader
	// made one to the first declared file it runs (AZU-V0-8922).
	treeReaderDrivers map[string]string
	// unobserved maps each plugin to the directories it owns but builds no
	// unit for (AFP-V0-191), each list sorted.
	unobserved map[string][]string
	// runnable maps each plugin to the subset of its unobserved directories
	// its own runner can test as a root (AFP-V0-650), each list sorted.
	runnable map[string][]string
	// priorReadScopes is the read-scope declaration a change is measured
	// from, by package directory; nil means unknown (AFP-V0-050). It is a
	// selection input, not part of the observed graph or its digest.
	priorReadScopes map[string][]string
	readScopeInputs *readScopeInputs
	// gatedLocatorChanges lists the package directories whose gated
	// root-locator entries differ between the measured commit and the tree
	// (TSP-V0-608); nil is unknown. Like priorReadScopes it is a selection
	// input, not part of the observed graph or its digest.
	gatedLocatorChanges  []string
	readScopeTreesDigest string
	// observed is each plugin's own result as build admitted it, which a
	// partial graph can be derived from (AFP-V0-9952). It is not part of the
	// digest: every field of it that selects is already bound there.
	observed map[string]Result
	// goAdditive holds the golang plugin's additive-change records, sorted
	// by unit (ADN-V0-002). Like priorReadScopes it is a selection input,
	// not part of the observed graph or its digest.
	goAdditive []GoAdditive
	// importSets holds the golang plugin's import-set comparison
	// (AFP-V0-2202); nil is unknown. Like priorReadScopes it is a selection
	// input, not part of the observed graph or its digest.
	importSets *ImportSetChanges
	// goCommentOnly is per-selection BASE/HEAD evidence (AFP-V0-3323),
	// attached after graph-cache lookup, never part of cached observations.
	goCommentOnly map[string]bool
	// sparse records that the disk checkout is a sparse checkout, where an
	// absent directory may lie outside the cone rather than be deleted
	// (AFP-V0-821). Like priorReadScopes it is a selection input.
	sparse bool
	// root is the disk checkout the graph was observed from, empty for an
	// fs.FS graph. Only AFP-V0-494's symlink hint reads it.
	root string
	// driverFiles maps each driver file, and each local action directory, to
	// its driver units (AZU-V0-001).
	driverFiles map[string][]string
	// driverContent holds each dirty driver file's base and working-tree
	// content, which attributes its diff to targets and jobs (AZU-V0-001).
	// Like priorReadScopes it is a selection input.
	driverContent map[string]DriverRevision
	// Ownership inputs are measured per plan, never cached as graph state.
	ownershipChanges []string
	committedPaths   map[string]bool
	// Addition-only record scopes are measured inputs, like priorReadScopes;
	// never store a Git status or a source-scope binding in the graph cache.
	addedRecords      []string
	recordEntryScopes map[string][]string
}

// WithReadScopeBase returns a copy of graph whose selection compares an edit
// to the read-scope declaration against prior, the declaration at the commit
// the change is measured from; an absent declaration is an empty map
// (AFP-V0-050). A nil prior is unknown and keeps AFP-V0-023's rule that the
// edit bears on every declared unit.
func (graph *Graph) WithReadScopeBase(prior map[string][]string) *Graph {
	copied := *graph
	copied.priorReadScopes = prior
	return &copied
}

// WithGatedLocatorChanges returns a copy of graph whose selection bounds an
// edit to the gated root-locator declaration to directories, the packages
// whose entries differ between the commit the change is measured from and the
// tree (TSP-V0-608), seeding each as a changed unit. A nil list is unknown and
// keeps TSP-V0-003's rule that the edit leaves the plan UNKNOWN; an empty,
// non-nil list closes an edit that changed no entry.
func (graph *Graph) WithGatedLocatorChanges(directories []string) *Graph {
	copied := *graph
	copied.gatedLocatorChanges = directories
	return &copied
}

// WithSparseCheckout returns a copy of graph whose disk checkout is sparse,
// so no absent directory reads as a deleted package (AFP-V0-821).
func (graph *Graph) WithSparseCheckout() *Graph {
	copied := *graph
	copied.sparse = true
	return &copied
}

// graphDigestDomain is hashed ahead of the digest body, so a graph digest
// cannot collide with a digest of the same bytes in another domain (AFP-V0-005).
const graphDigestDomain = "corvint-affected-graph/1\n"

// digestBody is the documented projection the graph digest covers
// (AFP-V0-005). Its member names are fixed here, not by Unit's struct tags, so
// a new internal field changes the digest only once it is added here.
type digestBody struct {
	Languages []string     `json:"languages"`
	Frontier  []string     `json:"frontier"`
	Units     []digestUnit `json:"units"`
	// Documentation appears only when the repository declares documentation
	// paths (AFP-V0-160), so graphs without the declaration keep their digest.
	Documentation []string `json:"documentation,omitempty"`
	// RuntimeReaders appears only when the repository declares runtime-readers
	// paths (AFP-V0-602), so graphs without the declaration keep their digest.
	RuntimeReaders []RuntimeReader `json:"runtimeReaders,omitempty"`
	// NonSource appears only when the repository declares non-source paths
	// (AZU-V0-002), so graphs without the declaration keep their digest.
	NonSource []NonSourcePath `json:"nonSource,omitempty"`
	// RuntimeEdges appears only when the repository declares runtime edges
	// (AFP-V0-819).
	RuntimeEdges []RuntimeEdge `json:"runtimeEdges,omitempty"`
	// ExistenceReaders appears only when the repository declares existence
	// readers (AFP-V0-980), so graphs without the declaration keep their digest.
	ExistenceReaders []ExistenceReader `json:"existenceReaders,omitempty"`
	// TestSelection appears only when the repository declares test owners or
	// must-run tests (AFP-V0-2480), so graphs without it keep their digest.
	TestSelection *testSelection `json:"testSelection,omitempty"`
	// Unobserved appears only when a plugin reports a directory it owns but
	// does not observe (AFP-V0-191), as "namespace:directory", sorted.
	Unobserved []string `json:"unobserved,omitempty"`
	// Runnable appears only when a plugin reports an unobserved directory
	// its own runner can test as a root (AFP-V0-650), in the same form.
	Runnable []string `json:"runnable,omitempty"`
}

// digestUnit projects one Unit; every member is always present except the
// declared read scope, which appears only for a declared unit, and the
// command edges and their test-only subset (AFP-V0-2991), which appear only
// for a unit that runs a command, and the advisory and route-dispatch edges,
// which appear only for a unit that has one (RUBY-AFFECTED-V0-009,
// RUBY-AFFECTED-V0-049), the literal globs
// (AFP-V0-401), the exact embed targets (AFP-V0-600), the file-name
// placement certificate (AFP-V0-400), the declared binary consumers
// (AFP-V0-762), whether its imports prove coverage (AFP-V0-788) and the
// frontier's bearing condition (AFP-V0-581), so that graphs
// without them keep their digest.
type digestUnit struct {
	ID                   string   `json:"id"`
	Sources              []string `json:"sources"`
	Tests                []string `json:"tests"`
	Imports              []string `json:"imports"`
	UnprovenImports      bool     `json:"unprovenImports,omitzero"`
	TestImports          []string `json:"testImports"`
	Execs                []string `json:"execs,omitempty"`
	TestOnlyExecs        []string `json:"testOnlyExecs,omitempty"`
	AdvisoryImports      []string `json:"advisoryImports,omitempty"`
	RouteDispatchImports []string `json:"routeDispatchImports,omitempty"`
	PathImports          []string `json:"pathImports,omitempty"`
	BuildPathImports     []string `json:"buildPathImports,omitempty"`
	PathTokens           []string `json:"pathTokens"`
	PathGlobs            []string `json:"pathGlobs,omitempty"`
	PathTokensBounded    bool     `json:"pathTokensBounded"`
	NameListings         []string `json:"nameListings,omitempty"`
	PlacesFileNames      bool     `json:"placesFileNames,omitzero"`
	Embeds               bool     `json:"embeds"`
	EmbedFiles           []string `json:"embedFiles,omitempty"`
	TestEmbeds           bool     `json:"testEmbeds,omitzero"`
	TestEmbedFiles       []string `json:"testEmbedFiles,omitempty"`
	UnboundedReads       string   `json:"unboundedReads"`
	UnboundedNamesOnly   bool     `json:"unboundedNamesOnly,omitzero"`
	LocatesRoot          bool     `json:"locatesRoot"`
	ReadScoped           bool     `json:"readScoped,omitzero"`
	ReadScope            []string `json:"readScope,omitempty"`

	ReadScopeTrees []ReadScopeTree `json:"readScopeTrees,omitempty"`

	Frontier            []string `json:"frontier"`
	FrontierBears       string   `json:"frontierBears,omitempty"`
	Callers             []string `json:"callers,omitempty"`
	ExecConsumers       []string `json:"execConsumers,omitempty"`
	ImportGraphReads    []string `json:"importGraphReads,omitempty"`
	ImportGraphReadsAll bool     `json:"importGraphReadsAll,omitzero"`
	// ImportGraphReadsFiles is part of the digest when set (AFP-V0-9010).
	ImportGraphReadsFiles bool `json:"importGraphReadsFiles,omitzero"`

	// The walk facts are part of the digest when set (AFP-V0-9995).
	WalkDirectories []string `json:"walkDirectories,omitempty"`
	WalkOpaque      string   `json:"walkOpaque,omitempty"`
	RunNames        []string `json:"runNames,omitempty"`

	// ExecConsumerRuns pins declared root argv by consumer file (AZU-V0-007).
	ExecConsumerRuns map[string][]string `json:"execConsumerRuns,omitempty"`

	// CarriesReads is part of the digest when set (TJAA-V0-1187).
	CarriesReads bool `json:"carriesReads,omitzero"`
}

// Build composes one graph from every supplied language plugin.
//
// Plugins are observed in the order given but the resulting graph is
// order-independent: identities, paths, and edges are all canonically sorted
// before the digest is taken.
// SourceLanguage observes the same unit contract through an explicit reader.
type SourceLanguage interface {
	Language
	UnitsSource(*Source) (Result, error)
}

// BuildFS composes a graph exclusively from the supplied source filesystem.
// A provider without an immutable reader refuses rather than reading ambient files.
func BuildFS(source fs.FS, languages ...Language) (*Graph, error) {
	if source == nil {
		return nil, ErrInvalidLanguage
	}
	reader := FSSource(source)
	return build(context.Background(), languages, declarationsOf(reader, false), func(language Language) (Result, error) {
		explicit, ok := language.(SourceLanguage)
		if !ok {
			return Result{}, fmt.Errorf("%w: no source reader for %s", ErrInvalidLanguage, language.Name())
		}
		result, err := explicit.UnitsSource(reader)
		if fatal := reader.Err(); fatal != nil {
			return Result{}, fatal
		}
		return result, err
	})
}

func Build(ctx context.Context, root string, languages ...Language) (*Graph, error) {
	graph, _, err := buildDisk(ctx, DiskSourceContext(ctx, root), languages, false)
	return graph, err
}

// BuildPartial is Build for a caller that observes only some of the
// repository's plugins, such as the Playwright graph or a Go-only checker. It
// cannot tell a stale runtime edge from one whose other side an absent plugin
// observes, so it applies only the edges whose runs unit and a tests test file
// it holds and skips the rest; it still refuses an invalid declaration
// (AFP-V0-819).
func BuildPartial(ctx context.Context, root string, languages ...Language) (*Graph, error) {
	graph, _, err := buildDisk(ctx, DiskSourceContext(ctx, root), languages, true)
	return graph, err
}

// ErrNotObserved reports that a graph holds no observation a partial graph
// could be derived from.
var ErrNotObserved = errors.New("the graph holds no observation of the requested root and languages")

// Partial is BuildPartial over the plugin results this graph was built from,
// so a caller that already trusts the graph's observation does not read the
// sources again (AFP-V0-9952). The repository declarations are read afresh.
// Another root, a graph with no disk root, or a plugin this graph did not
// observe is ErrNotObserved, and the caller builds its own.
func (graph *Graph) Partial(ctx context.Context, root string, languages ...Language) (*Graph, error) {
	if graph.root == "" || graph.root != root {
		return nil, ErrNotObserved
	}
	for _, language := range languages {
		if _, held := graph.observed[language.Name()]; !held {
			return nil, ErrNotObserved
		}
	}
	partial, err := build(ctx, languages, declarationsOf(DiskSourceContext(ctx, root), true), func(language Language) (Result, error) {
		result := graph.observed[language.Name()]
		// A restored result carries the read-scope trees its graph applied;
		// build applies the declared ones again.
		result.Units = slices.Clone(result.Units)
		for index := range result.Units {
			result.Units[index].ReadScopeTrees = nil
		}
		return result, nil
	})
	if partial != nil {
		partial.root = root
	}
	return partial, err
}

// buildDisk is Build over an explicit disk reader, which may record what the
// observation read (AFP-V0-391). It also returns each plugin's result in
// language order, the input a cached graph is restored from.
func buildDisk(ctx context.Context, reader *Source, languages []Language, partial bool, widenRuntimeEdges ...bool) (*Graph, []Result, error) {
	root := reader.root
	results := make([]Result, 0, len(languages))
	declared := declarationsOf(reader, partial)
	if len(widenRuntimeEdges) != 0 && widenRuntimeEdges[0] {
		strict := declared
		declared = func() (declarations, error) {
			value, err := strict()
			value.widenRuntimeEdges = true
			return value, err
		}
	}
	ahead := observeAhead(ctx, reader, languages)
	defer ahead.stop()
	graph, err := build(ctx, languages, declared, func(language Language) (Result, error) {
		result, err := ahead.next()
		if cancelled := ctx.Err(); cancelled != nil {
			return Result{}, cancelled
		}
		if err == nil {
			results = append(results, result)
		}
		return result, err
	})
	if graph != nil {
		graph.root = root
	}
	return graph, results, err
}

// observeWorkers bounds the plugins observed at once (AFP-V0-9954).
const observeWorkers = 4

// observedAhead holds plugin observations made beside each other and handed
// out in plugin order, so admission, the first failure reported and the graph
// are those of observing them one after another (AFP-V0-9954).
type observedAhead struct {
	slots   []observedSlot
	taken   int
	stopped atomic.Bool
	workers sync.WaitGroup
}

type observedSlot struct {
	result Result
	err    error
	done   chan struct{}
}

func observeAhead(ctx context.Context, reader *Source, languages []Language) *observedAhead {
	ahead := &observedAhead{slots: make([]observedSlot, len(languages))}
	for index := range ahead.slots {
		ahead.slots[index].done = make(chan struct{})
	}
	var following atomic.Int64
	for range min(observeWorkers, runtime.GOMAXPROCS(0), len(languages)) {
		ahead.workers.Go(func() {
			for index := int(following.Add(1)) - 1; index < len(languages); index = int(following.Add(1)) - 1 {
				slot := &ahead.slots[index]
				if !ahead.stopped.Load() {
					slot.result, slot.err = observeDisk(ctx, reader, languages[index])
				}
				close(slot.done)
			}
		})
	}
	return ahead
}

// next waits for the following plugin's observation.
func (ahead *observedAhead) next() (Result, error) {
	slot := &ahead.slots[ahead.taken]
	ahead.taken++
	<-slot.done
	return slot.result, slot.err
}

// stop starts no further observation and waits for those under way, so none
// reads the tree after its build returned.
func (ahead *observedAhead) stop() {
	ahead.stopped.Store(true)
	ahead.workers.Wait()
}

func observeDisk(ctx context.Context, reader *Source, language Language) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if explicit, ok := language.(SourceLanguage); ok {
		return explicit.UnitsSource(reader)
	}
	// Its reads bypass reader, so no stamp could pin them.
	reader.record.refuse("language " + language.Name() + " reads outside the recorded source")
	return language.Units(ctx, reader.root)
}

// declarations is what the repository's own Corvint declarations add to the
// observed graph: the documentation entries (AFP-V0-160), the
// runtime-readers entries (AFP-V0-602) and the existence readers (AFP-V0-980).
type declarations struct {
	documentation        []string
	runtimeReaders       []RuntimeReader
	nonSource            []NonSourcePath
	runtimeEdges         []RuntimeEdge
	existenceReaders     []ExistenceReader
	testSelection        *testSelection
	readScopeTrees       map[string]map[string]ReadScopeTreeValue
	readScopeTreesDigest string
	// partial marks a graph built from a subset of the plugins, which skips
	// the runtime edges it does not hold instead of refusing them (AFP-V0-819).
	partial           bool
	widenRuntimeEdges bool
}

// declarationsOf reads the declarations through reader.
func declarationsOf(reader *Source, partial bool) func() (declarations, error) {
	return func() (declarations, error) {
		documentation, err := readDocumentationPaths(reader)
		if err != nil {
			return declarations{}, err
		}
		runtimeReaders, err := readRuntimeReaders(reader)
		if err != nil {
			return declarations{}, err
		}
		nonSource, err := readNonSourcePaths(reader)
		if err != nil {
			return declarations{}, err
		}
		runtimeEdges, err := readRuntimeEdges(reader)
		if err != nil {
			return declarations{}, err
		}
		existenceReaders, err := readExistenceReaders(reader)
		if err != nil {
			return declarations{}, err
		}
		testSelection, err := readTestSelection(reader)
		if err != nil {
			return declarations{}, err
		}
		trees, treesDigest := readScopeTrees(reader)
		return declarations{readScopeTrees: trees, readScopeTreesDigest: treesDigest, documentation: documentation, runtimeReaders: runtimeReaders, nonSource: nonSource, runtimeEdges: runtimeEdges, existenceReaders: existenceReaders, testSelection: testSelection, partial: partial}, nil
	}
}

func build(ctx context.Context, languages []Language, declared func() (declarations, error), observe func(Language) (Result, error)) (*Graph, error) {
	if len(languages) == 0 {
		return nil, fmt.Errorf("%w: no language plugins", ErrInvalidLanguage)
	}
	graph := &Graph{
		units:      make(map[string]Unit),
		owner:      make(map[string]string),
		coOwners:   make(map[string][]string),
		embedded:   make(map[string][]string),
		dependents: make(map[string][]string),
		testUsers:  make(map[string][]string),
		execUsers:  make(map[string][]string),
		claimants:  make(map[string]Language),
		frontierBy: make(map[string][]string),
		observed:   make(map[string]Result, len(languages)),
	}
	seenLanguage := make(map[string]bool, len(languages))
	frontier := make(map[string]bool)
	for _, language := range languages {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name := language.Name()
		if name == "" || seenLanguage[name] {
			return nil, fmt.Errorf("%w: language name %q", ErrInvalidLanguage, name)
		}
		seenLanguage[name] = true
		graph.claimants[name] = language
		if err := graph.declareFrontierReach(name, language); err != nil {
			return nil, err
		}
		result, err := observe(language)
		if err != nil {
			return nil, fmt.Errorf("language %s: %w", name, err)
		}
		// An absent optional driver must not change the identity of a
		// pre-existing graph (AZU-V0-8905). Its claimant still recognizes a
		// probed new driver path, but there is no observed driver content.
		_, registeredDriver := language.(RegisteredDriver)
		if registeredDriver || name != DriverNamespace || len(result.Units)+len(result.Frontier)+len(result.Unobserved)+len(result.Runnable) != 0 {
			graph.languages = append(graph.languages, name)
		}
		own := make(map[string]bool)
		if err := graph.admit(ctx, name, result, own); err != nil {
			return nil, err
		}
		graph.observed[name] = result
		graph.frontierBy[name] = sortedKeys(own)
		for reason := range own {
			frontier[reason] = true
		}
	}
	sort.Strings(graph.languages)
	graph.promoteUnhostedFixtureFrontier(frontier)
	graph.frontier = sortedKeys(frontier)
	graph.sites = graph.frontierSites()
	repository, err := declared()
	if err != nil {
		return nil, err
	}
	graph.readScopeTreesDigest = repository.readScopeTreesDigest
	graph.applyReadScopeTrees(repository.readScopeTrees)
	graph.documentation = repository.documentation
	graph.runtimeReaders = repository.runtimeReaders
	graph.nonSource = repository.nonSource
	graph.runtimeEdges = repository.runtimeEdges
	if err := graph.applyRuntimeEdges(repository.partial, repository.widenRuntimeEdges); err != nil {
		return nil, err
	}
	graph.existenceReaders = repository.existenceReaders
	graph.resolvePathImports()
	graph.finish()
	if graph.existenceUnits, err = graph.existenceReaderUnits(); err != nil {
		return nil, err
	}
	graph.testSelection = repository.testSelection
	if err := graph.resolveTestSelection(repository.partial); err != nil {
		return nil, err
	}
	graph.registerRuntimeWidening()
	// Bind the conservative build mode as well as the declarations: a partial
	// graph skipping the same unresolved edges must have a different digest.
	for _, edge := range graph.degradedRuntimeEdges {
		graph.frontier = append(graph.frontier, runtimeEdgeDegradation(edge))
	}
	sort.Strings(graph.frontier)
	digest, err := graph.computeDigest()
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	graph.digest = digest
	return graph, nil
}

// declareFrontierReach records a plugin's FrontierReach classification
// (AFP-V0-511). Every declared reason must be `<name>:<category>` with a
// non-empty category and no further field; anything else fails the build, so
// a malformed declaration can never narrow a plan. A plugin without the
// interface declares nothing and stays path-open.
func (graph *Graph) declareFrontierReach(name string, language Language) error {
	reach, declares := language.(FrontierReach)
	if !declares {
		return nil
	}
	record := func(kind string, reasons []string) (map[string]bool, error) {
		set := make(map[string]bool, len(reasons))
		for _, reason := range reasons {
			namespace, category, found := strings.Cut(reason, ":")
			if !found || namespace != name || category == "" || strings.Contains(category, ":") {
				return nil, fmt.Errorf("%w: language %s declares %s frontier reason %q", ErrInvalidLanguage, name, kind, reason)
			}
			set[reason] = true
		}
		return set, nil
	}
	sourceBound, err := record("source-bound", reach.SourceBoundFrontiers())
	if err != nil {
		return err
	}
	fixtureClosed, err := record("fixture-closed", reach.FixtureClosedFrontiers())
	if err != nil {
		return err
	}
	for reason := range fixtureClosed {
		if sourceBound[reason] {
			return fmt.Errorf("%w: language %s declares %q both source-bound and fixture-closed", ErrInvalidLanguage, name, reason)
		}
	}
	if local, ok := language.(AncestorBoundFrontiers); ok {
		bound, err := record("ancestor-bound", local.AncestorBoundFrontiers())
		if err != nil {
			return err
		}
		for reason := range bound {
			if !fixtureClosed[reason] {
				return fmt.Errorf("%w: language %s declares %q ancestor-bound but not fixture-closed", ErrInvalidLanguage, name, reason)
			}
		}
		if graph.ancestorBound == nil {
			graph.ancestorBound = make(map[string]map[string]bool)
		}
		graph.ancestorBound[name] = bound
	}
	if graph.sourceBound == nil {
		graph.sourceBound = make(map[string]map[string]bool)
		graph.fixtureClosed = make(map[string]map[string]bool)
	}
	graph.sourceBound[name] = sourceBound
	graph.fixtureClosed[name] = fixtureClosed
	if scoped, ok := language.(SiteScopedFrontiers); ok && scoped.SiteScopedFrontiers() {
		if graph.siteScoped == nil {
			graph.siteScoped = make(map[string]bool)
		}
		graph.siteScoped[name] = true
	}
	return nil
}

func (graph *Graph) admit(ctx context.Context, namespace string, result Result, frontier map[string]bool) error {
	previous := ""
	for _, directory := range result.Unobserved {
		if !ValidRelativePath(directory) || directory <= previous {
			return fmt.Errorf("%w: unobserved directory %q from %s", ErrInvalidLanguage, directory, namespace)
		}
		previous = directory
	}
	if len(result.Unobserved) != 0 {
		if graph.unobserved == nil {
			graph.unobserved = make(map[string][]string)
		}
		graph.unobserved[namespace] = append([]string(nil), result.Unobserved...)
	}
	previous = ""
	for _, directory := range result.Runnable {
		if directory <= previous || !slices.Contains(result.Unobserved, directory) {
			return fmt.Errorf("%w: runnable directory %q from %s", ErrInvalidLanguage, directory, namespace)
		}
		previous = directory
	}
	if len(result.Runnable) != 0 {
		if graph.runnable == nil {
			graph.runnable = make(map[string][]string)
		}
		graph.runnable[namespace] = append([]string(nil), result.Runnable...)
	}
	for _, reason := range result.Frontier {
		if reason == "" {
			return fmt.Errorf("%w: empty frontier reason from %s", ErrInvalidLanguage, namespace)
		}
		frontier[reason] = true
	}
	if len(result.FrontierSites) != 0 {
		sites := make(map[string][]string, len(result.FrontierSites))
		for reason, list := range result.FrontierSites {
			plugin, category, found := strings.Cut(reason, ":")
			if !found || plugin != namespace || category == "" || strings.Contains(category, ":") {
				return fmt.Errorf("%w: frontier sites reason %q from %s", ErrInvalidLanguage, reason, namespace)
			}
			for _, site := range list {
				if site == "" || strings.HasPrefix(site, "+") {
					return fmt.Errorf("%w: frontier site %q of %s from %s", ErrInvalidLanguage, site, reason, namespace)
				}
			}
			sites[reason] = slices.Clone(list)
			slices.Sort(sites[reason])
		}
		if graph.frontierSitesBy == nil {
			graph.frontierSitesBy = make(map[string]map[string][]string)
		}
		graph.frontierSitesBy[namespace] = sites
	}
	if len(result.FrontierReaders) != 0 {
		if graph.frontierReadersBy == nil {
			graph.frontierReadersBy = make(map[string]map[string]string)
		}
		graph.frontierReadersBy[namespace] = maps.Clone(result.FrontierReaders)
	}
	if len(result.OpenImports) != 0 {
		if graph.openImports == nil {
			graph.openImports = make(map[string][]OpenImport)
		}
		for file, imports := range result.OpenImports {
			graph.openImports[file] = append(graph.openImports[file], imports...)
		}
	}
	for _, unit := range result.Units {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := validUnit(unit, namespace); err != nil {
			return fmt.Errorf("language %s unit %q: %w", namespace, unit.ID, err)
		}
		if _, exists := graph.units[unit.ID]; exists {
			return fmt.Errorf("%w: %s", ErrDuplicateUnit, unit.ID)
		}
		if len(graph.units) >= MaxUnits {
			return fmt.Errorf("%w: more than %d units", ErrInvalidLanguage, MaxUnits)
		}
		for _, path := range append(append([]string(nil), unit.Sources...), unit.Tests...) {
			if previous, exists := graph.owner[path]; exists {
				if graph.sharesPath(namespace, path, unit.ID) {
					graph.coOwners[path] = append(graph.coOwners[path], unit.ID)
					continue
				}
				return fmt.Errorf("%w: %s claimed by %s and %s", ErrDuplicateOwner, path, previous, unit.ID)
			}
			graph.owner[path] = unit.ID
		}
		for _, path := range append(slices.Clone(unit.EmbedFiles), unit.TestEmbedFiles...) {
			graph.embedded[path] = append(graph.embedded[path], unit.ID)
		}
		graph.units[unit.ID] = unit
		graph.order = append(graph.order, unit.ID)
	}
	return nil
}

// resolvePathImports turns each unit's PathImports and BuildPathImports into
// Imports edges to the units owning the named paths (AZU-V0-001): "..."
// names every owner, "dir/..." every owner below dir, and any other entry the
// owner of that file and the owners of the files directly in that directory.
// An edge only BuildPathImports names, which no PathImports entry or declared
// import also names, is recorded in buildOnly (AFP-V0-2951).
func (graph *Graph) resolvePathImports() {
	graph.driverFiles = graph.driverIndex()
	graph.buildOnly = map[string]map[string]bool{}
	graph.launchOnly = map[string]map[string]bool{}
	var owned []string
	for _, id := range graph.order {
		unit := graph.units[id]
		if len(unit.PathImports) == 0 && len(unit.BuildPathImports) == 0 {
			continue
		}
		if owned == nil {
			owned = make([]string, 0, len(graph.owner))
			for path := range graph.owner {
				owned = append(owned, path)
			}
			sort.Strings(owned)
		}
		resolve := func(entries []string) map[string]bool {
			targets := make(map[string]bool)
			below := func(prefix string, direct bool) {
				for index := sort.SearchStrings(owned, prefix); index < len(owned) && strings.HasPrefix(owned[index], prefix); index++ {
					if direct && strings.Contains(owned[index][len(prefix):], "/") {
						continue
					}
					for _, owner := range graph.OwnersOf(owned[index]) {
						targets[owner] = true
					}
				}
			}
			for _, entry := range entries {
				switch {
				case entry == "...":
					below("", false)
				case strings.HasSuffix(entry, "/..."):
					below(entry[:len(entry)-3], false)
				default:
					for _, owner := range graph.OwnersOf(entry) {
						targets[owner] = true
					}
					below(entry+"/", true)
				}
			}
			delete(targets, id)
			return targets
		}
		targets := resolve(unit.PathImports)
		for target := range resolve(unit.BuildPathImports) {
			if !targets[target] && !slices.Contains(unit.Imports, target) {
				if graph.buildOnly[target] == nil {
					graph.buildOnly[target] = map[string]bool{}
				}
				graph.buildOnly[target][id] = true
			}
			targets[target] = true
		}
		if strings.HasPrefix(id, "python:") {
			for target := range targets {
				if !slices.Contains(unit.Imports, target) {
					if graph.launchOnly[target] == nil {
						graph.launchOnly[target] = map[string]bool{}
					}
					graph.launchOnly[target][id] = true
				}
			}
		}
		if len(targets) == 0 {
			continue
		}
		for _, imported := range unit.Imports {
			targets[imported] = true
		}
		unit.Imports = sortedKeys(targets)
		graph.units[id] = unit
	}
}

// finish materializes the reverse edges, with test-only imports kept apart. An
// import naming a unit outside the graph is dropped: it is an external
// dependency, and an external dependency cannot be a dirty repository path.
func (graph *Graph) finish() {
	sort.Strings(graph.order)
	graph.dropIdleLaunches()
	graph.tokens = graph.splitPathTokens()
	graph.contentTokens = graph.splitContentTokens()
	graph.dependents = graph.reverse(func(unit Unit) []string { return unit.Imports })
	graph.advisory = graph.reverse(func(unit Unit) []string { return unit.AdvisoryImports })
	graph.routed = graph.reverse(func(unit Unit) []string { return unit.RouteDispatchImports })
	graph.testUsers = graph.reverse(func(unit Unit) []string { return unit.TestImports })
	graph.execUsers = graph.reverse(func(unit Unit) []string { return unit.Execs })
	graph.codeRunners = graph.reverse(func(unit Unit) []string {
		return slices.DeleteFunc(slices.Clone(unit.Execs), func(id string) bool { return slices.Contains(unit.TestOnlyExecs, id) })
	})
	graph.testRunners = graph.reverse(func(unit Unit) []string { return unit.TestOnlyExecs })
	called := graph.callerEdges()
	graph.testReach = graph.unitsReachingTests(called, nil)
	graph.provenReach = graph.testReach
	if unproven := graph.unprovenEdges(); len(unproven) != 0 {
		graph.provenReach = graph.unitsReachingTests(called, unproven)
	}
	graph.unbounded, graph.causes, graph.chains, graph.locatorReach, graph.runnerOnly, graph.namesOnly = graph.unboundedReaders()
}

// dropIdleLaunches removes each launch edge that can add no selection: every
// test, make target and workflow job that reaches the launching module, over
// any edge a selection follows, reaches the launched unit over imports without
// a launch edge as well. Such an edge would only make Python take part in a
// plan (AFP-V0-884). A traversal follows a build-only edge and the chain of an
// unbounded reader does not (AFP-V0-2951), so the rule must hold with those
// edges and without them.
func (graph *Graph) dropIdleLaunches() {
	if len(graph.launchOnly) == 0 {
		return
	}
	users, importers := make(map[string][]string), make(map[string][]string)
	for _, id := range graph.order {
		unit := graph.units[id]
		for _, target := range slices.Concat(unit.Imports, unit.AdvisoryImports, unit.RouteDispatchImports, unit.TestImports, unit.Execs, unit.TestOnlyExecs) {
			users[target] = append(users[target], id)
		}
		for _, path := range unit.Callers {
			if owner, owned := graph.owner[path]; owned {
				users[id] = append(users[id], owner)
			}
		}
		for _, target := range unit.Imports {
			if !graph.launchOnly[target][id] {
				importers[target] = append(importers[target], id)
			}
		}
	}
	// selectable names the units with a selection of their own that reach id
	// over edges.
	selectable := func(id string, edges map[string][]string, builds bool) map[string]bool {
		seen, found := map[string]bool{id: true}, make(map[string]bool)
		for queue := []string{id}; len(queue) != 0; {
			current := queue[len(queue)-1]
			queue = queue[:len(queue)-1]
			if len(graph.units[current].Tests) != 0 || driverSelectable(current) {
				found[current] = true
			}
			for _, user := range edges[current] {
				if !seen[user] && (builds || !graph.buildOnly[current][user]) {
					seen[user] = true
					queue = append(queue, user)
				}
			}
		}
		return found
	}
	idle := make(map[string]map[string]bool)
	for target, launchers := range graph.launchOnly {
		idle[target] = maps.Clone(launchers)
	}
	for _, builds := range []bool{true, false} {
		reaching := make(map[string]map[string]bool)
		for target, launchers := range idle {
			proven := selectable(target, importers, builds)
			for id := range launchers {
				if reaching[id] == nil {
					reaching[id] = selectable(id, users, builds)
				}
				for user := range reaching[id] {
					if !proven[user] {
						delete(launchers, id)
						break
					}
				}
			}
		}
	}
	for target, launchers := range idle {
		for id := range launchers {
			unit := graph.units[id]
			unit.Imports = slices.DeleteFunc(slices.Clone(unit.Imports), func(imported string) bool { return imported == target })
			graph.units[id] = unit
			delete(graph.launchOnly[target], id)
		}
	}
}

// unprovenEdges maps each unit to the dependents whose use of it proves no
// coverage: a Python launch edge (AFP-V0-884), or an import of a shell file
// (AFP-V0-788).
func (graph *Graph) unprovenEdges() map[string]map[string]bool {
	edges := make(map[string]map[string]bool)
	for target, launchers := range graph.launchOnly {
		edges[target] = maps.Clone(launchers)
	}
	for _, id := range graph.order {
		if !graph.units[id].UnprovenImports {
			continue
		}
		for _, target := range graph.units[id].Imports {
			if edges[target] == nil {
				edges[target] = make(map[string]bool)
			}
			edges[target][id] = true
		}
	}
	return edges
}

// callerEdges adds the TSP-V0-005 edges of every unit's declared Callers to
// the reverse maps: the owner of a caller file that is one of its tests
// becomes a test user of the unit, any other owner a dependent. It returns
// the forward form of the importer edges, owner to called units, for the
// walk that finds the units reaching a test.
func (graph *Graph) callerEdges() map[string][]string {
	called := map[string][]string{}
	for _, id := range graph.order {
		for _, path := range graph.units[id].Callers {
			for _, owner := range graph.OwnersOf(path) {
				if owner == id {
					continue
				}
				edges := graph.dependents
				if slices.Contains(graph.units[owner].Tests, path) {
					edges = graph.testUsers
				} else if !slices.Contains(called[owner], id) {
					called[owner] = append(called[owner], id)
				}
				// A declared caller runs the unit, so its edge is no build-only
				// one (AFP-V0-2951).
				delete(graph.buildOnly[id], owner)
				if !slices.Contains(edges[id], owner) {
					edges[id] = append(edges[id], owner)
					sort.Strings(edges[id])
				}
			}
		}
	}
	return called
}

// unboundedReaders lists, in id order, every unit whose reads no literal
// bounds (AFP-V0-012 rule (d)): its own UnboundedReads, or a dependency whose
// non-test code locates the root and so reads from it when this unit's code
// or tests call it, or a command whose binary runs such code when this unit's
// code or tests run the binary (AFP-V0-2991). A unit whose reads are declared
// is left out, whatever the cause (AFP-V0-023): its declared scope bounds the
// whole test process. It also maps each listed unit to the unit whose own
// reason makes it one: the unit itself when it has one, else the root locator
// its chain starts at, and to that chain: the cause first and the unit last,
// each unit importing (or its tests importing), or running the binary of, the
// one before it. It also returns the units the locators' traversal walks
// (AFP-V0-581), and the listed units only a test-only run reaches
// (runnerOnly).
func (graph *Graph) unboundedReaders() ([]string, map[string]string, map[string][]string, map[string]bool, map[string]bool, map[string]bool) {
	locators := make(map[string]Witness)
	own := make([]string, 0)
	for _, id := range graph.order {
		unit := graph.units[id]
		if unit.UnboundedReads != "" {
			own = append(own, id)
		}
		if unit.LocatesRoot {
			locators[id] = Witness{Via: []string{id}}
		}
	}
	// A chain does not follow a build-only edge (AFP-V0-2951): a unit that
	// only vets or lists another runs none of its code, so it reads nothing
	// the other's root locator would. Every other edge, a command's runner
	// included, is followed: a driver's path import, and a Go unit whose code
	// may run a reached command's binary (AFP-V0-2991), which is followed on
	// like an importer. A unit whose tests alone run the binary is added one
	// level past it, like a unit whose tests alone import it.
	reached := graph.traverseWhere(locators, nil, func(id, dependent string) bool { return !graph.buildOnly[id][dependent] })
	walked := make(map[string]bool, len(reached))
	for id := range reached {
		walked[id] = true
	}
	graph.testUsersOf(reached, nil)
	users := make(map[string]bool, len(reached))
	for id := range reached {
		users[id] = true
	}
	graph.testRunnersOf(reached, walked)
	runnerOnly := make(map[string]bool)
	for id := range reached {
		if !users[id] {
			runnerOnly[id] = true
		}
	}
	// A name-only walker narrows only when its own reads are the whole
	// cause: a unit a root locator also reaches stays selected on every
	// dirty path (AFP-V0-9963).
	namesOnly := make(map[string]bool)
	for _, id := range own {
		if _, located := reached[id]; !located && graph.units[id].UnboundedNamesOnly && !graph.units[id].LocatesRoot {
			namesOnly[id] = true
		}
	}
	for _, id := range own {
		reached[id] = Witness{}
		delete(runnerOnly, id)
	}
	ids := make([]string, 0, len(reached))
	causes := make(map[string]string, len(reached))
	chains := make(map[string][]string, len(reached))
	for id, witness := range reached {
		if graph.units[id].ReadScoped {
			continue
		}
		ids = append(ids, id)
		causes[id] = id
		chains[id] = []string{id}
		if graph.units[id].UnboundedReads == "" && witness.ViaLength() != 0 {
			causes[id] = witness.viaHead()
			chains[id] = witness.Chain()
		}
	}
	sort.Strings(ids)
	return ids, causes, chains, walked, runnerOnly, namesOnly
}

// reverse maps every unit to the sorted units whose edges name it.
func (graph *Graph) reverse(edges func(Unit) []string) map[string][]string {
	reversed := make(map[string][]string)
	for _, id := range graph.order {
		for _, target := range edges(graph.units[id]) {
			if _, known := graph.units[target]; !known {
				continue
			}
			reversed[target] = append(reversed[target], id)
		}
	}
	return reversed
}

// unitsReachingTests names every unit that reaches, itself included, a unit
// declaring a test along reverse dependency edges: one walk over forward
// imports from every unit that declares a test. It follows no edge of without,
// which maps a unit to dependents.
func (graph *Graph) unitsReachingTests(called map[string][]string, without map[string]map[string]bool) map[string]bool {
	reach := make(map[string]bool)
	frontier := make([]string, 0, len(graph.order))
	for _, id := range graph.order {
		if len(graph.units[id].Tests) != 0 {
			reach[id] = true
			frontier = append(frontier, id)
		}
	}
	for len(frontier) != 0 {
		id := frontier[len(frontier)-1]
		frontier = frontier[:len(frontier)-1]
		unit := graph.units[id]
		for _, target := range slices.Concat(unit.Imports, unit.AdvisoryImports, unit.RouteDispatchImports, called[id]) {
			if _, known := graph.units[target]; !known || reach[target] || without[target][id] {
				continue
			}
			reach[target] = true
			frontier = append(frontier, target)
		}
	}
	return reach
}

func (graph *Graph) computeDigest() (string, error) {
	body, err := graph.Canonical()
	if err != nil {
		return "", err
	}
	sum := sha256.New()
	sum.Write([]byte(graphDigestDomain))
	sum.Write(body)
	return "affected-graph:sha256:" + hex.EncodeToString(sum.Sum(nil)), nil
}

// Digest is the canonical identity of this graph.
func (graph *Graph) Digest() string { return graph.digest }

// Languages names the participating plugins, sorted.
func (graph *Graph) Languages() []string { return append([]string(nil), graph.languages...) }

// Frontier names everything no plugin could resolve exactly, sorted.
func (graph *Graph) Frontier() []string { return append([]string(nil), graph.frontier...) }

// UnitIDs lists every unit identity, sorted.
func (graph *Graph) UnitIDs() []string { return append([]string(nil), graph.order...) }

// UnboundedReaders lists, sorted, every unit whose reads no literal or declared
// scope bounds: the units rule (d) selects on any dirty path (AFP-V0-012,
// AFP-V0-023), including unresolved runtime-edge closures (CIN-V1-941).
func (graph *Graph) UnboundedReaders() []string { return append([]string(nil), graph.unbounded...) }

// UnboundedChain returns why rule (d) selects an unbounded reader
// (AFP-V0-500): the unit ids from the unit whose own unbounded read is the
// cause to the reader itself, each importing (or its tests importing) the one
// before it, and the cause's own reason. A reader that is its own cause has a
// one-unit chain; a runtime-widened unit has its own graph-bound degradation
// reason (CIN-V1-941). A unit that is not an unbounded reader has none.
func (graph *Graph) UnboundedChain(id string) (chain []string, reads string) {
	if witness, widened := graph.runtimeWidening[id]; widened {
		return slices.Clone(witness.Chain()), witness.Cause.Reads
	}
	chain, ok := graph.chains[id]
	if !ok {
		return nil, ""
	}
	return append([]string(nil), chain...), graph.units[chain[0]].UnboundedReads
}

// Unit returns one unit by identity.
func (graph *Graph) Unit(id string) (Unit, bool) {
	unit, ok := graph.units[id]
	return unit, ok
}

// sharesPath reports whether a unit may declare a path another unit already
// declares: both belong to one plugin that declares SharedMemberships
// (SATS-V0-790). A unit that repeats its own path is refused.
func (graph *Graph) sharesPath(namespace, path, id string) bool {
	sharing, declares := graph.claimants[namespace].(SharedMemberships)
	return declares && sharing.SharedMemberships() && strings.HasPrefix(graph.owner[path], namespace+":") && !graph.ownedBy(path, id)
}

// ownedBy reports whether a unit declares a path, alone or with others.
func (graph *Graph) ownedBy(path, id string) bool {
	return graph.owner[path] == id || slices.Contains(graph.coOwners[path], id)
}

// OwnersOf returns every unit that declares a repository-relative path, the
// one OwnerOf names first, or nil. A path has more than one only when its
// plugin declares SharedMemberships (SATS-V0-790).
func (graph *Graph) OwnersOf(path string) []string {
	owner, owned := graph.owner[path]
	if !owned {
		return nil
	}
	return append([]string{owner}, graph.coOwners[path]...)
}

// OwnerOf returns the unit that declares a repository-relative path, the first
// in unit order when several do; a caller that decides what a change to the
// path reaches needs OwnersOf.
func (graph *Graph) OwnerOf(path string) (string, bool) {
	id, ok := graph.owner[path]
	return id, ok
}

// Canonical returns the deterministic JSON body the digest is taken over, after
// the domain tag. It is the persistable form: a graph rebuilt from repository
// authority produces byte-identical output.
func (graph *Graph) Canonical() ([]byte, error) {
	units := make([]digestUnit, 0, len(graph.order))
	for _, id := range graph.order {
		units = append(units, projectUnit(graph.units[id]))
	}
	return json.Marshal(digestBody{
		Languages:        graph.languages,
		Frontier:         graph.frontier,
		Units:            units,
		Documentation:    graph.documentation,
		RuntimeReaders:   graph.runtimeReaders,
		NonSource:        graph.nonSource,
		RuntimeEdges:     graph.runtimeEdges,
		ExistenceReaders: graph.existenceReaders,
		TestSelection:    graph.testSelection,
		Unobserved:       namespacedEntries(graph.unobserved),
		Runnable:         namespacedEntries(graph.runnable),
	}, json.Deterministic(true))
}

// namespacedEntries is the digest projection of the unobserved or runnable
// directories: "namespace:directory" for every plugin, sorted; nil when there
// are none.
func namespacedEntries(byNamespace map[string][]string) []string {
	var entries []string
	for namespace, directories := range byNamespace {
		for _, directory := range directories {
			entries = append(entries, namespace+":"+directory)
		}
	}
	sort.Strings(entries)
	return entries
}

func projectUnit(unit Unit) digestUnit {
	return digestUnit{
		ID:                   unit.ID,
		Sources:              unit.Sources,
		Tests:                unit.Tests,
		Imports:              unit.Imports,
		UnprovenImports:      unit.UnprovenImports,
		TestImports:          unit.TestImports,
		Execs:                unit.Execs,
		TestOnlyExecs:        unit.TestOnlyExecs,
		AdvisoryImports:      unit.AdvisoryImports,
		RouteDispatchImports: unit.RouteDispatchImports,
		PathImports:          unit.PathImports,
		BuildPathImports:     unit.BuildPathImports,
		PathTokens:           unit.PathTokens,
		PathGlobs:            unit.PathGlobs,
		PathTokensBounded:    unit.PathTokensBounded,
		NameListings:         unit.NameListings,
		PlacesFileNames:      unit.PlacesFileNames,
		Embeds:               unit.Embeds,
		EmbedFiles:           unit.EmbedFiles,
		TestEmbeds:           unit.TestEmbeds,
		TestEmbedFiles:       unit.TestEmbedFiles,
		UnboundedReads:       unit.UnboundedReads,
		UnboundedNamesOnly:   unit.UnboundedNamesOnly,
		LocatesRoot:          unit.LocatesRoot,
		ReadScoped:           unit.ReadScoped,
		ReadScope:            unit.ReadScope,
		ReadScopeTrees:       unit.ReadScopeTrees,
		Frontier:             unit.Frontier,
		FrontierBears:        unit.FrontierBears,
		Callers:              unit.Callers,
		ExecConsumers:        unit.ExecConsumers,
		ExecConsumerRuns:     unit.ExecConsumerRuns,
		CarriesReads:         unit.CarriesReads,
		ImportGraphReads:     unit.ImportGraphReads,
		ImportGraphReadsAll:  unit.ImportGraphReadsAll,
		// AFP-V0-9010.
		ImportGraphReadsFiles: unit.ImportGraphReadsFiles,
		// AFP-V0-9995.
		WalkDirectories: unit.WalkDirectories,
		WalkOpaque:      unit.WalkOpaque,
		RunNames:        unit.RunNames,
	}
}

func sortedKeys(set map[string]bool) []string {
	values := make([]string, 0, len(set))
	for value := range set {
		values = append(values, value)
	}
	sort.Strings(values)
	return values
}

// ReachedUnitIDs names the complete reached universe before Select filters out
// units with no tests. Keep this walk aligned with Select; witness chains alone
// enumerate only one path and cannot establish the denominator of a diamond.
func (graph *Graph) ReachedUnitIDs(dirty []string) []string {
	reached, _, _, _, _, _, _, _, _ := graph.reach(NormalizePaths(dirty), true)
	ids := make([]string, 0, len(reached))
	for id := range reached {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// ReachedBeyondOwnTests returns, in one walk, the witness of every unit the
// dirty set reaches other than through a test-only Go unit's own changed test
// files (AFP-V0-036): such a unit appears only when an import edge, a reader,
// a declared read or another rule also reaches it. Every other unit has the
// witness Select would give it. The dirty paths are a superset of any subset
// a caller would plan instead, and every rule but that one only adds units as
// paths are added, so a unit absent here is absent from Select on any subset
// of the dirty paths too (STR-V0-072).
func (graph *Graph) ReachedBeyondOwnTests(dirty []string) map[string]Witness {
	reached, _, _, _, _, _, _, _, _ := graph.reach(NormalizePaths(dirty), false)
	// The walk holds chains by reference (V1-2979); copy them into Via as
	// MaterializeVia does, so each witness equals Select's.
	for id, witness := range reached {
		if witness.link != nil {
			witness.Via, witness.link = witness.Chain(), nil
			reached[id] = witness
		}
	}
	return reached
}

// UntestedCodeReached names, sorted, the units that declare no test file and
// that the dirty set reaches by a change to their own source or by an import
// path: the packages Select drops for want of a test, which only a compile
// check covers (AFP-V0-468). A unit reached only as a reader of the dirty path
// is left out: its own code did not change and nothing it imports did.
func (graph *Graph) UntestedCodeReached(dirty []string) []string {
	reached, _, _, _, _, _, _, _, _ := graph.reach(NormalizePaths(dirty), true)
	var ids []string
	for id, witness := range reached {
		if witness.Kind != WitnessDirectSource && witness.Kind != WitnessDependency {
			continue
		}
		if unit, ok := graph.units[id]; ok && len(unit.Tests) == 0 {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

// frontierSites counts every frontier site in the repository by plugin and
// reason (AFP-V0-381): each plugin and unit frontier entry is one site of the
// reason formed by its first two colon-separated fields, except a `reason:+N`
// entry, which counts the N sites its list left unnamed. A plugin-wide entry
// counts toward its plugin, a unit entry toward the plugin its unit id names.
// Plugin-wide and unit frontiers are summed per list. It is nil when the
// repository has no frontier.
func (graph *Graph) frontierSites() map[string]map[string]int {
	var sites map[string]map[string]int
	add := func(plugin string, entries []string) {
		for _, entry := range entries {
			if sites == nil {
				sites = make(map[string]map[string]int)
			}
			if sites[plugin] == nil {
				sites[plugin] = make(map[string]int)
			}
			fields := strings.SplitN(entry, ":", 3)
			if len(fields) < 2 {
				sites[plugin][entry]++
				continue
			}
			reason := fields[0] + ":" + fields[1]
			if len(fields) == 3 && strings.HasPrefix(fields[2], "+") {
				if n, err := strconv.Atoi(fields[2][1:]); err == nil && n > 0 {
					sites[plugin][reason] += n
					continue
				}
			}
			sites[plugin][reason]++
		}
	}
	for _, name := range graph.languages {
		add(name, graph.frontierBy[name])
	}
	for id, unit := range graph.units {
		if !graph.promoted[id] {
			plugin, _, _ := strings.Cut(id, ":")
			add(plugin, unit.Frontier)
		}
	}
	return sites
}

// planFrontierSites is a plan's frontierSites (AFP-V0-2406, amending
// AFP-V0-381): the repository sites, whether or not the dirty set reaches
// them, of each plugin the plan involves (participants) or whose frontier one
// of its unknown entries names. A plugin the change does not touch adds
// nothing, so adding, removing or changing an unrelated plugin leaves the
// plan's bytes unchanged. It is nil when those plugins have no site.
func (graph *Graph) planFrontierSites(involved []string, unknown []Unknown) map[string]int {
	if len(graph.sites) == 0 {
		return nil
	}
	plugins := make(map[string]bool, len(involved))
	for _, name := range involved {
		plugins[name] = true
	}
	for _, entry := range unknown {
		if entry.Reason == UnknownLanguageFrontier {
			if name, _, ok := strings.Cut(entry.Detail, ":"); ok {
				plugins[name] = true
			}
		}
	}
	var counted map[string]int
	for plugin, reasons := range graph.sites {
		if !plugins[plugin] {
			continue
		}
		for reason, count := range reasons {
			if counted == nil {
				counted = make(map[string]int)
			}
			counted[reason] += count
		}
	}
	return counted
}

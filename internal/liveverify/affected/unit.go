// Package affected selects the verification units reachable from a dirty
// worktree.
//
// The package is language-agnostic by construction. A language participates by
// implementing Language; selection, witnesses, exclusion certificates, and
// widening are then computed identically for every plugin, so adding a language
// cannot change what a selection means.
//
// This package performs no execution. It observes source text and a bounded Git
// status, and produces a plan. A plan is an observation about the dependency
// graph it names, never a claim that unselected tests cannot fail.
package affected

import (
	"github.com/Beamfall/corvint/internal/repopath"

	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"
)

var (
	// ErrInvalidUnit reports a unit that is not in canonical form
	// (repopath.ErrNotCanonical, so the shared readers refuse with one value).
	ErrInvalidUnit = repopath.ErrNotCanonical
	// ErrDuplicateUnit reports two units sharing one identity.
	ErrDuplicateUnit = errors.New("affected: duplicate unit identity")
	// ErrDuplicateOwner reports one path claimed by two units.
	ErrDuplicateOwner = errors.New("affected: duplicate path ownership")
	// ErrInvalidLanguage reports a plugin that broke the seam contract.
	ErrInvalidLanguage = errors.New("affected: language plugin is invalid")
)

// MaxUnits bounds one graph so a pathological tree cannot exhaust memory.
const MaxUnits = 200_000

// MaxPathsPerUnit bounds the file lists carried by one unit.
const MaxPathsPerUnit = 20_000

// Unit is one language-agnostic verification unit: the smallest thing a runtime
// provider can be asked to verify. A Go package, a Python module, and a
// JavaScript file are all units.
//
// Every path is repository-relative, slash-separated, sorted, and unique.
// Imports name other Unit identities. An import that a plugin could not resolve
// to a repository unit is omitted here and reported through Result.Frontier,
// except that the Go plugin keeps an import under an observed module that names
// no unit (a deleted package) as an edge to that absent identity.
// PathTokens are the sorted, unique path-shaped tokens of the string literals
// the unit's own files carry; every dirty path selects the units whose tokens
// name it (AFP-V0-021). A plugin that reads no literals leaves it empty.
// PathGlobs are the sorted, unique literal glob patterns the unit's files pass
// to a file-system glob (AFP-V0-401): a pattern with a leading "/" is anchored
// at the repository root, any other one follows a root known only at run time
// and matches a run of a dirty path's components. A dirty path one matches
// selects the unit with a PATH_GLOB_READER witness naming the pattern.
// PlacesFileNames reports a non-Go unit whose plugin certifies that a lone
// file-name token reaches a path only where namesFileOnlyWithin places it
// (AFP-V0-400): the shell plugin sets it for a script that changes to no
// literal directory and reads nothing recursively.
// PathTokensBounded reports that the plugin dropped the unit's tokens at its
// bound, so the unit's reads are unknown.
// NameListings is the sorted, unique subset of PathTokens that only
// name-listing reads hold (AFP-V0-9961): commands whose output is a function
// of entry names and kinds alone. Such a token still selects as every path
// token does, except for a dirty path whose change status is ChangeModified,
// which cannot change a listing (AFP-V0-9962). A token any content read also
// holds stays out of it, so the content read decides.
// Embeds reports a Go package whose non-test files carry a //go:embed
// directive, so a data file below its directory may be compiled into it.
// EmbedFiles lists, sorted, the repository files those directives resolve to
// exactly (AFP-V0-600): files compiled into the unit as its source text is,
// so a dirty one is owned by the unit instead of by none. A directive the
// plugin cannot resolve exactly contributes nothing.
// TestEmbeds and TestEmbedFiles are the corresponding test-only facts
// (AFP-V0-3350). They select the owning tests without affecting production
// imports or built binaries. An unresolved directive retains TestEmbeds.
// UnboundedReads names why no literal bounds what the unit reads (a
// root-locating call or a literal that climbs out of its package; AFP-V0-012
// rule (d)); LocatesRoot reports that a non-test file is the cause, so every
// unit that compiles this one is unbounded too. UnboundedNamesOnly reports
// that every unbounded read is a name listing, so the unit is selected as an
// unbounded reader only for a dirty path whose change status can change a
// listing (AFP-V0-9963); it needs UnboundedReads and excludes LocatesRoot.
// CarriesReads keeps a path-literal read of a test-less reader connected to the
// tests that use the reader, although the read path's owner is tested
// (TJAA-V0-1187). It is set on the owner of the path or on the reader.
// ReadScoped reports a unit whose tests' reads the repository declares
// (AFP-V0-023): ReadScope then holds the sorted, unique repository paths they
// read outside the unit's directory, a trailing "/" naming a subtree, and the
// unit is selected only on a dirty path in that scope instead of on any.
// Frontier holds the sorted, unique reasons that bear only on this unit: the
// plan names them only when the unit is reached (V1-0289) or narrowed away as
// a file-name reader (AFP-V0-072(4)); with FrontierBearsOnDependents only on a
// plan that follows the unit's dependents (AFP-V0-581); with
// FrontierBearsOnOwnFiles only on a plan with a dirty path directly in the
// unit's directory or an ancestor (TSP-V0-001).
// TestImports name the units only the unit's own tests import. A change there
// selects the unit's tests but reaches no importer of the unit, because an
// importer never compiles another unit's tests (`go list -deps -test`).
// Execs name the command units whose built binary the unit's code or tests
// run (AFP-V0-037): no import edge reaches the unit from the command, so a
// change to the command's build selects the unit through this edge instead.
// TestOnlyExecs name the members of Execs that only the unit's own tests run:
// the plugin found every use of the command in a test file. The unit's code
// never runs such a command, so neither does an importer or a runner of the
// unit; every other member may be run by the unit's code (AFP-V0-2991).
// AdvisoryImports name units the unit reaches through a convention the
// plugin resolved without an explicit load, such as a Ruby constant that
// autoloading maps to a file (RUBY-AFFECTED-V0-009). A change there selects
// the unit like an import does, but the witness says the edge is advisory.
// Callers name repository files whose code or tests run the unit by a path
// no plugin resolves to an edge, as a verified project declaration lists them
// (TSP-V0-005). The graph makes each file's owning unit a dependent of this
// one: a test user when the file is one of its tests, else an importer. A file
// no unit owns adds no edge.
// ExecConsumers name repository files the project declares as running the
// command unit's built binary (AFP-V0-762). They add no edge: a plan that
// reaches the command's build selects each runnable declaration or names an
// unselected consumer as unknown. ExecConsumerRuns pins each optional root argv.
// ImportGraphReads name the units whose import closure the unit's code or
// tests list with `go list` (AFP-V0-2200); ImportGraphReadsAll marks a unit
// that lists packages it does not name, which reads the whole module's. A
// plan selects the unit through these edges only when the change alters an
// import set in that closure (IMPORT_GRAPH_READER, AFP-V0-2201).
// ImportGraphReadsFiles marks a whole-module reader not proven to observe
// only the import graph: a `go list` call that is not proven, or a file that
// may observe package metadata or source text by another channel (file
// reads, other commands, go/ parsers, build information). Any dirty .go path
// may change what it reads, a package comment included (AFP-V0-9010).
// PathImports name repository paths whose owning units the unit runs, as an
// edge the plugin cannot name by unit identity (AZU-V0-001): a file selects its
// owner, a directory the owners of the files directly in it, `dir/...` the
// owners of every file below it and `...` every owner. Build resolves them
// into Imports before it reverses the edges.
// BuildPathImports name, in the same form, repository paths whose owning
// units the unit only reads with `go vet` or `go list`, never running their
// code or a binary built from them (AFP-V0-2951). Build resolves them into
// Imports too, so a change there selects the unit as before, but a rule (d)
// chain does not continue along an edge only they name: such a unit runs no
// root locator's code.
// WalkDirectories name, sorted and unique, the repository directories the
// unit's own commands list or walk by a literal operand, relative and
// without a trailing "/"; each matches a run of a dirty path's directory
// components at any depth, as a "/dir/" path token does (AFP-V0-9990).
// WalkOpaque names the first reason the plugin cannot bound what the unit
// lists, walks or runs: a computed walk operand, a walk of the working
// directory, a forwarded or computed command and the other constructs the
// plugin lists; empty when it can. RunNames are the file-name patterns, "*"
// standing for any text, of the scripts the unit runs by a computed name no
// value resolves (TSP-V0-960). The planner reads these three facts only to
// admit a deleted script (AFP-V0-9992) and to select the units that may
// have observed it.
// UnprovenImports reports that a use of an imported unit by this one does not
// show that a test covers it, as for a shell file, which runs or sources another
// without checking what it says (AFP-V0-788). The imports select as every import
// does. Only the planner's question whether a test proves a changed file leaves
// them out.
// RouteDispatchImports name units a test reaches only because the framework
// dispatches a request to them, with no constant naming them, such as every
// Rails controller for a request spec (RUBY-AFFECTED-V0-049). A change there
// selects the unit like an advisory edge, with a ROUTE_DISPATCH_BOOT witness.
type Unit struct {
	ID                   string   `json:"id"`
	Sources              []string `json:"sources"`
	Tests                []string `json:"tests"`
	Imports              []string `json:"imports"`
	UnprovenImports      bool     `json:"unprovenImports,omitempty"`
	TestImports          []string `json:"testImports,omitempty"`
	Execs                []string `json:"execs,omitempty"`
	TestOnlyExecs        []string `json:"testOnlyExecs,omitempty"`
	AdvisoryImports      []string `json:"advisoryImports,omitempty"`
	RouteDispatchImports []string `json:"routeDispatchImports,omitempty"`
	PathImports          []string `json:"pathImports,omitempty"`
	BuildPathImports     []string `json:"buildPathImports,omitempty"`
	PathTokens           []string `json:"pathTokens,omitempty"`
	PathGlobs            []string `json:"pathGlobs,omitempty"`
	PathTokensBounded    bool     `json:"pathTokensBounded,omitempty"`
	NameListings         []string `json:"nameListings,omitempty"`
	PlacesFileNames      bool     `json:"placesFileNames,omitempty"`
	Embeds               bool     `json:"embeds,omitempty"`
	EmbedFiles           []string `json:"embedFiles,omitempty"`
	TestEmbeds           bool     `json:"testEmbeds,omitempty"`
	TestEmbedFiles       []string `json:"testEmbedFiles,omitempty"`
	UnboundedReads       string   `json:"unboundedReads,omitempty"`
	UnboundedNamesOnly   bool     `json:"unboundedNamesOnly,omitempty"`
	LocatesRoot          bool     `json:"locatesRoot,omitempty"`
	ReadScoped           bool     `json:"readScoped,omitempty"`
	ReadScope            []string `json:"readScope,omitempty"`

	ReadScopeTrees []ReadScopeTree `json:"readScopeTrees,omitempty"`

	Frontier            []string `json:"frontier,omitempty"`
	FrontierBears       string   `json:"frontierBears,omitempty"`
	Callers             []string `json:"callers,omitempty"`
	ExecConsumers       []string `json:"execConsumers,omitempty"`
	ImportGraphReads    []string `json:"importGraphReads,omitempty"`
	ImportGraphReadsAll bool     `json:"importGraphReadsAll,omitempty"`
	// ImportGraphReadsFiles needs ImportGraphReadsAll.
	ImportGraphReadsFiles bool `json:"importGraphReadsFiles,omitempty"`

	// WalkDirectories, WalkOpaque and RunNames are the walk facts the
	// deleted-script admission reads (AFP-V0-9990, AFP-V0-9993).
	WalkDirectories []string `json:"walkDirectories,omitempty"`
	WalkOpaque      string   `json:"walkOpaque,omitempty"`
	RunNames        []string `json:"runNames,omitempty"`

	// ExecConsumerRuns pins declared root argv by consumer file (AZU-V0-007).
	ExecConsumerRuns map[string][]string `json:"execConsumerRuns,omitempty"`

	CarriesReads bool `json:"carriesReads,omitempty"`
}

// FrontierBears values. The empty value names a unit's Frontier on every plan
// that reaches it (V1-0289).
const (
	// FrontierBearsOnDependents names it only on a plan that follows the
	// unit's dependents (AFP-V0-581).
	FrontierBearsOnDependents = "DEPENDENTS"
	// FrontierBearsOnOwnFiles names it only on a plan with a dirty path
	// directly in the unit's own directory or in an ancestor, the only places
	// its files and its module's build configuration live (TSP-V0-001).
	FrontierBearsOnOwnFiles = "OWN_FILES"
)

// Result is what one Language plugin observed for a repository.
//
// Frontier carries the reason codes for everything the plugin could not resolve
// exactly. A non-empty frontier widens the scope of every plan the plugin takes
// part in to UNKNOWN rather than silently narrowing selection.
//
// Unobserved names, sorted and unique, the repository-relative directories
// whose source files the plugin owns but deliberately builds no unit for, such
// as a nested Go module outside the observed module set. A dirty path the
// plugin claims at or below one of them, which no unit declares, is reported
// as that directory's frontier rather than as an unindexed source path
// (AFP-V0-191).
//
// Runnable names, sorted and unique, the subset of Unobserved that the
// plugin's own runner can test as a root of its own: for Go, a nested module
// that no observed module builds, whose own `go test` covers its files. A
// dirty path at or below one of them is that directory's unobserved-module
// frontier, which `corvint test` turns into an execution unit run from the
// directory (AFP-V0-650).
type Result struct {
	Units      []Unit
	Frontier   []string
	Unobserved []string
	Runnable   []string
	// FrontierSites records, per plugin-wide reason (`<plugin>:<category>`),
	// every located site of that reason in the form Frontier displays
	// (`file`, `file:line`, each with an optional backquoted token), so the
	// graph knows the site unit of each entry even when Frontier truncates
	// the list to `reason:+N` (AZU-V0-003, AZU-V0-212). It is optional and
	// no part of the graph digest: a plugin that omits it leaves its `+N`
	// entries unlocated, so they stay unknown when they bear.
	FrontierSites map[string][]string
	// FrontierReaders names, for a plugin-wide reason that bears on a path no
	// plugin owns, the files that may read such a path. The text is appended
	// to the entry's Hint there (SATS-V0-771), so like FrontierSites it is
	// optional and no part of the graph digest, and it changes neither
	// selection nor whether the entry bears.
	FrontierReaders map[string]string
	// OpenImports lists, by importing file, the imports the plugin's units may hold no edge for. Like
	// FrontierSites it is optional and no part of the graph digest, and no selection reads it.
	OpenImports map[string][]OpenImport
}

// Language is the seam a second language plugs into.
//
// A plugin observes source text only. It must not execute the repository, shell
// out to a package manager, or read outside root.
type Language interface {
	// Name is the plugin's namespace. Every unit it returns has the identity
	// prefix Name() + ":".
	Name() string
	// Owns reports whether a repository-relative path is source text this
	// plugin is responsible for. A dirty path owned by no plugin widens scope.
	Owns(path string) bool
	// Units observes the repository rooted at the absolute path root.
	Units(ctx context.Context, root string) (Result, error)
}

// PathReader is implemented by a plugin that records path tokens, so that its
// units read any dirty path (AFP-V0-021, rule (d)). Its frontier then takes
// part in every plan with a dirty path, whichever plugin owns it.
type PathReader interface {
	ReadsAnyPath() bool
}

// FrontierRoute is implemented by a plugin that names, for some of its frontier
// reasons, the supported route past the frontier (AFP-V0-761). The route is
// appended to the entry's Hint, so it never changes selection, scope or the
// bare Detail consumers key on. An empty route names nothing.
type FrontierRoute interface {
	FrontierRoute(reason string) string
}

// FrontierReach is implemented by a plugin that classifies its frontier reasons
// by the paths their hidden edge can bind (AFP-V0-511). A reason is the first
// two colon-separated fields of a frontier entry, `<plugin>:<category>`. A
// plugin that does not implement it, and every reason it does not name, is
// path-open: the hidden edge may bind any path, so the reason bears on a dirty
// path no plugin owns. Both lists are validated at Build: each reason carries
// the plugin's own namespace and no further field. A plugin that resolves
// against files it does not own, such as every repository file, must not
// implement it.
type FrontierReach interface {
	// SourceBoundFrontiers names the reasons whose hidden edge the plugin's
	// own resolution binds only to a path its Owns claims, one of its units
	// lists, or one the site's unit records as a path token, so that the
	// dirty path reaches the unit by rule (d) instead. Such a reason bears on
	// no dirty path that no plugin owns and no ResolutionInput reads.
	SourceBoundFrontiers() []string
	// ResolutionInput reports a repository-relative path the plugin reads
	// although its Owns does not claim it: a manifest, build or test-runner
	// configuration, or a foreign asset it scans. A change there may rebind
	// any site the plugin resolved, so a dirty path it reports keeps every
	// frontier entry of the plugin in the plan. Plugins answer with the same
	// predicate their Units pass to Source.Files, applied to the base name,
	// plus any file they declare a suite input (SATS-V0-013) without reading
	// it, such as Swift's `Package.resolved`.
	ResolutionInput(path string) bool
	// FixtureClosedFrontiers names the path-open reasons whose hidden edge
	// cannot bind a file below a `testdata` directory a Go unit hosts in which
	// the plugin lists no path and raises no site: the binding is to a test
	// runner, to a build graph between the plugin's own units, or to a file in
	// an ancestor directory of the site's own.
	FixtureClosedFrontiers() []string
}

// SourceOnlyFrontiers strengthens FrontierReach for reasons whose hidden edges
// resolve only to owned source, never foreign path tokens (AFP-V0-511). For a
// bare entry, this static proof does not need located sites. Only reasons also
// declared source-bound qualify; located entries still retain their read evidence
// (AZU-V1-960). Without this declaration, missing sites retain uncertainty.
type SourceOnlyFrontiers interface {
	SourceOnlyFrontiers() []string
}

// LabelledFrontiers is implemented by a plugin that names a site in some
// frontier entries only to tell the reader where to look (AFP-V0-120). Every
// decision treats such an entry as its bare reason, so naming the site never
// changes what a plan selects or refuses.
type LabelledFrontiers interface {
	LabelledFrontier(entry string) bool
}

// SiteScopedFrontiers marks a plugin whose unit frontier entries are plugin
// entries scoped to the unit that is their site (SATS-V0-764). Such an entry
// bears when a plan reaches its unit, and also wherever the same entry raised
// plugin-wide would bear without a reached unit: on a dirty resolution input
// of the plugin, and on a dirty path no plugin owns unless the plugin's
// FrontierReach declaration proves the path outside the entry's hidden edge.
// Scoping therefore narrows only plans that reach other units of the plugin.
type SiteScopedFrontiers interface {
	SiteScopedFrontiers() bool
}

// SharedMemberships marks a plugin whose build system compiles one file into
// several targets, so several of its own units may declare one path
// (SATS-V0-790). Every one of them is changed when the path is, and each keeps
// its own identity. Without the declaration, and between two plugins, a path
// two units declare stays ErrDuplicateOwner. A declaring plugin raises an entry
// for a membership it could not prove; the graph cannot see one.
type SharedMemberships interface {
	SharedMemberships() bool
}

// The FrontierDirection values (AZU-V0-003, AZU-V0-008).
const (
	// FrontierOutbound marks a reason whose hidden edge starts at the
	// reference in the site's own file: an unresolved, dynamic or bare import,
	// an include, an executable configuration or a computed invocation. When
	// such an entry bears, the plan selects every site unit with its
	// dependents and readers instead of naming the entry (AZU-V0-212).
	FrontierOutbound = "OUTBOUND"
	// FrontierInbound marks a reason whose hidden edge is a caller into the
	// site unit that no plugin models; it closes only through a project
	// declaration (AZU-V0-004). A reason with no declaration is inbound.
	FrontierInbound = "INBOUND"
	// FrontierDiscovery marks an OUTBOUND reason that also decides which
	// files of the site's directory tree are tests or what its runner loads,
	// such as an executable test configuration. It is discharged as OUTBOUND
	// is, unless the site file is dirty or a dirty path of the plugin lies
	// below the site's directory: what the site decides about may then have
	// changed, so the entry stays (AZU-V0-212).
	FrontierDiscovery = "DISCOVERY"
	// FrontierPackageRunnable marks a reason that hides only which tests run
	// inside a known package or project, or how its runner is invoked. When
	// such an entry bears, the plan selects the site's unit when the plugin
	// reports it runnable (RunnableUnits) and names the entry with the
	// NO_RUNNER hint otherwise (AZU-V0-008, AZU-V0-213).
	FrontierPackageRunnable = "PACKAGE_RUNNABLE"
)

// FrontierDirection is implemented by a plugin that classifies each of its
// frontier reasons as FrontierOutbound, FrontierDiscovery, FrontierInbound or
// FrontierPackageRunnable (AZU-V0-003, AZU-V0-008). A reason it does not
// recognise, and every reason of a plugin without the method, is inbound,
// which fails closed: the entry is named whenever it bears.
type FrontierDirection interface {
	FrontierDirection(reason string) string
}

// RunnableUnits is implemented by a plugin that declares FrontierPackageRunnable
// reasons: RunnableUnit reports whether the unit's tests run through a runner
// the plugin identified, so selecting the unit runs the package's tests. A
// unit of an unidentified runner is not runnable, and its PACKAGE_RUNNABLE
// entry stays unknown as NO_RUNNER (AZU-V0-213).
type RunnableUnits interface {
	RunnableUnit(id string) bool
}

// AncestorBoundFrontiers strengthens FrontierReach for located runner reasons
// (AFP-V0-2600). Their hidden edges bind only the plugin's own source units or
// configuration in the site's directory and ancestors. Arbitrary runtime
// reads, external runner assets and inbound callers must not be declared.
// Reasons must also be fixture-closed; Build validates the declaration.
type AncestorBoundFrontiers interface {
	AncestorBoundFrontiers() []string
}

func validUnit(unit Unit, namespace string) error {
	if !strings.HasPrefix(unit.ID, namespace+":") || len(unit.ID) == len(namespace)+1 {
		return ErrInvalidUnit
	}
	if !utf8.ValidString(unit.ID) || !utf8.ValidString(unit.UnboundedReads) {
		return ErrInvalidUnit
	}
	if unit.LocatesRoot && unit.UnboundedReads == "" {
		return ErrInvalidUnit
	}
	if unit.UnboundedNamesOnly && (unit.UnboundedReads == "" || unit.LocatesRoot) {
		return ErrInvalidUnit
	}
	if err := validIdentifierList(unit.NameListings); err != nil {
		return err
	}
	if err := validIdentifierList(unit.WalkDirectories); err != nil {
		return err
	}
	if err := validIdentifierList(unit.RunNames); err != nil {
		return err
	}
	if !utf8.ValidString(unit.WalkOpaque) {
		return ErrInvalidUnit
	}
	for _, token := range unit.NameListings {
		if !slices.Contains(unit.PathTokens, token) {
			return ErrInvalidUnit
		}
	}
	if err := validReadScope(unit.ReadScoped, unit.ReadScope); err != nil {
		return err
	}
	previousTree := ""
	for _, rule := range unit.ReadScopeTrees {
		if !unit.ReadScoped || !strings.HasSuffix(rule.Tree, "/") || !slices.Contains(unit.ReadScope, rule.Tree) || rule.Tree <= previousTree {
			return ErrInvalidUnit
		}
		previousTree = rule.Tree
	}
	if err := validPathList(unit.Sources); err != nil {
		return err
	}
	if err := validPathList(unit.Tests); err != nil {
		return err
	}
	if err := validPathList(unit.EmbedFiles); err != nil {
		return err
	}
	if err := validPathList(unit.TestEmbedFiles); err != nil {
		return err
	}
	if err := validPathList(unit.Callers); err != nil {
		return err
	}
	for file, run := range unit.ExecConsumerRuns {
		if !slices.Contains(unit.ExecConsumers, file) || !ValidConsumerRun(run) {
			return ErrInvalidUnit
		}
	}
	if err := validPathList(unit.ExecConsumers); err != nil {
		return err
	}
	if err := validIdentifierList(unit.Imports); err != nil {
		return err
	}
	if err := validIdentifierList(unit.TestImports); err != nil {
		return err
	}
	if err := validIdentifierList(unit.Execs); err != nil {
		return err
	}
	if err := validIdentifierList(unit.TestOnlyExecs); err != nil {
		return err
	}
	for _, id := range unit.TestOnlyExecs {
		if !slices.Contains(unit.Execs, id) {
			return ErrInvalidUnit
		}
	}
	if err := validIdentifierList(unit.ImportGraphReads); err != nil {
		return err
	}
	if unit.ImportGraphReadsAll && len(unit.ImportGraphReads) != 0 || unit.ImportGraphReadsFiles && !unit.ImportGraphReadsAll {
		return ErrInvalidUnit
	}
	if err := validIdentifierList(unit.AdvisoryImports); err != nil {
		return err
	}
	if err := validIdentifierList(unit.RouteDispatchImports); err != nil {
		return err
	}
	if err := validIdentifierList(unit.Frontier); err != nil {
		return err
	}
	if err := validFrontierBears(unit); err != nil {
		return err
	}
	if err := validIdentifierList(unit.PathGlobs); err != nil {
		return err
	}
	if err := validPathImports(unit.PathImports); err != nil {
		return err
	}
	if err := validPathImports(unit.BuildPathImports); err != nil {
		return err
	}
	return validIdentifierList(unit.PathTokens)
}

// validFrontierBears accepts the empty, DEPENDENTS and OWN_FILES values.
func validFrontierBears(unit Unit) error {
	switch unit.FrontierBears {
	case "", FrontierBearsOnDependents, FrontierBearsOnOwnFiles:
	default:
		return ErrInvalidUnit
	}
	return nil
}

// validReadScope accepts a declared scope of canonical paths, each optionally
// naming a subtree with one trailing "/", in strictly ascending order.
func validReadScope(scoped bool, scope []string) error {
	if (!scoped && len(scope) != 0) || len(scope) > MaxPathsPerUnit {
		return ErrInvalidUnit
	}
	previous := ""
	for _, entry := range scope {
		if !ValidReadScopeEntry(entry) || entry <= previous {
			return ErrInvalidUnit
		}
		previous = entry
	}
	return nil
}

// ValidReadScopeEntry reports one declared read-scope entry (AFP-V0-023): a
// canonical repository-relative path, optionally with one trailing "/" naming
// the subtree below it, that is neither the root .git directory nor inside it,
// because a dirty set never names a path there.
func ValidReadScopeEntry(entry string) bool {
	trimmed := strings.TrimSuffix(entry, "/")
	return ValidRelativePath(trimmed) && trimmed != ".git" && !strings.HasPrefix(trimmed, ".git/")
}

func validPathList(values []string) error {
	if len(values) > MaxPathsPerUnit {
		return ErrInvalidUnit
	}
	previous := ""
	for _, value := range values {
		if !ValidRelativePath(value) || value <= previous {
			return ErrInvalidUnit
		}
		previous = value
	}
	return nil
}

// validPathImports accepts a sorted, unique list of canonical relative paths,
// each optionally ending in "/...", or the lone "..." (AZU-V0-001).
func validPathImports(values []string) error {
	if err := validIdentifierList(values); err != nil {
		return err
	}
	for _, value := range values {
		if value != "..." && !ValidRelativePath(strings.TrimSuffix(value, "/...")) {
			return ErrInvalidUnit
		}
	}
	return nil
}

func validIdentifierList(values []string) error {
	if len(values) > MaxPathsPerUnit {
		return ErrInvalidUnit
	}
	previous := ""
	for _, value := range values {
		if value == "" || !utf8.ValidString(value) || value <= previous {
			return ErrInvalidUnit
		}
		previous = value
	}
	return nil
}

// ValidRelativePath reports whether value is the canonical repository-relative
// form this package accepts everywhere: non-empty, valid UTF-8, slash
// separated, no leading slash, no "." or ".." component, and no empty component
// (repopath.Valid).
func ValidRelativePath(value string) bool { return repopath.Valid(value) }

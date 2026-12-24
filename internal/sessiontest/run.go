package sessiontest

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/golang"
	"github.com/Beamfall/corvint/internal/testduration"
	"github.com/Beamfall/corvint/internal/testid"
	"github.com/Beamfall/corvint/internal/testrunner/contract"
)

// Terminal outcomes of one execution unit (STR-V0-010).
const (
	OutcomePass        = "PASS"
	OutcomeNoTests     = "NO_TESTS"
	OutcomeFail        = "FAIL"
	OutcomeBuildFailed = "BUILD_FAILED"
	OutcomeTimedOut    = "TIMED_OUT"
	OutcomeNotRun      = "NOT_RUN"
	// OutcomeExcluded is a planned Go package whose every Go file a build
	// constraint excludes: neither tested nor passed (STR-V0-5802).
	OutcomeExcluded = "EXCLUDED"
)

// DefaultBudget is the total wall-clock budget of one local shard, every
// adapter invocation of the shard included (STR-V0-015). It is an outer hang
// bound, not a speed target: at the declared -p 1 a change reaching about 236
// packages outran 70 minutes, and the script it replaces had no total budget.
const DefaultBudget = 6 * time.Hour

// CIBudget is the total wall-clock budget of one ci-profile shard. It sits
// below the 75-minute timeout of the go-product-shard job in
// .github/workflows/ci.yml, leaving room for checkout, toolchain setup and the
// receipt upload, so the job timeout never kills a shard the runner still owns
// (STR-V0-015).
const CIBudget = 60 * time.Minute

// ShardBudget is the budget Execute applies to a shard of m: the runner's own
// when set, otherwise the profile default.
func (r *Runner) ShardBudget(m Manifest) time.Duration {
	switch {
	case r.Budget > 0:
		return r.Budget
	case m.RunnerProfile == ProfileCI:
		return CIBudget
	default:
		return DefaultBudget
	}
}

// discoverDeadline bounds each runner version and universe probe.
const discoverDeadline = 2 * time.Minute

// ciGoEnv and ciGoFlags are the full CI branch's go test environment and
// flags (AFP-V0-028, STR-V0-006); CORVINT_CONFINE_ROOT is added per root.
var (
	ciGoEnv   = []string{"GOTOOLCHAIN=local", "GOPROXY=off", "GOSUMDB=off", "GOWORK=off", "GOFLAGS=", "CGO_ENABLED=1"}
	ciGoFlags = []string{"-p", "1", "-count=1", "-race", "-timeout", "50m"}
)

// Outcome is one execution unit's terminal outcome. TestID is the canonical
// test ID its unit names (CTI-V1-009), an added field absent when the unit
// names none and in a receipt written before it existed (CTI-V1-012). The duration members are
// add-only (PTD-V1-001): DurationSource names the report field the time came from, or NOT_MEASURED;
// DurationMs is set only when measured; DurationGranularity is "file" when the time is a package's
// or a file's rather than one test's (PTD-V1-004). A receipt written before them still reads.
type Outcome struct {
	DurationGranularity string `json:"durationGranularity,omitempty"`
	DurationMs          *int64 `json:"durationMs,omitempty"`
	DurationSource      string `json:"durationSource,omitempty"`
	Outcome             string `json:"outcome"`
	Slice               string `json:"slice"`
	TestID              string `json:"testId,omitempty"`
	Unit                string `json:"unit"`
	// durationInvalid marks a reported time that was not a valid duration; Finish lists the unit
	// under the receipt's durationInvalid (PTD-V1-007).
	durationInvalid bool
}

// Invocation is one adapter launch as the receipt records it.
// AdapterManifest is the capability manifest version the adapter ran under
// (STR-V0-059).
type Invocation struct {
	Adapter             string    `json:"adapter"`
	AdapterManifest     string    `json:"adapterManifest"`
	Argv                []string  `json:"argv"`
	Dir                 string    `json:"dir,omitempty"`
	ElapsedMilliseconds int64     `json:"elapsedMilliseconds"`
	Env                 []string  `json:"env"`
	EnvDigest           string    `json:"envDigest"`
	Exit                int       `json:"exit"`
	Outcomes            []Outcome `json:"outcomes"`
	Runner              string    `json:"runner"`
	Version             string    `json:"version"`
	// Instance, Tier, Exact, ExactReason and Tests are set only on a
	// contract invocation (RNC-V1-019): the runner instance key, the
	// selection's tier, whether its argv runs exactly the selected tests and
	// why not, and one outcome and duration per canonical test ID read from
	// the runner's machine report, NOT_RUN for a selected test it does not
	// answer (RNC-V1-005, RNC-V1-006). Every other invocation keeps its
	// bytes.
	Instance    string            `json:"instance,omitempty"`
	Tier        string            `json:"tier,omitempty"`
	Exact       *bool             `json:"exact,omitempty"`
	ExactReason string            `json:"exactReason,omitempty"`
	Tests       []contract.Result `json:"tests,omitempty"`
	// Environment is set only on a pytest contract invocation that ran
	// (PYR-V1-008): the Python and pytest versions and the lockfile hash.
	Environment *RunnerEnvironment `json:"environment,omitempty"`
	// Untested is set on every go invocation that was launched (STR-V0-010).
	Untested Untested `json:"untested,omitzero"`
	// Settings is what of the caller's environment could change which tests
	// ran. Nil says it was not read, as in a receipt of an earlier build.
	Settings *RunSettings `json:"settings,omitempty"`
	// Selection is set only on a Vitest provider invocation that ran (STR-V0-8764).
	Selection *FileSelection `json:"selection,omitempty"`
}

// Untested lists the units of a go invocation that did not fail although none of their tests ran:
// no test matched the pattern, build constraints left every test out, or there is no test file.
// Empty means that each of them ran a test. Nil means that the receipt does not say, as in one
// written before the field existed.
type Untested []string

// UnmarshalJSON reads a value of another type as nil, so that a reader of stored receipts keeps the
// rest of the receipt. ReadReceipt still refuses it, because it does not encode back to its bytes.
func (u *Untested) UnmarshalJSON(data []byte) error {
	var units []string
	if json.Unmarshal(data, &units) != nil {
		units = nil
	}
	*u = units
	return nil
}

// untested returns the units of outcomes that did not fail and for which ran is false.
func untested(outcomes []Outcome, ran func(unit string) bool) Untested {
	units := Untested{}
	for _, outcome := range outcomes {
		if (outcome.Outcome == OutcomePass || outcome.Outcome == OutcomeNoTests) && !ran(outcome.Unit) {
			units = append(units, outcome.Unit)
		}
	}
	return units
}

// Receipt is the STR-V0-010 corvint-test-run/0 document of one shard.
type Receipt struct {
	CompletedAt string   `json:"completedAt,omitempty"`
	Base        string   `json:"base"`
	Checks      []string `json:"checks"`
	// DurationInvalid lists each unit whose reported time was negative, non-numeric or above the
	// bound, recorded NOT_MEASURED (PTD-V1-007, the duration-invalid list); absent when empty.
	DurationInvalid []string `json:"durationInvalid,omitempty"`
	// Excluded copies the manifest's STR-V0-069 list; absent when empty.
	Excluded []string `json:"excluded,omitempty"`
	// LineNarrowed copies the manifest's list of the same name; absent when empty.
	LineNarrowed    []string       `json:"lineNarrowed,omitempty"`
	GraphDigest     string         `json:"graphDigest"`
	Incomplete      []string       `json:"incomplete"`
	Invocations     []Invocation   `json:"invocations"`
	ManifestDigest  string         `json:"manifestDigest"`
	PartitionDigest string         `json:"partitionDigest"`
	Placement       string         `json:"placement"`
	PlanDigest      string         `json:"planDigest"`
	Profile         string         `json:"profile"`
	Reason          string         `json:"reason"`
	Result          string         `json:"result"`
	Revision        string         `json:"revision"`
	RunnerProfile   string         `json:"runnerProfile"`
	Scope           string         `json:"scope"`
	ShardCount      int            `json:"shardCount"`
	ShardIndex      int            `json:"shardIndex"`
	Source          SourceIdentity `json:"source"`
	SourceDigest    string         `json:"sourceDigest"`
	Summary         string         `json:"summary"`
	Tool            string         `json:"tool"`
	// KillSwitch copies the manifest's (RNC-V1-008); absent when off.
	KillSwitch string `json:"killSwitch,omitempty"`
}

// Planned is one adapter invocation derived from the manifest.
type Planned struct {
	Adapter string
	Argv    []string
	// Dir is the repository-relative directory a nested-module invocation
	// runs from (STR-V0-064); empty is the repository root.
	Dir   string
	Env   []string
	Units []Unit
	// contract is set on a contract invocation (RNC-V1-019).
	contract *contractPlan
	// goFlags are the profile's go test flags, which Execute sets for the
	// discovery that lists the universe under them (STR-V0-5802).
	goFlags []string
}

// Invocations derives one shard's typed argv (STR-V0-005, STR-V0-006): one
// go test over the shard's whole packages, one per test slice, and one
// invocation per declared unit: `declared:go` is the declaration's Go
// environment and flags over ./... (ci: the CI branch's), any other the
// declared language argv. Declared units whose argv is identical and
// nonempty share one invocation, which records each unit's outcome
// (AZU-V0-007). A nested-module unit is its own go test ./...
// from the module directory with GOWORK=off (STR-V0-064). The provider
// units of one runner share one provider invocation, after the others
// (STR-V0-8703). Only the target set differs between a narrowed and a FULL
// run.
func Invocations(m Manifest, declared Declared, shard int, root, confine string) []Planned {
	var whole []Unit
	var planned []Planned
	goEnv, goFlags := GoExecutor(m.RunnerProfile, declared, root, confine)
	goPrefix := append([]string{"go", "test", "-json"}, goFlags...)
	if m.RunnerProfile == ProfileCI {
		goPrefix = append([]string{"go", "test", "-exec", confine, "-json"}, ciGoFlags...)
	}
	for _, unit := range m.Units {
		if unit.Shard != shard || unit.Adapter != AdapterGo || unit.Slice != SliceWhole || unit.Dir != "" {
			continue
		}
		whole = append(whole, unit)
	}
	if len(whole) != 0 {
		argv := append([]string{}, goPrefix...)
		for _, unit := range whole {
			argv = append(argv, strings.TrimPrefix(unit.Unit, "go:"))
		}
		planned = append(planned, Planned{Adapter: AdapterGo, Argv: argv, Env: goEnv, Units: whole})
	}
	shared := map[string]int{}
	swiftTargets := map[int][]string{}
	for _, unit := range m.Units {
		if unit.Shard != shard {
			continue
		}
		switch name := strings.TrimPrefix(unit.Unit, "declared:"); {
		case unit.Adapter == AdapterGo && unit.Dir != "":
			argv := append(append([]string{}, goPrefix...), "./...")
			env := append(append([]string{}, goEnv...), "GOWORK=off")
			planned = append(planned, Planned{Adapter: AdapterGo, Argv: argv, Dir: unit.Dir, Env: env, Units: []Unit{unit}})
		case unit.Adapter == AdapterGo && unit.Slice != SliceWhole:
			argv := append(append([]string{}, goPrefix...), unit.Flag, unit.Pattern, strings.TrimPrefix(unit.Unit, "go:"))
			if !contract.ArgvFits(argv) {
				argv = append(append([]string{}, goPrefix...), strings.TrimPrefix(unit.Unit, "go:"))
				unit.Reason = contract.ReasonArgvLimit
			}
			planned = append(planned, Planned{Adapter: AdapterGo, Argv: argv, Env: goEnv, Units: []Unit{unit}})
		case unit.Adapter == AdapterDeclared && strings.HasPrefix(unit.Unit, GradleUnitPrefix):
			// GMS-V0-011: every selected Gradle task runs in one Gradle
			// invocation; a declaration with no gradle member has no argv,
			// which Execute refuses.
			argv := []string{}
			if declared.Gradle != nil {
				argv = append(argv, declared.Gradle.Argv...)
			}
			if index, seen := shared[GradleUnitPrefix]; seen && len(argv) != 0 {
				planned[index].Argv = append(planned[index].Argv, strings.TrimPrefix(unit.Unit, GradleUnitPrefix))
				planned[index].Units = append(planned[index].Units, unit)
				continue
			}
			if len(argv) != 0 {
				argv = append(argv, strings.TrimPrefix(unit.Unit, GradleUnitPrefix))
				shared[GradleUnitPrefix] = len(planned)
			}
			planned = append(planned, Planned{Adapter: AdapterDeclared, Argv: argv, Env: []string{}, Units: []Unit{unit}})
		case unit.Adapter == AdapterDeclared && strings.HasPrefix(unit.Unit, SwiftPackageUnitPrefix):
			// STR-V0-8709: the package's whole `swift test`, unfiltered.
			directory := strings.TrimPrefix(unit.Unit, SwiftPackageUnitPrefix)
			argv := []string{}
			if declared.SwiftTargets != nil {
				argv = append(argv, declared.SwiftTargets.Argv...)
				if directory != "." {
					argv = append(argv, "--package-path", directory)
				}
			}
			planned = append(planned, Planned{Adapter: AdapterDeclared, Argv: argv, Env: []string{}, Units: []Unit{unit}})
		case unit.Adapter == AdapterDeclared && strings.HasPrefix(unit.Unit, SwiftTargetUnitPrefix):
			// STR-V0-8708: one `swift test` per package directory, filtered
			// to its selected targets; with no swiftTargets declared the argv
			// is empty, which Execute refuses.
			rest := strings.TrimPrefix(unit.Unit, SwiftTargetUnitPrefix)
			index := strings.LastIndex(rest, "/")
			directory, target := rest[:max(index, 0)], rest[index+1:]
			key := SwiftTargetUnitPrefix + directory
			if at, seen := shared[key]; seen && len(planned[at].Argv) != 0 {
				swiftTargets[at] = append(swiftTargets[at], target)
				planned[at].Argv[len(planned[at].Argv)-1] = swiftFilter(swiftTargets[at])
				planned[at].Units = append(planned[at].Units, unit)
				continue
			}
			argv := []string{}
			if declared.SwiftTargets != nil {
				argv = append(argv, declared.SwiftTargets.Argv...)
				if directory != "." {
					argv = append(argv, "--package-path", directory)
				}
				argv = append(argv, "--filter", swiftFilter([]string{target}))
				shared[key] = len(planned)
				swiftTargets[len(planned)] = []string{target}
			}
			planned = append(planned, Planned{Adapter: AdapterDeclared, Argv: argv, Env: []string{}, Units: []Unit{unit}})
		case unit.Adapter == AdapterDeclared && name == "go":
			argv := append(append([]string{"go", "test"}, goFlags...), "./...")
			planned = append(planned, Planned{Adapter: AdapterDeclared, Argv: argv, Env: goEnv, Units: []Unit{unit}})
		case unit.Adapter == AdapterDeclared:
			// A manifest unit the declaration no longer names has no argv;
			// Execute refuses it before discovery.
			argv, dir := []string{}, ""
			if entry, ok := declared.Command(name); ok {
				argv = append(argv, entry.Argv...)
			} else if command, instanceDir, _ := declared.InstanceCommand(name, root); command != nil {
				// A runner instance's full command runs from its root
				// (RNC-V1-013, RNC-V1-014).
				argv = command
				if instanceDir != "." {
					dir = instanceDir
				}
			}
			// AZU-V0-007: consumers declaring one runner, such as the
			// browser gate, run it once; each keeps its own unit outcome.
			key := fmt.Sprintf("%q %q", dir, argv)
			if index, seen := shared[key]; seen && len(argv) != 0 {
				planned[index].Units = append(planned[index].Units, unit)
				continue
			}
			shared[key] = len(planned)
			planned = append(planned, Planned{Adapter: AdapterDeclared, Argv: argv, Dir: dir, Env: []string{}, Units: []Unit{unit}})
		}
	}
	planned = append(planned, providerInvocations(m, declared, shard)...)
	return append(planned, contractInvocations(m, declared, shard, root)...)
}

// GoExecutor returns the environment entries, appended to the runner's own
// environment, and the go test flags of every go test invocation under
// profile: the declaration's, or the CI branch's. The typed-reach model reads
// its build configuration from the same pair (AFP-V0-2372).
func GoExecutor(profile string, declared Declared, root, confine string) (env, flags []string) {
	if profile == ProfileCI {
		return append([]string{"CORVINT_CONFINE_ROOT=" + root}, ciGoEnv...), append([]string{"-exec", confine}, ciGoFlags...)
	}
	return append([]string{}, declared.GoEnv...), append([]string{}, declared.GoFlags...)
}

// Runner executes one shard of a manifest.
type Runner struct {
	// Budget is the total wall-clock budget of one shard; zero selects the
	// profile default (ShardBudget).
	Budget   time.Duration
	Confine  string
	Declared Declared
	Environ  []string
	Errors   io.Writer
	Output   io.Writer
	// Recheck recomputes the source identity before each launch and after
	// the last (STR-V0-017).
	Recheck func(context.Context) (SourceIdentity, error)
	Root    string
	Tool    string
	// Universe is the planned Go universe the runner's own listing must
	// equal before any Go unit runs.
	Universe []string
	// now is the shard clock, time.Now unless a test fixes it.
	now func() time.Time
	// deadline binds a context to the shard deadline on the same clock as
	// now; context.WithDeadline unless a test drives a virtual clock.
	deadline func(context.Context, time.Time) (context.Context, context.CancelFunc)
	// adapters replaces AdapterManifests when a test sets it.
	adapters map[string]AdapterManifest
}

func (r *Runner) clock() time.Time {
	if r.now != nil {
		return r.now()
	}
	return time.Now()
}

func (r *Runner) withDeadline(ctx context.Context, deadline time.Time) (context.Context, context.CancelFunc) {
	if r.deadline != nil {
		return r.deadline(ctx, deadline)
	}
	return context.WithDeadline(ctx, deadline)
}

// errDiscoveryBudget is a probe refused because the shard budget ran out.
var errDiscoveryBudget = errors.New("the shard budget ran out before the probe")

// Execute runs shard of m and returns its receipt. A cancelled ctx kills the
// running group and launches nothing more; the receipt is then INCOMPLETE.
func (r *Runner) Execute(ctx context.Context, m Manifest, manifestDigest string, shard int) Receipt {
	receipt := NewReceipt(m, manifestDigest, shard, r.Tool)
	budget := r.ShardBudget(m)
	deadline := r.clock().Add(budget)
	planned := Invocations(m, r.Declared, shard, r.Root, r.Confine)
	// STR-V0-004: only an adapter with a registered capability manifest of
	// this version is discovered or launched.
	manifests := r.adapters
	if manifests == nil {
		manifests = AdapterManifests()
	}
	planned = refuseUnmanifested(&receipt, manifests, m, shard, planned)
	if len(planned) != 0 && !groupsSupported {
		receipt.Incomplete = append(receipt.Incomplete, "this platform cannot own and kill a process group; nothing ran")
		planned = nil
	}
	versions, failed := map[string][2]string{}, map[string]bool{}
	// Discovery spends the shard budget too (STR-V0-015): each probe is bound
	// by the shard deadline, and none starts after it.
	discoverCtx, cancelDiscover := r.withDeadline(ctx, deadline)
	defer cancelDiscover()
	_, goFlags := GoExecutor(m.RunnerProfile, r.Declared, r.Root, r.Confine)
	for _, invocation := range planned {
		key := runnerKey(invocation)
		if _, done := versions[key]; done || failed[key] {
			continue
		}
		if !r.clock().Before(deadline) {
			receipt.Incomplete = append(receipt.Incomplete, fmt.Sprintf("the shard's %s total budget ran out during runner discovery; nothing launched", budget))
			planned = nil
			break
		}
		if invocation.contract != nil && invocation.contract.refusal != "" {
			// RNC-V1-019: a selection the contract refused runs nothing and
			// leaves each of its tests NOT_RUN beside the reason.
			receipt.Incomplete = append(receipt.Incomplete, "contract "+invocation.contract.refusal)
			receipt.Invocations = append(receipt.Invocations, contractRecord(invocation, manifests))
			kept := []Planned{}
			for _, other := range planned {
				if other.contract != invocation.contract {
					kept = append(kept, other)
				}
			}
			planned = kept
			continue
		}
		if len(invocation.Argv) == 0 {
			receipt.Incomplete = append(receipt.Incomplete, invocation.Units[0].Unit+": "+DeclarationPath+" names no command for it")
			receipt.Invocations = append(receipt.Invocations, providerUnavailable(planned, key, manifests)...)
			planned = withoutRunner(planned, key)
			continue
		}
		invocation.goFlags = goFlags
		runner, version, universe, err := r.discover(discoverCtx, invocation, deadline)
		if err != nil && (errors.Is(err, errDiscoveryBudget) || (ctx.Err() == nil && discoverCtx.Err() != nil)) {
			// The budget ended this runner's discovery: no later probe or
			// adapter starts (V1-1311).
			receipt.Incomplete = append(receipt.Incomplete, fmt.Sprintf("%s: the shard's %s total budget ran out during runner discovery; nothing launched", key, budget))
			planned = nil
			break
		}
		if err != nil {
			failed[key] = true
			receipt.Incomplete = append(receipt.Incomplete, key+": "+err.Error())
			// STR-V0-8705: a provider that cannot be discovered leaves each
			// of its selected tests recorded NOT_RUN beside the reason.
			receipt.Invocations = append(receipt.Invocations, providerUnavailable(planned, key, manifests)...)
			receipt.Invocations = append(receipt.Invocations, contractUnavailable(planned, key, manifests)...)
			for _, other := range planned {
				// PYR-V1-006: a pytest instance that cannot be started names
				// the typed reason.
				if other.contract != nil && other.contract.request.Instance.Runner == testid.Pytest && runnerKey(other) == key {
					receipt.Incomplete = append(receipt.Incomplete, "contract "+other.Units[0].Slice+": "+contract.ReasonRunnerUnavailable+": "+err.Error())
				}
			}
			planned = withoutRunner(planned, key)
			continue
		}
		versions[key] = [2]string{runner, version}
		// AZU-V0-9923: the declared Go suite adds the hidden packages its
		// discovery listed, which ./... alone skips.
		for index := range planned {
			if len(universe.hidden) != 0 && declaredGoSuite(planned[index]) {
				planned[index].Argv = append(append([]string{}, planned[index].Argv...), universe.hidden...)
			}
		}
		if len(universe.excluded) != 0 {
			receipt.Excluded = withExcludedGo(receipt.Excluded, universe.excluded)
			var recorded []Invocation
			planned, recorded = withoutExcludedGo(planned, universe.excluded, manifests[AdapterGo].Profile, versions[key])
			receipt.Invocations = append(receipt.Invocations, recorded...)
		}
	}
	launched, drifted := false, false
	for _, invocation := range planned {
		if ctx.Err() != nil {
			receipt.Incomplete = append(receipt.Incomplete, "cancelled before every invocation launched")
			break
		}
		if !r.clock().Before(deadline) {
			receipt.Incomplete = append(receipt.Incomplete, fmt.Sprintf("the shard's %s total budget ran out before every invocation launched", budget))
			break
		}
		if reason := r.drift(ctx, m.Source); reason != "" {
			receipt.Incomplete = append(receipt.Incomplete, reason+" before an adapter launch; nothing further launched")
			drifted = true
			break
		}
		launched = true
		recorded, stop, unobserved := r.launch(ctx, invocation, versions[runnerKey(invocation)], budget, deadline)
		recorded.AdapterManifest = manifests[invocation.Adapter].Profile
		receipt.Invocations = append(receipt.Invocations, recorded)
		// A provider run that observed no usable result is INCOMPLETE, and
		// the other invocations still run (STR-V0-8705).
		receipt.Incomplete = append(receipt.Incomplete, unobserved...)
		if stop != "" {
			receipt.Incomplete = append(receipt.Incomplete, stop)
			break
		}
	}
	// The closing recheck also covers a shard that launched nothing, so an
	// empty or NOTHING run cannot pass over changed source.
	if !drifted {
		if reason := r.drift(context.WithoutCancel(ctx), m.Source); reason != "" {
			when := " after the last adapter launch"
			if !launched {
				when = " before the shard finished; nothing launched"
			}
			receipt.Incomplete = append(receipt.Incomplete, reason+when)
		}
	}
	receipt.CompletedAt = r.clock().UTC().Format(time.RFC3339Nano)
	stampTestIDs(receipt.Invocations, GoUnitDir(r.Root))
	return Finish(receipt, m)
}

// NewReceipt starts a shard receipt from its manifest.
func NewReceipt(m Manifest, manifestDigest string, shard int, tool string) Receipt {
	return Receipt{
		Base: m.Base, Checks: nonNil(m.Checks), Excluded: m.Excluded, LineNarrowed: m.LineNarrowed, GraphDigest: m.GraphDigest, Incomplete: nonNil(m.Incomplete),
		Invocations: []Invocation{}, ManifestDigest: manifestDigest, PartitionDigest: m.PartitionDigest,
		Placement: m.Placement, PlanDigest: m.PlanDigest, Profile: ReceiptProfile, Reason: m.Reason,
		Revision: m.Source.Head, RunnerProfile: m.RunnerProfile, Scope: m.Scope, ShardCount: m.ShardCount,
		ShardIndex: shard, Source: m.Source, SourceDigest: m.SourceDigest, Tool: tool, KillSwitch: m.KillSwitch,
	}
}

// Finish sets the result and summary and applies the receipt bound: any
// incomplete reason or unit without a terminal outcome is INCOMPLETE, then
// any failed outcome or nonzero exit is FAIL (STR-V0-009, STR-V0-010). A
// shard with excluded Go units is INCOMPLETE when no shard of the manifest has
// a Go unit to run; discovery proved the exclusions of the whole universe, not
// only of this shard (STR-V0-5802).
func Finish(receipt Receipt, m Manifest) Receipt {
	expected := map[string]bool{}
	for _, unit := range m.Units {
		if unit.Shard == receipt.ShardIndex {
			expected[unit.Key()] = true
		}
	}
	passed, failed, notRun, excluded := 0, false, 0, 0
	receipt.DurationInvalid = stampDurations(receipt.Invocations, receipt.DurationInvalid)
	for _, invocation := range receipt.Invocations {
		if invocation.Exit != 0 {
			failed = true
		}
		for _, outcome := range invocation.Outcomes {
			delete(expected, outcome.Unit+" "+outcome.Slice)
			switch outcome.Outcome {
			case OutcomePass, OutcomeNoTests:
				passed++
			case OutcomeNotRun:
				notRun++
			case OutcomeExcluded:
				excluded++
			default:
				failed = true
			}
		}
	}
	if notRun+len(expected) != 0 {
		receipt.Incomplete = append(receipt.Incomplete, fmt.Sprintf("%d execution units have no terminal outcome", notRun+len(expected)))
	}
	if excluded != 0 {
		if reason := untestedGo(m.Units, BuildExcludedGoUnits(receipt.Excluded)); reason != "" {
			receipt.Incomplete = append(receipt.Incomplete, reason)
		}
	}
	total := 0
	for _, unit := range m.Units {
		if unit.Shard == receipt.ShardIndex {
			total++
		}
	}
	switch {
	case len(receipt.Incomplete) != 0:
		receipt.Result = ResultIncomplete
	case failed:
		receipt.Result = ResultFail
	default:
		receipt.Result = ResultPass
	}
	where, untested := "; the full suite runs under make gate and the required CI checks", ""
	if excluded != 0 {
		untested = fmt.Sprintf("; %d excluded by build constraints, not tested", excluded)
	}
	switch receipt.Scope {
	case ScopeNarrowed:
		receipt.Summary = fmt.Sprintf("selected units passed: %d of %d", passed, total) + untested + where
	case ScopeFull:
		receipt.Summary = fmt.Sprintf("FULL units passed: %d of %d", passed, total) + untested
	default:
		receipt.Summary = "no execution unit selected" + where
	}
	if _, err := Encode(receipt); err != nil {
		for index := range receipt.Invocations {
			receipt.Invocations[index].Argv, receipt.Invocations[index].Outcomes = []string{}, []Outcome{}
			receipt.Invocations[index].Tests, receipt.Invocations[index].Untested = nil, nil
		}
		receipt.Incomplete = append(receipt.Incomplete, fmt.Sprintf(reasonDropped, MaxDocumentBytes))
		receipt.Result = ResultIncomplete
	}
	return receipt
}

// stampDurations gives every outcome a durationSource, NOT_MEASURED where the adapter measured no
// time (PTD-V1-001, PTD-V1-003), and lists each invalid one under DurationInvalid (PTD-V1-007).
// Invocation.ElapsedMilliseconds is never divided among the outcomes (PTD-V1-005).
func stampDurations(invocations []Invocation, invalid []string) []string {
	for index := range invocations {
		for at := range invocations[index].Outcomes {
			outcome := &invocations[index].Outcomes[at]
			if outcome.durationInvalid && !slices.Contains(invalid, outcome.Unit) {
				invalid = append(invalid, outcome.Unit)
			}
			if outcome.DurationSource == "" {
				outcome.DurationSource, outcome.DurationMs = testduration.NotMeasured, nil
			}
		}
	}
	return invalid
}

// runnerKey names the runner one invocation needs: the Go adapter, or the
// declared adapter's command name. Each is discovered once per shard. The
// declared Go suite is its own key, so its universe confirmation never
// depends on, or withdraws, another declared command that runs `go`
// (AZU-V0-9923).
func runnerKey(invocation Planned) string {
	if invocation.Dir != "" && (invocation.Adapter == AdapterDeclared || invocation.Adapter == AdapterContract) && len(invocation.Argv) != 0 {
		// A runner instance's command is looked up from its own root.
		return invocation.Adapter + " ./" + invocation.Dir + " " + commandName(invocation.Argv)
	}
	if invocation.Dir != "" {
		return invocation.Adapter + " ./" + invocation.Dir
	}
	if declaredGoSuite(invocation) {
		return invocation.Units[0].Unit
	}
	if invocation.Adapter == AdapterGo || len(invocation.Argv) == 0 {
		return invocation.Adapter
	}
	return invocation.Adapter + " " + commandName(invocation.Argv)
}

// commandName names the executable an argv starts: its first word, or for an
// `env NAME=VALUE… command` prefix (STR-V0-8708) the prefix through the
// command, since the assignments (PATH) choose which command env starts and
// two prefixed commands must not share one discovery.
func commandName(argv []string) string {
	if _, assignments, ok := envPrefixed(argv); ok {
		return strings.Join(argv[:2+len(assignments)], " ")
	}
	return argv[0]
}

func withoutRunner(planned []Planned, key string) []Planned {
	kept := []Planned{}
	for _, invocation := range planned {
		if runnerKey(invocation) != key {
			kept = append(kept, invocation)
		}
	}
	return kept
}

// drift names a source-identity difference, or "" when the bytes that
// execute are still the ones planned.
func (r *Runner) drift(ctx context.Context, planned SourceIdentity) string {
	current, err := r.Recheck(ctx)
	return DriftReason(planned, current, err)
}

// The incomplete reasons a reader of receipts tells apart (AGT-V1-014).
const (
	reasonDrift             = "source drift"
	reasonSourceUnavailable = "source identity unavailable ("
	reasonDropped           = "the receipt exceeded %d bytes; argv and outcomes dropped"
)

// DriftReason names a difference between the source identity a run was planned for and the one
// read later, or that it could not be read again (err). It is "" when the two are the same.
func DriftReason(planned, current SourceIdentity, err error) string {
	switch {
	case err != nil:
		return reasonSourceUnavailable + err.Error() + ")"
	case !reflect.DeepEqual(current, planned):
		return reasonDrift
	}
	return ""
}

// SourceDrifted reports whether the incomplete reasons of a receipt say that its tests may have
// run on other bytes than the source identity it names.
func SourceDrifted(incomplete []string) bool {
	return slices.ContainsFunc(incomplete, func(reason string) bool {
		return strings.HasPrefix(reason, reasonDrift) || strings.HasPrefix(reason, reasonSourceUnavailable)
	})
}

// OutcomesDropped reports whether the incomplete reasons of a receipt say that it was stored
// without its outcomes, because it was too large with them.
func OutcomesDropped(incomplete []string) bool {
	return slices.Contains(incomplete, fmt.Sprintf(reasonDropped, MaxDocumentBytes))
}

// discover captures the runner and its exact version before execution, and
// for the Go adapter checks that `go list ./...` plus explicit hidden
// packages is the planned universe (STR-V0-004). The declared Go suite
// confirms the same universe, or, with no plan, that no hidden Go source
// exists (AZU-V0-9923); it returns the hidden patterns its argv adds and the
// planned packages build constraints exclude whole (STR-V0-5802). A
// declared command is probed by its own name: `go` answers
// `go env GOVERSION`, anything else `--version`. A declared argv[0] with a
// path separator is a repository-relative path (STR-V0-003: commands run
// from the repository root), so it is resolved against Root, never against
// the caller's working directory; a bare name is looked up on PATH.
func (r *Runner) discover(ctx context.Context, invocation Planned, deadline time.Time) (string, string, goUniverse, error) {
	// The probes run with the launch's cache (STR-V0-174), so a declared
	// cache the caller replaced cannot fail discovery first.
	name, versionArgs, env := invocation.Argv[0], []string{"--version"}, GoCacheOverride(invocation.Env, r.Environ)
	probed := name
	inner, assignments, prefixed := envPrefixed(invocation.Argv)
	if prefixed {
		probed = inner
	}
	if probed == "go" {
		versionArgs = []string{"env", "GOVERSION"}
	}
	if prefixed {
		// An `env NAME=VALUE… swift test` prefix (STR-V0-8708) is probed
		// through env, which starts the command under its assignments as the
		// launch does, PATH included: BSD env has no --version of its own.
		versionArgs = append(append(append([]string{}, assignments...), inner), versionArgs...)
	}
	lookup := name
	if strings.Contains(name, "/") && !filepath.IsAbs(name) {
		root, err := filepath.Abs(r.Root)
		if err != nil {
			return "", "", goUniverse{}, fmt.Errorf("runner %s not found: %v", name, err)
		}
		// A runner instance's command (RNC-V1-014) runs from its root, so
		// its relative argv[0] (bin/rails) is resolved there.
		lookup = filepath.Join(root, filepath.FromSlash(invocation.Dir), name)
	}
	runner, err := exec.LookPath(lookup)
	if err != nil {
		return "", "", goUniverse{}, fmt.Errorf("runner %s not found", name)
	}
	output, err := r.probe(ctx, deadline, runner, invocation.Dir, env, versionArgs...)
	version, _, _ := strings.Cut(strings.TrimSpace(string(output)), "\n")
	if errors.Is(err, errDiscoveryBudget) {
		return "", "", goUniverse{}, err
	}
	if err != nil || version == "" {
		return "", "", goUniverse{}, errors.New("runner version cannot be read")
	}
	var universe goUniverse
	switch {
	case invocation.Adapter == AdapterGo && invocation.Dir != "":
		// A nested module's packages are not indexed (STR-V0-064): the
		// listing must succeed, and the root universe is not its own.
		_, err = r.probe(ctx, deadline, runner, invocation.Dir, env, "list", "./...")
		if err != nil && !errors.Is(err, errDiscoveryBudget) {
			err = errors.New("go list ./... failed in " + invocation.Dir + "; the nested module cannot be confirmed")
		}
	case invocation.Adapter == AdapterGo:
		universe, err = r.confirmUniverse(ctx, deadline, runner, env, invocation.goFlags)
	case declaredGoSuite(invocation):
		universe, err = r.confirmDeclaredGo(ctx, deadline, runner, env, invocation.goFlags)
	}
	if err != nil {
		return "", "", goUniverse{}, err
	}
	return runner, version, universe, nil
}

// envPrefixed reports whether argv starts with a bare `env` followed only by
// NAME=VALUE assignments and then a command, and returns that command and
// the assignments. An env option (-i, -u) or a missing command is not a
// plain prefix, so it reports false and env itself is probed.
func envPrefixed(argv []string) (string, []string, bool) {
	if len(argv) < 2 || argv[0] != "env" {
		return "", nil, false
	}
	for index, word := range argv[1:] {
		if strings.HasPrefix(word, "-") {
			return "", nil, false
		}
		if name, _, assignment := strings.Cut(word, "="); !assignment || name == "" {
			return word, argv[1 : 1+index], true
		}
	}
	return "", nil, false
}

// declaredGoSuite reports the declaration's typed `go test ./...` full suite,
// the `declared:go` unit (STR-V0-006).
func declaredGoSuite(invocation Planned) bool {
	return invocation.Adapter == AdapterDeclared && len(invocation.Units) == 1 && invocation.Units[0].Unit == "declared:go"
}

// hiddenGoPatterns is what `go list` and `go test` need beside ./..., which
// skips dot and underscore directories. Once the universe indexes a CI helper
// (AZU-V0-9920), each child directory of .github is one ./.github/<child>/...
// pattern, enumerated independently of the plan so an unplanned helper is
// listed too, within the graph's skipped-directory, testdata and
// nested-module boundaries; even ./.github/... skips its dot-named root, so an
// indexed .github package is ./.github itself. Every indexed dot or
// underscore package is named explicitly (AZU-V0-005). The root Go adapter's
// discovery and the declared Go suite share it (AZU-V0-9923).
func hiddenGoPatterns(root string, universe []string) ([]string, error) {
	var patterns []string
	if slices.ContainsFunc(universe, func(pkg string) bool { return strings.Contains(pkg, "/.github/") || strings.HasSuffix(pkg, "/.github") }) {
		// An absent directory adds no pattern; the explicit listing below
		// still refuses its planned packages.
		children, err := os.ReadDir(filepath.Join(root, ".github"))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		for _, child := range children {
			name := child.Name()
			if !child.IsDir() || strings.HasPrefix(name, ".") || affected.SkippedDirectories[name] || name == "testdata" {
				continue
			}
			// FilesUnder skips these directories, and the graph gives a nested
			// go.mod its own module boundary. A recursive pattern rooted at
			// that boundary is outside the root module.
			if _, err := os.Lstat(filepath.Join(root, ".github", name, "go.mod")); err == nil {
				continue
			} else if !errors.Is(err, os.ErrNotExist) {
				return nil, err
			}
			patterns = append(patterns, "./.github/"+name+"/...")
		}
		if slices.ContainsFunc(universe, func(pkg string) bool { return strings.HasSuffix(pkg, "/.github") }) {
			patterns = append(patterns, "./.github")
		}
	}
	for _, pkg := range universe {
		for _, part := range strings.Split(pkg, "/") {
			if strings.HasPrefix(part, ".") || strings.HasPrefix(part, "_") {
				patterns = append(patterns, pkg)
				break
			}
		}
	}
	return patterns, nil
}

// confirmUniverse lists ./... plus the hidden patterns at the repository root,
// under the build flags of the tests, and validates the complete planned Go
// universe; go list reports a package matched twice once. go list ./... omits
// a package whose every Go file a build constraint excludes, and refuses one
// named explicitly, so a planned package it does not list is accepted only
// when the toolchain itself proves that exclusion (STR-V0-5802). It returns
// the hidden patterns it listed and the excluded packages.
func (r *Runner) confirmUniverse(ctx context.Context, deadline time.Time, runner string, env, flags []string) (goUniverse, error) {
	unconfirmed := errors.New("go list ./... failed; the Go universe cannot be confirmed")
	hidden, err := hiddenGoPatterns(r.Root, r.Universe)
	if err != nil {
		return goUniverse{}, unconfirmed
	}
	buildFlags, _ := goBuildFlags(flags)
	list := func() ([]byte, error) {
		args := append(append([]string{"list"}, buildFlags...), "./...")
		return r.probe(ctx, deadline, runner, "", env, append(args, hidden...)...)
	}
	listed, err := list()
	if err != nil && !errors.Is(err, errDiscoveryBudget) && len(hidden) != 0 {
		// An excluded hidden package is named explicitly, which go list
		// refuses: list again without the proved ones.
		named := slices.DeleteFunc(slices.Clone(hidden), func(pattern string) bool { return strings.HasPrefix(pattern, "./") })
		excluded, proofErr := r.excludedGoPackages(ctx, deadline, runner, env, flags, named)
		if proofErr != nil {
			return goUniverse{}, proofErr
		}
		if len(excluded) != 0 {
			for pkg, dir := range excluded {
				hidden = slices.DeleteFunc(hidden, func(pattern string) bool { return pattern == pkg || pattern == dir })
			}
			listed, err = list()
		}
	}
	if errors.Is(err, errDiscoveryBudget) {
		return goUniverse{}, err
	}
	if err != nil {
		return goUniverse{}, unconfirmed
	}
	packages := strings.Fields(string(listed))
	_, unlisted := universeDifference(packages, r.Universe)
	excluded, err := r.excludedGoPackages(ctx, deadline, runner, env, flags, unlisted)
	if err != nil {
		return goUniverse{}, err
	}
	proved := slices.Sorted(maps.Keys(excluded))
	unplanned, unlisted := universeDifference(append(packages, proved...), r.Universe)
	if len(unplanned)+len(unlisted) != 0 {
		return goUniverse{}, fmt.Errorf("go list ./... differs from the planned Go universe: %d unplanned %s, %d unlisted %s",
			len(unplanned), firstOf(unplanned), len(unlisted), firstOf(unlisted))
	}
	return goUniverse{hidden: hidden, excluded: proved}, nil
}

// confirmDeclaredGo confirms what the declared Go suite's `go test ./...`
// runs (AZU-V0-9923). With a planned universe it is the root Go adapter's
// listing and validation, and the suite adds the same hidden patterns. With
// no plan there is no universe (Runner.Universe is nil), so the Go plugin's
// own hidden-source walk must find no Go source below a dot or underscore
// directory; otherwise the hidden tests cannot be confirmed and nothing runs
// for the suite, never a PASS that skipped them.
func (r *Runner) confirmDeclaredGo(ctx context.Context, deadline time.Time, runner string, env, flags []string) (goUniverse, error) {
	if r.Universe != nil {
		return r.confirmUniverse(ctx, deadline, runner, env, flags)
	}
	root, err := filepath.Abs(r.Root)
	var hidden []string
	if err == nil {
		hidden, err = golang.HiddenSourcePaths(affected.DiskSourceContext(ctx, root))
	}
	const unconfirmed = "no plan gave a Go universe, and go test ./... skips dot and underscore directories"
	if err != nil {
		return goUniverse{}, fmt.Errorf("%s: the Go source below them cannot be confirmed (%v)", unconfirmed, err)
	}
	if len(hidden) != 0 {
		return goUniverse{}, fmt.Errorf("%s: the Go source below them cannot be confirmed without the graph (%d files, first %s)", unconfirmed, len(hidden), hidden[0])
	}
	return goUniverse{}, nil
}

// workDir is the directory an invocation runs from: the repository root, or
// a nested-module directory below it (STR-V0-064).
func (r *Runner) workDir(dir string) string {
	if dir == "" {
		return r.Root
	}
	return filepath.Join(r.Root, filepath.FromSlash(dir))
}

// probe runs one discovery command within the remaining shard budget; none
// starts once the shard deadline has passed (STR-V0-015).
func (r *Runner) probe(ctx context.Context, deadline time.Time, runner, dir string, env []string, args ...string) ([]byte, error) {
	if !r.clock().Before(deadline) {
		return nil, errDiscoveryBudget
	}
	probeCtx, cancel := context.WithTimeout(ctx, discoverDeadline)
	defer cancel()
	cmd := exec.CommandContext(probeCtx, runner, args...)
	cmd.Dir, cmd.Env, cmd.WaitDelay = r.workDir(dir), append(append([]string{}, r.Environ...), env...), 5*time.Second
	ownGroup(cmd)
	var stdout bytes.Buffer
	cmd.Stdout = &limitedBuffer{buffer: &stdout, remaining: MaxDocumentBytes * 8}
	err := cmd.Run()
	killGroup(cmd)
	return stdout.Bytes(), err
}

// universeDifference returns the listed packages the plan lacks and the
// planned packages the listing lacks, each sorted.
func universeDifference(listed, planned []string) (extra, missing []string) {
	want := map[string]bool{}
	for _, pkg := range planned {
		want[pkg] = true
	}
	got := map[string]bool{}
	for _, pkg := range listed {
		got[pkg] = true
		if !want[pkg] {
			extra = append(extra, pkg)
		}
	}
	for _, pkg := range planned {
		if !got[pkg] {
			missing = append(missing, pkg)
		}
	}
	sort.Strings(extra)
	sort.Strings(missing)
	return extra, missing
}

func firstOf(values []string) string {
	if len(values) == 0 {
		return "[]"
	}
	if len(values) > 3 {
		return fmt.Sprintf("%v...", values[:3])
	}
	return fmt.Sprintf("%v", values)
}

// launch runs one invocation in its own process group until the shard's
// deadline and returns what the receipt records, plus a reason to stop
// launching when the budget or a cancellation ended it, plus the reasons a
// provider run that finished is still INCOMPLETE (STR-V0-8705).
func (r *Runner) launch(ctx context.Context, planned Planned, identity [2]string, budget time.Duration, deadline time.Time) (Invocation, string, []string) {
	runCtx, cancel := r.withDeadline(ctx, deadline)
	defer cancel()
	plannedEnv := GoCacheOverride(planned.Env, r.Environ)
	env := append(append([]string{}, r.Environ...), plannedEnv...)
	envDigest, _ := Digest(env)
	recorded := Invocation{
		Adapter: planned.Adapter, Argv: planned.Argv, Dir: planned.Dir, Env: nonNil(plannedEnv), EnvDigest: envDigest,
		Exit: -1, Outcomes: []Outcome{}, Runner: identity[0], Version: identity[1],
	}
	argv := planned.Argv
	report := ""
	if planned.contract != nil {
		// RNC-V1-019: the planned argv is derived again with a fresh
		// private report file in place of ContractReportPlaceholder.
		contractRecorded := contractRecord(planned, nil)
		recorded.Instance, recorded.Tier, recorded.Exact, recorded.ExactReason = contractRecorded.Instance, contractRecorded.Tier, contractRecorded.Exact, contractRecorded.ExactReason
		command, path, cleanup, err := contractLaunch(planned.contract)
		defer cleanup()
		if err != nil {
			recorded.Outcomes = notRun(planned.Units)
			return recorded, "", []string{"contract " + recorded.Instance + ": the machine report file cannot be prepared: " + err.Error() + "; its selected tests are NOT_RUN"}
		}
		command = pytestArguments(runCtx, planned.contract, command, r.Root, env, path)
		exact := command.Exact
		recorded.Tier, recorded.Exact, recorded.ExactReason = command.Tier, &exact, command.Reason
		// The environment is the re-derived command's, so the placeholder
		// report path never reaches the runner or the receipt.
		argv, report = command.Argv, path
		plannedEnv = GoCacheOverride(command.Env, r.Environ)
		env = append(append([]string{}, r.Environ...), plannedEnv...)
		recorded.Argv, recorded.Env = argv, nonNil(plannedEnv)
		recorded.EnvDigest, _ = Digest(env)
	}
	recorded.Settings = r.runSettings(runCtx, deadline, argv, planned.Dir, identity[0], plannedEnv)
	cmd := exec.CommandContext(runCtx, identity[0], argv[1:]...)
	cmd.Dir, cmd.Env, cmd.Stderr, cmd.WaitDelay = r.workDir(planned.Dir), env, r.Errors, 10*time.Second
	ownGroup(cmd)
	stdout, sink := io.Pipe()
	cmd.Stdout = sink
	started := time.Now()
	if err := cmd.Start(); err != nil {
		recorded.Outcomes = notRun(planned.Units)
		return recorded, "an adapter could not start: " + err.Error(), nil
	}
	// The adapter's exit ends its output: a background process that still
	// holds the pipe is given WaitDelay, then killed with the group, instead
	// of holding the shard until its budget runs out.
	exited := make(chan struct{})
	go func() {
		defer close(exited)
		_ = cmd.Wait()
		killGroup(cmd)
		_ = sink.Close()
	}()
	var events GoEvents
	var document providerCapture
	var pytestOut *pytestOutput
	switch {
	case planned.Adapter == AdapterGo:
		events = ReadGoEvents(stdout, r.Output)
	case planned.Adapter == AdapterProvider:
		// The receipt document is read, not echoed: providerOutcomes writes
		// the summary and the failing tests it names.
		_, _ = io.Copy(&document, stdout)
	case planned.contract != nil && planned.contract.request.Instance.Runner == testid.Pytest:
		// PYR-V1-006, PYR-V1-008: pytest's output is passed through and
		// read for its session header and a deselected count.
		pytestOut = &pytestOutput{out: r.Output}
		_, _ = io.Copy(pytestOut, stdout)
		pytestOut.flush()
	default:
		_, _ = io.Copy(r.Output, stdout)
	}
	_ = stdout.Close()
	<-exited
	recorded.ElapsedMilliseconds = time.Since(started).Milliseconds()
	if cmd.ProcessState != nil {
		recorded.Exit = cmd.ProcessState.ExitCode()
	}
	stop := ""
	switch {
	case ctx.Err() != nil:
		stop = "cancelled while an adapter ran; its process group was killed"
	case runCtx.Err() != nil:
		stop = fmt.Sprintf("the shard exceeded its %s total budget while an adapter ran; its process group was killed", budget)
	}
	if planned.contract != nil {
		if stop != "" {
			recorded.Outcomes = notRun(planned.Units)
			return recorded, stop, nil
		}
		outcomes, run, unobserved := contractOutcomes(planned, r.Root, report, nil, r.Output)
		recorded.Outcomes, recorded.Tests = outcomes, run.Results
		if pytestOut != nil {
			unobserved = append(unobserved, pytestRecord(r.Root, &recorded, identity[1], pytestOut)...)
		}
		if !run.Exact {
			exact := false
			recorded.Exact = &exact
			recorded.ExactReason = strings.TrimPrefix(recorded.ExactReason+"; ", "; ") + "the report named a test more than once: " + firstOf(run.Duplicates)
		}
		return recorded, stop, unobserved
	}
	if planned.Adapter == AdapterProvider {
		var unobserved []string
		if recorded.Outcomes = notRun(planned.Units); stop == "" {
			recorded.Outcomes, recorded.Selection, unobserved = providerResult(planned, recorded.Exit, &document, r.Output)
		}
		return recorded, stop, unobserved
	}
	for _, unit := range planned.Units {
		outcome := OutcomeNotRun
		var timed *testduration.Measure
		switch {
		case planned.Adapter == AdapterGo && unit.Dir != "":
			if stop == "" {
				outcome = moduleOutcome(events.packages, recorded.Exit)
			}
		case planned.Adapter == AdapterGo:
			pkg := strings.TrimPrefix(unit.Unit, "go:")
			if value, ok := events.packages[pkg]; ok {
				outcome = value
				measure := testduration.Missing()
				if seconds, ok := events.elapsed[pkg]; ok {
					measure = testduration.FromSeconds(seconds, testduration.SourceGo)
				}
				timed = &measure
			}
		case stop == "" && recorded.Exit == 0:
			outcome = OutcomePass
		case stop == "":
			outcome = OutcomeFail
		}
		recorded.Outcomes = append(recorded.Outcomes, timedOutcome(Outcome{Outcome: outcome, Slice: unit.Slice, Unit: unit.Unit}, timed))
	}
	if planned.Adapter == AdapterGo {
		recorded.Untested = untested(recorded.Outcomes, func(id string) bool {
			if slices.ContainsFunc(planned.Units, func(unit Unit) bool { return unit.Unit == id && unit.Dir != "" }) {
				return len(events.ran) != 0
			}
			return events.ran[strings.TrimPrefix(id, "go:")]
		})
	}
	return recorded, stop, nil
}

// timedOutcome records a Go package unit's reported time (PTD-V1-002): the package-level Elapsed
// of go test -json, which covers the package's tests and is marked file because it is not one
// test's (PTD-V1-004). It is never the launch's ElapsedMilliseconds, which includes the build
// (PTD-V1-005). A nil measure leaves the outcome for stampDurations: a declared suite, a nested
// module folding many packages, or a unit with no terminal event is NOT_MEASURED.
func timedOutcome(outcome Outcome, measure *testduration.Measure) Outcome {
	if measure == nil {
		return outcome
	}
	outcome.DurationGranularity = testduration.GranularityFile
	outcome.DurationMs, outcome.DurationSource, outcome.durationInvalid = measure.Milliseconds, measure.Source, measure.Invalid
	return outcome
}

// moduleOutcome folds a nested module's per-package outcomes into its one
// unit's outcome (STR-V0-064): the first failing package outcome in
// BUILD_FAILED, TIMED_OUT, FAIL order; else FAIL for a nonzero exit; else
// PASS when some package passed and NO_TESTS when none did.
func moduleOutcome(packages map[string]string, exit int) string {
	seen := map[string]bool{}
	for _, value := range packages {
		seen[value] = true
	}
	for _, failing := range []string{OutcomeBuildFailed, OutcomeTimedOut, OutcomeFail} {
		if seen[failing] {
			return failing
		}
	}
	switch {
	case exit != 0:
		return OutcomeFail
	case seen[OutcomePass]:
		return OutcomePass
	}
	return OutcomeNoTests
}

func notRun(units []Unit) []Outcome {
	outcomes := make([]Outcome, 0, len(units))
	for _, unit := range units {
		outcomes = append(outcomes, Outcome{Outcome: OutcomeNotRun, Slice: unit.Slice, Unit: unit.Unit})
	}
	return outcomes
}

// testEvent is the part of one test2json event the adapter reads. Elapsed is the seconds a
// terminal event reports, the package's own on its package-level event (PTD-V1-002).
type testEvent struct {
	Action      string
	Elapsed     *float64
	FailedBuild string
	Output      string
	Package     string
	Test        string
}

const maxEventLine = 1 << 20

// parseTestEvents streams `go test -json` output text to out and returns
// each package's terminal outcome. A line that is not an event passes
// through; an overlong line passes through unparsed, so a terminal event it
// held is missing and its unit stays NOT_RUN.
func parseTestEvents(stream io.Reader, out io.Writer) map[string]string {
	outcomes, _ := parseTestEventsTimed(stream, out)
	return outcomes
}

// parseTestEventsTimed is parseTestEvents that also returns each package's reported Elapsed
// seconds from its terminal package-level event, absent when the event carried none.
func parseTestEventsTimed(stream io.Reader, out io.Writer) (map[string]string, map[string]float64) {
	events := ReadGoEvents(stream, out)
	return events.packages, events.elapsed
}

// ReadGoEvents reads a `go test -json` stream to its end with the parser the Go adapter of
// `corvint test` uses (PTD-V1-002, PTD-V1-003). out receives the output that adapter echoes.
func ReadGoEvents(stream io.Reader, out io.Writer) GoEvents {
	outcomes := map[string]string{}
	elapsed := map[string]float64{}
	ran := map[string]bool{}
	timedOut := map[string]bool{}
	reader := bufio.NewReaderSize(stream, maxEventLine)
	overlong := false
	for {
		line, err := reader.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			_, _ = out.Write(line)
			overlong = true
			continue
		}
		if len(line) != 0 && !overlong {
			var event testEvent
			if json.Unmarshal(line, &event) != nil || event.Action == "" {
				_, _ = out.Write(line)
			} else {
				_, _ = io.WriteString(out, event.Output)
				if strings.Contains(event.Output, "panic: test timed out") && event.Package != "" {
					timedOut[event.Package] = true
				}
				if event.Action == "run" && event.Test != "" && event.Package != "" {
					ran[event.Package] = true
				}
				if event.Test == "" && event.Package != "" {
					switch event.Action {
					case "pass":
						outcomes[event.Package] = OutcomePass
					case "skip":
						outcomes[event.Package] = OutcomeNoTests
					case "fail":
						switch {
						case event.FailedBuild != "":
							outcomes[event.Package] = OutcomeBuildFailed
						case timedOut[event.Package]:
							outcomes[event.Package] = OutcomeTimedOut
						default:
							outcomes[event.Package] = OutcomeFail
						}
					}
					// PTD-V1-003: only a package whose tests ran (PASS, FAIL, TIMED_OUT) has a
					// measured time; a build failure or a package with no tests is NOT_MEASURED.
					switch outcomes[event.Package] {
					case OutcomePass, OutcomeFail, OutcomeTimedOut:
						if event.Elapsed != nil && (event.Action == "pass" || event.Action == "fail") {
							elapsed[event.Package] = *event.Elapsed
						}
					default:
						delete(elapsed, event.Package)
					}
				}
			}
		} else if len(line) != 0 {
			_, _ = out.Write(line)
		}
		overlong = false
		if err != nil {
			return GoEvents{packages: outcomes, elapsed: elapsed, ran: ran}
		}
	}
}

// limitedBuffer keeps at most remaining bytes and then fails the write.
type limitedBuffer struct {
	buffer    *bytes.Buffer
	remaining int
}

func (w *limitedBuffer) Write(p []byte) (int, error) {
	if len(p) > w.remaining {
		return 0, errors.New("probe output limit exceeded")
	}
	w.remaining -= len(p)
	return w.buffer.Write(p)
}

// swiftFilter is the anchored `swift test --filter` pattern of SwiftPM test
// targets (STR-V0-8708): SwiftPM names XCTest cases `Target.Case/test` and
// Swift Testing tests `Target.Suite/test()`, so `^(A|B)\.` runs every test
// of A and B in both frameworks and no other target's.
func swiftFilter(targets []string) string {
	quoted := make([]string, len(targets))
	for i, target := range targets {
		quoted[i] = regexp.QuoteMeta(target)
	}
	return "^(" + strings.Join(quoted, "|") + ")\\."
}

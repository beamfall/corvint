package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Beamfall/corvint/internal/appflows"
	"github.com/Beamfall/corvint/internal/extevidence"
	"github.com/Beamfall/corvint/internal/gateselect"
	"github.com/Beamfall/corvint/internal/gokernel"
	"github.com/Beamfall/corvint/internal/gradlemodules"
	"github.com/Beamfall/corvint/internal/langplugin"
	"github.com/Beamfall/corvint/internal/linecov"
	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/golang"
	"github.com/Beamfall/corvint/internal/liveverify/affected/swift"
	"github.com/Beamfall/corvint/internal/runevidence"
	"github.com/Beamfall/corvint/internal/sessiontest"
	"github.com/Beamfall/corvint/internal/testid"
	"github.com/Beamfall/corvint/internal/testinventory"
	"github.com/Beamfall/corvint/internal/testrunner/contract"
	"github.com/Beamfall/corvint/internal/testrunner/killswitch"
)

const testHelp = `Run the affected test set (experimental, STR-V0).

Usage:
  corvint [--root PATH] test --base FULL_COMMIT_ID [--shard I/N]
    [--placement universe|balanced|measured [--shard-plan PATH]]
    [--profile local|ci [--confine PATH]] [--go-parallel N] [--line-index FILE]
    [--format json] [--dry-run [--summary|--full|--pins]] [--manifest PATH] [--receipt PATH]
    [--accept-stale-binary]
  corvint test --base FULL_COMMIT_ID --placement measured --shard-plan PATH
    --plan-digest DIGEST --runner NAME [--shard I/N] [--receipt PATH]
    [--accept-stale-binary]
  corvint test verify-shards --manifest PATH RECEIPT...
  corvint test shards --count N --files PATH [--durations PATH]... [--runs K]
      [--test-slices PATH --split-allow PATH]
  corvint test reuse record (--outcomes PATH... | --go-test-json PATH)
      --argv WORDS [--confine PATH] [--harness PATH]...
      [--source-kind main|pull_request|local]
      [--pull-request N] [--run-id ID] [--run-attempt N] --out PATH
  corvint test reuse decide --argv WORDS [--confine PATH] [--records PATH]...
      [--harness PATH]... [--trust KIND[,KIND]] [--pull-request N]
      [--packages PATH] [--out PATH] [--run-list PATH]

--format json explicitly selects JSON, including for a local dry run; it cannot
combine with --summary or --pins. Example: corvint test --base HEAD --dry-run --format json.

--base takes a full commit id, an unambiguous prefix or a revision such as
HEAD~1, resolved once to the full id the manifest records (TSP-V0-720).

--accept-stale-binary (AFP-V0-9730) runs or plans with a binary whose Go
source differs from this checkout's HEAD (self-binary-stale, AFP-V0-846),
carrying the degradation on stderr instead of refusing. Without it such a
binary exits 2 with a fix: line, because its selection may be narrower than
this checkout's own build gives; rebuild (go install ./cmd/corvint) or run
go run ./cmd/corvint test ... instead. Example: corvint test --base HEAD~1
--dry-run --accept-stale-binary.

--line-index FILE (experimental, GLS-V0-020) narrows a NARROWED run by the
per-test line coverage index FILE, as corvint affected --line-index decides,
under the runner identity of the profile's Go environment (ci: -race): a
package no kept test reaches leaves the run and is listed in excluded, one
whose changed lines no test executed builds and vets only (-run ^$), and one
some tests reach runs those, joined with any slice below. FULL, a FALLBACK
or SHADOW selection and whole packages are unchanged. Unqualified selectors
retain SHADOW plans; exclusion requires matching qualification. The manifest records
lineIndex. Example: corvint test --base "$(git merge-base HEAD origin/main)"
--line-index linecov.idx --dry-run --summary

Plans in process as corvint affected --base does, adds the AFP-V0-012
attribution, and runs the selected Go packages on the unchanged
.github/cishards complete-universe partition with the Go environment and
flags declared in .corvint/test-commands.json (ci: the full CI branch's).
Any fallback condition runs FULL and prints corvint-test: FALLBACK
<reason>. A language with no adapter runs the full command that file
declares (ci: reports it as still required, not run), runs nothing when
it declares {"none": reason}, and otherwise runs the full command of each
runner instance the tree declares (RNC-V1-013): its "instances" entry
("pytest@services/a"), else its "runners" entry ("pytest"), else the
built-in default, printed as corvint-test: DEFAULT; with no instance it is
INCOMPLETE. Without the file, Go runs go test with no declared environment
or flags when the tree has a go.mod. A malformed file exits 2 and runs
nothing. Corvint's own repository still reads
.github/cishards/test-commands.json, with a notice, while
.corvint/test-commands.json is absent; no other repository reads it, and
there corvint-test: IGNORED names it and corvint-test: MIGRATE states the
move (STR-V0-8740): mkdir -p .corvint && mv
.github/cishards/test-commands.json .corvint/test-commands.json
Example: {"profile": "corvint-test-commands/0", "runners": {"pytest":
["uv", "run", "pytest"]}}. The budget covers the whole shard: 6h local,
60m ci.
When that file's "providers" member declares a corvint-js-test-provider
command for vitest or playwright, the local profile runs each selected
Vitest or Playwright test file through it (adapter "provider") and records
its outcome beside the Go ones; a provider that is missing, refuses or
reports no usable result leaves those tests NOT_RUN with the reason and
the run INCOMPLETE (exit 3), never PASS (STR-V0-8701 to STR-V0-8707).
A Vitest run is limited to the selected files; when the provider cannot
show that only they ran it runs the whole suite and the receipt's
"selection" member says why (STR-V0-8760 to STR-V0-8764).
Example: "providers": {"vitest": ["corvint-js-test-provider", "unit",
"--dir", "web"]}.
When that file's "swiftTargets" member names a swift test prefix and the
file also declares a swift command, the local profile runs each selected
SwiftPM test target as one swift test per package directory with
--package-path and an anchored --filter; an Xcode target, a Package.swift
change or any whole-suite cause runs the swift command (STR-V0-8708).
Example: "swiftTargets": {"argv": ["swift", "test"]}.
Otherwise, in the local profile, a selected Vitest, Jest, Playwright, pytest
or RSpec test file of a language the file declares no command for runs
through the compiled-in runner contract (adapter "contract", RNC-V1-019):
the instance's full command narrowed to the selected files, run from the
instance root, which writes its machine report to a private file; the
receipt records the instance, tier, exact flag and one outcome and duration
per canonical test ID, and a selected test the report does not answer is
NOT_RUN (exit 3). An instance whose committed inventory record is absent,
stale or unreadable, and Minitest, run their full command instead, with the
reason. Each run prints corvint-test: CONTRACT INSTANCE tier=T exact=B.
CORVINT_SELECTION=full runs every runner's full command, and
full:RUNNER[,RUNNER] does so for each named runner on every instance,
printed as corvint-test: KILL-SWITCH; any other non-empty value exits 2
with kill-switch-value-unknown and runs nothing (RNC-V1-008).
Example: CORVINT_SELECTION=full:jest corvint test --base HEAD~1.
A Go package selected only because its own test files changed runs just
the Test, Example and Fuzz functions those files declare (-run, slice
"selected" in the manifest) when no unchanged test file of the package
uses a name a changed one declares, no changed file declares init or
TestMain or initializes a variable with a call, and no other dirty path
reaches the package; otherwise it runs whole and the manifest unit's
"reason" names the missing proof (STR-V0-063).
A Go package selected only because its own non-test .go files changed runs
just the test functions that can reach the changed functions (-run, or
-run ^$ to build and vet only when none can) when only receiver-less
functions changed, none is used other than called, package initialization
does not reach them and they reach no package variable; otherwise it runs
whole with the missing proof named (TSP-V0-006, experimental).
--placement balanced (experimental) spreads a narrowed run's own units
over the shards by the cost table; FULL keeps the universe partition. It
executes only in the local profile (ci: --dry-run only), and a sharded run
needs every shard to match one --manifest from a --dry-run.
--placement measured (experimental, local execution only, like balanced)
puts each Go package whole, or each of its planned test slices, on the shard
a --shard-plan assigns it; a plan for another shard count or one that omits
a run-set package is INCOMPLETE. An unreadable plan is
test-shard-plan-unreadable before any Git work.

shards reads the listed files (for Go, package import paths) and the
retained full-run duration tables (corvint-ci-package-costs/0, oldest
first) and prints a corvint-test-shards/0 plan: each file weighs the median
of the last K runs (default 5), a file no used run records the median
weight (listed in unknown), longest first onto the lightest shard, with a
partition digest. Missing or invalid history prints corvint-test: shards FALLBACK
<reason> and plans the complete round-robin. With --test-slices and
--split-allow (both or neither) a package those AFP-V0-041 files split is
placed as its slices, each on a different shard. It writes only stdout.

reuse (experimental, AFP-V0-2320 to AFP-V0-2327) reuses a verified pass of
a Go package whose inputs are unchanged. record digests each package a run
passed (first-run outcomes of corvint-ci-outcomes/0 documents of HEAD, or a
go test -json stream) and writes a corvint-test-reuse-record/0 file to
--out. decide digests the packages of HEAD (--packages, default go list
./...) and prints a corvint-test-reuse-decision/0: REUSE only when an
admitted record (--trust, default local,main; pull_request needs
--pull-request N) passed the package under the same identity with the same
digest; --run-list writes the packages still to run. A digest binds the
package's directory, its declared read scope (.corvint/test-read-scopes.json),
the files compiled into its test binary, go.mod and go.sum to their Git
blobs, plus go env, --argv (which must carry -count=1 and no -run or
-skip), each --harness path and the content digest of the --confine
wrapper the tests ran under as go test -exec. An undeclared, UNBOUNDED_READER
or split package, a run without --confine, or a dirty or untracked input,
always runs. It writes only the
named files; exit 3 when no record or decision can be produced.
Example: corvint test reuse decide --argv "-count=1 -timeout 30m"
--confine "$RUNNER_TEMP/test-confine" --records /tmp/main-record.json --run-list /tmp/run.txt

--go-parallel N (local profile only, 1 to 64) runs the Go invocations with
-p N in place of the declared -p, so a focused selection fits a bounded
offload such as heavy.sh's 40-minute remote cap; the manifest and the
receipt argv record it, and every shard of one manifest must pass the same
value. Example: corvint test --base "$(git merge-base HEAD origin/main)"
--go-parallel 4.

--dry-run runs nothing but Git. The local profile defaults to a text
summary of at most 4 KiB; the CI profile retains JSON for pinned consumers.
--full prints the complete JSON argv listing; --summary explicitly selects
the default summary. --manifest PATH writes the same corvint-test-manifest/0
in every form. The summary contains: scope, reason,
unit counts by adapter and slice, the first selected units and the counts
of checks and incomplete entries (STR-V0-800). Example: corvint test
--base "$(git merge-base HEAD origin/main)" --dry-run --summary.
With --pins a dry run prints instead, per selected Go package, the test
functions whose bodies or test-file helpers name a changed declaration or
hold a string overlapping a changed literal, as one
"pins go:PKG -run '^(...)$'" line each: advice for which tests to run
first when a package is selected whole; the plan is unchanged
(TSP-V0-944).
Without --dry-run a supplied --manifest must equal the recomputed one.
Each shard writes one
corvint-test-run/0 receipt (default <git-dir>/corvint/test-run[.I].json,
or test-run.RUNNER[.I].json with --runner)
and appends its bytes as one record of the private run evidence store
<git-dir>/corvint/evidence, which flows status and test-evidence read; a
failed append prints run-evidence-write-failed and keeps the exit status.
verify-shards accepts the union only when every shard's receipt binds the
manifest and every execution unit passed exactly once. A Go package whose
every file a build constraint excludes is not tested: it is EXCLUDED in the
receipt and named, never counted as passed. A run whose every selected Go
package is excluded tested nothing and is INCOMPLETE (exit 3); declare the
build tag in goFlags or run the full gate (STR-V0-5802).

Executes repository code with your authority; no containment is claimed.
A narrowed PASS is not a gate PASS: make gate and the required CI checks
stay binding. Exit: 0 PASS, 1 FAIL, 2 usage, 3 INCOMPLETE, 128+n signal.
A --dry-run exits 0 when its plan can run complete (verdict PLANNED) and 3
when it cannot (verdict INCOMPLETE, for example a language with no full
command); 3 is never a test failure.
Planning reads the committed test inventory (.corvint/test-inventory.json) at
HEAD and prints one "corvint-test: INVENTORY STATE reasons=..." line on stderr
(an "inventory:" summary line, or the dry-run JSON "inventory" member); it
never narrows the plan, only sends an instance it cannot vouch for to its full
command, and never writes the inventory (TIV-V1-002).
`

// testCommandExit maps a shard or fan-in result to the process status:
// INCOMPLETE is distinct from FAIL so a caller can tell missing evidence
// from a failing test, and both are nonzero (STR-V0-009, STR-V0-010).
var testCommandExit = map[string]int{sessiontest.ResultPass: 0, sessiontest.ResultFail: 1, sessiontest.ResultIncomplete: 3}

// testPartitionDirectory holds the AFP-V0-022/041 placement inputs.
const testPartitionDirectory = ".github/cishards"

type testOptions struct {
	base, placement, profile, confine, manifest, receipt, shardPlan string
	// runner and planDigest are --runner and --plan-digest: --shard-plan is a
	// corvint-ci-plan/0 artifact and this run executes one shard of one of
	// its runners (GHA-V1-005).
	runner, planDigest string
	// lineIndex is --line-index, the linecov index whose line selection
	// narrows a NARROWED run (GLS-V0-020).
	lineEvidenceIndex, lineEvidenceFamily, lineEvidenceConfig string
	lineIndex                                                 string
	shard, shardCount                                         int
	// goParallel is --go-parallel, the local Go `-p` (STR-V0-173); zero
	// keeps the declared flags.
	goParallel int
	dryRun     bool
	// summary is --summary: a dry run prints the bounded text summary
	// instead of the JSON plan (STR-V0-800).
	summaryNoticeBytes int // stderr degradation bytes reserved from the shared summary budget.
	summary            bool
	full               bool // --full retains the complete JSON dry-run document (STR-V0-7313).
	// pins is --pins: a dry run prints the advisory pinned tests instead
	// of the JSON plan (TSP-V0-944).
	pins bool
	// acceptStaleBinary is --accept-stale-binary: a self-binary-stale verdict
	// degrades the run instead of refusing it (AFP-V0-9730).
	acceptStaleBinary bool
}

// testInvocation recognises `[--root PATH] test ...`.
func testInvocation(args []string) (string, []string, bool) {
	root := ""
	for len(args) > 0 {
		if args[0] == "--root" {
			if !rootPreambleValue(args, 1) {
				return "", nil, false
			}
			root = args[1]
			args = args[2:]
			continue
		}
		if strings.HasPrefix(args[0], "--root=") {
			root = strings.TrimPrefix(args[0], "--root=")
			args = args[1:]
			continue
		}
		break
	}
	if len(args) == 0 || args[0] != "test" {
		return "", nil, false
	}
	return root, args[1:], true
}

func parseTestOptions(args []string) (testOptions, error) {
	options := testOptions{placement: sessiontest.PlacementUniverse, profile: sessiontest.ProfileLocal, shardCount: 1}
	f := flag.NewFlagSet("test", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	seen := map[string]bool{}
	once := func(name string, dst *string) {
		f.Func(name, name, func(value string) error {
			if seen[name] || value == "" {
				return errors.New("repeated or empty")
			}
			seen[name], *dst = true, value
			return nil
		})
	}
	format := "json"
	once("format", &format)
	once("base", &options.base)
	once("placement", &options.placement)
	once("profile", &options.profile)
	once("confine", &options.confine)
	once("manifest", &options.manifest)
	once("receipt", &options.receipt)
	once("shard-plan", &options.shardPlan)
	once("line-index", &options.lineIndex)
	once("runner", &options.runner)
	once("plan-digest", &options.planDigest)
	shard := ""
	once("shard", &shard)
	goParallel := ""
	once("go-parallel", &goParallel)
	f.BoolVar(&options.dryRun, "dry-run", false, "")
	f.BoolVar(&options.summary, "summary", false, "")
	f.BoolVar(&options.full, "full", false, "")
	f.BoolVar(&options.pins, "pins", false, "")
	f.BoolVar(&options.acceptStaleBinary, "accept-stale-binary", false, "")
	requireClean := f.Bool("require-clean", false, "")
	const usage = "usage: corvint test --base FULL_COMMIT_ID [--shard I/N] [--placement universe|balanced|measured [--shard-plan PATH [--runner NAME --plan-digest DIGEST]]] [--profile local|ci --confine PATH] [--go-parallel N] [--line-index FILE] [--format json] [--dry-run [--summary|--full|--pins]] [--manifest PATH] [--receipt PATH] [--accept-stale-binary]"
	// The refusal names the flag or argument at fault (STR-V0-062), as the
	// flag package reports it: "flag provided but not defined: -out".
	if err := f.Parse(args); err != nil {
		return options, argumentError(err.Error() + "; " + usage)
	}
	if f.NArg() != 0 {
		return options, argumentError(fmt.Sprintf("unexpected argument %q; %s", f.Arg(0), usage))
	}
	switch {
	case options.full && (!options.dryRun || options.summary || options.pins):
		return options, argumentError("--full applies only to --dry-run, without --summary or --pins")
	case format != "json":
		return options, argumentError("--format supports json only (DTL-V0-009)")
	case seen["format"] && (options.summary || options.pins):
		return options, argumentError("--format json cannot combine with --summary or --pins (DTL-V0-009)")
	case options.summary && !options.dryRun:
		return options, argumentError("--summary applies only to --dry-run (STR-V0-800)")
	case options.pins && (!options.dryRun || options.summary):
		return options, argumentError("--pins applies only to --dry-run, without --summary (TSP-V0-944)")
	case *requireClean:
		return options, argumentError("test runs the bytes that execute, dirty paths included; --require-clean is not accepted")
	case !validBaseArgument(options.base):
		return options, argumentError("test needs --base FULL_COMMIT_ID (or an unambiguous prefix or a revision such as HEAD~1, TSP-V0-720)")
	case options.placement != sessiontest.PlacementUniverse && options.placement != sessiontest.PlacementBalanced && options.placement != sessiontest.PlacementMeasured:
		return options, argumentError("--placement must be universe, balanced or measured")
	case (options.placement == sessiontest.PlacementMeasured) != (options.shardPlan != ""):
		return options, argumentError("--placement measured needs --shard-plan PATH, and --shard-plan applies only to it (STR-V0-054)")
	case (options.runner != "") != (options.planDigest != ""):
		return options, argumentError("--runner NAME and --plan-digest DIGEST name one runner of a CI plan together (GHA-V1-005)")
	case options.runner != "" && (options.placement != sessiontest.PlacementMeasured || options.profile != sessiontest.ProfileLocal ||
		options.dryRun || options.manifest != "" || options.lineIndex != "" || goParallel != ""):
		return options, argumentError("--runner executes one shard of a CI plan: it needs --placement measured --shard-plan PATH and takes no --dry-run, --manifest, --line-index, --go-parallel or --profile ci (GHA-V1-005)")
	case options.profile != sessiontest.ProfileLocal && options.profile != sessiontest.ProfileCI:
		return options, argumentError("--profile must be local or ci")
	case options.profile == sessiontest.ProfileCI && !filepath.IsAbs(options.confine):
		return options, argumentError("--profile ci needs --confine ABSOLUTE_PATH to the test-confine wrapper")
	case options.profile == sessiontest.ProfileLocal && options.confine != "":
		return options, argumentError("--confine applies only to --profile ci")
	}
	if goParallel != "" {
		n, err := strconv.Atoi(goParallel)
		switch {
		case err != nil || n < 1 || n > 64:
			return options, argumentError("--go-parallel must be an integer from 1 to 64")
		case options.profile != sessiontest.ProfileLocal:
			return options, argumentError("--go-parallel applies only to --profile local; the ci profile runs the full CI branch's flags (AFP-V0-028)")
		}
		options.goParallel = n
	}
	if shard != "" {
		index, count, ok := strings.Cut(shard, "/")
		i, iErr := strconv.Atoi(index)
		n, nErr := strconv.Atoi(count)
		if !ok || iErr != nil || nErr != nil || n < 1 || n > 64 || i < 0 || i >= n {
			return options, argumentError("--shard must be I/N with 0 <= I < N <= 64")
		}
		options.shard, options.shardCount = i, n
	}
	// Balanced placement executes only locally; CI computes and retains it
	// beside the executing universe placement (STR-V0-008, AFP-V0-028). Its
	// membership depends on the plan, so a sharded run executes only against
	// one supplied manifest, which every shard must reproduce or fail.
	// Measured placement follows the same rule (STR-V0-054).
	if options.placement != sessiontest.PlacementUniverse && !options.dryRun {
		requirement := "STR-V0-008"
		if options.placement == sessiontest.PlacementMeasured {
			requirement = "STR-V0-054"
		}
		switch {
		case options.profile == sessiontest.ProfileCI:
			return options, argumentError("--profile ci --placement " + options.placement + " may only be computed with --dry-run; CI executes universe placement (" + requirement + ")")
		case options.shardCount > 1 && options.manifest == "" && options.runner == "":
			return options, argumentError("a sharded --placement " + options.placement + " run needs --manifest PATH from one --dry-run, which every shard must reproduce (" + requirement + ")")
		}
	}
	if seen["format"] {
		options.full = true
	}
	return options, nil
}

func runTest(ctx context.Context, root string, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "verify-shards" {
		return runTestVerifyShards(args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "shards" {
		return runTestShards(args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "reuse" {
		return runTestReuse(ctx, root, args[1:], stdout, stderr)
	}
	return runTestWithEvidence(ctx, root, args, stdout, stderr, affectedInvocation{})
}

func runTestWithEvidence(ctx context.Context, root string, args []string, stdout, stderr io.Writer, evidence affectedInvocation) int {
	options, err := parseTestOptions(args)
	if err != nil {
		emitError(stderr, err)
		return 2
	}
	options.lineEvidenceIndex, options.lineEvidenceFamily, options.lineEvidenceConfig = evidence.lineEvidenceIndex, evidence.lineEvidenceFamily, evidence.lineEvidenceConfig
	// RNC-V1-008: the kill switch is read before any planning, and a value
	// outside the kill-switch grammar exits 2 and runs nothing.
	selectionSwitch, err := killswitch.FromEnv(os.Getenv)
	if err != nil {
		emitError(stderr, &gokernel.Error{Code: killswitch.CodeUnknown, Message: err.Error()})
		return 2
	}
	if options.runner != "" {
		return runTestPlanned(ctx, root, options, selectionSwitch, stdout, stderr)
	}
	var shardPlan *sessiontest.ShardPlan
	if options.shardPlan != "" {
		// STR-V0-055: the plan is read as the other shard inputs are, before
		// any git or runner work, so a FIFO or other non-regular file is
		// refused at once without blocking.
		raw, err := readBoundedFile(options.shardPlan, sessiontest.MaxShardPlanBytes)
		if err != nil {
			emitError(stderr, &gokernel.Error{Code: "test-shard-plan-unreadable", Message: "--shard-plan " + options.shardPlan + " is not a readable regular file of at most " + strconv.Itoa(sessiontest.MaxShardPlanBytes) + " bytes: " + err.Error()})
			return 2
		}
		plan, err := sessiontest.DecodeShardPlan(options.shardPlan, raw)
		if err != nil {
			emitError(stderr, argumentError("--shard-plan "+options.shardPlan+" is not usable: "+err.Error()))
			return 2
		}
		shardPlan = &plan
	}
	if root == "" {
		root = "."
	}
	if root, err = resolveExplicitRoot(root); err != nil {
		emitError(stderr, err)
		return 2
	}
	if options.base, err = resolveBaseArgument(root, options.base); err != nil {
		emitError(stderr, err)
		return 2
	}
	gitExecutable, err := exec.LookPath("git")
	if err != nil {
		emitError(stderr, affectedGitExecutableRefusal())
		return 2
	}
	// HEAD is read once: the stale-binary check and the source identity below
	// both use it, so the check spawns no rev-parse of its own. A failed read
	// is the check's own failed read, unverified, and the source identity then
	// reads HEAD again as before (AFP-V0-825).
	started := time.Now()
	head, headErr := affectedHeadRevision(ctx, gitExecutable, root)
	if freshness := selfBinaryStaleAt(ctx, root, &headRead{revision: head, elapsed: time.Since(started)}); freshness.Code != "" {
		// AFP-V0-9730: a stale binary's selection is refused, never run or
		// planned silently; --accept-stale-binary keeps the degraded run.
		if freshness.Code == selfBinaryStaleCode && !options.acceptStaleBinary {
			emitError(stderr, selfBinaryStaleRefusal(freshness, "test"))
			return 2
		}
		notice := fmt.Sprintf("corvint-test: DEGRADED %s: %s\n", freshness.Code, selfBinaryNotice(freshness))
		if testSummarySelected(options) {
			// Leave room for scope, counts and whole-package advice. Long valid
			// repository paths can exceed the shared budget in the notice alone.
			notice = summaryNoticeBudget(notice, testSummaryLimit/2)
		}
		_, _ = io.WriteString(stderr, notice)
		options.summaryNoticeBytes = len(notice)
	}
	receiptFlag := "--receipt"
	if options.receipt == "" && !options.dryRun {
		// The default destination passes the same guard as a supplied one,
		// so a linked <git-dir>/corvint cannot redirect it onto tracked state.
		if options.receipt, err = testDefaultReceiptPath(ctx, gitExecutable, root, options); err != nil {
			emitError(stderr, &gokernel.Error{Code: "invalid-arguments", Message: "the default receipt path cannot be resolved; pass --receipt PATH"})
			return 2
		}
		receiptFlag = "default receipt"
	}
	for _, output := range []struct{ flag, name string }{{receiptFlag, options.receipt}, {"--dry-run --manifest", testManifestOutput(options)}} {
		if output.name == "" {
			continue
		}
		if err := testCheckOutputPath(ctx, gitExecutable, root, output.name); err != nil {
			emitError(stderr, argumentError(output.flag+" "+output.name+": "+err.Error()))
			return 2
		}
	}
	identify := func(ctx context.Context) (sessiontest.SourceIdentity, error) {
		return testSourceIdentity(ctx, gitExecutable, root)
	}
	var source sessiontest.SourceIdentity
	var observed *affectedObservation
	if headErr != nil {
		source, observed, err = testObserveSource(ctx, gitExecutable, root)
	} else {
		source, observed, err = testObserveSourceAt(ctx, gitExecutable, root, head)
	}
	if err != nil {
		emitError(stderr, &gokernel.Error{Code: "invalid-arguments", Message: "test cannot capture the source identity: " + err.Error()})
		return 2
	}
	input, details := testRunInput(ctx, root, options, source, observed)
	for _, line := range details.lineEvidence {
		_, _ = fmt.Fprintln(stderr, line)
	}
	if input.Declared.Invalid {
		// RNC-V1-013: a malformed adopter declaration is refused, never
		// replaced by a built-in default.
		emitError(stderr, &gokernel.Error{Code: "test-commands-invalid", Message: input.Declared.Unreadable})
		return 2
	}
	// The committed test inventory is read, never written, and never
	// narrows the plan (TIV-V1-002, TIV-V1-006 to TIV-V1-009); the runner
	// instances it judges are the ones whose full commands a language with
	// no declared command runs (RNC-V1-013, RNC-V1-014).
	inventory := testInventoryScope(ctx, root, &input, selectionSwitch)
	if err := testE2EConfigRefusal(root, details.e2e, input); err != nil {
		emitError(stderr, err)
		return 2
	}
	if options.goParallel != 0 {
		input.Declared = input.Declared.WithGoParallel(options.goParallel)
	}
	input.ShardPlan = shardPlan
	manifest, err := sessiontest.Build(input)
	if err != nil {
		emitError(stderr, argumentError(err.Error()))
		return 2
	}
	digest, err := sessiontest.Digest(manifest)
	if err != nil {
		emitError(stderr, err)
		return 2
	}
	testCommandNotices(manifest, input.Declared, root, stderr)
	// SLF-V1-007: the plan's per-unknown effects and per-runner tiers, from
	// the one function corvint affected and the MCP plan tool print.
	selection := input.SelectionVerdict()
	if !testSummarySelected(options) {
		testVerdict(stderr, manifest)
		testSelectionVerdict(stderr, selection)
		_, _ = fmt.Fprintf(stderr, "corvint-test: INVENTORY %s\n", inventoryVerdictLine(inventory))
	}
	if options.dryRun {
		if options.pins {
			_, _ = io.WriteString(stdout, testPinsReport(digest, details.tokens, details.units))
		}
		return testDryRun(manifest, digest, input.Declared, root, options, inventory, selection, stdout, stderr)
	}
	// STR-V0-073: an executing run names each whole-package go test's
	// HEAVY_WHOLE_REASON before any invocation starts, as --dry-run does.
	planned := sessiontest.Invocations(manifest, input.Declared, options.shard, root, options.confine)
	testWholeReasons(planned, manifest.Reason, stderr)
	testContractNotices(planned, stderr)
	receipt, signalExit := testExecute(ctx, root, options, manifest, digest, input, identify, stdout, stderr)
	return testWriteReceipt(ctx, gitExecutable, root, options, manifest, receipt, signalExit, stderr)
}

// testCommandNotices prints where the full commands came from
// (RNC-V1-013): a notice when Corvint's own repository is read from its
// old path, a line when another repository's old path is ignored, and one DEFAULT line for each planned runner instance, and for
// Go, whose full command is the built-in default.
func testCommandNotices(m sessiontest.Manifest, declared sessiontest.Declared, root string, stderr io.Writer) {
	if m.KillSwitch != "" {
		_, _ = fmt.Fprintf(stderr, "corvint-test: KILL-SWITCH %s\n", m.KillSwitch)
	}
	if declared.Source == sessiontest.DeclarationPath {
		_, _ = fmt.Fprintf(stderr, "corvint-test: NOTICE the full commands are read from the old path %s for one release; move them to %s\n", sessiontest.DeclarationPath, sessiontest.CommandsPath)
	}
	if declared.Source == "" && oldDeclarationIgnored(root) {
		_, _ = fmt.Fprintf(stderr, "corvint-test: IGNORED %s\n", oldDeclarationNote)
		_, _ = fmt.Fprintf(stderr, "corvint-test: MIGRATE %s\n", oldDeclarationMigration(root))
	}
	goDefault := false
	for _, unit := range m.Units {
		name, declaredUnit := strings.CutPrefix(unit.Unit, "declared:")
		switch {
		case unit.Adapter == sessiontest.AdapterGo || (declaredUnit && name == sessiontest.AdapterGo):
			goDefault = declared.GoDefault
		case declaredUnit && strings.Contains(name, "@"):
			if argv, _, source := declared.InstanceCommand(name, root); source == sessiontest.CommandDefault {
				_, _ = fmt.Fprintf(stderr, "corvint-test: DEFAULT %s: %s has no entry for it, so the built-in default full command runs: %s\n", name, sessiontest.CommandsPath, strings.Join(argv, " "))
			}
		}
	}
	if goDefault {
		_, _ = fmt.Fprintf(stderr, "corvint-test: DEFAULT go: %s declares no go member, so go test runs with no declared environment or flags\n", sessiontest.CommandsPath)
	}
}

// testContractNotices prints, for each contract invocation of the shard,
// the runner instance, its tier, its exact flag and the reason it is not
// exact, or why the contract refused the selection (RNC-V1-011,
// RNC-V1-019).
func testContractNotices(planned []sessiontest.Planned, stderr io.Writer) {
	for _, invocation := range planned {
		instance, command, refusal, ok := invocation.ContractSelection()
		switch {
		case !ok:
		case refusal != "":
			_, _ = fmt.Fprintf(stderr, "corvint-test: CONTRACT %s refused: %s\n", instance, refusal)
		case command.Exact:
			_, _ = fmt.Fprintf(stderr, "corvint-test: CONTRACT %s tier=%s exact=true tests=%d\n", instance, command.Tier, len(invocation.Units))
		default:
			_, _ = fmt.Fprintf(stderr, "corvint-test: CONTRACT %s tier=%s exact=false tests=%d: %s\n", instance, command.Tier, len(invocation.Units), command.Reason)
		}
	}
}

func testManifestOutput(options testOptions) string {
	if options.dryRun {
		return options.manifest
	}
	return "" // without --dry-run the manifest is only read
}

var testDefaultReceiptName = regexp.MustCompile(`^test-run(\.[a-z][a-z0-9_-]*)?(\.[0-9]+)?\.json$`)

// errOutputNotIgnored refuses a new worktree file Git does not ignore.
var errOutputNotIgnored = errors.New("is in the worktree and not ignored, so writing it would change the source identity; write it outside the worktree, to an ignored path, or under <git-dir>/corvint")

// testCheckOutputPath refuses an output path STR-V0-001 forbids: a tracked
// file, Git metadata other than the default receipt names under
// <git-dir>/corvint, and the .corvint/ ledgers.
func testCheckOutputPath(ctx context.Context, gitExecutable, root, name string) error {
	absolute, err := filepath.Abs(name)
	if err != nil {
		return err
	}
	// Only the parent is resolved: the write renames over the directory
	// entry itself, so a leaf symlink is the entry replaced, not its target.
	resolved := filepath.Join(testResolveExisting(filepath.Dir(absolute)), filepath.Base(absolute))
	if info, err := os.Lstat(resolved); err == nil && !info.Mode().IsRegular() {
		return errors.New("exists and is not a regular file")
	}
	deadline, cancel := context.WithTimeout(ctx, affectedRevisionDeadline)
	defer cancel()
	out, err := hermeticGitCommand(deadline, gitExecutable, root, "rev-parse", "--path-format=absolute", "--git-dir", "--git-common-dir", "--show-toplevel").Output()
	fields := strings.Split(strings.TrimSpace(string(out)), "\n")
	if err != nil || len(fields) != 3 {
		return errors.New("the repository layout cannot be read to check the path")
	}
	gitDir, commonDir, top := testResolveExisting(fields[0]), testResolveExisting(fields[1]), testResolveExisting(fields[2])
	switch {
	case testWithin(resolved, gitDir) || testWithin(resolved, commonDir):
		if filepath.Dir(resolved) != filepath.Join(gitDir, "corvint") || !testDefaultReceiptName.MatchString(filepath.Base(resolved)) {
			return errors.New("is Git metadata; only <git-dir>/corvint/test-run[.RUNNER][.I].json may be written there")
		}
		return nil
	case testWithin(resolved, filepath.Join(top, ".corvint")):
		return errors.New("is under .corvint/, which corvint test never writes")
	case testWithin(resolved, top):
		relative, err := filepath.Rel(top, resolved)
		if err != nil {
			return err
		}
		tracked, err := hermeticGitCommand(deadline, gitExecutable, root, "ls-files", "-z", "--", ":(top,literal)"+filepath.ToSlash(relative)).Output()
		if err != nil {
			return errors.New("its tracked state cannot be read")
		}
		if len(tracked) != 0 {
			return errors.New("is a tracked file or directory")
		}
		// An unignored worktree file is a dirty path, so writing it would
		// change the source identity the run binds (STR-V0-017).
		fromRoot, err := filepath.Rel(testResolveExisting(root), resolved)
		if err != nil {
			return err
		}
		if err := hermeticGitCommand(deadline, gitExecutable, root, "check-ignore", "-q", "--no-index", "--", filepath.ToSlash(fromRoot)).Run(); err != nil {
			return errOutputNotIgnored
		}
	}
	return nil
}

// testResolveExisting resolves symbolic links in the longest existing prefix
// of an absolute path and keeps the rest.
func testResolveExisting(path string) string {
	path = filepath.Clean(path)
	rest := ""
	for current := path; ; current = filepath.Dir(current) {
		if resolved, err := filepath.EvalSymlinks(current); err == nil {
			return filepath.Join(resolved, rest)
		}
		if parent := filepath.Dir(current); parent == current {
			return path
		}
		rest = filepath.Join(filepath.Base(current), rest)
	}
}

func testWithin(path, directory string) bool {
	relative, err := filepath.Rel(directory, path)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) && !filepath.IsAbs(relative)
}

// reusesPlanObservation reports whether a selection may take its Go observation
// from the plan graph (AFP-V0-9952): only a plan that already accepts the
// verified graph cache, never an uncached plan or the CI profile, whose proof
// reads the sources itself.
func reusesPlanObservation(invocation affectedInvocation, profile string) bool {
	return invocation.Cache != "" && profile != sessiontest.ProfileCI
}

// testScanMemo is the gateselect scan memo kept beside the affected graph
// entries in the resolved cache directory, or nil when there is none
// (AFP-V0-822).
func testScanMemo(invocation affectedInvocation, module string) *gateselect.ScanMemo {
	if invocation.Cache == "" {
		return nil
	}
	horizon := time.Now().Add(-affected.GraphCacheRacyWindow)
	return &gateselect.ScanMemo{
		Identity: affectedProgramIdentity(),
		Load: func() []byte {
			return affected.LoadScanMemo(invocation.Cache, invocation.Root, invocation.CacheExcluded, module)
		},
		Store: func(body []byte) {
			_ = affected.StoreScanMemo(invocation.Cache, invocation.Root, invocation.CacheExcluded, module, body)
		},
		Stamp: func(info fs.FileInfo) (string, bool) { return affected.FileStamp(info, horizon) },
	}
}

// testRunInput plans in process through `corvint affected --base` and the
// AFP-V0-012 attribution, and reads the declared full scope and partition
// files independently of the planner (STR-V0-001..003, STR-V0-018).
func testRunInput(ctx context.Context, root string, options testOptions, source sessiontest.SourceIdentity, observed *affectedObservation) (sessiontest.Input, testPlanDetails) {
	input := sessiontest.Input{
		Base: options.base, Placement: options.placement, Producer: manifestProducer(), RunnerProfile: options.profile, ShardCount: options.shardCount, Source: source,
		Partition: sessiontest.PartitionFiles{
			Allow:  testReadOptional(filepath.Join(root, testPartitionDirectory, "test-split-allow.json")),
			Costs:  testReadOptional(filepath.Join(root, testPartitionDirectory, "package-costs.json")),
			Slices: testReadOptional(filepath.Join(root, testPartitionDirectory, "test-slices.json")),
		},
		// The declaration is read independently of the plan, so a planning
		// failure still finds every declared full command (STR-V0-003); the
		// typed-reach model reads its build configuration from it (AFP-V0-2372).
		Declared: sessiontest.ReadDeclared(root),
	}
	// Read the full scope independently of planning so a failure still finds
	// every declared full command. Selected consumer argv augment this scope.
	input.Declared = sessiontest.ReadDeclared(root)
	var details testPlanDetails
	// The graph comes from the default affected graph cache when one can be
	// placed, as `corvint affected` reads it, so an unchanged tree is not
	// re-scanned; the cache returns the same graph bytes (AFP-V0-438,
	// AFP-V0-822).
	// The attribution index depends only on the root and module, so it is
	// built while the graph compiles, and its per-file scans are memoized in
	// the same cache directory (AFP-V0-822).
	// The compile reuses the identity's HEAD and dirty set, and its closing
	// recheck spans the identity read too (AFP-V0-824).
	declared := sessiontest.ReadDeclared(root)
	invocation := affectedInvocation{Root: root, Base: options.base, observed: observed, LineIndex: options.lineIndex, lineEvidenceIndex: options.lineEvidenceIndex, lineEvidenceFamily: options.lineEvidenceFamily, lineEvidenceConfig: options.lineEvidenceConfig}
	if options.profile == sessiontest.ProfileCI {
		// The CI profile runs every test under the confinement wrapper, which
		// the runner identity names (GLS-V0-020).
		invocation.LineExec = options.confine
	}
	if options.lineIndex != "" {
		invocation.lineEnv, invocation.lineTimeout, invocation.lineEnvErr = sessiontest.RunnerEnv(root, options.profile, declared, os.Environ())
	}
	err := resolveAffectedBatchAndCache(&invocation)
	var index *gateselect.Index
	if module, moduleErr := golang.ReadModulePath(root); err == nil && moduleErr == nil {
		index = gateselect.StartIndex(root, module, testScanMemo(invocation, module))
	}
	var receipt affectedReceipt
	var graph *affected.Graph
	if err == nil {
		receipt, graph, err = compileAffectedGraph(ctx, invocation)
	}
	if err == nil {
		details.e2e = receipt.Plan.E2E
		input.GraphDigest = graph.Digest()
		if reusesPlanObservation(invocation, options.profile) {
			index.ReuseObservation(graph)
		}
		err = testFillPlan(ctx, &input, receipt, graph, root, options.base, index)
	}
	if err == nil {
		for _, selection := range receipt.Plan.Selected {
			if selection.Tier != "" {
				details.lineEvidence = append(details.lineEvidence, fmt.Sprintf("%s tier=%s exact=false %s", selection.Instance, selection.Tier, selection.Reason))
			}
		}
	}
	if err == nil && options.pins {
		details.tokens = testChangedTokens(ctx, root, options.base, receipt.Plan.Dirty)
		details.units = testPins(receipt.Plan, graph, root, details.tokens)
	}
	if err != nil {
		message := err.Error()
		var kernelError *gokernel.Error
		if errors.As(err, &kernelError) {
			message = kernelError.Code + ": " + kernelError.Message
		}
		input.PlanError = message
	}
	return input, details
}

// testPlanDetails retains the selected config identities and the --pins report inputs.
type testPlanDetails struct {
	e2e          *affected.E2EPlan
	lineEvidence []string
	tokens       testPinTokens
	units        []testPinUnit
}

func testFillPlan(ctx context.Context, input *sessiontest.Input, receipt affectedReceipt, graph *affected.Graph, root, base string, index *gateselect.Index) error {
	if receipt.LineSelection != nil {
		// The plan digest binds the decisions, not the time they took, so
		// every shard reproduces one manifest (GLS-V0-020).
		sel := *receipt.LineSelection
		sel.LoadMillis, sel.SelectMillis, sel.StaticMillis, sel.GitMillis = 0, 0, 0, 0
		receipt.LineSelection = &sel
		input.LineIndex, input.LineUnits = testLineUnits(sel)
	}
	compact, err := compactAffectedReceipt(receipt)
	if err != nil {
		return err
	}
	if input.PlanDigest, err = sessiontest.Digest(compact); err != nil {
		return err
	}
	encoded, err := gokernel.CanonicalJSON(compact)
	if err != nil {
		return err
	}
	var plan gateselect.Receipt
	if err := json.Unmarshal(encoded, &plan); err != nil {
		return err
	}
	for _, check := range receipt.Advice.Checks {
		if check.Kind == adviceKindMandatory {
			input.Checks = append(input.Checks, check.Command)
		}
	}
	for _, selection := range receipt.Plan.Selected {
		if selection.Kind == "DECLARED_CONSUMER" && strings.HasPrefix(selection.UnitID, "declared-consumer:") && affected.ValidConsumerRun(selection.Run) {
			// AZU-V0-007: CI cannot execute the consumer. Keep the legacy
			// check that the trusted workflow uses to require its browser job,
			// alongside the exact argv retained as a declared command below.
			if input.RunnerProfile == sessiontest.ProfileCI {
				input.Checks = append(input.Checks, sessiontest.BinaryConsumerCheck(strings.TrimPrefix(selection.UnitID, "declared-consumer:")))
			}
			// Reuse the declared-command adapter without extending the
			// manifest wire. Its digest binds the exact per-consumer argv.
			input.Declared.Languages = append(input.Declared.Languages, sessiontest.LanguageCommand{
				Language: selection.UnitID, Argv: append([]string(nil), selection.Run...),
			})
		}
	}
	slices.SortFunc(input.Declared.Languages, func(a, b sessiontest.LanguageCommand) int { return strings.Compare(a.Language, b.Language) })
	testPlanScope(input, receipt, plan, graph, root, index)
	input.GoSlices = testGoSlices(ctx, receipt.Plan, graph, root, base, typedReachExecutor{profile: input.RunnerProfile, declared: input.Declared, environ: os.Environ()})
	// An instance-wide stale verdict authorizes only whole Go packages. Static
	// test-name slicing must not narrow a line-evidence FULL fallback.
	for _, selection := range receipt.Plan.Selected {
		if selection.Tier == "full" && selection.Reason == "line-evidence-stale" {
			if pkg, ok := strings.CutPrefix(selection.UnitID, "go:"); ok {
				input.GoSlices[pkg] = sessiontest.GoSlice{Reason: "line-evidence-stale"}
			}
		}
	}
	for _, language := range affectedLanguages() {
		if language.Name() == "go" || language.Name() == affected.DriverNamespace {
			continue
		}
		for _, dirty := range receipt.Plan.Dirty {
			if language.Owns(dirty) {
				input.DirtyLanguages = append(input.DirtyLanguages, language.Name())
				break
			}
		}
	}
	testGradleSelection(input, root, receipt.Plan.Dirty)
	return nil
}

// testGradleSelection fills input.Gradle, the module selection `corvint test`
// runs by and `corvint affected` reports, so both describe one run
// (GMS-V0-011). It reads the planned tree's settings and build files and
// narrows only the Gradle languages' commands. os.Root keeps every read
// inside the checkout: a symlinked build file or module directory that
// leaves it is refused, not followed.
func testGradleSelection(input *sessiontest.Input, root string, dirty []string) {
	if input.Declared.Gradle == nil {
		return
	}
	var selection gradlemodules.Selection
	if checkout, err := os.OpenRoot(root); err != nil {
		selection = gradlemodules.Selection{Full: true, Reason: "the checkout cannot be opened: " + err.Error()}
	} else {
		selection = gradlemodules.Select(checkout.FS(), *input.Declared.Gradle, dirty, gradleObserved(*input, checkout.FS()))
		_ = checkout.Close()
	}
	input.Gradle = &selection
}

// gradleObserved lists the test files the plan selected for the Gradle
// languages, so the module selection keeps each one's module (GMS-V0-013):
// a unit's listed tests, or the unit's own path when it names a file inside
// the checkout.
func gradleObserved(input sessiontest.Input, checkout fs.FS) []string {
	observed := []string{}
	for _, id := range input.Selected {
		language, rest, ok := strings.Cut(id, ":")
		if !ok || !slices.Contains(input.Declared.Gradle.Languages, language) {
			continue
		}
		if files := input.SelectedTests[id]; len(files) > 0 {
			observed = append(observed, files...)
		} else if info, err := fs.Stat(checkout, rest); err == nil && info.Mode().IsRegular() {
			observed = append(observed, rest)
		} else {
			// A unit with no file to place is owned by no module, so the
			// selection is Full rather than dropping it (GMS-V0-013).
			observed = append(observed, id)
		}
	}
	return observed
}

// testPlanScope fills the inputs the scope decision reads from a plan: the
// selected units (with the Playwright files the e2e-safe selection and the
// flow-linked E2E inventory select), the unknown entries, the Go universe
// and the AFP-V0-012 Go verdict over plan, the plan's canonical compact
// receipt. `corvint test` builds its manifest from them and `corvint
// affected` its selection verdict, so both decide one scope (SLF-V1-007).
func testPlanScope(input *sessiontest.Input, receipt affectedReceipt, plan gateselect.Receipt, graph *affected.Graph, root string, index *gateselect.Index) {
	for instance, reason := range receipt.Plan.FullInstances {
		if input.FullInstances == nil {
			input.FullInstances = map[string]string{}
		}
		input.FullInstances[instance] = reason
		if strings.HasPrefix(instance, "go@") {
			if input.FullGoInstances == nil {
				input.FullGoInstances = map[string]string{}
			}
			input.FullGoInstances[instance] = reason
		}
	}
	input.SelectedTests = map[string][]string{}
	for _, selection := range receipt.Plan.Selected {
		input.Selected = append(input.Selected, selection.UnitID)
		if len(selection.Tests) != 0 {
			input.SelectedTests[selection.UnitID] = append([]string(nil), selection.Tests...)
		}
	}
	units, unread := testSelectionUnits(receipt.Advice.TestSelection)
	for _, unit := range units {
		if !slices.Contains(input.Selected, unit) {
			input.Selected = append(input.Selected, unit)
		}
	}
	if unread != "" {
		input.SelectionIncomplete = append(input.SelectionIncomplete, unread)
	}
	units, unread = testE2EUnits(receipt.Plan.E2E)
	for _, unit := range units {
		if !slices.Contains(input.Selected, unit) {
			input.Selected = append(input.Selected, unit)
		}
	}
	if unread != "" {
		input.SelectionIncomplete = append(input.SelectionIncomplete, unread)
	}
	for _, entry := range receipt.Plan.Unknown {
		input.Unknown = append(input.Unknown, sessiontest.Unknown{Detail: entry.Detail, Reason: entry.Reason, Hint: entry.Hint})
	}
	keep := testKeepsOutsideModule(root, receipt.Plan, input.Declared.GoEnv)
	if input.Declared.GoDefault {
		keep = testReleasesUnboundedOutsideModule(input, root, receipt.Plan, graph, keep)
	}
	input.Universe, input.Excluded = testGoUniverse(graph, keep)
	input.GoSelection = testGoSelection(plan, receipt.Plan.Dirty, input.Unknown, input.Universe, root, index)
	input.SwiftWholePackages = testSwiftWholePackages(graph)
}

// testSwiftWholePackages maps each SwiftPM package directory whose graph
// units, reached or not, carry a heuristic-dependent site entry to those
// entries, so a selected target of it runs the whole package rather than a
// filter (STR-V0-8709, SATS-V0-765).
func testSwiftWholePackages(graph *affected.Graph) map[string][]string {
	whole := map[string][]string{}
	for _, id := range graph.UnitIDs() {
		directory, ok := swift.PackageDirectory(id)
		if !ok {
			continue
		}
		unit, read := graph.Unit(id)
		if !read {
			// STR-V0-8709: a unit that cannot be read leaves its package
			// unfiltered.
			if !slices.Contains(whole[directory], "unreadable-unit") {
				whole[directory] = append(whole[directory], "unreadable-unit")
			}
			continue
		}
		for _, entry := range unit.Frontier {
			if swift.PackageWideEntry(entry) && !slices.Contains(whole[directory], entry) {
				whole[directory] = append(whole[directory], entry)
			}
		}
	}
	for directory := range whole {
		slices.Sort(whole[directory])
	}
	return whole
}

// testInventoryScope reads the committed test inventory, never writing it
// (TIV-V1-002), into the runner instances the planned tree declares, the
// ones it names but no longer declares (RNC-V1-004, RNC-V1-014), the
// instances that run their full command because their record is absent,
// stale or unreadable (RNC-V1-002) or the kill switch names their runner
// (TIV-V1-003, RNC-V1-008), and the tests each record lists (RNC-V1-006).
// `corvint test` and the selection verdict of `corvint affected` fill the
// Input through it, so both decide one scope (SLF-V1-007).
func testInventoryScope(ctx context.Context, root string, input *sessiontest.Input, selectionSwitch killswitch.Switch) testinventory.Verdict {
	inventory, listed := readInventoryListed(ctx, root, false)
	for _, runner := range selectionSwitch.Runners {
		inventory.ForceFull(runner) // TIV-V1-003, RNC-V1-008
	}
	input.KillSwitch = selectionSwitch
	input.ListedTests = listed
	if input.FullInstances == nil {
		input.FullInstances = map[string]string{}
	}
	for i := range inventory.Instances {
		instance := &inventory.Instances[i]
		if reason := input.FullInstances[instance.Key]; reason != "" {
			instance.Full, instance.Reason, instance.Cause = true, reason, ""
		}
	}
	for _, instance := range inventory.Instances {
		input.Instances = append(input.Instances, contract.Instance{Runner: instance.Runner, Root: instance.Root, Config: instance.Config})
		// CI has no contract invocations to widen. Keep the plan's explicit
		// obligations in FullInstances and inventory diagnostics in the verdict.
		if instance.Full && input.RunnerProfile != sessiontest.ProfileCI {
			// RNC-V1-002: an instance whose inventory record is absent,
			// stale or unreadable runs its full command, with the reason,
			// instead of a contract selection.
			reason := instance.Reason
			if instance.Cause != "" {
				reason += ": " + instance.Cause
			}
			input.FullInstances[instance.Key] = reason
		}
	}
	input.Removed = sessiontest.RemovedRunners(input.Declared, input.Instances, inventory.Undeclared)
	return inventory
}

// testGoSelection is the AFP-V0-012 verdict line `corvint test` plans its Go
// run by: run, FALLBACK or NOTHING. `corvint affected` and the MCP plan tool
// read the Go attribution of an UNOWNED_DIRTY_PATH from the same line, so the
// three surfaces print one verdict for it (SLF-V1-007). A nil index makes the
// selector scan the tree itself, which selects the same packages.
func testGoSelection(plan gateselect.Receipt, dirty []string, unknown []sessiontest.Unknown, universe []string, root string, index *gateselect.Index) string {
	module, err := golang.ReadModulePath(root)
	switch {
	case len(universe) == 0:
		return "NOTHING no Go universe"
	case err != nil:
		return "FALLBACK the root module path cannot be read"
	}
	selection := ""
	if lines := gateselect.SelectQualifiedIndexed(plan, module, root, index); len(lines) != 0 {
		selection = lines[len(lines)-1]
	}
	// A change only inside nested modules no observed module builds
	// selects no root package; their own units run it (STR-V0-064).
	if strings.HasPrefix(selection, "FALLBACK the selection is empty while ") && sessiontest.ModuleCovered(dirty, unknown) {
		selection = "NOTHING every dirty path is inside a nested Go module whose own unit runs it"
	}
	return selection
}

// testSelectionUnits reads the plan's advice.test_selection member
// (STR-V0-8706). Each Playwright test file an e2e-safe selection selected is
// returned as its "typescript:playwright:<path>" unit, which joins the plan's
// selected units: a declared Playwright provider runs it, and without one it
// names the language's declared full command. A member this command cannot
// read as a set of tests to run returns a reason instead, and the plan is
// INCOMPLETE: a selection that is blocked, of another schema or malformed
// never reads as no tests.
func testSelectionUnits(selection map[string]any) ([]string, string) {
	if len(selection) == 0 {
		return nil, ""
	}
	schema, _ := selection["schema"].(string)
	state, _ := selection["state"].(string)
	switch {
	case schema != appflows.E2ESafeSchema:
		return nil, fmt.Sprintf("advice.test_selection has schema %q, which corvint test does not run; its tests are not run", schema)
	case state != extevidence.SelectionNarrow && state != extevidence.SelectionFull:
		reason, _ := selection["state_reason"].(string)
		return nil, fmt.Sprintf("advice.test_selection is %q (%s); its Playwright tests cannot be selected", state, reason)
	}
	selected, ok := selection["selected"].([]any)
	if !ok {
		return nil, "advice.test_selection names no selected list; its Playwright tests cannot be selected"
	}
	units := []string{}
	for _, entry := range selected {
		test, _ := entry.(map[string]any)
		file, _ := test["path"].(string)
		if file == "" {
			return nil, "advice.test_selection selects a test without a path; its Playwright tests cannot be selected"
		}
		if unit := "typescript:" + sessiontest.ProviderRunnerPlaywright + ":" + file; !slices.Contains(units, unit) {
			units = append(units, unit)
		}
	}
	slices.Sort(units)
	return units, ""
}

// Contract and provider units identify a file by path, and an executor instance by
// runner and root. Refuse before launch if these keys cannot bind its admitting configs.
func testE2EConfigRefusal(root string, e2e *affected.E2EPlan, input sessiontest.Input) error {
	if e2e == nil {
		return nil
	}
	byPath := map[string][]string{}
	for _, row := range e2e.Selected {
		byPath[row.Path] = append(byPath[row.Path], row.Configs...)
	}
	// Resolve the same command and working directory the session adapter uses.
	// A provider has its own launch protocol and cannot certify a config here.
	bound := map[string]bool{}
	_, provider := input.Declared.Provider(testid.Playwright)
	playwrightLanguage, _ := langplugin.RunnerLanguage(testid.Playwright)
	language, hasLanguage := input.Declared.Command(playwrightLanguage)
	for _, instance := range input.Instances {
		_, shadowed := input.Declared.Command(instance.Key())
		if instance.Runner != testid.Playwright || provider || shadowed {
			continue
		}
		argv, dir, _ := input.Declared.InstanceCommand(instance.Key(), root)
		if hasLanguage {
			argv, dir = language.Argv, "."
		}
		bound[instance.Key()] = sessiontest.PlaywrightCommandBinds(root, dir, argv, instance.Config)
	}
	for _, file := range slices.Sorted(maps.Keys(byPath)) {
		configs := byPath[file]
		slices.Sort(configs)
		configs = slices.Compact(configs)
		if len(configs) == 0 {
			continue // A flows-only selection has no config binding.
		}
		if len(configs) == 1 {
			id := (testid.ID{Runner: testid.Playwright, File: file}).String()
			covered := false
			for _, instance := range input.Instances {
				if instance.Runner != testid.Playwright || !instance.Owns(id) {
					continue
				}
				covered = instance.Config == configs[0] && bound[instance.Key()]
				if !covered {
					break
				}
			}
			if covered {
				continue
			}
		}
		return argumentError(fmt.Sprintf("UNKNOWN playwright-config-unrepresentable: %s requires %s", file, strings.Join(configs, ", ")))
	}
	return nil
}

// testE2EUnits reads the plan's joined E2E member (APK-V0-001, STR-V0-8706).
// Each selected file is returned as its "typescript:playwright:<path>" unit,
// which joins the plan's selected units exactly as an e2e-safe selection's
// files do, so the run executes it or is INCOMPLETE for it. A member that
// selects nothing while its scope is UNKNOWN (an invalid flows declaration)
// returns a reason instead: tests the plan could not name never read as no
// tests; so does one whose flows declaration names a schema version this
// build does not read (FSV-V1-004). A member whose inventory could not be derived returns its
// flow-linked files and a reason, because unlinked tests are missing from it.
func testE2EUnits(e2e *affected.E2EPlan) ([]string, string) {
	if e2e == nil {
		return nil, ""
	}
	// FSV-V1-004: a flows declaration of a schema version this build does
	// not read selects every E2E test, none of which it can list, so the run
	// cannot claim it ran them.
	for _, unknown := range e2e.Unknown {
		if unknown.Reason == affected.UnknownFlowsSchemaUnsupported {
			return nil, "plan.e2e is FULL and lists nothing (" + unknown.Reason + " " + unknown.Detail + "): every E2E test must run and this build cannot name them"
		}
	}
	if len(e2e.Selected) == 0 && e2e.Scope == affected.E2EScopeUnknown {
		reason := "its E2E tests cannot be selected"
		if len(e2e.Unknown) != 0 {
			reason = e2e.Unknown[0].Reason + " " + e2e.Unknown[0].Detail + "; " + reason
		}
		return nil, "plan.e2e is UNKNOWN and selects nothing (" + reason + ")"
	}
	units := []string{}
	for _, selection := range e2e.Selected {
		if unit := "typescript:" + sessiontest.ProviderRunnerPlaywright + ":" + selection.Path; !slices.Contains(units, unit) {
			units = append(units, unit)
		}
	}
	slices.Sort(units)
	// Without a matching discovery receipt the member lists only flow-linked
	// files, so a test no flow links is not in units and the run cannot
	// claim it ran every E2E test.
	for _, unknown := range e2e.Unknown {
		if unknown.Reason == affected.UnknownE2EInventoryUnderivable {
			return units, "plan.e2e inventory is underivable (" + unknown.Detail + "): only flow-linked E2E files are selected, so an E2E test no flow links is not run"
		}
	}
	return units, ""
}

// testPlanRunSet retains the AFP-V0-2402 verdict projection for callers that
// already hold a qualified package set. The runner now receives that set from
// gateselect.SelectQualifiedIndexed, shared with the CI selector.
func testPlanRunSet(verdict string, planned []string) string {
	return gateselect.PlannedRunSet(verdict, planned)
}

// testGoUniverse is every graph Go package the root runner can list, using
// ./... plus explicit hidden packages. A dependent nested module's synthetic
// unit (AFP-V0-582) is not a root package and is excluded with its reason
// instead of left for discovery to report unlisted (STR-V0-069). So is a
// package outside every module unless keep admits it (AFP-V0-901).
func testGoUniverse(graph *affected.Graph, keep func(id string) bool) (universe, excluded []string) {
	universe = []string{}
	for _, id := range graph.UnitIDs() {
		pkg, ok := strings.CutPrefix(id, "go:")
		if !ok {
			continue
		}
		unit, _ := graph.Unit(id)
		if golang.DependentModuleUnit(unit) {
			excluded = append(excluded, id+": a dependent nested module (AFP-V0-582) the root module's go list ./... does not list; its own tests are not run")
			continue
		}
		if golang.OutsideModuleUnit(unit) && !keep(id) {
			excluded = append(excluded, id+": Go files outside every module (AFP-V0-901), which the go command lists as no package; their tests are not run")
			continue
		}
		universe = append(universe, pkg)
	}
	return universe, excluded
}

// testKeepsOutsideModule reports the packages outside every module that stay
// in the Go universe (AFP-V0-901): one the plan selected, every one when the
// change touches a module or workspace manifest, which is then why there is no
// module, and every one unless the go command is proven to be in module mode,
// because in GOPATH mode it does list them.
func testKeepsOutsideModule(root string, plan affected.Plan, goEnv []string) func(id string) bool {
	manifest := slices.ContainsFunc(plan.Dirty, func(dirty string) bool {
		name := path.Base(dirty)
		return name == "go.mod" || name == "go.work"
	})
	moduleMode := sync.OnceValue(func() bool { return testGoModuleMode(root, goEnv) })
	return func(id string) bool {
		return manifest || slices.ContainsFunc(plan.Selected, func(selection affected.Selection) bool { return selection.UnitID == id }) || !moduleMode()
	}
}

// testReleasesUnboundedOutsideModule removes from input each selected package
// outside every module that only its own unbounded read selects, and from
// keep the hold of that selection (STR-V0-8766): the go command, proven to be
// in module mode, lists no such package, so no Go run could include it. A
// package any path of the change names, by any other witness or by a dirty
// path below its directory, keeps its selection and the full Go plan. The
// module-path entry leaves input only when no selected package still raises
// it. A repository that declares its Go run keeps every one (testPlanScope).
func testReleasesUnboundedOutsideModule(input *sessiontest.Input, root string, plan affected.Plan, graph *affected.Graph, keep func(id string) bool) func(id string) bool {
	outside, released := 0, map[string]bool{}
	unselected := plan
	unselected.Selected = nil
	unlisted := testKeepsOutsideModule(root, unselected, input.Declared.GoEnv)
	for _, selection := range plan.Selected {
		unit, known := graph.Unit(selection.UnitID)
		directory, isGo := strings.CutPrefix(selection.UnitID, "go:")
		if !isGo || !known || !golang.OutsideModuleUnit(unit) {
			continue
		}
		outside++
		below := slices.ContainsFunc(plan.Dirty, func(dirty string) bool {
			return directory == "." || strings.HasPrefix(dirty, directory+"/")
		})
		if selection.Witness.Kind == affected.WitnessUnboundedReader && !below && !unlisted(selection.UnitID) {
			released[selection.UnitID] = true
		}
	}
	if len(released) == 0 {
		return keep
	}
	input.Selected = slices.DeleteFunc(input.Selected, func(id string) bool { return released[id] })
	for id := range released {
		delete(input.SelectedTests, id)
	}
	if len(released) == outside && !slices.Contains(graph.Frontier(), golang.FrontierModulePath) {
		input.Unknown = slices.DeleteFunc(input.Unknown, func(entry sessiontest.Unknown) bool {
			return entry.Reason == affected.UnknownLanguageFrontier && entry.Detail == golang.FrontierModulePath
		})
	}
	return func(id string) bool { return !released[id] && keep(id) }
}

// testGoModuleMode reports whether the go command that would run the tests
// says GO111MODULE is on or unset. Only the go command knows the value: it may
// come from the environment, the declared environment or its own
// configuration file (go env -w, GOENV). A failed query is no proof.
func testGoModuleMode(root string, goEnv []string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "go", "env", "GO111MODULE")
	command.Dir = root
	// The answer needs no newer toolchain, so none is fetched for it.
	command.Env = append(append(os.Environ(), goEnv...), "GOTOOLCHAIN=local")
	output, err := command.Output()
	value := strings.TrimSpace(string(output))
	return err == nil && (value == "" || value == "on")
}

// testReadOptional reads at most MaxDocumentBytes through the opened
// descriptor of a regular file, never blocking on a FIFO; nil means absent,
// not regular, changed while opened, unreadable or over the bound.
func testReadOptional(name string) []byte {
	data, err := readBoundedFile(name, sessiontest.MaxDocumentBytes)
	if err != nil {
		return nil
	}
	return data
}

// testSourceIdentity is the STR-V0-017 source identity: HEAD, its tree and
// every dirty path's content digest.
func testSourceIdentity(ctx context.Context, gitExecutable, root string) (sessiontest.SourceIdentity, error) {
	identity, _, err := testObserveSource(ctx, gitExecutable, root)
	return identity, err
}

// testObserveSource is testSourceIdentity that also returns the HEAD and
// dirty set it read, which the plan's compile then reuses (AFP-V0-824).
func testObserveSource(ctx context.Context, gitExecutable, root string) (sessiontest.SourceIdentity, *affectedObservation, error) {
	head, err := affectedHeadRevision(ctx, gitExecutable, root)
	if err != nil {
		return sessiontest.SourceIdentity{}, nil, err
	}
	return testObserveSourceAt(ctx, gitExecutable, root, head)
}

// testObserveSourceAt is testObserveSource for an already-resolved HEAD.
func testObserveSourceAt(ctx context.Context, gitExecutable, root, head string) (sessiontest.SourceIdentity, *affectedObservation, error) {
	deadline, cancel := context.WithTimeout(ctx, affectedRevisionDeadline)
	defer cancel()
	tree, err := hermeticGitCommand(deadline, gitExecutable, root, "rev-parse", "--verify", "--quiet", head+"^{tree}").Output()
	if err != nil {
		return sessiontest.SourceIdentity{}, nil, errors.New("HEAD tree cannot be read")
	}
	dirty, err := affected.DirtyPaths(ctx, gitExecutable, root)
	if err != nil {
		return sessiontest.SourceIdentity{}, nil, err
	}
	identity, err := sessiontest.Identify(root, head, strings.TrimSpace(string(tree)), dirty)
	if err != nil {
		return sessiontest.SourceIdentity{}, nil, err
	}
	return identity, &affectedObservation{revision: head, dirty: dirty}, nil
}

func testVerdict(stderr io.Writer, m sessiontest.Manifest) {
	switch m.Scope {
	case sessiontest.ScopeFull:
		_, _ = fmt.Fprintf(stderr, "corvint-test: FALLBACK %s\n", m.Reason)
	case sessiontest.ScopeNothing:
		_, _ = fmt.Fprintf(stderr, "corvint-test: NOTHING %s\n", m.Reason)
	default:
		_, _ = fmt.Fprintf(stderr, "corvint-test: NARROWED %d execution units\n", len(m.Units))
		if sliced := m.SlicedUnits(); sliced != 0 {
			bySource := 0
			for _, unit := range m.Units {
				if unit.Slice == sessiontest.SliceSelected && (strings.HasPrefix(unit.Reason, "selected: the tests reaching ") || strings.HasPrefix(unit.Reason, "selected: no test reaches ")) {
					bySource++
				}
			}
			if sliced > bySource {
				_, _ = fmt.Fprintf(stderr, "corvint-test: SLICED %d of them to the test functions of their changed test files\n", sliced-bySource)
			}
			if bySource != 0 {
				_, _ = fmt.Fprintf(stderr, "corvint-test: SLICED %d of them to the test functions their changed functions reach (TSP-V0-006)\n", bySource)
			}
		}
	}
	for _, entry := range m.Excluded {
		_, _ = fmt.Fprintf(stderr, "corvint-test: EXCLUDED %s\n", entry)
	}
	for _, reason := range m.Incomplete {
		_, _ = fmt.Fprintf(stderr, "corvint-test: INCOMPLETE %s\n", reason)
	}
	for _, check := range m.Checks {
		_, _ = fmt.Fprintf(stderr, "corvint-test: still required, not run: %s\n", check)
	}
	if len(m.Incomplete) != 0 {
		// STR-V0-120 (V1-3530): one verdict the dry-run JSON verdict matches.
		_, _ = fmt.Fprintf(stderr, "corvint-test: VERDICT INCOMPLETE: scope %s is planned but cannot run complete (%s); exit 3 is INCOMPLETE, not FAIL\n", m.Scope, m.Incomplete[0])
	}
}

// testSelectionVerdict prints the SLF-V1-007 selection verdict: one
// SELECTION line with the scope and each runner's R16 tier, then one EFFECT
// line per plan.unknown entry with its effect and hint.
func testSelectionVerdict(stderr io.Writer, selection sessiontest.SelectionVerdict) {
	_, _ = fmt.Fprintln(stderr, "corvint-test: SELECTION "+testSelectionWords(selection))
	for _, entry := range selection.Unknown {
		_, _ = fmt.Fprintf(stderr, "corvint-test: EFFECT %s %s %s: %s\n", entry.Effect, entry.Reason, textWord(entry.Detail), textWord(entry.Hint))
	}
}

// testSelectionWords is the verdict in one line: the scope, each runner's
// R16 tier and the count of entries per effect.
func testSelectionWords(selection sessiontest.SelectionVerdict) string {
	line := selection.Scope
	for _, runner := range selection.Runners {
		line += " " + runner.Runner + "=" + runner.Tier
	}
	for _, count := range selection.EffectCounts() {
		line += " " + count
	}
	return line
}

// testPlanVerdict is the dry-run verdict: INCOMPLETE when the plan cannot
// run complete, else PLANNED (STR-V0-120).
func testPlanVerdict(m sessiontest.Manifest) string {
	if len(m.Incomplete) != 0 {
		return "INCOMPLETE"
	}
	return "PLANNED"
}

// testDryRun prints the shard's run set and argv and executes nothing but
// the Git reads planning needed; --manifest names the only file it writes.
func testDryRun(m sessiontest.Manifest, digest string, declared sessiontest.Declared, root string, options testOptions, inventory testinventory.Verdict, selection sessiontest.SelectionVerdict, stdout, stderr io.Writer) int {
	type plannedJSON struct {
		Adapter string             `json:"adapter"`
		Argv    []string           `json:"argv"`
		Dir     string             `json:"dir,omitempty"`
		Env     []string           `json:"env"`
		Units   []sessiontest.Unit `json:"units"`
	}
	planned := []plannedJSON{}
	invocations := sessiontest.Invocations(m, declared, options.shard, root, options.confine)
	for _, invocation := range invocations {
		planned = append(planned, plannedJSON{invocation.Adapter, invocation.Argv, invocation.Dir, invocation.Env, invocation.Units})
	}
	document := map[string]any{
		"checks": m.Checks, "incomplete": m.Incomplete, "invocations": planned, "manifestDigest": digest,
		"noSuite": m.NoSuite, "placement": m.Placement, "reason": m.Reason, "scope": m.Scope, "shardCount": m.ShardCount, "shardIndex": options.shard,
		"verdict": testPlanVerdict(m), "inventory": inventory, "selectionVerdict": selection,
	}
	if options.manifest != "" {
		encoded, err := sessiontest.Encode(m)
		if err == nil {
			err = sessiontest.WriteFile(options.manifest, encoded)
		}
		if err != nil {
			emitError(stderr, &gokernel.Error{Code: "invalid-arguments", Message: "the manifest cannot be written: " + err.Error()})
			return 2
		}
	}
	switch {
	case options.pins:
		// The pins report was written in place of the JSON plan (TSP-V0-944).
	case testSummarySelected(options):
		// SLF-V1-007: the summary keeps the selection verdict, bounded like
		// every other summary item, inside the same budget.
		line := "  selection: " + summaryClip(testSelectionWords(selection), testSummaryItem) + "\n" +
			"  inventory: " + inventoryVerdictLine(inventory) + "\n"
		_, _ = io.WriteString(stdout, testDryRunSummaryBudget(m, digest, invocations, options.shard, testSummaryLimit-options.summaryNoticeBytes-len(line))+line)
	default:
		encoded, err := gokernel.CanonicalJSON(document)
		if err != nil {
			emitError(stderr, err)
			return 2
		}
		_, _ = stdout.Write(append(encoded, '\n'))
	}
	if !testSummarySelected(options) {
		testWholeReasons(invocations, m.Reason, stderr)
		testContractNotices(invocations, stderr)
	}
	if len(m.Incomplete) != 0 {
		return testCommandExit[sessiontest.ResultIncomplete]
	}
	return 0
}

// testExecute runs one shard. A supplied --manifest must equal the one this
// shard recomputed (STR-V0-018); a signal kills the running group and ends
// the shard INCOMPLETE without any fallback (STR-V0-014).
func testExecute(ctx context.Context, root string, options testOptions, m sessiontest.Manifest, digest string, input sessiontest.Input, identify func(context.Context) (sessiontest.SourceIdentity, error), stdout, stderr io.Writer) (sessiontest.Receipt, int) {
	tool := "corvint " + version + " (build " + build + ")"
	if options.manifest != "" {
		_, suppliedDigest, err := sessiontest.ReadManifest(options.manifest)
		if err == nil && suppliedDigest != digest {
			err = errors.New("it differs from the manifest this shard recomputed")
		}
		if err != nil {
			receipt := sessiontest.NewReceipt(m, digest, options.shard, tool)
			receipt.Incomplete = append(receipt.Incomplete, "the supplied manifest is not usable: "+err.Error())
			return sessiontest.Finish(receipt, m), 0
		}
	}
	codes := dogfoodSignalCodes()
	notified := make(chan os.Signal, 1)
	signals := make([]os.Signal, 0, len(codes))
	for received := range codes {
		signals = append(signals, received)
	}
	signal.Notify(notified, signals...)
	defer signal.Stop(notified)
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var received os.Signal
	done := make(chan struct{})
	go func() {
		defer close(done)
		select {
		case value := <-notified:
			received = value
			cancel()
		case <-runCtx.Done():
		}
	}()
	runner := &sessiontest.Runner{
		Budget: testBudget, Confine: options.confine, Declared: input.Declared, Environ: os.Environ(),
		Errors: stderr, Output: stdout, Recheck: identify, Root: root, Tool: tool, Universe: input.Universe,
	}
	receipt := runner.Execute(runCtx, m, digest, options.shard)
	cancel()
	<-done
	if received != nil {
		receipt.Incomplete = append(receipt.Incomplete, fmt.Sprintf("terminated by signal %v; owned process groups killed; no fallback started", received))
		return sessiontest.Finish(receipt, m), codes[received]
	}
	return receipt, 0
}

// testBudget is package state so fixture tests can shorten the shard budget;
// zero selects the profile default (sessiontest.Runner.ShardBudget).
var testBudget time.Duration

// testDefaultReceiptPath is <git-dir>/corvint/test-run[.I].json. A --runner
// job names its runner too (test-run.RUNNER[.I].json), so two runners' jobs in
// one checkout keep both receipts (GHA-V1-005).
func testDefaultReceiptPath(ctx context.Context, gitExecutable, root string, options testOptions) (string, error) {
	gitDir, err := testGitDir(ctx, gitExecutable, root)
	if err != nil {
		return "", err
	}
	base := "test-run."
	if options.runner != "" {
		base += options.runner + "."
	}
	if options.shardCount > 1 {
		base += strconv.Itoa(options.shard) + "."
	}
	return filepath.Join(gitDir, "corvint", base+"json"), nil
}

// testGitDir is the repository's absolute Git directory.
func testGitDir(ctx context.Context, gitExecutable, root string) (string, error) {
	deadline, cancel := context.WithTimeout(ctx, affectedRevisionDeadline)
	defer cancel()
	gitDir, err := hermeticGitCommand(deadline, gitExecutable, root, "rev-parse", "--absolute-git-dir").Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(gitDir)), nil
}

// appendRunEvidence appends a corvint-test-run/0 receipt's bytes as one record of the run evidence
// store at <git-dir>/corvint/evidence: the one writer of `corvint test` and `corvint watch`
// (RVD-V1-004). A failed append is printed as "PREFIX: run-evidence-write-failed CAUSE" and never
// changes the run's exit code (RVD-V1-010).
func appendRunEvidence(ctx context.Context, gitExecutable, root string, encoded []byte, stderr io.Writer, prefix string) {
	gitDir, err := testGitDir(ctx, gitExecutable, root)
	if err == nil {
		_, err = (runevidence.Store{Dir: runevidence.Locate(gitDir)}).Append(encoded)
	}
	if err != nil {
		writeFailed(stderr, prefix, err.Error())
	}
}

// writeFailed prints one run-evidence-write-failed line with its cause (RVD-V1-010).
func writeFailed(stderr io.Writer, prefix, cause string) {
	_, _ = fmt.Fprintf(stderr, "%s: %s %s\n", prefix, runevidence.ReasonWriteFailed, singleLine(cause))
}

// singleLine is text as one line: each run of whitespace becomes one space.
func singleLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

func testWriteReceipt(ctx context.Context, gitExecutable, root string, options testOptions, m sessiontest.Manifest, receipt sessiontest.Receipt, signalExit int, stderr io.Writer) int {
	name := options.receipt
	encoded, err := sessiontest.Encode(receipt)
	if err == nil {
		err = sessiontest.WriteFile(name, encoded)
	}
	if err != nil {
		emitError(stderr, &gokernel.Error{Code: "invalid-arguments", Message: "the receipt cannot be written: " + err.Error()})
		return testCommandExit[sessiontest.ResultIncomplete]
	}
	appendRunEvidence(ctx, gitExecutable, root, encoded, stderr, "corvint-test")
	// testVerdict printed the manifest's exclusions before the run; these are
	// the ones runner discovery proved (STR-V0-5802).
	for _, entry := range receipt.Excluded {
		if !slices.Contains(m.Excluded, entry) {
			_, _ = fmt.Fprintf(stderr, "corvint-test: EXCLUDED %s\n", entry)
		}
	}
	for _, reason := range receipt.Incomplete {
		_, _ = fmt.Fprintf(stderr, "corvint-test: INCOMPLETE %s\n", reason)
	}
	_, _ = fmt.Fprintf(stderr, "corvint-test: %s %s; receipt %s\n", receipt.Result, receipt.Summary, name)
	if signalExit != 0 {
		return signalExit
	}
	return testCommandExit[receipt.Result]
}

// runTestVerifyShards is the STR-V0-009 fan-in: the expected run comes from
// the manifest, never from the receipts.
func runTestVerifyShards(args []string, stdout, stderr io.Writer) int {
	f := flag.NewFlagSet("test verify-shards", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	manifestPath := f.String("manifest", "", "")
	if err := f.Parse(args); err != nil || *manifestPath == "" || f.NArg() == 0 {
		emitError(stderr, argumentError("usage: corvint test verify-shards --manifest PATH RECEIPT..."))
		return 2
	}
	manifest, digest, err := sessiontest.ReadManifest(*manifestPath)
	if err != nil {
		emitError(stderr, &gokernel.Error{Code: "invalid-arguments", Message: "the manifest is not usable: " + err.Error()})
		return 2
	}
	var receipts []sessiontest.Receipt
	var unreadable, excluded []string
	exclude := func(unit string) {
		if !slices.Contains(excluded, unit) {
			excluded = append(excluded, unit)
		}
	}
	for _, name := range f.Args() {
		receipt, err := sessiontest.ReadReceipt(name)
		if err != nil {
			unreadable = append(unreadable, name+": unreadable receipt: "+err.Error())
			continue
		}
		receipts = append(receipts, receipt)
		// A package outside the selected units, or under the declared Go
		// suite, is excluded with no outcome of its own.
		for _, unit := range sessiontest.BuildExcludedGoUnits(receipt.Excluded) {
			exclude(unit)
		}
		for _, invocation := range receipt.Invocations {
			for _, outcome := range invocation.Outcomes {
				if outcome.Outcome == sessiontest.OutcomeExcluded {
					exclude(outcome.Unit)
				}
			}
		}
	}
	result, reasons := sessiontest.Verify(manifest, digest, receipts, unreadable)
	document := map[string]any{"manifestDigest": digest, "reasons": reasons, "result": result}
	// A PASS never stands for a package no build included (STR-V0-5802).
	if len(excluded) != 0 {
		slices.Sort(excluded)
		document["excluded"] = excluded
	}
	encoded, err := gokernel.CanonicalJSON(document)
	if err != nil {
		emitError(stderr, err)
		return 2
	}
	_, _ = stdout.Write(append(encoded, '\n'))
	return testCommandExit[result]
}

// runTestShards is the STR-V0-050 duration-balanced shard planner. It is a
// read command: it reads the listed files and the duration tables and
// writes only stdout and stderr (invariant 4).
// plannedSlicedPackages counts the packages a plan carries as test slices
// (STR-V0-057).
func plannedSlicedPackages(plan sessiontest.ShardPlan) int {
	packages := map[string]bool{}
	for _, shard := range plan.Shards {
		for _, slice := range shard.Slices {
			packages[slice.Package] = true
		}
	}
	return len(packages)
}

func runTestShards(args []string, stdout, stderr io.Writer) int {
	f := flag.NewFlagSet("test shards", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	count := f.Int("count", 0, "")
	runs := f.Int("runs", sessiontest.DefaultHistoryRuns, "")
	files := f.String("files", "", "")
	testSlices := f.String("test-slices", "", "")
	splitAllow := f.String("split-allow", "", "")
	var durations []string
	f.Func("durations", "", func(value string) error {
		if value == "" {
			return errors.New("empty")
		}
		durations = append(durations, value)
		return nil
	})
	usage := fmt.Sprintf("usage: corvint test shards --count N (1 to %d) --files PATH [--durations PATH]... [--runs K (1 to %d)] [--test-slices PATH --split-allow PATH]", sessiontest.MaxShardPlanShards, sessiontest.MaxHistoryRuns)
	if err := f.Parse(args); err != nil || f.NArg() != 0 || *files == "" || *count < 1 || *count > sessiontest.MaxShardPlanShards ||
		*runs < 1 || *runs > sessiontest.MaxHistoryRuns || (*testSlices == "") != (*splitAllow == "") {
		emitError(stderr, argumentError(usage))
		return 2
	}
	raw := testReadOptional(*files)
	if raw == nil {
		emitError(stderr, argumentError("--files "+*files+" is not a readable regular file of at most 1 MiB"))
		return 2
	}
	listed, err := sessiontest.ListedFiles(raw)
	if err != nil {
		emitError(stderr, argumentError("--files "+*files+": "+err.Error()))
		return 2
	}
	// STR-V0-057: both slice inputs or neither; an unreadable one is refused,
	// an unusable one splits nothing.
	var allowRaw, slicesRaw []byte
	for _, input := range []struct {
		flag, path string
		raw        *[]byte
	}{{"--test-slices", *testSlices, &slicesRaw}, {"--split-allow", *splitAllow, &allowRaw}} {
		if input.path == "" {
			continue
		}
		if *input.raw = testReadOptional(input.path); *input.raw == nil {
			emitError(stderr, argumentError(input.flag+" "+input.path+" is not a readable regular file of at most 1 MiB"))
			return 2
		}
	}
	history := make([]sessiontest.History, 0, len(durations))
	// Over MaxHistoryRuns tables is the STR-V0-053 fallback; none is read.
	for _, name := range durations {
		entry := sessiontest.History{Name: name}
		if len(durations) <= sessiontest.MaxHistoryRuns {
			entry.Raw = testReadOptional(name)
		}
		history = append(history, entry)
	}
	plan, err := sessiontest.PlanShardsSliced(listed, *count, *runs, history, allowRaw, slicesRaw)
	if err != nil {
		emitError(stderr, argumentError(err.Error()))
		return 2
	}
	encoded, err := sessiontest.EncodeShardPlan(plan)
	if err != nil {
		emitError(stderr, err)
		return 2
	}
	if plan.Fallback != "" {
		fmt.Fprintln(stderr, "corvint-test: shards FALLBACK "+plan.Fallback)
	} else {
		sliced := ""
		if packages := plannedSlicedPackages(plan); packages != 0 {
			sliced = fmt.Sprintf(", %d sliced", packages)
		}
		fmt.Fprintf(stderr, "corvint-test: shards %d files over %d shards from %d runs, %d unknown%s\n", len(listed), plan.Count, len(plan.History), len(plan.Unknown), sliced)
	}
	_, _ = stdout.Write(encoded)
	return 0
}

// testLineUnits turns a line selection into the manifest's lineIndex record
// and, for a NARROWED one, each decided package's line unit (GLS-V0-020).
func testLineUnits(sel linecov.Selection) (string, map[string]sessiontest.LineUnit) {
	record := sel.State + " " + sel.Reason
	if sel.Index != nil {
		record = sel.State + " " + sel.Index.Digest
	}
	if sel.State != linecov.StateNarrowed {
		return record, nil
	}
	units := map[string]sessiontest.LineUnit{}
	for _, u := range sel.Units {
		pkg, ok := strings.CutPrefix(u.Unit, "go:")
		if !ok {
			continue
		}
		switch u.Mode {
		case linecov.Exclude:
			units[pkg] = sessiontest.LineUnit{Mode: "exclude", Reason: fmt.Sprintf("excluded by line coverage: none of its %d tests executed a changed line (GLS-V0-020)", u.Declared)}
		case linecov.Compile:
			units[pkg] = sessiontest.LineUnit{Mode: "compile", Pattern: "^$", Reason: "selected: no test executed a changed line; build and vet only (GLS-V0-020)"}
		case linecov.Tests:
			units[pkg] = sessiontest.LineUnit{Mode: "tests", Pattern: u.Run, Reason: fmt.Sprintf("selected: %d of %d tests executed a changed line (GLS-V0-020)", len(u.Kept), u.Declared)}
		}
	}
	return record, units
}

// testSummarySelected chooses the bounded local/default or explicit summary projection.
// Its verdict and whole-package advice live inside the same output budget (STR-V0-7313).
func testSummarySelected(options testOptions) bool {
	return options.dryRun && !options.pins && (options.summary || !options.full && options.profile != sessiontest.ProfileCI)
}

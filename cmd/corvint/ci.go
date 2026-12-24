// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Beamfall/corvint/internal/ciplan"
	"github.com/Beamfall/corvint/internal/gokernel"
	"github.com/Beamfall/corvint/internal/sessiontest"
	"github.com/Beamfall/corvint/internal/testid"
	"github.com/Beamfall/corvint/internal/testinventory"
	"github.com/Beamfall/corvint/internal/testrunner/killswitch"
)

const ciHelp = `Plan one CI pipeline once and report on it (experimental, GHA-V1).

Usage:
  corvint [--root PATH] ci plan --base FULL_COMMIT_ID --out PATH
    [--go-shards N] [--durations PATH]... [--accept-stale-binary]
  corvint ci manifest --plan PATH --plan-digest DIGEST --runner NAME --out PATH
  corvint ci summary --plan PATH --plan-digest DIGEST [--archive-digest DIGEST]
  corvint ci shadow-report --plan PATH --plan-digest DIGEST
    --full-plan PATH --full-plan-digest DIGEST [--out PATH] RECEIPT...

plan writes one corvint-ci-plan/0 artifact: the selection corvint test
makes for the same base, split into one manifest per test runner, and the
job matrix. It prints one line of JSON (corvint-ci-plan-output/0) with the
members plan (the path), planDigest, matrix, jobs, full and reasonCodes;
matrix is usable with fromJSON as a job matrix, and jobs is 0 when nothing
is selected. --go-shards (1 to 64, default 1) spreads the selected Go
packages; repeated --durations tables of earlier runs balance them. Write
PATH outside the checkout: an untracked file changes the source identity.

Each matrix job runs one shard of the plan and never plans again:
  corvint test --base FULL_COMMIT_ID --placement measured --shard-plan PATH
    --plan-digest DIGEST --runner NAME --shard I/N

manifest writes one runner's manifest for corvint test verify-shards.
summary prints a bounded Markdown job summary. shadow-report compares the
plan with the receipts of a full run of the same tree, planned under
CORVINT_SELECTION=full: --out writes corvint-ci-shadow-report/0 JSON and
stdout gets a Markdown section naming every would-be miss. It is INCOMPLETE
when a receipt is missing or a run failed without naming a failing test. The
full run costs a full run.

Refusals (exit 2, nothing written): ci-plan-unsupported for another profile
or an unknown member; ci-plan-digest-mismatch when the bytes are not the
published ones; ci-plan-invalid; ci-plan-incomplete when nothing can be
planned; kill-switch-value-unknown for an unknown CORVINT_SELECTION.
A job refuses with ci-plan-kill-switch-mismatch a plan made without the kill
switch now in force.
Exit: 0 done, 2 usage or refusal, 3 an INCOMPLETE shadow report.
Writes: --out only, replaced through a temporary file.

Example:
  corvint ci plan --base HEAD~1 --out "$RUNNER_TEMP/ci-plan.json"
`

const (
	// ciCodeIncomplete refuses a plan that could name no unit to run.
	ciCodeIncomplete = "ci-plan-incomplete"
	// ciCodeSourceMismatch refuses to run a plan in another tree.
	ciCodeSourceMismatch = "ci-plan-source-mismatch"
	// ciCodeKillSwitchMismatch refuses to run a plan made without the
	// kill switch now in force.
	ciCodeKillSwitchMismatch = "ci-plan-kill-switch-mismatch"
)

const ciUsage = "usage: corvint ci plan|manifest|summary|shadow-report; see corvint ci --help"

var ciVerbs = []string{"plan", "manifest", "summary", "shadow-report"}

// ciTypedReason is the `CODE: text` form of a planner's typed reason.
var ciTypedReason = regexp.MustCompile(`^([a-z][a-z0-9]*(?:-[a-z0-9]+)+): `)

// ciInvocation recognises `[--root PATH] ci ...`.
func ciInvocation(args []string) (string, []string, bool) {
	root := ""
	for len(args) > 0 {
		if args[0] == "--root" {
			if !rootPreambleValue(args, 1) {
				return "", nil, false
			}
			root, args = args[1], args[2:]
			continue
		}
		value, ok := strings.CutPrefix(args[0], "--root=")
		if !ok {
			break
		}
		root, args = value, args[1:]
	}
	if len(args) == 0 || args[0] != "ci" {
		return "", nil, false
	}
	return root, args[1:], true
}

func runCI(ctx context.Context, root string, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		emitError(stderr, argumentError("a subcommand is required; "+ciUsage))
		return 2
	}
	if last := args[len(args)-1]; len(args) <= 2 && (last == "--help" || last == "-h") && (len(args) == 1 || slices.Contains(ciVerbs, args[0])) {
		_, _ = io.WriteString(stdout, ciHelp)
		return 0
	}
	verb, args := args[0], args[1:]
	var err error
	code := 0
	switch verb {
	case "plan":
		err = runCIPlan(ctx, root, args, stdout, stderr)
	case "manifest":
		err = runCIManifest(ctx, root, args)
	case "summary":
		err = runCISummary(args, stdout)
	case "shadow-report":
		code, err = runCIShadowReport(ctx, root, args, stdout)
	default:
		err = argumentError(fmt.Sprintf("unknown ci subcommand %q; %s", verb, ciUsage))
	}
	if err != nil {
		emitError(stderr, err)
		return 2
	}
	return code
}

// ciFlags parses flags that may each be given once, all but optional ones
// required.
type ciFlags struct {
	set      *flag.FlagSet
	required map[string]*string
	seen     map[string]bool
}

func newCIFlags(name string) *ciFlags {
	f := &ciFlags{set: flag.NewFlagSet(name, flag.ContinueOnError), required: map[string]*string{}, seen: map[string]bool{}}
	f.set.SetOutput(io.Discard)
	return f
}

func (f *ciFlags) text(name string, required bool) *string {
	value := new(string)
	f.set.Func(name, "", func(given string) error {
		if f.seen[name] || given == "" {
			return errors.New("repeated or empty")
		}
		f.seen[name], *value = true, given
		return nil
	})
	if required {
		f.required[name] = value
	}
	return value
}

func (f *ciFlags) parse(args []string, positional bool) error {
	command := "corvint ci " + f.set.Name()
	if err := f.set.Parse(args); err != nil {
		return argumentError(command + ": " + err.Error() + "; see corvint ci --help")
	}
	missing := []string{}
	for name := range f.required {
		if !f.seen[name] {
			missing = append(missing, "--"+name)
		}
	}
	slices.Sort(missing)
	switch {
	case len(missing) != 0:
		return argumentError(command + " needs " + strings.Join(missing, ", ") + "; see corvint ci --help")
	case !positional && f.set.NArg() != 0:
		return argumentError(fmt.Sprintf("%s: unexpected argument %q; see corvint ci --help", command, f.set.Arg(0)))
	}
	return nil
}

// readCIPlan reads one artifact against the digest the plan job published
// (GHA-V1-018).
func readCIPlan(name, published string) (ciplan.Plan, error) {
	raw, err := readBoundedFile(name, ciplan.MaxBytes)
	if err != nil {
		return ciplan.Plan{}, &gokernel.Error{Code: ciplan.CodeInvalid, Message: name + " is not a readable regular file of at most " + strconv.Itoa(ciplan.MaxBytes) + " bytes: " + err.Error()}
	}
	return ciplan.Decode(name, raw, published)
}

// checkCIOutput refuses a tracked file, Git metadata or another path that an
// artifact must not replace, in the repository around root and in the one
// around the file. The result job of the documented workflow has no checkout,
// and then nothing needs protection. A bare repository has no .git entry and
// is not recognised.
func checkCIOutput(ctx context.Context, root, name string) error {
	if root == "" {
		root = "."
	}
	directory, err := filepath.Abs(root)
	if err != nil {
		return argumentError("--root " + root + ": " + err.Error())
	}
	output, err := filepath.Abs(name)
	if err != nil {
		return argumentError("--out " + name + ": " + err.Error())
	}
	own := repositoryAround(testResolveExisting(directory))
	holder := repositoryAround(testResolveExisting(filepath.Dir(output)))
	for _, top := range slices.Compact([]string{own, holder}) {
		if top == "" {
			continue
		}
		git, err := exec.LookPath("git")
		if err != nil {
			return affectedGitExecutableRefusal()
		}
		err = testCheckOutputPath(ctx, git, top, name)
		// A new file in a repository this command does not read, such as one
		// around the checkout, changes no source identity it binds.
		if err != nil && !(top != own && errors.Is(err, errOutputNotIgnored)) {
			return argumentError("--out " + name + ": " + err.Error())
		}
	}
	return nil
}

// repositoryAround is directory or its nearest parent with a .git entry, or
// empty. An entry that cannot be examined counts as one.
func repositoryAround(directory string) string {
	for {
		if _, err := os.Lstat(filepath.Join(directory, ".git")); !errors.Is(err, fs.ErrNotExist) { //nolint:gosec // G703: only the existence of a .git entry above the caller's own --root or --out path is read
			return directory
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			return ""
		}
		directory = parent
	}
}

func writeCIFile(name string, content []byte) error {
	if err := sessiontest.WriteFile(name, content); err != nil {
		return argumentError("--out " + name + " cannot be written: " + err.Error())
	}
	return nil
}

// runCIPlan is `corvint ci plan` (GHA-V1-004): the ordinary `corvint test`
// plan, split by runner.
func runCIPlan(ctx context.Context, root string, args []string, stdout, stderr io.Writer) error {
	f := newCIFlags("plan")
	base, out := f.text("base", true), f.text("out", true)
	goShards := f.set.Int("go-shards", 1, "")
	accept := f.set.Bool("accept-stale-binary", false, "")
	durations := []string{}
	f.set.Func("durations", "", func(value string) error {
		if value == "" {
			return errors.New("empty")
		}
		durations = append(durations, value)
		return nil
	})
	if err := f.parse(args, false); err != nil {
		return err
	}
	switch {
	case !validBaseArgument(*base):
		return argumentError("corvint ci plan needs --base FULL_COMMIT_ID, an unambiguous prefix or a revision such as HEAD~1")
	case *goShards < 1 || *goShards > sessiontest.MaxShardPlanShards:
		return argumentError(fmt.Sprintf("--go-shards must be an integer from 1 to %d", sessiontest.MaxShardPlanShards))
	}
	// GHA-V1-009: the kill switch is read before any planning.
	selectionSwitch, err := killswitch.FromEnv(os.Getenv)
	if err != nil {
		return &gokernel.Error{Code: killswitch.CodeUnknown, Message: err.Error()}
	}
	tree, err := openCITree(ctx, root, *base, *accept, "ci plan", stderr)
	if err != nil {
		return err
	}
	if err := checkCIOutput(ctx, tree.root, *out); err != nil {
		return err
	}
	history := make([]sessiontest.History, 0, len(durations))
	for _, name := range durations {
		entry := sessiontest.History{Name: name}
		if len(durations) <= sessiontest.MaxHistoryRuns {
			entry.Raw = testReadOptional(name)
		}
		history = append(history, entry)
	}
	selectionSwitch = withConfirmedMisses(ctx, tree.root, selectionSwitch, true, tree.base, "HEAD")
	plan, err := tree.plan(ctx, selectionSwitch, *goShards, history)
	if err != nil {
		return err
	}
	encoded, digest, err := ciplan.Encode(plan)
	if err != nil {
		return &gokernel.Error{Code: ciplan.CodeInvalid, Message: err.Error()}
	}
	if err := writeCIFile(*out, encoded); err != nil {
		return err
	}
	return emit(stdout, ciplan.Output{
		Full: plan.Full, Jobs: len(plan.Matrix.Include), Matrix: plan.Matrix, Plan: *out,
		PlanDigest: digest, Profile: ciplan.OutputProfile, ReasonCodes: plan.ReasonCodes,
	})
}

// ciTree is one checkout a CI job plans or runs in.
type ciTree struct {
	root, base, git string
	source          sessiontest.SourceIdentity
	observed        *affectedObservation
}

// openCITree resolves the checkout as `corvint test` does: the explicit
// root, the base, one HEAD read, the stale-binary refusal (AFP-V0-9730) and
// the source identity.
func openCITree(ctx context.Context, root, base string, accept bool, command string, stderr io.Writer) (ciTree, error) {
	if root == "" {
		root = "."
	}
	tree := ciTree{}
	var err error
	if tree.root, err = resolveExplicitRoot(root); err != nil {
		return tree, err
	}
	if tree.base, err = resolveBaseArgument(tree.root, base); err != nil {
		return tree, err
	}
	if tree.git, err = exec.LookPath("git"); err != nil {
		return tree, affectedGitExecutableRefusal()
	}
	started := time.Now()
	head, headErr := affectedHeadRevision(ctx, tree.git, tree.root)
	if freshness := selfBinaryStaleAt(ctx, tree.root, &headRead{revision: head, elapsed: time.Since(started)}); freshness.Code != "" {
		if freshness.Code == selfBinaryStaleCode && !accept {
			return tree, selfBinaryStaleRefusal(freshness, command)
		}
		_, _ = fmt.Fprintf(stderr, "corvint-test: DEGRADED %s: %s\n", freshness.Code, selfBinaryNotice(freshness))
	}
	if headErr != nil {
		tree.source, tree.observed, err = testObserveSource(ctx, tree.git, tree.root)
	} else {
		tree.source, tree.observed, err = testObserveSourceAt(ctx, tree.git, tree.root, head)
	}
	if err != nil {
		return tree, &gokernel.Error{Code: "invalid-arguments", Message: command + " cannot capture the source identity: " + err.Error()}
	}
	return tree, nil
}

// plan builds the manifest `corvint test` builds for the same base and
// splits it by runner. The selection is made once; the second Build only
// places the selected Go packages on their shards.
func (t ciTree) plan(ctx context.Context, selectionSwitch killswitch.Switch, goShards int, history []sessiontest.History) (ciplan.Plan, error) {
	options := testOptions{base: t.base, placement: sessiontest.PlacementUniverse, profile: sessiontest.ProfileLocal, shardCount: 1}
	input, details := testRunInput(ctx, t.root, options, t.source, t.observed)
	if input.Declared.Invalid {
		return ciplan.Plan{}, &gokernel.Error{Code: "test-commands-invalid", Message: input.Declared.Unreadable}
	}
	testInventoryScope(ctx, t.root, &input, selectionSwitch)
	if err := testE2EConfigRefusal(t.root, details.e2e, input); err != nil {
		return ciplan.Plan{}, err
	}
	if input.PlanError == "" && len(input.SelectionIncomplete) != 0 {
		// GHA-V1-006: a selection that cannot be read is a full run here,
		// not an INCOMPLETE one, so the pipeline still tests the change.
		input.PlanError = strings.Join(input.SelectionIncomplete, "; ")
		input.SelectionIncomplete = nil
	}
	manifest, err := sessiontest.Build(input)
	if err != nil {
		return ciplan.Plan{}, argumentError(err.Error())
	}
	if len(manifest.Incomplete) != 0 && len(manifest.Units) == 0 {
		return ciplan.Plan{}, &gokernel.Error{Code: ciCodeIncomplete, Message: "nothing can be planned: " + strings.Join(manifest.Incomplete, "; ")}
	}
	if packages := ciGoPackages(manifest); len(packages) != 0 {
		shards, err := sessiontest.PlanShards(packages, min(goShards, len(packages)), sessiontest.DefaultHistoryRuns, history)
		if err != nil {
			return ciplan.Plan{}, argumentError(err.Error())
		}
		input.ShardPlan, input.Placement, input.ShardCount = &shards, sessiontest.PlacementMeasured, shards.Count
		if manifest, err = sessiontest.Build(input); err != nil {
			return ciplan.Plan{}, argumentError(err.Error())
		}
	}
	runners, err := ciplan.Split(manifest, input.Instances)
	if err != nil {
		return ciplan.Plan{}, err
	}
	totals := t.totals(ctx, input)
	for i := range runners {
		runner := &runners[i]
		if selectionSwitch.Full(runner.Runner) {
			runner.Full, runner.Reason = true, manifest.KillSwitch
		}
		if total, ok := totals[runner.Runner]; ok {
			runner.Total = &total
			if runner.Full {
				// A full command is one unit that runs them all.
				runner.Selected = total
			}
		}
	}
	plan := ciplan.Plan{
		Base: t.base, Checks: slices.Clone(manifest.Checks), Consumers: ciConsumers(input.Declared),
		Full: manifest.Scope == sessiontest.ScopeFull, GoUniverse: input.Universe, Head: manifest.Source.Head,
		KillSwitch: manifest.KillSwitch, Matrix: ciplan.MatrixOf(runners), Reason: manifest.Reason, Runners: runners,
		SourceDigest: manifest.SourceDigest, Version: "corvint " + version + " (build " + build + ")",
	}
	if plan.Checks == nil {
		plan.Checks = []string{}
	}
	plan.Reasons = ciReasons(manifest, input)
	plan.ReasonCodes = []string{}
	for _, reason := range plan.Reasons {
		plan.ReasonCodes = append(plan.ReasonCodes, reason.Code)
	}
	slices.Sort(plan.ReasonCodes)
	plan.ReasonCodes = slices.Compact(plan.ReasonCodes)
	plan.EstimatedSavedMilliseconds = ciEstimatedSaved(manifest, input.Universe, history)
	return plan, nil
}

// ciGoPackages are the distinct root-module Go packages the manifest runs.
func ciGoPackages(m sessiontest.Manifest) []string {
	packages := []string{}
	for _, unit := range m.Units {
		if name, ok := strings.CutPrefix(unit.Unit, "go:"); ok && unit.Adapter == sessiontest.AdapterGo {
			packages = append(packages, name)
		}
	}
	slices.Sort(packages)
	return slices.Compact(packages)
}

func ciConsumers(declared sessiontest.Declared) []sessiontest.LanguageCommand {
	consumers := []sessiontest.LanguageCommand{}
	for _, command := range declared.Languages {
		if strings.HasPrefix(command.Language, "declared-consumer:") {
			consumers = append(consumers, command)
		}
	}
	return consumers
}

// totals counts each runner's units: Go packages, or for another runner the
// test files its instances' own patterns match at HEAD. A runner it cannot
// count is absent.
func (t ciTree) totals(ctx context.Context, input sessiontest.Input) map[string]int {
	totals := map[string]int{}
	if len(input.Universe) != 0 {
		totals[testid.Go] = len(input.Universe)
	}
	tree, err := testinventory.NewCommitTree(ctx, testinventory.Git{Executable: t.git, Root: t.root}, t.source.Head)
	if err != nil {
		return totals
	}
	files, err := tree.Files()
	if err != nil {
		return totals
	}
	instances := testinventory.Detect(files, tree.Read)
	for _, instance := range instances {
		if instance.Runner != testid.Go {
			totals[instance.Runner] += len(testinventory.Candidates(files, instance, instances))
		}
	}
	return totals
}

// ciReasons lists every reason the plan is as wide as it is: the scope's
// own, each unknown's effect, each whole unit's and the kill switch.
func ciReasons(m sessiontest.Manifest, input sessiontest.Input) []ciplan.Reason {
	reasons := []ciplan.Reason{}
	add := func(code, text string) {
		if match := ciTypedReason.FindStringSubmatch(strings.TrimPrefix(text, "no plan: ")); code == "" && match != nil {
			code = match[1]
		}
		if code == "" {
			code = strings.ToLower(m.Scope)
		}
		if reason := (ciplan.Reason{Code: code, Text: text}); text != "" && !slices.Contains(reasons, reason) {
			reasons = append(reasons, reason)
		}
	}
	if m.KillSwitch != "" {
		add("kill-switch", m.KillSwitch)
	}
	if m.Scope == sessiontest.ScopeFull && m.Reason != m.KillSwitch {
		add("", m.Reason)
	}
	for _, entry := range input.SelectionVerdict().Unknown {
		add(entry.Reason, entry.Detail+" ("+entry.Effect+")")
	}
	for _, unit := range m.Units {
		if unit.Reason != m.KillSwitch {
			add(unit.ReasonCode, unit.Reason)
		}
	}
	for _, incomplete := range m.Incomplete {
		add("", incomplete)
	}
	return reasons
}

// ciEstimatedSaved is the recorded duration of the Go packages the plan
// leaves out, nil unless the durations record every package (GHA-V1-011).
func ciEstimatedSaved(m sessiontest.Manifest, universe []string, history []sessiontest.History) *int64 {
	if len(universe) == 0 || len(history) == 0 {
		return nil
	}
	weights, err := sessiontest.PlanShards(universe, 1, sessiontest.DefaultHistoryRuns, history)
	if err != nil || weights.Fallback != "" || len(weights.Unknown) != 0 {
		return nil
	}
	selected := ciGoPackages(m)
	saved := int64(0)
	for _, name := range universe {
		if _, found := slices.BinarySearch(selected, name); !found {
			saved += weights.WeightMilliseconds[name]
		}
	}
	return &saved
}

// runCIManifest is `corvint ci manifest`: the manifest the result job hands
// to `corvint test verify-shards` (GHA-V1-010).
func runCIManifest(ctx context.Context, root string, args []string) error {
	f := newCIFlags("manifest")
	name, digest, runner, out := f.text("plan", true), f.text("plan-digest", true), f.text("runner", true), f.text("out", true)
	if err := f.parse(args, false); err != nil {
		return err
	}
	plan, err := readCIPlan(*name, *digest)
	if err != nil {
		return err
	}
	selected, ok := plan.Find(*runner)
	if !ok {
		return argumentError(fmt.Sprintf("--runner %q is not in the plan", *runner))
	}
	if err := checkCIOutput(ctx, root, *out); err != nil {
		return err
	}
	encoded, err := sessiontest.Encode(selected.Manifest)
	if err != nil {
		return err
	}
	return writeCIFile(*out, encoded)
}

// runCISummary is `corvint ci summary` (GHA-V1-011).
func runCISummary(args []string, stdout io.Writer) error {
	f := newCIFlags("summary")
	name, digest, archive := f.text("plan", true), f.text("plan-digest", true), f.text("archive-digest", false)
	if err := f.parse(args, false); err != nil {
		return err
	}
	plan, err := readCIPlan(*name, *digest)
	if err != nil {
		return err
	}
	_, err = io.WriteString(stdout, ciplan.Summary(plan, *archive, ciplan.SummaryBytes))
	return err
}

// runCIShadowReport is `corvint ci shadow-report` (GHA-V1-020).
func runCIShadowReport(ctx context.Context, root string, args []string, stdout io.Writer) (int, error) {
	f := newCIFlags("shadow-report")
	name, digest := f.text("plan", true), f.text("plan-digest", true)
	fullName, fullDigest := f.text("full-plan", true), f.text("full-plan-digest", true)
	out := f.text("out", false)
	if err := f.parse(args, true); err != nil {
		return 0, err
	}
	plan, err := readCIPlan(*name, *digest)
	if err != nil {
		return 0, err
	}
	full, err := readCIPlan(*fullName, *fullDigest)
	if err != nil {
		return 0, err
	}
	if *out != "" {
		if err := checkCIOutput(ctx, root, *out); err != nil {
			return 0, err
		}
	}
	receipts, unreadable := []sessiontest.Receipt{}, []string{}
	for _, path := range f.set.Args() {
		receipt, err := sessiontest.ReadReceipt(path)
		if err != nil {
			unreadable = append(unreadable, "the receipt "+path+" is not usable: "+err.Error())
			continue
		}
		receipts = append(receipts, receipt)
	}
	report, err := ciplan.Shadow(plan, full, receipts, unreadable)
	if err != nil {
		return 0, err
	}
	if *out != "" {
		encoded, err := gokernel.CanonicalJSON(report)
		if err != nil {
			return 0, err
		}
		if err := writeCIFile(*out, append(encoded, '\n')); err != nil {
			return 0, err
		}
	}
	if _, err := io.WriteString(stdout, report.Section(ciplan.SummaryBytes)); err != nil {
		return 0, err
	}
	if report.State != ciplan.ShadowComplete {
		return testCommandExit[sessiontest.ResultIncomplete], nil
	}
	return 0, nil
}

// runTestPlanned executes one shard of one runner of a CI plan
// (GHA-V1-005). It makes no selection: the plan is refused, and no test
// runs, unless its digest, base, tree and declaration are this checkout's.
func runTestPlanned(ctx context.Context, root string, options testOptions, selectionSwitch killswitch.Switch, stdout, stderr io.Writer) int {
	refuse := func(err error) int {
		emitError(stderr, err)
		return 2
	}
	plan, err := readCIPlan(options.shardPlan, options.planDigest)
	if err != nil {
		return refuse(err)
	}
	runner, ok := plan.Find(options.runner)
	// GHA-V1-009: a switch turned on after the plan was made refuses the
	// plan, which may be narrower than the switch allows.
	switchMismatch := func() error {
		return &gokernel.Error{Code: ciCodeKillSwitchMismatch, Message: selectionSwitch.Describe() + ", but the plan was made without it; run the plan job again"}
	}
	switch {
	case !ok:
		return refuse(argumentError(fmt.Sprintf("--runner %q is not in the plan", options.runner)))
	case options.shardCount != runner.Manifest.ShardCount:
		return refuse(argumentError(fmt.Sprintf("--shard names %d shards; the plan gives runner %s %d", options.shardCount, options.runner, runner.Manifest.ShardCount)))
	case selectionSwitch.Active() && selectionSwitch.Describe() != plan.KillSwitch && !strings.HasPrefix(plan.KillSwitch, selectionSwitch.Describe()+"; "):
		return refuse(switchMismatch())
	}
	tree, err := openCITree(ctx, root, options.base, options.acceptStaleBinary, "test", stderr)
	if err != nil {
		return refuse(err)
	}
	sourceDigest, err := sessiontest.Digest(tree.source)
	if err != nil {
		return refuse(err)
	}
	if tree.base != plan.Base || sourceDigest != plan.SourceDigest {
		return refuse(&gokernel.Error{Code: ciCodeSourceMismatch, Message: fmt.Sprintf("the plan is for %s..%s, tree %s; this checkout is %s..%s, tree %s", plan.Base, plan.Head, plan.SourceDigest, tree.base, tree.source.Head, sourceDigest)})
	}
	// RSP-V0-037: the plan must also state every confirmed miss this checkout
	// holds, which a planner that does not read the policy leaves out.
	selectionSwitch = withConfirmedMisses(ctx, tree.root, selectionSwitch, true, tree.base, "HEAD")
	if selectionSwitch.Active() && selectionSwitch.Describe() != plan.KillSwitch {
		return refuse(switchMismatch())
	}
	declared := sessiontest.ReadDeclared(tree.root)
	if len(plan.Consumers) != 0 {
		declared.Languages = append(slices.Clone(declared.Languages), plan.Consumers...)
		slices.SortFunc(declared.Languages, func(a, b sessiontest.LanguageCommand) int { return strings.Compare(a.Language, b.Language) })
	}
	declaredDigest, err := sessiontest.Digest(declared)
	if err != nil {
		return refuse(err)
	}
	if declaredDigest != runner.Manifest.DeclaredDigest {
		return refuse(&gokernel.Error{Code: ciCodeSourceMismatch, Message: "the declared test commands are not the ones the plan was made with"})
	}
	if options.receipt == "" {
		if options.receipt, err = testDefaultReceiptPath(ctx, tree.git, tree.root, options); err != nil {
			return refuse(&gokernel.Error{Code: "invalid-arguments", Message: "the default receipt path cannot be resolved; pass --receipt PATH"})
		}
	}
	if err := testCheckOutputPath(ctx, tree.git, tree.root, options.receipt); err != nil {
		return refuse(argumentError("--receipt " + options.receipt + ": " + err.Error()))
	}
	testCommandNotices(runner.Manifest, declared, tree.root, stderr)
	testVerdict(stderr, runner.Manifest)
	planned := sessiontest.Invocations(runner.Manifest, declared, options.shard, tree.root, "")
	testWholeReasons(planned, runner.Manifest.Reason, stderr)
	testContractNotices(planned, stderr)
	identify := func(ctx context.Context) (sessiontest.SourceIdentity, error) {
		return testSourceIdentity(ctx, tree.git, tree.root)
	}
	input := sessiontest.Input{Declared: declared, Universe: plan.GoUniverse}
	receipt, signalExit := testExecute(ctx, tree.root, options, runner.Manifest, runner.ManifestDigest, input, identify, stdout, stderr)
	return testWriteReceipt(ctx, tree.git, tree.root, options, runner.Manifest, receipt, signalExit, stderr)
}

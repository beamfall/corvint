// SPDX-License-Identifier: Apache-2.0

//go:build darwin || linux

package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/capcatalog"
	"github.com/Beamfall/corvint/internal/ciplan"
	"github.com/Beamfall/corvint/internal/gokernel"
	"github.com/Beamfall/corvint/internal/sessiontest"
	"github.com/Beamfall/corvint/internal/testrunner/killswitch"
)

// ciPlanned runs `corvint ci plan` and returns the printed output document.
func ciPlanned(t *testing.T, root, base string, extra ...string) (ciplan.Output, string) {
	t.Helper()
	name := filepath.Join(t.TempDir(), "plan.json")
	args := append([]string{"--root", root, "ci", "plan", "--base", base, "--accept-stale-binary", "--out", name}, extra...)
	code, stdout, stderr := runCLI(t, args...)
	if code != 0 {
		t.Fatalf("ci plan: exit %d stderr %s", code, stderr)
	}
	var output ciplan.Output
	if err := json.Unmarshal([]byte(stdout), &output); err != nil || strings.Count(stdout, "\n") != 1 {
		t.Fatalf("ci plan printed %q: %v", stdout, err)
	}
	return output, stderr
}

func ciDecoded(t *testing.T, output ciplan.Output) ciplan.Plan {
	t.Helper()
	plan, err := readCIPlan(output.Plan, output.PlanDigest)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

// ciJob is the command one matrix entry runs.
func ciJob(root, base string, output ciplan.Output, entry ciplan.Entry, receipt string) []string {
	return []string{"--root", root, "test", "--base", base, "--accept-stale-binary", "--placement", "measured",
		"--shard-plan", output.Plan, "--plan-digest", output.PlanDigest, "--runner", entry.Runner, "--shard", entry.Shard, "--receipt", receipt}
}

func ciRefusal(t *testing.T, stderr string) gokernel.Error {
	t.Helper()
	line := strings.TrimSpace(stderr)
	line = line[strings.LastIndex(line, "\n")+1:]
	var refusal struct {
		Code  string `json:"code"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(line), &refusal); err != nil {
		t.Fatalf("stderr %q: %v", stderr, err)
	}
	return gokernel.Error{Code: refusal.Code, Message: refusal.Error}
}

// GHA-V1-004, GHA-V1-018: one command writes the artifact and prints the
// step outputs; the matrix holds the changed package only.
func TestGHAV1004PlanCommand(t *testing.T) {
	unsetSelection(t)
	root, base, _ := sessionFixture(t, "pass")
	output, _ := ciPlanned(t, root, base)
	if output.Profile != ciplan.OutputProfile || output.Full || output.Jobs != 1 || !slices.Equal(output.Matrix.Include, []ciplan.Entry{{Runner: "go", Shard: "0/1"}}) {
		t.Fatalf("output %+v", output)
	}
	plan := ciDecoded(t, output)
	head := gitOutput(t, root, "rev-parse", "HEAD")
	run, ok := plan.Find("go")
	if !ok || plan.Base != base || plan.Head != head || run.Selected != 1 || run.Total == nil || *run.Total != 2 {
		t.Fatalf("plan %+v", plan)
	}
	if run.Manifest.Units[0].Unit != "go:example.test/m/a" {
		t.Fatalf("units %+v", run.Manifest.Units)
	}
}

// GHA-V1-004: the command refuses what it cannot plan, and writes nothing.
func TestGHAV1004PlanRefusals(t *testing.T) {
	unsetSelection(t)
	root, base, _ := sessionFixture(t, "pass")
	out := filepath.Join(t.TempDir(), "plan.json")
	for name, args := range map[string][]string{
		"no subcommand":     {},
		"no base":           {"plan", "--out", out},
		"no out":            {"plan", "--base", base},
		"repeated":          {"plan", "--base", base, "--base", base, "--out", out},
		"zero shards":       {"plan", "--base", base, "--out", out, "--go-shards", "0"},
		"too many shards":   {"plan", "--base", base, "--out", out, "--go-shards", "65"},
		"a stray argument":  {"plan", "--base", base, "--out", out, "extra"},
		"a tracked output":  {"plan", "--base", base, "--accept-stale-binary", "--out", filepath.Join(root, "go.mod")},
		"summary, no plan":  {"summary"},
		"manifest, no plan": {"manifest", "--runner", "go", "--out", out},
		"shadow, no plan":   {"shadow-report"},
	} {
		code, stdout, stderr := runCLI(t, append([]string{"--root", root, "ci"}, args...)...)
		if code != 2 || stdout != "" {
			t.Errorf("%s: exit %d stdout %q stderr %s", name, code, stdout, stderr)
		}
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("a refused plan left %s: %v", out, err)
	}
}

// GHA-V1-005: every matrix job of a sharded plan runs through `corvint
// test`, no job plans again, the receipts carry the planned manifest and
// together they ran exactly the selected packages.
func TestGHAV1005MatrixJobsRunThePlan(t *testing.T) {
	unsetSelection(t)
	root, base, log := sessionFixture(t, "pass")
	writeInventoryFiles(t, root, map[string]string{"b/b.go": "package b\n\nfunc B() int { return 5 }\n"})
	commitAll(t, root, "change b")
	output, _ := ciPlanned(t, root, base, "--go-shards", "3")
	if output.Jobs != 2 {
		t.Fatalf("two selected packages make %d jobs", output.Jobs)
	}
	planned := sessionRunnerLog(t, log)
	manifest := filepath.Join(t.TempDir(), "manifest.json")
	if code, _, stderr := runCLI(t, "ci", "manifest", "--plan", output.Plan, "--plan-digest", output.PlanDigest, "--runner", "go", "--out", manifest); code != 0 {
		t.Fatalf("ci manifest: exit %d %s", code, stderr)
	}
	verify := []string{"test", "verify-shards", "--manifest", manifest}
	digest := ""
	for _, entry := range output.Matrix.Include {
		receipt := filepath.Join(t.TempDir(), "receipt.json")
		code, _, stderr := runCLI(t, ciJob(root, base, output, entry, receipt)...)
		if code != 0 {
			t.Fatalf("%v: exit %d stderr %s", entry, code, stderr)
		}
		got := readSessionReceipt(t, receipt)
		if digest == "" {
			digest = got.ManifestDigest
		}
		if got.ManifestDigest != digest || got.Result != sessiontest.ResultPass {
			t.Fatalf("%v: receipt digest %s result %s, want %s", entry, got.ManifestDigest, got.Result, digest)
		}
		verify = append(verify, receipt)
	}
	ran := strings.TrimPrefix(sessionRunnerLog(t, log), planned)
	// Each job lists the packages once, to confirm the planned universe
	// (STR-V0-064). A second listing would be a second plan.
	if got := strings.Count(ran, "go list"); got != output.Jobs {
		t.Errorf("%d jobs listed packages %d times:\n%s", output.Jobs, got, ran)
	}
	for _, name := range []string{"example.test/m/a", "example.test/m/b"} {
		if strings.Count(ran, name) != 1 {
			t.Errorf("%s ran %d times:\n%s", name, strings.Count(ran, name), ran)
		}
	}
	if code, stdout, stderr := runCLI(t, verify...); code != 0 {
		t.Fatalf("verify-shards: exit %d stdout %s stderr %s", code, stdout, stderr)
	}
	if code, _, _ := runCLI(t, verify[:len(verify)-1]...); code == 0 {
		t.Fatal("verify-shards accepted a missing shard")
	}
}

// GHA-V1-005, GHA-V1-018: a job runs no test when the plan is not the
// published one, is of a later version, or is for another tree.
func TestGHAV1005JobRefusesAPlanItCannotTrust(t *testing.T) {
	unsetSelection(t)
	root, base, log := sessionFixture(t, "pass")
	output, _ := ciPlanned(t, root, base)
	entry := output.Matrix.Include[0]
	receipt := filepath.Join(t.TempDir(), "receipt.json")
	raw := string(mustRead(t, output.Plan))
	before := sessionRunnerLog(t, log)
	refused := func(name, want string, args []string) {
		t.Helper()
		code, stdout, stderr := runCLI(t, args...)
		if refusal := ciRefusal(t, stderr); code != 2 || stdout != "" || refusal.Code != want {
			t.Errorf("%s: exit %d, code %s (%s), want %s", name, code, refusal.Code, refusal.Message, want)
		}
		if ran := sessionRunnerLog(t, log); strings.Contains(strings.TrimPrefix(ran, before), "go test") {
			t.Errorf("%s: a test ran:\n%s", name, ran)
		}
		if _, err := os.Stat(receipt); !os.IsNotExist(err) {
			t.Errorf("%s: a receipt was written", name)
		}
	}
	altered := func(old, replacement string) ciplan.Output {
		t.Helper()
		edited := output
		edited.Plan = filepath.Join(t.TempDir(), "plan.json")
		body := strings.Replace(raw, old, replacement, 1)
		if body == raw {
			t.Fatalf("the plan has no %s", old)
		}
		if err := os.WriteFile(edited.Plan, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return edited
	}
	refused("edited plan", ciplan.CodeDigestMismatch, ciJob(root, base, altered("go:example.test/m/a", "go:example.test/m/b"), entry, receipt))
	refused("later version", ciplan.CodeUnsupported, ciJob(root, base, altered(ciplan.Profile, "corvint-ci-plan/1"), entry, receipt))
	refused("unknown member", ciplan.CodeUnsupported, ciJob(root, base, altered(`"goUniverse":`, `"extra":1,"goUniverse":`), entry, receipt))
	other := output
	other.PlanDigest = "sha256:" + strings.Repeat("0", 64)
	refused("other digest", ciplan.CodeDigestMismatch, ciJob(root, base, other, entry, receipt))
	missing := output
	missing.Plan = filepath.Join(t.TempDir(), "absent.json")
	refused("no plan", ciplan.CodeInvalid, ciJob(root, base, missing, entry, receipt))
	refused("unknown runner", "invalid-arguments", ciJob(root, base, output, ciplan.Entry{Runner: "vitest", Shard: "0/1"}, receipt))
	refused("other shard count", "invalid-arguments", ciJob(root, base, output, ciplan.Entry{Runner: "go", Shard: "0/2"}, receipt))
	refused("other base", ciCodeSourceMismatch, ciJob(root, "HEAD", output, entry, receipt))
	writeInventoryFiles(t, root, map[string]string{"b/b.go": "package b\n\nfunc B() int { return 9 }\n"})
	refused("other tree", ciCodeSourceMismatch, ciJob(root, base, output, entry, receipt))
}

// GHA-V1-005: a plan made with other declared test commands is refused, and
// the refusal says so.
func TestGHAV1005JobRefusesOtherDeclaredCommands(t *testing.T) {
	unsetSelection(t)
	root, base, log := sessionFixture(t, "pass")
	output, _ := ciPlanned(t, root, base)
	plan := ciDecoded(t, output)
	plan.Runners[0].Manifest.DeclaredDigest = "sha256:" + strings.Repeat("0", 64)
	var err error
	if plan.Runners[0].ManifestDigest, err = sessiontest.Digest(plan.Runners[0].Manifest); err != nil {
		t.Fatal(err)
	}
	encoded, digest, err := ciplan.Encode(plan)
	if err != nil {
		t.Fatal(err)
	}
	output.Plan, output.PlanDigest = filepath.Join(t.TempDir(), "plan.json"), digest
	if err := os.WriteFile(output.Plan, encoded, 0o600); err != nil {
		t.Fatal(err)
	}
	receipt := filepath.Join(t.TempDir(), "receipt.json")
	code, _, stderr := runCLI(t, ciJob(root, base, output, output.Matrix.Include[0], receipt)...)
	if refusal := ciRefusal(t, stderr); code != 2 || refusal.Code != ciCodeSourceMismatch || !strings.Contains(refusal.Message, "declared test commands") {
		t.Fatalf("exit %d refusal %+v", code, refusal)
	}
	if ran := sessionRunnerLog(t, log); strings.Contains(ran, "go test") {
		t.Fatalf("a test ran:\n%s", ran)
	}
}

// GHA-V1-009: the help names the refusal code the command prints.
func TestGHAV1009HelpNamesTheRefusalCode(t *testing.T) {
	if !strings.Contains(ciHelp, killswitch.CodeUnknown) || !strings.Contains(ciHelp, ciCodeKillSwitchMismatch) {
		t.Errorf("corvint ci --help lacks %s or %s", killswitch.CodeUnknown, ciCodeKillSwitchMismatch)
	}
}

// CLI-V1: the command catalogue reads a help line that starts with a command
// as its usage, so prose that starts so changes that command's entry.
func TestCIHelpProseIsNotAnotherCommandsUsage(t *testing.T) {
	usage := false
	for line := range strings.Lines(ciHelp) {
		if line = strings.TrimRight(line, "\n"); line == "" {
			usage = false
		}
		usage = usage || strings.HasPrefix(line, "Usage") || strings.HasPrefix(line, "Example")
		if strings.HasPrefix(line, "corvint ") && !usage {
			t.Errorf("a prose line reads as usage: %s", line)
		}
	}
	tree, ok := capcatalog.TreeSnapshot("corvint")
	if !ok {
		t.Fatal("no command tree")
	}
	for _, node := range tree.Nodes {
		if node.Command != "corvint test" {
			continue
		}
		if !slices.Equal(node.Required, []string{"--base FULL_COMMIT_ID"}) || node.Example != "corvint test --base FULL_COMMIT_ID" {
			t.Errorf("corvint test requires %q, example %q", node.Required, node.Example)
		}
		return
	}
	t.Error("the tree has no corvint test")
}

// GHA-V1-005: two runners' jobs in one checkout keep separate default
// receipts, and the output check admits each.
func TestGHAV1005DefaultReceiptNamesTheRunner(t *testing.T) {
	root, _, _ := sessionFixture(t, "pass")
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]testOptions{
		"test-run.json":          {shardCount: 1},
		"test-run.2.json":        {shard: 2, shardCount: 3},
		"test-run.go.json":       {runner: "go", shardCount: 1},
		"test-run.vitest.json":   {runner: "vitest", shardCount: 1},
		"test-run.go.2.json":     {runner: "go", shard: 2, shardCount: 3},
		"test-run.vitest.2.json": {runner: "vitest", shard: 2, shardCount: 3},
	}
	for name, options := range want {
		path, err := testDefaultReceiptPath(t.Context(), git, root, options)
		if err != nil || filepath.Base(path) != name {
			t.Errorf("%+v: %s, %v; want %s", options, path, err, name)
			continue
		}
		if err := testCheckOutputPath(t.Context(), git, root, path); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, name := range []string{"test-run..json", "test-run.go.2.3.json", "test-run.Go.json", "other.json"} {
		if testDefaultReceiptName.MatchString(name) {
			t.Errorf("%s is admitted under the Git directory", name)
		}
	}
}

// GHA-V1-004: every ci command that writes a file refuses a tracked file and
// Git metadata; outside a repository, where the result job runs, there is
// nothing to protect.
func TestGHAV1004OutputPathsAreChecked(t *testing.T) {
	unsetSelection(t)
	root, base, _ := sessionFixture(t, "pass")
	narrowed, _ := ciPlanned(t, root, base)
	t.Setenv(killswitch.Env, "full")
	full, _ := ciPlanned(t, root, base)
	unsetSelection(t)
	outside := t.TempDir()
	tracked := filepath.Join(root, "a", "a.go")
	source := mustRead(t, tracked)
	for name, args := range map[string][]string{
		"manifest":      {"ci", "manifest", "--plan", narrowed.Plan, "--plan-digest", narrowed.PlanDigest, "--runner", "go"},
		"shadow-report": {"ci", "shadow-report", "--plan", narrowed.Plan, "--plan-digest", narrowed.PlanDigest, "--full-plan", full.Plan, "--full-plan-digest", full.PlanDigest},
	} {
		for _, out := range []string{tracked, filepath.Join(root, ".git", "config")} {
			before := mustRead(t, out)
			code, stdout, stderr := runCLI(t, append([]string{"--root", root}, append(slices.Clone(args), "--out", out)...)...)
			if code != 2 || stdout != "" || !strings.Contains(stderr, "--out "+out) || !slices.Equal(mustRead(t, out), before) {
				t.Errorf("%s --out %s: exit %d stdout %q stderr %s", name, out, code, stdout, stderr)
			}
		}
		out := filepath.Join(outside, name+".json")
		if _, _, stderr := runCLI(t, append([]string{"--root", outside}, append(slices.Clone(args), "--out", out)...)...); strings.Contains(stderr, "--out") {
			t.Errorf("%s outside a repository: %s", name, stderr)
		}
		if len(mustRead(t, out)) == 0 {
			t.Errorf("%s wrote nothing", name)
		}
	}
	if !slices.Equal(mustRead(t, tracked), source) {
		t.Error("a tracked file changed")
	}
}

// GHA-V1-004: the file is protected by the repository it is in, wherever
// --root points: outside any repository, below the top or in another one.
func TestGHAV1004OutputInAnotherRepositoryIsChecked(t *testing.T) {
	unsetSelection(t)
	root, base, _ := sessionFixture(t, "pass")
	plan, _ := ciPlanned(t, root, base)
	other, _, _ := sessionFixture(t, "pass")
	tracked, metadata := filepath.Join(other, "a", "a.go"), filepath.Join(other, ".git", "config")
	manifest := []string{"ci", "manifest", "--plan", plan.Plan, "--plan-digest", plan.PlanDigest, "--runner", "go"}
	for name, test := range map[string]struct {
		root string
		args []string
	}{
		"manifest outside a repository":  {t.TempDir(), manifest},
		"manifest in another repository": {root, manifest},
		"manifest below the top":         {filepath.Join(other, "a"), manifest},
		"plan":                           {root, []string{"ci", "plan", "--base", base, "--accept-stale-binary"}},
	} {
		for _, out := range []string{tracked, metadata} {
			before := mustRead(t, out)
			code, stdout, stderr := runCLI(t, append([]string{"--root", test.root}, append(slices.Clone(test.args), "--out", out)...)...)
			if code != 2 || stdout != "" || !strings.Contains(stderr, "--out "+out) || !slices.Equal(mustRead(t, out), before) {
				t.Errorf("%s --out %s: exit %d stdout %q stderr %s", name, out, code, stdout, stderr)
			}
		}
	}
	// In the repository the command reads, a new file changes the identity.
	untracked := filepath.Join(root, "new.json")
	for _, args := range [][]string{manifest, {"ci", "plan", "--base", base, "--accept-stale-binary"}} {
		code, _, stderr := runCLI(t, append([]string{"--root", root}, append(slices.Clone(args), "--out", untracked)...)...)
		if _, err := os.Lstat(untracked); code != 2 || !os.IsNotExist(err) || !strings.Contains(stderr, "not ignored") {
			t.Errorf("%v: exit %d, %v, stderr %s", args, code, err, stderr)
		}
	}
	// A new file beside another repository's own changes nothing there that
	// this run binds.
	created := filepath.Join(other, "new.json")
	if code, _, stderr := runCLI(t, append([]string{"--root", root}, append(slices.Clone(manifest), "--out", created)...)...); code != 0 || len(mustRead(t, created)) == 0 {
		t.Errorf("a new file in another repository: exit %d stderr %s", code, stderr)
	}
}

// GHA-V1-005: --runner and --plan-digest go together and take none of the
// options that would plan again.
func TestGHAV1005RunnerOptions(t *testing.T) {
	base := []string{"--base", "HEAD~1", "--placement", "measured", "--shard-plan", "p", "--runner", "go", "--plan-digest", "d"}
	if options, err := parseTestOptions(append(slices.Clone(base), "--shard", "1/3")); err != nil || options.runner != "go" || options.planDigest != "d" {
		t.Fatalf("options %+v, %v", options, err)
	}
	for name, args := range map[string][]string{
		"no digest":    base[:8],
		"no runner":    append(slices.Clone(base[:6]), "--plan-digest", "d"),
		"no placement": append([]string{"--base", "HEAD~1"}, base[6:]...),
		"dry run":      append(slices.Clone(base), "--dry-run"),
		"manifest":     append(slices.Clone(base), "--manifest", "m"),
		"line index":   append(slices.Clone(base), "--line-index", "l"),
		"parallel":     append(slices.Clone(base), "--go-parallel", "2"),
		"ci profile":   append(slices.Clone(base), "--profile", "ci"),
	} {
		if _, err := parseTestOptions(args); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// GHA-V1-006: a base Corvint cannot plan from is a full matrix with its
// reason, not an error and not an empty matrix.
func TestGHAV1006PlannerRefusalIsAFullMatrix(t *testing.T) {
	unsetSelection(t)
	root, base, _ := sessionFixture(t, "pass")
	writeInventoryFiles(t, root, map[string]string{"go.mod": "module example.test/m\n\ngo 1.27\n\nrequire (\n"})
	commitAll(t, root, "break the module file")
	output, _ := ciPlanned(t, root, base)
	plan := ciDecoded(t, output)
	if !output.Full || output.Jobs == 0 || len(output.ReasonCodes) == 0 || plan.Reason == "" || strings.Contains(plan.Reason, "\n") {
		t.Fatalf("output %+v reason %q", output, plan.Reason)
	}

	// A base this checkout does not hold proves nothing about the change.
	root, _, _ = sessionFixture(t, "pass")
	output, _ = ciPlanned(t, root, strings.Repeat("0", 40))
	run, _ := ciDecoded(t, output).Find("go")
	if !output.Full || !slices.Equal(output.ReasonCodes, []string{"unsupported-affected-revision"}) ||
		len(run.Manifest.Units) != 1 || run.Manifest.Units[0].Unit != "declared:go" {
		t.Fatalf("an unknown base plans %+v: %+v", output, run)
	}
}

// GHA-V1-007: a change of go.sum alone plans every Go test.
func TestGHAV1007GoSumAloneRunsEveryGoTest(t *testing.T) {
	unsetSelection(t)
	root, _, _ := sessionFixture(t, "pass")
	base := gitOutput(t, root, "rev-parse", "HEAD")
	writeInventoryFiles(t, root, map[string]string{"go.sum": "example.test/x v1.0.0 h1:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=\n"})
	commitAll(t, root, "go.sum")
	output, _ := ciPlanned(t, root, base)
	run, ok := ciDecoded(t, output).Find("go")
	if !ok || run.Total == nil || run.Selected != *run.Total || run.Selected != 2 {
		t.Fatalf("a go.sum change plans %+v", run)
	}
}

// GHA-V1-009, NMS-V1-008: the plan command reads the kill switch through
// the one parser; an unknown value writes no plan.
func TestGHAV1009PlanAppliesTheKillSwitch(t *testing.T) {
	root, base, _ := sessionFixture(t, "pass")
	out := filepath.Join(t.TempDir(), "plan.json")
	refusesUnknownSelection(t, "ci plan", "--root", root, "ci", "plan", "--base", base, "--accept-stale-binary", "--out", out)
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("a refused plan left %s: %v", out, err)
	}
	for _, value := range []string{"full", "full:go"} {
		t.Setenv(killswitch.Env, value)
		output, _ := ciPlanned(t, root, base)
		plan := ciDecoded(t, output)
		run, ok := plan.Find("go")
		if !ok || !run.Full || run.Selected != 2 || !slices.Contains(output.ReasonCodes, "kill-switch") || !strings.Contains(plan.KillSwitch, value) {
			t.Errorf("%s: codes %v plan %+v", value, output.ReasonCodes, plan)
		}
		code, stdout, _ := runCLI(t, "ci", "summary", "--plan", output.Plan, "--plan-digest", output.PlanDigest)
		if code != 0 || !strings.Contains(stdout, "- Kill switch: active") {
			t.Errorf("%s: summary exit %d\n%s", value, code, stdout)
		}
	}
	t.Setenv(killswitch.Env, "full:vitest")
	if run, _ := ciDecoded(t, first(ciPlanned(t, root, base))).Find("go"); run.Full || run.Selected != 1 {
		t.Errorf("full:vitest widened go: %+v", run)
	}
}

func first(output ciplan.Output, _ string) ciplan.Output { return output }

// GHA-V1-009: a job whose switch the plan was made without runs nothing; a
// job of a plan made with it needs no variable of its own.
func TestGHAV1009JobRefusesAPlanMadeWithoutTheSwitch(t *testing.T) {
	unsetSelection(t)
	root, base, log := sessionFixture(t, "pass")
	narrowed, _ := ciPlanned(t, root, base)
	receipt := filepath.Join(t.TempDir(), "receipt.json")
	job := ciJob(root, base, narrowed, narrowed.Matrix.Include[0], receipt)
	refusesUnknownSelection(t, "test --runner", job...)
	t.Setenv(killswitch.Env, "full")
	code, _, stderr := runCLI(t, job...)
	if refusal := ciRefusal(t, stderr); code != 2 || refusal.Code != ciCodeKillSwitchMismatch {
		t.Fatalf("exit %d refusal %+v", code, refusal)
	}
	if ran := sessionRunnerLog(t, log); strings.Contains(ran, "go test") {
		t.Fatalf("a test ran:\n%s", ran)
	}
	full, _ := ciPlanned(t, root, base)
	unsetSelection(t)
	if code, _, stderr := runCLI(t, ciJob(root, base, full, full.Matrix.Include[0], receipt)...); code != 0 {
		t.Fatalf("a full plan: exit %d %s", code, stderr)
	}
}

// GHA-V1-011: the summary names the totals, the version, the archive digest
// and NOT_OBSERVED without durations, and an estimate with them.
func TestGHAV1011SummaryCommand(t *testing.T) {
	unsetSelection(t)
	root, base, _ := sessionFixture(t, "pass")
	output, _ := ciPlanned(t, root, base)
	code, stdout, stderr := runCLI(t, "ci", "summary", "--plan", output.Plan, "--plan-digest", output.PlanDigest, "--archive-digest", "sha256:feed")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d %s", code, stderr)
	}
	for _, want := range []string{"- Time saved: NOT_OBSERVED\n", "| go | 1 | 2 | narrowed | 1 |", "sha256:feed", "corvint " + version, "- Kill switch: off\n"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("the summary lacks %q:\n%s", want, stdout)
		}
	}
	history := writeShardsInput(t, t.TempDir(), "durations.json", shardsHistory("a", `"example.test/m/a": 1000, "example.test/m/b": 4000`))
	timed, _ := ciPlanned(t, root, base, "--durations", history)
	if _, stdout, _ := runCLI(t, "ci", "summary", "--plan", timed.Plan, "--plan-digest", timed.PlanDigest); !strings.Contains(stdout, "- Time saved: 4.0 s (estimate") {
		t.Errorf("the summary has no estimate:\n%s", stdout)
	}
	partial := writeShardsInput(t, t.TempDir(), "durations.json", shardsHistory("a", `"example.test/m/a": 1000`))
	unknown, _ := ciPlanned(t, root, base, "--durations", partial)
	if plan := ciDecoded(t, unknown); plan.EstimatedSavedMilliseconds != nil {
		t.Errorf("a partial table gave an estimate of %d ms", *plan.EstimatedSavedMilliseconds)
	}
}

// GHA-V1-020: the shadow report compares the plan with a full run's
// receipts: complete without a miss, a named miss, and never complete
// without the receipts.
func TestGHAV1020ShadowReportCommand(t *testing.T) {
	unsetSelection(t)
	root, base, _ := sessionFixture(t, "pass")
	plan, _ := ciPlanned(t, root, base)
	t.Setenv(killswitch.Env, "full")
	full, _ := ciPlanned(t, root, base)
	unsetSelection(t)
	receipt := filepath.Join(t.TempDir(), "receipt.json")
	if code, _, stderr := runCLI(t, ciJob(root, base, full, full.Matrix.Include[0], receipt)...); code != 0 {
		t.Fatalf("the full run: exit %d %s", code, stderr)
	}
	out := filepath.Join(t.TempDir(), "report.json")
	command := []string{"ci", "shadow-report", "--plan", plan.Plan, "--plan-digest", plan.PlanDigest, "--full-plan", full.Plan, "--full-plan-digest", full.PlanDigest, "--out", out}
	report := func(want int, args ...string) ciplan.ShadowReport {
		t.Helper()
		code, stdout, stderr := runCLI(t, append(slices.Clone(command), args...)...)
		var report ciplan.ShadowReport
		if err := json.Unmarshal(mustRead(t, out), &report); err != nil || code != want {
			t.Fatalf("exit %d, want %d: %v\n%s%s", code, want, err, stdout, stderr)
		}
		return report
	}
	if got := report(0, receipt); got.State != ciplan.ShadowComplete || got.Selected != 1 || got.Full != 2 || len(got.Misses) != 0 {
		t.Fatalf("report %+v", got)
	}
	if got := report(3); got.State != ciplan.ShadowIncomplete {
		t.Fatalf("no receipt: %+v", got)
	}
	if got := report(3, receipt, filepath.Join(t.TempDir(), "absent.json")); got.State != ciplan.ShadowIncomplete {
		t.Fatalf("an unreadable receipt: %+v", got)
	}
	unnamed := readSessionReceipt(t, receipt)
	unnamed.Invocations[0].Exit, unnamed.Result = 1, sessiontest.ResultFail
	raw, err := sessiontest.Encode(unnamed)
	if err != nil {
		t.Fatal(err)
	}
	if got := report(3, writeShardsInput(t, t.TempDir(), "unnamed.json", string(raw))); got.State != ciplan.ShadowIncomplete || len(got.Undetermined) != 1 || len(got.Misses) != 0 {
		t.Fatalf("a failed run that names no test: %+v", got)
	}
	failed := readSessionReceipt(t, receipt)
	for i := range failed.Invocations {
		for j, outcome := range failed.Invocations[i].Outcomes {
			if outcome.Unit == "go:example.test/m/b" {
				failed.Invocations[i].Outcomes[j].Outcome = sessiontest.OutcomeFail
			}
		}
	}
	failed.Result = sessiontest.ResultFail
	encoded, err := sessiontest.Encode(failed)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(receipt, encoded, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := report(0, receipt); len(got.Misses) != 1 || got.Misses[0].Unit != "go:example.test/m/b" {
		t.Fatalf("report %+v", got)
	}
}

// ciConformanceCases are the fixture repositories of the plan-equality test
// (github-action task 7).
func ciConformanceCases() map[string]func(t *testing.T) (root, base string) {
	return map[string]func(t *testing.T) (string, string){
		"go package": func(t *testing.T) (string, string) {
			root, base, _ := sessionFixture(t, "pass")
			return root, base
		},
		"go test file": func(t *testing.T) (string, string) {
			root, _, _ := sessionFixture(t, "pass")
			base := gitOutput(t, root, "rev-parse", "HEAD")
			writeInventoryFiles(t, root, map[string]string{"b/b_test.go": "package b\n\nimport \"testing\"\n\nfunc TestB(t *testing.T) { if B() == 0 { t.Fatal() } }\n"})
			commitAll(t, root, "test b")
			return root, base
		},
		"no change": func(t *testing.T) (string, string) {
			root, _, _ := sessionFixture(t, "pass")
			return root, gitOutput(t, root, "rev-parse", "HEAD")
		},
		"jest with an inventory": func(t *testing.T) (string, string) {
			root, _ := jestFixtureRepository(t, true)
			return root, jestFixtureChange(t, root)
		},
		"jest without an inventory": func(t *testing.T) (string, string) {
			root, _ := jestFixtureRepository(t, false)
			return root, jestFixtureChange(t, root)
		},
	}
}

// GHA-V1-004, GHA-V1-018: on every fixture repository the units the plan's
// jobs run are the ones `corvint test --dry-run` plans, and the tests are the
// ones `corvint affected --base` selects at the same base.
func TestGHAV1004PlanEqualsAffected(t *testing.T) {
	for name, fixture := range ciConformanceCases() {
		t.Run(name, func(t *testing.T) {
			unsetSelection(t)
			root, base := fixture(t)
			plan := ciDecoded(t, first(ciPlanned(t, root, base, "--go-shards", "3")))
			got := []string{}
			for _, runner := range plan.Runners {
				for _, unit := range runner.Manifest.Units {
					got = append(got, unit.Unit)
				}
			}
			slices.Sort(got)

			manifestPath := filepath.Join(t.TempDir(), "manifest.json")
			if code, _, stderr := runCLI(t, "--root", root, "test", "--base", base, "--accept-stale-binary", "--dry-run", "--manifest", manifestPath); code != 0 {
				t.Fatalf("test --dry-run: exit %d %s", code, stderr)
			}
			manifest, _, err := sessiontest.ReadManifest(manifestPath)
			if err != nil {
				t.Fatal(err)
			}
			want := []string{}
			for _, unit := range manifest.Units {
				want = append(want, unit.Unit)
			}
			slices.Sort(want)
			if !slices.Equal(got, want) || plan.Full != (manifest.Scope == sessiontest.ScopeFull) {
				t.Fatalf("ci plan runs %v (full %t), corvint test runs %v (%s)", got, plan.Full, want, manifest.Scope)
			}

			code, stdout, stderr := runCLI(t, "--root", root, "affected", "--base", base)
			if code != 0 {
				t.Fatalf("affected: exit %d %s", code, stderr)
			}
			var affected struct {
				Plan struct {
					Scope    string `json:"scope"`
					Selected []struct {
						Unit string `json:"unitId"`
					} `json:"selected"`
				} `json:"plan"`
			}
			if err := json.Unmarshal([]byte(stdout), &affected); err != nil {
				t.Fatal(err)
			}
			selected := []string{}
			for _, unit := range affected.Plan.Selected {
				// The planner names a JavaScript test by its language too.
				selected = append(selected, strings.TrimPrefix(unit.Unit, "typescript:"))
			}
			slices.Sort(selected)
			if name == "jest without an inventory" {
				// That runner's own full command covers the selected test.
				selected = []string{"declared:jest@."}
			}
			if plan.Full || !slices.Equal(got, selected) {
				t.Errorf("ci plan runs %v, affected (%s) selects %v", got, affected.Plan.Scope, selected)
			}
		})
	}
}

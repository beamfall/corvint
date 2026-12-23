// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/appflows"
	"github.com/Beamfall/corvint/internal/doccorpus"
	"github.com/Beamfall/corvint/internal/flowdocs"
	"github.com/Beamfall/corvint/internal/reviewcheck"
	"github.com/Beamfall/corvint/internal/sessiontest"
	"github.com/Beamfall/corvint/internal/testrunner/contract"
	"github.com/Beamfall/corvint/internal/testrunner/killswitch"
)

// reviewGoRepo is a Go module whose change reaches lib and app, not lonely, and declares no gate,
// no flows and no verify command, so a testing-only install can reach CLEAN on it.
func reviewGoRepo(t *testing.T, extra map[string]string) (root, base string) {
	t.Helper()
	root = t.TempDir()
	shopGit(t, root, "init", "-q")
	files := map[string]string{
		"go.mod":                "module example.test/m\n\ngo 1.27.0\n",
		"lib/lib.go":            "package lib\n\nfunc Help() string { return \"help\" }\n",
		"lib/lib_test.go":       "package lib\n\nimport \"testing\"\n\nfunc TestHelp(t *testing.T) { Help() }\n",
		"app/app.go":            "package app\n\nimport \"example.test/m/lib\"\n\nfunc Run() string { return lib.Help() }\n",
		"app/app_test.go":       "package app\n\nimport \"testing\"\n\nfunc TestRun(t *testing.T) { Run() }\n",
		"lonely/lonely.go":      "package lonely\n\nfunc One() int { return 1 }\n",
		"lonely/lonely_test.go": "package lonely\n\nimport \"testing\"\n\nfunc TestOne(t *testing.T) { One() }\n",
	}
	for name, body := range extra {
		files[name] = body
	}
	shopWrite(t, root, files)
	base = shopCommit(t, root, "base")
	shopWrite(t, root, map[string]string{"lib/lib.go": "package lib\n\nfunc Help() string { return \"help!\" }\n"})
	shopCommit(t, root, "change")
	return root, base
}

// reviewManifest is the plan `corvint test --base` makes for the fixture's HEAD.
func reviewManifest(t *testing.T, root, base string) sessiontest.Manifest {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	source, observed, err := testObserveSourceAt(context.Background(), git, root, shopGit(t, root, "rev-parse", "HEAD"))
	if err != nil {
		t.Fatal(err)
	}
	input, _ := testRunInput(context.Background(), root, testOptions{base: base, placement: sessiontest.PlacementUniverse, profile: sessiontest.ProfileLocal, shardCount: 1, noCache: true}, source, observed)
	testInventoryScope(context.Background(), root, &input, killswitch.Switch{})
	manifest, err := sessiontest.Build(input)
	if err != nil {
		t.Fatal(err)
	}
	return manifest
}

// reviewReceipt is a receipt in which every unit of the manifest passed, one invocation each.
func reviewReceipt(t *testing.T, manifest sessiontest.Manifest) sessiontest.Receipt {
	t.Helper()
	digest, err := sessiontest.Digest(manifest)
	if err != nil {
		t.Fatal(err)
	}
	receipt := sessiontest.NewReceipt(manifest, digest, 0, "corvint test")
	for _, unit := range manifest.Units {
		argv := []string{"go", "test", "-json"}
		if unit.Flag != "" {
			argv = append(argv, unit.Flag, unit.Pattern)
		}
		outcome := sessiontest.Outcome{Outcome: sessiontest.OutcomePass, Slice: unit.Slice, Unit: unit.Unit}
		receipt.Invocations = append(receipt.Invocations, sessiontest.Invocation{
			Adapter: unit.Adapter, AdapterManifest: sessiontest.AdapterManifests()[unit.Adapter].Profile, Argv: argv, Env: []string{}, Outcomes: []sessiontest.Outcome{outcome},
			Settings: &sessiontest.RunSettings{Changed: []string{}}})
	}
	return sessiontest.Finish(receipt, manifest)
}

// saveReceipt writes a receipt where `corvint test` leaves it by default.
func saveReceipt(t *testing.T, root, name string, receipt sessiontest.Receipt) {
	t.Helper()
	raw, err := sessiontest.Encode(receipt)
	if err == nil {
		err = sessiontest.WriteFile(filepath.Join(root, ".git", "corvint", name), raw)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// review runs the command and reads its body; exit 2 gives the zero body.
func review(t *testing.T, root, base string, args ...string) (int, reviewcheck.Body, string) {
	t.Helper()
	code, stdout, stderr := runCLI(t, append([]string{"--root", root, "review", "--base", base}, args...)...)
	var body reviewcheck.Body
	if code == 2 {
		if stdout != "" {
			t.Fatalf("a refusal printed a body: %s", stdout)
		}
		return code, body, stderr
	}
	reading, err := reviewcheck.Consume([]byte(stdout), reviewcheck.Use{})
	if err != nil {
		t.Fatalf("exit %d: %v\n%s%s", code, err, stdout, stderr)
	}
	if reading.Body.Exit() != code {
		t.Fatalf("verdict %s exits %d", reading.Body.Verdict, code)
	}
	return code, reading.Body, stderr
}

func findingsText(body reviewcheck.Body) string {
	lines := []string{}
	for _, f := range body.Findings {
		lines = append(lines, f.Kind+" "+f.Subject+" "+f.Reason)
	}
	return strings.Join(lines, "\n")
}

func reviewInput(body reviewcheck.Body, kind string) string {
	for _, input := range body.Inputs {
		if input.Kind == kind {
			return input.State + " " + input.Reason
		}
	}
	return "absent"
}

func wantVerdict(t *testing.T, body reviewcheck.Body, verdict string) {
	t.Helper()
	if body.Verdict != verdict {
		raw, _ := json.Marshal(body)
		t.Fatalf("verdict %s, want %s: %s", body.Verdict, verdict, raw)
	}
}

// RVE-V1-001, RVE-V1-005, RVE-V1-007, RVE-V1-009: a real `corvint test` run of the change covers
// its plan, so a testing-only install reads CLEAN with docs NOT_OBSERVED. The answer is the same
// bytes twice, and nothing in the worktree or the Git directory changes.
func TestRVEV1007ReviewIsCleanAfterACompleteRun(t *testing.T) {
	root, base := reviewGoRepo(t, nil)
	if code, body, _ := review(t, root, base); code != 3 || reviewInput(body, reviewcheck.InputReceipts) != "NOT_OBSERVED no-receipt" || body.Totals.Findings[reviewcheck.FindingSelectedNotRun] != body.Totals.Selected || body.Totals.Selected == 0 {
		t.Fatalf("no receipt: exit %d %+v", code, body)
	}
	if code, stdout, stderr := runCLI(t, "--root", root, "test", "--base", base); code != 0 {
		t.Fatalf("corvint test: exit %d %s %s", code, stdout, stderr)
	}
	before := fullTreeDigest(t, root)
	code, stdout, _ := runCLITwice(t, "--root", root, "review", "--base", base)
	reading, err := reviewcheck.Consume([]byte(stdout), reviewcheck.Use{})
	if code != 0 || err != nil || reading.Body.Verdict != reviewcheck.VerdictClean || len(reading.Body.Findings) != 0 || reading.Body.Totals.Passed != reading.Body.Totals.Selected {
		t.Fatalf("exit %d %v %s", code, err, stdout)
	}
	if got := reviewInput(reading.Body, reviewcheck.InputDocs); got != "NOT_OBSERVED not-requested" {
		t.Fatalf("docs input %q", got)
	}
	if strings.Contains(stdout, root) {
		t.Fatalf("the body names the checkout directory: %s", stdout)
	}
	if fullTreeDigest(t, root) != before {
		t.Fatal("review changed the worktree or the Git directory")
	}
}

// fullTreeDigest covers the Git directory too.
func fullTreeDigest(t *testing.T, root string) string {
	t.Helper()
	return treeDigest(t, root) + treeDigest(t, filepath.Join(root, ".git", "corvint")) + treeDigest(t, filepath.Join(root, ".git", "refs")) + fmt.Sprint(directoryNames(t, filepath.Join(root, ".git")))
}

func directoryNames(t *testing.T, directory string) []string {
	t.Helper()
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, fmt.Sprint(entry.Name(), info.Size(), info.ModTime().UnixNano()))
	}
	return names
}

// RVE-V1-001, RVE-V1-002: each way recorded evidence can miss a selected test gives
// selected-not-run and never CLEAN. The receipt's own narrower plan is not believed.
func TestRVEV1002SelectedTestWithoutACountedPass(t *testing.T) {
	root, base := reviewGoRepo(t, nil)
	manifest := reviewManifest(t, root, base)
	if len(manifest.Units) != 2 || manifest.Scope != sessiontest.ScopeNarrowed {
		t.Fatalf("fixture plan: %+v", manifest)
	}
	first := func(r *sessiontest.Receipt) *sessiontest.Invocation { return &r.Invocations[0] }
	subject := manifest.Units[0].Unit
	for name, test := range map[string]struct {
		edit    func(*sessiontest.Receipt)
		verdict string
		reason  string
	}{
		"complete":     {func(*sessiontest.Receipt) {}, reviewcheck.VerdictClean, ""},
		"narrower run": {func(r *sessiontest.Receipt) { r.Invocations = r.Invocations[1:] }, reviewcheck.VerdictFindings, "not-run"},
		"failed": {func(r *sessiontest.Receipt) {
			first(r).Outcomes[0].Outcome, first(r).Exit, r.Result = sessiontest.OutcomeFail, 1, sessiontest.ResultFail
		}, reviewcheck.VerdictFindings, "failed"},
		"unknown outcome": {func(r *sessiontest.Receipt) { first(r).Outcomes[0].Outcome = "SHRUG" }, reviewcheck.VerdictFindings, "failed"},
		"exit nonzero":    {func(r *sessiontest.Receipt) { first(r).Exit = 3 }, reviewcheck.VerdictFindings, "exit-nonzero"},
		"no tests ran":    {func(r *sessiontest.Receipt) { first(r).Outcomes[0].Outcome = sessiontest.OutcomeNoTests }, reviewcheck.VerdictFindings, "no-tests-ran"},
		"not run":         {func(r *sessiontest.Receipt) { first(r).Outcomes[0].Outcome = sessiontest.OutcomeNotRun }, reviewcheck.VerdictFindings, "not-run"},
		"excluded":        {func(r *sessiontest.Receipt) { first(r).Outcomes[0].Outcome = sessiontest.OutcomeExcluded }, reviewcheck.VerdictFindings, "excluded"},
		"argv narrowed":   {func(r *sessiontest.Receipt) { first(r).Argv = []string{"go", "test", "-run", "TestNothing"} }, reviewcheck.VerdictFindings, "narrower-run"},
		"argv skip":       {func(r *sessiontest.Receipt) { first(r).Argv = []string{"go", "test", "-skip=."} }, reviewcheck.VerdictFindings, "narrower-run"},
		"GOFLAGS short":   {func(r *sessiontest.Receipt) { first(r).Env = []string{"GOFLAGS=-short"} }, reviewcheck.VerdictFindings, "narrower-run"},
		"GOFLAGS count":   {func(r *sessiontest.Receipt) { first(r).Env = []string{"GOFLAGS='-count=0'"} }, reviewcheck.VerdictFindings, "narrower-run"},
		"GOFLAGS run":     {func(r *sessiontest.Receipt) { first(r).Env = []string{"GOFLAGS='-run=XXX'"} }, reviewcheck.VerdictFindings, "narrower-run"},
		"GOFLAGS quoted":  {func(r *sessiontest.Receipt) { first(r).Env = []string{`GOFLAGS=-v "-short"`} }, reviewcheck.VerdictFindings, "narrower-run"},
		"env GOFLAGS":     {func(r *sessiontest.Receipt) { first(r).Argv = []string{"env", "GOFLAGS='-count=0'", "go", "test"} }, reviewcheck.VerdictFindings, "narrower-run"},
		"count zero":      {func(r *sessiontest.Receipt) { first(r).Argv = []string{"go", "test", "-count=0"} }, reviewcheck.VerdictFindings, "narrower-run"},
		"count 00":        {func(r *sessiontest.Receipt) { first(r).Argv = []string{"go", "test", "-count=00"} }, reviewcheck.VerdictFindings, "narrower-run"},
		"slice only":      {func(r *sessiontest.Receipt) { first(r).Outcomes[0].Slice = "0/2" }, reviewcheck.VerdictFindings, "narrower-run"},
		"incomplete": {func(r *sessiontest.Receipt) {
			r.Incomplete, r.Result = []string{"runner killed"}, sessiontest.ResultIncomplete
		}, reviewcheck.VerdictIncomplete, "not-run"},
		"failed in an incomplete run": {func(r *sessiontest.Receipt) {
			first(r).Outcomes[0].Outcome, first(r).Exit = sessiontest.OutcomeFail, 1
			r.Incomplete, r.Result = []string{"runner killed"}, sessiontest.ResultIncomplete
		}, reviewcheck.VerdictIncomplete, "failed"},
		"truncated but PASS": {func(r *sessiontest.Receipt) { r.Incomplete = []string{"receipt-truncated"} }, reviewcheck.VerdictIncomplete, "not-run"},
		"unknown result":     {func(r *sessiontest.Receipt) { r.Result = "FINE" }, reviewcheck.VerdictIncomplete, "not-run"},
		"failure not shown":  {func(r *sessiontest.Receipt) { r.Result = sessiontest.ResultFail }, reviewcheck.VerdictIncomplete, "not-run"},
		"unknown adapter":    {func(r *sessiontest.Receipt) { first(r).AdapterManifest = "corvint-go-test-adapter/999" }, reviewcheck.VerdictIncomplete, "not-run"},
		"other tree": {func(r *sessiontest.Receipt) {
			r.Source.Tree = strings.Repeat("1", 40)
			r.SourceDigest = mustDigest(r.Source)
		}, reviewcheck.VerdictIncomplete, "not-run"},
		"dirty source": {func(r *sessiontest.Receipt) {
			r.Source.Paths = []sessiontest.PathDigest{{Path: "lib/lib.go", Digest: "sha256:" + strings.Repeat("0", 64)}}
			r.SourceDigest = mustDigest(r.Source)
		}, reviewcheck.VerdictIncomplete, "not-run"},
		"source digest": {func(r *sessiontest.Receipt) { r.SourceDigest = "sha256:" + strings.Repeat("0", 64) }, reviewcheck.VerdictIncomplete, "not-run"},
		"revision":      {func(r *sessiontest.Receipt) { r.Revision = strings.Repeat("1", 40) }, reviewcheck.VerdictIncomplete, "not-run"},
		"untested pass, undeclared setting": {func(r *sessiontest.Receipt) {
			first(r).Untested = sessiontest.Untested{subject}
			first(r).Settings = &sessiontest.RunSettings{Changed: []string{"GOFLAGS=-run=XXX"}}
		}, reviewcheck.VerdictFindings, "settings-not-declared: GOFLAGS"},
		"untested pass":  {func(r *sessiontest.Receipt) { first(r).Untested = sessiontest.Untested{subject} }, reviewcheck.VerdictFindings, "no-tests-ran"},
		"untested other": {func(r *sessiontest.Receipt) { first(r).Untested = sessiontest.Untested{"go:example.test/m/other"} }, reviewcheck.VerdictClean, ""},
		"untested empty": {func(r *sessiontest.Receipt) { first(r).Untested = sessiontest.Untested{} }, reviewcheck.VerdictClean, ""},
		"untested nil":   {func(r *sessiontest.Receipt) { first(r).Untested = nil }, reviewcheck.VerdictClean, ""},
	} {
		t.Run(name, func(t *testing.T) {
			receipt := reviewReceipt(t, manifest)
			test.edit(&receipt)
			saveReceipt(t, root, "test-run.json", receipt)
			_, body, _ := review(t, root, base)
			wantVerdict(t, body, test.verdict)
			want := ""
			if test.reason != "" {
				want = "selected-not-run " + subject + " " + test.reason
			}
			if got := findingsText(body); (want == "") != (got == "") || !strings.Contains(got, want) {
				t.Fatalf("findings %q, want %q", got, want)
			}
		})
	}
}

func mustDigest(v any) string {
	digest, err := sessiontest.Digest(v)
	if err != nil {
		panic(err)
	}
	return digest
}

// RVE-V1-002: every shard and runner receipt is read; a failure in one wins over a pass in
// another, and an unreadable default receipt keeps the answer INCOMPLETE.
func TestRVEV1002ReadsEveryReceipt(t *testing.T) {
	root, base := reviewGoRepo(t, nil)
	manifest := reviewManifest(t, root, base)
	full := reviewReceipt(t, manifest)
	one, two := full, full
	one.Invocations, two.Invocations = full.Invocations[:1], full.Invocations[1:]
	saveReceipt(t, root, "test-run.0.json", one)
	_, body, _ := review(t, root, base)
	wantVerdict(t, body, reviewcheck.VerdictFindings)
	saveReceipt(t, root, "test-run.jest.1.json", two)
	_, body, _ = review(t, root, base)
	wantVerdict(t, body, reviewcheck.VerdictClean)

	named := filepath.Join(root, ".git", "corvint", "test-run.0.json")
	_, body, _ = review(t, root, base, "--receipt", named)
	wantVerdict(t, body, reviewcheck.VerdictFindings)
	_, body, _ = review(t, root, base, "--receipt", named, "--receipt="+filepath.Join(root, ".git", "corvint", "test-run.jest.1.json"))
	wantVerdict(t, body, reviewcheck.VerdictClean)

	failed := reviewReceipt(t, manifest)
	failed.Invocations[0].Outcomes[0].Outcome, failed.Invocations[0].Exit, failed.Result = sessiontest.OutcomeFail, 1, sessiontest.ResultFail
	saveReceipt(t, root, "test-run.vitest.json", failed)
	_, body, _ = review(t, root, base)
	wantVerdict(t, body, reviewcheck.VerdictFindings)
	if got := findingsText(body); !strings.HasSuffix(got, " failed") || body.Findings[0].Evidence != "GIT_DIR/corvint/test-run.vitest.json" {
		t.Fatalf("findings %q %+v", got, body.Findings)
	}
	if err := os.WriteFile(filepath.Join(root, ".git", "corvint", "test-run.vitest.json"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, body, _ = review(t, root, base)
	wantVerdict(t, body, reviewcheck.VerdictIncomplete)
	if !slices.ContainsFunc(body.Inputs, func(i reviewcheck.Input) bool { return i.Kind == reviewcheck.InputReceipt && i.Reason == "unreadable" }) {
		t.Fatalf("inputs %+v", body.Inputs)
	}
}

// RVE-V1-007: every cause of an unbounded plan is INCOMPLETE although each recorded test passed.
func TestRVEV1007UnboundedPlanIsIncomplete(t *testing.T) {
	for name, test := range map[string]struct {
		files   map[string]string
		after   func(t *testing.T, root string)
		environ string
		kind    string
		reason  string
	}{
		"checks not run": {files: map[string]string{"Makefile": "gate:\n\tgo test ./...\n"}, kind: reviewcheck.InputChecks, reason: "NOT_OBSERVED checks-not-run"},
		"hidden path": {after: func(t *testing.T, root string) {
			shopGit(t, root, "update-index", "--assume-unchanged", "lib/lib.go")
			shopWrite(t, root, map[string]string{"lib/lib.go": "package lib\n\nfunc Help() string { return \"broken\" }\n"})
		}, kind: reviewcheck.InputPlan, reason: "NOT_OBSERVED hidden-worktree-state"},
		"skip-worktree": {after: func(t *testing.T, root string) {
			shopGit(t, root, "update-index", "--skip-worktree", "lib/lib.go")
		}, kind: reviewcheck.InputPlan, reason: "NOT_OBSERVED hidden-worktree-state"},
		"too many receipts": {after: func(t *testing.T, root string) {
			directory := filepath.Join(root, ".git", "corvint")
			raw, err := os.ReadFile(filepath.Join(directory, "test-run.json"))
			for i := 0; err == nil && i < maxReviewReceipts; i++ {
				err = os.WriteFile(filepath.Join(directory, fmt.Sprintf("test-run.%d.json", i)), raw, 0o600)
			}
			if err != nil {
				t.Fatal(err)
			}
		}, kind: reviewcheck.InputReceipts, reason: "NOT_OBSERVED too-many-receipts"},
		"full plan": {environ: "full", kind: reviewcheck.InputPlan, reason: "NOT_OBSERVED full-set-not-covered"},
	} {
		t.Run(name, func(t *testing.T) {
			root, base := reviewGoRepo(t, test.files)
			saveReceipt(t, root, "test-run.json", reviewReceipt(t, reviewManifest(t, root, base)))
			if test.after != nil {
				test.after(t, root)
			}
			t.Setenv("CORVINT_SELECTION", test.environ)
			_, body, _ := review(t, root, base)
			wantVerdict(t, body, reviewcheck.VerdictIncomplete)
			if got := reviewInput(body, test.kind); !strings.HasPrefix(got, test.reason) {
				t.Fatalf("%s input %q, want %q", test.kind, got, test.reason)
			}
		})
	}
}

// RVE-V1-007: a plan that says it is incomplete does not bound the answer, whatever passed.
func TestRVEV1007PlanThatDoesNotBoundTheAnswer(t *testing.T) {
	root, _ := reviewGoRepo(t, nil)
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	units := []sessiontest.Unit{{Unit: "go:a"}, {Unit: "go:b"}}
	for name, test := range map[string]struct {
		planError string
		manifest  sessiontest.Manifest
		passed    int
		untested  string
		want      string
	}{
		"bounded, a language without a suite": {manifest: sessiontest.Manifest{Scope: sessiontest.ScopeNarrowed}, passed: 1, untested: "; no-suite: python", want: "OBSERVED NARROWED; no-suite: python"},
		"incomplete, the same":                {manifest: sessiontest.Manifest{Incomplete: []string{"no adapter"}}, untested: "; no-suite: python", want: "NOT_OBSERVED plan-incomplete: no adapter; no-suite: python"},
		"bounded":                             {manifest: sessiontest.Manifest{Scope: sessiontest.ScopeNarrowed}, passed: 1, want: "OBSERVED NARROWED"},
		"plan error":                          {planError: "walk cancelled", manifest: sessiontest.Manifest{Scope: sessiontest.ScopeFull}, passed: 2, want: "NOT_OBSERVED plan-error: walk cancelled"},
		"incomplete":                          {manifest: sessiontest.Manifest{Scope: sessiontest.ScopeNarrowed, Incomplete: []string{"no adapter"}}, passed: 2, want: "NOT_OBSERVED plan-incomplete: no adapter"},
		"excluded":                            {manifest: sessiontest.Manifest{Scope: sessiontest.ScopeFull, Excluded: []string{"go:c"}}, passed: 2, want: "NOT_OBSERVED units-excluded: go:c"},
		"kill switch, a gap":                  {manifest: sessiontest.Manifest{Scope: sessiontest.ScopeNarrowed, KillSwitch: "full"}, passed: 1, want: "NOT_OBSERVED full-set-not-covered: full"},
		"full, a gap":                         {manifest: sessiontest.Manifest{Scope: sessiontest.ScopeFull, Reason: "global path"}, passed: 1, want: "NOT_OBSERVED full-set-not-covered: global path"},
		"full, all units pass":                {manifest: sessiontest.Manifest{Scope: sessiontest.ScopeFull}, passed: 2, want: "OBSERVED FULL"},
		"a later scope":                       {manifest: sessiontest.Manifest{Scope: "LATER"}, passed: 2, want: "NOT_OBSERVED plan-scope-unknown"},
	} {
		t.Run(name, func(t *testing.T) {
			test.manifest.Units = units
			state := &reviewState{ctx: context.Background(), in: reviewInvocation{Root: root}, git: git, manifest: test.manifest}
			if err := state.checkPlan(test.planError, binaryFreshness{}, test.passed, test.untested); err != nil {
				t.Fatal(err)
			}
			if got := reviewInput(reviewcheck.Body{Inputs: state.inputs}, reviewcheck.InputPlan); got != test.want {
				t.Fatalf("plan input %q, want %q", got, test.want)
			}
		})
	}
}

// RVE-V1-005: a saved docs check of the head adds advisory findings and never changes the verdict;
// one of another revision is NOT_OBSERVED, and a file that is no docs check is refused.
func TestRVEV1005DocsCheckFile(t *testing.T) {
	root, base := reviewGoRepo(t, nil)
	saveReceipt(t, root, "test-run.json", reviewReceipt(t, reviewManifest(t, root, base)))
	head := shopGit(t, root, "rev-parse", "HEAD")
	docs := func(revision, state string) string {
		name := filepath.Join(t.TempDir(), "docs.json")
		if err := os.WriteFile(name, reviewDocsCheck(t, revision, state), 0o600); err != nil {
			t.Fatal(err)
		}
		return name
	}
	_, body, _ := review(t, root, base, "--docs-check", docs(head, "stale"))
	wantVerdict(t, body, reviewcheck.VerdictClean)
	if len(body.Findings) != 1 || body.Findings[0].Kind != reviewcheck.FindingStaleDocs || !body.Findings[0].Advisory {
		t.Fatalf("findings %+v", body.Findings)
	}
	_, body, _ = review(t, root, base, "--docs-check", docs(head, "fresh"))
	if wantVerdict(t, body, reviewcheck.VerdictClean); len(body.Findings) != 0 || !strings.HasPrefix(reviewInput(body, reviewcheck.InputDocs), "OBSERVED") {
		t.Fatalf("fresh docs: %+v", body)
	}
	_, body, _ = review(t, root, base, "--docs-check", docs(base, "stale"))
	if wantVerdict(t, body, reviewcheck.VerdictClean); len(body.Findings) != 0 || reviewInput(body, reviewcheck.InputDocs) != "NOT_OBSERVED revision-mismatch" {
		t.Fatalf("other revision: %+v", body)
	}
	// A page whose generated bytes differ is stale although every binding is fresh.
	name := docs(head, "fresh")
	raw, err := os.ReadFile(name)
	if err == nil {
		err = os.WriteFile(name, bytes.Replace(raw, []byte(`"output_differences":[]`), []byte(`"output_differences":["docs/page.md"]`), 1), 0o600)
	}
	if err != nil {
		t.Fatal(err)
	}
	_, body, _ = review(t, root, base, "--docs-check", name)
	if wantVerdict(t, body, reviewcheck.VerdictClean); findingsText(body) != "stale-docs docs/page.md output-differs" {
		t.Fatalf("changed page: %+v", body)
	}
	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{bad, bad + ".absent"} {
		if code, _, stderr := review(t, root, base, "--docs-check", name); code != 2 || !strings.Contains(stderr, reviewInputInvalid) {
			t.Fatalf("%s: exit %d %s", name, code, stderr)
		}
	}
}

// RVE-V1-006: --ticket never leaves the answer CLEAN, because a ticket records evidence without
// naming a criterion; without any at the current revision each criterion is a finding.
func TestRVEV1006TicketCriteria(t *testing.T) {
	ticket := func(evidence string) string {
		return `{"acceptanceCriteria":["one","two"],"acceptanceRevision":"2","attachedEvidence":` + evidence + `,"ticketId":"ticket:demo:main:D-1"}`
	}
	root, base := reviewGoRepo(t, map[string]string{
		".taskman/tickets/D-1.json": ticket("[]"),
		".taskman/tickets/D-2.json": strings.Replace(ticket(`[{"acceptanceRevision":"1","evidence":["sha256:aa"]}]`), "D-1", "D-2", 1),
		".taskman/tickets/D-3.json": strings.Replace(ticket(`[{"acceptanceRevision":"2","evidence":["sha256:aa"]}]`), "D-1", "D-3", 1),
		".taskman/tickets/D-4.json": strings.NewReplacer("D-1", "D-4", `["one","two"]`, "[]").Replace(ticket("[]")),
		".taskman/tickets/D-5.json": "{}",
	})
	saveReceipt(t, root, "test-run.json", reviewReceipt(t, reviewManifest(t, root, base)))
	_, body, _ := review(t, root, base)
	wantVerdict(t, body, reviewcheck.VerdictClean)
	if got := reviewInput(body, reviewcheck.InputCriteria); got != "absent" {
		t.Fatalf("criteria without --ticket: %q", got)
	}
	for id, want := range map[string]struct {
		findings int
		reason   string
	}{"D-1": {2, "no-criterion-evidence"}, "D-2": {2, "no-criterion-evidence"}, "D-3": {2, "evidence-not-per-criterion"}, "D-4": {0, "no-criteria"}, "D-9": {0, "ticket-not-found"}} {
		_, body, stderr := review(t, root, base, "--ticket", id)
		if stderr != "" {
			t.Fatalf("%s: %s", id, stderr)
		}
		wantVerdict(t, body, reviewcheck.VerdictIncomplete)
		if body.Totals.Findings[reviewcheck.FindingCriterion] != want.findings || reviewInput(body, reviewcheck.InputCriteria) != "NOT_OBSERVED "+want.reason {
			t.Fatalf("%s: %+v", id, body)
		}
	}
	if code, _, stderr := review(t, root, base, "--ticket", "D-5"); code != 2 || !strings.Contains(stderr, reviewInputInvalid) {
		t.Fatalf("a record that is no ticket: exit %d %s", code, stderr)
	}
}

// RVE-V1-007: malformed input and a changed worktree are refused with a typed error and no body.
func TestRVEV1007ReviewRefusals(t *testing.T) {
	root, base := reviewGoRepo(t, nil)
	garbage := filepath.Join(t.TempDir(), "garbage.json")
	if err := os.WriteFile(garbage, []byte("not a receipt\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		args []string
		code string
	}{
		{[]string{"--base", base, "--receipt", garbage}, reviewInputInvalid},
		{[]string{"--base", base, "--receipt", garbage + ".absent"}, reviewInputInvalid},
		{[]string{"--base", base, "--ticket", "../x"}, "invalid-arguments"},
		{[]string{"--base", base, "--ticket"}, "invalid-arguments"},
		{[]string{"--base", base, "--base", base}, "invalid-arguments"},
		{[]string{"--base", base, "--max-refs", "3"}, "invalid-arguments"},
		{[]string{"--base", base[:12]}, "invalid-arguments"},
		{nil, "invalid-arguments"},
		{[]string{"--base", strings.Repeat("1", 40)}, "unsupported-repository-guidance"},
	} {
		code, stdout, stderr := runCLI(t, append([]string{"--root", root, "review"}, test.args...)...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, test.code) {
			t.Fatalf("%v: exit %d stdout %q stderr %s; want %s", test.args, code, stdout, stderr, test.code)
		}
	}
	edit := func() { shopWrite(t, root, map[string]string{"new.txt": "x\n"}) }
	for name, change := range map[string]func(){"edit": edit, "commit": func() { edit(); shopCommit(t, root, "moved") }} {
		if _, _, err := checkReview(context.Background(), reviewInvocation{Root: root, Base: base}, change); err == nil {
			t.Fatalf("an %s during the review was accepted", name)
		}
		if err := os.Remove(filepath.Join(root, "new.txt")); err != nil {
			t.Fatal(err)
		}
		if name == "commit" {
			shopCommit(t, root, "moved back")
		}
	}
}

// reviewDocsCheck is the bytes `corvint docs check` prints for one binding in the given state.
func reviewDocsCheck(t *testing.T, revision, state string) []byte {
	t.Helper()
	raw, err := flowdocs.Encode(flowdocs.Check{Target: doccorpus.Repository{Revision: revision}, Output: flowdocs.OutputChecked, Clean: state == "fresh",
		OpaqueChanges: []flowdocs.OpaqueChange{}, Added: []string{}, Retired: []string{}, OutputDifferences: []string{},
		Bindings: []flowdocs.BindingCheck{{ID: "claim-1", State: state, Reason: "source changed", Evidence: []flowdocs.AnchorCheck{}}}})
	if err != nil {
		t.Fatal(err)
	}
	return append(raw, '\n')
}

// flowReviewRepo is the flow fixture with every inventory test linked and reviewed, and one change to
// src/cart.ts, which the checkout flow imports, after the base; stale keeps the
// checkout links at the anchor their source outgrew before the base, change writes more
// files and edit changes the flow intents with it.
func flowReviewRepo(t *testing.T, stale bool, change map[string]string, edit func(checkout, search *appflows.FlowIntent)) (root, base string) {
	t.Helper()
	root, _ = flowPlanCLIRepo(t, flowPlanCLIDeclaration, flowPlanCLIConfig)
	intents := [2]appflows.FlowIntent{}
	names := [2]string{"flows/checkout.json", "flows/search.json"}
	for i, name := range names {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err == nil {
			err = json.Unmarshal(raw, &intents[i])
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	write := func() {
		for i, name := range names {
			raw, err := json.Marshal(intents[i])
			if err != nil {
				t.Fatal(err)
			}
			shopWrite(t, root, map[string]string{name: string(raw)})
		}
	}
	orphan := intents[1].Links[1]
	orphan.Target = appflows.LinkTarget{Type: "test", Path: "e2e/orphan.spec.ts", TestKey: "orphan.spec.ts > wanders"}
	intents[1].Links = append(intents[1].Links, orphan)
	intents[0].Preconditions = append(intents[0].Preconditions, "the shop is open") // A review anchor is a commit that changed the intent.
	write()
	anchor := shopCommit(t, root, "link the orphan")
	for i := range intents {
		for j := range intents[i].Links {
			if i == 1 || !stale {
				intents[i].Links[j].ReviewedAt = anchor
			}
		}
	}
	write()
	base = shopCommit(t, root, "review the links")
	shopWrite(t, root, map[string]string{"src/cart.ts": "export function total(n: number): number {\n  return n + 1;\n}\n"})
	if edit != nil {
		edit(&intents[0], &intents[1])
		write()
	}
	shopWrite(t, root, change)
	head := shopCommit(t, root, "the change")
	writeFlowPlanDiscovery(t, root, head, "playwright.config.ts", "chromium")
	return root, base
}

// flowReceipt is the fixture's complete receipt with one passing row per spec file.
func flowReceipt(t *testing.T, root, base string, outcomes map[string]string) sessiontest.Receipt {
	t.Helper()
	receipt := reviewReceipt(t, reviewManifest(t, root, base))
	invocation := sessiontest.Invocation{Adapter: sessiontest.AdapterContract, AdapterManifest: sessiontest.AdapterManifests()[sessiontest.AdapterContract].Profile, Argv: []string{"playwright", "test"}, Env: []string{}, Instance: "playwright@.", Settings: &sessiontest.RunSettings{Changed: []string{}}}
	titles := map[string]string{"checkout": "pays", "orphan": "wanders", "search": "finds"}
	for _, spec := range []string{"checkout", "orphan", "search"} {
		outcome := sessiontest.OutcomePass
		if given, ok := outcomes[spec]; ok {
			outcome = given
		}
		if outcome == "" {
			continue
		}
		if outcome == sessiontest.OutcomeFail {
			invocation.Exit, receipt.Result = 1, sessiontest.ResultFail
		}
		unit := "playwright:e2e/" + spec + ".spec.ts"
		invocation.Outcomes = append(invocation.Outcomes, sessiontest.Outcome{Outcome: outcome, Slice: "playwright@.", Unit: unit})
		if outcome == sessiontest.OutcomePass {
			invocation.Tests = append(invocation.Tests, contract.Result{ID: unit + "::" + titles[spec], Outcome: "pass"})
		}
	}
	receipt.Invocations = append(receipt.Invocations, invocation)
	return receipt
}

// RVE-V1-003, RVE-V1-004, RVE-V1-007: flows evidence decides the verdict only through a passing
// linked test and a reviewed link; every declaration that cannot be read or proved is INCOMPLETE.
func TestRVEV1003FlowVariationsAndInventory(t *testing.T) {
	for name, test := range map[string]struct {
		edit     func(checkout, search *appflows.FlowIntent)
		outcomes map[string]string
		change   map[string]string
		stale    bool
		tamper   func(t *testing.T, root string)
		verdict  string
		finding  string
		flows    string
		stock    string
	}{
		"all pass":               {verdict: reviewcheck.VerdictClean, flows: "OBSERVED"},
		"linked test not run":    {outcomes: map[string]string{"checkout": ""}, verdict: reviewcheck.VerdictFindings, finding: "untested-variation checkout/checkout.happy no-passing-test"},
		"linked test NOT_RUN":    {outcomes: map[string]string{"checkout": sessiontest.OutcomeNotRun}, verdict: reviewcheck.VerdictFindings, finding: "untested-variation checkout/checkout.happy no-passing-test"},
		"linked test failed":     {outcomes: map[string]string{"checkout": sessiontest.OutcomeFail}, verdict: reviewcheck.VerdictIncomplete, finding: "untested-variation checkout/checkout.guest failed"},
		"unreached flow not run": {outcomes: map[string]string{"search": ""}, verdict: reviewcheck.VerdictClean, flows: "OBSERVED"},
		"unproved plan":          {change: map[string]string{"tool.py": "import importlib\nimportlib.import_module(name)\n"}, outcomes: map[string]string{"search": ""}, verdict: reviewcheck.VerdictIncomplete, flows: "NOT_OBSERVED e2e-plan-full: E2E_PLAN_UNBOUNDED"},
		"edited source link": {change: map[string]string{"src/checkout.ts": "import { total } from \"./cart\";\n\nexport function pay(n: number): number {\n  return total(n) + 2;\n}\n"},
			verdict: reviewcheck.VerdictClean},
		"edited linked test": {change: map[string]string{"e2e/checkout.spec.ts": "import { origin } from \"./pages/shop\";\n\ntest(\"pays\", () => origin + 1);\n"},
			verdict: reviewcheck.VerdictFindings, finding: "unassigned-e2e e2e/checkout.spec.ts link-stale\nuntested-variation checkout/checkout.guest no-linked-test"},
		"changed flow without a test": {edit: func(checkout, _ *appflows.FlowIntent) { checkout.Links = checkout.Links[:2] },
			verdict: reviewcheck.VerdictFindings, finding: "untested-variation checkout/checkout.guest no-linked-test"},
		"unlinked spec": {edit: func(_, search *appflows.FlowIntent) { search.Links = search.Links[:2] },
			verdict: reviewcheck.VerdictFindings, finding: "unassigned-e2e e2e/orphan.spec.ts no-link"},
		"stale source link": {stale: true, verdict: reviewcheck.VerdictIncomplete, flows: "NOT_OBSERVED e2e-plan-unknown: E2E_FLOW_STALE"},
		"stale source link in a full plan": {stale: true, change: map[string]string{"playwright.config.ts": flowPlanCLIConfig + "\n"},
			verdict: reviewcheck.VerdictIncomplete, flows: "NOT_OBSERVED e2e-plan-full"},
		"invalid declaration": {change: map[string]string{appflows.FlowsDeclarationPath: "{"},
			verdict: reviewcheck.VerdictIncomplete, flows: "NOT_OBSERVED flows-declaration-invalid", stock: "NOT_OBSERVED"},
		"declaration removed": {change: map[string]string{appflows.FlowsDeclarationPath: ""},
			verdict: reviewcheck.VerdictIncomplete, flows: "NOT_OBSERVED flows-declaration-", stock: "NOT_OBSERVED"},
		"discovery of another commit": {tamper: func(t *testing.T, root string) {
			writeFlowPlanDiscovery(t, root, mustRev(t, root, "HEAD~1"), "playwright.config.ts", "chromium")
		}, verdict: reviewcheck.VerdictIncomplete, stock: "NOT_OBSERVED"},
		"no discovery": {tamper: func(t *testing.T, root string) {
			if err := os.Remove(filepath.Join(root, "discovery.json")); err != nil {
				t.Fatal(err)
			}
		}, verdict: reviewcheck.VerdictIncomplete, stock: "NOT_OBSERVED"},
	} {
		t.Run(name, func(t *testing.T) {
			root, base := flowReviewRepo(t, test.stale, test.change, test.edit)
			saveReceipt(t, root, "test-run.json", flowReceipt(t, root, base, test.outcomes))
			if test.tamper != nil {
				test.tamper(t, root)
			}
			_, body, _ := review(t, root, base)
			wantVerdict(t, body, test.verdict)
			if got := findingsText(body); !strings.Contains(got, test.finding) || (test.finding == "" && got != "" && test.verdict == reviewcheck.VerdictClean) {
				t.Fatalf("findings %q, want %q", got, test.finding)
			}
			if got := reviewInput(body, reviewcheck.InputFlows); !strings.HasPrefix(got, test.flows) {
				t.Fatalf("flows input %q, want %q", got, test.flows)
			}
			if got := reviewInput(body, reviewcheck.InputInventory); !strings.HasPrefix(got, test.stock) {
				t.Fatalf("inventory input %q, want %q", got, test.stock)
			}
		})
	}
}

func mustRev(t *testing.T, root, name string) string {
	t.Helper()
	return strings.TrimSpace(shopGit(t, root, "rev-parse", "--verify", name))
}

// RVE-V1-003: a gap in a flow the unproved reach leaves out is not a proof that it is unchanged.
func TestRVEV1003UnprovedReachIsIncomplete(t *testing.T) {
	root, base := flowPlanCLIRepo(t, flowPlanCLIDeclaration, flowPlanCLIConfig)
	for outcome, want := range map[string]string{"": "NOT_OBSERVED reach-unknown", sessiontest.OutcomePass: "OBSERVED"} {
		saveReceipt(t, root, "test-run.json", flowReceipt(t, root, base, map[string]string{"search": outcome}))
		_, body, _ := review(t, root, base)
		if got := reviewInput(body, reviewcheck.InputFlows); strings.TrimSpace(got) != want {
			t.Fatalf("search %q: flows input %q, want %q: %s", outcome, got, want, findingsText(body))
		}
	}
}

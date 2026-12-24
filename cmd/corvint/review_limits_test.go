// SPDX-License-Identifier: Apache-2.0

package main

import (
	"cmp"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Beamfall/corvint/internal/reviewcheck"
	"github.com/Beamfall/corvint/internal/sessiontest"
)

// sessionRun drives the real `corvint test --base` and gives the receipt it left.
func sessionRun(t *testing.T, root, base string) sessiontest.Receipt {
	t.Helper()
	if code, stdout, stderr := runCLI(t, "--root", root, "test", "--base", base); code != 0 {
		t.Fatalf("corvint test: exit %d %s %s", code, stdout, stderr)
	}
	receipt, err := sessiontest.ReadReceipt(filepath.Join(root, ".git", "corvint", "test-run.json"))
	if err != nil {
		t.Fatal(err)
	}
	return receipt
}

// RVE-V1-002: whatever the caller's environment does to a real run, a run that the environment may
// have narrowed never reads CLEAN, and the finding names the setting and not its value.
func TestRVEV1002CallerSettingsNarrowARealRun(t *testing.T) {
	goEnv := filepath.Join(t.TempDir(), "goenv")
	if err := os.WriteFile(goEnv, []byte("GOFLAGS=-run=XXX\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	module := filepath.Join(t.TempDir(), "go.work")
	ignoring := filepath.Join(t.TempDir(), "ignoring.mk")
	if err := os.WriteFile(ignoring, []byte(".IGNORE:\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	version, _ := exec.Command("make", "--version").Output()
	const broken = "exit 1"
	for name, test := range map[string]struct {
		variable, value string
		reason          string
		// suite is the recipe of a declared make suite the change selects.
		suite string
	}{
		"nothing":            {},
		"harmless flags":     {variable: "GOFLAGS", value: "-mod=mod -p=2 -count=1"},
		"run pattern":        {variable: "GOFLAGS", value: "-run=XXX", reason: "settings-not-declared: GOFLAGS"},
		"short":              {variable: "GOFLAGS", value: "-short", reason: "settings-not-declared: GOFLAGS"},
		"exec":               {variable: "GOFLAGS", value: "-exec=true", reason: "settings-not-declared: GOFLAGS"},
		"build tags":         {variable: "GOFLAGS", value: "-tags=nothing", reason: "settings-not-declared: GOFLAGS"},
		"count zero":         {variable: "GOFLAGS", value: "-count=0", reason: "settings-not-declared: GOFLAGS"},
		"GOENV file":         {variable: "GOENV", value: goEnv, reason: "settings-not-declared: GOFLAGS"},
		"a workspace beside": {variable: "GOWORK", value: module, reason: "settings-not-declared: GOWORK"},
		"a make suite":       {suite: "true"},
		"make prints only":   {variable: "GNUMAKEFLAGS", value: "--just-print", reason: "settings-not-declared: GNUMAKEFLAGS", suite: broken},
		"make goes on":       {variable: "GNUMAKEFLAGS", value: "--ignore-errors", reason: "settings-not-declared: GNUMAKEFLAGS", suite: broken},
		"another makefile":   {variable: "MAKEFILES", value: ignoring, reason: "settings-not-declared: MAKEFILES", suite: broken},
	} {
		t.Run(name, func(t *testing.T) {
			files := map[string]string{}
			if test.suite != "" {
				if !strings.HasPrefix(string(version), "GNU Make 4") {
					t.Skip("no GNU make 4")
				}
				t.Setenv("MAKEFLAGS", "")
				files["Makefile"] = "shell-test:\n\t@" + test.suite + "\n"
				files[sessiontest.CommandsPath] = `{"profile":"corvint-test-commands/0","go":{"env":{"GOTOOLCHAIN":"local"},"flags":["-count=1"]},"languages":{"shell":["make","shell-test"]}}` + "\n"
			}
			root, base := reviewGoRepo(t, files)
			if test.suite != "" {
				shopWrite(t, root, map[string]string{"tool.sh": "#!/bin/sh\n"})
				shopCommit(t, root, "add a script")
			}
			// The host's own GOFLAGS would win over the GOENV file.
			t.Setenv("GOFLAGS", "")
			if test.variable == "GOWORK" {
				// Go names the module by its resolved folder; a Mac's temporary folder is a link.
				resolved, err := filepath.EvalSymlinks(root)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(module, []byte("go 1.27.0\n\nuse "+resolved+"\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if test.variable != "" {
				t.Setenv(test.variable, test.value)
			}
			sessionRun(t, root, base)
			_, body, _ := review(t, root, base)
			if test.reason == "" {
				wantVerdict(t, body, reviewcheck.VerdictClean)
				return
			}
			wantVerdict(t, body, reviewcheck.VerdictFindings)
			if got := findingsText(body); !strings.Contains(got, test.reason) || strings.Contains(got, test.value) {
				t.Fatalf("findings %q, want %q", got, test.reason)
			}
		})
	}
}

// RVE-V1-002: a receipt that does not say what limited its run, as every older one does not, shows
// no pass.
func TestRVEV1002ReceiptWithoutSettingsIsNotCounted(t *testing.T) {
	root, base := reviewGoRepo(t, nil)
	receipt := sessionRun(t, root, base)
	_, body, _ := review(t, root, base)
	wantVerdict(t, body, reviewcheck.VerdictClean)
	for i := range receipt.Invocations {
		receipt.Invocations[i].Settings = nil
	}
	saveReceipt(t, root, "test-run.json", receipt)
	_, body, _ = review(t, root, base)
	wantVerdict(t, body, reviewcheck.VerdictFindings)
	if got := strings.Count(findingsText(body), "settings-not-recorded"); got != body.Totals.Selected {
		t.Fatalf("findings %q", findingsText(body))
	}
}

// RVE-V1-002: what the recorded command sets itself is read by the narrowing checks and not refused
// as the caller's, in an env prefix too; a program named by -exec counts in the CI profile only.
func TestRVEV1002DeclaredSettings(t *testing.T) {
	for name, test := range map[string]struct {
		argv, env, changed []string
		profile            string
		want               string
	}{
		"declared tags":            {env: []string{"GOFLAGS=-tags=x"}, changed: []string{"GOFLAGS=-tags=x"}},
		"declared short":           {env: []string{"GOFLAGS=-short"}, changed: []string{"GOFLAGS=-short"}, want: "narrower-run"},
		"prefixed tags":            {argv: []string{"env", "GOFLAGS=-tags=x", "go", "test"}, changed: []string{"GOFLAGS=-tags=x"}},
		"prefixed short":           {argv: []string{"env", "GOFLAGS=-short", "go", "test"}, changed: []string{"GOFLAGS=-short"}, want: "narrower-run"},
		"another value":            {env: []string{"GOFLAGS=-tags=x"}, changed: []string{"GOFLAGS=-tags=y"}, want: "settings-not-declared: GOFLAGS"},
		"an assignment as a value": {argv: []string{"go", "test", "GOFLAGS=-short"}, changed: []string{"GOFLAGS=-short"}, want: "settings-not-declared: GOFLAGS"},
		"quoted flags":             {changed: []string{"GOFLAGS='-mod=mod'"}, want: "settings-not-declared: GOFLAGS"},
		"another runner":           {changed: []string{"NODE_OPTIONS"}, want: "settings-not-declared: NODE_OPTIONS"},
		"exec, local":              {argv: []string{"go", "test", "-exec", "true"}, profile: sessiontest.ProfileLocal, want: "narrower-run"},
		"exec, CI":                 {argv: []string{"go", "test", "-exec", "confine"}, profile: sessiontest.ProfileCI},
	} {
		t.Run(name, func(t *testing.T) {
			if test.argv == nil {
				test.argv = []string{"go", "test"}
			}
			unit := sessiontest.Unit{Adapter: sessiontest.AdapterGo, Slice: sessiontest.SliceWhole, Unit: "go:example.test/m/lib"}
			source := sessiontest.SourceIdentity{Head: strings.Repeat("a", 40), Tree: strings.Repeat("b", 40)}
			evidence := &reviewEvidence{rows: map[string][]reviewRow{}, root: t.TempDir()}
			receipt := sessiontest.Receipt{Revision: source.Head, Source: source, SourceDigest: mustDigest(source), Result: sessiontest.ResultPass, RunnerProfile: test.profile,
				Invocations: []sessiontest.Invocation{{Adapter: unit.Adapter, AdapterManifest: sessiontest.AdapterManifests()[unit.Adapter].Profile, Argv: test.argv, Env: test.env,
					Settings: &sessiontest.RunSettings{Changed: test.changed}, Outcomes: []sessiontest.Outcome{{Unit: unit.Unit, Slice: unit.Slice, Outcome: sessiontest.OutcomePass}}}}}
			evidence.add(receipt, "receipt.json", source)
			if got, _ := evidence.coverage(unit); got != test.want {
				t.Fatalf("coverage %q, want %q", got, test.want)
			}
		})
	}
}

// RVE-V1-002: the go command obeys a quoted flag of the declaration's GOFLAGS, so a real run under
// one never reads CLEAN, in a narrowed plan and in a FULL one.
func TestRVEV1002QuotedDeclaredFlags(t *testing.T) {
	for _, selection := range []string{"", "full"} {
		for flags, verdict := range map[string]string{
			"-count=1":   reviewcheck.VerdictClean,
			"'-count=0'": reviewcheck.VerdictFindings,
			"'-run=XXX'": reviewcheck.VerdictFindings,
			"\"-short\"": reviewcheck.VerdictFindings,
		} {
			t.Run(selection+" "+flags, func(t *testing.T) {
				declaration, err := json.Marshal(map[string]any{"profile": "corvint-test-commands/0", "go": map[string]any{"env": map[string]string{"GOFLAGS": flags, "GOTOOLCHAIN": "local"}, "flags": []string{}}, "languages": map[string]any{}})
				if err != nil {
					t.Fatal(err)
				}
				root, base := reviewGoRepo(t, map[string]string{sessiontest.CommandsPath: string(declaration) + "\n"})
				t.Setenv("GOFLAGS", "")
				t.Setenv("CORVINT_SELECTION", selection)
				sessionRun(t, root, base)
				_, body, _ := review(t, root, base)
				if verdict == reviewcheck.VerdictFindings && selection == "full" {
					verdict = reviewcheck.VerdictIncomplete // a FULL plan needs every unit
				}
				wantVerdict(t, body, verdict)
				if got := strings.Count(findingsText(body), " narrower-run"); verdict != reviewcheck.VerdictClean && got != body.Totals.Selected {
					t.Fatalf("findings %q", findingsText(body))
				}
			})
		}
	}
}

// RVE-V1-002: the go entry of a FULL plan runs go test with the declaration's flags and environment,
// and is held to the same narrowing checks as a Go package. Another declared suite is what its
// declaration says it is.
func TestRVEV1002GoEntryOfAFullPlan(t *testing.T) {
	for name, test := range map[string]struct {
		unit      string
		argv, env []string
		profile   string
		want      string
	}{
		"plain":            {},
		"harmless flags":   {argv: []string{"go", "test", "-p", "1", "-count=1", "./..."}, env: []string{"GOFLAGS=-tags=x"}},
		"count zero":       {argv: []string{"go", "test", "-count=0", "./..."}, want: "narrower-run"},
		"short":            {argv: []string{"go", "test", "-short", "./..."}, want: "narrower-run"},
		"run pattern":      {argv: []string{"go", "test", "-run", "XXX", "./..."}, want: "narrower-run"},
		"skip":             {argv: []string{"go", "test", "-skip=.", "./..."}, want: "narrower-run"},
		"GOFLAGS short":    {env: []string{"GOFLAGS=-short"}, want: "narrower-run"},
		"GOFLAGS quoted":   {env: []string{"GOFLAGS='-count=0'"}, want: "narrower-run"},
		"exec, CI":         {argv: []string{"go", "test", "-exec", "confine", "./..."}, profile: sessiontest.ProfileCI},
		"another declared": {unit: "declared:shell", argv: []string{"go", "test", "-run", "TestShell", "./scripts"}},
	} {
		t.Run(name, func(t *testing.T) {
			if test.argv == nil {
				test.argv = []string{"go", "test", "./..."}
			}
			unit := sessiontest.Unit{Adapter: sessiontest.AdapterDeclared, Slice: sessiontest.SliceWhole, Unit: cmp.Or(test.unit, "declared:go")}
			source := sessiontest.SourceIdentity{Head: strings.Repeat("a", 40), Tree: strings.Repeat("b", 40)}
			evidence := &reviewEvidence{rows: map[string][]reviewRow{}, root: t.TempDir()}
			receipt := sessiontest.Receipt{Revision: source.Head, Source: source, SourceDigest: mustDigest(source), Result: sessiontest.ResultPass, RunnerProfile: test.profile,
				Invocations: []sessiontest.Invocation{{Adapter: unit.Adapter, AdapterManifest: sessiontest.AdapterManifests()[unit.Adapter].Profile, Argv: test.argv, Env: test.env,
					Settings: &sessiontest.RunSettings{Changed: test.env}, Outcomes: []sessiontest.Outcome{{Unit: unit.Unit, Slice: unit.Slice, Outcome: sessiontest.OutcomePass}}}}}
			evidence.add(receipt, "receipt.json", source)
			if got, _ := evidence.coverage(unit); got != test.want {
				t.Fatalf("coverage %q, want %q", got, test.want)
			}
		})
	}
}

// RVE-V1-002: a failed run of the head tree wins over a pass of it, whichever file or time it has,
// also when it names no failed unit, no unit at all, or a unit the plan does not select.
func TestRVEV1002AFailedRunWinsOverAPass(t *testing.T) {
	for name, test := range map[string]struct {
		edit              func(*sessiontest.Receipt)
		verdict, findings string
		receipts, receipt string
	}{
		"every outcome passed": {edit: func(r *sessiontest.Receipt) { r.Invocations[0].Exit = 1 }, verdict: reviewcheck.VerdictFindings, findings: "exit-nonzero"},
		"no outcome": {edit: func(r *sessiontest.Receipt) {
			r.Invocations[0].Exit, r.Invocations[0].Outcomes = 1, []sessiontest.Outcome{}
		}, verdict: reviewcheck.VerdictIncomplete, receipt: "failure-not-shown"},
		"one names no unit, another failed": {edit: func(r *sessiontest.Receipt) {
			r.Invocations[0].Exit, r.Invocations[0].Outcomes = 1, []sessiontest.Outcome{}
			r.Invocations[1].Exit, r.Invocations[1].Outcomes[0].Outcome = 1, sessiontest.OutcomeFail
		}, verdict: reviewcheck.VerdictIncomplete, receipt: "failure-not-shown"},
		"the declared suite": {edit: func(r *sessiontest.Receipt) {
			r.Invocations[0].Exit, r.Invocations[0].Outcomes[0] = 1, sessiontest.Outcome{Outcome: sessiontest.OutcomeFail, Slice: sessiontest.SliceWhole, Unit: "declared:go"}
		}, verdict: reviewcheck.VerdictIncomplete, receipts: "NOT_OBSERVED unplanned-unit-failed: declared:go"},
		"a file of an instance outside the plan": {edit: func(r *sessiontest.Receipt) {
			r.Invocations[0].Exit, r.Invocations[0].Adapter, r.Invocations[0].AdapterManifest = 1, sessiontest.AdapterContract, sessiontest.AdapterManifests()[sessiontest.AdapterContract].Profile
			r.Invocations[0].Outcomes = []sessiontest.Outcome{{Outcome: sessiontest.OutcomeFail, Slice: "playwright@web", Unit: "playwright:e2e/pay.spec.ts"}}
		}, verdict: reviewcheck.VerdictIncomplete, receipts: "NOT_OBSERVED unplanned-unit-failed: playwright:e2e/pay.spec.ts"},
	} {
		t.Run(name, func(t *testing.T) {
			root, base := reviewGoRepo(t, nil)
			passed := sessionRun(t, root, base)
			_, body, _ := review(t, root, base)
			wantVerdict(t, body, reviewcheck.VerdictClean)
			later := reviewReceipt(t, reviewManifest(t, root, base))
			later.Result = sessiontest.ResultFail
			test.edit(&later)
			saveReceipt(t, root, "test-run.0.json", later)
			check := func(args ...string) {
				t.Helper()
				_, body, _ := review(t, root, base, args...)
				wantVerdict(t, body, test.verdict)
				if got := findingsText(body); !strings.Contains(got, test.findings) {
					t.Fatalf("findings %q, want %q", got, test.findings)
				}
				if got := reviewInput(body, reviewcheck.InputReceipts); !strings.HasPrefix(got, test.receipts) {
					t.Fatalf("receipts %q, want %q", got, test.receipts)
				}
				if !slices.ContainsFunc(body.Inputs, func(input reviewcheck.Input) bool {
					return test.receipt == "" || input.Kind == reviewcheck.InputReceipt && input.State == reviewcheck.StateNotObserved && input.Reason == test.receipt
				}) {
					t.Fatalf("no receipt is %q: %+v", test.receipt, body.Inputs)
				}
			}
			check()
			// The file names carry no order: the failure wins from the other file too.
			saveReceipt(t, root, "test-run.0.json", passed)
			saveReceipt(t, root, "test-run.json", later)
			check()
		})
	}
}

// RVE-V1-004: a repository without a flow declaration has no link, so each Playwright test of the
// head is unassigned, and one whose Playwright tests cannot be found is INCOMPLETE.
func TestRVEV1004PlaywrightWithoutADeclaration(t *testing.T) {
	const spec = "import { test } from \"@playwright/test\";\n\ntest(\"new\", () => {});\n"
	commands := map[string]string{sessiontest.CommandsPath: `{"profile":"corvint-test-commands/0","go":{"env":{"GOTOOLCHAIN":"local"},"flags":["-count=1"]},"languages":{"typescript":{"none":"no suite"}}}` + "\n"}
	config := "import { defineConfig } from \"@playwright/test\";\n\nexport default defineConfig({ testDir: \"e2e\" });\n"
	for name, test := range map[string]struct {
		before, change map[string]string
		verdict        string
		findings       string
		stock          string
	}{
		"no Playwright": {change: map[string]string{"src/a.ts": "export const a = 1;\n"}, verdict: reviewcheck.VerdictClean, stock: "OBSERVED not-declared"},
		"a new test": {before: map[string]string{"playwright.config.ts": config}, change: map[string]string{"e2e/new.spec.ts": spec},
			verdict: reviewcheck.VerdictFindings, findings: "unassigned-e2e e2e/new.spec.ts no-link", stock: "OBSERVED not-declared"},
		"a new test without a configuration": {change: map[string]string{"e2e/new.spec.ts": spec},
			verdict: reviewcheck.VerdictFindings, findings: "unassigned-e2e e2e/new.spec.ts no-link"},
		"a configuration without a test": {before: map[string]string{"playwright.config.ts": config}, change: map[string]string{"src/a.ts": "export const a = 1;\n"},
			verdict: reviewcheck.VerdictIncomplete, stock: "NOT_OBSERVED inventory-not-derived"},
		"a component test the reading does not look at": {change: map[string]string{"journeys/pay.tsx": "import { test } from \"@playwright/experimental-ct-react\";\n\ntest(\"new\", () => {});\n"},
			verdict: reviewcheck.VerdictIncomplete, stock: "NOT_OBSERVED inventory-not-derived"},
		"a test the reading does not look at": {change: map[string]string{"journeys/pay.ts": spec},
			verdict: reviewcheck.VerdictIncomplete, stock: "NOT_OBSERVED inventory-not-derived"},
		"a test of two frameworks beside a found one": {before: map[string]string{"playwright.config.ts": config}, change: map[string]string{
			"e2e/new.spec.ts": spec, "e2e/both.spec.ts": "import { vi } from \"vitest\";\n" + spec,
		}, verdict: reviewcheck.VerdictIncomplete, findings: "unassigned-e2e e2e/new.spec.ts no-link", stock: "NOT_OBSERVED inventory-not-derived: e2e/both.spec.ts"},
		"a test it cannot attribute": {before: map[string]string{"playwright.config.ts": config}, change: map[string]string{"e2e/new.spec.ts": "test(\"new\", () => {});\n"},
			verdict: reviewcheck.VerdictIncomplete, stock: "NOT_OBSERVED inventory-not-derived"},
	} {
		t.Run(name, func(t *testing.T) {
			files := map[string]string{"package.json": `{"name":"shop","private":true}`}
			for _, group := range []map[string]string{commands, test.before} {
				for path, body := range group {
					files[path] = body
				}
			}
			root, _ := reviewGoRepo(t, files)
			base := mustRev(t, root, "HEAD")
			change := map[string]string{"lib/lib.go": "package lib\n\nfunc Help() string { return \"help?\" }\n"}
			for path, body := range test.change {
				change[path] = body
			}
			shopWrite(t, root, change)
			shopCommit(t, root, "add")
			sessionRun(t, root, base)
			_, body, _ := review(t, root, base)
			if got := findingsText(body); !strings.Contains(got, test.findings) {
				t.Fatalf("findings %q, want %q", got, test.findings)
			}
			if got := reviewInput(body, reviewcheck.InputInventory); !strings.HasPrefix(got, test.stock) {
				t.Fatalf("inventory %q, want %q", got, test.stock)
			}
			wantVerdict(t, body, test.verdict)
		})
	}
}

// RVE-V1-002: a run that needs a file Git ignores counts, and the body says that no such file was
// checked, whether or not one is there now.
func TestRVEV1002IgnoredFilesAreNamed(t *testing.T) {
	root, _ := reviewGoRepo(t, map[string]string{".gitignore": "gen.go\n"})
	base := mustRev(t, root, "HEAD")
	shopWrite(t, root, map[string]string{"lib/lib.go": "package lib\n\nfunc Help() string { return generated }\n"})
	shopCommit(t, root, "need an ignored file")
	shopWrite(t, root, map[string]string{"lib/gen.go": "package lib\n\nconst generated = \"g\"\n"})
	sessionRun(t, root, base)
	_, body, _ := review(t, root, base)
	wantVerdict(t, body, reviewcheck.VerdictClean)
	if got := reviewInput(body, reviewcheck.InputReceipts); got != "OBSERVED ignored-files-not-checked: lib/gen.go" {
		t.Fatalf("receipts %q", got)
	}
	if err := os.Remove(filepath.Join(root, "lib", "gen.go")); err != nil {
		t.Fatal(err)
	}
	_, body, _ = review(t, root, base)
	if got := reviewInput(body, reviewcheck.InputReceipts); got != "OBSERVED ignored-files-not-checked: none is present now" {
		t.Fatalf("receipts %q", got)
	}
}

// RVE-V1-007: a changed language the repository declares to have no suite is named in the body, and
// so is a changed unit no test covers.
func TestRVEV1007UntestedChangeIsNamed(t *testing.T) {
	root, _ := reviewGoRepo(t, map[string]string{"py/m.py": "X = 1\n",
		sessiontest.CommandsPath: `{"profile":"corvint-test-commands/0","go":{"env":{"GOTOOLCHAIN":"local"},"flags":["-count=1"]},"languages":{"python":{"none":"fixtures only"}}}` + "\n",
		"bare/bare.go":           "package bare\n"})
	base := mustRev(t, root, "HEAD")
	shopWrite(t, root, map[string]string{"py/m.py": "X = 2\n", "bare/bare.go": "package bare\n\nconst One = 1\n", "lib/lib.go": "package lib\n\nfunc Help() string { return \"help?\" }\n"})
	shopCommit(t, root, "both")
	sessionRun(t, root, base)
	_, body, _ := review(t, root, base)
	wantVerdict(t, body, reviewcheck.VerdictClean)
	if got := reviewInput(body, reviewcheck.InputPlan); !strings.HasPrefix(got, "OBSERVED ") || !strings.HasSuffix(got, "; no-suite: python; no-test: go:example.test/m/bare") {
		t.Fatalf("plan %q", got)
	}
}

// RVE-V1-002: --receipt says which default receipt of the head tree it leaves out. One that failed
// or cannot be read keeps the answer open; a newer one is only named; another tree's is not.
func TestRVEV1002LeftOutReceiptsAreNamed(t *testing.T) {
	root, base := reviewGoRepo(t, nil)
	passed := sessionRun(t, root, base)
	named := filepath.Join(t.TempDir(), "old.json")
	raw, err := sessiontest.Encode(passed)
	if err == nil {
		err = os.WriteFile(named, raw, 0o600)
	}
	if err != nil {
		t.Fatal(err)
	}
	completed, err := time.Parse(time.RFC3339, passed.CompletedAt)
	if err != nil {
		t.Fatal(err)
	}
	const shown = "GIT_DIR/corvint/test-run.json"
	for name, test := range map[string]struct {
		edit    func(*sessiontest.Receipt)
		raw     string
		verdict string
		want    string
	}{
		"the same run": {verdict: reviewcheck.VerdictClean},
		"a later pass": {edit: func(r *sessiontest.Receipt) { r.CompletedAt = completed.Add(time.Hour).Format(time.RFC3339) }, verdict: reviewcheck.VerdictClean, want: "NOT_COUNTED left-out-newer"},
		"a failed unit": {edit: func(r *sessiontest.Receipt) {
			r.Invocations[0].Exit, r.Invocations[0].Outcomes[0].Outcome, r.Result = 1, sessiontest.OutcomeFail, sessiontest.ResultFail
		}, verdict: reviewcheck.VerdictIncomplete, want: "NOT_OBSERVED left-out-failing"},
		"an own failure": {edit: func(r *sessiontest.Receipt) { r.Invocations[0].Exit = 1 }, verdict: reviewcheck.VerdictIncomplete, want: "NOT_OBSERVED left-out-failing"},
		"no outcome": {edit: func(r *sessiontest.Receipt) {
			r.Invocations[0].Exit, r.Invocations[0].Outcomes, r.Result = 1, []sessiontest.Outcome{}, sessiontest.ResultFail
		}, verdict: reviewcheck.VerdictIncomplete, want: "NOT_OBSERVED left-out-failing"},
		"no outcome in a passing result": {edit: func(r *sessiontest.Receipt) {
			r.Invocations[0].Exit, r.Invocations[0].Outcomes = 1, []sessiontest.Outcome{}
		}, verdict: reviewcheck.VerdictIncomplete, want: "NOT_OBSERVED left-out-failing"},
		"a failed run of an unknown adapter": {edit: func(r *sessiontest.Receipt) {
			r.Invocations[0].Exit, r.Invocations[0].AdapterManifest, r.Result = 1, "unknown/9", sessiontest.ResultFail
		}, verdict: reviewcheck.VerdictIncomplete, want: "NOT_OBSERVED left-out-failing"},
		"unreadable":       {raw: "{}\n", verdict: reviewcheck.VerdictIncomplete, want: "NOT_OBSERVED left-out-unreadable"},
		"a changed source": {edit: func(r *sessiontest.Receipt) { r.SourceDigest = "sha256:" + strings.Repeat("0", 64) }, verdict: reviewcheck.VerdictIncomplete, want: "NOT_OBSERVED left-out-unreadable"},
		"another tree": {edit: func(r *sessiontest.Receipt) {
			r.Source.Tree, r.Result = strings.Repeat("1", 40), sessiontest.ResultFail
			r.SourceDigest = mustDigest(r.Source)
		}, verdict: reviewcheck.VerdictClean},
	} {
		t.Run(name, func(t *testing.T) {
			left, err := sessiontest.ReadReceipt(named)
			if err != nil {
				t.Fatal(err)
			}
			if test.edit != nil {
				test.edit(&left)
			}
			saveReceipt(t, root, "test-run.json", left)
			if test.raw != "" {
				if err := os.WriteFile(filepath.Join(root, ".git", "corvint", "test-run.json"), []byte(test.raw), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			_, body, _ := review(t, root, base, "--receipt", named)
			wantVerdict(t, body, test.verdict)
			got := ""
			for _, input := range body.Inputs {
				if input.Kind == reviewcheck.InputReceipt && input.Path == shown {
					got = input.State + " " + input.Reason
				}
			}
			if got != test.want {
				t.Fatalf("left out %q, want %q", got, test.want)
			}
			// Naming the file itself leaves nothing out.
			if test.raw == "" {
				_, body, _ = review(t, root, base, "--receipt", named, "--receipt", filepath.Join(root, ".git", "corvint", "test-run.json"))
				for _, input := range body.Inputs {
					if strings.HasPrefix(input.Reason, "left-out") {
						t.Fatalf("a named receipt is called left out: %+v", input)
					}
				}
			}
		})
	}
}

// RVE-V1-006: evidence for one criterion is not evidence for another.
func TestRVEV1006EvidenceForOneCriterion(t *testing.T) {
	ticket := func(evidence string) string {
		return `{"acceptanceCriteria":["one","two","three"],"acceptanceRevision":"2","attachedEvidence":[{"acceptanceRevision":"2","evidence":[` + evidence + `]}],"ticketId":"ticket:demo:main:D-1"}`
	}
	root, base := reviewGoRepo(t, map[string]string{
		".taskman/tickets/D-1.json": ticket(`"Criterion 1: TestHelp passes"`),
		".taskman/tickets/D-2.json": strings.Replace(ticket(`"criterion 1 and 12 pass","criterion #3"`), "D-1", "D-2", 1),
	})
	sessionRun(t, root, base)
	for id, want := range map[string]string{"D-1": "2,3", "D-2": "2"} {
		_, body, _ := review(t, root, base, "--ticket", id)
		wantVerdict(t, body, reviewcheck.VerdictIncomplete)
		got := []string{}
		for _, finding := range body.Findings {
			got = append(got, strings.TrimPrefix(strings.Fields(finding.Subject)[2], "criterion"))
		}
		if strings.Join(got, ",") != want || reviewInput(body, reviewcheck.InputCriteria) != "NOT_OBSERVED evidence-not-per-criterion" {
			t.Fatalf("%s: criteria %q, want %q: %+v", id, got, want, body)
		}
	}
}

// RVE-V1-006: a linked worktree reads the ticket the main checkout's untracked store holds.
func TestRVEV1006TicketOfALinkedWorktree(t *testing.T) {
	root, base := reviewGoRepo(t, nil)
	shopWrite(t, root, map[string]string{".taskman/tickets/D-1.json": `{"acceptanceCriteria":["one"],"acceptanceRevision":"1","attachedEvidence":[],"ticketId":"ticket:demo:main:D-1"}`})
	linked := filepath.Join(t.TempDir(), "linked")
	shopGit(t, root, "worktree", "add", "-q", "--detach", linked)
	_, body, _ := review(t, linked, base, "--ticket", "D-1")
	if got := reviewInput(body, reviewcheck.InputCriteria); got != "NOT_OBSERVED no-criterion-evidence" || body.Totals.Findings[reviewcheck.FindingCriterion] != 1 {
		t.Fatalf("criteria %q: %s", got, findingsText(body))
	}
}

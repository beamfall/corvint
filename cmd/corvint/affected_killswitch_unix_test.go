// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/extevidence"
	"github.com/Beamfall/corvint/internal/linecov"
	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/typescript"
	"github.com/Beamfall/corvint/internal/testid"
	"github.com/Beamfall/corvint/internal/testrunner/killswitch"
)

// NMS-V1-008, GHA-V1-009: the grammar has one parser. No other product or
// tool source reads the variable by name or cuts a `full:` value; each names
// Env and calls this package.
func TestNMSV1008OneParserForEverySurface(t *testing.T) {
	parses := regexp.MustCompile(`"CORVINT_SELECTION"|(Cut|Has|Trim)Prefix\([^\n]*"full:"|Getenv\(killswitch\.Env\)`)
	root := filepath.Join("..", "..")
	var readers []string
	for _, tree := range []string{"cmd", "internal", "tools"} {
		err := filepath.WalkDir(filepath.Join(root, tree), func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if entry.Name() == "testdata" || entry.Name() == "node_modules" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			source, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if parses.Match(source) {
				relative, _ := filepath.Rel(root, path)
				readers = append(readers, filepath.ToSlash(relative))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if want := []string{"internal/testrunner/killswitch/killswitch.go"}; !slices.Equal(readers, want) {
		t.Fatalf("CORVINT_SELECTION is read or parsed in %v; want only %v", readers, want)
	}
}

// unknownSelectionValues are values outside the NMS-V1-008 grammar: typos,
// case, stray whitespace, an empty list item, an unknown runner and the
// reversed form.
var unknownSelectionValues = []string{
	"ful", "FULL", " ", " full", "full ", "full\n", "full:", "full: jest", "full:Jest", "full:jest,", "full:cypress", "go=full",
}

// refusesUnknownSelection runs args once per unknown value and requires exit
// 2, the typed code, the value named and nothing on stdout.
func refusesUnknownSelection(t *testing.T, entry string, args ...string) {
	t.Helper()
	for _, value := range unknownSelectionValues {
		t.Setenv(killswitch.Env, value)
		code, stdout, stderr := runCLI(t, args...)
		var refusal struct {
			Code  string `json:"code"`
			Error string `json:"error"`
		}
		line := strings.TrimSpace(stderr[strings.LastIndex(strings.TrimSpace(stderr), "\n")+1:])
		if err := json.Unmarshal([]byte(line), &refusal); err != nil {
			t.Fatalf("%s %q: stderr %s: %v", entry, value, stderr, err)
		}
		quoted, _ := json.Marshal(value)
		if code != 2 || stdout != "" || refusal.Code != killswitch.CodeUnknown || !strings.Contains(refusal.Error, killswitch.Env+"="+string(quoted)) {
			t.Fatalf("%s %q: exit %d stdout %s stderr %s", entry, value, code, stdout, stderr)
		}
	}
}

// selectionDocument runs args under value and decodes the stdout document.
func selectionDocument(t *testing.T, value string, args ...string) (map[string]any, string) {
	t.Helper()
	t.Setenv(killswitch.Env, value)
	code, stdout, stderr := runCLI(t, args...)
	var document map[string]any
	if code != 0 {
		t.Fatalf("%q %v: exit %d stderr %s", value, args, code, stderr)
	}
	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatalf("%q %v: %v\n%s", value, args, err, stdout)
	}
	return document, stderr
}

// unsetSelection removes the variable and restores it after the test.
func unsetSelection(t *testing.T) {
	t.Helper()
	t.Setenv(killswitch.Env, "")
	if err := os.Unsetenv(killswitch.Env); err != nil {
		t.Fatal(err)
	}
}

// NMS-V1-008, GHA-V1-009: every planning form of `corvint affected` refuses a
// value outside the grammar, before any plan is printed.
func TestNMSV1008AffectedRefusesUnknownKillSwitch(t *testing.T) {
	root, _ := jestFixtureRepository(t, true)
	base := jestFixtureChange(t, root)
	for name, form := range map[string][]string{
		"compact": nil, "full": {"--full"}, "summary": {"--summary"},
		"playwright": {"--playwright-config", "playwright.config.ts"},
	} {
		refusesUnknownSelection(t, "affected "+name, append([]string{"--root", root, "affected", "--base", base}, form...)...)
	}
	refusesUnknownSelection(t, "affected by-path", "--root", root, "affected", "--by-path", "--path", "src/a.js")
	refusesUnknownSelection(t, "affected jobs", "--root", root, "affected", "jobs", "--base", base)
	refusesUnknownSelection(t, "review", "--root", root, "review", "--base", base)
}

// NMS-V1-008: with the switch unset or empty `corvint affected` plans as
// before; `full` widens every form to the state its consumers run in full;
// each `full:<runner>` is accepted, recorded and named on stderr.
func TestNMSV1008AffectedAppliesTheKillSwitch(t *testing.T) {
	root := affectedFixtureRepository(t)
	affectedGit(t, root, "commit", "-q", "--allow-empty", "-m", "next")
	if err := os.WriteFile(filepath.Join(root, "docs-note.md"), []byte("# note\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	args := []string{"--root", root, "affected", "--base", "HEAD~1"}
	full := append(append([]string{}, args...), "--full")
	unsetSelection(t)
	code, unset, _ := runCLI(t, full...)
	if code != 0 || strings.Contains(unset, killswitch.Reason) {
		t.Fatalf("unset: exit %d %s", code, unset)
	}
	t.Setenv(killswitch.Env, "")
	if _, empty, _ := runCLI(t, full...); empty != unset {
		t.Fatalf("empty value differs from unset:\n%s\n%s", empty, unset)
	}
	document, stderr := selectionDocument(t, "full", full...)
	plan := document["plan"].(map[string]any)
	if plan["scope"] != "UNKNOWN" || !strings.Contains(selectionJSON(t, plan["unknown"]), `"reason":"kill-switch"`) ||
		!strings.Contains(selectionJSON(t, document["degradations"]), `"kill-switch"`) || !strings.Contains(stderr, "KILL-SWITCH") || !strings.Contains(stderr, "this plan selects every test") {
		t.Fatalf("full --full: plan %s stderr %s", selectionJSON(t, document), stderr)
	}
	compact, _ := selectionDocument(t, "full", args...)
	if verdict := selectionJSON(t, compact); !strings.Contains(verdict, `"scope":"full"`) || !strings.Contains(verdict, "kill-switch") {
		t.Fatalf("full compact: %s", verdict)
	}
	clean := affectedFixtureRepository(t) // --path refuses a dirty worktree
	for _, runner := range testid.Runners {
		document, stderr := selectionDocument(t, "full:"+runner, full...)
		details := selectionJSON(t, document["degradationDetails"])
		if !strings.Contains(details, "CORVINT_SELECTION=full:"+runner) || !strings.Contains(stderr, "KILL-SWITCH kill-switch: CORVINT_SELECTION=full:"+runner) {
			t.Fatalf("full:%s: details %s stderr %s", runner, details, stderr)
		}
		plan := document["plan"].(map[string]any)
		if plan["scope"] != "UNKNOWN" || !strings.Contains(selectionJSON(t, plan["unknown"]), `"reason":"kill-switch"`) || !strings.Contains(stderr, "run every test of "+runner) {
			t.Fatalf("full:%s: the plan is not widened: %s stderr %s", runner, selectionJSON(t, plan), stderr)
		}
		byPath, _ := selectionDocument(t, "full:"+runner, "--root", clean, "affected", "--by-path", "--path", "docs-note.md")
		entry := byPath["paths"].([]any)[0].(map[string]any)
		if entry["scope"] != "UNKNOWN" || !strings.Contains(selectionJSON(t, entry["unknown"]), `"reason":"kill-switch"`) {
			t.Fatalf("full:%s: --by-path is not widened: %s", runner, selectionJSON(t, byPath))
		}
	}
}

// NMS-V1-008: `full:go` makes the Go projection and its command name every
// package with tests; another runner's value leaves them narrowed.
func TestNMSV1008AffectedNamesEveryGoPackage(t *testing.T) {
	root, base, _ := sessionFixture(t, "pass")
	const narrowed, whole = "'example.test/m/a'", "'example.test/m/a' 'example.test/m/b'"
	for value, want := range map[string]struct {
		packages string
		operands string
	}{
		"":            {`["example.test/m/a"]`, narrowed},
		"full":        {`["example.test/m/a","example.test/m/b"]`, whole},
		"full:go":     {`["example.test/m/a","example.test/m/b"]`, whole},
		"full:jest":   {`["example.test/m/a"]`, narrowed},
		"full:vitest": {`["example.test/m/a"]`, narrowed},
	} {
		document, _ := selectionDocument(t, value, "--root", root, "affected", "--base", base, "--full")
		provider := document["provider"].(map[string]any)["go"].(map[string]any)
		if got := selectionJSON(t, provider["packages"]); got != want.packages || provider["state"] != providerStateRunnable {
			t.Errorf("%q: provider.go %s", value, selectionJSON(t, provider))
		}
		commands := []string{}
		for _, check := range document["advice"].(map[string]any)["checks"].([]any) {
			if command := check.(map[string]any)["command"].(string); strings.HasPrefix(command, adviceAdvisoryGoTest+" '") {
				commands = append(commands, command)
			}
		}
		if !slices.Equal(commands, []string{adviceAdvisoryGoTest + " " + want.operands}) {
			t.Errorf("%q: Go commands %q", value, commands)
		}
	}
}

// switchedReceipt is a planned receipt that narrows every runner a plan
// narrows beside its units.
func switchedReceipt() affectedReceipt {
	advisory := func(command, reason string) affectedCheck {
		return affectedCheck{Command: command, Kind: adviceKindAdvisory, Reason: reason, Source: adviceSourcePlan}
	}
	return affectedReceipt{
		Advice: affectedAdvice{
			Checks: []affectedCheck{
				{Command: "make gate", Kind: adviceKindMandatory, Source: adviceAgentsName},
				advisory("corvint test --base 'x' --dry-run", "focused"),
				advisory(adviceAdvisoryGoTest+" 'm/a'", "narrowed go"),
				advisory(adviceCompileGoTest+" 'm/c'", "compile"),
				advisory(adviceAdvisoryRSpec+" './spec/a_spec.rb'", "narrowed rspec"),
				advisory("PYTHONPATH='src' "+adviceAdvisoryPytest+" './tests/test_a.py'", "narrowed pytest"),
			},
			TestSelection: map[string]any{"state": extevidence.SelectionNarrow, "selected": []any{"e2e/a.spec.ts"}},
			Unknown:       []string{"other"},
		},
		LineSelection: &linecov.Selection{},
		Plan: affected.Plan{
			Scope: affected.ScopeBounded,
			E2E:   &affected.E2EPlan{Scope: affected.E2EScopeBounded, Selected: []affected.E2ESelection{{}}},
		},
		Provider: affectedProvider{Go: affectedGoProvider{Packages: []string{"m/a"}, State: providerStateRunnable, all: []string{"m/a", "m/b"}}},
	}
}

// NMS-V1-008: a value that names a runner drops every narrowing that
// runner's part of the plan carries, and no other runner's; the planned
// receipt itself is not edited.
func TestNMSV1008SwitchDropsEachRunnersNarrowing(t *testing.T) {
	const (
		goWhole     = adviceAdvisoryGoTest + " 'm/a' 'm/b'"
		pytestWhole = "PYTHONPATH='src' " + adviceAdvisoryPytest
	)
	for _, value := range append([]string{""}, testid.Runners...) {
		setting := "full"
		if value != "" {
			setting = "full:" + value
		}
		selectionSwitch, err := killswitch.Parse(setting)
		if err != nil {
			t.Fatal(err)
		}
		planned := switchedReceipt()
		got := applyAffectedSwitch(planned, selectionSwitch).(affectedReceipt)
		if !reflect.DeepEqual(planned, switchedReceipt()) {
			t.Fatalf("%s: the planned receipt was edited", setting)
		}
		whole := map[string]bool{
			testid.Go:         got.LineSelection == nil && slices.Equal(got.Provider.Go.Packages, []string{"m/a", "m/b"}) && got.Advice.Checks[2].Command == goWhole,
			testid.Playwright: got.Advice.TestSelection["state"] == extevidence.SelectionUnknown && got.Plan.E2E.Scope == affected.E2EScopeUnknown && strings.Contains(selectionJSON(t, got.Plan.E2E.Unknown), killswitch.Reason),
			testid.RSpec:      got.Advice.Checks[4].Command == adviceAdvisoryRSpec,
			testid.Pytest:     got.Advice.Checks[5].Command == pytestWhole,
		}
		untouched := map[string]bool{
			testid.Go:         got.LineSelection != nil && slices.Equal(got.Provider.Go.Packages, []string{"m/a"}) && got.Advice.Checks[2] == planned.Advice.Checks[2],
			testid.Playwright: got.Advice.TestSelection["state"] == extevidence.SelectionNarrow && got.Plan.E2E.Scope == affected.E2EScopeBounded,
			testid.RSpec:      got.Advice.Checks[4] == planned.Advice.Checks[4],
			testid.Pytest:     got.Advice.Checks[5] == planned.Advice.Checks[5],
		}
		for runner := range whole {
			if named := value == "" || value == runner; named && !whole[runner] || !named && !untouched[runner] {
				t.Errorf("%s: %s is whole %v, untouched %v: %s", setting, runner, whole[runner], untouched[runner], selectionJSON(t, got))
			}
		}
		if got.Plan.Scope != affected.ScopeUnknown || len(got.Advice.Checks) != len(planned.Advice.Checks) || got.Advice.Checks[3] != planned.Advice.Checks[3] {
			t.Errorf("%s: %s", setting, selectionJSON(t, got))
		}
	}
}

// NMS-V1-008: a plan that selected no Go package names all of them under the
// switch; one with no resolvable module, or with more than a bundle holds,
// keeps no list and says so.
func TestNMSV1008SwitchedGoProjectionStates(t *testing.T) {
	selectionSwitch, err := killswitch.Parse("full:go")
	if err != nil {
		t.Fatal(err)
	}
	const missing = "NO_ADVISORY_GO_COMMAND: provider.go.state is "
	many := make([]string, providerMaxPackagePatterns+1)
	for index := range many {
		many[index] = fmt.Sprintf("m/p%05d", index)
	}
	for name, test := range map[string]struct {
		provider affectedGoProvider
		state    string
		commands int
		unknown  []string
	}{
		"nothing selected": {affectedGoProvider{State: providerStateEmpty, all: []string{"m/a"}}, providerStateRunnable, 1, []string{}},
		"no Go test":       {affectedGoProvider{State: providerStateEmpty, noGoUnits: true}, providerStateEmpty, 0, []string{missing + providerStateEmpty}},
		"no module path":   {affectedGoProvider{State: providerStateModuleUnknown}, providerStateModuleUnknown, 0, []string{missing + providerStateModuleUnknown}},
		"over the bound":   {affectedGoProvider{State: providerStateEmpty, all: many}, providerStateBoundExceeded, 0, []string{missing + providerStateBoundExceeded}},
	} {
		test.provider.Packages = []string{}
		receipt := affectedReceipt{Provider: affectedProvider{Go: test.provider}, Advice: affectedAdvice{Checks: []affectedCheck{}, Unknown: []string{missing + test.provider.State}}}
		got := applyAffectedSwitch(receipt, selectionSwitch).(affectedReceipt)
		if got.Provider.Go.State != test.state || len(got.Advice.Checks) != test.commands || !slices.Equal(got.Advice.Unknown, test.unknown) || (test.commands == 0) != (len(got.Provider.Go.Packages) == 0) {
			t.Errorf("%s: %s", name, selectionJSON(t, got))
		}
	}
}

func selectionJSON(t *testing.T, value any) string {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// NMS-V1-008: a job declaration may hold tests of several runners, so any
// active switch turns every skipped CI job into one that runs.
func TestNMSV1008AffectedJobsRunUnderTheKillSwitch(t *testing.T) {
	root := materializationFixture(t)
	reuseFixtureWrite(t, root, map[string]string{
		"docs/a.md":                "# a\n",
		".github/workflows/ci.yml": "name: CI\n",
		".corvint/ci-job-inputs.json": `{"profile":"corvint-ci-job-inputs/0","jobs":[` +
			`{"workflow":".github/workflows/ci.yml","job":"go-interop","paths":["interop/m/"]}]}` + "\n",
	})
	base := reuseFixtureCommit(t, root, "base")
	reuseFixtureWrite(t, root, map[string]string{"docs/a.md": "# changed\n"})
	reuseFixtureCommit(t, root, "docs")
	args := []string{"--root", root, "affected", "jobs", "--base", base}
	for value, want := range map[string]string{"": `"decision":"SKIP"`, "full": `"decision":"RUN"`, "full:jest": `"decision":"RUN"`, "full:go": `"decision":"RUN"`} {
		document, _ := selectionDocument(t, value, args...)
		jobs := selectionJSON(t, document["jobs"])
		if !strings.Contains(jobs, want) || (value != "") != strings.Contains(jobs, `"reason":"kill-switch"`) {
			t.Fatalf("%q: jobs %s; want %s", value, jobs, want)
		}
	}
}

// NMS-V1-008: the review packet embeds the plan with the switch applied, and
// a path brief lists no plan while the switch is set or unknown.
func TestNMSV1008ReviewAndPathBriefFollowTheKillSwitch(t *testing.T) {
	root, base := guidanceFixture(t)
	guidanceWrite(t, root, "cmd/demo/main.go", "package main\n// Feature: greeting\nfunc main() { println() }\n")
	guidanceGit(t, root, "commit", "-qam", "change")
	review := []string{"--root", root, "review", "--base", base}
	off, _ := selectionDocument(t, "", review...)
	if strings.Contains(selectionJSON(t, off), killswitch.Reason) {
		t.Fatalf("off: %s", selectionJSON(t, off))
	}
	on, _ := selectionDocument(t, "full", review...)
	if got := selectionJSON(t, on); !strings.Contains(got, `"reason":"kill-switch"`) || !strings.Contains(got, `"scope":"UNKNOWN"`) {
		t.Fatalf("full: %s", got)
	}
	goOnly, _ := selectionDocument(t, "full:go", review...)
	if got := selectionJSON(t, goOnly); !strings.Contains(got, `"reason":"kill-switch"`) || !strings.Contains(got, `"scope":"UNKNOWN"`) {
		t.Fatalf("full:go: %s", got)
	}
	brief := []string{"--root", root, "context", "--path", "cmd/demo/main.go"}
	for value, want := range map[string]string{"": "", "full": killswitch.Reason, "full:jest": killswitch.Reason, "ful": killswitch.CodeUnknown, " full": killswitch.CodeUnknown, "FULL": killswitch.CodeUnknown} {
		t.Setenv(killswitch.Env, value)
		code, stdout, stderr := runCLI(t, brief...)
		if code != 0 || want == "" && strings.Contains(stdout, "kill-switch") || want != "" && !strings.Contains(stdout, want) {
			t.Fatalf("context --path %q: exit %d stdout %s stderr %s", value, code, stdout, stderr)
		}
	}
}

// NMS-V1-008: `corvint test` refuses a value outside the grammar before
// planning and starts no runner; unset and empty narrow as before; `full` and
// `full:jest` run Jest's full command.
func TestNMSV1008TestEntryPoint(t *testing.T) {
	root, log := jestFixtureRepository(t, true)
	base := jestFixtureChange(t, root)
	args := []string{"--root", root, "test", "--base", base}
	refusesUnknownSelection(t, "test", args...)
	refusesUnknownSelection(t, "test --dry-run", append(args, "--dry-run")...)
	if got := launched(t, log); got != "" {
		t.Fatalf("a refused value launched Jest:\n%s", got)
	}
	calls := map[string]string{}
	for _, value := range []string{"unset", "", "full", "full:jest", "full:go"} {
		unsetSelection(t)
		if value != "unset" {
			t.Setenv(killswitch.Env, value)
		}
		if err := os.Remove(log); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if code, _, stderr := runCLI(t, args...); code != 0 {
			t.Fatalf("%q: exit %d %s", value, code, stderr)
		}
		calls[value] = regexp.MustCompile(`--outputFile=\S+`).ReplaceAllString(launched(t, log), "--outputFile=REPORT")
	}
	if calls["unset"] == "jest \n" || calls[""] != calls["unset"] || calls["full:go"] != calls["unset"] || calls["full"] != "jest \n" || calls["full:jest"] != "jest \n" {
		t.Fatalf("Jest calls by value: %q", calls)
	}
}

// NMS-V1-008: `corvint watch`, which answers only narrowed Go selections,
// refuses a value outside the grammar and a value that names Go; unset, empty
// and other runners reach the next check.
func TestNMSV1008WatchEntryPoint(t *testing.T) {
	root, _ := jestFixtureRepository(t, true)
	args := []string{"--root", root, "watch", "--index", filepath.Join(t.TempDir(), "absent.idx"), "--once"}
	refusesUnknownSelection(t, "watch", args...)
	for value, refused := range map[string]bool{"": false, "full": true, "full:go": true, "full:jest": false, "full:jest,go": true} {
		t.Setenv(killswitch.Env, value)
		code, stdout, stderr := runCLI(t, args...)
		if code != 2 || stdout != "" || strings.Contains(stderr, killswitch.CodeActive) != refused || strings.Contains(stderr, killswitch.CodeUnknown) {
			t.Fatalf("%q: exit %d stdout %s stderr %s", value, code, stdout, stderr)
		}
	}
}

// NMS-V1-008, GHA-V1-009: the Playwright plan drops its own narrowing under
// `full` and `full:playwright`, and keeps it under another runner's switch.
func TestNMSV1008SwitchDropsThePlaywrightSelection(t *testing.T) {
	root := playwrightFreshnessFixture(t)
	base := strings.TrimSpace(affectedGit(t, root, "rev-parse", "HEAD"))
	writePlaywrightCLIFile(t, root, "src/page.ts", `export const page = "committed"`)
	affectedGit(t, root, "commit", "-qam", "edit page")
	args := []string{"--root", root, "affected", "--playwright-config", "playwright.config.ts", "--playwright-discovery", writePlaywrightDiscoveryFile(t, root), "--base", base}
	planUnder := func(value string) map[string]any {
		document, _ := selectionDocument(t, value, args...)
		return document["plan"].(map[string]any)
	}
	narrowed := planUnder("")
	if narrowed["scope"] == affected.ScopeUnknown || narrowed["fallback"] == typescript.PlaywrightFallbackFullSuite {
		t.Fatalf("the fixture is not narrowed: %v", narrowed)
	}
	if other := planUnder("full:go"); !reflect.DeepEqual(other, narrowed) {
		t.Errorf("full:go changed the Playwright plan: %v", other)
	}
	for _, value := range []string{"full", "full:playwright"} {
		plan := planUnder(value)
		unknown, _ := plan["unknown"].([]any)
		named := slices.ContainsFunc(unknown, func(raw any) bool {
			entry := raw.(map[string]any)
			return entry["axis"] == typescript.PlaywrightAxisSelection && entry["reason"] == killswitch.Reason && strings.Contains(entry["detail"].(string), value)
		})
		if plan["scope"] != affected.ScopeUnknown || plan["fallback"] != typescript.PlaywrightFallbackFullSuite || !named {
			t.Errorf("%s: scope %v, fallback %v, unknown %v", value, plan["scope"], plan["fallback"], unknown)
		}
	}
}

// SPDX-License-Identifier: Apache-2.0

package ciplan

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/gokernel"
	"github.com/Beamfall/corvint/internal/sessiontest"
	"github.com/Beamfall/corvint/internal/testrunner/contract"
)

func fixtureManifest(t *testing.T, scope string, shards int, units ...sessiontest.Unit) sessiontest.Manifest {
	t.Helper()
	source := sessiontest.SourceIdentity{Head: strings.Repeat("b", 40)}
	digest, err := sessiontest.Digest(source)
	if err != nil {
		t.Fatal(err)
	}
	return sessiontest.Manifest{
		Base: strings.Repeat("a", 40), Profile: sessiontest.ManifestProfile, Reason: "narrowed by the plan",
		RunnerProfile: sessiontest.ProfileLocal, Scope: scope, ShardCount: shards, Source: source, SourceDigest: digest, Units: units,
	}
}

func goUnit(name string, shard int) sessiontest.Unit {
	return sessiontest.Unit{Adapter: sessiontest.AdapterGo, Shard: shard, Slice: sessiontest.SliceWhole, Unit: "go:" + name}
}

func vitestUnit(file string) sessiontest.Unit {
	return sessiontest.Unit{Adapter: sessiontest.AdapterContract, Slice: sessiontest.SliceWhole, Unit: "vitest:" + file}
}

var vitestInstance = []contract.Instance{{Runner: "vitest", Root: "."}}

func fixturePlan(t *testing.T, m sessiontest.Manifest) Plan {
	t.Helper()
	runners, err := Split(m, vitestInstance)
	if err != nil {
		t.Fatal(err)
	}
	return Plan{
		Base: m.Base, Checks: []string{}, Consumers: []sessiontest.LanguageCommand{}, Full: m.Scope == sessiontest.ScopeFull,
		Head: m.Source.Head, Matrix: MatrixOf(runners), Reason: m.Reason, ReasonCodes: []string{}, Reasons: []Reason{},
		Runners: runners, SourceDigest: m.SourceDigest, Version: "corvint test (build test)",
	}
}

func encodedPlan(t *testing.T, plan Plan) ([]byte, string) {
	t.Helper()
	raw, digest, err := Encode(plan)
	if err != nil {
		t.Fatal(err)
	}
	return raw, digest
}

func refusalCode(t *testing.T, err error) string {
	t.Helper()
	var typed *gokernel.Error
	if !errors.As(err, &typed) {
		t.Fatalf("error %v is not typed", err)
	}
	return typed.Code
}

func narrowedPlan(t *testing.T) Plan {
	t.Helper()
	return fixturePlan(t, fixtureManifest(t, sessiontest.ScopeNarrowed, 3,
		goUnit("m/a", 0), goUnit("m/b", 1), goUnit("m/c", 2), vitestUnit("web/a.test.ts")))
}

// GHA-V1-018: a document written by this binary decodes to the same plan.
func TestGHAV1018RoundTrip(t *testing.T) {
	plan := narrowedPlan(t)
	raw, digest := encodedPlan(t, plan)
	decoded, err := Decode("plan.json", raw, digest)
	if err != nil {
		t.Fatal(err)
	}
	if again, second := encodedPlan(t, decoded); second != digest || !slices.Equal(again, raw) {
		t.Fatalf("the decoded plan encodes to digest %s, want %s", second, digest)
	}
}

// GHA-V1-018: a later profile is refused by its name, whatever else changed
// in it, and an unknown member is refused at every depth.
func TestGHAV1018UnknownVersionOrMemberIsRefused(t *testing.T) {
	raw, digest := encodedPlan(t, narrowedPlan(t))
	for name, edited := range map[string]string{
		"later profile":            strings.Replace(string(raw), Profile, "corvint-ci-plan/1", 1),
		"later profile and member": strings.Replace(strings.Replace(string(raw), Profile, "corvint-ci-plan/1", 1), `{"plan":`, `{"extra":1,"plan":`, 1),
		"no profile":               strings.Replace(string(raw), `"profile":"`+Profile+`"`, `"profile":""`, 1),
		"document member":          strings.Replace(string(raw), `{"plan":`, `{"extra":1,"plan":`, 1),
		"plan member":              strings.Replace(string(raw), `"killSwitch":`, `"extra":1,"killSwitch":`, 1),
		"unit member":              strings.Replace(string(raw), `"unit":"go:m/a"`, `"unit":"go:m/a","weight":1`, 1),
	} {
		if edited == string(raw) {
			t.Fatalf("%s: the edit changed nothing", name)
		}
		_, err := Decode("plan.json", []byte(edited), digest)
		if code := refusalCode(t, err); code != CodeUnsupported {
			t.Errorf("%s: code %s, want %s", name, code, CodeUnsupported)
		}
		if strings.HasPrefix(name, "later") && !strings.Contains(err.Error(), "corvint-ci-plan/1") {
			t.Errorf("%s: the refusal does not name the profile: %v", name, err)
		}
	}
}

// GHA-V1-005: a plan that is not the published one is refused, whether its
// content, its stated digest or the published digest is the odd one out.
func TestGHAV1005DigestMismatchIsRefused(t *testing.T) {
	raw, digest := encodedPlan(t, narrowedPlan(t))
	other := "sha256:" + strings.Repeat("0", 64)
	for name, test := range map[string]struct{ raw, published string }{
		"edited selection": {strings.Replace(string(raw), `"unit":"go:m/a"`, `"unit":"go:m/z"`, 1), digest},
		"edited digest":    {strings.Replace(string(raw), `"planDigest":"`+digest, `"planDigest":"`+other, 1), digest},
		"other published":  {string(raw), other},
		"none published":   {string(raw), ""},
	} {
		_, err := Decode("plan.json", []byte(test.raw), test.published)
		if code := refusalCode(t, err); code != CodeDigestMismatch {
			t.Errorf("%s: code %s, want %s", name, code, CodeDigestMismatch)
		}
	}
}

// GHA-V1-018: bytes that are not one canonical document are refused.
func TestGHAV1018DamagedDocumentIsRefused(t *testing.T) {
	raw, digest := encodedPlan(t, narrowedPlan(t))
	for name, damaged := range map[string]string{
		"empty": "", "not JSON": "plan", "truncated": string(raw[:len(raw)/2]), "trailing data": string(raw) + "{}\n",
		"other spacing": " " + string(raw), "repeated member": strings.Replace(string(raw), `"profile":`, `"profile":"x","profile":`, 1),
	} {
		_, err := Decode("plan.json", []byte(damaged), digest)
		if code := refusalCode(t, err); code != CodeInvalid && code != CodeUnsupported {
			t.Errorf("%s: code %s", name, code)
		}
	}
}

// GHA-V1-018: a plan whose parts disagree is never written, so no job can
// read a matrix that is not its manifests' shards.
func TestGHAV1018ContradictoryPlanIsRefused(t *testing.T) {
	for name, edit := range map[string]func(*Plan){
		"matrix misses a shard":  func(p *Plan) { p.Matrix.Include = p.Matrix.Include[1:] },
		"manifest digest":        func(p *Plan) { p.Runners[0].ManifestDigest = "sha256:0" },
		"another head":           func(p *Plan) { p.Head = strings.Repeat("c", 40) },
		"another tree":           func(p *Plan) { p.SourceDigest = "sha256:0" },
		"a runner twice":         func(p *Plan) { p.Runners = append(p.Runners, p.Runners[1]); p.Matrix = MatrixOf(p.Runners) },
		"a shard with no unit":   func(p *Plan) { redigest(t, p, func(m *sessiontest.Manifest) { m.ShardCount = 4 }) },
		"a unit outside a shard": func(p *Plan) { redigest(t, p, func(m *sessiontest.Manifest) { m.ShardCount = 2 }) },
	} {
		plan := narrowedPlan(t)
		edit(&plan)
		if _, _, err := Encode(plan); err == nil {
			t.Errorf("%s: the plan was written", name)
		}
	}
}

func redigest(t *testing.T, p *Plan, edit func(*sessiontest.Manifest)) {
	t.Helper()
	edit(&p.Runners[0].Manifest)
	digest, err := sessiontest.Digest(p.Runners[0].Manifest)
	if err != nil {
		t.Fatal(err)
	}
	p.Runners[0].ManifestDigest = digest
	p.Matrix = MatrixOf(p.Runners)
}

// GHA-V1-005: Go on three shards and one Vitest file make four jobs, and
// together they hold exactly the selected units.
func TestGHAV1005FourJobsHoldExactlyTheSelection(t *testing.T) {
	plan := narrowedPlan(t)
	want := []Entry{{"go", "0/3"}, {"go", "1/3"}, {"go", "2/3"}, {"vitest", "0/1"}}
	if !slices.Equal(plan.Matrix.Include, want) {
		t.Fatalf("matrix %v, want %v", plan.Matrix.Include, want)
	}
	units := []string{}
	for _, runner := range plan.Runners {
		if runner.Full {
			t.Errorf("%s is full in a narrowed plan", runner.Runner)
		}
		for _, unit := range runner.Manifest.Units {
			units = append(units, unit.Unit)
		}
	}
	slices.Sort(units)
	if want := []string{"go:m/a", "go:m/b", "go:m/c", "vitest:web/a.test.ts"}; !slices.Equal(units, want) {
		t.Fatalf("units %v, want %v", units, want)
	}
	encoded, err := json.Marshal(plan.Matrix)
	if err != nil || !strings.HasPrefix(string(encoded), `{"include":[{"runner":"go","shard":"0/3"}`) {
		t.Fatalf("matrix JSON %s: %v", encoded, err)
	}
}

// GHA-V1-005: the shards one runner leaves empty are not jobs.
func TestGHAV1005ShardsAreRenumberedPerRunner(t *testing.T) {
	web := vitestUnit("web/a.test.ts")
	web.Shard = 2
	plan := fixturePlan(t, fixtureManifest(t, sessiontest.ScopeNarrowed, 4, goUnit("m/a", 1), goUnit("m/b", 3), web))
	want := []Entry{{"go", "0/2"}, {"go", "1/2"}, {"vitest", "0/1"}}
	if !slices.Equal(plan.Matrix.Include, want) {
		t.Fatalf("matrix %v, want %v", plan.Matrix.Include, want)
	}
	encodedPlan(t, plan)
}

// GHA-V1-018: every kind of unit names one runner, and a language command
// names a runner only when the language has exactly one.
func TestGHAV1018RunnerOfEachUnit(t *testing.T) {
	both := []contract.Instance{{Runner: "vitest", Root: "."}, {Runner: "jest", Root: "legacy"}}
	for _, test := range []struct {
		unit, want string
		instances  []contract.Instance
	}{
		{"go:example.test/m/a", "go", nil},
		{"go-module:tools/x", "go", nil},
		{"declared:go", "go", nil},
		{"vitest:web/a.test.ts", "vitest", vitestInstance},
		{"declared:vitest@web", "vitest", vitestInstance},
		{"typescript:playwright:e2e/a.spec.ts", "playwright", nil},
		{"declared:typescript", "vitest", vitestInstance},
		{"declared:typescript", "typescript", both},
		{"declared:typescript", "typescript", nil},
		{"declared:rust", "rust", nil},
		{"declared:declared-consumer:docs", "declared-consumer:docs", nil},
	} {
		if got := Runner(sessiontest.Unit{Unit: test.unit}, test.instances); got != test.want {
			t.Errorf("%s: runner %q, want %q", test.unit, got, test.want)
		}
	}
}

// GHA-V1-018: a runner whose declared command runs is full, with the reason.
func TestGHAV1018DeclaredCommandIsFull(t *testing.T) {
	plan := fixturePlan(t, fixtureManifest(t, sessiontest.ScopeNarrowed, 1, goUnit("m/a", 0),
		sessiontest.Unit{Adapter: sessiontest.AdapterDeclared, Reason: "inventory-stale: the lockfile moved", Slice: sessiontest.SliceWhole, Unit: "declared:vitest@."}))
	web, ok := plan.Find("vitest")
	if !ok || !web.Full || web.Reason != "inventory-stale: the lockfile moved" {
		t.Fatalf("vitest plan %+v", web)
	}
	if run, _ := plan.Find("go"); run.Full {
		t.Fatal("go is full")
	}
}

// GHA-V1-011: with no recorded durations and no archive digest the summary
// says so, and it carries the totals, the reasons and the kill switch.
func TestGHAV1011SummaryStatesWhatIsNotObserved(t *testing.T) {
	plan := narrowedPlan(t)
	total := 40
	plan.Runners[0].Total = &total
	plan.Reasons = []Reason{{Code: "unowned-dirty-path", Text: "config.yaml has no owner | runs `all`"}}
	summary := Summary(plan, "", SummaryBytes)
	for _, want := range []string{
		"- Time saved: NOT_OBSERVED\n", "archive digest NOT\\_OBSERVED\n", "- Kill switch: off\n",
		"| go | 3 | 40 | narrowed | 3 |", "| vitest | 1 | NOT_OBSERVED | narrowed | 1 |",
		"- unowned-dirty-path: config.yaml has no owner \\| runs \\`all\\`\n", "corvint test (build test)",
		"\nTotals: 2 runners, 4 selected units, 4 jobs, 1 reasons.\n",
	} {
		if !strings.Contains(summary, want) {
			t.Errorf("the summary lacks %q:\n%s", want, summary)
		}
	}
	saved := int64(90500)
	plan.EstimatedSavedMilliseconds = &saved
	plan.KillSwitch = "selection-kill-switch: CORVINT_SELECTION=full:go"
	summary = Summary(plan, "sha256:abc", SummaryBytes)
	for _, want := range []string{"- Time saved: 90.5 s (estimate", "archive digest sha256:abc\n", "- Kill switch: active, "} {
		if !strings.Contains(summary, want) {
			t.Errorf("the summary lacks %q:\n%s", want, summary)
		}
	}
}

// GHA-V1-011: a long summary stays within its bound, says it is truncated
// and keeps the totals.
func TestGHAV1011SummaryIsBounded(t *testing.T) {
	plan := narrowedPlan(t)
	for i := range 5000 {
		plan.Reasons = append(plan.Reasons, Reason{Code: "whole", Text: strings.Repeat("|", i%900)})
		plan.Checks = append(plan.Checks, strings.Repeat("check ", 200))
	}
	summary := Summary(plan, "", SummaryBytes)
	if len(summary) > SummaryBytes {
		t.Fatalf("the summary is %d bytes, over %d", len(summary), SummaryBytes)
	}
	if !strings.Contains(summary, "(truncated: ") || !strings.HasSuffix(summary, "\nTotals: 2 runners, 4 selected units, 4 jobs, 5000 reasons.\n") {
		t.Fatalf("the summary has no marker or totals: %s", summary[len(summary)-300:])
	}
}

func fullReceipts(t *testing.T, plan Plan, failed ...string) []sessiontest.Receipt {
	t.Helper()
	receipts := []sessiontest.Receipt{}
	for _, runner := range plan.Runners {
		for shard := range runner.Manifest.ShardCount {
			receipt := sessiontest.NewReceipt(runner.Manifest, runner.ManifestDigest, shard, "corvint test")
			invocation := sessiontest.Invocation{Adapter: sessiontest.AdapterGo, AdapterManifest: sessiontest.AdapterManifestProfile}
			for _, unit := range runner.Manifest.Units {
				if unit.Shard != shard {
					continue
				}
				outcome := sessiontest.Outcome{Outcome: sessiontest.OutcomePass, Slice: unit.Slice, Unit: unit.Unit}
				if slices.Contains(failed, unit.Unit) {
					outcome.Outcome = sessiontest.OutcomeFail
				}
				invocation.Outcomes = append(invocation.Outcomes, outcome)
			}
			receipt.Invocations = append(receipt.Invocations, invocation)
			receipts = append(receipts, sessiontest.Finish(receipt, runner.Manifest))
		}
	}
	return receipts
}

func shadowPlans(t *testing.T) (Plan, Plan) {
	t.Helper()
	full := fixtureManifest(t, sessiontest.ScopeFull, 1, goUnit("m/a", 0), goUnit("m/b", 0), goUnit("m/c", 0), goUnit("m/d", 0), vitestUnit("web/a.test.ts"))
	full.Reason = "selection-kill-switch: CORVINT_SELECTION=full"
	return narrowedPlan(t), fixturePlan(t, full)
}

// GHA-V1-020: a failure of the full run that the plan left out is a
// would-be miss with the plan's reason; a failure it selected is not.
func TestGHAV1020WouldBeMissIsReported(t *testing.T) {
	plan, full := shadowPlans(t)
	report, err := Shadow(plan, full, fullReceipts(t, full, "go:m/a", "go:m/d"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if report.State != ShadowComplete || report.Selected != 4 || report.Full != 5 || len(report.Undetermined) != 0 {
		t.Fatalf("report %+v", report)
	}
	if len(report.Misses) != 1 || report.Misses[0].Unit != "go:m/d" || !strings.Contains(report.Misses[0].Reason, plan.Reason) {
		t.Fatalf("misses %+v", report.Misses)
	}
	section := report.Section(SummaryBytes)
	if !strings.Contains(section, "- Would-be misses: 1\n") || !strings.Contains(section, "go:m/d") {
		t.Fatalf("section:\n%s", section)
	}
}

// GHA-V1-020: a runner the plan leaves out entirely misses its failures.
func TestGHAV1020UnselectedRunnerFailureIsAMiss(t *testing.T) {
	_, full := shadowPlans(t)
	plan := fixturePlan(t, fixtureManifest(t, sessiontest.ScopeNarrowed, 1, goUnit("m/a", 0)))
	report, err := Shadow(plan, full, fullReceipts(t, full, "vitest:web/a.test.ts"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Misses) != 1 || report.Misses[0].Runner != "vitest" {
		t.Fatalf("report %+v", report)
	}
}

// GHA-V1-020: a failure at a coarser grain than the selection is neither a
// hit nor a miss, and is stated.
func TestGHAV1020CoarseFailureIsUndetermined(t *testing.T) {
	declared := func(unit string) sessiontest.Unit {
		return sessiontest.Unit{Adapter: sessiontest.AdapterDeclared, Slice: sessiontest.SliceWhole, Unit: unit}
	}
	sliced := goUnit("m/a", 0)
	sliced.Slice, sliced.Pattern = sessiontest.SliceSelected, "^TestA$"
	plan := fixturePlan(t, fixtureManifest(t, sessiontest.ScopeNarrowed, 1, sliced, vitestUnit("web/a.test.ts")))
	full := fixtureManifest(t, sessiontest.ScopeFull, 1, goUnit("m/a", 0), declared("declared:vitest@."), declared("declared:rust"))
	runners, err := Split(full, append(slices.Clone(vitestInstance), contract.Instance{Runner: "jest", Root: "x"}))
	if err != nil {
		t.Fatal(err)
	}
	fullPlan := fixturePlan(t, full)
	fullPlan.Runners, fullPlan.Matrix = runners, MatrixOf(runners)
	report, err := Shadow(plan, fullPlan, fullReceipts(t, fullPlan, "go:m/a", "declared:vitest@.", "declared:rust"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Undetermined) != 2 || len(report.Misses) != 1 || report.Misses[0].Unit != "declared:rust" {
		t.Fatalf("report %+v", report)
	}
}

// GHA-V1-020: a full run that did not leave every receipt never reads as a
// run without a miss.
func TestGHAV1020PartialFullRunIsIncomplete(t *testing.T) {
	plan, full := shadowPlans(t)
	receipts := fullReceipts(t, full)
	foreign := receipts[0]
	foreign.ManifestDigest = "sha256:" + strings.Repeat("0", 64)
	for name, test := range map[string]struct {
		receipts   []sessiontest.Receipt
		unreadable []string
	}{
		"no receipt":           {nil, nil},
		"a runner missing":     {receipts[:1], nil},
		"a foreign receipt":    {append(slices.Clone(receipts), foreign), nil},
		"an unreadable one":    {receipts, []string{"the receipt x is not usable"}},
		"a receipt not listed": {[]sessiontest.Receipt{foreign, receipts[1]}, nil},
	} {
		report, err := Shadow(plan, full, test.receipts, test.unreadable)
		if err != nil {
			t.Fatal(err)
		}
		if report.State != ShadowIncomplete || len(report.Incomplete) == 0 || !strings.Contains(report.Section(SummaryBytes), "State: INCOMPLETE") {
			t.Errorf("%s: report %+v", name, report)
		}
	}
	if report, err := Shadow(plan, full, receipts, nil); err != nil || report.State != ShadowComplete || len(report.Misses) != 0 {
		t.Errorf("a complete passing run: report %+v, %v", report, err)
	}
}

// GHA-V1-020: a full run that failed without naming a failing test is an
// undetermined failure and an INCOMPLETE report, never a complete one with
// nothing to say. A runner the plan runs in full hides no miss.
func TestGHAV1020FailureWithoutAFailingTestIsUndetermined(t *testing.T) {
	plan, full := shadowPlans(t)
	exited := func(failed ...string) []sessiontest.Receipt {
		receipts := fullReceipts(t, full, failed...)
		receipts[0].Invocations[0].Exit = 1
		receipts[0] = sessiontest.Finish(receipts[0], full.Runners[0].Manifest)
		return receipts
	}
	resultOnly := fullReceipts(t, full)
	resultOnly[0].Result = sessiontest.ResultFail
	for name, receipts := range map[string][]sessiontest.Receipt{"nonzero exit": exited(), "result FAIL": resultOnly} {
		report, err := Shadow(plan, full, receipts, nil)
		if err != nil {
			t.Fatal(err)
		}
		if report.State != ShadowIncomplete || len(report.Incomplete) != 1 || !strings.HasPrefix(report.Incomplete[0], "go: ") || len(report.Misses) != 0 || len(report.Undetermined) != 1 || report.Undetermined[0].Runner != "go" || report.Undetermined[0].Outcome != sessiontest.OutcomeFail {
			t.Errorf("%s: report %+v", name, report)
			continue
		}
		if section := report.Section(SummaryBytes); !strings.Contains(section, "- Undetermined failures: 1\n") || !strings.Contains(section, "- Undetermined: a go run (FAIL). ") {
			t.Errorf("%s: section:\n%s", name, section)
		}
	}
	if report, err := Shadow(plan, full, exited("go:m/a"), nil); err != nil || report.State != ShadowComplete || len(report.Undetermined) != 0 || len(report.Misses) != 0 {
		t.Errorf("a named selected failure: report %+v, %v", report, err)
	}
	if report, err := Shadow(full, full, exited(), nil); err != nil || report.State != ShadowComplete || len(report.Undetermined) != 0 || len(report.Misses) != 0 {
		t.Errorf("a full plan: report %+v, %v", report, err)
	}
}

// GHA-V1-020: a shard that names its failure does not hide another shard that
// failed without naming one, and both keep their count.
func TestGHAV1020NamedFailureDoesNotHideAnUnnamedOne(t *testing.T) {
	plan := narrowedPlan(t)
	full := fixturePlan(t, fixtureManifest(t, sessiontest.ScopeFull, 3, goUnit("m/a", 0), goUnit("m/b", 1), goUnit("m/c", 2), vitestUnit("web/a.test.ts")))
	manifest := full.Runners[0].Manifest
	receipts := fullReceipts(t, full, "go:m/a")
	failed := 0
	for i, receipt := range receipts {
		if receipt.ManifestDigest != full.Runners[0].ManifestDigest {
			continue
		}
		receipts[i].Invocations[0].Exit = 1
		receipts[i] = sessiontest.Finish(receipts[i], manifest)
		failed++
	}
	if failed != 3 {
		t.Fatalf("%d go shards, want 3", failed)
	}
	report, err := Shadow(plan, full, receipts, nil)
	if err != nil {
		t.Fatal(err)
	}
	if report.State != ShadowIncomplete || len(report.Undetermined) != 1 || report.Undetermined[0].Runner != "go" || !strings.Contains(report.Undetermined[0].Reason, "failed 2 times") {
		t.Fatalf("report %+v", report)
	}
	if section := report.Section(SummaryBytes); !strings.Contains(section, "State: INCOMPLETE") || !strings.Contains(section, "- Undetermined failures: 1\n") {
		t.Errorf("section:\n%s", section)
	}
}

// GHA-V1-011, GHA-V1-020: repository text in a summary cannot become a link,
// a mention or an issue reference, and cannot reorder the line.
func TestGHAV1011CellIsInert(t *testing.T) {
	for text, want := range map[string]string{
		"see https://a.example/x":   "see https:<!-- -->//a.example/x",
		"WWW.a.example www.b":       "WWW<!-- -->.a.example www<!-- -->.b",
		"@someone a@b.example x@.":  "@<!-- -->someone a@<!-- -->b.example x@.",
		"fixes #12 # x":             "fixes \\#<!-- -->12 \\# x",
		"a\u202eb\u200bc\x1b[1m":    "a(U+202E)b(U+200B)c(U+001B)\\[1m",
		"sha256:abc a|`b`\n<i>":     "sha256:abc a\\|\\`b\\` \\<i\\>",
		"CORVINT_SELECTION=full:go": "CORVINT\\_SELECTION=full:go",
	} {
		if got := cell(text); got != want {
			t.Errorf("cell(%q) = %q, want %q", text, got, want)
		}
	}
}

// GHA-V1-020: only a full plan of the same tree can be compared with.
func TestGHAV1020OtherPlansAreRefused(t *testing.T) {
	plan, full := shadowPlans(t)
	otherHead, otherTree := full, full
	otherHead.Head = strings.Repeat("c", 40)
	otherTree.SourceDigest = "sha256:0"
	for name, against := range map[string]Plan{"a narrowed plan": plan, "another head": otherHead, "another tree": otherTree} {
		if _, err := Shadow(plan, against, nil, nil); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

// SPDX-License-Identifier: Apache-2.0
package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	gateProfile    = "proof-repositories-held-out-gate/1"
	runProfile     = "proof-repositories-held-out-run/1"
	verdictProfile = "proof-repositories-held-out-verdict/1"
	e2ePlanProfile = "proof-repositories-held-out-e2e-plan/1"

	unnarrowed = "held-out-unnarrowed"

	outcomeCounted = "counted" // narrowed plan with a confirmed kill
	outcomeRefused = "refused" // Corvint refused to narrow
	outcomeNoKill  = "no-kill" // survived or did not build, replaced by the over-sample
	outcomeError   = "error"   // failed measurement

	statusPass  = "PASS"
	statusBlock = "BLOCK"

	countedFaults       = 100
	maxMisses           = 3
	maxExcludedPercent  = 5
	maxRefusedPercent   = 25
	firstCandidateIndex = 4
	firstHeldOutIndex   = 6
)

var (
	candidateTag = regexp.MustCompile(`^v1\.0\.0-rc\.([1-9][0-9]*)$`)
	// flowDeclarations are the files that would let flows narrow a run.
	flowDeclarations = []string{".corvint/flows.json", ".corvint/e2e-flows.json"}
)

// candidateNumber is N of a v1.0.0-rc.N tag from firstCandidateTag on, else 0.
func candidateNumber(tag string) int {
	if m := candidateTag.FindStringSubmatch(tag); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil && n >= firstCandidateIndex {
			return n
		}
	}
	return 0
}

// checkHeldOutTag accepts the narrowing candidate (RCF-V1-002) and every later
// candidate. The draw is still seeded by firstCandidateTag. If a blocker rebuild
// took rc.6, the narrowing candidate has a later number and firstHeldOutIndex
// must follow it: a tag name does not say what the candidate was cut for.
func checkHeldOutTag(tag string) error {
	if candidateNumber(tag) >= firstHeldOutIndex {
		return nil
	}
	return refuse("held-out-before-rc", "%q is not a candidate tag from v1.0.0-rc.%d on", tag, firstHeldOutIndex)
}

type gateRequest struct {
	Repo, Remote, Tag, List, Pools, Rule, Family, Checkout, Box, OS string
}

type gateRecord struct {
	Profile    string `json:"profile"`
	Family     string `json:"family"`
	Slug       string `json:"slug"`
	Runner     string `json:"runner"`
	SHA        string `json:"sha"`
	Tag        string `json:"tag"`
	TagCommit  string `json:"tagCommit"`
	ListSHA256 string `json:"listSha256"`
	// Box is the operator's statement of where the run happens; the tool
	// checks the operating system and cannot prove the machine.
	Box string `json:"box"`
	OS  string `json:"os"`
}

// heldoutGate allows one held-out run or refuses it (PRR-V1-007, 009). It
// runs nothing itself.
func heldoutGate(ctx context.Context, q gateRequest) (gateRecord, error) {
	rec := gateRecord{Profile: gateProfile, Family: q.Family, Tag: q.Tag, Box: q.Box, OS: q.OS}
	if q.OS != "linux" && q.OS != "darwin" {
		return rec, refuse("held-out-wrong-host", "%s; held-out runs use Linux or macOS", q.OS)
	}
	if q.Box == "" {
		return rec, refuse("held-out-wrong-host", "no benchmark box is named")
	}
	if err := checkHeldOutTag(q.Tag); err != nil {
		return rec, err
	}
	var l drawnList
	body, err := readHashed(q.List, "held-out-list-unhashed", "held-out-list-changed", &l)
	if err != nil {
		return rec, err
	}
	if err := requireFields(q.List, body, &l); err != nil {
		return rec, err
	}
	rec.ListSHA256 = sha(body)
	if l.Profile != listProfile {
		return rec, refuse("held-out-list-changed", "profile %q", l.Profile)
	}
	if l.Fixture {
		return rec, refuse("fixture-evidence", "%s is a fixture list", q.List)
	}
	if rec.TagCommit, err = tagCommit(ctx, q.Repo, q.Remote, q.Tag); err != nil {
		var r *refusal
		if errors.As(err, &r) {
			return rec, refuse("held-out-before-rc", "%s", r.Detail)
		}
		return rec, err
	}
	var pinErr *refusal
	if err := errors.Join(checkHead(ctx, q.Repo, rec.TagCommit), checkUnmodified(ctx, q.Repo)); errors.As(err, &pinErr) {
		return rec, refuse("candidate-not-checked-out", "%s", pinErr.Detail)
	} else if err != nil {
		return rec, err
	}
	r, hashed, err := loadRule(ctx, q.Rule)
	if err != nil {
		return rec, err
	}
	if !hashed {
		return rec, refuse("rule-unhashed", "the rule must be hashed before a held-out run")
	}
	if err := proveList(ctx, drawRequest{Repo: q.Repo, Remote: q.Remote, Pools: q.Pools}, l, r); err != nil {
		return rec, err
	}
	i := slices.IndexFunc(l.Families, func(e listEntry) bool { return e.Family == q.Family })
	if i < 0 {
		return rec, refuse("held-out-not-drawn", "no %q family in %s", q.Family, q.List)
	}
	e := l.Families[i]
	if e.Status != statusUsable {
		return rec, refuse("held-out-unusable", "%s is %s: failed check %s", e.Slug, e.Status, e.FailedCheck)
	}
	rec.Slug, rec.Runner, rec.SHA = e.Slug, e.Runner, e.SHA
	for _, name := range flowDeclarations {
		if _, err := os.Lstat(filepath.Join(q.Checkout, filepath.FromSlash(name))); !errors.Is(err, os.ErrNotExist) {
			return rec, refuse("held-out-flows-present", "%s must not exist in a held-out checkout", name)
		}
	}
	return rec, errors.Join(checkHead(ctx, q.Checkout, e.SHA), checkUnmodified(ctx, q.Checkout))
}

type e2eSelection struct {
	Test     string `json:"test"`
	Selected bool   `json:"selected"`
	Reason   string `json:"reason"`
}

type e2ePlan struct {
	Profile string         `json:"profile"`
	Tests   []e2eSelection `json:"tests"`
}

// planE2E selects every E2E test of a held-out repository. An empty inventory
// is refused, since it would read as "nothing to run".
func planE2E(inventory string) (e2ePlan, error) {
	p := e2ePlan{Profile: e2ePlanProfile}
	var tests []string
	for line := range strings.Lines(inventory) {
		if id := strings.TrimSpace(line); id != "" {
			tests = append(tests, id)
		}
	}
	slices.Sort(tests)
	for _, id := range slices.Compact(tests) {
		p.Tests = append(p.Tests, e2eSelection{id, true, unnarrowed})
	}
	if len(p.Tests) == 0 {
		return p, refuse("e2e-inventory-empty", "no E2E test is listed")
	}
	return p, nil
}

type heldoutCase struct {
	ID           string   `json:"id"`
	Outcome      string   `json:"outcome"`
	MissedTests  []string `json:"missedTests"`
	OverSelected int      `json:"overSelected"`
}

// heldoutRun is one complete run of a held-out repository's fault set.
type heldoutRun struct {
	Profile        string        `json:"profile"`
	Fixture        bool          `json:"fixture"`
	RunID          string        `json:"runId"`
	Family         string        `json:"family"`
	Slug           string        `json:"slug"`
	Runner         string        `json:"runner"`
	SHA            string        `json:"sha"`
	Tag            string        `json:"tag"`
	TagCommit      string        `json:"tagCommit"`
	FaultSetSHA256 string        `json:"faultSetSha256"`
	SuiteTests     int           `json:"suiteTests"`
	ExcludedTests  []string      `json:"excludedTests"`
	Cases          []heldoutCase `json:"cases"`
	// E2ETests is the size of the E2E inventory. Zero needs NoE2EReason, so a
	// run that lost its E2E selection does not read as one with nothing to run.
	E2ETests    int            `json:"e2eTests"`
	NoE2EReason string         `json:"noE2eReason,omitempty"`
	E2E         []e2eSelection `json:"e2e"`
}

func (r heldoutRun) validate() error {
	if err := checkHeldOutTag(r.Tag); err != nil {
		return err
	}
	if r.Profile != runProfile || r.RunID == "" || r.Slug == "" || familyIndex(r.Family) < 0 || !hexSHA1.MatchString(r.SHA) ||
		!hexSHA1.MatchString(r.TagCommit) || !hexSHA256.MatchString(r.FaultSetSHA256) || len(r.Cases) == 0 {
		return refuse("run-invalid", "run %q lacks an identity field or has no case", r.RunID)
	}
	if !slices.Contains(families[familyIndex(r.Family)].Runners, r.Runner) {
		return refuse("run-invalid", "run %q has the runner %q, which is not a %s runner", r.RunID, r.Runner, r.Family)
	}
	if r.ExcludedTests == nil {
		return refuse("evidence-missing", "run %q does not state excludedTests", r.RunID)
	}
	if err := r.validateE2E(); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, c := range r.Cases {
		switch {
		case c.ID == "" || seen[c.ID]:
			return refuse("run-invalid", "case %q is unnamed or repeated", c.ID)
		case !slices.Contains([]string{outcomeCounted, outcomeRefused, outcomeNoKill, outcomeError}, c.Outcome):
			return refuse("run-invalid", "case %s has the unknown outcome %q", c.ID, c.Outcome)
		case c.MissedTests == nil:
			return refuse("evidence-missing", "case %s does not state missedTests", c.ID)
		case c.OverSelected < 0 || c.Outcome != outcomeCounted && len(c.MissedTests) > 0:
			return refuse("run-invalid", "case %s has impossible counts", c.ID)
		}
		seen[c.ID] = true
	}
	return nil
}

// validateE2E refuses an E2E selection that does not account for the inventory.
func (r heldoutRun) validateE2E() error {
	if r.E2E == nil {
		return refuse("evidence-missing", "run %q does not state e2e", r.RunID)
	}
	if r.E2ETests < len(r.E2E) || (r.E2ETests == 0) != (r.NoE2EReason != "") {
		return refuse("run-invalid", "run %q lists %d of %d E2E tests; none needs a reason and only none has one", r.RunID, len(r.E2E), r.E2ETests)
	}
	seen := map[string]bool{}
	for _, s := range r.E2E {
		if s.Test == "" || seen[s.Test] {
			return refuse("run-invalid", "E2E test %q is unnamed or repeated", s.Test)
		}
		seen[s.Test] = true
	}
	return nil
}

type block struct {
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

type miss struct {
	Case  string   `json:"case"`
	Tests []string `json:"tests"`
}

type heldoutVerdict struct {
	Profile       string   `json:"profile"`
	Fixture       bool     `json:"fixture"`
	Family        string   `json:"family"`
	Slug          string   `json:"slug"`
	Runner        string   `json:"runner"`
	SHA           string   `json:"sha"`
	Tag           string   `json:"tag"`
	TagCommit     string   `json:"tagCommit"`
	Status        string   `json:"status"`
	Counted       int      `json:"counted"`
	Refused       int      `json:"refused"`
	NoKill        int      `json:"noKill"`
	Errors        int      `json:"errors"`
	Misses        []miss   `json:"misses"`
	WilsonLower95 float64  `json:"wilsonLower95"`
	WilsonUpper95 float64  `json:"wilsonUpper95"`
	OverSelected  int      `json:"overSelected"`
	E2ETests      int      `json:"e2eTests"`
	NoE2EReason   string   `json:"noE2eReason,omitempty"`
	Blocks        []block  `json:"blocks"`
	OwedActions   []string `json:"owedActions"`
}

// wilson is the 95 percent interval for k of n, as tools/fault-harness reports.
func wilson(k, n int) (lower, upper float64) {
	if n <= 0 {
		return 0, 1
	}
	const z = 1.959963984540054
	p, nn := float64(k)/float64(n), float64(n)
	denom := 1 + z*z/nn
	center := p + z*z/(2*nn)
	margin := z * math.Sqrt(p*(1-p)/nn+z*z/(4*nn*nn))
	round := func(x float64) float64 { return math.Round(x*1e6) / 1e6 }
	return round(math.Max(0, (center-margin)/denom)), round(math.Min(1, (center+margin)/denom))
}

// canonical returns the parts of a run that two identical runs share, with
// every list in one order.
func (r heldoutRun) canonical() (cases map[string]string, rest string) {
	cases = map[string]string{}
	for _, c := range r.Cases {
		cases[c.ID] = fmt.Sprintf("%s %q %d", c.Outcome, slices.Sorted(slices.Values(c.MissedTests)), c.OverSelected)
	}
	e2e := slices.SortedFunc(slices.Values(r.E2E), func(a, b e2eSelection) int { return cmp.Compare(a.Test, b.Test) })
	return cases, fmt.Sprintf("%q %v", slices.Sorted(slices.Values(r.ExcludedTests)), e2e)
}

// rerunDifference names the first difference between two runs' results.
func rerunDifference(a, b heldoutRun) string {
	ca, restA := a.canonical()
	cb, restB := b.canonical()
	ids := map[string]bool{}
	for id := range ca {
		ids[id] = true
	}
	for id := range cb {
		ids[id] = true
	}
	var names []string
	for id := range ids {
		if x, y := ca[id], cb[id]; x != y {
			names = append(names, id)
		}
	}
	slices.Sort(names)
	switch {
	case len(names) > 0:
		return fmt.Sprintf("%d cases differ between the reruns, first %s: %s, then %s", len(names), names[0], ca[names[0]], cb[names[0]])
	case restA != restB:
		return "the excluded tests or the E2E selection differ between the reruns"
	}
	return ""
}

// buildHeldoutVerdict applies the blocking conditions to a run and its rerun.
func buildHeldoutVerdict(first, second heldoutRun) (heldoutVerdict, error) {
	v := heldoutVerdict{Profile: verdictProfile, Fixture: first.Fixture, Family: first.Family, Slug: first.Slug, Runner: first.Runner,
		SHA: first.SHA, E2ETests: first.E2ETests, NoE2EReason: first.NoE2EReason, Tag: first.Tag, TagCommit: first.TagCommit, Status: statusPass, Misses: []miss{}, Blocks: []block{}, OwedActions: []string{}}
	for _, r := range []heldoutRun{first, second} {
		if err := r.validate(); err != nil {
			return v, err
		}
	}
	if first.RunID == second.RunID {
		return v, refuse("rerun-missing", "both runs are %q; a verdict needs two runs", first.RunID)
	}
	for _, same := range []struct {
		name string
		ok   bool
	}{
		{"fixture", first.Fixture == second.Fixture}, {"family", first.Family == second.Family}, {"slug", first.Slug == second.Slug},
		{"runner", first.Runner == second.Runner}, {"sha", first.SHA == second.SHA}, {"tag", first.Tag == second.Tag && first.TagCommit == second.TagCommit},
		{"faultSetSha256", first.FaultSetSHA256 == second.FaultSetSHA256}, {"suiteTests", first.SuiteTests == second.SuiteTests},
		{"e2eTests", first.E2ETests == second.E2ETests && first.NoE2EReason == second.NoE2EReason},
	} {
		if !same.ok {
			return v, refuse("rerun-not-identical", "the two runs differ in %s", same.name)
		}
	}
	add := func(code, format string, args ...any) {
		v.Status = statusBlock
		v.Blocks = append(v.Blocks, block{code, fmt.Sprintf(format, args...)})
	}
	for _, c := range first.Cases {
		v.OverSelected += c.OverSelected
		switch c.Outcome {
		case outcomeCounted:
			v.Counted++
		case outcomeRefused:
			v.Refused++
		case outcomeNoKill:
			v.NoKill++
		case outcomeError:
			v.Errors++
		}
		if len(c.MissedTests) > 0 {
			v.Misses = append(v.Misses, miss{c.ID, c.MissedTests})
		}
	}
	v.WilsonLower95, v.WilsonUpper95 = wilson(len(v.Misses), v.Counted)
	interval := fmt.Sprintf("%d misses in %d counted faults, 95 percent Wilson interval %.2f to %.2f percent",
		len(v.Misses), v.Counted, 100*v.WilsonLower95, 100*v.WilsonUpper95)
	if len(v.Misses) > maxMisses {
		add("miss-bound-exceeded", "%s; the bound is %d", interval, maxMisses)
	}
	if v.Counted < countedFaults {
		add("fault-count-short", "%d counted faults, want %d", v.Counted, countedFaults)
	}
	if first.SuiteTests <= 0 {
		add("suite-unmeasured", "no suite test count, so the excluded share is unknown")
	} else if n := len(first.ExcludedTests); 100*n > maxExcludedPercent*first.SuiteTests {
		add("excluded-tests-above-ceiling", "%d of %d tests excluded, the ceiling is %d percent", n, first.SuiteTests, maxExcludedPercent)
	}
	// Survivors are not cases Corvint answered, so they do not dilute the share.
	if answered := v.Counted + v.Refused; 100*v.Refused > maxRefusedPercent*answered {
		add("refusal-above-ceiling", "%d of %d cases refused, the ceiling is %d percent", v.Refused, answered, maxRefusedPercent)
	}
	if v.Errors > 0 {
		add("failed-measurement", "%d cases have no result", v.Errors)
	}
	if first.Runner == "playwright" && first.E2ETests == 0 {
		add("e2e-missing", "a Playwright run lists no E2E test: %s", first.NoE2EReason)
	}
	if n := len(first.E2E); n < first.E2ETests {
		add("e2e-narrowed", "%d of %d E2E tests are listed", n, first.E2ETests)
	}
	for _, s := range first.E2E {
		if !s.Selected || s.Reason != unnarrowed {
			add("e2e-narrowed", "%s was not selected with reason %s", s.Test, unnarrowed)
			break
		}
	}
	if d := rerunDifference(first, second); d != "" {
		add("NON_REPRODUCIBLE", "%s", d)
	}
	for _, m := range v.Misses {
		v.OwedActions = append(v.OwedActions, fmt.Sprintf("%s: publish with the Wilson interval, file a P1 ticket and fix by widening before the release candidate", m.Case))
	}
	return v, nil
}

// checkGateRecord binds a real run to the gate that allowed it.
func checkGateRecord(r heldoutRun, g gateRecord) error {
	for _, f := range []struct{ name, gate, run string }{
		{"profile", g.Profile, gateProfile}, {"family", g.Family, r.Family}, {"slug", g.Slug, r.Slug}, {"runner", g.Runner, r.Runner},
		{"sha", g.SHA, r.SHA}, {"tag", g.Tag, r.Tag}, {"tagCommit", g.TagCommit, r.TagCommit},
	} {
		if f.gate != f.run {
			return refuse("gate-record-mismatch", "the gate record's %s is %q, not %q", f.name, f.gate, f.run)
		}
	}
	if g.Box == "" || g.OS != "linux" && g.OS != "darwin" || !hexSHA256.MatchString(g.ListSHA256) {
		return refuse("gate-record-mismatch", "the gate record names no box, supported system and list digest")
	}
	return nil
}

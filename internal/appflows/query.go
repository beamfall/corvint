package appflows

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/Beamfall/corvint/internal/doccorpus"
	"github.com/Beamfall/corvint/internal/tcq"
)

// Query document schemas (AFU-V1-015..017).
const (
	MapSchema    = "application-flow-map/1"
	LookupSchema = "application-flow-lookup/1"
	GapsSchema   = "application-flow-gaps/1"
)

// The closed gap codes (AFU-V1-016).
const (
	GapUnmappedFlow           = "unmapped-flow"
	GapNoTest                 = "no-test"
	GapTestWithoutAssertion   = "test-without-assertion"
	GapAssertionUnlinked      = "assertion-unlinked"
	GapStaleLink              = "stale-link"
	GapInferredOnly           = "inferred-only"
	GapEvidenceMissing        = "evidence-missing"
	GapEvidenceStale          = "evidence-stale"
	GapEvidenceFlaky          = "evidence-flaky"
	GapNegativeControlMissing = "negative-control-missing"
	GapCleanupUnverified      = "cleanup-unverified"
	GapUnreviewed             = "unreviewed"
	GapStabilityMissing       = "stability-missing"
	GapStabilityInvalid       = "stability-invalid"
	GapStabilityIncomplete    = "stability-incomplete"
	GapStabilityStale         = "stability-stale"
	GapStabilityFailed        = "stability-failed"
)

// evidenceGaps maps every evidence state except verified onto its gap code; a failed run has no
// code of its own, so it is evidence-missing: no passed run holds at the evaluated revision.
var evidenceGaps = map[string]string{
	"missing": GapEvidenceMissing, "failed": GapEvidenceMissing, "stale": GapEvidenceStale, "flaky": GapEvidenceFlaky,
	"negative-control-missing": GapNegativeControlMissing, "cleanup-unverified": GapCleanupUnverified,
	GapStabilityMissing: GapStabilityMissing, GapStabilityInvalid: GapStabilityInvalid,
	GapStabilityIncomplete: GapStabilityIncomplete, GapStabilityStale: GapStabilityStale, GapStabilityFailed: GapStabilityFailed,
}

// authorityRank orders the authority ladder; an absent authority ranks below STATIC.
var authorityRank = map[string]int{AuthorityStatic: 1, AuthorityIngested: 2, AuthorityLocallyObserved: 3}

// MapReport is `flows map`: every flow member with its evaluated links and variation evidence.
type MapReport struct {
	Schema   string        `json:"schema"`
	Revision string        `json:"revision"`
	Review   ReviewSummary `json:"review"`
	Flows    []MapFlow     `json:"flows"`
}

// MapFlow is one flow; Status is complete only when `flows gaps` reports no gap for it.
type MapFlow struct {
	FlowID     string         `json:"flow_id"`
	Proposed   bool           `json:"proposed"`
	Status     string         `json:"status"`
	Steps      []MapMember    `json:"steps"`
	Outcomes   []MapMember    `json:"outcomes"`
	Variations []MapVariation `json:"variations"`
}

// MapMember is one step or outcome and the links whose from names it.
type MapMember struct {
	ID    string          `json:"id"`
	Links []EvaluatedLink `json:"links"`
}

// MapVariation is verified only when it has a non-inferred test and every required evidence pair is.
type MapVariation struct {
	ID       string          `json:"id"`
	Steps    []string        `json:"steps"`
	Outcomes []string        `json:"outcomes"`
	Projects []string        `json:"projects"`
	Links    []EvaluatedLink `json:"links"`
	Evidence []TestEvidence  `json:"evidence"`
	Verified bool            `json:"verified"`
}

// TestEvidence is the evidence state of one required test key and project pair.
type TestEvidence struct {
	TestKey         string `json:"test_key"`
	Project         string `json:"project,omitempty"`
	State           string `json:"state"`
	Authority       string `json:"authority"`
	StabilityDetail string `json:"stability_detail,omitempty"`
}

// LookupReport is a reverse lookup derived at query time from the forward links (AFU-V1-010).
type LookupReport struct {
	Schema   string       `json:"schema"`
	Revision string       `json:"revision"`
	Path     string       `json:"path,omitempty"`
	TestKey  string       `json:"test_key,omitempty"`
	Flows    []ReverseHit `json:"flows"`
}

// GapsReport is `flows gaps`. The inventory members are additive on /1 (AFU-V1-150 to AFU-V1-154):
// which E2E inventory was compared, and the inventory tests no variation links.
type GapsReport struct {
	Schema            string         `json:"schema"`
	Revision          string         `json:"revision"`
	Flows             []GapFlow      `json:"flows"`
	Inventory         InventoryState `json:"inventory"`
	UnlinkedTests     []Gap          `json:"unlinked_tests"`
	UnlinkedTotal     int            `json:"unlinked_total"`
	UnlinkedTruncated bool           `json:"unlinked_truncated"`
}

// GapFlow is one flow; any gap makes it incomplete.
type GapFlow struct {
	FlowID string `json:"flow_id"`
	Status string `json:"status"`
	Gaps   []Gap  `json:"gaps"`
}

// Gap is one closed-code gap. Member names the flow, variation, outcome or link source it is about.
type Gap struct {
	Code    string `json:"code"`
	Member  string `json:"member,omitempty"`
	TestKey string `json:"test_key,omitempty"`
	Project string `json:"project,omitempty"`
	Detail  string `json:"detail"`
}

// head is the evaluated commit and its tree; run evidence holds only for exactly this source.
type head struct {
	commit, tree string
	stability    *flowStability
	// packages names Go package keys canonically (CTI-V1-012); nil compares keys as written.
	packages *goPackages
}

// ReadRunEvidence reads --evidence files of canonical test-run-evidence/0 records, one per line,
// each with the flow-input discipline: regular file before open, byte bound, strict decode and the
// secret screen. The record bound applies to all files together (AFU-V1-036, AFU-V1-037).
func ReadRunEvidence(filenames []string) ([]TestRunEvidence, error) {
	records := []TestRunEvidence{}
	for _, name := range filenames {
		raw, err := ReadFile(name)
		if err != nil {
			return nil, err
		}
		for line := range bytes.Lines(raw) {
			if len(records) >= maxRunRecords {
				return nil, boundError(BoundRecords)
			}
			r, err := DecodeRunEvidence(line)
			if err != nil {
				return nil, err
			}
			r.record = "evidence:" + name
			records = append(records, r)
		}
	}
	return records, nil
}

// FlowMap reports every flow, member, link and variation evidence state at the set's revision
// (AFU-V1-015), with the reviewed denominator and its self-attestation limitation (AFU-V1-008, 009).
func FlowMap(ctx context.Context, root string, set IntentSet, evidence []TestRunEvidence, registry string) ([]byte, error) {
	links, at, err := evaluateSet(ctx, root, set)
	if err != nil {
		return nil, err
	}
	at.stability = readFlowStability(ctx, root, registry, evidence, at)
	report := MapReport{Schema: MapSchema, Revision: at.commit, Review: Summarize(at.commit, links), Flows: []MapFlow{}}
	for _, intent := range set.Flows {
		own := flowLinks(links, intent.FlowID)
		flow := MapFlow{FlowID: intent.FlowID, Proposed: intent.Proposed, Status: status(flowGaps(intent, own, evidence, at)),
			Steps: []MapMember{}, Outcomes: []MapMember{}, Variations: []MapVariation{}}
		for _, s := range intent.Steps {
			flow.Steps = append(flow.Steps, MapMember{ID: s.StepID, Links: linksFrom(own, s.StepID)})
		}
		for _, o := range intent.Outcomes {
			flow.Outcomes = append(flow.Outcomes, MapMember{ID: o.OutcomeID, Links: linksFrom(own, o.OutcomeID)})
		}
		for _, v := range intent.Variations {
			pairs := variationEvidence(intent, v, own, evidence, at)
			verified := len(pairs) != 0 && !slices.ContainsFunc(pairs, func(e TestEvidence) bool { return e.State != "verified" })
			flow.Variations = append(flow.Variations, MapVariation{ID: v.VariationID, Steps: v.Steps, Outcomes: v.Outcomes, Projects: v.Projects,
				Links: linksFrom(own, v.VariationID), Evidence: pairs, Verified: verified})
		}
		report.Flows = append(report.Flows, flow)
	}
	return doccorpus.Encode(report)
}

// FlowLookup answers one reverse lookup, source path or test key to flows (AFU-V1-010). A path that
// is not in the canonical repository-relative form of a link target is refused, never an empty answer.
func FlowLookup(ctx context.Context, root string, set IntentSet, path, testKey string) ([]byte, error) {
	if path != "" && !safePath(path) {
		return nil, errors.New("--path must be a canonical repository-relative path")
	}
	links, at, err := evaluateSet(ctx, root, set)
	if err != nil {
		return nil, err
	}
	report := LookupReport{Schema: LookupSchema, Revision: at.commit, Path: path, TestKey: testKey, Flows: FlowsForTestKey(links, testKey)}
	if path != "" {
		report.Flows = FlowsForPath(links, path)
	}
	return doccorpus.Encode(report)
}

// FlowGaps reports each flow's closed-code gaps at the set's revision (AFU-V1-016) and, when a
// provider is given, the E2E inventory tests no variation links (AFU-V1-150); without one the
// inventory is absent and the unlinked list is empty, never a complete answer (AFU-V1-153).
func FlowGaps(ctx context.Context, root string, set IntentSet, evidence []TestRunEvidence, registry string, provider *InventoryProvider) ([]byte, error) {
	links, at, err := evaluateSet(ctx, root, set)
	if err != nil {
		return nil, err
	}
	at.stability = readFlowStability(ctx, root, registry, evidence, at)
	report := GapsReport{Schema: GapsSchema, Revision: at.commit, Flows: []GapFlow{}, Inventory: absentInventory(), UnlinkedTests: []Gap{}}
	records, err := linkStatus(ctx, root, set, at)
	if err != nil {
		return nil, err
	}
	if records != nil {
		links = append(links, records.current...)
		report.Inventory, report.UnlinkedTests, report.UnlinkedTotal = records.inventory, records.gaps, records.unassigned
		report.UnlinkedTruncated = len(records.gaps) < records.unassigned
	} else if provider != nil {
		report.Inventory = provider.state(root, at)
		report.UnlinkedTests, report.UnlinkedTotal = unlinkedTests(set, links, provider.Provider.Inventory)
		report.UnlinkedTruncated = report.UnlinkedTotal > len(report.UnlinkedTests)
	}
	for _, intent := range set.Flows {
		gaps := flowGaps(intent, flowLinks(links, intent.FlowID), evidence, at)
		report.Flows = append(report.Flows, GapFlow{FlowID: intent.FlowID, Status: status(gaps), Gaps: gaps})
	}
	return doccorpus.Encode(report)
}

func evaluateSet(ctx context.Context, root string, set IntentSet) ([]EvaluatedLink, head, error) {
	if set.Revision == "" {
		return nil, head{}, errors.New("flow queries need intents read from a commit")
	}
	links, err := EvaluateLinks(ctx, root, set, set.Revision)
	if err != nil {
		return nil, head{}, err
	}
	tree, err := git(ctx, root, "rev-parse", "--verify", "--end-of-options", set.Revision+"^{tree}")
	if err != nil {
		return nil, head{}, errors.New("evaluated revision has no tree")
	}
	return links, head{commit: set.Revision, tree: strings.TrimSpace(string(tree)), packages: newGoPackages(ctx, root)}, nil
}

func flowLinks(links []EvaluatedLink, flow string) []EvaluatedLink {
	return slices.DeleteFunc(slices.Clone(links), func(l EvaluatedLink) bool { return l.Flow != flow })
}

func linksFrom(links []EvaluatedLink, from string) []EvaluatedLink {
	return slices.DeleteFunc(slices.Clone(links), func(l EvaluatedLink) bool { return l.From != from })
}

func status(gaps []Gap) string {
	if len(gaps) == 0 {
		return "complete"
	}
	return "incomplete"
}

// flowGaps derives one flow's gaps. A flow with no link is only unmapped; a flow with no variation
// has no test; inferred links never satisfy a test, assertion or evidence requirement (AFU-V1-009).
func flowGaps(intent FlowIntent, links []EvaluatedLink, evidence []TestRunEvidence, at head) []Gap {
	if len(links) == 0 {
		return []Gap{{Code: GapUnmappedFlow, Detail: "the flow has no link"}}
	}
	gaps := []Gap{}
	if !slices.ContainsFunc(links, func(l EvaluatedLink) bool { return l.ReviewState != ReviewInferred }) {
		gaps = append(gaps, Gap{Code: GapInferredOnly, Detail: "every link is inferred"})
	}
	if len(intent.Variations) == 0 {
		gaps = append(gaps, Gap{Code: GapNoTest, Member: intent.FlowID, Detail: "the flow declares no variation, so no test"})
	}
	gaps = append(gaps, linkGaps(links)...)
	for _, v := range intent.Variations {
		gaps = append(gaps, variationGaps(intent, v, links, evidence, at)...)
	}
	return gaps
}

func linkGaps(links []EvaluatedLink) []Gap {
	gaps := []Gap{}
	for _, l := range links {
		switch l.ReviewState {
		case ReviewReviewed, ReviewInferred:
		case ReviewStale:
			gaps = append(gaps, Gap{Code: GapStaleLink, Member: l.From, Detail: l.Target.Type + " target changed since its review anchor"})
		default:
			gaps = append(gaps, Gap{Code: GapUnreviewed, Member: l.From, Detail: l.Target.Type + " link is " + l.ReviewState})
		}
	}
	return gaps
}

func variationGaps(intent FlowIntent, v FlowVariation, links []EvaluatedLink, evidence []TestRunEvidence, at head) []Gap {
	gaps := []Gap{}
	tests := declaredTargets(links, "test", v.VariationID)
	asserted := len(declaredTargets(links, "assertion", append([]string{v.VariationID}, v.Outcomes...)...)) != 0
	if len(tests) == 0 {
		detail := "no declared test link"
		if slices.ContainsFunc(links, func(l EvaluatedLink) bool {
			return l.ReviewState == ReviewInferred && l.Target.Type == "test" && l.From == v.VariationID
		}) {
			detail = "only inferred test links, which count once reviewed" // AFU-V1-252
		}
		gaps = append(gaps, Gap{Code: GapNoTest, Member: v.VariationID, Detail: detail})
	}
	if len(tests) != 0 && !asserted {
		gaps = append(gaps, Gap{Code: GapTestWithoutAssertion, Member: v.VariationID, Detail: "declared tests but no declared assertion link"})
	}
	for _, o := range v.Outcomes {
		if len(declaredTargets(links, "assertion", o)) == 0 {
			gaps = append(gaps, Gap{Code: GapAssertionUnlinked, Member: o, Detail: "outcome of " + v.VariationID + " has no declared assertion link"})
		}
	}
	for _, e := range variationEvidence(intent, v, links, evidence, at) {
		if code, ok := evidenceGaps[e.State]; ok {
			gaps = append(gaps, Gap{Code: code, Member: v.VariationID, TestKey: e.TestKey, Project: e.Project, Detail: strings.TrimSpace("run evidence is " + e.State + " " + e.StabilityDetail)})
		}
	}
	return gaps
}

// declaredTargets returns the sorted test keys or assertion names of non-inferred links of one type
// from any of the named members.
func declaredTargets(links []EvaluatedLink, kind string, from ...string) []string {
	values := []string{}
	for _, l := range links {
		if l.ReviewState != ReviewInferred && l.Target.Type == kind && slices.Contains(from, l.From) {
			values = append(values, l.Target.TestKey+l.Target.Assertion)
		}
	}
	return sortedSet(values)
}

// variationEvidence evaluates every required pair: each declared test key of the variation, crossed
// with its declared projects, or with any project when it declares none.
func variationEvidence(intent FlowIntent, v FlowVariation, links []EvaluatedLink, evidence []TestRunEvidence, at head) []TestEvidence {
	projects := v.Projects
	if len(projects) == 0 {
		projects = []string{""}
	}
	controls := []string{}
	if intent.Adapter != nil {
		controls = intent.Adapter.NegativeControls
	}
	pairs := []TestEvidence{}
	for _, key := range declaredTargets(links, "test", v.VariationID) {
		target := at.target(key, "")
		for _, project := range projects {
			matching := slices.DeleteFunc(slices.Clone(evidence), func(r TestRunEvidence) bool {
				return !target.named(&r) || (project != "" && r.Project != project)
			})
			state := evidenceState(matching, controls, at)
			detail := ""
			if state == "passed" && slices.ContainsFunc(evidence, func(r TestRunEvidence) bool { return at.unresolvedFailure(r, target) }) {
				state = "missing"
			}
			if state == "passed" {
				state, detail = at.stability.qualify(key, project, matching, controls, at)
			}
			pairs = append(pairs, TestEvidence{TestKey: key, Project: project, State: state, Authority: topAuthority(matching), StabilityDetail: detail})
		}
	}
	return pairs
}

// unresolvedFailure reports a run of the evaluated source that did not pass and may name target but
// whose Go module could not be established. It joins nothing, so no pass can be claimed beside it
// (CTI-V1-012).
func (at head) unresolvedFailure(r TestRunEvidence, target testTarget) bool {
	return r.unresolved && r.Source == RunSource{Commit: at.commit, Tree: at.tree, Clean: true} &&
		Classify(r.Attempts) != "passed" && target.mayBe(r.unit)
}

// evidenceState evaluates run evidence only; a pass still needs registry qualification.
// A record holds only when it ran exactly the evaluated commit and tree from a clean worktree; STATIC
// records never count (AFU-V1-014). Current records whose classifications diverge under the shared
// TCQ-V0-049 rule, such as one passed and one failed run, are flaky; every passed one needs cleanup done.
func evidenceState(records []TestRunEvidence, controls []string, at head) string {
	ran := slices.DeleteFunc(slices.Clone(records), func(r TestRunEvidence) bool { return r.Authority == AuthorityStatic })
	current := slices.DeleteFunc(slices.Clone(ran), func(r TestRunEvidence) bool {
		return r.Source != RunSource{Commit: at.commit, Tree: at.tree, Clean: true}
	})
	results := []string{}
	for _, r := range current {
		results = append(results, tcqReport[Classify(r.Attempts)])
	}
	passed := slices.DeleteFunc(slices.Clone(current), func(r TestRunEvidence) bool { return Classify(r.Attempts) != "passed" })
	controlled := slices.DeleteFunc(slices.Clone(passed), func(r TestRunEvidence) bool { return !carriesControls(r, controls) })
	switch {
	case len(ran) == 0:
		return "missing"
	case len(current) == 0:
		return "stale"
	case slices.ContainsFunc(current, func(r TestRunEvidence) bool { return Classify(r.Attempts) == "flaky" }):
		return "flaky"
	case tcq.Flaky(results):
		return "flaky"
	case len(passed) == 0:
		return "failed"
	case len(controlled) == 0:
		return "negative-control-missing"
	case slices.ContainsFunc(passed, func(r TestRunEvidence) bool { return r.Cleanup != "done" }):
		return "cleanup-unverified"
	}
	return "passed"
}

// carriesControls reports whether every control the flow adapter declares was run and every control
// the record carries was observed failing (controlFailed).
func carriesControls(r TestRunEvidence, declared []string) bool {
	if slices.ContainsFunc(r.NegativeControls, func(c NegativeControl) bool { return !controlFailed(c) }) {
		return false
	}
	for _, key := range declared {
		if !slices.ContainsFunc(r.NegativeControls, func(c NegativeControl) bool { return c.TestKey == key }) {
			return false
		}
	}
	return true
}

func topAuthority(records []TestRunEvidence) string {
	top := "none"
	for _, r := range records {
		if authorityRank[r.Authority] > authorityRank[top] {
			top = r.Authority
		}
	}
	return top
}

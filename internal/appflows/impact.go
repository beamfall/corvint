package appflows

import (
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Beamfall/corvint/internal/doccorpus"
	"github.com/Beamfall/corvint/internal/gitstatus"
	"github.com/Beamfall/corvint/internal/gokernel"
	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/languages"
)

// ImpactSchema names the `flows impact` document (AFU-V1-017).
const ImpactSchema = "application-flow-impact/1"

// ImpactReport names what the base..HEAD changed paths reach through links and the impact graph.
type ImpactReport struct {
	Schema       string      `json:"schema"`
	Base         string      `json:"base"`
	Revision     string      `json:"revision"`
	ChangedPaths []string    `json:"changed_paths"`
	Graph        ImpactGraph `json:"graph"`
	// ReachUnknown lists the changed paths whose reach cannot be resolved, by the reach rule of
	// change affected-plan-kinds: those with no owning unit in the impact graph, or every changed
	// path when a link target, or a file the code under one imports, has none (the graph then names
	// each as LINK_TARGET_UNOWNED or IMPORT_TARGET_UNOWNED). With any, every flow is named with
	// reason reach-unknown (AFL-V1-007).
	// Absent when every path resolved.
	ReachUnknown []string     `json:"reach_unknown,omitempty"`
	Flows        []ImpactFlow `json:"flows"`
}

// ReasonReachUnknown names a flow reported because a changed path's reach cannot be resolved, not
// because a link was reached (AFL-V1-007).
const ReasonReachUnknown = "reach-unknown"

// ImpactGraph identifies the impact graph walked; an UNKNOWN scope means a hit list may be short.
type ImpactGraph struct {
	Digest  string   `json:"digest"`
	Scope   string   `json:"scope"`
	Unknown []string `json:"unknown"`
}

// ImpactFlow is one reached flow with the variations and test keys its hit links reach.
type ImpactFlow struct {
	FlowID string `json:"flow_id"`
	// Reason is reach-unknown when the flow is named because reach is unknown; then Variations
	// and TestKeys are all of the flow's.
	Reason     string      `json:"reason,omitempty"`
	Variations []string    `json:"variations"`
	TestKeys   []string    `json:"test_keys"`
	Hits       []ImpactHit `json:"hits"`
	// LastResults is each test key's last stored result when the run evidence store held a record
	// (RVD-V1-007); absent otherwise, so a report without stored runs keeps its bytes.
	LastResults []StatusTest `json:"last_results,omitempty"`
}

// ImpactHit is one link whose target a changed path reaches. Via is the path: the changed path, then
// each impact-graph unit from the changed one to the one owning the target, then the target path; a
// target path that itself changed has Via of that path alone.
type ImpactHit struct {
	From        string     `json:"from"`
	Basis       string     `json:"basis"`
	ReviewState string     `json:"review_state"`
	Target      LinkTarget `json:"target"`
	Via         []string   `json:"via"`
}

// ImpactDirtyWorktree is the graph unknown reason of an impact report built from a worktree that
// differs from HEAD.
const ImpactDirtyWorktree = "DIRTY_WORKTREE"

// ImpactLinkTargetUnowned is the graph unknown reason of a link target with no owning unit in the
// impact graph: its language has no adapter, or it no longer exists (AFL-V1-007).
const ImpactLinkTargetUnowned = "LINK_TARGET_UNOWNED"

// FlowImpactAt is the `flows impact` pipeline shared by the CLI verb and the MCP tool: it diffs the
// resolved base commit against HEAD, builds the impact graph over every supported language, marks the
// graph scope UNKNOWN when the worktree differs from HEAD, and reports through FlowImpact.
func FlowImpactAt(ctx context.Context, root string, set IntentSet, base string) ([]byte, error) {
	gitPath := gitstatus.Executable()
	if !filepath.IsAbs(gitPath) {
		return nil, errors.New("git executable unavailable")
	}
	changed, err := affected.RangePaths(ctx, gitPath, root, base)
	if err != nil {
		return nil, &gokernel.Error{Code: "unsupported-affected-status", Message: err.Error()}
	}
	dirty, err := affected.DirtyPaths(ctx, gitPath, root)
	if err != nil {
		return nil, &gokernel.Error{Code: "unsupported-affected-status", Message: err.Error()}
	}
	graph, err := affected.Build(ctx, root, languages.All()...)
	if err != nil {
		return nil, err
	}
	recheck, err := affected.DirtyPaths(ctx, gitPath, root)
	if err != nil {
		return nil, &gokernel.Error{Code: "unsupported-affected-status", Message: err.Error()}
	}
	// The change is measured from base, so the plan compares import sets as
	// `corvint affected --base` does (AFP-V0-9011); an unresolved base leaves
	// them unknown.
	commit, _ := ResolveRevision(ctx, root, base)
	plan := languages.SelectAt(ctx, root, root, commit, graph, changed)
	// The graph is walked from the working tree while intents and changed paths come from HEAD; a
	// worktree that differs from HEAD may have built a different graph, so the hit list may be short.
	if differs := slices.Compact(slices.Sorted(slices.Values(append(dirty, recheck...)))); len(differs) != 0 {
		plan.Scope = affected.ScopeUnknown
		plan.Unknown = append(plan.Unknown, affected.Unknown{Reason: ImpactDirtyWorktree,
			Detail: fmt.Sprintf("the impact graph was built from a worktree that differs from HEAD at %d paths, first %s", len(differs), differs[0])})
	}
	return FlowImpact(ctx, root, set, base, graph, plan)
}

// FlowImpact reports the flows reached from plan's changed paths (AFU-V1-017). The caller builds the
// graph and selects plan over the base..HEAD tree diff.
func FlowImpact(ctx context.Context, root string, set IntentSet, base string, graph *affected.Graph, plan affected.Plan) ([]byte, error) {
	links, at, err := evaluateSet(ctx, root, set)
	if err != nil {
		return nil, err
	}
	report := ImpactReport{Schema: ImpactSchema, Base: base, Revision: at.commit, ChangedPaths: plan.Dirty,
		Graph: ImpactGraph{Digest: plan.GraphDigest, Scope: plan.Scope, Unknown: []string{}}, Flows: []ImpactFlow{}}
	// AZU-V0-006 adds coverage gaps to affected plans, but the frozen
	// application-flow-impact/1 wire has no uncovered member. Preserve its
	// explicit coverage uncertainty rather than changing its scope or goldens.
	legacyUnknown := append(append([]affected.Unknown(nil), plan.Unknown...), plan.Uncovered...)
	if len(legacyUnknown) != 0 {
		report.Graph.Scope = affected.ScopeUnknown
	}
	for _, u := range legacyUnknown {
		report.Graph.Unknown = append(report.Graph.Unknown, u.Reason+": "+u.Detail)
	}
	changedBy := changedUnits(graph, plan.Dirty)
	var unowned, imported []string
	report.ReachUnknown, unowned, imported = unresolvedReach(graph, changedBy, plan.Dirty, set, links, newImportGaps(graph, revisionFiles(ctx, root, at.commit)))
	if len(report.ReachUnknown) != 0 {
		report.Graph.Scope = affected.ScopeUnknown
	}
	for _, target := range unowned {
		report.Graph.Unknown = append(report.Graph.Unknown, ImpactLinkTargetUnowned+": "+target)
	}
	for _, target := range imported {
		report.Graph.Unknown = append(report.Graph.Unknown, ImpactImportTargetUnowned+": "+target)
	}
	for _, intent := range set.Flows {
		hits := []ImpactHit{}
		for _, l := range flowLinks(links, intent.FlowID) {
			if via := reach(graph, changedBy, plan.Dirty, l.Target.Path); via != nil {
				hits = append(hits, ImpactHit{From: l.From, Basis: l.Basis, ReviewState: l.ReviewState, Target: l.Target, Via: via})
			}
		}
		switch {
		case len(report.ReachUnknown) != 0:
			report.Flows = append(report.Flows, reachUnknownFlow(intent, hits))
		case len(hits) != 0:
			report.Flows = append(report.Flows, impactFlow(intent, hits))
		}
	}
	return doccorpus.Encode(report)
}

// unresolvedReach lists, sorted, the changed paths whose reach cannot be resolved (AFL-V1-007, by
// the reach rule of change affected-plan-kinds), and the link targets and imported files that
// leave it unresolved. Reach is resolved only through owning units of the impact graph, so three
// cases have none:
//
//   - A changed path with no owning unit, whether or not a link targets it: it may reach any flow
//     through an edge the graph does not hold, so it is never dropped as unrelated, and a link
//     that targets it resolves that one link only.
//   - A link target with no owning unit (its language has no adapter, or it no longer exists):
//     what it imports is unknown, so no changed path's reach to it can be resolved, and every
//     changed path is listed with the targets named.
//   - An import in the code under a link target that may load a file the graph has no edge to
//     (importGaps): a changed path may reach the target through it, so again every changed path is
//     listed.
//
// The flow inputs (flowInput) are not application code and are left out; with only those changed
// nothing is listed.
func unresolvedReach(graph *affected.Graph, changedBy map[string]string, changed []string, set IntentSet, links []EvaluatedLink, gaps *importGaps) (paths, targets, imported []string) {
	var code, unowned []string
	for _, p := range changed {
		if flowInput(set, p) {
			continue
		}
		code = append(code, p)
		if _, owned := graph.OwnerOf(p); !owned {
			unowned = append(unowned, p)
		}
	}
	if len(code) == 0 {
		return nil, nil, nil
	}
	var linked []string
	for _, l := range links {
		if l.Target.Path == "" {
			continue
		}
		if _, owned := graph.OwnerOf(l.Target.Path); !owned {
			targets = append(targets, l.Target.Path)
		}
		linked = append(linked, l.Target.Path)
	}
	imported = gaps.below(changedBy, linked...)
	if len(targets)+len(imported) != 0 {
		return sortedSet(code), sortedSet(targets), imported
	}
	if len(unowned) == 0 {
		return nil, nil, nil
	}
	return sortedSet(unowned), nil, nil
}

// flowInput reports a path the flow readers own, not application code: the flow declaration, or
// a .json file directly in the intents directory (a flow's intent, present or deleted,
// retired.json or origins.json). Any other file under that directory is not one.
func flowInput(set IntentSet, p string) bool {
	return p == FlowsDeclarationPath || set.Dir != "" && path.Dir(p) == set.Dir && strings.HasSuffix(strings.ToLower(p), ".json")
}

// reachUnknownFlow names a flow when reach is unknown (AFL-V1-007): every variation
// and every variation's test keys, with the hits that did resolve and reason reach-unknown, so a
// report limited by the change is never narrowed by a reach it could not compute.
func reachUnknownFlow(intent FlowIntent, hits []ImpactHit) ImpactFlow {
	flow := impactFlow(intent, hits)
	variations, keys := slices.Clone(flow.Variations), slices.Clone(flow.TestKeys)
	for _, v := range intent.Variations {
		variations = append(variations, v.VariationID)
		keys = append(keys, variationTests(intent, v.VariationID)...)
	}
	flow.Variations, flow.TestKeys, flow.Reason = sortedSet(variations), sortedSet(keys), ReasonReachUnknown
	return flow
}

// changedUnits maps each unit owning a changed path, alone or with other units
// (SATS-V0-790), to the first such path in sorted order.
func changedUnits(graph *affected.Graph, changed []string) map[string]string {
	units := map[string]string{}
	for _, p := range changed {
		for _, id := range graph.OwnersOf(p) {
			if units[id] == "" {
				units[id] = p
			}
		}
	}
	return units
}

// reach returns the shortest path from a changed path to target, or nil. It walks imports forward
// from every unit owning the target in sorted breadth-first order, so the first unit owning a
// changed path is the nearest one.
func reach(graph *affected.Graph, changedBy map[string]string, changed []string, target string) []string {
	if target == "" {
		return nil
	}
	if slices.Contains(changed, target) {
		return []string{target}
	}
	owners := graph.OwnersOf(target)
	parent := make(map[string]string, len(owners))
	for _, owner := range owners {
		parent[owner] = ""
	}
	for queue := owners; len(queue) != 0; queue = queue[1:] {
		id := queue[0]
		if changedBy[id] != "" {
			return append(append([]string{changedBy[id]}, unitChain(parent, id)...), target)
		}
		unit, _ := graph.Unit(id)
		for _, next := range forward(unit, parent[id] == "" && slices.Contains(unit.Tests, target)) {
			if _, seen := parent[next]; !seen {
				parent[next] = id
				queue = append(queue, next)
			}
		}
	}
	return nil
}

// forward lists a unit's import edges, with its test-only imports when the walk
// starts at one of its tests.
func forward(unit affected.Unit, fromTest bool) []string {
	if !fromTest {
		return unit.Imports
	}
	return append(append([]string(nil), unit.Imports...), unit.TestImports...)
}

// unitChain lists units from the changed unit back along parent links to the target's owner.
func unitChain(parent map[string]string, id string) []string {
	chain := []string{}
	for ; id != ""; id = parent[id] {
		chain = append(chain, id)
	}
	return chain
}

// impactFlow names the variations each hit reaches (its own when from is a variation, otherwise
// every variation listing the step or outcome) and those variations' test keys, any basis.
func impactFlow(intent FlowIntent, hits []ImpactHit) ImpactFlow {
	variations, keys := []string{}, []string{}
	for _, h := range hits {
		for _, v := range intent.Variations {
			if h.From == v.VariationID || slices.Contains(v.Steps, h.From) || slices.Contains(v.Outcomes, h.From) {
				variations = append(variations, v.VariationID)
				keys = append(keys, variationTests(intent, v.VariationID)...)
			}
		}
		if h.Target.Type == "test" {
			keys = append(keys, h.Target.TestKey)
		}
	}
	return ImpactFlow{FlowID: intent.FlowID, Variations: sortedSet(variations), TestKeys: sortedSet(keys), Hits: hits}
}

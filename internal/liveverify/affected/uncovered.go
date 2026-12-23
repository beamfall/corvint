// SPDX-License-Identifier: Apache-2.0
package affected

import (
	"slices"
	"strings"
)

// CoverageUnproven is implemented by a plugin whose rules leave consumers of a
// unit it cannot model (SLF-V1-002, SLF-V1-004): given a changed unit and the
// plugin's frontier entries, it reports that no selectable test can be proven
// absent, so the unit is unknown NO_SELECTABLE_TEST and never Uncovered. It
// only adds uncertainty; it never removes a selection or an unknown.
type CoverageUnproven interface {
	CoverageUnproven(id string, frontier []string) bool
}

// coverageGap inspects modelled and declared callers before claiming that no
// selectable test can observe a changed unit (AZU-V0-006). It does not narrow
// the ordinary reach: callers and path readers have already been selected.
// A caller's tests or declared consumers observe the unit only when runs
// reports that the plan runs them; a caller with either that the plan leaves
// out keeps the unit unknown unless a run observer exists or narrowedOut
// reports that additive narrowing alone left it out (ADN-V0-005).
func (graph *Graph) coverageGap(id string, seed Witness, reached map[string]Witness, dirty []string, readersByPath map[string]map[string]Witness, runs, narrowedOut func(string) bool) (gap, uncertain bool) {
	// A seed is only the smallest witness for a unit, not its complete dirty
	// input. Reader membership must be recomputed for every path it owns.
	paths := []string{seed.DirtyPath}
	for _, file := range dirty {
		if graph.ownedBy(file, id) && file != seed.DirtyPath {
			paths = append(paths, file)
		}
	}
	// SATS-V0-791: a test of another owner observes a shared path and nothing
	// of a path this unit alone declares, so shared paths count only when the
	// unit has no dirty path of its own.
	shared := func(path string) bool { return len(graph.coOwners[path]) != 0 }
	onlyShared := !slices.ContainsFunc(paths, func(path string) bool { return !shared(path) })
	if !onlyShared {
		paths = slices.DeleteFunc(paths, shared)
	}
	observer, skipped := false, false
	callers := map[string]bool{id: true}
	pending := []string{id}
	// AFP-V0-811: embedding source bytes does not model execution of that
	// language. Keep its coverage uncertainty while retaining all Go readers.
	if !strings.HasPrefix(id, "go:") && slices.ContainsFunc(paths, func(file string) bool { return len(graph.embedded[file]) != 0 }) {
		uncertain = true
	}
	// RUBY-AFFECTED-V0-761: a template without a route-dispatched spec has
	// unresolved runtime dispatch, not proof that no test can observe it.
	if strings.HasPrefix(id, "ruby:view:") && !graph.testReach[id] {
		uncertain = true
	}
	owner := strings.SplitN(id, ":", 2)[0]
	if unproven, declares := graph.claimants[owner].(CoverageUnproven); declares && unproven.CoverageUnproven(id, graph.frontierBy[owner]) {
		uncertain = true
	}
	inspect := func(caller string) {
		unit := graph.units[caller]
		if len(unit.Tests) != 0 || len(unit.ExecConsumerRuns) != 0 {
			switch {
			case runs(caller):
				observer = true
			case !narrowedOut(caller):
				skipped = true
			}
		}
		for _, file := range unit.Callers {
			if graph.owner[file] == "" {
				uncertain = true
			}
		}
		language := strings.SplitN(caller, ":", 2)[0]
		// A missing direction declaration is INBOUND. Plugins that have verified
		// caller declarations remove their closed inbound reasons from the unit.
		direction, declared := graph.claimants[language].(interface{ FrontierDirection(string) string })
		frontier := unit.Frontier
		// TSP-V0-001: a reader's build variants bear only on changes to its
		// own files or build inputs. Reading another package does not qualify.
		if !graph.ownFilesBear(caller, dirty) {
			frontier = nil
		}
		for _, reasons := range [][]string{frontier, graph.frontierBy[language]} {
			for _, reason := range reasons {
				if !declared || direction.FrontierDirection(reason) != FrontierOutbound {
					uncertain = true
				} else if reason == FrontierDriverComputedInvocation && !graph.driverSiteSelected(caller, reached) {
					// A computed driver unit that the plan does not select (for
					// example an unreferenced pattern rule or composite action)
					// may still run a test, so do not claim a proven gap.
					skipped = true
				}
			}
		}
	}
	// Literal, scoped, glob and unbounded readers can observe the path without
	// an import edge. Their caller closures must satisfy the same absence proof
	// as the changed owner's: a declared caller with no owner stays uncertain.
	add := func(unit string) {
		if !callers[unit] {
			callers[unit] = true
			pending = append(pending, unit)
		}
	}
	if onlyShared {
		// The other owners' witness may name another path they own.
		for _, file := range paths {
			for _, owner := range graph.OwnersOf(file) {
				add(owner)
			}
		}
	}
	// With one dirty path every reached witness already names that input.
	// Multiple inputs can hide relevant readers behind another witness, so
	// only that case needs independent membership discovery.
	if len(dirty) > 1 {
		for _, file := range paths {
			readers, cached := readersByPath[file]
			if !cached {
				// Structural changes can seed many owners with the same path.
				// Cache membership within this plan, never across dirty inputs.
				readers = make(map[string]Witness)
				input := []string{file}
				graph.readers(readers, input)
				graph.unboundedReadersOf(readers, graph.unboundedDirty(input))
				graph.scopedReadersOf(readers, input)
				graph.deletedScriptObserversOf(readers, input, make(map[string]bool))
				readersByPath[file] = readers
			}
			for unit := range readers {
				add(unit)
			}
		}
	}
	for unit, witness := range reached {
		if (witness.DirtyPath == seed.DirtyPath || graph.ownedBy(witness.DirtyPath, id)) && (onlyShared || !shared(witness.DirtyPath)) {
			add(unit)
		}
	}
	// A driver site that can hide any execution edge bears on every dirty path
	// (or on every unbounded dirty path when unparsable, as in driverSites),
	// whatever witness reached it.
	unbounded := len(graph.unboundedDirty(paths)) > 0
	for unit := range reached {
		if !strings.HasPrefix(unit, DriverNamespace+":") {
			continue
		}
		frontier := graph.units[unit].Frontier
		if slices.Contains(frontier, FrontierDriverComputedInvocation) || unbounded && slices.Contains(frontier, FrontierDriverUnparsableFile) {
			add(unit)
		}
	}
	// This proof needs membership only, not sorted witness chains. Reuse the
	// graph's reverse edges without building or ranking a second selection.
	for len(pending) != 0 {
		caller := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		inspect(caller)
		for _, edges := range []map[string][]string{graph.dependents, graph.advisory, graph.routed} {
			for _, user := range edges[caller] {
				if !callers[user] {
					callers[user] = true
					pending = append(pending, user)
				}
			}
		}
		for _, edges := range []map[string][]string{graph.testUsers, graph.execUsers} {
			for _, user := range edges[caller] {
				inspect(user)
			}
		}
		if observer && uncertain {
			return false, true
		}
	}

	// A test that could observe the unit but will not run proves neither
	// coverage nor its absence.
	if !observer && skipped {
		return false, true
	}
	return !observer, uncertain
}

// driverSiteSelected reports whether a driver unit or one of its reverse
// dependents is selected by the plan (driverSelectable and reached).
func (graph *Graph) driverSiteSelected(id string, reached map[string]Witness) bool {
	seen := map[string]bool{id: true}
	queue := []string{id}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if _, hit := reached[current]; hit && driverSelectable(current) {
			return true
		}
		for _, dependent := range graph.dependents[current] {
			if !seen[dependent] {
				seen[dependent] = true
				queue = append(queue, dependent)
			}
		}
	}
	return false
}

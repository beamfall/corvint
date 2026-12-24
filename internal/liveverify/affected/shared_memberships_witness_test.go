// SPDX-License-Identifier: Apache-2.0

package affected_test

import (
	"context"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/affectedcheck"
)

type sharedWitnessLanguage struct{}

func (sharedWitnessLanguage) Name() string            { return "x" }
func (sharedWitnessLanguage) Owns(string) bool        { return false }
func (sharedWitnessLanguage) SharedMemberships() bool { return true }
func (sharedWitnessLanguage) Units(context.Context, string) (affected.Result, error) {
	return affected.Result{Units: []affected.Unit{
		{ID: "x:a", Sources: []string{"shared.x"}},
		{ID: "x:b", Sources: []string{"shared.x"}},
		{ID: "x:b-tests", Tests: []string{"b_test.x"}, Imports: []string{"x:b"}},
		{ID: "x:c", Sources: []string{"c.x"}},
		{ID: "x:c-tests", Tests: []string{"c_test.x"}, Imports: []string{"x:c"}},
		{ID: "x:list", Tests: []string{"list_test.x"}, ImportGraphReadsAll: true},
	}}, nil
}

// SATS-V0-791: a witness chain may start at any unit that compiles the dirty
// path, and at no other.
func TestWitnessResolvesThroughEveryOwner_SATSV0791(t *testing.T) {
	graph, err := affected.Build(context.Background(), t.TempDir(), sharedWitnessLanguage{})
	if err != nil {
		t.Fatal(err)
	}
	plan := affected.Select(graph, []string{"shared.x"})
	if len(plan.Selected) != 1 || plan.Selected[0].UnitID != "x:b-tests" || !affectedcheck.WitnessResolves(graph, plan.Selected[0]) {
		t.Fatalf("selected %+v", plan.Selected)
	}
	forged := affected.Selection{UnitID: "x:c-tests", Witness: affected.Witness{Kind: affected.WitnessDependency, DirtyPath: "shared.x", Via: []string{"x:c", "x:c-tests"}}}
	if affectedcheck.WitnessResolves(graph, forged) {
		t.Fatal("a chain from a unit that does not compile the path resolved")
	}
	for first, resolves := range map[string]bool{"x:a": true, "x:b": true, "x:c": false} {
		listed := affected.Selection{UnitID: "x:list", Witness: affected.Witness{Kind: affected.WitnessImportGraphReader, DirtyPath: "shared.x", Via: []string{first, "x:list"}}}
		if affectedcheck.WitnessResolves(graph, listed) != resolves {
			t.Errorf("an import graph chain from %s: want %v", first, resolves)
		}
	}
}

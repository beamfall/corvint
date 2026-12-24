// SPDX-License-Identifier: Apache-2.0

package appflows

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// sharedLanguage has src/shared.ts in two units, each reached by one spec,
// and one spec file that a must-run unit shares with another.
type sharedLanguage struct{ mustRunLanguage }

func (sharedLanguage) SharedMemberships() bool { return true }

func (sharedLanguage) Units(context.Context, string) (affected.Result, error) {
	return affected.Result{Units: []affected.Unit{
		{ID: "ts:a", Sources: []string{"src/a.ts", "src/shared.ts"}},
		{ID: "ts:b", Sources: []string{"src/b.ts", "src/shared.ts"}},
		{ID: "ts:both", Tests: []string{"e2e/both.spec.ts"}, Imports: []string{"ts:c"}},
		{ID: "ts:both-2", Tests: []string{"e2e/both.spec.ts"}, TestImports: []string{"ts:b"}},
		{ID: "ts:c", Sources: []string{"src/c.ts"}},
		{ID: "ts:spec-a", Tests: []string{"e2e/a.spec.ts"}, Imports: []string{"ts:a"}},
		{ID: "ts:spec-b", Tests: []string{"e2e/b.spec.ts"}, Imports: []string{"ts:b"}},
	}}, nil
}

// SATS-V0-791: a flow target is reached through every unit that owns the
// changed path and through every unit that owns the target.
func TestReachFollowsEveryOwner_SATSV0791(t *testing.T) {
	graph, err := affected.Build(context.Background(), t.TempDir(), sharedLanguage{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		changed, target string
		want            []string
	}{
		{"src/shared.ts", "e2e/a.spec.ts", []string{"src/shared.ts", "ts:a", "ts:spec-a", "e2e/a.spec.ts"}},
		{"src/shared.ts", "e2e/b.spec.ts", []string{"src/shared.ts", "ts:b", "ts:spec-b", "e2e/b.spec.ts"}},
		{"src/b.ts", "e2e/both.spec.ts", []string{"src/b.ts", "ts:b", "ts:both-2", "e2e/both.spec.ts"}},
		{"src/c.ts", "e2e/both.spec.ts", []string{"src/c.ts", "ts:c", "ts:both", "e2e/both.spec.ts"}},
		{"src/a.ts", "e2e/both.spec.ts", nil},
	} {
		changed := []string{tc.changed}
		if got := reach(graph, changedUnits(graph, changed), changed, tc.target); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s to %s: %q, want %q", tc.changed, tc.target, got, tc.want)
		}
	}

	binder := &e2eBinder{graph: graph, commands: map[string][]string{"run.mjs": {"ts:b"}}}
	binder.plan.Dirty = []string{"src/shared.ts", "src/c.ts"}
	if got := binder.reachingPaths("run.mjs"); !slices.Equal(got, []string{"src/shared.ts"}) {
		t.Errorf("paths that reach a command of the second owner: %q", got)
	}
	reviewed := func(target string) EvaluatedLink {
		return EvaluatedLink{Flow: "f", ReviewState: ReviewReviewed, Target: LinkTarget{Path: target}}
	}
	binder.links = []EvaluatedLink{reviewed("e2e/a.spec.ts")}
	if _, _, ok := binder.explained("src/shared.ts"); ok {
		t.Error("a link that reaches one owner explains the change to both")
	}
	binder.links = append(binder.links, reviewed("e2e/b.spec.ts"))
	if flow, target, ok := binder.explained("src/shared.ts"); !ok || flow != "f" || target != "e2e/a.spec.ts" {
		t.Errorf("explained through both owners: %q %q %v", flow, target, ok)
	}
}

// SATS-V0-791: a test file two units own is kept when either is must-run or
// selected.
func TestEveryOwnerKeepsATest_SATSV0791(t *testing.T) {
	graph, err := affected.Build(context.Background(), t.TempDir(), sharedLanguage{})
	if err != nil {
		t.Fatal(err)
	}
	spec := InventoryTest{TestKey: "both", Path: "e2e/both.spec.ts"}
	selector := func(must, selected map[string]bool) *e2eSelector {
		return &e2eSelector{in: E2EInput{Graph: graph}, mustRun: must, selected: selected, closure: map[string]bool{}}
	}
	second := map[string]bool{"ts:both-2": true}
	if got := selector(second, nil).reasons(spec, nil); !slices.Equal(got, []string{"declared-must-run"}) {
		t.Errorf("must-run second owner: %q", got)
	}
	if !selector(nil, second).inClosure(spec.Path) {
		t.Error("a selected second owner leaves the test outside the closure")
	}
	if got := selector(nil, nil).reasons(spec, nil); len(got) != 0 {
		t.Errorf("no owner keeps the test: %q", got)
	}
}

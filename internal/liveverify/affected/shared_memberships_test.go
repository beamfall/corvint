// SPDX-License-Identifier: Apache-2.0
package affected

import (
	"context"
	"errors"
	"slices"
	"testing"
)

// sharing is a fake plugin that lets several of its units compile one path.
type sharing struct{ fake }

func (sharing) SharedMemberships() bool { return true }

func sharedUnits() []Unit {
	return []Unit{
		{ID: "x:a", Sources: []string{"a.x", "shared.x"}},
		{ID: "x:a-tests", Tests: []string{"a_test.x"}, Imports: []string{"x:a"}},
		{ID: "x:b", Sources: []string{"b.x", "shared.x"}},
		{ID: "x:b-tests", Tests: []string{"b_test.x"}, Imports: []string{"x:b"}},
		{ID: "x:c", Sources: []string{"c.x"}},
		{ID: "x:c-tests", Tests: []string{"c_test.x"}, Imports: []string{"x:c"}},
	}
}

func selectedUnits(plan Plan) []string {
	ids := []string{}
	for _, selection := range plan.Selected {
		ids = append(ids, selection.UnitID)
	}
	slices.Sort(ids)
	return ids
}

// SATS-V0-790, SATS-V0-791: a path two units compile belongs to both, so a
// change to it selects the tests of both and not those of a third unit, while
// a change to a file only one of them compiles selects that one's tests.
func TestSharedPathSelectsTheTestsOfEveryUnit_SATSV0791(t *testing.T) {
	graph, err := Build(context.Background(), t.TempDir(), sharing{fake{name: "x", units: sharedUnits()}})
	if err != nil {
		t.Fatal(err)
	}
	if owners := graph.OwnersOf("shared.x"); !slices.Equal(owners, []string{"x:a", "x:b"}) {
		t.Errorf("owners of the shared path %q", owners)
	}
	if owners := graph.OwnersOf("none.x"); owners != nil {
		t.Errorf("owners of a path no unit declares %q", owners)
	}
	for dirty, want := range map[string][]string{
		"shared.x": {"x:a-tests", "x:b-tests"},
		"a.x":      {"x:a-tests"},
		"b.x":      {"x:b-tests"},
		"c.x":      {"x:c-tests"},
	} {
		plan := Select(graph, []string{dirty})
		if got := selectedUnits(plan); !slices.Equal(got, want) || len(plan.Unknown) != 0 {
			t.Errorf("changing %s selected %q, want %q; unknown %+v", dirty, got, want, plan.Unknown)
		}
		for _, selection := range plan.Selected {
			if witness := selection.Witness; witness.DirtyPath != dirty || witness.Via[0] != selection.UnitID[:3] {
				t.Errorf("changing %s: %s has witness %+v", dirty, selection.UnitID, witness)
			}
		}
	}
}

// SATS-V0-791: a test file two test units run selects both of them.
func TestSharedTestFileSelectsEveryTestUnit_SATSV0791(t *testing.T) {
	graph, err := Build(context.Background(), t.TempDir(), sharing{fake{name: "x", units: []Unit{
		{ID: "x:mac", Tests: []string{"shared_test.x"}},
		{ID: "x:phone", Tests: []string{"shared_test.x"}},
		{ID: "x:third", Tests: []string{"third_test.x"}},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	plan := Select(graph, []string{"shared_test.x"})
	if got := selectedUnits(plan); !slices.Equal(got, []string{"x:mac", "x:phone"}) {
		t.Fatalf("selected %q", got)
	}
	for _, selection := range plan.Selected {
		if selection.Witness.Kind != WitnessDirectTest {
			t.Errorf("%s: %+v", selection.UnitID, selection.Witness)
		}
	}
}

// SATS-V0-791: an edge another unit declares by path or by caller file joins
// every unit that compiles the file.
func TestSharedPathKeepsEdgesOfEveryUnit_SATSV0791(t *testing.T) {
	units := append(sharedUnits(),
		Unit{ID: "x:named", Tests: []string{"named_test.x"}, PathImports: []string{"shared.x"}},
		Unit{ID: "x:tool", Sources: []string{"tool.x"}, Callers: []string{"shared.x"}},
		Unit{ID: "x:kit", Sources: []string{"kit/kit.x", "kit/shared.x"}},
		Unit{ID: "x:kit2", Sources: []string{"kit/shared.x", "kit2.x"}},
		Unit{ID: "x:below", Tests: []string{"below_test.x"}, PathImports: []string{"kit/..."}})
	graph, err := Build(context.Background(), t.TempDir(), sharing{fake{name: "x", units: units}})
	if err != nil {
		t.Fatal(err)
	}
	for dirty, want := range map[string][]string{
		"a.x":    {"x:a-tests", "x:named"},
		"b.x":    {"x:b-tests", "x:named"},
		"tool.x": {"x:a-tests", "x:b-tests", "x:named"},
		"kit2.x": {"x:below"},
	} {
		if got := selectedUnits(Select(graph, []string{dirty})); !slices.Equal(got, want) {
			t.Errorf("changing %s selected %q, want %q", dirty, got, want)
		}
	}
}

// SATS-V0-791: a test of one owner observes the changed file, so an owner
// without a test is uncovered only when no owner has one. That test sees
// nothing of a file the other owner alone compiles.
func TestSharedPathIsCoveredByATestOfAnyOwner_SATSV0791(t *testing.T) {
	without := func(ids ...string) []Unit {
		return slices.DeleteFunc(sharedUnits(), func(unit Unit) bool { return slices.Contains(ids, unit.ID) })
	}
	source := func(id string, paths ...string) Unit { return Unit{ID: id, Sources: paths} }
	for _, test := range []struct {
		units                      []Unit
		dirty, selected, uncovered []string
	}{
		{without("x:b-tests"), []string{"shared.x"}, []string{"x:a-tests"}, nil},
		{without("x:a-tests", "x:b-tests"), []string{"shared.x"}, nil, []string{"x:a", "x:b"}},
		{without("x:b-tests"), []string{"b.x", "shared.x"}, []string{"x:a-tests"}, []string{"x:b"}},
		{without("x:b-tests"), []string{"shared.x", "a.x"}, []string{"x:a-tests"}, nil},
		{append(without("x:a-tests", "x:b-tests"), Unit{ID: "x:reader", Tests: []string{"r_test.x"}, PathTokens: []string{"shared.x"}}),
			[]string{"b.x", "shared.x"}, []string{"x:reader"}, []string{"x:b"}},
		// x:b compiles both dirty files; the test of x:a observes the second.
		{[]Unit{source("x:a", "two.x"), {ID: "x:a-tests", Tests: []string{"a_test.x"}, Imports: []string{"x:a"}},
			source("x:b", "one.x", "two.x"), source("x:c", "one.x")},
			[]string{"one.x", "two.x"}, []string{"x:a-tests"}, []string{"x:c"}},
		// A reader of the second file bears the witness of an unrelated one.
		{[]Unit{source("x:a", "one.x", "two.x"), source("x:b", "one.x", "two.x"),
			{ID: "x:reader", Tests: []string{"r_test.x"}, PathTokens: []string{"another.x", "two.x"}}},
			[]string{"another.x", "one.x", "two.x"}, []string{"x:reader"}, nil},
	} {
		graph, err := Build(context.Background(), t.TempDir(), sharing{fake{name: "x", units: test.units}})
		if err != nil {
			t.Fatal(err)
		}
		plan := Select(graph, test.dirty)
		var uncovered []string
		for _, entry := range plan.Uncovered {
			uncovered = append(uncovered, entry.Detail)
		}
		if got := selectedUnits(plan); !slices.Equal(got, test.selected) || !slices.Equal(uncovered, test.uncovered) {
			t.Errorf("changing %q selected %q, uncovered %q, want %q and %q", test.dirty, got, uncovered, test.selected, test.uncovered)
		}
	}
}

// SATS-V0-790: only a plugin that declares shared memberships may repeat a
// path, never a path of another plugin, and no unit its own.
func TestSharedPathNeedsTheDeclaration_SATSV0790(t *testing.T) {
	everything := func(string) bool { return true }
	x := fake{name: "x", units: sharedUnits()}
	y := fake{name: "y", owns: everything, units: []Unit{{ID: "y:other", Sources: []string{"shared.x"}}}}
	for name, languages := range map[string][]Language{
		"no declaration": {x},
		"one unit twice": {sharing{fake{name: "x", units: []Unit{{ID: "x:a", Sources: []string{"a.x"}, Tests: []string{"a.x"}}}}}},
		"other plugin":   {sharing{fake{name: "x", units: []Unit{{ID: "x:a", Sources: []string{"shared.x"}}}}}, sharing{y}},
	} {
		if _, err := Build(context.Background(), t.TempDir(), languages...); !errors.Is(err, ErrDuplicateOwner) {
			t.Errorf("%s: %v, want %v", name, err, ErrDuplicateOwner)
		}
	}
}

// SATS-V0-791: a test-less reader of a shared path is followed to its callers'
// tests when any owner of the path has no test, whichever owner is first.
func TestReaderOfASharedPathIsFollowed_SATSV0791(t *testing.T) {
	for _, untested := range []string{"x:a-tests", "x:b-tests"} {
		units := slices.DeleteFunc(sharedUnits(), func(unit Unit) bool { return unit.ID == untested })
		units = append(units, Unit{ID: "x:reader", Sources: []string{"reader.x"}, PathTokens: []string{"shared.x"}},
			Unit{ID: "x:reader-tests", Tests: []string{"reader_test.x"}, Imports: []string{"x:reader"}})
		graph, err := Build(context.Background(), t.TempDir(), sharing{fake{name: "x", units: units}})
		if err != nil {
			t.Fatal(err)
		}
		if got := selectedUnits(Select(graph, []string{"shared.x"})); !slices.Contains(got, "x:reader-tests") {
			t.Errorf("without %s selected %q", untested, got)
		}
	}
}

// SATS-V0-791: the drivers that run a shared path are those that run any of
// its units, each once.
func TestDriversRunEveryOwnerOfASharedPath_SATSV0791(t *testing.T) {
	driver := func(name string, imports ...string) Unit {
		return Unit{ID: DriverNamespace + ":" + name, Sources: []string{name + ".mk"}, PathImports: imports}
	}
	graph, err := Build(context.Background(), t.TempDir(), sharing{fake{name: "x", units: sharedUnits()}},
		fake{name: DriverNamespace, units: []Unit{driver("a", "a.x"), driver("b", "b.x"), driver("both", "none/...", "shared.x"), driver("c", "c.x")}})
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string][]string{
		"shared.x": {"driver:a", "driver:b", "driver:both"},
		"a.x":      {"driver:a", "driver:both"},
		"b.x":      {"driver:b", "driver:both"},
		"none.x":   nil,
	} {
		if got := graph.DriversRunning(path); !slices.Equal(got, want) {
			t.Errorf("drivers running %s %q, want %q", path, got, want)
		}
	}
}

// directedSharing is a sharing plugin whose site entries are outbound.
type directedSharing struct{ sharing }

func (directedSharing) FrontierDirection(string) string { return FrontierOutbound }

// SATS-V0-790: a frontier site in a path several units declare is located in
// none of them, so its entry stays open and may name any path.
func TestSiteInASharedPathStaysOpen_SATSV0790(t *testing.T) {
	graph, err := Build(context.Background(), t.TempDir(), directedSharing{sharing{fake{name: "x", units: sharedUnits()}}})
	if err != nil {
		t.Fatal(err)
	}
	reached := map[string]Witness{"x:a": {}}
	followed := map[string]bool{"x:a": true}
	for entry, located := range map[string]bool{"x:site:a.x": true, "x:site:shared.x": false} {
		if units, got := graph.frontierSiteUnits("x", entry); got != located {
			t.Errorf("%s located %v in %q", entry, got, units)
		}
		if verdict := graph.frontierEntryVerdict("x", entry, nil, reached, followed, []string{"c.x"}, false); verdict.closed != located {
			t.Errorf("%s: verdict %+v", entry, verdict)
		}
		if named := graph.entryNamesAny("x", entry, splitPaths([]string{"c.x"})); named == located {
			t.Errorf("%s names an unrelated path: %v", entry, named)
		}
	}
}

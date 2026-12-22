// SPDX-License-Identifier: Apache-2.0
package affected_test

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/golang"
)

// assertSamePartial requires a partial graph derived from FULL to be the one
// BuildPartial reads from the sources: canonical body, every unit and the
// plans over several dirty sets.
func assertSamePartial(t *testing.T, root string, full *affected.Graph) {
	t.Helper()
	ctx := context.Background()
	want, err := affected.BuildPartial(ctx, root, golang.New())
	if err != nil {
		t.Fatal(err)
	}
	before := full.Digest()
	got, err := full.Partial(ctx, root, golang.New())
	if err != nil {
		t.Fatal(err)
	}
	wantBody, _ := want.Canonical()
	gotBody, _ := got.Canonical()
	if want.Digest() != got.Digest() || !bytes.Equal(wantBody, gotBody) {
		t.Fatalf("derived partial graph differs:\n%s\n%s", gotBody, wantBody)
	}
	if !slices.Equal(want.UnitIDs(), got.UnitIDs()) || len(want.UnitIDs()) == 0 {
		t.Fatalf("units %v, want %v", got.UnitIDs(), want.UnitIDs())
	}
	for _, id := range want.UnitIDs() {
		wantUnit, _ := want.Unit(id)
		gotUnit, _ := got.Unit(id)
		if !reflect.DeepEqual(wantUnit, gotUnit) {
			t.Fatalf("unit %s: derived %#v, fresh %#v", id, gotUnit, wantUnit)
		}
	}
	for _, dirty := range [][]string{nil, {"core/core.go"}, {"guard/guard_test.go"}, {"cmd/a.txt"}, {"README.unowned"}, {"web/core.mjs"}} {
		if wantPlan, gotPlan := affected.Select(want, dirty), affected.Select(got, dirty); !reflect.DeepEqual(wantPlan, gotPlan) {
			t.Fatalf("plan over %v differs:\nderived %#v\nfresh   %#v", dirty, gotPlan, wantPlan)
		}
	}
	if full.Digest() != before {
		t.Fatal("deriving a partial graph changed the full one")
	}
}

// AFP-V0-9952: a full graph, freshly built or restored from the cache,
// yields the partial graph the sources yield, read-scope trees included.
func TestAFPV09952PartialGraphFromAnObservationIsTheFreshOne(t *testing.T) {
	pinnable(t)
	root := graphCacheFixture(t)
	files := map[string]string{"cmd/a.txt": "ordinary\n"}
	for name, file := range treeGuardFiles(`{"reason":"guard/guard_test.go reads cmd/","contentPredicate":"forbidden","samples":["import forbidden"]}`) {
		if name != "go.mod" {
			files[name] = string(file.Data)
		}
	}
	writeCacheFixture(t, root, files)
	dir := filepath.Join(t.TempDir(), "cache")
	for _, hit := range []bool{false, true} {
		graph, outcome := buildCached(t, root, dir, graphCacheIdentity)
		if outcome.Hit != hit {
			t.Fatalf("cache hit %v, want %v: %+v", outcome.Hit, hit, outcome)
		}
		trees := 0
		for _, id := range graph.UnitIDs() {
			if unit, _ := graph.Unit(id); len(unit.ReadScopeTrees) != 0 {
				trees++
			}
		}
		if trees == 0 {
			t.Fatal("the fixture declares no read-scope tree")
		}
		assertSamePartial(t, root, graph)
		assertSamePartial(t, root, graph)
		assertSameGraph(t, root, graph)
	}
}

// AFP-V0-9952: only the observed root and plugins may be derived from.
func TestAFPV09952PartialRefusesWhatItDidNotObserve(t *testing.T) {
	root := t.TempDir()
	writeCacheFixture(t, root, map[string]string{"go.mod": "module example.test/m\n\ngo 1.27\n", "a/a.go": "package a\n"})
	ctx := context.Background()
	graph, err := affected.Build(ctx, root, golang.New())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := graph.Partial(ctx, t.TempDir(), golang.New()); !errors.Is(err, affected.ErrNotObserved) {
		t.Fatalf("another root: %v", err)
	}
	if _, err := graph.Partial(ctx, root, allLanguages()...); !errors.Is(err, affected.ErrNotObserved) {
		t.Fatalf("unobserved plugins: %v", err)
	}
	memory, err := affected.BuildFS(treeGuardFiles(`"cmd/"`), golang.New())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := memory.Partial(ctx, "", golang.New()); !errors.Is(err, affected.ErrNotObserved) {
		t.Fatalf("a graph without a disk root: %v", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := graph.Partial(cancelled, root, golang.New()); !errors.Is(err, context.Canceled) {
		t.Fatalf("a cancelled derivation: %v", err)
	}
}

// observedLanguage is a plugin whose observation the test times and fails.
type observedLanguage struct {
	name    string
	observe func(context.Context) (affected.Result, error)
}

func (language observedLanguage) Name() string { return language.name }
func (language observedLanguage) Owns(file string) bool {
	return strings.HasSuffix(file, "."+language.name)
}
func (language observedLanguage) Units(ctx context.Context, _ string) (affected.Result, error) {
	return language.observe(ctx)
}

// AFP-V0-9954: observations that finish in the reverse order build the graph
// that observing them one after another builds.
func TestAFPV09954ObservationsBesideEachOtherBuildTheSameGraph(t *testing.T) {
	root := t.TempDir()
	languages := func(delay bool) []affected.Language {
		var list []affected.Language
		for index, name := range []string{"aa", "bb", "cc", "dd", "ee", "ff"} {
			list = append(list, observedLanguage{name, func(context.Context) (affected.Result, error) {
				if delay {
					time.Sleep(time.Duration(6-index) * 5 * time.Millisecond)
				}
				return affected.Result{
					Units:    []affected.Unit{{ID: name + ":u", Sources: []string{"u/x." + name}}},
					Frontier: []string{name + "-frontier"},
				}, nil
			}})
		}
		return list
	}
	delayed, err := affected.Build(context.Background(), root, languages(true)...)
	if err != nil {
		t.Fatal(err)
	}
	previous := runtime.GOMAXPROCS(1)
	serial, err := affected.Build(context.Background(), root, languages(false)...)
	runtime.GOMAXPROCS(previous)
	if err != nil {
		t.Fatal(err)
	}
	wantBody, _ := serial.Canonical()
	gotBody, _ := delayed.Canonical()
	if len(serial.UnitIDs()) != 6 || serial.Digest() != delayed.Digest() || !bytes.Equal(wantBody, gotBody) {
		t.Fatalf("graphs differ:\n%s\n%s", gotBody, wantBody)
	}
}

// AFP-V0-9954: the first failure in plugin order is the one reported, however
// late it arrives, and no observation outlives its build.
func TestAFPV09954FirstFailureInPluginOrderAndNoObservationOutlivesTheBuild(t *testing.T) {
	early, late := errors.New("early plugin"), errors.New("late plugin")
	var running atomic.Int64
	language := func(name string, delay time.Duration, failure error) affected.Language {
		return observedLanguage{name, func(context.Context) (affected.Result, error) {
			running.Add(1)
			defer running.Add(-1)
			time.Sleep(delay)
			return affected.Result{}, failure
		}}
	}
	_, err := affected.Build(context.Background(), t.TempDir(),
		language("aa", 0, nil), language("bb", 30*time.Millisecond, early), language("cc", 0, late),
		language("dd", 60*time.Millisecond, nil), language("ee", 60*time.Millisecond, nil))
	if !errors.Is(err, early) || errors.Is(err, late) {
		t.Fatalf("reported %v, want the earlier plugin's failure", err)
	}
	if left := running.Load(); left != 0 {
		t.Fatalf("%d observations outlived the build", left)
	}
	ctx, cancel := context.WithCancel(context.Background())
	_, err = affected.Build(ctx, t.TempDir(), observedLanguage{"aa", func(ctx context.Context) (affected.Result, error) {
		cancel()
		return affected.Result{}, nil
	}}, language("bb", 10*time.Millisecond, nil))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("a build cancelled during an observation: %v", err)
	}
	if left := running.Load(); left != 0 {
		t.Fatalf("%d observations outlived the cancelled build", left)
	}
}

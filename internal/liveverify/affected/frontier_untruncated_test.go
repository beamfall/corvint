// SPDX-License-Identifier: Apache-2.0

package affected

import (
	"fmt"
	"slices"
	"testing"
)

// V1-5651: Frontier names a bounded number of sites per reason and counts the rest; the accessor
// names them all, with those a unit carries, and says when a plugin did not record what it counted.
func TestUntruncatedFrontier_V15651(t *testing.T) {
	var recorded []string
	for i := range 40 {
		recorded = append(recorded, fmt.Sprintf("a.x:%d `./m%02d`", i+1, i))
	}
	language := directed{reaching: reaching{fake: fake{name: "x",
		units: []Unit{{ID: "x:a", Sources: []string{"a.x"}}, {ID: "x:b", Sources: []string{"b.x"}, Frontier: []string{"x:import:b.x:7 `./own`"}}},
		frontier: []string{
			"x:bare",
			"x:import:a.x:1 `./m00`",
			"x:import:+39",
			"x:runner:b.x",
			"x:uncounted:+3",
		}}},
		sites: map[string][]string{"x:import": recorded}}
	graph, err := Build(t.Context(), t.TempDir(), language)
	if err != nil {
		t.Fatal(err)
	}
	digest := graph.Digest()
	want := []FrontierSite{{Reason: "x:bare"}}
	for i := range 40 {
		want = append(want, FrontierSite{Reason: "x:import", File: "a.x", Token: fmt.Sprintf("./m%02d", i)})
	}
	want = append(want, FrontierSite{Reason: "x:import", File: "b.x", Token: "./own"},
		FrontierSite{Reason: "x:runner", File: "b.x"}, FrontierSite{Reason: "x:uncounted", More: true})
	if got := graph.UntruncatedFrontier(); !slices.Equal(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
	if !slices.Contains(graph.Frontier(), "x:import:+39") || graph.Digest() != digest {
		t.Fatalf("the bounded frontier or the digest changed: %v", graph.Frontier())
	}
}

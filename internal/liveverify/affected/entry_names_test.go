// SPDX-License-Identifier: Apache-2.0
package affected

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// entryNamesAnyOracle is entryNamesAny before its tokens and dirty paths were
// split once: one split of the token and of the path for each comparison.
func entryNamesAnyOracle(graph *Graph, name, entry string, dirty []string) bool {
	sites := graph.frontierEntrySites(name, entry)
	if len(sites) == 0 {
		return true
	}
	for _, site := range sites {
		file := graph.siteFile(site)
		id, owned := graph.owner[file]
		if !owned || graph.units[id].PathTokensBounded {
			return true
		}
		tokens := slices.Clone(graph.units[id].PathTokens)
		if _, token, found := strings.Cut(site, "`"); found {
			if token, _, closed := strings.Cut(token, "`"); closed {
				tokens = append(tokens, token)
			}
		}
		for _, path := range dirty {
			if path == file {
				return true
			}
			for _, token := range tokens {
				if namesPathOracle(token, strings.Split(path, "/"), false) {
					return true
				}
			}
		}
	}
	return false
}

// AZU-V1-960: splitting tokens and dirty paths once changes no answer, for a
// located site, a displayed token, an overflow entry, an unowned or bounded
// site, and a graph with or without its prepared index.
func TestEntryNamesAnyMatchesPerTokenSplit_AZUV1960(t *testing.T) {
	random := rand.New(rand.NewPCG(5, 11))
	words := []string{"docs", "a", "b", "guide.md", "x.json", "lib", parentDir, ".", ""}
	name := func() string {
		parts := make([]string, 1+random.IntN(4))
		for i := range parts {
			parts[i] = words[random.IntN(len(words))]
		}
		return strings.Join(parts, "/")
	}
	yes, no := 0, 0
	for round := range 3000 {
		graph := &Graph{units: map[string]Unit{}, owner: map[string]string{}, frontierSitesBy: map[string]map[string][]string{"x": {}}}
		var sites []string
		for i := range 4 {
			id, file := fmt.Sprintf("x:%d", i), fmt.Sprintf("u/%d.x", i)
			unit := Unit{ID: id, Sources: []string{file}, PathTokensBounded: random.IntN(12) == 0}
			for range random.IntN(4) {
				unit.PathTokens = append(unit.PathTokens, name())
			}
			graph.units[id] = unit
			graph.order = append(graph.order, id)
			if random.IntN(12) != 0 {
				graph.owner[file] = id
			}
			site := file
			if random.IntN(3) == 0 {
				site += ":3 `" + name() + "`"
			}
			sites = append(sites, site)
		}
		if round%2 == 0 {
			graph.tokens = graph.splitPathTokens()
		}
		graph.frontierSitesBy["x"]["X:REASON"] = sites[:random.IntN(5)]
		dirty := []string{name(), name()}
		if random.IntN(8) == 0 {
			dirty = append(dirty, fmt.Sprintf("u/%d.x", random.IntN(4)))
		}
		for _, entry := range []string{"X:REASON", "X:REASON:" + sites[0], "X:REASON:+3"} {
			got, want := graph.entryNamesAny("x", entry, splitPaths(dirty)), entryNamesAnyOracle(graph, "x", entry, dirty)
			if got != want {
				t.Fatalf("entry %q, sites %q, dirty %q: got %v, want %v", entry, sites, dirty, got, want)
			}
			if want {
				yes++
			} else {
				no++
			}
		}
	}
	if yes < 500 || no < 500 {
		t.Fatalf("the cases do not exercise both answers: %d yes, %d no", yes, no)
	}
}

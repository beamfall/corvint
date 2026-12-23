// SPDX-License-Identifier: Apache-2.0

package affected

import (
	"cmp"
	"slices"
	"strings"
)

// FrontierSite is one place a plugin could not resolve: the reason, and the file and backquoted
// token of the site the plugin named, each empty when it named none.
type FrontierSite struct {
	Reason string
	File   string
	Token  string
	// More is set on the one entry that stands for sites the plugin counted but did not record, so
	// the list is known to be incomplete for the reason.
	More bool
}

// UntruncatedFrontier lists every site no plugin could resolve exactly, sorted and unique: the
// plugin-wide sites, each `reason:+N` entry of Frontier replaced by the sites its plugin recorded
// (Result.FrontierSites), and the sites of each unit, which Frontier leaves to the unit. It is read
// from what the graph already holds: no plan, digest or serialized form carries it.
func (graph *Graph) UntruncatedFrontier() []FrontierSite {
	var sites []FrontierSite
	add := func(name, entry string) {
		fields := strings.SplitN(entry, ":", 3)
		if len(fields) < 3 {
			sites = append(sites, FrontierSite{Reason: entry})
			return
		}
		reason := fields[0] + ":" + fields[1]
		located := graph.frontierEntrySites(name, entry)
		if len(located) == 0 {
			sites = append(sites, FrontierSite{Reason: reason, More: strings.HasPrefix(fields[2], "+")})
		}
		for _, site := range located {
			file := graph.siteFile(site)
			token := ""
			if file != site && strings.HasSuffix(site, "`") {
				_, token, _ = strings.Cut(strings.TrimSuffix(site[len(file):], "`"), " `")
			}
			sites = append(sites, FrontierSite{Reason: reason, File: file, Token: token})
		}
	}
	for _, name := range graph.languages {
		for _, entry := range graph.frontierBy[name] {
			add(name, entry)
		}
	}
	for id, unit := range graph.units {
		// The frontier of a promoted unit is already plugin-wide.
		if !graph.promoted[id] {
			name, _, _ := strings.Cut(id, ":")
			for _, entry := range unit.Frontier {
				add(name, entry)
			}
		}
	}
	slices.SortFunc(sites, func(a, b FrontierSite) int {
		more := 0
		if a.More != b.More {
			more = 1
			if b.More {
				more = -1
			}
		}
		return cmp.Or(strings.Compare(a.Reason, b.Reason), strings.Compare(a.File, b.File), strings.Compare(a.Token, b.Token), more)
	})
	return slices.Compact(sites)
}

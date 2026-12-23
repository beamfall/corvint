// SPDX-License-Identifier: Apache-2.0

package appflows

import (
	"context"
	"path"
	"slices"
	"strings"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/typescript"
)

// ImpactImportTargetUnowned is the graph unknown reason of a file with no owning unit that code
// under a link target imports: its own imports are unknown, so a changed path may reach the flow
// through it (AFL-V1-007).
const ImpactImportTargetUnowned = "IMPORT_TARGET_UNOWNED"

// leafExtensions are the file types that import no source file, so an unresolved import of one
// hides no reach. Every other type, an unknown one included, may import code.
var leafExtensions = strings.Fields(`
	.json .json5 .jsonc .yaml .yml .toml .txt .csv .xml .graphql .gql .sql .proto
	.css .scss .sass .less .styl .pcss
	.svg .png .jpg .jpeg .gif .webp .avif .ico .bmp .pdf
	.woff .woff2 .ttf .otf .eot .mp3 .mp4 .webm .wav .ogg .flac .m4a .mov
	.wasm .node .glsl .vert .frag .wgsl .map .snap`)

// importGaps finds the files with no owning unit that code below a walk's start imports. The graph
// holds no edge for such an import, so a walk that meets one is incomplete.
type importGaps struct {
	graph *affected.Graph
	// sites are the unresolved imports by importing file.
	sites map[string][]string
	// list gives the repository's files, read once and only when a walk meets an unresolved import.
	list   func() ([]string, error)
	listed bool
	files  []string
	err    error
}

// revisionFiles lists the files of rev.
func revisionFiles(ctx context.Context, root, rev string) func() ([]string, error) {
	return func() ([]string, error) {
		out, err := git(ctx, root, "ls-tree", "-r", "-z", "--name-only", "--full-tree", "--end-of-options", rev)
		if err != nil {
			return nil, err
		}
		return strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00"), nil
	}
}

// newImportGaps reads the unresolved imports of graph; list gives the files they may name.
func newImportGaps(graph *affected.Graph, list func() ([]string, error)) *importGaps {
	g := &importGaps{graph: graph, sites: map[string][]string{}, list: list}
	if graph == nil {
		return g
	}
	for _, site := range graph.UntruncatedFrontier() {
		switch site.Reason {
		case typescript.FrontierUnresolvedImport, typescript.FrontierPathAlias, typescript.FrontierBareImportUndeclared:
			if site.File != "" && site.Token != "" {
				g.sites[site.File] = append(g.sites[site.File], site.Token)
			}
		}
	}
	return g
}

// below lists, sorted, `<file> imported by <importer>` for each file with no owning unit that the
// code reached forward from the targets imports; nil when the walk is complete.
func (g *importGaps) below(targets ...string) []string {
	if len(g.sites) == 0 {
		return nil
	}
	type step struct {
		id       string
		fromTest bool
	}
	var queue []step
	seen := map[step]bool{}
	visit := func(s step) {
		if !seen[s] {
			seen[s] = true
			queue = append(queue, s)
		}
	}
	for _, target := range targets {
		if id, owned := g.graph.OwnerOf(target); owned {
			unit, _ := g.graph.Unit(id)
			visit(step{id, slices.Contains(unit.Tests, target)})
		}
	}
	var gaps []string
	for ; len(queue) != 0; queue = queue[1:] {
		unit, _ := g.graph.Unit(queue[0].id)
		for _, importer := range append(slices.Clone(unit.Sources), unit.Tests...) {
			for _, specifier := range g.sites[importer] {
				for _, file := range g.unowned(importer, specifier) {
					gaps = append(gaps, file+" imported by "+importer)
				}
			}
		}
		for _, next := range forward(unit, queue[0].fromTest) {
			visit(step{id: next})
		}
	}
	return sortedSet(gaps)
}

// unowned lists the files with no owning unit that specifier, written in importer, may name. A
// relative one names its path, that path with an extension, or an index file below it. An
// alias's root is not known here, so any file whose path ends in what follows the alias counts.
// When the files cannot be listed, the specifier itself is the answer.
func (g *importGaps) unowned(importer, specifier string) []string {
	specifier, _, _ = strings.Cut(specifier, "?")
	if slices.Contains(leafExtensions, strings.ToLower(path.Ext(specifier))) {
		return nil
	}
	relative := strings.HasPrefix(specifier, ".")
	name := path.Join(path.Dir(importer), specifier)
	if !relative {
		_, rest, nested := strings.Cut(specifier, "/")
		if !nested {
			rest = strings.TrimLeft(specifier, "@~#$")
		}
		name = path.Clean(rest)
	}
	if name == "" || name == "." {
		return nil
	}
	if !g.listed {
		g.listed = true
		g.files, g.err = g.list()
	}
	if g.err != nil {
		return []string{specifier}
	}
	var found []string
	for _, file := range g.files {
		if slices.Contains(leafExtensions, strings.ToLower(path.Ext(file))) {
			continue
		}
		if _, owned := g.graph.OwnerOf(file); owned {
			continue
		}
		stem := strings.TrimSuffix(file, path.Ext(file))
		if slices.ContainsFunc([]string{file, stem, strings.TrimSuffix(stem, "/index")}, func(candidate string) bool {
			return candidate == name || !relative && strings.HasSuffix(candidate, "/"+name)
		}) {
			found = append(found, file)
		}
	}
	return found
}

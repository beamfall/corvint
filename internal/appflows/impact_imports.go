// SPDX-License-Identifier: Apache-2.0

package appflows

import (
	"context"
	"path"
	"slices"
	"strings"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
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

// inertFile reports a file of a package directory that no import of the package loads: a dotfile,
// one with no extension, or a document, lock, log or shell file.
func inertFile(file string) bool {
	base := path.Base(file)
	return base[0] == '.' || slices.Contains([]string{"", ".md", ".lock", ".log", ".sh"}, strings.ToLower(path.Ext(base)))
}

func leafFile(file string) bool {
	return slices.Contains(leafExtensions, strings.ToLower(path.Ext(file)))
}

// importGaps follows the imports the graph may hold no edge for (affected.OpenImport), so a walk
// that ends at one is known to be incomplete.
type importGaps struct {
	graph *affected.Graph
	// list gives the repository's files, read once and only when a walk meets an open import.
	list   func() ([]string, error)
	listed bool
	err    error
	files  []string
	// named holds the files by each name an import may give them: the path, the path less its
	// extension, and the directory of an index file.
	named map[string][]string
	// suffixes holds the files that may import code by each trailing part of those names, for an
	// import whose root is unknown.
	suffixes map[string][]string
	// platforms holds the files that may import code by their name less a platform or other middle
	// part, as Cart for Cart.ios.tsx.
	platforms map[string][]string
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

func newImportGaps(graph *affected.Graph, list func() ([]string, error)) *importGaps {
	return &importGaps{graph: graph, list: list}
}

// below lists, sorted, why the reach of the targets is not resolved, as `<import> imported by
// <file>` or `computed import in <file>`, for each import in the code reached forward from them that
// may load a file outside the walk: one with no owning unit, one no proof settles, or a module that
// reaches a changed unit only through such an import. It is nil when the walk is complete.
func (g *importGaps) below(changedBy map[string]string, targets ...string) []string {
	if g.graph == nil {
		return nil
	}
	type step struct {
		id       string
		fromTest bool
		// via is the open import that led out of the graph's edges, empty while within them.
		via string
	}
	var edges, open []step
	for _, target := range targets {
		if id, owned := g.graph.OwnerOf(target); owned {
			unit, _ := g.graph.Unit(id)
			edges = append(edges, step{id: id, fromTest: slices.Contains(unit.Tests, target)})
		}
	}
	type visit struct {
		id       string
		fromTest bool
	}
	seen, units := map[visit]bool{}, map[string]bool{}
	var gaps []string
	// Every unit the graph's own edges reach comes first, so only one they miss counts as led to by
	// an open import.
	for len(edges)+len(open) != 0 {
		queue := &edges
		if len(edges) == 0 {
			queue = &open
		}
		at := (*queue)[0]
		*queue = (*queue)[1:]
		if seen[visit{at.id, at.fromTest}] {
			continue
		}
		seen[visit{at.id, at.fromTest}] = true
		unit, _ := g.graph.Unit(at.id)
		if at.via != "" && changedBy[at.id] != "" && !units[at.id] {
			gaps = append(gaps, at.via)
		}
		if !units[at.id] {
			units[at.id] = true
			for _, importer := range append(slices.Clone(unit.Sources), unit.Tests...) {
				for _, one := range g.graph.OpenImports(importer) {
					names, owned := g.load(one)
					for _, name := range names {
						if name == "" {
							gaps = append(gaps, "computed import in "+importer)
							continue
						}
						gaps = append(gaps, name+" imported by "+importer)
					}
					for _, file := range owned {
						id, _ := g.graph.OwnerOf(file)
						open = append(open, step{id: id, via: file + " imported by " + importer})
					}
				}
			}
		}
		for _, next := range forward(unit, at.fromTest) {
			following := step{id: next, via: at.via}
			if at.via == "" {
				edges = append(edges, following)
			} else {
				open = append(open, following)
			}
		}
	}
	return sortedSet(gaps)
}

// load resolves one open import against the repository's files. unknown names what it may load that
// no unit owns: each such file or directory, or the specifier itself when nothing settles the
// import; an empty name stands for a computed one. owned lists the modules it names that have an
// owner. Files that import no code are left out, so both are empty for an import of one.
func (g *importGaps) load(one affected.OpenImport) (unknown, owned []string) {
	if one.Specifier == "" {
		return []string{""}, nil
	}
	g.read()
	if g.err != nil {
		return []string{one.Specifier}, nil
	}
	settled := false
	for _, name := range one.Paths {
		files := g.at(name)
		settled = settled || len(files) != 0
		for _, file := range files {
			if _, ok := g.graph.OwnerOf(file); ok {
				owned = append(owned, file)
			} else if !leafFile(file) {
				unknown = append(unknown, file)
			}
		}
		if len(files) == 0 && len(g.named[path.Join(name, "package.json")]) != 0 {
			settled = true
			unknown = append(unknown, g.directory(name, true)...)
		}
	}
	for _, directory := range one.Directories {
		unknown = append(unknown, g.directory(directory, false)...)
	}
	if !one.Unproved || settled {
		return unknown, owned
	}
	files := g.ending(one.Specifier)
	if len(files) == 0 && leafFile(one.Specifier) {
		return unknown, owned
	}
	files = slices.DeleteFunc(slices.Clone(files), func(file string) bool {
		_, ok := g.graph.OwnerOf(file)
		return ok
	})
	if len(files) == 0 {
		files = []string{one.Specifier}
	}
	return append(unknown, files...), owned
}

// read lists the files once and indexes them by name.
func (g *importGaps) read() {
	if g.listed {
		return
	}
	g.listed = true
	g.named, g.suffixes, g.platforms = map[string][]string{}, map[string][]string{}, map[string][]string{}
	g.files, g.err = g.list()
	for _, file := range g.files {
		stem := strings.TrimSuffix(file, path.Ext(file))
		if middle := path.Ext(stem); middle != "" && path.Base(stem) != middle && !leafFile(file) && !slices.Contains(roleParts, middle) {
			for _, name := range importNames(stem) {
				if name != stem {
					g.platforms[name] = append(g.platforms[name], file)
				}
			}
		}
		for _, name := range importNames(file) {
			g.named[name] = append(g.named[name], file)
			if leafFile(file) {
				continue
			}
			for rest, more := name, true; more; _, rest, more = strings.Cut(rest, "/") {
				g.suffixes[rest] = append(g.suffixes[rest], file)
			}
		}
	}
}

// roleParts are the middle parts of a file name that say what the file is: no import leaves one out.
var roleParts = strings.Fields(".d .test .spec .stories")

// importNames lists the names an import may give file.
func importNames(file string) []string {
	stem := strings.TrimSuffix(file, path.Ext(file))
	return sortedSet([]string{file, stem, strings.TrimSuffix(stem, ".d"), strings.TrimSuffix(stem, "/index")})
}

// at lists the files name may stand for: the file itself; else those it names less an extension or
// index, or with the extension of the module they compile to; else those a build picks by platform;
// else a listed path it lies below, which is a link or a submodule whose files are not listed.
func (g *importGaps) at(name string) []string {
	if slices.Contains(g.named[name], name) {
		return []string{name}
	}
	if files := g.named[name]; len(files) != 0 {
		return files
	}
	if stem, found := strings.CutSuffix(name, path.Ext(name)); found && slices.Contains([]string{".js", ".jsx", ".mjs", ".cjs"}, path.Ext(name)) && len(g.named[stem]) != 0 {
		return g.named[stem]
	}
	if files := g.platforms[name]; len(files) != 0 {
		return files
	}
	for above := path.Dir(name); above != "." && above != "/"; above = path.Dir(above) {
		if slices.Contains(g.named[above], above) {
			return []string{above}
		}
	}
	return nil
}

// directory returns the directory alone when an import of it may load a file with no owning unit,
// or, with modules set, any module.
func (g *importGaps) directory(directory string, modules bool) []string {
	for _, file := range g.files {
		if directory != "." && !strings.HasPrefix(file, directory+"/") || leafFile(file) || inertFile(file) {
			continue
		}
		if _, owned := g.graph.OwnerOf(file); modules || !owned {
			return []string{directory}
		}
	}
	return nil
}

// ending lists the files that may import code whose name ends in what follows the specifier's first
// segment, an alias or package whose own path is not known.
func (g *importGaps) ending(specifier string) []string {
	_, rest, nested := strings.Cut(specifier, "/")
	if !nested {
		rest = strings.TrimLeft(specifier, "@~#$")
	}
	return g.suffixes[path.Clean(rest)]
}

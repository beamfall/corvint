// SPDX-License-Identifier: Apache-2.0
package swift

import (
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// FrontierUnresolvedDependency is the site entry of a target that declares a
// dependency the graph gives no edge (SATS-V0-770): the name is no observed
// target or product, and the manifest does not place it in a remote package.
const FrontierUnresolvedDependency = "swift:unresolved-dependency"

// declaredDependency is one entry of a target's declared dependencies.
type declaredDependency struct {
	name string
	// packageName is the `package:` of a `.product` entry, or empty.
	packageName string
	// product marks an entry that cannot name a target of its own package.
	product bool
	// remote marks an Xcode product of a remote package.
	remote bool
}

// observedPackage is what a manifest says about names outside its targets.
type observedPackage struct {
	directory string
	name      string
	// targets are the names of the package's targets the graph has a unit for,
	// or that hold no source here: binary targets behind a URL.
	targets map[string]bool
	// unread are the names of own targets the graph knows only in part: macros
	// and binary targets outside the root.
	unread map[string]bool
	// products maps each library and executable product to its targets.
	// productsRead is false when a product clause was not read.
	products     map[string][]string
	productsRead bool
	locals       []localPackage
	// remotes holds the identities of the packages behind a URL or in a
	// registry; hasRemote also counts one whose identity was not read.
	remotes   map[string]bool
	hasRemote bool
	// packagesRead is false when a package clause was not read. It may be a
	// local package anywhere, so the manifest is then unresolved as well.
	packagesRead bool
}

// localPackage is one `.package(path:)` clause.
type localPackage struct {
	label     string
	written   string
	directory string
}

// outside reports a package outside the root, which
// FrontierCrossRepositoryPackage already reports for the whole plugin.
func (local localPackage) outside() bool {
	return path.IsAbs(local.written) || local.directory == ".." || strings.HasPrefix(local.directory, "../")
}

// dependencyList returns the entries of a comment-free target declaration's
// `dependencies:` list. Entries staticDependencyList refuses are skipped: the
// manifest is then already unresolved.
func dependencyList(body string) []declaredDependency {
	content, _, _ := listField(body, "dependencies")
	var declared []declaredDependency
	for _, entry := range splitTopLevel(content) {
		entry = strings.TrimSpace(entry)
		if values := stringLiterals(entry); strings.HasPrefix(entry, `"`) && len(values) == 1 {
			declared = append(declared, declaredDependency{name: values[0]})
			continue
		}
		open := strings.IndexByte(entry, '(')
		if open < 0 {
			continue
		}
		arguments, _, balanced := balancedCall(entry, open)
		name, _, _ := stringScalarField(arguments, "name")
		if !balanced || name == "" {
			continue
		}
		dependency := declaredDependency{name: name, product: strings.TrimSpace(entry[:open]) == ".product"}
		dependency.packageName, _, _ = stringScalarField(arguments, "package")
		declared = append(declared, dependency)
	}
	return declared
}

var (
	packageCallPattern  = regexp.MustCompile(`\bPackage\s*\(`)
	productsListPattern = regexp.MustCompile(`\bproducts\s*:`)
)

// readPackage reads the names a manifest declares: its products, its package
// dependencies, and the targets the scan gives no unit.
func readPackage(manifest, text string) *observedPackage {
	text = swiftWithoutComments(text)
	mask := swiftCodeMask(text)
	observed := &observedPackage{directory: path.Dir(manifest), targets: map[string]bool{}, unread: map[string]bool{},
		remotes: map[string]bool{}, packagesRead: true}
	if call := packageCallPattern.FindStringIndex(mask); call != nil {
		if body, _, balanced := balancedCall(text, call[1]-1); balanced {
			observed.name, _, _ = stringScalarField(body, "name")
		}
	}
	observed.products, observed.productsRead = declaredProducts(text, mask)
	eachCall(text, mask, func(_, body string) {
		if name, _, _ := stringScalarField(body, "name"); name != "" {
			observed.unread[name] = true
		}
	}, "macro")
	eachCall(text, mask, func(_, body string) { observed.addPackage(body) }, "package")
	return observed
}

// eachCall visits the arguments of every `.kind(...)` call in comment-free
// text; an unbalanced call has none.
func eachCall(text, mask string, visit func(kind, body string), kinds ...string) {
	wanted := map[string]bool{}
	for _, kind := range kinds {
		wanted[kind] = true
	}
	for offset := 0; ; {
		kind, start, found := nextTargetCall(mask, offset, wanted)
		if !found {
			return
		}
		body, end, _ := balancedCall(text, start)
		visit(kind, body)
		offset = end
	}
}

// addPackage records one `.package(...)` clause.
func (observed *observedPackage) addPackage(body string) {
	label, _, _ := stringScalarField(body, "name")
	if written, present, literal := stringScalarField(body, "path"); present {
		if !literal {
			observed.packagesRead = false
			return
		}
		observed.locals = append(observed.locals, localPackage{label: label, written: written, directory: joinRelative(observed.directory, written)})
		return
	}
	for _, field := range []string{"url", "id"} {
		value, present, _ := stringScalarField(body, field)
		if !present {
			continue
		}
		observed.hasRemote = true
		identity := strings.TrimSuffix(strings.TrimRight(value, "/"), ".git")
		for _, name := range []string{label, identity, identity[strings.LastIndexAny(identity, "/:")+1:]} {
			if name != "" {
				observed.remotes[strings.ToLower(name)] = true
			}
		}
		return
	}
	observed.packagesRead = false
}

// declaredProducts maps each product of comment-free manifest text to its
// targets. It reports false unless the manifest has no products, or one
// literal list in which every entry is a product with literal names.
func declaredProducts(text, mask string) (map[string][]string, bool) {
	products := map[string][]string{}
	eachCall(text, mask, func(_, body string) {
		name, _, _ := stringScalarField(body, "name")
		if targets, _, literal := stringListField(body, "targets"); name != "" && literal {
			products[name] = append(products[name], targets...)
		}
	}, "library", "executable")
	lists := productsListPattern.FindAllStringIndex(mask, -1)
	if len(lists) == 0 {
		return products, len(products) == 0
	}
	content, _, literal := listField(text, "products")
	if len(lists) != 1 || !literal {
		return products, false
	}
	for _, entry := range splitTopLevel(content) {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		open := strings.IndexByte(entry, '(')
		if open < 0 {
			return products, false
		}
		arguments, end, balanced := balancedCall(entry, open)
		name, _, _ := stringScalarField(arguments, "name")
		_, _, named := stringListField(arguments, "targets")
		if !balanced || strings.TrimSpace(entry[end:]) != "" || name == "" || !named {
			return products, false
		}
		switch strings.TrimSpace(entry[:open]) {
		case ".library", ".executable", ".plugin":
		default:
			return products, false
		}
	}
	return products, true
}

// mergeRepeated joins a SwiftPM unit without files to the one with its id. A
// manifest may declare a name twice, in two #if branches, and a graph with a
// repeated id is refused for every language (SATS-V0-770). Two targets that
// both hold Swift files are still refused.
func mergeRepeated(candidates []candidate) []candidate {
	kept := make([]candidate, 0, len(candidates))
	byID := make(map[string]int, len(candidates))
	for _, pathless := range []bool{false, true} {
		for _, candidate := range candidates {
			if (len(candidate.unit.Sources)+len(candidate.unit.Tests) == 0) != pathless {
				continue
			}
			index, repeated := byID[candidate.unit.ID]
			if !pathless || !repeated {
				byID[candidate.unit.ID] = len(kept)
				kept = append(kept, candidate)
				continue
			}
			first := &kept[index]
			if first.from == nil {
				first.from = candidate.from
			}
			first.unit.PathImports = uniqueSorted(slices.Concat(first.unit.PathImports, candidate.unit.PathImports))
			maps.Copy(first.rawImports, candidate.rawImports)
			maps.Copy(first.frontier, candidate.frontier)
			first.declared = append(first.declared, candidate.declared...)
			first.launchNames = append(first.launchNames, candidate.launchNames...)
			first.launches += candidate.launches
			first.executable = first.executable || candidate.executable
			first.spawns = first.spawns || candidate.spawns
			first.partial = first.partial && candidate.partial
			first.modules = append(first.modules, candidate.modules...)
			first.evidence = max(first.evidence, candidate.evidence)
			first.aliased = first.aliased || candidate.aliased
			first.native.merge(candidate.native)
		}
	}
	return kept
}

// linkProducts gives an Xcode target an edge to each target, in any project,
// that makes a product of the file name it links or copies (SATS-V0-770): a
// workspace names a sibling project's framework by a plain file reference. A
// name no other target makes may hold a build setting, or be a product of this
// project under another name, so it reaches every other target of the project
// and is a dependency on something not observed. A match may still be the wrong
// target, so it also reaches those of the project that mayMake the product.
//
// The file name follows the build settings as the module name does, so a target
// that may make a module of the product's name counts as a maker of the product,
// and so does one whose name is open (SATS-V0-796). Only the file name places
// the product.
func linkProducts(candidates []candidate) {
	producers := map[string][]int{}
	var open []int
	for index, candidate := range candidates {
		if candidate.project == "" {
			continue
		}
		producers[candidate.product] = append(producers[candidate.product], index)
		if candidate.evidence == moduleOpen {
			open = append(open, index)
		}
	}
	link := func(index int, product string) bool {
		names, _ := moduleSettings{}.names("", product)
		made := slices.Clone(producers[product])
		for producer, candidate := range candidates {
			if candidate.project != "" && slices.ContainsFunc(names, func(name string) bool { return name != "" && slices.Contains(candidate.modules, name) }) {
				made = append(made, producer)
			}
		}
		for _, producer := range open {
			candidates[index].rawImports[candidates[producer].module] = true
		}
		for _, producer := range made {
			if producer != index {
				candidates[index].rawImports[candidates[producer].module] = true
			}
		}
		// A name that only a setting or the target gives adds its edge, but does
		// not place the product: another target may still make it.
		return slices.ContainsFunc(producers[product], func(producer int) bool { return producer != index })
	}
	for index := range candidates {
		for _, product := range candidates[index].links {
			linked := product != "" && link(index, product)
			for other := range candidates {
				if other != index && candidates[other].project == candidates[index].project &&
					(!linked || mayMake(candidates[other].product, product)) {
					candidates[index].rawImports[candidates[other].module] = true
				}
			}
			if !linked {
				// It may also be made by a target whose product is not known,
				// by any other project, or by a package.
				link(index, "")
				candidates[index].declared = append(candidates[index].declared, declaredDependency{}, declaredDependency{product: true})
			}
		}
	}
}

// mayMake reports whether a target that records the first file name may make
// the product of the second: it records none, its name holds a build setting,
// or the two differ only in case or extension.
func mayMake(recorded, product string) bool {
	return recorded == "" || strings.Contains(recorded, "$") ||
		strings.EqualFold(strings.TrimSuffix(recorded, path.Ext(recorded)), strings.TrimSuffix(product, path.Ext(product)))
}

// linkDeclared gives each target an edge to every target of a product it
// declares a dependency on, whatever the product is called (SATS-V0-770). A
// product name two packages share reaches the targets of both.
//
// A dependency that names nothing observed raises FrontierUnresolvedDependency
// on its target. That entry bears only on a plan that reaches the target, and
// the edge a change would reach it by is the one that is missing, so the target
// also gets an edge to everything the dependency may mean.
func linkDeclared(candidates []candidate, packages []*observedPackage) {
	products := map[string][]string{}
	everyProductRead := true
	for _, observed := range packages {
		everyProductRead = everyProductRead && observed.productsRead
		for name, targets := range observed.products {
			products[name] = append(products[name], targets...)
		}
	}
	known := make(map[string]bool, len(candidates))
	for _, candidate := range candidates {
		if !candidate.partial {
			known[candidate.module] = true
		}
	}
	for _, observed := range packages {
		for name := range observed.targets {
			known[name] = true
		}
	}
	for _, candidate := range candidates {
		for _, dependency := range candidate.declared {
			if !dependency.product && candidate.from != nil && candidate.from.targets[dependency.name] {
				continue
			}
			targets, isProduct := products[dependency.name]
			found, unseen := isProduct || known[dependency.name], false
			for _, target := range targets {
				candidate.rawImports[target] = true
				unseen = unseen || !known[target]
			}
			found = found && !unseen
			placed, sources := false, packages
			if candidate.from != nil {
				placed, sources = candidate.from.places(dependency, found, unseen, packages)
			} else {
				placed = dependency.remote || found && (!dependency.product || everyProductRead)
			}
			if placed {
				continue
			}
			candidate.frontier[FrontierUnresolvedDependency] = true
			if candidate.project != "" && !dependency.product {
				candidate.importOtherProjects(dependency, candidates)
				continue
			}
			for _, source := range sources {
				for _, names := range []map[string]bool{source.targets, source.unread} {
					for name := range names {
						candidate.rawImports[name] = true
					}
				}
			}
		}
	}
}

// importOtherProjects gives an Xcode target that depends on a target of a
// project it does not name an edge to every target of every other project. A
// name means a target of its own project, whose edge it already has.
func (dependent candidate) importOtherProjects(dependency declaredDependency, candidates []candidate) {
	if dependency.name != "" {
		return
	}
	for _, other := range candidates {
		if other.project != "" && other.project != dependent.project {
			dependent.rawImports[other.module] = true
		}
	}
}

// places reports whether a dependency that is no target of its own package is
// accounted for: observed in this repository, or content of a remote package.
// unseen says a product of that name holds a target the graph has no unit for.
// For a dependency that is not, it returns the packages it may come from.
func (observed *observedPackage) places(dependency declaredDependency, found, unseen bool, packages []*observedPackage) (bool, []*observedPackage) {
	if observed.unread[dependency.name] && !dependency.product {
		// An own target: its edges are the ones of its name.
		return false, nil
	}
	named := strings.ToLower(dependency.packageName)
	remote := observed.hasRemote
	switch {
	case named != "":
		remote = observed.remotes[named]
	case !dependency.product:
		// A plain name reaches a remote product only when the package has
		// the same name.
		remote = observed.remotes[strings.ToLower(dependency.name)]
	}
	var sources []*observedPackage
	inLocal, outside, unread := false, false, false
	for _, local := range observed.locals {
		target := packageAt(local.directory, packages)
		if named != "" && !local.identifies(named, target, remote) {
			continue
		}
		inLocal = true
		switch {
		case local.outside():
			outside = true
		case target == nil:
			unread = true
		default:
			// The name may be a product this package did not say plainly,
			// so no other match proves the edge complete.
			unread = unread || !target.productsRead
			sources = append(sources, target)
		}
	}
	if !observed.packagesRead || len(sources) == 0 {
		sources = slices.DeleteFunc(slices.Clone(packages), func(other *observedPackage) bool { return other == observed })
	}
	if unread || !observed.packagesRead {
		return false, sources
	}
	if named != "" && !inLocal && !remote {
		// SwiftPM would reject the name, so a package's name was not read.
		return false, sources
	}
	return outside || found || !unseen && remote && (named == "" || !inLocal), sources
}

// packageAt returns the observed package whose manifest is in directory.
func packageAt(directory string, packages []*observedPackage) *observedPackage {
	for _, observed := range packages {
		if observed.directory == directory {
			return observed
		}
	}
	return nil
}

// identifies reports whether a `package:` name means this local package:
// SwiftPM takes the last path component, the clause's label or the package's
// own name. A package at the root has a directory name the tree does not show,
// so it matches any name that is no remote's.
func (local localPackage) identifies(named string, target *observedPackage, remote bool) bool {
	if target != nil && strings.ToLower(target.name) == named || strings.ToLower(local.label) == named {
		return true
	}
	return strings.ToLower(path.Base(local.directory)) == named || local.directory == "." && !remote
}

// describedProducts replaces the products read from the manifest with the ones
// SwiftPM's describe reports, which are complete.
func (observed *observedPackage) describedProducts(targets []packageTarget) {
	observed.products, observed.productsRead = map[string][]string{}, true
	for _, target := range targets {
		for _, product := range target.products {
			observed.products[product] = append(observed.products[product], target.name)
		}
	}
}

// binaryTargets returns a unit for each binary target with a path, with an edge
// to every unit that owns a file below it: the C-family plugin owns the headers
// of a framework. A binary target behind a URL is fixed content and has none.
func (observed *observedPackage) binaryTargets(root *affected.Source, manifest string, everyFile []string, links linkedSources, frontier map[string]bool) []candidate {
	text := swiftWithoutComments(manifest)
	var candidates []candidate
	eachCall(text, swiftCodeMask(text), func(_, body string) {
		name, _, _ := stringScalarField(body, "name")
		local, present, literal := stringScalarField(body, "path")
		directory := joinRelative(observed.directory, local)
		switch {
		case name == "":
		case !present:
			observed.targets[name] = true
		case !literal || !affected.ValidRelativePath(directory) || directory == ".":
			observed.unread[name] = true
		default:
			if links.leaveAny(root, everyFile, directory) {
				frontier[FrontierSymlinkedSource] = true
			}
			observed.targets[name] = true
			candidates = append(candidates, candidate{module: name, rawImports: map[string]bool{}, frontier: map[string]bool{},
				unit: affected.Unit{ID: "swift:spm:" + observed.directory + "/" + name, PathImports: []string{directory + "/..."}}})
		}
	}, "binaryTarget")
	return candidates
}

// macroTargets returns a unit for each macro target the scanner sees, so a
// change to a target it depends on still reaches the targets that use it. Its
// own Swift files stay unmapped (SATS-V0-770). It reports false when a macro
// declaration was not read.
func (observed *observedPackage) macroTargets(root *affected.Source, manifest string, targets []packageTarget, everyFile []string, links linkedSources, frontier map[string]bool) ([]candidate, bool) {
	text := swiftWithoutComments(manifest)
	var candidates []candidate
	read := true
	eachCall(text, swiftCodeMask(text), func(kind, body string) {
		target, parsed := parsePackageTarget(kind, body)
		read = read && parsed
		if target.name == "" {
			return
		}
		targetRoot, found := packageTargetRoot(observed.directory, target, targets, links.below(everyFile))
		read = read && found
		macro := nonSwiftTarget(root, observed.directory, targetRoot, target, nil, everyFile, nil, map[string]bool{})
		if targetRoot != "" && links.leaveAny(root, everyFile, targetRoot) {
			frontier[FrontierSymlinkedSource] = true
		}
		macro.from, macro.partial = observed, true
		candidates = append(candidates, macro)
	}, "macro")
	return candidates, read
}

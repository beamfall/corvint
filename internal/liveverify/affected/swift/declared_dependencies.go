// SPDX-License-Identifier: Apache-2.0
package swift

import (
	"path"
	"regexp"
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
	// unread are the names of own targets the graph has no unit for (macros).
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
	// packagesRead is false when a package clause was not read.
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

// linkDeclared gives each target an edge to every target of a product it
// declares a dependency on, whatever the product is called, and raises
// FrontierUnresolvedDependency on a target with a dependency that names
// nothing observed (SATS-V0-770). A product name two packages share reaches
// the targets of both.
func linkDeclared(candidates []candidate, packages []*observedPackage) {
	products := map[string][]string{}
	byDirectory := make(map[string]*observedPackage, len(packages))
	everyProductRead := true
	for _, observed := range packages {
		byDirectory[observed.directory] = observed
		everyProductRead = everyProductRead && observed.productsRead
		for name, targets := range observed.products {
			products[name] = append(products[name], targets...)
		}
	}
	known := make(map[string]bool, len(candidates))
	for _, candidate := range candidates {
		known[candidate.module] = true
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
			found := isProduct || known[dependency.name]
			for _, target := range targets {
				candidate.rawImports[target] = true
				found = found && known[target]
			}
			placed := false
			if candidate.from != nil {
				placed = candidate.from.places(dependency, found, byDirectory)
			} else {
				placed = dependency.remote || found && (!dependency.product || everyProductRead)
			}
			if !placed {
				candidate.frontier[FrontierUnresolvedDependency] = true
			}
		}
	}
}

// places reports whether a dependency that is no target of its own package is
// accounted for: observed in this repository, or content of a remote package.
func (observed *observedPackage) places(dependency declaredDependency, found bool, byDirectory map[string]*observedPackage) bool {
	if observed.unread[dependency.name] && !dependency.product {
		return false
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
	inLocal := false
	for _, local := range observed.locals {
		target := byDirectory[local.directory]
		if named != "" && !local.identifies(named, target, remote) {
			continue
		}
		inLocal = true
		if local.outside() {
			return true
		}
		// The name may be a product this package did not say plainly, so no
		// other match proves the edge complete.
		if target == nil || !target.productsRead {
			return false
		}
	}
	if !observed.packagesRead {
		return false
	}
	return found || remote && (named == "" || !inLocal)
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
func (observed *observedPackage) binaryTargets(manifest string) []candidate {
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
			observed.targets[name] = true
			candidates = append(candidates, candidate{module: name, rawImports: map[string]bool{}, frontier: map[string]bool{},
				unit: affected.Unit{ID: "swift:spm:" + observed.directory + "/" + name, PathImports: []string{directory + "/..."}}})
		}
	}, "binaryTarget")
	return candidates
}

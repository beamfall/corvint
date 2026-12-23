// SPDX-License-Identifier: Apache-2.0

package typescript

import (
	"encoding/json"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// openLoads is what one module loads, by specifier, for its open imports (affected.OpenImport).
type openLoads struct {
	// specifiers are the literal ones.
	specifiers []string
	// patterns are the loads of a set of files: a template with substitutions or a glob. Each keeps
	// its text for its extension, and is never resolved.
	patterns []string
	// directories are those a require.context reads.
	directories []string
	// computed is set when the module may load a file no text of it names.
	computed bool
}

// readOpenLoads reads the target of each call the scan left as computed loading: a literal
// import() is one, because it adds no edge. Among refs it finds each require whose string is only
// the start of its argument, as in require("./words/" + name).
func readOpenLoads(body string, refs []importRef, computed []int) openLoads {
	var loads openLoads
	for _, ref := range refs {
		if ref.commonJS {
			next := skipSpace(body, ref.offset+len(ref.text)+1)
			loads.computed = loads.computed || next == len(body) || body[next] != ')' && body[next] != ','
		}
	}
	for _, offset := range computed {
		word := "import"
		if strings.HasPrefix(body[offset:], "require") {
			word = "require"
		}
		var args []string
		if at := skipSpace(body, offset+len(word)); at < len(body) && body[at] == '(' {
			args, _ = callArguments(body, at)
		}
		loads.argument(args)
	}
	return loads
}

// templatePattern returns the text of one template literal that ends in a literal extension, such
// as `./words/${language}.json`: whatever it computes, that is the type of file it loads.
func templatePattern(argument string) (string, bool) {
	if !strings.HasPrefix(argument, "`") || templateEnd(argument, 0) != len(argument) || strings.ContainsAny(argument, "\r\n?#") {
		return "", false
	}
	text := argument[1 : len(argument)-1]
	extension := path.Ext(text[strings.LastIndexByte(text, '}')+1:])
	return text, len(extension) > 1
}

// openImports finds the imports of the observed modules that may have no edge.
type openImports struct {
	root   *affected.Source
	bodies map[string]string
	scopes []packageScope
	loads  map[string]openLoads
	// installed remembers installedPackage by directory and package name.
	installed map[[2]string]bool
	// localPaths holds, by manifest, the dependencies it gives a file path.
	localPaths map[string]map[string]bool
}

// add records what one scanned module loads.
func (o *openImports) add(relative string, scan importScan, files []string, owns func(string) bool) {
	loads := scan.open
	loads.computed = loads.computed || scan.err != nil || scan.unresolved >= 0 || len(scan.mocks) != 0
	loads.specifiers = append(loads.specifiers, slices.Collect(maps.Keys(scan.offsets))...)
	loads.specifiers = append(loads.specifiers, slices.Collect(maps.Values(scan.specifiers))...)
	for _, call := range scan.globs {
		expansion, expanded := expandLoader(relative, call, files, owns)
		// Each module it matches is an import of its own: it is open unless the graph has its edge.
		loads.specifiers = append(loads.specifiers, expansion.refs...)
		if call.kind == loaderContext {
			base := ""
			if expanded {
				base, _ = stringLiteral(call.args[0])
			}
			if strings.HasPrefix(base, ".") {
				directory, _ := repositoryJoin(path.Dir(relative), base)
				loads.directories = append(loads.directories, directory)
			} else {
				loads.computed = true
			}
			continue
		}
		var patterns []string
		if !call.unparsed && len(call.args) != 0 {
			patterns, _ = stringList(call.args[0])
		}
		loads.computed = loads.computed || len(patterns) == 0
		for _, pattern := range patterns {
			if strings.HasPrefix(pattern, "!") {
				continue
			}
			for _, one := range extensionAlternatives(pattern) {
				matched := func(ref string) bool { return path.Ext(ref) == path.Ext(one) }
				if !expanded || !hasSourceExtension(one) || !slices.ContainsFunc(expansion.refs, matched) {
					loads.patterns = append(loads.patterns, one)
				}
			}
		}
	}
	o.loads[relative] = loads
}

// extensionAlternatives splits a glob that ends in a brace list of extensions, such as
// `./*.{ts,json}`, into one glob for each.
func extensionAlternatives(glob string) []string {
	stem, list, found := strings.Cut(glob, ".{")
	inner, closed := strings.CutSuffix(list, "}")
	if !found || !closed || strings.ContainsAny(inner, "{}/*") {
		return []string{glob}
	}
	var globs []string
	for _, extension := range strings.Split(inner, ",") {
		globs = append(globs, stem+"."+extension)
	}
	return globs
}

// of lists the open imports by module, given the units the modules became.
func (o *openImports) of(units []affected.Unit) map[string][]affected.OpenImport {
	aliases := readTypeScriptAliases(o.bodies, frontierSet{})
	o.installed, o.localPaths = map[[2]string]bool{}, map[string]map[string]bool{}
	for _, scope := range o.scopes {
		manifest := path.Join(scope.directory, "package.json")
		o.localPaths[manifest] = pathDependencies(o.bodies[manifest])
	}
	owner, edges := map[string]string{}, map[string]map[string]bool{}
	for _, unit := range units {
		edges[unit.ID] = stringSet(append(slices.Clone(unit.Imports), unit.TestImports...))
		for _, file := range append(slices.Clone(unit.Sources), unit.Tests...) {
			owner[file] = unit.ID
		}
	}
	open := map[string][]affected.OpenImport{}
	for _, importer := range sortedKeys(o.loads) {
		loads := o.loads[importer]
		var imports []affected.OpenImport
		linked := func(unit string) bool { return unit == owner[importer] || edges[owner[importer]][unit] }
		for _, specifier := range sortedKeys(stringSet(loads.specifiers)) {
			if found, isOpen := o.resolve(importer, specifier, aliases, owner, linked); isOpen {
				imports = append(imports, found)
			}
			// A package import may also name a package, or more than the reader follows.
			if _, bounded := packageImportTargets(importer, specifier, o.bodies); bounded {
				imports = append(imports, affected.OpenImport{Specifier: specifier, Unproved: true})
			}
		}
		for _, pattern := range sortedKeys(stringSet(loads.patterns)) {
			imports = append(imports, affected.OpenImport{Specifier: pattern, Unproved: true})
		}
		for _, directory := range sortedKeys(stringSet(loads.directories)) {
			imports = append(imports, affected.OpenImport{Specifier: directory, Directories: []string{directory}})
		}
		if loads.computed {
			imports = append(imports, affected.OpenImport{Unproved: true})
		}
		if len(imports) != 0 {
			open[importer] = imports
		}
	}
	return open
}

// resolve reads one literal specifier of importer and reports whether the graph may lack an edge
// for it. owner gives the unit of each module, and linked reports an edge from importer to a unit.
func (o *openImports) resolve(importer, written string, aliases []typeScriptAliases, owner map[string]string, linked func(string) bool) (affected.OpenImport, bool) {
	specifier := written[strings.LastIndexByte(written, '!')+1:]
	if specifier == "" || externalScheme(specifier) || strings.HasPrefix(specifier, "//") {
		return affected.OpenImport{}, false
	}
	whole := specifier
	if cut := strings.IndexAny(specifier[1:], "?#"); cut >= 0 {
		specifier = specifier[:cut+1]
	}
	found := affected.OpenImport{Specifier: specifier}
	name := importedPackage(specifier)
	relative := strings.HasPrefix(specifier, ".")
	var paths []string
	switch {
	case relative:
		paths = append(paths, path.Join(path.Dir(importer), specifier))
		if whole != specifier {
			// CommonJS reads a query or fragment as part of the file name.
			paths = append(paths, path.Join(path.Dir(importer), whole))
		}
	case strings.HasPrefix(specifier, "/"):
		// The directory a server or bundler takes as its root is not known: it encloses the importer.
		for directory := path.Dir(importer); ; directory = path.Dir(directory) {
			paths = append(paths, path.Join(directory, specifier))
			if directory == "." {
				break
			}
		}
	default:
		if nearest := nearestTypeScriptAliases(importer, aliases); nearest != nil && nearest.valid {
			paths = nearest.candidates(specifier)
		}
		targets, _ := packageImportTargets(importer, specifier, o.bodies)
		paths = append(paths, targets...)
		for _, scope := range o.scopes {
			if scope.name == "" || scope.name != name {
				continue
			}
			found.Directories = append(found.Directories, scope.directory)
			if specifier != name {
				paths = append(paths, path.Join(scope.directory, strings.TrimPrefix(specifier, name)))
			}
			// The package's unit has an edge to each of its modules (workspace); without it, theirs
			// are missing too.
			if !linked(workspaceUnitPrefix + scope.directory) {
				for module, unit := range owner {
					found.Unproved = found.Unproved || inside(module, scope.directory) && !linked(unit)
				}
			}
		}
	}
	resolved, escaped := false, false
	for _, candidate := range paths {
		candidate = path.Clean(candidate)
		if candidate == ".." || strings.HasPrefix(candidate, "../") || path.IsAbs(candidate) {
			escaped = true
			continue
		}
		module := ""
		for _, one := range moduleCandidates(candidate) {
			if owner[one] != "" {
				module = one
				break
			}
		}
		switch {
		case module == "":
			found.Paths = append(found.Paths, candidate)
			continue
		case !linked(owner[module]):
			found.Paths = append(found.Paths, module)
		case module != candidate && path.Ext(candidate) != "" && !hasSourceExtension(candidate):
			// `./Cart.vue` names that file before the module Cart.vue.ts.
			if info, err := o.root.Stat(candidate); err == nil && info.Mode().IsRegular() {
				found.Paths = append(found.Paths, candidate)
			}
		}
		resolved = true
	}
	if len(found.Paths) != 0 {
		found.Paths = sortedKeys(stringSet(found.Paths))
	}
	found.Unproved = found.Unproved || !resolved && (relative && escaped || !relative && len(found.Directories) == 0 && !o.external(importer, specifier, name))
	return found, found.Unproved || len(found.Paths)+len(found.Directories) != 0
}

// external reports a proof that the bare specifier importer uses, of the package name, is outside
// the repository: a runtime builtin by its whole specifier, a dependency declared for importer with
// no file path, or an installed one.
func (o *openImports) external(importer, specifier, name string) bool {
	if localSpecifier(importer, name, o.scopes) || o.localDependency(importer, name) || strings.HasPrefix(name, "#") || strings.HasPrefix(name, "/") {
		return false
	}
	types := "@types/" + strings.Replace(strings.TrimPrefix(name, "@"), "/", "__", 1)
	if runtimeBuiltins[specifier] || declaredPackage(importer, name, o.scopes) || declaredPackage(importer, types, o.scopes) {
		return true
	}
	key := [2]string{path.Dir(importer), name}
	installed, known := o.installed[key]
	if !known {
		installed = installedPackage(o.root, importer, name)
		o.installed[key] = installed
	}
	return installed
}

// runtimeBuiltins are the modules a JavaScript runtime provides under a bare name. A `node:` or
// other scheme needs no entry (externalScheme).
var runtimeBuiltins = stringSet(strings.Fields(`
	assert async_hooks buffer bun child_process cluster console constants crypto dgram
	diagnostics_channel dns domain electron events fs http http2 https inspector module net os path
	perf_hooks process punycode querystring readline repl stream string_decoder sys timers tls
	trace_events tty url util v8 vm wasi worker_threads zlib
	assert/strict dns/promises fs/promises inspector/promises path/posix path/win32 readline/promises
	stream/consumers stream/promises stream/web timers/promises util/types
	electron/main electron/renderer electron/common`))

// pathDependencies lists the dependencies a package.json gives a file path with no protocol.
func pathDependencies(manifest string) map[string]bool {
	var sections map[string]json.RawMessage
	if json.Unmarshal([]byte(manifest), &sections) != nil {
		return nil
	}
	local := map[string]bool{}
	for _, section := range []string{"dependencies", "devDependencies", "optionalDependencies", "peerDependencies"} {
		var versions map[string]string
		_ = json.Unmarshal(sections[section], &versions)
		for name, version := range versions {
			if version != "" && strings.IndexByte("./", version[0]) >= 0 || strings.HasPrefix(version, "~/") {
				local[name] = true
			}
		}
	}
	return local
}

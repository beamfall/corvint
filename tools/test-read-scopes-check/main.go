// SPDX-License-Identifier: Apache-2.0
// test-read-scopes-check fails when a test file of a package declared in
// .corvint/test-read-scopes.json names, as a string literal, a tracked
// repository path outside that package's directory and declared entries
// (AFP-V0-023). The confined CI shard would deny that read with an error that
// looks like a content failure; this check names the package and path first.
// A literal that is only a fixture path, such as a path written into a
// temporary repository, is exempt when its line ends with the comment
// //corvint:fixture-path and no unmarked literal of the same file holds the
// same token (ASD-V0-895). An entry naming a whole top-level directory fails
// unless .corvint/test-read-scope-trees.json records, beginning with the
// tracked file that holds it, the read that keeps the tree (AFP-V0-3010).
package main

import (
	"bytes"
	"context"
	json "encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/golang"
)

// rootLocatorToken is the Git option that finds the repository root, split so
// that this file does not carry it.
var rootLocatorToken = "--show-" + "toplevel"

const (
	// changeEvidencePath is the shared change-evidence map, tracked only between
	// a dogfood bind and its seal, which moves it (DCW-V0-027). Tests name it
	// for the fixture repositories they write, and it is no stable repository
	// path, so it never counts as tracked here.
	changeEvidencePath = ".corvint/change.cem.json"
	literalsPath       = ".corvint/test-read-scope-literals.json"
	// goTargetRecord prefixes a literals-file key that admits a go command
	// target the check cannot resolve (TSP-V0-8132): the key is the target's
	// source text and the value why it reads nothing of the repository.
	goTargetRecord   = "go-target:"
	literalsProfile  = "corvint-test-read-scope-literals/0"
	maxLiterals      = 1 << 16
	sandboxesPath    = ".corvint/test-nested-sandboxes.json"
	sandboxesProfile = "corvint-test-nested-sandboxes/0"
	treesPath        = ".corvint/test-read-scope-trees.json"
	treesProfile     = "corvint-test-read-scope-trees/0"
	unboundedPath    = ".corvint/unbounded-readers.json"
)

// readSandboxes reads the closed {profile, packages} record of the package
// directories whose tests launch a sandbox of their own (AFP-V0-615), mapped to
// the sandbox and why it cannot nest. The confined CI shard runs a declared
// package under the AFP-V0-023 Landlock wrapper, which refuses that nested
// sandbox (bubblewrap under internal/liveverify/mutate, FPK-V0-142, #1937), so
// such a package is never declared. An absent record is empty.
func readSandboxes(root string) (map[string]string, error) {
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(sandboxesPath)))
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	var record struct {
		Profile  string            `json:"profile"`
		Packages map[string]string `json:"packages"`
	}
	// json/v2 matches member names exactly and refuses a duplicate member or trailing data.
	bad := len(raw) > maxLiterals || json.Unmarshal(raw, &record, json.RejectUnknownMembers(true)) != nil ||
		record.Profile != sandboxesProfile || record.Packages == nil
	for directory, reason := range record.Packages {
		bad = bad || directory == "" || path.Clean(directory) != directory || path.IsAbs(directory) ||
			directory == "." || directory == ".." || strings.HasPrefix(directory, "../") || strings.TrimSpace(reason) == ""
	}
	if bad {
		return nil, fmt.Errorf("%s: want exactly {\"profile\":%q,\"packages\":{PACKAGE:REASON}} with a clean relative package directory and a non-empty reason for each", sandboxesPath, sandboxesProfile)
	}
	return record.Packages, nil
}

// readLiterals reads the closed {profile, literals} record of literals the
// check reports but no confined test reads: fixture contents, expected
// messages, or a test the confined shard never runs. literals maps a declared
// package directory to each such repository path and the reason it is no read.
// An absent record is empty.
func readLiterals(root string) (map[string]map[string]string, error) {
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(literalsPath)))
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	var record struct {
		Profile  string                       `json:"profile"`
		Literals map[string]map[string]string `json:"literals"`
	}
	// json/v2 matches member names exactly and refuses a duplicate member or trailing data.
	bad := len(raw) > maxLiterals || json.Unmarshal(raw, &record, json.RejectUnknownMembers(true)) != nil ||
		record.Profile != literalsProfile || record.Literals == nil
	for _, paths := range record.Literals {
		bad = bad || len(paths) == 0
		for _, reason := range paths {
			bad = bad || strings.TrimSpace(reason) == ""
		}
	}
	if bad {
		return nil, fmt.Errorf("%s: want exactly {\"profile\":%q,\"literals\":{PACKAGE:{PATH:REASON}}} with a non-empty reason for every path", literalsPath, literalsProfile)
	}
	return record.Literals, nil
}

// readTrees reads the closed {profile, trees} record of the whole top-level
// directory entries the declaration keeps (AFP-V0-3010): trees maps a declared
// package directory to each such entry and the reason it stays, which begins
// with the tracked file holding the read. An absent record is empty.
func readTrees(root string) (map[string]map[string]string, error) {
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(treesPath)))
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	trees, err := affected.ParseReadScopeTrees(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: want exactly {profile, trees} with whole top-level trees and reason strings or predicate/listing objects: %w", treesPath, err)
	}
	reasons := make(map[string]map[string]string, len(trees))
	for directory, entries := range trees {
		reasons[directory] = make(map[string]string, len(entries))
		for entry, value := range entries {
			reasons[directory][entry] = value.Reason
		}
	}
	return reasons, nil
}

// wholeTree reports an AFP-V0-023 entry that names a whole top-level directory,
// one path component and a trailing slash, which selects its package for every
// edit under that tree (AFP-V0-3010).
func wholeTree(entry string) bool {
	name, rest, ok := strings.Cut(entry, "/")
	return ok && rest == "" && name != "" && name != "." && name != ".."
}

// treeReasonFile returns the first word of a whole-tree reason, without a
// trailing colon, comma or semicolon, when it is a tracked regular file: the
// file holding the read that keeps the tree (AFP-V0-3010).
func treeReasonFile(root string, paths map[string]bool, reason string) (string, bool) {
	fields := strings.Fields(reason)
	if len(fields) == 0 {
		return "", false
	}
	name := strings.TrimRight(fields[0], ":,;")
	if !paths[name] {
		return name, false
	}
	info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(name)))
	return name, err == nil && info.Mode().IsRegular()
}

// finding is one test file literal that names an undeclared repository path.
type finding struct {
	pkg, file, path string
	// listed marks a dependency directory a `go list -deps` of the test loads
	// (V1-2037), rather than a literal the test names.
	listed bool
	// built marks a dependency directory a go build, run, vet, test or install
	// of repository source by the test loads (AFP-V0-847).
	built bool
	// own marks a built dependency that a go command on the package's own
	// directory loads: its import closure, which a confined run must read
	// too, but which a re-executed test binary never reads (V1-3658).
	own bool
	// sandbox is the reason a declared package's tests launch a nested
	// sandbox (AFP-V0-615); file and path are then empty.
	sandbox string
	// rootedBy names the test-file literal that makes the package's tokens
	// root-relative, when path is reached only from the repository root
	// (V1-3234); it is empty when the package directory resolves it.
	rootedBy string
	// stat names, as file:line, a test's existence check of a repository
	// path it read from data (AFP-V0-981); path is then empty.
	stat string
	// refusal is why a go command a test file runs cannot be modelled, such
	// as a target that names no repository directory; path is then empty. It
	// is a finding, not an abort, so one run reports every package
	// (ASD-V0-612).
	refusal string
	// dropped marks a package HEAD declared and the working tree does not,
	// whose tests are now unbounded and absent from the unbounded-readers
	// units (AFP-V0-2541); file and path are then empty.
	dropped bool
	// tree is a whole top-level directory entry of the package's declaration
	// that the trees record gives no usable reason for (AFP-V0-3010); file and
	// path are then empty. reason holds the recorded reason, if any, whose
	// first word is no tracked file.
	tree, reason string
}

// rootDecl records one top-level test-file declaration's direct root evidence,
// referenced names and non-local variable mutations, for per-file root
// propagation (V1-4451, V1-5287).
type rootDecl struct {
	fileIndex      int
	names          []string
	isAuto         bool
	direct         string
	refs           []string
	mutates        []string
	mutatesUnknown bool
}

// directLiteralEvidence returns the first unmarked string literal inside node
// that locates the repository root (V1-3234, V1-5287), or "".
func directLiteralEvidence(scan *tempRootScan, name string, fileSet *token.FileSet, lines map[int]bool, node ast.Node) string {
	found := ""
	ast.Inspect(node, func(child ast.Node) bool {
		if found != "" {
			return false
		}
		literal, ok := child.(*ast.BasicLit)
		if !ok || literal.Kind != token.STRING || isFixtureMarked(fileSet, lines, literal) {
			return true
		}
		values, err := scan.literalTokens(literal.Value)
		if err != nil || locatesRoot([][]string{values}) {
			found = fmt.Sprintf("%s:%d holds %s", name, fileSet.Position(literal.Pos()).Line, literal.Value)
			return false
		}
		return true
	})
	return found
}

// directClimbEvidence returns the first root-climbing loop or nested Dir call
// inside node (ASD-V0-610), or "".
func directClimbEvidence(name string, fileSet *token.FileSet, node ast.Node, caller bool, depth int) string {
	found := ""
	ast.Inspect(node, func(child ast.Node) bool {
		if found != "" {
			return false
		}
		switch child := child.(type) {
		case *ast.ForStmt:
			if climbsTo(child.Body) {
				found = fmt.Sprintf("%s:%d walks up with Dir until go.mod exists", name, fileSet.Position(child.Pos()).Line)
			}
		case *ast.CallExpr:
			if caller && dirNesting(child) == depth {
				found = fmt.Sprintf("%s:%d climbs %d directories from a runtime.Caller path", name, fileSet.Position(child.Pos()).Line, depth-1)
				return false
			}
		}
		return found == ""
	})
	return found
}

// assignedBaseIdent returns the base identifier an assignment LHS writes into.
func assignedBaseIdent(expr ast.Expr) (string, bool) {
	for {
		switch node := expr.(type) {
		case *ast.Ident:
			if node.Name == "_" {
				return "", false
			}
			return node.Name, true
		case *ast.SelectorExpr:
			expr = node.X
		case *ast.IndexExpr:
			expr = node.X
		case *ast.StarExpr:
			expr = node.X
		case *ast.ParenExpr:
			expr = node.X
		default:
			return "", false
		}
	}
}

func hasCallExpr(node ast.Node) bool {
	found := false
	ast.Inspect(node, func(child ast.Node) bool {
		if _, ok := child.(*ast.CallExpr); ok {
			found = true
		}
		return !found
	})
	return found
}

// inspectDeclRefs returns the non-stdlib names node references (in AST order),
// the package-level test variables it assigns to, and whether it assigns to a
// non-local variable outside the package's test files.
func inspectDeclRefs(node ast.Node, imports map[string]string, declared, pkgVars map[string]bool) (refs, mutates []string, mutatesUnknown bool) {
	locals := localNames(node)
	seenRef, seenMut := map[string]bool{}, map[string]bool{}
	addRef := func(name string) {
		if name != "_" && !seenRef[name] {
			seenRef[name] = true
			refs = append(refs, name)
		}
	}
	ast.Inspect(node, func(child ast.Node) bool {
		switch child := child.(type) {
		case *ast.AssignStmt:
			if child.Tok != token.DEFINE {
				for _, lhs := range child.Lhs {
					name, ok := assignedBaseIdent(lhs)
					if !ok {
						continue
					}
					if pkgVars[name] {
						if !seenMut[name] {
							seenMut[name] = true
							mutates = append(mutates, name)
						}
						continue
					}
					if locals[name] {
						continue
					}
					if importPath, imported := imports[name]; imported && standardImport(importPath) && !declared[name] {
						continue
					}
					mutatesUnknown = true
				}
			}
		case *ast.SelectorExpr:
			if pkg, ok := child.X.(*ast.Ident); ok {
				if importPath, imported := imports[pkg.Name]; imported && standardImport(importPath) && !locals[pkg.Name] && !declared[pkg.Name] {
					return false
				}
			}
			addRef(child.Sel.Name)
		case *ast.Ident:
			addRef(child.Name)
		}
		return true
	})
	return refs, mutates, mutatesUnknown
}

func packageRootSymbols(parsed []*ast.File) (pkgVars, callable map[string]bool) {
	pkgVars, callable = map[string]bool{}, map[string]bool{}
	for _, file := range parsed {
		for _, decl := range file.Decls {
			switch decl := decl.(type) {
			case *ast.FuncDecl:
				if decl.Name.Name != "_" && !(decl.Recv == nil && (decl.Name.Name == "init" || decl.Name.Name == "TestMain")) {
					callable[decl.Name.Name] = true
				}
			case *ast.GenDecl:
				if decl.Tok != token.VAR {
					continue
				}
				for _, spec := range decl.Specs {
					value, ok := spec.(*ast.ValueSpec)
					if !ok {
						continue
					}
					funcVar := false
					if _, ok := value.Type.(*ast.FuncType); ok {
						funcVar = true
					}
					for _, expr := range value.Values {
						if _, ok := expr.(*ast.FuncLit); ok {
							funcVar = true
						}
					}
					for _, id := range value.Names {
						if id.Name == "_" {
							continue
						}
						pkgVars[id.Name] = true
						if funcVar {
							callable[id.Name] = true
						}
					}
				}
			}
		}
	}
	return pkgVars, callable
}

// fileRootLocators returns, for each test file of a package in directory, the
// root-locating evidence (as "file:line ...") that makes that file's tokens
// root-relative, or "" when no root evidence reaches the file (V1-4451,
// V1-5287, ASD-V0-610).
//
// Root evidence counts per file, not per package, except that:
//   - a same-package test declaration that directly or transitively locates
//     the root makes any file that references it root-relative, and any
//     package-level test variable it mutates also reaches the root;
//   - a test-file function or method called (directly or transitively) by a
//     root-reaching declaration makes its declaring file root-relative without
//     widening unrelated callers of that helper;
//   - any Chdir call in the package, any root-reaching init, TestMain or
//     package-level blank-var initializer with a call, or any root-reaching
//     assignment to a variable outside the package's test files widens the
//     whole package.
//
// A string literal starting or ending on a line carrying //corvint:fixture-path
// is not root evidence (V1-5287); only that literal is exempt.
func fileRootLocators(files []string, bodies [][]byte, directory string) ([]string, error) {
	fileSets := make([]*token.FileSet, len(files))
	parsed := make([]*ast.File, len(files))
	markerLines := make([]map[int]bool, len(files))
	importsByFile := make([]map[string]string, len(files))
	hasCaller := make([]bool, len(files))
	changesDir := false
	for index, name := range files {
		fileSet, file, err := parseFile(name, bodies[index])
		if err != nil {
			return nil, err
		}
		fileSets[index], parsed[index] = fileSet, file
		markerLines[index] = fixtureMarkerLines(fileSet, file)
		importsByFile[index] = importAliases(file)
		_, dotImport := importsByFile[index]["."]
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			if selectorCall(call, "runtime", "Caller") {
				hasCaller[index] = true
			}
			switch fun := call.Fun.(type) {
			case *ast.SelectorExpr:
				if fun.Sel.Name == "Chdir" {
					changesDir = true
				}
			case *ast.Ident:
				if dotImport && fun.Name == "Chdir" {
					changesDir = true
				}
			}
			return true
		})
	}
	declared := packageNames(parsed)
	pkgVars, callable := packageRootSymbols(parsed)
	depth := len(strings.Split(directory, "/")) + 1
	scan := tempRootScan{tokens: map[string][]string{}}
	fileLitEv, fileClimbEv := make([]string, len(files)), make([]string, len(files))
	firstPkgLit, firstPkgClimb := "", ""
	recordEvidence := func(index int, litEv, climbEv string) {
		if litEv != "" {
			if fileLitEv[index] == "" {
				fileLitEv[index] = litEv
			}
			if firstPkgLit == "" {
				firstPkgLit = litEv
			}
		}
		if climbEv != "" {
			if fileClimbEv[index] == "" {
				fileClimbEv[index] = climbEv
			}
			if firstPkgClimb == "" {
				firstPkgClimb = climbEv
			}
		}
	}
	decls := collectRootDecls(files, fileSets, parsed, markerLines, importsByFile, hasCaller, declared, pkgVars, &scan, depth, recordEvidence)
	return propagateRootLocators(len(files), decls, fileLitEv, fileClimbEv, firstPkgLit, firstPkgClimb, callable, changesDir), nil
}

func collectRootDecls(files []string, fileSets []*token.FileSet, parsed []*ast.File, markerLines []map[int]bool, importsByFile []map[string]string, hasCaller []bool, declared, pkgVars map[string]bool, scan *tempRootScan, depth int, recordEvidence func(int, string, string)) []rootDecl {
	var decls []rootDecl
	for index, file := range parsed {
		fileName, fileSet, lines, imports, caller := files[index], fileSets[index], markerLines[index], importsByFile[index], hasCaller[index]
		for _, decl := range file.Decls {
			switch decl := decl.(type) {
			case *ast.FuncDecl:
				isAuto := decl.Recv == nil && (decl.Name.Name == "init" || decl.Name.Name == "TestMain")
				var names []string
				if !isAuto && decl.Name.Name != "_" {
					names = []string{decl.Name.Name}
				}
				litEv := directLiteralEvidence(scan, fileName, fileSet, lines, decl)
				climbEv := directClimbEvidence(fileName, fileSet, decl, caller, depth)
				recordEvidence(index, litEv, climbEv)
				ev := litEv
				if ev == "" {
					ev = climbEv
				}
				refs, mutates, mutatesUnknown := inspectDeclRefs(decl, imports, declared, pkgVars)
				decls = append(decls, rootDecl{
					fileIndex: index, names: names, isAuto: isAuto, direct: ev,
					refs: refs, mutates: mutates, mutatesUnknown: mutatesUnknown,
				})
			case *ast.GenDecl:
				if decl.Tok == token.IMPORT {
					continue
				}
				var prevValues []ast.Expr
				for _, spec := range decl.Specs {
					switch spec := spec.(type) {
					case *ast.ValueSpec:
						if decl.Tok == token.CONST && len(spec.Values) > 0 {
							prevValues = spec.Values
						}
						var names []string
						hasBlank := false
						for _, id := range spec.Names {
							if id.Name == "_" {
								hasBlank = true
							} else {
								names = append(names, id.Name)
							}
						}
						litEv := directLiteralEvidence(scan, fileName, fileSet, lines, spec)
						climbEv := directClimbEvidence(fileName, fileSet, spec, caller, depth)
						refs, mutates, mutatesUnknown := inspectDeclRefs(spec, imports, declared, pkgVars)
						if decl.Tok == token.CONST && len(spec.Values) == 0 {
							for _, value := range prevValues {
								if litEv == "" {
									litEv = directLiteralEvidence(scan, fileName, fileSet, lines, value)
								}
								if climbEv == "" {
									climbEv = directClimbEvidence(fileName, fileSet, value, caller, depth)
								}
								r, _, _ := inspectDeclRefs(value, imports, declared, pkgVars)
								refs = append(refs, r...)
							}
						}
						recordEvidence(index, litEv, climbEv)
						ev := litEv
						if ev == "" {
							ev = climbEv
						}
						decls = append(decls, rootDecl{
							fileIndex: index, names: names, isAuto: decl.Tok == token.VAR && hasBlank && hasCallExpr(spec),
							direct: ev, refs: refs, mutates: mutates, mutatesUnknown: mutatesUnknown,
						})
					case *ast.TypeSpec:
						var names []string
						if spec.Name.Name != "_" {
							names = []string{spec.Name.Name}
						}
						litEv := directLiteralEvidence(scan, fileName, fileSet, lines, spec)
						recordEvidence(index, litEv, "")
						refs, _, _ := inspectDeclRefs(spec, imports, declared, pkgVars)
						decls = append(decls, rootDecl{
							fileIndex: index, names: names, direct: litEv, refs: refs,
						})
					}
				}
			}
		}
	}
	return decls
}

func propagateRootLocators(fileCount int, decls []rootDecl, fileLitEv, fileClimbEv []string, firstPkgLit, firstPkgClimb string, callable map[string]bool, changesDir bool) []string {
	producesRoot := map[string]string{}
	receivesRoot := map[string]string{}
	declProduces := make([]string, len(decls))
	setProduces := func(name, evidence string) bool {
		if name == "" || evidence == "" || producesRoot[name] != "" {
			return false
		}
		producesRoot[name] = evidence
		return true
	}
	setReceives := func(name, evidence string) bool {
		if name == "" || evidence == "" || !callable[name] || receivesRoot[name] != "" {
			return false
		}
		receivesRoot[name] = evidence
		return true
	}
	for i, d := range decls {
		if d.direct == "" {
			continue
		}
		declProduces[i] = d.direct
		for _, name := range d.names {
			setProduces(name, d.direct)
		}
	}
	for changed := true; changed; {
		changed = false
		for i, d := range decls {
			if declProduces[i] == "" {
				for _, ref := range d.refs {
					if hit := producesRoot[ref]; hit != "" {
						declProduces[i] = hit
						changed = true
						break
					}
				}
			}
			if ev := declProduces[i]; ev != "" {
				for _, name := range d.names {
					if setProduces(name, ev) {
						changed = true
					}
				}
			}
			ev := declProduces[i]
			if ev == "" {
				for _, name := range d.names {
					if hit := receivesRoot[name]; hit != "" {
						ev = hit
						break
					}
				}
			}
			if ev == "" {
				continue
			}
			for _, target := range d.mutates {
				if setProduces(target, ev) {
					changed = true
				}
			}
			for _, ref := range d.refs {
				if setReceives(ref, ev) {
					changed = true
				}
			}
		}
	}
	firstPkgEvidence := firstPkgLit
	if firstPkgEvidence == "" {
		firstPkgEvidence = firstPkgClimb
	}
	packageWideEvidence := ""
	if changesDir && firstPkgEvidence != "" {
		packageWideEvidence = firstPkgEvidence
	}
	if packageWideEvidence == "" {
		for i, d := range decls {
			ev := declProduces[i]
			if ev == "" {
				for _, name := range d.names {
					if hit := receivesRoot[name]; hit != "" {
						ev = hit
						break
					}
				}
			}
			if ev != "" && (d.isAuto || d.mutatesUnknown) {
				packageWideEvidence = ev
				break
			}
		}
	}
	out := make([]string, fileCount)
	for i := range fileCount {
		switch {
		case fileLitEv[i] != "":
			out[i] = fileLitEv[i]
		case fileClimbEv[i] != "":
			out[i] = fileClimbEv[i]
		case packageWideEvidence != "":
			out[i] = packageWideEvidence
		}
	}
	for i, d := range decls {
		if out[d.fileIndex] != "" {
			continue
		}
		if declProduces[i] != "" {
			out[d.fileIndex] = declProduces[i]
			continue
		}
		for _, name := range d.names {
			if hit := receivesRoot[name]; hit != "" {
				out[d.fileIndex] = hit
				break
			}
		}
	}
	return out
}

// selectorCall reports a call of pkg.name, such as filepath.Dir.
func selectorCall(call *ast.CallExpr, pkg, name string) bool {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	return ok && selector.Sel.Name == name && isIdent(selector.X, pkg)
}

// dirCall reports a filepath.Dir or path.Dir call.
func dirCall(node ast.Node) bool {
	call, ok := node.(*ast.CallExpr)
	return ok && len(call.Args) == 1 && (selectorCall(call, "filepath", "Dir") || selectorCall(call, "path", "Dir"))
}

// dirNesting counts the Dir calls nested directly in one another from call.
func dirNesting(call *ast.CallExpr) int {
	count := 0
	for dirCall(call) {
		count++
		inner, ok := call.Args[0].(*ast.CallExpr)
		if !ok {
			break
		}
		call = inner
	}
	return count
}

// climbsTo reports a loop body that both calls Dir and names "go.mod".
func climbsTo(body *ast.BlockStmt) bool {
	dir, module := false, false
	ast.Inspect(body, func(node ast.Node) bool {
		if dirCall(node) {
			dir = true
		}
		if value, ok := node.(ast.Expr); ok {
			if text, ok := stringLiteral(value); ok && text == "go.mod" {
				module = true
			}
		}
		return !(dir && module)
	})
	return dir && module
}

// tracked lists the paths Git tracks under root, except changeEvidencePath,
// and every directory above them, compared exactly: a case-insensitive file
// system must not turn a literal "makefile" into the tracked Makefile.
func tracked(root string) (map[string]bool, error) {
	command := exec.Command("git", "-C", root, "ls-files", "-z")
	command.Stderr = io.Discard
	out, err := command.Output()
	if err != nil {
		return nil, fmt.Errorf("git ls-files: %w", err)
	}
	paths := map[string]bool{}
	for _, name := range bytes.Split(bytes.TrimSuffix(out, []byte{0}), []byte{0}) {
		if string(name) == changeEvidencePath {
			continue
		}
		for value := string(name); value != "." && !paths[value]; value = path.Dir(value) {
			paths[value] = true
		}
	}
	return paths, nil
}

// locatesRoot reports a package whose tests can reach the repository root, as
// AFP-V0-021 narrows a root-relative reader: one of their tokens is made only
// of parent components, or is the Git root lookup.
func locatesRoot(tokens [][]string) bool {
	for _, file := range tokens {
		for _, value := range file {
			if value == rootLocatorToken || parentOnly(value) {
				return true
			}
		}
	}
	return false
}

func parentOnly(value string) bool {
	parent := false
	for _, component := range strings.Split(value, "/") {
		switch component {
		case "", ".":
		case "..":
			parent = true
		default:
			return false
		}
	}
	return parent
}

// named resolves one AFP-V0-021 token of a test file in directory to every
// tracked repository path of two or more components it names. The token
// resolves against the package directory, where `go test` runs it; a token
// without `.` or `..` components also resolves against the repository root when
// the package's tests locate it, and both are kept, since a match in the package
// does not show which one the test reads. A "/"-anchored token (an import path
// under the module, or an absolute path) names nothing here, and one that climbs
// out of the repository is rule (d)'s.
func named(paths map[string]bool, directory, value string, fromRoot bool) []string {
	if value == "" || strings.HasPrefix(value, "/") {
		return nil
	}
	candidates := []string{path.Join(directory, value)}
	if fromRoot && !slices.ContainsFunc(strings.Split(value, "/"), func(component string) bool { return component == "." || component == ".." }) {
		candidates = append(candidates, path.Clean(value))
	}
	var targets []string
	for _, candidate := range candidates {
		if strings.Contains(candidate, "/") && paths[candidate] && !slices.Contains(targets, candidate) {
			targets = append(targets, candidate)
		}
	}
	return targets
}

// covered reports whether a confined test of directory may read target: it is
// in the package's subtree, is or lies under a declared entry, or is a directory
// above the package or an entry, which a test climbs through or joins further
// components onto.
func covered(directory, target string, entries []string) bool {
	if target == directory || strings.HasPrefix(target, directory+"/") || strings.HasPrefix(directory, target+"/") {
		return true
	}
	for _, entry := range entries {
		file, subtree := strings.CutSuffix(entry, "/")
		if target == file || subtree && strings.HasPrefix(target, entry) || strings.HasPrefix(entry, target+"/") {
			return true
		}
	}
	return false
}

// parsedKey and parsedFile memoize parseFile: the check reads each test file
// through several helpers, which used to parse it once each (ASD-V0-982).
type parsedKey struct{ name, body string }

type parsedFile struct {
	once    sync.Once
	fileSet *token.FileSet
	file    *ast.File
	err     error
}

// parsedFiles maps a parsedKey to its *parsedFile. Packages and files are
// checked on goroutines of their own (DWC-V0-759), so the memo is a sync.Map
// and each entry parses once.
var parsedFiles sync.Map

// parseFile parses body once per name and content, with comments, and returns
// the same read-only syntax tree and the file set its positions belong to on
// every later call.
func parseFile(name string, body []byte) (*token.FileSet, *ast.File, error) {
	entry, _ := parsedFiles.LoadOrStore(parsedKey{name, string(body)}, &parsedFile{})
	hit := entry.(*parsedFile)
	hit.once.Do(func() {
		hit.fileSet = token.NewFileSet()
		hit.file, hit.err = parser.ParseFile(hit.fileSet, name, body, parser.SkipObjectResolution|parser.ParseComments)
	})
	return hit.fileSet, hit.file, hit.err
}

// joinRuns returns, for every filepath.Join or path.Join call of a test file,
// each run of two or more adjacent string-literal arguments joined with "/"
// (V1-2117). filepath.Join(filepath.Dir(file), "..", "..", "protocol", "x")
// yields "../../protocol/x", which named resolves against the package directory
// (never from the root); a single literal is already a FilePathTokens token.
func joinRuns(name string, body []byte) ([]string, error) {
	_, file, err := parseFile(name, body)
	if err != nil {
		return nil, err
	}
	var runs []string
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || selector.Sel.Name != "Join" {
			return true
		}
		if pkg, ok := selector.X.(*ast.Ident); !ok || pkg.Name != "filepath" && pkg.Name != "path" {
			return true
		}
		var run []string
		flush := func() {
			if len(run) > 1 {
				runs = append(runs, strings.Join(run, "/"))
			}
			run = nil
		}
		for _, argument := range call.Args {
			literal, ok := argument.(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				flush()
				continue
			}
			value, err := strconv.Unquote(literal.Value)
			if err != nil {
				flush()
				continue
			}
			run = append(run, value)
		}
		flush()
		return true
	})
	return runs, nil
}

// statReaders returns, as "file:line", every os.Stat, os.Lstat or os.Readlink
// call of a test file on a filepath.Join or path.Join whose first argument is a
// parent-only string literal and some later argument is no string literal
// (AFP-V0-981): the test tests the existence of a repository path it read from
// data, which neither the read scope nor Landlock bounds.
func statReaders(name string, body []byte) ([]string, error) {
	fileSet, file, err := parseFile(name, body)
	if err != nil {
		return nil, err
	}
	var sites []string
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if pkg, isIdent := selectorPackage(selector, ok); !isIdent || pkg != "os" || selector.Sel.Name != "Stat" && selector.Sel.Name != "Lstat" && selector.Sel.Name != "Readlink" {
			return true
		}
		join, ok := call.Args[0].(*ast.CallExpr)
		if !ok || len(join.Args) < 2 {
			return true
		}
		joinSelector, ok := join.Fun.(*ast.SelectorExpr)
		if pkg, isIdent := selectorPackage(joinSelector, ok); !isIdent || pkg != "filepath" && pkg != "path" || joinSelector.Sel.Name != "Join" {
			return true
		}
		if first, ok := stringLiteral(join.Args[0]); !ok || !parentOnly(first) {
			return true
		}
		if slices.ContainsFunc(join.Args[1:], func(argument ast.Expr) bool { _, literal := stringLiteral(argument); return !literal }) {
			sites = append(sites, fmt.Sprintf("%s:%d", name, fileSet.Position(call.Pos()).Line))
		}
		return true
	})
	return sites, nil
}

// selectorPackage returns the identifier a selector expression selects from.
func selectorPackage(selector *ast.SelectorExpr, ok bool) (string, bool) {
	if !ok {
		return "", false
	}
	ident, isIdent := selector.X.(*ast.Ident)
	if !isIdent {
		return "", false
	}
	return ident.Name, true
}

// goListTargets returns the package patterns of every `go list` command a test
// file builds with exec.Command or exec.CommandContext (V1-2037): the
// string-literal arguments after "list" that are "." or start with "./" or
// "../", and, as goBuildTargets does, the targets a literal joined to a range
// over string literals spells (ASD-V0-611). A listing with no such argument
// lists the package itself. A positional argument the file does not spell, a
// variable or a helper parameter, is returned apart as unresolved
// (TSP-V0-8132): such a listing names no package the check can see, so it is
// not taken for the package itself.
func goListTargets(name string, body []byte) (targets, unresolved []string, err error) {
	_, file, err := parseFile(name, body)
	if err != nil {
		return nil, nil, err
	}
	ranges := literalRanges(file)
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || selector.Sel.Name != "Command" && selector.Sel.Name != "CommandContext" {
			return true
		}
		if pkg, ok := selector.X.(*ast.Ident); !ok || pkg.Name != "exec" {
			return true
		}
		listing, found, unknown, value := false, false, false, false
		for _, argument := range call.Args {
			text, literal := stringLiteral(argument)
			if !listing {
				listing = literal && text == "list"
				continue
			}
			if value {
				value = false
				continue
			}
			switch {
			case literal && strings.HasPrefix(text, "-"):
				value = slices.Contains(goListValueFlags, "-"+strings.TrimLeft(text, "-"))
			case literal:
				if text == "." || strings.HasPrefix(text, "./") || strings.HasPrefix(text, "../") {
					targets, found = append(targets, text), true
				}
			default:
				if expanded, ok := rangeTargets(argument, ranges); ok {
					targets, found = append(targets, expanded...), true
				} else if target, ok := buildTarget(argument); ok {
					targets, found = append(targets, target), true
				} else {
					unresolved, unknown = append(unresolved, types.ExprString(argument)), true
				}
			}
		}
		if listing && !found && !unknown {
			targets = append(targets, ".")
		}
		return true
	})
	return targets, unresolved, nil
}

// goListValueFlags are the go list flags whose value, when not joined by "=",
// is the next argument, so it is never a package target.
var goListValueFlags = append([]string{"-f"}, goValueFlags...)

// goBuildVerbs are the go subcommands that compile repository source, so a
// confined run reads every in-repository package they load (AFP-V0-847).
var goBuildVerbs = []string{"build", "run", "vet", "test", "install"}

// goTestVerbs also compile the package's test files, so their targets load the
// imports of _test.go files too.
var goTestVerbs = []string{"vet", "test"}

// goValueFlags are the go command flags whose value, when not joined by "=",
// is the next argument, so it is never a package target.
var goValueFlags = []string{
	"-asmflags", "-bench", "-benchtime", "-buildmode", "-C", "-compiler", "-count", "-covermode",
	"-coverpkg", "-coverprofile", "-cpu", "-exec", "-gcflags", "-ldflags", "-mod", "-modfile", "-o",
	"-overlay", "-p", "-parallel", "-pgo", "-pkgdir", "-run", "-skip", "-tags", "-timeout", "-toolexec",
}

// goBuildTargets returns the package patterns of every go command a test file
// spells as the string-slice Argv of a procgroup.Spec literal or as the
// arguments of exec.Command or exec.CommandContext, whose go binary is a "go"
// literal or an identifier whose name contains "go" in any case, such as
// goPath, followed by a literal verb in goBuildVerbs (V1-3210). A target is a
// literal "." or one starting with "./" or "../", or a concatenation whose
// leftmost literal starts so, such as "./fixtures/"+variant, which stands for
// the directories below its prefix ("./fixtures/..."); the separate value of a
// flag in goValueFlags, such as "-o" or "-tags", is never one. A command with
// no positional argument, only flags, builds the package itself; a literal
// positional argument the file does not spell as a target, such as a file name
// or a module path, is a target the check cannot see. A positional argument
// that is no literal at all, a variable or a helper parameter such as pkg in
// `go build -o ./out pkg`, is returned apart as unresolved (TSP-V0-8132),
// with its source text, so the caller can refuse to pass a declaration that
// may not cover what it builds; `go run` takes only its first positional as a
// target and `go test` none after a literal "-args". The targets of a verb in
// goTestVerbs are returned apart, as tests. A concatenation of one literal and
// the value of an enclosing range over a string-literal slice, such as
// "../../cmd/"+pkg in `for _, pkg := range []string{"corvint", "corvint-x"}`,
// stands for exactly the packages it can name (ASD-V0-611).
func goBuildTargets(name string, body []byte) (builds, tests, unresolved []string, err error) {
	_, file, err := parseFile(name, body)
	if err != nil {
		return nil, nil, nil, err
	}
	ranges := literalRanges(file)
	ast.Inspect(file, func(node ast.Node) bool {
		var arguments []ast.Expr
		switch node := node.(type) {
		case *ast.CompositeLit:
			if arguments = specArgv(node); arguments == nil {
				return true
			}
		case *ast.CallExpr:
			selector, ok := node.Fun.(*ast.SelectorExpr)
			if !ok || selector.Sel.Name != "Command" && selector.Sel.Name != "CommandContext" {
				return true
			}
			if pkg, ok := selector.X.(*ast.Ident); !ok || pkg.Name != "exec" {
				return true
			}
			arguments = node.Args
		default:
			return true
		}
		for index := 0; index+1 < len(arguments); index++ {
			verb, ok := stringLiteral(arguments[index+1])
			if !goBinary(arguments[index]) || !ok || !slices.Contains(goBuildVerbs, verb) {
				continue
			}
			targets := &builds
			if slices.Contains(goTestVerbs, verb) {
				targets = &tests
			}
			positional, value := false, false
			for _, argument := range arguments[index+2:] {
				text, literal := stringLiteral(argument)
				if verb == "test" && literal && text == "-args" {
					break // what follows goes to the test binary, never to the go tool
				}
				if !value && !(literal && strings.HasPrefix(text, "-")) {
					positional = true
					if expanded, ok := rangeTargets(argument, ranges); ok {
						*targets = append(*targets, expanded...)
					} else if target, ok := buildTarget(argument); ok {
						*targets = append(*targets, target)
					} else if !literal {
						unresolved = append(unresolved, types.ExprString(argument))
					}
					if verb == "run" {
						break // the first positional is the program; the rest are its arguments
					}
				}
				value = !value && literal && slices.Contains(goValueFlags, "-"+strings.TrimLeft(text, "-"))
			}
			if !positional {
				*targets = append(*targets, ".")
			}
			break
		}
		return true
	})
	return builds, tests, unresolved, nil
}

// specArgv returns the elements of the string-slice literal a
// procgroup.Spec literal gives as its Argv, the argv procgroup.Run executes,
// or nil. A string slice elsewhere is data a test compares or hands to a
// planner, not a command it runs.
func specArgv(literal *ast.CompositeLit) []ast.Expr {
	switch spec := literal.Type.(type) {
	case *ast.SelectorExpr:
		if pkg, ok := spec.X.(*ast.Ident); !ok || pkg.Name != "procgroup" || spec.Sel.Name != "Spec" {
			return nil
		}
	case *ast.Ident:
		if spec.Name != "Spec" {
			return nil
		}
	default:
		return nil
	}
	for _, element := range literal.Elts {
		field, ok := element.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		if key, ok := field.Key.(*ast.Ident); !ok || key.Name != "Argv" {
			continue
		}
		argv, ok := field.Value.(*ast.CompositeLit)
		if !ok {
			return nil
		}
		slice, ok := argv.Type.(*ast.ArrayType)
		if !ok {
			return nil
		}
		if element, ok := slice.Elt.(*ast.Ident); !ok || element.Name != "string" {
			return nil
		}
		return argv.Elts
	}
	return nil
}

// goBinary reports whether expression names the go tool: a "go" literal or an
// identifier, or selected field, whose name contains "go" in any case.
func goBinary(expression ast.Expr) bool {
	switch expression := expression.(type) {
	case *ast.BasicLit:
		value, ok := stringLiteral(expression)
		return ok && value == "go"
	case *ast.Ident:
		return strings.Contains(strings.ToLower(expression.Name), "go")
	case *ast.SelectorExpr:
		return strings.Contains(strings.ToLower(expression.Sel.Name), "go")
	}
	return false
}

// buildTarget returns the package pattern argument spells, if it is one: a
// relative literal, or the "/..." pattern below the relative directory prefix
// of the leftmost literal of a concatenation.
func buildTarget(argument ast.Expr) (string, bool) {
	relative := func(value string) bool {
		return value == "." || strings.HasPrefix(value, "./") || strings.HasPrefix(value, "../")
	}
	if value, ok := stringLiteral(argument); ok {
		return value, relative(value)
	}
	binary, ok := argument.(*ast.BinaryExpr)
	if !ok || binary.Op != token.ADD {
		return "", false
	}
	for {
		left, ok := binary.X.(*ast.BinaryExpr)
		if !ok || left.Op != token.ADD {
			break
		}
		binary = left
	}
	prefix, ok := stringLiteral(binary.X)
	if !ok || !relative(prefix) {
		return "", false
	}
	directory := path.Dir(prefix + "x")
	if directory == "." {
		return "./...", true
	}
	if !strings.HasPrefix(directory, ".") {
		directory = "./" + directory
	}
	return directory + "/...", true
}

// literalRange is a `for _, name := range []string{...}` statement whose
// slice holds only string literals.
type literalRange struct {
	name       string
	start, end token.Pos
	values     []string
}

// literalRanges lists every range statement of file over a slice of string
// literals that binds its value to a name.
func literalRanges(file *ast.File) []literalRange {
	var ranges []literalRange
	ast.Inspect(file, func(node ast.Node) bool {
		statement, ok := node.(*ast.RangeStmt)
		if !ok {
			return true
		}
		value, ok := statement.Value.(*ast.Ident)
		if !ok || value.Name == "_" {
			return true
		}
		literal, ok := statement.X.(*ast.CompositeLit)
		if !ok || len(literal.Elts) == 0 {
			return true
		}
		if slice, ok := literal.Type.(*ast.ArrayType); !ok || !isIdent(slice.Elt, "string") {
			return true
		}
		var values []string
		for _, element := range literal.Elts {
			text, ok := stringLiteral(element)
			if !ok {
				return true
			}
			values = append(values, text)
		}
		ranges = append(ranges, literalRange{name: value.Name, start: statement.Body.Pos(), end: statement.Body.End(), values: values})
		return true
	})
	return ranges
}

func isIdent(expression ast.Expr, name string) bool {
	ident, ok := expression.(*ast.Ident)
	return ok && ident.Name == name
}

// rangeTargets returns the package patterns a "literal"+name concatenation
// spells when name is the value of the innermost enclosing literalRange: one
// target per range value, each a relative pattern buildTarget would accept
// as a literal (ASD-V0-611). Any other argument returns false, and the
// buildTarget over-approximation stands.
func rangeTargets(argument ast.Expr, ranges []literalRange) ([]string, bool) {
	binary, ok := argument.(*ast.BinaryExpr)
	if !ok || binary.Op != token.ADD {
		return nil, false
	}
	prefix, ok := stringLiteral(binary.X)
	if !ok {
		return nil, false
	}
	name, ok := binary.Y.(*ast.Ident)
	if !ok {
		return nil, false
	}
	var enclosing *literalRange
	for index := range ranges {
		candidate := &ranges[index]
		if candidate.start <= argument.Pos() && argument.End() <= candidate.end {
			if enclosing == nil || candidate.start >= enclosing.start {
				enclosing = candidate
			}
		}
	}
	if enclosing == nil || enclosing.name != name.Name {
		return nil, false
	}
	var targets []string
	for _, value := range enclosing.values {
		target, ok := buildTarget(&ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(prefix + value)})
		if !ok {
			return nil, false
		}
		targets = append(targets, target)
	}
	return targets, true
}

// stringLiteral returns the value of a string literal expression.
func stringLiteral(expression ast.Expr) (string, bool) {
	literal, ok := expression.(*ast.BasicLit)
	if !ok || literal.Kind != token.STRING {
		return "", false
	}
	value, err := strconv.Unquote(literal.Value)
	return value, err == nil
}

// listedDependencies memoizes the output of each distinct go list command, so
// test files that build the same targets list them once (ASD-V0-982). It maps
// a command key to its *listing, so concurrent files run each command once
// (DWC-V0-759).
var listedDependencies sync.Map

// goListSlots bounds the go list processes that every package's file
// goroutines start, across all packages at once, at checkWorkers: check makes
// it before any goroutine starts (DWC-V0-759, review 2026-11-07). A nil value,
// outside check, runs the command unbounded.
var goListSlots chan struct{}

// runGoList runs one go list command and returns its standard output; a test
// replaces it to observe how many commands run at once.
var runGoList = func(command *exec.Cmd) ([]byte, error) { return command.Output() }

// listing is one go list command's output or error.
type listing struct {
	once sync.Once
	out  []byte
	err  error
}

// dependencyDirectories lists, relative to root, the directory of every
// non-standard package that `go list -deps` of targets loads from inside root.
// Those directories are what a confined `go list` must read. A target resolves
// against the package directory, where `go test` runs, or, when no directory
// is there, against the root, where a test that sets the command's Dir to the
// root runs it; a target that is neither is an error, not a silent pass, which
// check reports as a finding of that package (ASD-V0-612). With test, the
// imports of the targets' test files are loaded too.
func dependencyDirectories(root, directory string, targets []string, test bool) ([]string, error) {
	var resolved []string
	for _, target := range targets {
		// A "/..." pattern resolves at its directory and keeps the suffix.
		target, below := strings.CutSuffix(target, "/...")
		var found string
		for _, base := range []string{directory, "."} {
			candidate := path.Join(base, target)
			if info, err := os.Stat(filepath.Join(root, filepath.FromSlash(candidate))); err == nil && info.IsDir() {
				found = candidate
				break
			}
		}
		if found == "" || found == ".." || strings.HasPrefix(found, "../") {
			return nil, fmt.Errorf("runs a go command on %s, which names no repository directory; spell the target as a literal package path, or range over a []string of literal names (ASD-V0-611)", target)
		}
		if below {
			found += "/..."
		}
		resolved = append(resolved, "./"+found)
	}
	arguments := []string{"list", "-deps", "-f", "{{if not .Standard}}{{.Dir}}{{end}}"}
	if test {
		arguments = append(arguments, "-test")
	}
	arguments = append(arguments, resolved...)
	key := root + "\x00" + strings.Join(arguments, "\x00")
	entry, _ := listedDependencies.LoadOrStore(key, &listing{})
	listed := entry.(*listing)
	listed.once.Do(func() {
		command := exec.Command("go", arguments...)
		command.Dir = root
		var stderr bytes.Buffer
		command.Stderr = &stderr
		if slots := goListSlots; slots != nil {
			slots <- struct{}{}
			defer func() { <-slots }()
		}
		if listed.out, listed.err = runGoList(command); listed.err != nil {
			listed.err = fmt.Errorf("go list -deps %s: %w: %s", strings.Join(resolved, " "), listed.err, strings.TrimSpace(stderr.String()))
		}
	})
	if listed.err != nil {
		return nil, listed.err
	}
	out := listed.out
	// One directory per line: a directory may contain spaces, so splitting at
	// whitespace would drop its fragments as outside the root.
	var directories []string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "" {
			continue
		}
		relative, err := filepath.Rel(root, line)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			continue
		}
		directories = append(directories, filepath.ToSlash(relative))
	}
	return directories, nil
}

// dependencyCovered reports whether a confined `go list` run by a test of
// directory may read the source files of dependency: it is the package
// directory or below it, or lies under a declared directory entry. Unlike
// covered, a directory above an entry is not enough: go list reads the
// directory's own files.
func dependencyCovered(directory, dependency string, entries []string) bool {
	if dependency == directory || strings.HasPrefix(dependency, directory+"/") {
		return true
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry, "/") && strings.HasPrefix(dependency+"/", entry) {
			return true
		}
	}
	return false
}

// buildGroup is one set of go command targets a test file spells; test marks
// verbs that also load test-file imports, and own marks targets naming the
// package's own directory.
type buildGroup struct {
	targets   []string
	test, own bool
}

// splitOwnTargets separates the "." targets, the package's own directory,
// from the others, so their findings can name the own-package remedies.
func splitOwnTargets(group buildGroup) []buildGroup {
	own, other := group, group
	own.targets, other.targets, own.own = nil, nil, true
	for _, target := range group.targets {
		if target == "." || target == "./" {
			own.targets = append(own.targets, target)
		} else {
			other.targets = append(other.targets, target)
		}
	}
	return []buildGroup{other, own}
}

// recordedAbove returns the recorded path of a package that is dependency or a
// directory above it (AFP-V0-847).
func recordedAbove(recorded map[string]string, dependency string) (string, bool) {
	for target := range recorded {
		if dependency == target || strings.HasPrefix(dependency, target+"/") {
			return target, true
		}
	}
	return "", false
}

// check returns the unrecorded findings and one report for each recorded
// literal that no test file names any more and each recorded whole-tree
// reason whose package no longer declares that entry.
func check(root string) ([]finding, []string, error) {
	// The memos hold the reads of one run only, so a later run sees edited files.
	parsedFiles.Clear()
	listedDependencies.Clear()
	goListSlots = make(chan struct{}, max(checkWorkers, 1))
	graph, err := affected.BuildPartial(context.Background(), root, golang.New())
	if err != nil {
		return nil, nil, err
	}
	if slices.Contains(graph.Frontier(), golang.FrontierReadScopesInvalid) {
		if reasons := unsupportedKeys(root, graph); len(reasons) > 0 {
			return nil, nil, errors.New(strings.Join(reasons, "\n"))
		}
		return nil, nil, errors.New(affected.ReadScopesPath + " is invalid, so no package is declared")
	}
	paths, err := tracked(root)
	if err != nil {
		return nil, nil, err
	}
	recorded, err := readLiterals(root)
	if err != nil {
		return nil, nil, err
	}
	sandboxes, err := readSandboxes(root)
	if err != nil {
		return nil, nil, err
	}
	trees, err := readTrees(root)
	if err != nil {
		return nil, nil, err
	}
	existence := graph.ExistenceReaderPackages()
	var units []affected.Unit
	for _, id := range graph.UnitIDs() {
		unit, _ := graph.Unit(id)
		// A read-scoped shell test (TSP-V0-950) is declared elsewhere; this
		// check covers Go packages only.
		if !unit.ReadScoped || len(unit.Tests) == 0 || !strings.HasPrefix(id, "go:") {
			continue
		}
		units = append(units, unit)
	}
	// DWC-V0-759 (V1-4238): each package is checked on its own, so the
	// packages run on a bounded pool (their go list calls and file parses
	// with them) and their results are merged in unit order: the findings,
	// the used literals and the first error are those of the sequential run.
	results := make([]unitResult, len(units))
	work := make(chan int)
	var group sync.WaitGroup
	for range min(checkWorkers, max(len(units), 1)) {
		group.Add(1)
		go func() {
			defer group.Done()
			for index := range work {
				results[index] = checkUnit(root, units[index], paths, recorded, sandboxes, trees, existence)
			}
		}()
	}
	for index := range units {
		work <- index
	}
	close(work)
	group.Wait()
	used, usedTrees := map[string]bool{}, map[string]bool{}
	var findings []finding
	for _, result := range results {
		if result.err != nil {
			return nil, nil, result.err
		}
		findings = append(findings, result.findings...)
		for _, key := range result.used {
			used[key] = true
		}
		for _, key := range result.usedTrees {
			usedTrees[key] = true
		}
	}
	var stale []string
	for directory, targets := range recorded {
		for target := range targets {
			if !used[directory+" "+target] {
				stale = append(stale, fmt.Sprintf("%s records %s %s, which no test file of the package names; remove it", literalsPath, directory, target))
			}
		}
	}
	for directory, entries := range trees {
		for entry := range entries {
			if !usedTrees[directory+" "+entry] {
				stale = append(stale, fmt.Sprintf("%s records a reason for %s %s, which %s no longer declares for that Go package; remove it (AFP-V0-3010)", treesPath, directory, entry, affected.ReadScopesPath))
			}
		}
	}
	slices.Sort(stale)
	return append(findings, droppedUnrecorded(root, graph)...), stale, nil
}

// droppedUnrecorded reports each package whose declaration the working tree
// drops while its tests, now unbounded, are not in units of the
// unbounded-readers record (AFP-V0-2541, V1-4532). That ratchet compares sets,
// so dropping a declaration also needs a units entry; an unreadable record is
// left to unbounded-readers-check.
func droppedUnrecorded(root string, graph *affected.Graph) []finding {
	dropped := droppedDeclarations(root)
	if len(dropped) == 0 {
		return nil
	}
	var record struct {
		Units []string `json:"units"`
	}
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(unboundedPath)))
	if err != nil && !errors.Is(err, fs.ErrNotExist) || err == nil && json.Unmarshal(raw, &record) != nil {
		return nil
	}
	unbounded := map[string]bool{}
	for _, id := range graph.UnboundedReaders() {
		if unit, ok := graph.Unit(id); ok && len(unit.Tests) > 0 && strings.HasPrefix(id, "go:") {
			unbounded[path.Dir(unit.Tests[0])] = true
		}
	}
	var findings []finding
	for _, directory := range dropped {
		if unbounded[directory] && !slices.Contains(record.Units, directory) {
			findings = append(findings, finding{pkg: directory, dropped: true})
		}
	}
	return findings
}

// droppedDeclarations lists, sorted, the package directories that HEAD's
// committed declaration names and the working tree's copy no longer does. Without Git,
// a commit or a readable committed declaration it lists none. tools/unbounded-readers holds
// the same reader; the two main packages cannot share it.
func droppedDeclarations(root string) []string {
	// "HEAD:./" resolves against root, not an enclosing repository's top level.
	command := exec.Command("git", "-C", root, "show", "HEAD:./"+affected.ReadScopesPath)
	command.Stderr = io.Discard
	committed, err := command.Output()
	if err != nil {
		return nil
	}
	current, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(affected.ReadScopesPath)))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	var before, after struct {
		Packages map[string]any `json:"packages"`
	}
	if json.Unmarshal(committed, &before) != nil || len(current) > 0 && json.Unmarshal(current, &after) != nil {
		return nil
	}
	var dropped []string
	for _, directory := range slices.Sorted(maps.Keys(before.Packages)) {
		if _, ok := after.Packages[directory]; !ok {
			dropped = append(dropped, directory)
		}
	}
	return dropped
}

// checkWorkers bounds how many packages check runs at once and, through
// goListSlots, how many go list processes their files run at once; parallelFiles
// runs a package's files on goroutines of their own (DWC-V0-759); a test sets
// them to 1 and false for the sequential order.
var (
	checkWorkers  = runtime.GOMAXPROCS(0)
	parallelFiles = true
)

// unitResult is one package's part of check: its findings in file order, the
// recorded literals it used, or the error that stops the check.
type unitResult struct {
	findings  []finding
	used      []string
	usedTrees []string
	err       error
}

// checkUnit checks the test files of one read-scoped package unit.
func checkUnit(root string, unit affected.Unit, paths map[string]bool, recorded map[string]map[string]string, sandboxes map[string]string, trees map[string]map[string]string, existence []string) unitResult {
	var result unitResult
	directory := path.Dir(unit.Tests[0])

	if reason, ok := sandboxes[directory]; ok {
		result.findings = append(result.findings, finding{pkg: directory, sandbox: reason})
		return result
	}
	for _, entry := range unit.ReadScope {
		if !wholeTree(entry) {
			continue
		}
		reason, ok := trees[directory][entry]
		if ok {
			result.usedTrees = append(result.usedTrees, directory+" "+entry)
			if _, tracked := treeReasonFile(root, paths, reason); tracked {
				continue
			}
		}
		result.findings = append(result.findings, finding{pkg: directory, tree: entry, reason: reason})
	}
	tokens, runs := make([][]string, len(unit.Tests)), make([][]string, len(unit.Tests))
	bodies := make([][]byte, len(unit.Tests))
	// The files run on their own goroutines (their go list calls are most of a
	// package's time), and their parts merge in file order (DWC-V0-759).
	parts := make([]unitResult, len(unit.Tests))
	var files sync.WaitGroup
	for index, file := range unit.Tests {
		files.Add(1)
		part := func() {
			defer files.Done()
			parts[index] = checkFile(root, directory, file, unit.ReadScope, recorded[directory], existence, &bodies[index], &tokens[index], &runs[index])
		}
		if parallelFiles {
			go part()
		} else {
			part()
		}
	}
	files.Wait()
	for _, part := range parts {
		if part.err != nil {
			return unitResult{err: part.err}
		}
		result.findings = append(result.findings, part.findings...)
		result.used = append(result.used, part.used...)
	}
	rootedBy, err := fileRootLocators(unit.Tests, bodies, directory)
	if err != nil {
		return unitResult{err: err}
	}
	exempt, err := tempRootOnly(unit.Tests, bodies)
	if err != nil {
		return unitResult{err: err}
	}
	marked, err := fixtureMarked(unit.Tests, bodies)
	if err != nil {
		return unitResult{err: err}
	}
	for index, file := range unit.Tests {
		seen := map[string]bool{}
		values := append(slices.Clone(tokens[index]), runs[index]...)
		for position, value := range values {
			// A token only //corvint:fixture-path literals hold is no read (ASD-V0-895).
			if marked[index][value] {
				continue
			}
			// A join run resolves against the package directory only: fixture
			// repositories join the same segments onto temporary roots, so a
			// run is no evidence of a repository-root read (V1-2117). Nor is a
			// token used only by temp-root-only functions (AFP-V0-828).
			rooted := rootedBy[index] != "" && position < len(tokens[index]) && !exempt[index][value]
			for _, target := range named(paths, directory, value, rooted) {
				if seen[target] || covered(directory, target, unit.ReadScope) {
					continue
				}
				seen[target] = true
				if _, ok := recorded[directory][target]; ok {
					result.used = append(result.used, directory+" "+target)
					continue
				}
				found := finding{pkg: directory, file: file, path: target}
				if target != path.Join(directory, value) {
					found.rootedBy = rootedBy[index]
				}
				result.findings = append(result.findings, found)
			}
		}
	}
	return result
}

// checkFile is checkUnit's first pass over one test file: it reads the file
// into body, its path tokens and join runs into tokens and runs, and returns
// the file's stat, go list and go build findings and the recorded literals
// those used.
func checkFile(root, directory, file string, scope []string, recorded map[string]string, existence []string, body *[]byte, tokens, runs *[]string) unitResult {
	var part unitResult
	var err error
	if *body, err = os.ReadFile(filepath.Join(root, filepath.FromSlash(file))); err != nil {
		return unitResult{err: err}
	}
	if *tokens, err = golang.FilePathTokens(file, *body, ""); err != nil {
		return unitResult{err: fmt.Errorf("%s: %w", file, err)}
	}
	if *runs, err = joinRuns(file, *body); err != nil {
		return unitResult{err: fmt.Errorf("%s: %w", file, err)}
	}
	if !slices.Contains(existence, directory) {
		sites, err := statReaders(file, *body)
		if err != nil {
			return unitResult{err: fmt.Errorf("%s: %w", file, err)}
		}
		for _, site := range sites {
			part.findings = append(part.findings, finding{pkg: directory, file: file, stat: site})
		}
	}
	targets, unresolvedListed, err := goListTargets(file, *body)
	if err != nil {
		return unitResult{err: fmt.Errorf("%s: %w", file, err)}
	}
	if len(targets) > 0 {
		dependencies, err := dependencyDirectories(root, directory, targets, false)
		if err != nil {
			part.findings = append(part.findings, finding{pkg: directory, file: file, refusal: err.Error()})
		}
		for _, dependency := range dependencies {
			if !dependencyCovered(directory, dependency, scope) {
				part.findings = append(part.findings, finding{pkg: directory, file: file, path: dependency, listed: true})
			}
		}
	}
	builds, tests, unresolvedBuilt, err := goBuildTargets(file, *body)
	if err != nil {
		return unitResult{err: fmt.Errorf("%s: %w", file, err)}
	}
	// TSP-V0-8132 (V1-5028): a go command whose target the file does not spell
	// reads packages the check cannot list, so a narrowed declaration could
	// drift unseen; only a package that declares a whole top-level tree, with
	// its measured reason (AFP-V0-3010), has admitted such a read.
	// A target recorded as "go-target:EXPR" in the literals file with its
	// reason (a temporary path outside the repository) is admitted and used.
	if !slices.ContainsFunc(scope, wholeTree) {
		var unresolved []string
		for _, expression := range append(unresolvedListed, unresolvedBuilt...) {
			if _, ok := recorded[goTargetRecord+expression]; ok {
				part.used = append(part.used, directory+" "+goTargetRecord+expression)
				continue
			}
			unresolved = append(unresolved, expression)
		}
		if len(unresolved) > 0 {
			part.findings = append(part.findings, finding{pkg: directory, file: file, refusal: fmt.Sprintf(
				"runs a go command on %s, which the check cannot resolve to a package path (a variable or helper parameter), so its entries in %s cannot be shown to cover what it builds or lists (TSP-V0-8132); spell the target as a literal package path, or a literal joined to a range over string literals (ASD-V0-611), declare the whole top-level tree it reads with a reason (AFP-V0-3010), or, when the target is a temporary path outside the repository, record %q for the package in %s with that reason",
				strings.Join(unresolved, ", "), affected.ReadScopesPath, goTargetRecord+unresolved[0], literalsPath)})
		}
	}
	var groups []buildGroup
	for _, group := range []buildGroup{{targets: builds}, {targets: tests, test: true}} {
		groups = append(groups, splitOwnTargets(group)...)
	}
	for _, group := range groups {
		if len(group.targets) == 0 {
			continue
		}
		dependencies, err := dependencyDirectories(root, directory, group.targets, group.test)
		if err != nil {
			part.findings = append(part.findings, finding{pkg: directory, file: file, refusal: err.Error()})
			continue
		}
		for _, dependency := range dependencies {
			if dependencyCovered(directory, dependency, scope) {
				continue
			}
			// A recorded path at or above the directory is a build the
			// confined shard never runs, such as a skipped live test.
			if target, ok := recordedAbove(recorded, dependency); ok {
				part.used = append(part.used, directory+" "+target)
				continue
			}
			part.findings = append(part.findings, finding{pkg: directory, file: file, path: dependency, built: true, own: group.own})
		}
	}
	return part
}

// unsupportedKeys names, for a declaration the planner found invalid, each key
// that binds no root-module package unit and why no confined shard can enforce
// it (AFP-V0-817): a dependent nested module (AFP-V0-582) is one synthetic unit
// with no files that the root module's go list ./... never lists, and any other
// directory without a package names no test process at all. A declaration that
// does not parse yields nothing, so the generic refusal stands.
func unsupportedKeys(root string, graph *affected.Graph) []string {
	body, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(affected.ReadScopesPath)))
	if err != nil {
		return nil
	}
	var declared struct {
		Packages map[string]any `json:"packages"`
	}
	if json.Unmarshal(body, &declared) != nil {
		return nil
	}
	packages := map[string]bool{}
	for _, id := range graph.UnitIDs() {
		unit, _ := graph.Unit(id)
		for _, file := range append(slices.Clone(unit.Sources), unit.Tests...) {
			packages[path.Dir(file)] = true
		}
	}
	var reasons []string
	for _, directory := range slices.Sorted(maps.Keys(declared.Packages)) {
		if packages[directory] {
			continue
		}
		if id, ok := dependentModule(root, graph, directory); ok {
			reasons = append(reasons, fmt.Sprintf("%s declares %q, the dependent nested module unit %s (AFP-V0-582), which has no files of its own and which the root module's go list ./... never lists, so no confined CI shard runs it under the AFP-V0-023 wrapper; remove the key (the module's own tests run from its directory)",
				affected.ReadScopesPath, directory, id))
			continue
		}
		reasons = append(reasons, fmt.Sprintf("%s declares %q, which holds no Go package unit of the root module, so no test process exists to confine; remove the key",
			affected.ReadScopesPath, directory))
	}
	return reasons
}

// dependentModule returns the synthetic unit of the dependent nested module
// whose go.mod sits in directory, if the plan observed one there.
func dependentModule(root string, graph *affected.Graph, directory string) (string, bool) {
	manifest, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(directory), "go.mod"))
	if err != nil {
		return "", false
	}
	for _, line := range strings.Split(string(manifest), "\n") {
		if fields := strings.Fields(line); len(fields) == 2 && fields[0] == "module" {
			id := "go:" + strings.Trim(fields[1], `"`)
			unit, ok := graph.Unit(id)
			return id, ok && golang.DependentModuleUnit(unit)
		}
	}
	return "", false
}

func run(root string, stdout, stderr io.Writer) int {
	root, err := filepath.Abs(root)
	if err != nil {
		fmt.Fprintln(stderr, "test-read-scopes-check:", err)
		return 2
	}
	findings, stale, err := check(root)
	if err != nil {
		fmt.Fprintln(stderr, "test-read-scopes-check:", err)
		return 2
	}
	// A stale entry only reports: failing on it would break a merge of one change
	// that drops a literal with another that still records it.
	for _, entry := range stale {
		fmt.Fprintln(stderr, "test-read-scopes-check:", entry)
	}
	for _, found := range findings {
		if found.dropped {
			fmt.Fprintf(stderr, "test-read-scopes-check: package %s is declared in %s at HEAD and not in the working tree, so its tests now read outside the package unbounded and run on every change, but units of %s do not list it; restore its entry in %s, or add %q to units of %s with a reasons entry naming the read (that ratchet compares sets, AFP-V0-025; AFP-V0-2541)\n",
				found.pkg, affected.ReadScopesPath, unboundedPath, affected.ReadScopesPath, found.pkg, unboundedPath)
			continue
		}
		if found.tree != "" {
			problem := fmt.Sprintf("%s gives no reason for it", treesPath)
			if found.reason != "" {
				name, _ := treeReasonFile(root, nil, found.reason)
				problem = fmt.Sprintf("its reason in %s begins with %q, which is no tracked file of the repository", treesPath, name)
			}
			fmt.Fprintf(stderr, "test-read-scopes-check: package %s declares the whole top-level tree %s in %s, which selects its tests for every edit under %s, and %s (AFP-V0-3010)\n"+
				"fix: narrow %q to the paths the package's tests read, measured by running them from the package directory and confirmed under the .github/testconfine wrapper (AFP-V0-3011); or, when a test walks, lists or globs the tree, checks the existence of paths read from data, or builds a target whose import closure the entries cannot list, add %q: \"<tracked file holding the read> <that read>\" under %q in %s\n",
				found.pkg, found.tree, affected.ReadScopesPath, found.tree, problem, found.tree, found.tree, found.pkg, treesPath)
			continue
		}
		if found.sandbox != "" {
			fmt.Fprintf(stderr, "test-read-scopes-check: package %s is declared in %s, but %s records that its tests launch a nested sandbox (%s), which the confined CI shard refuses; remove its entry and add it to units of %s with a reason (AFP-V0-615)\n",
				found.pkg, affected.ReadScopesPath, sandboxesPath, found.sandbox, unboundedPath)
			continue
		}
		if found.refusal != "" {
			fmt.Fprintf(stderr, "test-read-scopes-check: package %s: %s %s\n", found.pkg, found.file, found.refusal)
			continue
		}
		if found.stat != "" {
			fmt.Fprintf(stderr, "test-read-scopes-check: package %s: %s stats a repository path read from data, which neither its entries in %s nor the confined shard bound; declare the package and the manifest naming the paths in %s (AFP-V0-980, AFP-V0-981)\n",
				found.pkg, found.stat, affected.ReadScopesPath, affected.ExistenceReadersPath)
			continue
		}
		if found.listed {
			fmt.Fprintf(stderr, "test-read-scopes-check: package %s: %s runs go list -deps, which loads %s, outside its entries in %s; declare the directory there (AFP-V0-023)\n",
				found.pkg, found.file, found.path, affected.ReadScopesPath)
			continue
		}
		if found.built && found.own {
			// V1-3658: a build of the package itself reads its whole import
			// closure under confinement; name the two cheaper remedies.
			fmt.Fprintf(stderr, "test-read-scopes-check: package %s: %s builds its own package with go, which reads its import closure, including %s, outside its entries in %s; declare the directory there (AFP-V0-023), or run the already-built test binary instead of rebuilding the package (re-execute os.Args[0] with a marker environment variable, which reads no source), or, when the confined shard never runs that test, record %s for the package in %s with that reason (AFP-V0-847)\n",
				found.pkg, found.file, found.path, affected.ReadScopesPath, found.path, literalsPath)
			continue
		}
		if found.built {
			fmt.Fprintf(stderr, "test-read-scopes-check: package %s: %s builds repository source with go, which reads %s, outside its entries in %s; declare the directory there (AFP-V0-023)\n",
				found.pkg, found.file, found.path, affected.ReadScopesPath)
			continue
		}
		rooted := ""
		if found.rootedBy != "" {
			// V1-3234: name the literal and the rule that resolve the token from the root.
			rooted = fmt.Sprintf("; it is read from the repository root because %s, which locates the root (AFP-V0-021: such a literal in any test file makes the package's tokens root-relative; only a token whose every literal lies in a temp-root-only test function is exempt, AFP-V0-828)", found.rootedBy)
		}
		fmt.Fprintf(stderr, "test-read-scopes-check: package %s: %s names %s, outside its entries in %s; declare it there (AFP-V0-023), keep the read inside the package, or record in %s why it is no read, or end the line of a fixture-only literal with %s (ASD-V0-895)%s\n",
			found.pkg, found.file, found.path, affected.ReadScopesPath, literalsPath, fixtureMarker, rooted)
	}
	if len(findings) > 0 {
		return 1
	}
	fmt.Fprintln(stdout, "test-read-scopes-check: ok")
	return 0
}

func main() {
	root := flag.String("root", ".", "repository root")
	flag.Parse()
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: test-read-scopes-check [--root DIR]")
		os.Exit(2)
	}
	os.Exit(run(*root, os.Stdout, os.Stderr))
}

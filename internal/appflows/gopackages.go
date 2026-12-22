// SPDX-License-Identifier: Apache-2.0

package appflows

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/Beamfall/corvint/internal/gitstatus"
	"github.com/Beamfall/corvint/internal/testid"
	"github.com/Beamfall/corvint/internal/testinventory/reader"
)

// Why a legacy Go test key has no canonical package-level ID (CTI-V1-012).
const (
	LegacyKeyModuleUnknown = "module-not-established"
	LegacyKeyOtherModule   = "other-module"
	LegacyKeyNestedModule  = "nested-module"
	LegacyKeyVendored      = "vendored"
	LegacyKeyPackageAbsent = "package-absent"
)

// maxGoModBytes bounds the root go.mod read; a larger one establishes no module.
const maxGoModBytes = 1 << 20

// LegacyTestKey is a test link whose key names a Go package by its import path, the form before
// CTI-V1-012, with the canonical ID to write instead or why the commit gives none.
type LegacyTestKey struct {
	FlowID      string `json:"flow_id"`
	From        string `json:"from"`
	TestKey     string `json:"test_key"`
	Replacement string `json:"replacement,omitempty"`
	Reason      string `json:"reason,omitempty"`
}

// goPackages names Go packages of one repository canonically: `go:<import path>` reads as
// `go:<repo-relative directory>` only where a commit's own tree shows that the root module holds
// the package (CTI-V1-012). It reads each commit once. A nil goPackages names nothing.
type goPackages struct {
	ctx     context.Context
	git     testinventory.Git
	commits map[string]*goCommit
}

// goCommit is what one commit's tree says about Go packages.
type goCommit struct {
	module   string          // the root module path, "" when it cannot be established
	modules  map[string]bool // directories below the root that hold a go.mod of any kind
	packages map[string]bool // directories that hold a regular .go file
}

func newGoPackages(ctx context.Context, root string) *goPackages {
	return &goPackages{ctx: ctx, git: testinventory.Git{Root: root, Executable: gitstatus.Executable()}, commits: map[string]*goCommit{}}
}

func (g *goPackages) at(commit string) *goCommit {
	if known := g.commits[commit]; known != nil {
		return known
	}
	read := &goCommit{modules: map[string]bool{}, packages: map[string]bool{}}
	g.commits[commit] = read
	if !fullOID(commit) {
		return read
	}
	listing, err := g.git.Output(g.ctx, "ls-tree", "-r", "-z", "--full-tree", "--end-of-options", commit)
	if err != nil {
		return read
	}
	manifest := ""
	for entry := range bytes.SplitSeq(listing, []byte{0}) {
		meta, name, ok := strings.Cut(string(entry), "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 3 {
			continue
		}
		regular := strings.HasPrefix(fields[0], "100")
		switch {
		case name == "go.mod" && regular:
			manifest = fields[2]
		case path.Base(name) == "go.mod":
			read.modules[path.Dir(name)] = true
		case strings.HasSuffix(name, ".go") && regular:
			read.packages[path.Dir(name)] = true
		}
	}
	if manifest != "" {
		read.module = g.module(manifest)
	}
	return read
}

// module is the module path the go.mod blob gives, "" when it gives none. Git's own size for the
// blob is checked first, so an oversized one is never read.
func (g *goPackages) module(blob string) string {
	size, err := g.git.Output(g.ctx, "cat-file", "-s", blob)
	if err != nil {
		return ""
	}
	if bytes, err := strconv.ParseInt(strings.TrimSpace(string(size)), 10, 64); err != nil || bytes > maxGoModBytes {
		return ""
	}
	body, err := g.git.Output(g.ctx, "cat-file", "blob", blob)
	if err != nil {
		return ""
	}
	module, _ := goModulePath(string(body))
	return module
}

// fullOID reports a full lower-case SHA-1 or SHA-256 object name, so a stored commit is never read
// as a ref or an option.
func fullOID(name string) bool {
	return (len(name) == 40 || len(name) == 64) && strings.Trim(name, "0123456789abcdef") == ""
}

var errGoModule = errors.New("go.mod does not give one module path")

// goModulePath reads the one module directive of a go.mod, on its own line or alone in a module
// block. Anything it does not read exactly, a repeated directive, a raw string or a block comment,
// gives no path.
func goModulePath(body string) (string, error) {
	module, block, moduleBlock := "", false, false
	for line := range strings.Lines(body) {
		line, _, _ = strings.Cut(line, "//")
		fields := strings.Fields(line)
		switch {
		case strings.Contains(line, "/*"):
			return "", errGoModule
		case len(fields) == 0:
			continue
		case moduleBlock && fields[0] == ")" && len(fields) == 1:
			moduleBlock = false
			continue
		case moduleBlock:
			fields = append([]string{"module"}, fields...)
		case block:
			block = fields[0] != ")"
			continue
		case strings.Join(fields, "") == "module(":
			moduleBlock = true
			continue
		}
		block = fields[len(fields)-1] == "("
		if fields[0] != "module" && !strings.HasPrefix(fields[0], "module(") {
			continue
		}
		if block || module != "" || len(fields) != 2 || fields[0] != "module" {
			return "", errGoModule
		}
		module = fields[1]
		if strings.HasPrefix(module, `"`) {
			unquoted, err := strconv.Unquote(module)
			if err != nil {
				return "", errGoModule
			}
			module = unquoted
		}
		if module == "" || strings.ContainsAny(module, "`\"'() \t") {
			return "", errGoModule
		}
	}
	if module == "" || moduleBlock {
		return "", errGoModule
	}
	return module, nil
}

// directory is the directory of the root module's package importPath at commit, or why there is
// none. A package below a nested go.mod, under a vendor directory or with a vendored copy of the
// same import path is another module's or may be, so it is refused.
func (g *goPackages) directory(commit, importPath string) (dir, reason string) {
	at := g.at(commit)
	if at.module == "" {
		return "", LegacyKeyModuleUnknown
	}
	if slices.Contains(strings.Split(importPath, "/"), "vendor") || at.packages[path.Join("vendor", importPath)] {
		return "", LegacyKeyVendored
	}
	dir, ok := testid.GoModuleDir(at.module, ".")(importPath)
	if !ok {
		return "", LegacyKeyOtherModule
	}
	for parent := dir; parent != "."; parent = path.Dir(parent) {
		if at.modules[parent] {
			return "", LegacyKeyNestedModule
		}
	}
	if !at.packages[dir] {
		return "", LegacyKeyPackageAbsent
	}
	return dir, ""
}

// resolveUnit is the store's unit resolver: the canonical ID of a receipt's unit, a Go one read as
// the package it names at the receipt's commit. Only another module's Go unit is settled as no
// package of this repository: one of an unestablished module, or of a package the root module does
// not hold because it is nested, vendored or absent, may still have run a directory a test names, so
// it stays open.
func (g *goPackages) resolveUnit(commit, unit string) (string, bool) {
	importPath, ok := strings.CutPrefix(unit, "go:")
	if !ok {
		if id, ok := testid.FromUnit(unit, nil); ok {
			return id.String(), true
		}
		return "", true
	}
	dir, reason := g.directory(commit, importPath)
	if reason != "" {
		return "", reason == LegacyKeyOtherModule
	}
	id, err := testid.New(testid.Go, dir)
	if err != nil {
		return "", false
	}
	return id.String(), true
}

// isPackage reports whether key is already canonical at commit: its path is a package directory.
func (g *goPackages) isPackage(commit, key string) bool {
	id, ok := goPackageKey(key)
	return ok && g != nil && g.at(commit).packages[id.File]
}

// goPackageKey parses a package-level Go key, canonical or legacy.
func goPackageKey(key string) (testid.ID, bool) {
	id, err := testid.Parse(key)
	return id, err == nil && id.Runner == testid.Go && id.IsFileLevel()
}

// canonical is the package-level ID a Go package key names at commit: the key itself when its path
// is a package directory there, else the ID of its import path, else "". A legacy test-file key
// gives its file-level ID, so it still joins the receipts that carry the same unit.
func (g *goPackages) canonical(commit, key string) string {
	if g == nil {
		return ""
	}
	if _, ok := goPackageKey(key); !ok {
		id, ok := testid.FromUnit(key, nil)
		if !ok {
			return ""
		}
		return id.String()
	}
	if g.isPackage(commit, key) {
		return key
	}
	id, _ := g.resolveUnit(commit, key)
	return id
}

// legacyTestKeys lists the test links whose key is a Go import path rather than a canonical ID,
// whatever their review state, sorted. A key that is a package directory at the evaluated commit is
// canonical. One the root module does not claim and whose first element has no dot, as every
// fetched module path has, is read as the canonical ID of a package the commit no longer holds.
func (at head) legacyTestKeys(links []EvaluatedLink) []LegacyTestKey {
	var found []LegacyTestKey
	if at.packages == nil {
		return nil
	}
	for _, l := range links {
		id, ok := goPackageKey(l.Target.TestKey)
		if !ok || l.Target.Type != "test" || at.packages.isPackage(at.commit, l.Target.TestKey) {
			continue
		}
		first, _, _ := strings.Cut(id.File, "/")
		_, reason := at.packages.directory(at.commit, id.File)
		module := at.packages.at(at.commit).module
		claimed := module != "" && (id.File == module || strings.HasPrefix(id.File, module+"/"))
		if !claimed && !strings.Contains(strings.Trim(first, "."), ".") {
			continue
		}
		found = append(found, LegacyTestKey{FlowID: l.Flow, From: l.From, TestKey: l.Target.TestKey,
			Replacement: at.packages.canonical(at.commit, l.Target.TestKey), Reason: reason})
	}
	slices.SortFunc(found, func(a, b LegacyTestKey) int {
		return cmp.Or(strings.Compare(a.FlowID, b.FlowID), strings.Compare(a.From, b.From), strings.Compare(a.TestKey, b.TestKey))
	})
	return slices.Compact(found)
}

// SPDX-License-Identifier: Apache-2.0
package sessiontest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/Beamfall/corvint/internal/liveverify/affected/golang/typedreach"
)

// goUniverse is what confirming the planned Go universe found: the hidden
// patterns go test ./... needs beside it (AZU-V0-9923), and the planned
// packages the toolchain excludes whole, sorted (STR-V0-5802).
type goUniverse struct {
	hidden   []string
	excluded []string
}

// excludedGoReason explains one excluded package in a receipt's excluded list.
const excludedGoReason = ": build constraints exclude every Go file; not built or tested"

// goExclusionFields are the go list -json fields the exclusion proof reads.
const goExclusionFields = "ImportPath,GoFiles,CgoFiles,TestGoFiles,XTestGoFiles,IgnoredGoFiles,Module,Error"

// listedGoPackage is one go list -e -json record of those fields.
type listedGoPackage struct {
	ImportPath     string
	GoFiles        []string
	CgoFiles       []string
	TestGoFiles    []string
	XTestGoFiles   []string
	IgnoredGoFiles []string
	Module         *struct {
		Dir  string
		Main bool
		Path string
	}
	Error *struct{ Err string }
}

// goBuildFlags returns the flags that decide which files a go test build
// takes, for go list to answer under the same configuration, and whether
// every flag's effect is known.
func goBuildFlags(flags []string) ([]string, bool) {
	selecting, unknown := typedreach.BuildFlags(flags)
	return selecting, unknown == ""
}

// excludedGoPackages returns which of packages the toolchain itself reports as
// packages of the root module whose every Go file a build constraint excludes,
// each with its directory below the root as a ./ path. The answer comes from
// go list -e under the runner, environment and build flags of the tests, never
// from reading the source. A deleted, moved, empty or broken package carries
// another error and is left out, as is every package when the answer cannot be
// read, so the caller still refuses it (STR-V0-5802).
func (r *Runner) excludedGoPackages(ctx context.Context, deadline time.Time, runner string, env, flags, packages []string) (map[string]string, error) {
	buildFlags, known := goBuildFlags(flags)
	if !known || len(packages) == 0 {
		return nil, nil
	}
	args := append([]string{"list"}, buildFlags...)
	args = append(append(args, "-e", "-json="+goExclusionFields, "--"), packages...)
	output, err := r.probe(ctx, deadline, runner, "", env, args...)
	if errors.Is(err, errDiscoveryBudget) {
		return nil, err
	}
	if err != nil {
		return nil, nil
	}
	root, err := os.Stat(r.Root)
	if err != nil {
		return nil, nil
	}
	excluded := map[string]string{}
	for decoder := json.NewDecoder(bytes.NewReader(output)); ; {
		var pkg listedGoPackage
		if err := decoder.Decode(&pkg); errors.Is(err, io.EOF) {
			return excluded, nil
		} else if err != nil {
			return nil, nil
		}
		if slices.Contains(packages, pkg.ImportPath) && pkg.whollyExcluded(root) {
			excluded[pkg.ImportPath] = "." + strings.TrimPrefix(pkg.ImportPath, pkg.Module.Path)
		}
	}
}

// whollyExcluded reports a package of the module at root that has Go files,
// every one of them excluded by a build constraint.
func (p listedGoPackage) whollyExcluded(root os.FileInfo) bool {
	if p.Error == nil || !strings.HasPrefix(p.Error.Err, "build constraints exclude all Go files in ") {
		return false
	}
	if len(p.IgnoredGoFiles) == 0 || len(p.GoFiles)+len(p.CgoFiles)+len(p.TestGoFiles)+len(p.XTestGoFiles) != 0 {
		return false
	}
	if p.Module == nil || !p.Module.Main {
		return false
	}
	module, err := os.Stat(p.Module.Dir)
	return err == nil && os.SameFile(module, root)
}

// withoutExcludedGo removes the excluded packages from every root Go
// invocation, so go test is never given one, and returns with the rest one
// record of their units: no argv, no launch, each unit EXCLUDED. A unit is
// never dropped silently (STR-V0-004, STR-V0-5802).
func withoutExcludedGo(planned []Planned, excluded []string, adapterManifest string, version [2]string) ([]Planned, []Invocation) {
	isExcluded := func(unit Unit) bool {
		return slices.Contains(excluded, strings.TrimPrefix(unit.Unit, "go:"))
	}
	var kept []Planned
	var outcomes []Outcome
	for _, invocation := range planned {
		if invocation.Adapter != AdapterGo || invocation.Dir != "" || !slices.ContainsFunc(invocation.Units, isExcluded) {
			kept = append(kept, invocation)
			continue
		}
		var units []Unit
		for _, unit := range invocation.Units {
			if isExcluded(unit) {
				outcomes = append(outcomes, Outcome{Outcome: OutcomeExcluded, Slice: unit.Slice, Unit: unit.Unit})
				continue
			}
			units = append(units, unit)
		}
		if len(units) == 0 {
			continue
		}
		// Only whole packages share an invocation, one trailing argument each.
		argv := slices.Clone(invocation.Argv[:len(invocation.Argv)-len(invocation.Units)])
		for _, unit := range units {
			argv = append(argv, strings.TrimPrefix(unit.Unit, "go:"))
		}
		invocation.Argv, invocation.Units = argv, units
		kept = append(kept, invocation)
	}
	if len(outcomes) == 0 {
		return kept, nil
	}
	envDigest, _ := Digest([]string{})
	return kept, []Invocation{{
		Adapter: AdapterGo, AdapterManifest: adapterManifest, Argv: []string{}, Env: []string{}, EnvDigest: envDigest,
		Outcomes: outcomes, Runner: version[0], Version: version[1],
	}}
}

// withExcludedGo adds one entry per excluded package to a receipt's list,
// which it never shares with the manifest's.
func withExcludedGo(entries, excluded []string) []string {
	entries = slices.Clone(entries)
	for _, pkg := range excluded {
		if entry := "go:" + pkg + excludedGoReason; !slices.Contains(entries, entry) {
			entries = append(entries, entry)
		}
	}
	slices.Sort(entries)
	return entries
}

// BuildExcludedGoUnits returns the units, go:<package>, that entries of a
// receipt's excluded list record as excluded whole by build constraints. An
// entry left out of the run for another reason (STR-V0-069) is not one.
func BuildExcludedGoUnits(entries []string) []string {
	var units []string
	for _, entry := range entries {
		if unit, ok := strings.CutSuffix(entry, excludedGoReason); ok {
			units = append(units, unit)
		}
	}
	return units
}

// untestedGo returns why a run over units tested no Go when build constraints
// exclude every Go unit it selected, and "" when it selected no Go unit or one
// that excluded does not hold (STR-V0-5802).
func untestedGo(units []Unit, excluded []string) string {
	var packages []string
	for _, unit := range units {
		if unit.Adapter != AdapterGo && unit.Unit != "declared:go" {
			continue
		}
		if !slices.Contains(excluded, unit.Unit) {
			return ""
		}
		if pkg := strings.TrimPrefix(unit.Unit, "go:"); !slices.Contains(packages, pkg) {
			packages = append(packages, pkg)
		}
	}
	if len(packages) == 0 {
		return ""
	}
	return "no selected Go package was tested: build constraints exclude them all (" + strings.Join(packages, ", ") +
		"); declare the build tag in goFlags, or run the full gate"
}

// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/Beamfall/corvint/internal/gokernel"
	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/pathbrief"
	"github.com/Beamfall/corvint/internal/testevidencedoc"
	"github.com/Beamfall/corvint/internal/testrunner/killswitch"
)

// pathContextEvidenceReads bounds the retained test-evidence reads of one path brief.
const pathContextEvidenceReads = 512

// isPathContext reports whether the `context` arguments ask for the path brief (TBC-V1-009). It
// looks only where a flag can stand: the value that follows another flag is that flag's own, so
// task text given with `--task` still asks for the task form when it begins with `--path=`.
// Where a flag can stand, a token that begins with `--path=` is the flag, also when its value
// holds a space. That is how argparse reads a declared option, and it is what lets
// `--path=docs/my file.md` name a path; task text that begins so is passed with `--task`.
func isPathContext(rest []string) bool {
	for index := 0; index < len(rest); index++ {
		token := rest[index]
		if token == "--path" || strings.HasPrefix(token, "--path=") {
			return true
		}
		if argparseOptionLike(token) && !strings.Contains(token, "=") {
			index++
		}
	}
	return false
}

// parsePathContextArguments reads `context --path PATH [--path PATH ...]`. The path brief takes
// no ticket, task text or change range, so every other argument is refused (TBC-V1-009).
func parsePathContextArguments(options taskContextOptions, rest []string) (taskContextOptions, error) {
	for index := 0; index < len(rest); index++ {
		// The flag is split from an inline value first, so that a path with a space is a path.
		flag, value, inline := strings.Cut(rest[index], "=")
		if !argparseOptionLike(flag) {
			return options, pathContextRangeRefusal("a task text")
		}
		switch flag {
		case "--path":
		case "--task", "--base":
			return options, pathContextRangeRefusal(flag)
		case "--ticket":
			return options, argumentError("argument --path: not allowed with --ticket; ask for the ticket brief or the path brief, not both")
		default:
			return options, argumentError("argument --path: not allowed with " + flag)
		}
		if !inline {
			if index+1 >= len(rest) || argparseOptionLike(rest[index+1]) {
				return options, argumentError("argument --path: expected one argument")
			}
			value, index = rest[index+1], index+1
		}
		options.paths = append(options.paths, value)
	}
	return options, nil
}

func pathContextRangeRefusal(what string) error {
	return argumentError("argument --path: not allowed with " + what + "; the path brief reads the committed tree at HEAD and takes no task text or change range; the report for a change range is: corvint impact --base <sha>")
}

func pathContextFailure(err error) string {
	if errors.Is(err, pathbrief.ErrCleanupPermission) {
		return "permission denied while verifying Git process group cleanup; run in an environment that permits process group checks or try corvint impact PATH for supported files"
	}
	return "cannot read the committed tree at HEAD"
}

// runPathContext prints the path brief. It writes nothing, and a missing optional source never
// fails it (TBC-V1-011).
func runPathContext(ctx context.Context, options taskContextOptions, stdout, stderr io.Writer) int {
	paths := make([]string, len(options.paths))
	for index, value := range options.paths {
		normalized, err := pathbrief.NormalizePath(options.root, value)
		if err != nil {
			emitError(stderr, &gokernel.Error{Code: "path-outside-repository", Message: "argument --path: " + strconv.Quote(value) + " is not a path inside the repository"})
			return 2
		}
		paths[index] = normalized
	}
	brief, err := pathbrief.Build(ctx, options.root, paths, pathbrief.Sources{
		Tests: pathContextTests(options.root),
	})
	if err != nil {
		emitError(stderr, &gokernel.Error{Code: "path-brief-unavailable", Message: pathContextFailure(err)})
		return 2
	}
	if err := gokernel.WriteCanonicalJSON(stdout, brief); err != nil {
		emitError(stderr, &gokernel.Error{Code: "output-failed", Message: "cannot write path brief"})
		return 2
	}
	return 0
}

// pathContextTests is the tests source of the path brief: the affected plan of each file and the
// retained test evidence that names it.
func pathContextTests(root string) func(context.Context, string, [][]string) []pathbrief.TestsResult {
	return func(ctx context.Context, revision string, groups [][]string) []pathbrief.TestsResult {
		results := make([]pathbrief.TestsResult, len(groups))
		graph, planMissing := pathContextGraph(ctx, root, revision, groups)
		reads, evidenceMissing := 0, ""
		for index, files := range groups {
			result := &results[index]
			if result.PlanMissing = planMissing; graph != nil {
				pathContextPlan(graph, files, result)
			}
			for _, file := range files {
				if evidenceMissing == "" && reads == pathContextEvidenceReads {
					evidenceMissing = "over-" + strconv.Itoa(pathContextEvidenceReads) + "-files"
				}
				if evidenceMissing != "" {
					break
				}
				document := testevidencedoc.Read(ctx, root, testevidencedoc.Query{Path: file, Revision: revision})
				if reads++; pathContextNothingRetained(document) {
					evidenceMissing = pathContextReasons(document.Reasons, "no-retained-record")
					break
				}
				if document.Status != "OBSERVED" {
					result.EvidenceMissing = pathContextReasons(document.Reasons, "unknown")
				}
				for _, match := range document.Matches {
					result.Evidenced = append(result.Evidenced, pathbrief.EvidencedTest{Test: match.Test, Component: match.Component, RecordCommit: match.RecordCommit})
				}
			}
			if evidenceMissing != "" {
				result.EvidenceMissing = evidenceMissing
			}
		}
		return results
	}
}

// pathContextNothingRetained reports whether a read saw no retained record at all, so that no
// other file has one either. A record that does not reach the asked file is left out of the
// document but still leaves its own reason, so an empty record list alone does not show it.
func pathContextNothingRetained(document testevidencedoc.Document) bool {
	if len(document.Records) != 0 || !slices.Contains(document.Reasons, "no-fresh-record") {
		return false
	}
	return !slices.ContainsFunc(document.Reasons, func(reason string) bool {
		switch reason {
		case "identity-missing", "malformed-record", "run-context-unresolved", "stale-record", "component-unavailable":
			return true
		}
		return false
	})
}

func pathContextReasons(reasons []string, fallback string) string {
	if len(reasons) == 0 {
		return fallback
	}
	return strings.Join(reasons, "+")
}

// pathContextGraph compiles the affected graph once for every file the brief asks about. It
// returns why the plan is missing when it cannot.
func pathContextGraph(ctx context.Context, root, revision string, groups [][]string) (*affected.Graph, string) {
	files := affected.NormalizePaths(slices.Concat(groups...))
	// NMS-V1-008: the brief lists a narrowed plan, so with the kill switch set
	// it lists none and names why.
	if selectionSwitch, err := affectedSelectionSwitch(); err != nil {
		return nil, pathContextRefusalCode(err)
	} else if withConfirmedMisses(ctx, root, selectionSwitch, true, revision).Active() {
		return nil, killswitch.Reason
	}
	switch {
	case len(files) == 0:
		return nil, "no-file-at-head"
	case len(files) > affectedMaxPathList:
		return nil, "over-" + strconv.Itoa(affectedMaxPathList) + "-files"
	}
	arguments := []string{"--root", root, "affected"}
	for _, file := range files {
		arguments = append(arguments, "--path", file)
	}
	invocation, _, err := parseAffectedInvocation(arguments)
	if err != nil {
		return nil, pathContextRefusalCode(err)
	}
	receipt, graph, err := compileAffectedGraph(ctx, invocation)
	switch {
	case err != nil:
		return nil, pathContextRefusalCode(err)
	case receipt.Revision != revision:
		return nil, "revision-moved"
	}
	return graph, ""
}

func pathContextRefusalCode(err error) string {
	var refusal *gokernel.Error
	if errors.As(err, &refusal) && refusal.Code != "" {
		return refusal.Code
	}
	return "plan-unavailable"
}

// How the path brief treats one selection of the affected plan.
const (
	pathContextListed = iota
	pathContextShared
	pathContextOmitted
)

// pathContextSelection is the listing rule of the TBC-V1-013 coverage check. A make target or a
// CI job runs tests and is not one, so it is omitted, also when it is selected as a frontier
// site. A unit selected only as an unbounded reader is counted. Every other selection is listed,
// and that includes a declared consumer, which is a runnable test although its selection
// carries a kind.
func pathContextSelection(selection affected.Selection) int {
	switch {
	case selection.Kind == affected.SelectionKindDriverTarget || selection.Kind == affected.SelectionKindCIJob || selection.Witness.Kind == affected.WitnessFrontierSite:
		return pathContextOmitted
	case selection.Witness.Kind == affected.WitnessUnboundedReader:
		return pathContextShared
	}
	return pathContextListed
}

// pathContextPlan selects each file alone over the shared graph and merges the selections.
func pathContextPlan(graph *affected.Graph, files []string, result *pathbrief.TestsResult) {
	reasons, shared := map[string]string{}, map[string]bool{}
	result.Scope = "BOUNDED"
	for _, file := range files {
		plan := affected.SelectLinked(graph, []string{file})
		if plan.Scope != "BOUNDED" {
			result.Scope = plan.Scope
		}
		for _, selection := range plan.Selected {
			switch pathContextSelection(selection) {
			case pathContextShared:
				shared[selection.UnitID] = true
			case pathContextListed:
				if _, listed := reasons[selection.UnitID]; !listed {
					reasons[selection.UnitID] = selection.Witness.Kind
				}
			}
		}
	}
	for unit, reason := range reasons {
		delete(shared, unit)
		result.Planned = append(result.Planned, pathbrief.PlannedTest{Test: unit, Reason: reason})
	}
	result.SharedReaders = len(shared)
}

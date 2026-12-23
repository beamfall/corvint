// SPDX-License-Identifier: Apache-2.0

package appflows

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/gitrun"
	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/languages"
)

func reachCitations(t *testing.T, result LinkProposals) []string {
	t.Helper()
	var citations []string
	for _, p := range result.Proposals {
		citations = appendUnique(citations, p.Evidence[2])
	}
	if len(citations) == 0 {
		t.Fatal("no proposals to cite reach")
	}
	return citations
}

// A commit whose graph needs more than the frozen 1,024 operations still gets its reach (V1-5842).
func TestFLPV1003GraphBudgetScalesWithCommit(t *testing.T) {
	f := linkFixture(t)
	for i := range 600 {
		writeRaw(t, f.root, fmt.Sprintf("wide/d%03d/m.ts", i), []byte("export const n = 1;\n"))
	}
	f.head = commitAll(t, f.root, "many directories")
	result, err := ProposeLinks(t.Context(), f.root, "checkout", true)
	if err != nil {
		t.Fatal(err)
	}
	citations := reachCitations(t, result)
	if !slices.ContainsFunc(citations, func(c string) bool {
		return strings.HasPrefix(c, "static-reach:"+f.head+":") && strings.HasSuffix(c, cartFile)
	}) {
		t.Fatalf("no measured reach: %q", citations)
	}
	for _, c := range citations {
		if c != absentReach && !strings.HasPrefix(c, "static-reach:"+f.head+":") {
			t.Fatalf("graph problem on a buildable commit: %q", c)
		}
	}
	// Selection reads the working tree without a Git budget, so the accepted link narrows here too.
	acceptCart(t, f, linkedCart)
	disk, err := affected.Build(t.Context(), f.root, languages.All()...)
	if err != nil {
		t.Fatal(err)
	}
	plan := JoinFlowPlan(t.Context(), f.root, disk, affected.Select(disk, []string{"e2e/search.spec.ts"}), "")
	if kept, ok := e2eEntry(plan, cartFile); !ok || !slices.Equal(kept.TestKeys, []string{otherCart}) {
		t.Fatalf("accepted link did not narrow: %+v; unknown %+v", kept, plan.Unknown)
	}
	// The commit must really be past the frozen bound, or this test shows nothing.
	bound := proposalGraphOperations
	defer func() { proposalGraphOperations = bound }()
	proposalGraphOperations = func(map[string]string) int { return gitrun.DefaultOperations }
	if graph, err := proposalGraph(t.Context(), f.root, f.head, nil); graph != nil || err == nil {
		t.Fatal("the fixture fits the frozen bound")
	}
}

func TestFLPV1003GraphBudgetIsBounded(t *testing.T) {
	if got, want := proposalGraphOperations(map[string]string{"a/b/c.ts": "", "a/d.ts": ""}), 1024+4*(2+3); got != want {
		t.Fatalf("operations %d, want %d", got, want)
	}
	files := make(map[string]string, affected.MaxWalkEntries)
	for i := range affected.MaxWalkEntries {
		files[fmt.Sprintf("f%d", i)] = ""
	}
	if got := proposalGraphOperations(files); got != 1_601_024 {
		t.Fatalf("largest bound %d", got)
	}
}

// Without a graph the proposal names the cause, repeats it exactly and can still be accepted,
// and scores what the other inputs earned.
func TestFLPV1003UnbuiltGraphIsCited(t *testing.T) {
	// The smaller bound runs out while listing directories, the larger one while reading files.
	for _, operations := range []int{8, 18} {
		t.Run(fmt.Sprint(operations), func(t *testing.T) { unbuiltGraphIsCited(t, operations) })
	}
}

func unbuiltGraphIsCited(t *testing.T, operations int) {
	f := linkFixture(t)
	bound := proposalGraphOperations
	defer func() { proposalGraphOperations = bound }()
	proposalGraphOperations = func(map[string]string) int { return operations }
	result, err := ProposeLinks(t.Context(), f.root, "checkout", true)
	if err != nil {
		t.Fatal(err)
	}
	citations := reachCitations(t, result)
	if len(citations) != 1 || !strings.HasPrefix(citations[0], absentReach+": import graph not built, reach not measured: ") ||
		!strings.Contains(citations[0], fmt.Sprintf("budget exhausted at its %d-operation bound", operations)) {
		t.Fatalf("citations %q", citations)
	}
	if listing := strings.Contains(citations[0], affected.ErrWalkUnreadable.Error()); listing != (operations == 8) {
		t.Fatalf("bound %d stopped elsewhere: %q", operations, citations[0])
	}
	for _, p := range result.Proposals {
		if p.Test == linkedCart && p.Confidence != "0.60" || p.Formula != confidenceFormula {
			t.Fatalf("score or formula changed: %+v", p)
		}
	}
	acceptCart(t, f, linkedCart)
	d, err := ReadFlowsDeclaration(f.root)
	if err != nil || len(d.Links) != 1 || d.Links[0].Evidence[2] != citations[0] {
		t.Fatalf("accepted record %+v, %v", d, err)
	}
}

func TestFLPV1003ReachCitationStates(t *testing.T) {
	f := linkFixture(t)
	graph, err := affected.Build(t.Context(), f.root, languages.All()...)
	if err != nil {
		t.Fatal(err)
	}
	problem := errors.New("read " + f.root + "/a.ts:\n\tbad \xff")
	if got := absentReachCitation(f.root, graph, nil); got != "static-reach:absent" {
		t.Fatal(got)
	}
	if got := absentReachCitation(f.root, nil, problem); got != "static-reach:absent: import graph not built, reach not measured: read ./a.ts: bad ?" {
		t.Fatal(got)
	}
	if got := absentReachCitation(f.root, graph, problem); got != "static-reach:absent: import graph partial, reach not fully measured: read ./a.ts: bad ?" {
		t.Fatal(got)
	}
	if got := absentReachCitation(f.root, nil, errors.New(strings.Repeat("é", maxReachCause))); len(got) > maxReachCause+128 || !strings.HasSuffix(got, "é...") {
		t.Fatalf("unbounded cause: %d bytes", len(got))
	}
}

// Proposals read the commit. A declaration only in the working tree is an error, not "no flows".
func TestFLPV1001UncommittedDeclaration(t *testing.T) {
	f := linkFixture(t)
	declaration := readFile(t, f.root, FlowsDeclarationPath)
	if err := os.Remove(filepath.Join(f.root, filepath.FromSlash(FlowsDeclarationPath))); err != nil {
		t.Fatal(err)
	}
	f.head = commitAll(t, f.root, "no declaration")
	private := filepath.Join(f.root, ".git", "corvint", proposalFile)

	// No declaration anywhere keeps its results.
	result, err := ProposeLinks(t.Context(), f.root, "", false)
	if err != nil || len(result.Proposals) != 0 || result.Commit != f.head {
		t.Fatalf("no declaration: %+v, %v", result, err)
	}
	if _, err := ProposeLinks(t.Context(), f.root, "checkout", false); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("no declaration with a flow: %v", err)
	}
	before, err := os.ReadFile(private)
	if err != nil {
		t.Fatal(err)
	}

	writeRaw(t, f.root, FlowsDeclarationPath, []byte(declaration))
	plain := func(err error) bool {
		return err != nil && strings.Contains(err.Error(), FlowsDeclarationPath) && strings.Contains(err.Error(), "flows are read from the commit")
	}
	for _, flow := range []string{"", "checkout"} {
		if _, err := ProposeLinks(t.Context(), f.root, flow, false); !plain(err) {
			t.Fatalf("flow %q: %v", flow, err)
		}
	}
	if after, err := os.ReadFile(private); err != nil || string(after) != string(before) {
		t.Fatalf("refused proposal replaced the private file: %v", err)
	}
	if _, err := AcceptLinks(t.Context(), f.root, "checkout", "Reviewer", "", nil); !plain(err) {
		t.Fatalf("accept: %v", err)
	}
}

// A link narrows only on a built graph: without one its test keeps running (FLP-V1-010).
func TestFLPV1010NoGraphNeverNarrows(t *testing.T) {
	f := linkFixture(t)
	acceptCart(t, f, linkedCart)
	graph, err := affected.Build(t.Context(), f.root, languages.All()...)
	if err != nil {
		t.Fatal(err)
	}
	selection := affected.Select(graph, []string{"e2e/search.spec.ts"})
	built, _ := e2eEntry(JoinFlowPlan(t.Context(), f.root, graph, selection, ""), cartFile)
	if slices.Contains(built.TestKeys, linkedCart) {
		t.Fatalf("the built graph does not narrow, so this test shows nothing: %+v", built)
	}
	plan := JoinFlowPlan(t.Context(), f.root, nil, selection, "")
	if !slices.ContainsFunc(plan.E2E.Selected, func(s affected.E2ESelection) bool {
		return slices.Contains(s.TestKeys, linkedCart) && slices.Contains(s.Reasons, linkUnknown)
	}) {
		t.Fatalf("narrowed without a graph: %+v", plan.E2E)
	}
}

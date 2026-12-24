// SPDX-License-Identifier: Apache-2.0

package appflows

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/cem/gitauth"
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

// Many importers of the same few files read each file once, so the bound still suffices.
func TestFLPV1003SharedImportsAreReadOnce(t *testing.T) {
	f := linkFixture(t)
	var imports strings.Builder
	for i := range 16 {
		writeRaw(t, f.root, fmt.Sprintf("shared/j%d.json", i), []byte("{}\n"))
		fmt.Fprintf(&imports, "import j%d from '../shared/j%d.json';\n", i, i)
	}
	for i := range 300 {
		writeRaw(t, f.root, fmt.Sprintf("importers/m%d.ts", i), []byte(imports.String()))
	}
	f.head = commitAll(t, f.root, "shared imports")
	result, err := ProposeLinks(t.Context(), f.root, "checkout", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range reachCitations(t, result) {
		if strings.HasPrefix(c, absentReach+":") {
			t.Fatalf("graph not built: %q", c)
		}
	}
}

// ProposeLinks passes the commit's blobs to the graph build, so files with one content cost one read
// together. Reading each path alone would need more operations than this bound allows.
func TestFLPV1003IdenticalFilesAreReadOnce(t *testing.T) {
	const identical = 60
	f := linkFixture(t)
	for i := range identical {
		writeRaw(t, f.root, fmt.Sprintf("copies/m%d.ts", i), []byte("export const n = 1;\n"))
	}
	f.head = commitAll(t, f.root, "identical files")
	bound := proposalGraphOperations
	defer func() { proposalGraphOperations = bound }()
	proposalGraphOperations = func(map[string]string) int { return identical }
	result, err := ProposeLinks(t.Context(), f.root, "checkout", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range reachCitations(t, result) {
		if strings.HasPrefix(c, absentReach+":") {
			t.Fatalf("graph not built: %q", c)
		}
	}
	// Without the blobs the same build must run out, or this test shows nothing.
	if _, err := proposalGraph(t.Context(), f.root, f.head, nil); err == nil {
		t.Fatal("the fixture fits the bound without shared reads")
	}
}

// A kept body answers only a limit that admits it; a smaller limit is still refused.
func TestFLPV1003KeptBodyHonoursLimit(t *testing.T) {
	f := linkFixture(t)
	repo, err := gitauth.Open(f.root, gitrun.NewBudget(gitrun.DefaultOperations, gitrun.DefaultTotalBudget))
	if err != nil {
		t.Fatal(err)
	}
	defer repo.BeginObjectSession()()
	revision, err := repo.RevisionFS(t.Context(), f.head, affected.MaxSourceBytes)
	if err != nil {
		t.Fatal(err)
	}
	source := &proposalSource{revisionSource: revision.(revisionSource), bodies: map[string]readBody{}}
	want := readFile(t, f.root, cartFile)
	for range 2 {
		if got, err := fs.ReadFile(source, cartFile); err != nil || string(got) != want {
			t.Fatalf("read %q, %v", got, err)
		}
	}
	if _, err := source.OpenBounded(cartFile, len(want)); err != nil {
		t.Fatal(err)
	}
	if _, err := source.OpenBounded(cartFile, len(want)-1); err == nil {
		t.Fatal("a kept body passed a smaller limit")
	}
}

// A bare citation is not a claim that every import was resolved: the test's own import can be
// one the build recorded as unresolved.
func TestFLPV1003BareAbsentAllowsUnresolvedImports(t *testing.T) {
	f := linkFixtureWithSource(t, "import { go } from '@app/middle';\ntest('checkout',()=>go());\ntest('guest',()=>{});\n")
	graph, err := proposalGraph(t.Context(), f.root, f.head, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(graph.Frontier(), func(e string) bool { return strings.Contains(e, "@app/middle") }) {
		t.Fatalf("no unresolved import in the frontier: %v", graph.Frontier())
	}
	result, err := ProposeLinks(t.Context(), f.root, "checkout", true)
	if err != nil {
		t.Fatal(err)
	}
	if citations := reachCitations(t, result); !slices.Contains(citations, absentReach) {
		t.Fatalf("citations %q", citations)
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

// A committed symlink is in the commit, so the refusal must not ask for it to be committed.
func TestFLPV1001DeclarationNotARegularFile(t *testing.T) {
	f := linkFixture(t)
	path := filepath.Join(f.root, filepath.FromSlash(FlowsDeclarationPath))
	writeRaw(t, f.root, ".corvint/real.json", []byte(readFile(t, f.root, FlowsDeclarationPath)))
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real.json", path); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	commitAll(t, f.root, "symlinked declaration")
	for _, flow := range []string{"", "checkout"} {
		_, err := ProposeLinks(t.Context(), f.root, flow, false)
		if err == nil || !strings.Contains(err.Error(), "is not a regular file in the HEAD commit") {
			t.Fatalf("flow %q: %v", flow, err)
		}
	}
}

// A committed symlink in place of .corvint hides whether a declaration exists, so a proposal
// refuses even with no declaration in the working tree and no flow named.
func TestFLPV1001DeclarationParentNotADirectory(t *testing.T) {
	f := linkFixture(t)
	parent := filepath.Join(f.root, ".corvint")
	if err := os.RemoveAll(parent); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing", parent); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	commitAll(t, f.root, "symlinked parent")
	for _, flow := range []string{"", "checkout"} {
		_, err := ProposeLinks(t.Context(), f.root, flow, false)
		if err == nil || !strings.Contains(err.Error(), ".corvint is a symbolic link or submodule in the HEAD commit") {
			t.Fatalf("flow %q: %v", flow, err)
		}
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
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("a missing graph was used: %v", r)
		}
	}()
	plan := JoinFlowPlan(t.Context(), f.root, nil, selection, "")
	if !slices.ContainsFunc(plan.E2E.Selected, func(s affected.E2ESelection) bool {
		return slices.Contains(s.TestKeys, linkedCart) && slices.Contains(s.Reasons, linkUnknown)
	}) {
		t.Fatalf("narrowed without a graph: %+v", plan.E2E)
	}
}

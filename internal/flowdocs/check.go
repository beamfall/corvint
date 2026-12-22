package flowdocs

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Beamfall/corvint/internal/cem/gitauth"
	"github.com/Beamfall/corvint/internal/contextindex"
	"github.com/Beamfall/corvint/internal/doccorpus"
	"github.com/Beamfall/corvint/internal/docworktree"
	"github.com/Beamfall/corvint/internal/gitrun"
)

type AnchorCheck struct {
	State  string            `json:"state"`
	Before doccorpus.Anchor  `json:"before"`
	After  *doccorpus.Anchor `json:"after,omitempty"`
	Reason string            `json:"reason"`
	// Symbol is the live re-resolution of an imported anchor that names a
	// symbol (AFU-V1-090).
	Symbol *doccorpus.SymbolAnchorCheck `json:"symbol,omitempty"`
}
type BindingCheck struct {
	ID       string            `json:"id"`
	State    string            `json:"state"`
	Before   doccorpus.Anchor  `json:"before"`
	After    *doccorpus.Anchor `json:"after,omitempty"`
	Reason   string            `json:"reason"`
	Evidence []AnchorCheck     `json:"evidence"`
}
type OpaqueChange struct {
	Path   string `json:"path"`
	Before string `json:"before"`
	After  string `json:"after"`
}

type Check struct {
	OpaqueChanges     []OpaqueChange       `json:"opaque_changes"`
	Source            doccorpus.Repository `json:"source"`
	Target            doccorpus.Repository `json:"target"`
	Bindings          []BindingCheck       `json:"bindings"`
	Added             []string             `json:"added"`
	Retired           []string             `json:"retired"`
	OutputDifferences []string             `json:"output_differences"`
	// Output is CHECKED when the rendered pages were compared with a directory, else NOT_CHECKED
	// with OutputReason, and the check is then never clean (DMF-V1-007). OutputDir names the
	// compared directory: the --output-dir given, or the one the manifest records.
	Output       string `json:"output"`
	OutputReason string `json:"output_reason,omitempty"`
	// OutputHint names the flag that makes a NOT_CHECKED output comparable (AFU-V1-110).
	OutputHint string `json:"output_hint,omitempty"`
	OutputDir  string `json:"output_dir,omitempty"`
	// AddedGaps and RetiredGaps are the manifest gaps only the target or only the previous
	// generation has: a README does not list them, so nothing else reports the change (AFU-V1-045).
	// An opaque gitlink's gap is in OpaqueChanges instead. Absent when the gaps are the same.
	AddedGaps   []string `json:"added_gaps,omitempty"`
	RetiredGaps []string `json:"retired_gaps,omitempty"`
	Clean       bool     `json:"clean"`
	// Worktree says whether the worktree differs from HEAD under the scope and the compared output
	// directory (DMF-V1-005); bindings stay answers about the named revisions.
	Worktree *docworktree.Status `json:"worktree,omitempty"`
}
type checkItem struct {
	anchors  []doccorpus.Anchor
	imported bool
}

func collectBindings(m Manifest) map[string]checkItem {
	r := map[string]checkItem{}
	for _, f := range m.Flows {
		// The flow item also binds its static call inventory, which the
		// flow-diagram page and same-file depends_on relations render: a body
		// edit that adds, removes or changes a call is drift even when the
		// declaration line and every claim span are unchanged.
		anchors := []doccorpus.Anchor{f.Paragraphs[0].Anchor}
		for _, c := range f.Calls {
			anchors = append(anchors, c.Anchor)
		}
		r[f.ID] = checkItem{anchors: anchors}
		for _, p := range f.Paragraphs {
			anchors := []doccorpus.Anchor{p.Anchor}
			if p.Imported {
				anchors = p.Bindings
			}
			r[p.ID] = checkItem{anchors: anchors, imported: p.Imported}
		}
	}
	for _, c := range m.Provider.Claims {
		r[c.ID] = checkItem{anchors: c.Evidence.Anchors}
	}
	return r
}

// gapsOnlyIn lists the gaps of m that other does not have, without the gaps of opaque gitlinks.
func gapsOnlyIn(m, other Manifest) []string {
	known := map[string]bool{}
	for _, gap := range other.Gaps {
		known[gap] = true
	}
	for _, link := range m.OpaqueGitlinks {
		known[gitlinkGap(link)] = true
	}
	only := []string{}
	for _, gap := range m.Gaps {
		if !known[gap] {
			only = append(only, gap)
		}
	}
	return only
}

func CheckRevision(ctx context.Context, root string, previous []byte, revision, output string) (Check, error) {
	old, err := Open(ctx, root, previous)
	if err != nil {
		return Check{}, err
	}
	// A declared inventory keeps its identities at the target revision
	// (AFU-V1-105).
	flows, err := old.Manifest.inventoryInput()
	if err != nil {
		return Check{}, err
	}
	current, err := Generate(ctx, root, Options{Revision: revision, Scope: old.Manifest.Scope, Flows: flows})
	if err != nil {
		return Check{}, err
	}
	result := Check{Source: old.Manifest.Source, Target: current.Manifest.Source, Bindings: []BindingCheck{}, Added: []string{}, Retired: []string{}, OutputDifferences: []string{}, Clean: true}
	oldLinks, newLinks := map[string]string{}, map[string]string{}
	paths := map[string]bool{}
	for _, link := range old.Manifest.OpaqueGitlinks {
		oldLinks[link.Path] = link.Commit
		paths[link.Path] = true
	}
	for _, link := range current.Manifest.OpaqueGitlinks {
		newLinks[link.Path] = link.Commit
		paths[link.Path] = true
	}
	result.OpaqueChanges = []OpaqueChange{}
	for name := range paths {
		if oldLinks[name] != newLinks[name] {
			result.OpaqueChanges = append(result.OpaqueChanges, OpaqueChange{Path: name, Before: oldLinks[name], After: newLinks[name]})
			result.Clean = false
		}
	}
	sort.Slice(result.OpaqueChanges, func(i, j int) bool { return result.OpaqueChanges[i].Path < result.OpaqueChanges[j].Path })
	result.AddedGaps, result.RetiredGaps = gapsOnlyIn(current.Manifest, old.Manifest), gapsOnlyIn(old.Manifest, current.Manifest)
	if len(result.AddedGaps)+len(result.RetiredGaps) > 0 {
		result.Clean = false
	}
	before, after := collectBindings(old.Manifest), collectBindings(current.Manifest)
	keys := []string{}
	for id := range before {
		keys = append(keys, id)
	}
	sort.Strings(keys)
	memo := map[string]AnchorCheck{}
	scanBytes := 0
	var auth *gitauth.Repository
	var index *contextindex.Index
	var resolver *doccorpus.SymbolResolver
	for _, id := range keys {
		item := before[id]
		row := BindingCheck{ID: id, State: "fresh", Reason: "all original bindings remain fresh", Evidence: []AnchorCheck{}}
		if len(item.anchors) > 0 {
			row.Before = item.anchors[0]
		}
		if item.imported {
			if auth == nil {
				auth, err = gitauth.Open(root, gitrun.NewDefaultBudget())
				if err != nil {
					return result, err
				}
				release := auth.BeginObjectSession()
				defer release()
				index, err = contextindex.BuildRevisionContext(ctx, root, revision)
				if err != nil {
					return result, err
				}
				resolver = doccorpus.NewSymbolResolver(auth, index, current.Manifest.Source, index.DirtyPaths)
			}
			hasSource := false
			for _, a := range item.anchors {
				checked := AnchorCheck{State: "fresh", Before: a, After: &a, Reason: "original historical witness remains pinned; no claim of target execution"}
				if a.Revision == old.Manifest.Source.Revision {
					hasSource = true
					key := a.Path + ":" + a.SpanSHA256 + ":" + fmt.Sprint(a.End-a.Start+1)
					if a.Symbol != "" {
						key += ":" + doccorpus.SymbolAnchorKey(a)
					}
					if cached, ok := memo[key]; ok {
						checked = cached
						checked.Before = a
					} else {
						checked, err = revalidateImported(ctx, auth, index, resolver, current.Manifest.Source, a, &scanBytes)
						memo[key] = checked
					}
					if err != nil {
						return result, err
					}
				}
				row.Evidence = append(row.Evidence, checked)
			}
			if !hasSource {
				row.State = "unresolved"
				row.Reason = "imported paragraph has no binding to target source; historical evidence alone cannot establish current behavior"
			}
		} else if target, ok := after[id]; ok {
			if len(item.anchors) != len(target.anchors) {
				row.State = "stale"
				row.Reason = "evidence anchor inventory changed"
			}
			for i, a := range item.anchors {
				checked := AnchorCheck{State: "unresolved", Before: a, Reason: "anchor missing"}
				if i < len(target.anchors) {
					b := target.anchors[i]
					checked.After = &b
					checked.State = "fresh"
					checked.Reason = "same logical identity and source span; relocation allowed"
					if a.Path != b.Path || a.SpanSHA256 != b.SpanSHA256 {
						checked.State = "stale"
						checked.Reason = "anchored source span changed"
					}
				}
				row.Evidence = append(row.Evidence, checked)
			}
		} else {
			row.State = "unresolved"
			row.Reason = "logical identity absent/ambiguous; retired without inferred rename"
			result.Retired = append(result.Retired, id)
		}
		for i, e := range row.Evidence {
			if i == 0 {
				row.After = e.After
			}
			if e.State == "unresolved" {
				row.State = "unresolved"
				row.Reason = e.Reason
			} else if e.State == "stale" && row.State == "fresh" {
				row.State = "stale"
				row.Reason = e.Reason
			}
		}
		if row.State != "fresh" {
			result.Clean = false
		}
		result.Bindings = append(result.Bindings, row)
	}
	for id := range after {
		if _, ok := before[id]; !ok {
			result.Added = append(result.Added, id)
		}
	}
	sort.Strings(result.Added)
	if len(result.Added) > 0 {
		result.Clean = false
	}
	if err = compareRecordedOutput(root, output, old.Manifest.OutputDir, old.Files, &result); err != nil {
		return result, err
	}
	return result, nil
}

// Output comparison states and reasons (DMF-V1-007).
const (
	OutputChecked    = "CHECKED"
	OutputNotChecked = "NOT_CHECKED"
	OutputNoDir      = "no-output-dir"
	OutputMissingDir = "missing-dir"
	// OutputNoDirHint is the output_hint of a no-output-dir check: the usage that compares the
	// pages, since an output directory outside --root is never recorded (AFU-V1-110).
	OutputNoDirHint = "pass --output-dir DIR naming the generated directory; generation records only an output directory inside --root"
)

// compareRecordedOutput compares the rendered pages with --output-dir, or else with the directory
// the manifest records under root. With neither, or a directory that does not exist, the output is
// NOT_CHECKED with a reason and the check is not clean: it never reports clean without comparing
// (DMF-V1-007).
func compareRecordedOutput(root, output, recorded string, files map[string][]byte, result *Check) error {
	dir, shown := output, output
	if dir == "" && recorded != "" {
		dir, shown = filepath.Join(root, filepath.FromSlash(recorded)), recorded
	}
	result.OutputDir = shown
	if dir == "" {
		result.Output, result.OutputReason, result.OutputHint, result.Clean = OutputNotChecked, OutputNoDir, OutputNoDirHint, false
		return nil
	}
	if st, err := os.Lstat(dir); err != nil || !st.IsDir() {
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("output directory %s unreadable: %w", shown, err)
		}
		result.Output, result.OutputReason, result.Clean = OutputNotChecked, OutputMissingDir, false
		return nil
	}
	differences, err := CompareOutput(dir, files)
	if err != nil {
		return err
	}
	result.Output, result.OutputDifferences = OutputChecked, differences
	if len(differences) > 0 {
		result.Clean = false
	}
	return nil
}

// revalidateImported relocates an imported anchor by its exact span and, when
// it names a symbol, re-resolves the symbol (AFU-V1-090). A live or moved
// symbol keeps the binding fresh at its live lines even when reformatting
// changed the exact span; changed and gone make it stale; an unresolved symbol
// leaves the exact-span verdict standing.
func revalidateImported(ctx context.Context, auth *gitauth.Repository, index *contextindex.Index, resolver *doccorpus.SymbolResolver, repository doccorpus.Repository, a doccorpus.Anchor, scanBytes *int) (AnchorCheck, error) {
	row, err := relocateAnchor(ctx, auth, index, repository, a, scanBytes)
	if err != nil || a.Symbol == "" {
		return row, err
	}
	symbol, err := resolver.Resolve(ctx, a)
	if err != nil {
		return row, err
	}
	row.Symbol = &symbol
	var after *doccorpus.Anchor
	if symbol.Live != nil {
		b := a
		b.Revision, b.Path, b.Blob, b.SHA256 = symbol.Live.Revision, symbol.Live.Path, symbol.Live.Blob, symbol.Live.SHA256
		b.Start, b.End, b.SpanSHA256 = symbol.Live.Start, symbol.Live.End, symbol.Live.SpanSHA256
		after = &b
	}
	switch symbol.State {
	case doccorpus.SymbolAnchorLive, doccorpus.SymbolAnchorMoved:
		row.State, row.After, row.Reason = "fresh", after, "symbol "+symbol.State+": "+symbol.Reason
	case doccorpus.SymbolAnchorChanged:
		row.State, row.After, row.Reason = "stale", after, "symbol changed: "+symbol.Reason
	case doccorpus.SymbolAnchorGone:
		row.State, row.After, row.Reason = "stale", nil, "symbol gone: "+symbol.Reason
	}
	return row, nil
}

func relocateAnchor(ctx context.Context, auth *gitauth.Repository, index *contextindex.Index, repository doccorpus.Repository, a doccorpus.Anchor, scanBytes *int) (AnchorCheck, error) {
	row := AnchorCheck{State: "unresolved", Before: a, Reason: "original source path missing or unsupported"}
	if _, ok := index.Tracked[a.Path]; !ok {
		return row, nil
	}
	entry, ok, err := auth.LookupTreeEntry(ctx, repository.Revision, a.Path)
	if err != nil {
		return row, err
	}
	if !ok || entry.Type != "blob" || entry.Mode != "100644" && entry.Mode != "100755" {
		return row, nil
	}
	raw, err := auth.BlobBytes(ctx, entry.OID)
	if err != nil {
		return row, err
	}
	if len(raw) > 4<<20 {
		return row, fail("imported source exceeds revalidation bound")
	}
	lines := strings.SplitAfter(string(raw), "\n")
	width := a.End - a.Start + 1
	if width < 1 || width > 4096 {
		return row, fail("imported anchor span exceeds revalidation bound")
	}
	// An unchanged immutable blob already fixes the original line binding.
	// Repeated equal spans elsewhere in that blob cannot make it ambiguous.
	if entry.OID == a.Blob && doccorpus.Digest(raw) == a.SHA256 && a.Start >= 1 && a.End <= len(lines) && doccorpus.Digest([]byte(strings.Join(lines[a.Start-1:a.End], ""))) == a.SpanSHA256 {
		b := a
		b.Revision = repository.Revision
		row.After = &b
		row.State = "fresh"
		row.Reason = "unchanged immutable blob preserves original exact span"
		return row, nil
	}
	matches := 0
	for i := 0; i+width <= len(lines); i++ {
		span := strings.Join(lines[i:i+width], "")
		*scanBytes += len(span)
		if *scanBytes > MaxBytes {
			return row, fail("imported span scan exceeds 64 MiB; narrow corpus context")
		}
		if doccorpus.Digest([]byte(span)) != a.SpanSHA256 {
			continue
		}
		matches++
		b := a
		b.Revision = repository.Revision
		b.Blob = entry.OID
		b.SHA256 = doccorpus.Digest(raw)
		b.Start = i + 1
		b.End = i + width
		row.After = &b
	}
	switch matches {
	case 0:
		row.State = "stale"
		row.Reason = "original imported span changed"
	case 1:
		row.State = "fresh"
		row.Reason = "original imported span uniquely revalidated at target source"
	default:
		row.After = nil
		row.Reason = "original imported span matches multiple target locations"
	}
	return row, nil
}

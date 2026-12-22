package main

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"

	"github.com/Beamfall/corvint/internal/doccorpus"
	"github.com/Beamfall/corvint/internal/docworktree"
	"github.com/Beamfall/corvint/internal/flowdocs"
	"github.com/Beamfall/corvint/internal/gitstatus"
	"github.com/Beamfall/corvint/internal/gokernel"
)

type docsFlowsOptions struct{ root, mode, revision, scope, output, corpus, flows, previous, providerRevision, providerPath string }

func parseDocsFlowsInvocation(arguments []string) (docsFlowsOptions, bool, error) {
	pos := commandPositionAfterRoots(arguments)
	o := docsFlowsOptions{root: "."}
	if pos < 0 || arguments[pos] != "docs" || len(arguments) <= pos+1 || arguments[pos+1] != "flows" {
		return o, false, nil
	}
	for i := 0; i < pos; i++ {
		if arguments[i] == "--root" {
			o.root = arguments[i+1]
			i++
		} else {
			o.root = strings.TrimPrefix(arguments[i], "--root=")
		}
	}
	if len(arguments) <= pos+2 {
		return o, true, argumentError("docs flows requires generate, check or finalize")
	}
	o.mode = arguments[pos+2]
	allowed := map[string]map[string]bool{
		"generate": {"--revision": true, "--scope": true, "--output-dir": true, "--corpus": true, "--flows": true, "--previous": true},
		"check":    {"--revision": true, "--previous": true, "--output-dir": true},
		"finalize": {"--previous": true, "--provider-revision": true, "--provider-path": true},
	}
	if allowed[o.mode] == nil {
		return o, true, argumentError("unknown docs flows mode")
	}
	seen := map[string]bool{}
	for i := pos + 3; i < len(arguments); i++ {
		flag, value, inline := strings.Cut(arguments[i], "=")
		if !allowed[o.mode][flag] || seen[flag] {
			return o, true, argumentError("unknown or duplicate docs flows flag")
		}
		seen[flag] = true
		if !inline {
			if i+1 >= len(arguments) || argparseOptionLike(arguments[i+1]) {
				return o, true, argumentError("missing docs flows flag value")
			}
			i++
			value = arguments[i]
		}
		if value == "" {
			return o, true, argumentError("empty docs flows flag value")
		}
		switch flag {
		case "--revision":
			o.revision = value
		case "--scope":
			o.scope = value
		case "--output-dir":
			o.output = value
		case "--corpus":
			o.corpus = value
		case "--flows":
			o.flows = value
		case "--previous":
			o.previous = value
		case "--provider-revision":
			o.providerRevision = value
		case "--provider-path":
			o.providerPath = value
		}
	}
	if o.mode == "generate" && (o.revision == "" || o.scope == "" || o.output == "") || o.mode == "check" && (o.revision == "" || o.previous == "") || o.mode == "finalize" && (o.previous == "" || o.providerRevision == "" || o.providerPath == "") {
		return o, true, argumentError("missing required docs flows flags")
	}
	root, err := resolveExplicitRoot(o.root)
	o.root = root
	return o, true, err
}
func runDocsFlows(ctx context.Context, o docsFlowsOptions, stdout, stderr io.Writer) int {
	ctx = gitstatus.WithIsolation(ctx)
	var value any
	var err error
	var previous []byte
	exit := 0
	if o.previous != "" {
		previous, err = flowdocs.ReadFile(o.previous)
	}
	if err == nil {
		switch o.mode {
		case "generate":
			var corpus []byte
			if o.corpus != "" {
				corpus, err = flowdocs.ReadCorpusFile(o.corpus)
			}
			var flows []byte
			if err == nil && o.flows != "" {
				flows, err = flowdocs.ReadInventoryFile(o.flows)
			}
			if err == nil && o.previous != "" {
				var old *flowdocs.Result
				old, err = flowdocs.Open(ctx, o.root, previous)
				if err == nil && old.Manifest.Scope != o.scope {
					err = argumentError("previous generation scope differs")
				}
			}
			if err == nil {
				var r *flowdocs.Result
				// DMF-V1-007: an output directory inside the root is recorded for docs flows check.
				recorded, _ := repositoryRelative(o.root, o.output)
				r, err = flowdocs.Generate(ctx, o.root, flowdocs.Options{Revision: o.revision, Scope: o.scope, OutputDir: recorded, Corpus: corpus, Flows: flows})
				if err == nil {
					err = flowdocs.Materialize(o.output, r)
					value = r.Manifest
				}
			}
		case "check":
			var check flowdocs.Check
			check, err = flowdocs.CheckRevision(ctx, o.root, previous, o.revision, o.output)
			if err == nil {
				compared := check.OutputDir
				if compared != "" && !filepath.IsAbs(compared) && o.output == "" {
					compared = filepath.Join(o.root, filepath.FromSlash(compared))
				}
				check.Worktree = docsFlowsWorktree(ctx, o.root, previous, compared)
			}
			value = check
			if !check.Clean {
				exit = 1
			}
		case "finalize":
			var r *flowdocs.Result
			r, err = flowdocs.Open(ctx, o.root, previous)
			if err == nil {
				value, err = flowdocs.Finalize(ctx, o.root, r, o.providerRevision, o.providerPath)
			}
		}
	}
	if err == nil {
		var raw []byte
		raw, err = flowdocs.Encode(value)
		if err == nil {
			_, err = stdout.Write(append(raw, '\n'))
		}
	}
	if err != nil {
		// A predecessor generator's manifest and an over-limit scope keep their
		// typed codes on the wire so callers can regenerate or narrow --scope
		// instead of treating them as a crash.
		var typed *doccorpus.Error
		if errors.As(err, &typed) && (typed.Code == flowdocs.StaleGeneratorCode || typed.Code == flowdocs.FlowLimitCode) {
			err = &gokernel.Error{Code: typed.Code, Message: typed.Message}
		}
		emitError(stderr, err)
		return 2
	}
	return exit
}

// docsFlowsWorktree is the DMF-V1-005 worktree member of docs flows check: changed tracked paths
// under the generation scope and under the compared output directory when it is inside the root.
func docsFlowsWorktree(ctx context.Context, root string, previous []byte, output string) *docworktree.Status {
	read := []string{}
	if scope, ok := flowdocs.ManifestScope(previous); ok {
		read = append(read, scope)
	}
	if rel, ok := repositoryRelative(root, output); ok {
		read = append(read, rel)
	}
	status := docworktree.Observe(ctx, root, docworktree.Head, docworktree.Under(read...))
	return &status
}

// repositoryRelative is path relative to root with forward slashes when it names a directory inside
// root, and false otherwise.
func repositoryRelative(root, path string) (string, bool) {
	if path == "" {
		return "", false
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", false
	}
	rel, err := filepath.Rel(root, resolveExistingPrefix(abs))
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

// resolveExistingPrefix resolves symlinks in the longest existing ancestor of abs and keeps the
// not-yet-created remainder, so a fresh --output-dir under a symlinked root alias (macOS
// /var -> /private/var) compares with the resolved --root (V1-4551).
func resolveExistingPrefix(abs string) string {
	rest := ""
	for dir := abs; ; dir = filepath.Dir(dir) {
		if resolved, err := filepath.EvalSymlinks(dir); err == nil {
			return filepath.Join(resolved, rest)
		}
		if parent := filepath.Dir(dir); parent == dir {
			return abs
		} else {
			rest = filepath.Join(filepath.Base(dir), rest)
		}
	}
}

const docsFlowsHelp = `Generate bounded source-derived flow documentation (generated trust).

Usage:
  corvint-docs [--root PATH] docs pages generate --revision FULL_SHA --scope PATH --output-dir FRESH_DIR [--corpus FILE] [--flows FILE] [--previous FILE]
  corvint-docs [--root PATH] docs pages check --revision FULL_SHA --previous FILE [--output-dir DIR]
  corvint-docs [--root PATH] docs pages finalize --previous FILE --provider-revision FULL_SHA --provider-path PATH

docs flows generate|check|finalize is the old spelling (AFL-V1-008): an alias that prints a
notice naming docs pages and runs the same command until the next release.

Generate exclusively writes a new output directory: eight Markdown pages per flow,
provider.json and generation.json. Ruby/Rails, JS/TS, React JSX and literal Angular
bindings are bounded lexical observations, never accepted intent or runtime proof.
--flows FILE groups declarations into the project's declared flows; unresolved
members and unassigned declarations are reported, never generated as flows.
Check and finalize are read-only. Check reports each stable claim/paragraph's
fresh/stale/unresolved source binding, coverage gaps added or retired since generation,
and byte drift of the rendered pages (exit 1).
Generate records an output directory inside --root in generation.json; check compares
--output-dir, else that recorded directory. With neither, or a directory that does not
exist, output is NOT_CHECKED with a reason and the check is never clean (exit 1); with
neither, output_hint asks for --output-dir, since an output directory outside --root is
never recorded.
Finalize admits separately committed provider bytes without changing source anchors.
See docs/FLOW-DOCUMENTATION.md for limits and original corpus/runtime joins.
`

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

func writeAffectedFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for relative, body := range files {
		target := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// affectedSelectionsByWitness runs `corvint affected --full` with options and
// returns, sorted, every selected unit and those a declaration selected.
func affectedSelectionsByWitness(t *testing.T, root string, options ...string) (selected, declared []string) {
	t.Helper()
	receipt, _, stderr, code := runAffectedCLI(t, root, append([]string{"--full"}, options...)...)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, item := range receipt["plan"].(map[string]any)["selected"].([]any) {
		selection := item.(map[string]any)
		id := selection["unitId"].(string)
		selected = append(selected, id)
		if selection["witness"].(map[string]any)["kind"] == affected.WitnessDeclaredReadScope {
			declared = append(declared, id)
		}
	}
	slices.Sort(selected)
	slices.Sort(declared)
	return selected, declared
}

// AFP-V0-050 (V1-1298): a committed change that adds a new package and only
// adds its key to the read-scope declaration selects that package, not every
// declared unit; a changed key still selects its unit.
func TestAffectedAdditiveReadScopeEditSelectsOnlyTheNewPackage_AFPV0050(t *testing.T) {
	t.Parallel()
	root := affectedFixtureRepository(t)
	writeAffectedFiles(t, root, map[string]string{
		affected.ReadScopesPath: `{"profile":"corvint-test-read-scopes/0","packages":{"core":["docs/"],"solo":["docs/"]}}` + "\n",
	})
	affectedGit(t, root, "add", ".")
	affectedGit(t, root, "commit", "-qm", "declare")
	base := strings.TrimSpace(affectedGit(t, root, "rev-parse", "HEAD"))
	writeAffectedFiles(t, root, map[string]string{
		"fresh/fresh.go":        "package fresh\n\n// Fresh is new.\nconst Fresh = 1\n",
		"fresh/fresh_test.go":   "package fresh\n",
		affected.ReadScopesPath: `{"profile":"corvint-test-read-scopes/0","packages":{"core":["docs/"],"fresh":["docs/"],"solo":["docs/"]}}` + "\n",
	})
	affectedGit(t, root, "add", ".")
	affectedGit(t, root, "commit", "-qm", "add fresh")

	selected, declared := affectedSelectionsByWitness(t, root, "--base", base)
	if want := []string{"go:example.com/fixture/fresh"}; !slices.Equal(selected, want) || len(declared) != 0 {
		t.Fatalf("additive edit selected %v (declared %v), want %v", selected, declared, want)
	}

	writeAffectedFiles(t, root, map[string]string{
		affected.ReadScopesPath: `{"profile":"corvint-test-read-scopes/0","packages":{"core":["docs/"],"fresh":["docs/"],"solo":["spec/"]}}` + "\n",
	})
	_, declared = affectedSelectionsByWitness(t, root, "--base", base)
	if want := []string{"go:example.com/fixture/solo"}; !slices.Equal(declared, want) {
		t.Fatalf("changed key selected %v by declaration, want %v", declared, want)
	}
}

// AFP-V0-3304/3305: even without predicate objects, declaration comparison
// uses the requested immutable base, and a missing base file stays unknown.
func TestAffectedTreeDeclarationBase_AFPV03304(t *testing.T) {
	t.Parallel()
	root := affectedFixtureRepository(t)
	const declaration = `{"profile":"corvint-test-read-scope-trees/0","trees":{"core":{"docs/":"core reads docs/"},"solo":{"docs/":"solo reads docs/"}}}`
	writeAffectedFiles(t, root, map[string]string{
		affected.ReadScopesPath: `{"profile":"corvint-test-read-scopes/0","packages":{"core":["docs/"],"solo":["docs/"]}}`,
	})
	affectedGit(t, root, "add", ".")
	affectedGit(t, root, "commit", "-qm", "plain scopes")
	missing := strings.TrimSpace(affectedGit(t, root, "rev-parse", "HEAD"))
	writeAffectedFiles(t, root, map[string]string{affected.ReadScopeTreesPath: declaration})
	affectedGit(t, root, "add", ".")
	affectedGit(t, root, "commit", "-qm", "tree declarations")
	base := strings.TrimSpace(affectedGit(t, root, "rev-parse", "HEAD"))
	writeAffectedFiles(t, root, map[string]string{affected.ReadScopeTreesPath: declaration + "\n"})
	affectedGit(t, root, "add", ".")
	affectedGit(t, root, "commit", "-qm", "whitespace")
	_, declared := affectedSelectionsByWitness(t, root, "--base", base)
	if len(declared) != 0 {
		t.Fatalf("whitespace selected %v", declared)
	}
	_, declared = affectedSelectionsByWitness(t, root, "--base", missing)
	if want := []string{"go:example.com/fixture/core", "go:example.com/fixture/solo"}; !slices.Equal(declared, want) {
		t.Fatalf("missing base file selected %v, want %v", declared, want)
	}
	writeAffectedFiles(t, root, map[string]string{affected.ReadScopeTreesPath: strings.Replace(declaration, "solo reads docs/", "solo changed", 1)})
	for _, options := range [][]string{nil, {"--base", base}} {
		_, declared = affectedSelectionsByWitness(t, root, options...)
		if want := []string{"go:example.com/fixture/solo"}; !slices.Equal(declared, want) {
			t.Fatalf("options %v selected %v, want %v", options, declared, want)
		}
	}
}

// V1-5528: --worktree --path evaluates content predicates on clean paths when
// base and working-tree content can be read, and keeps the reader selected
// with an explicit predicate-not-evaluated advice.unknown line when content
// cannot be read.
func TestAffectedWorktreePathEvaluatesReadScopePredicates_V15528(t *testing.T) {
	t.Parallel()
	root := affectedFixtureRepository(t)
	writeAffectedFiles(t, root, map[string]string{
		affected.ReadScopesPath:     `{"profile":"corvint-test-read-scopes/0","packages":{"solo":["docs/"]}}`,
		affected.ReadScopeTreesPath: `{"profile":"corvint-test-read-scope-trees/0","trees":{"solo":{"docs/":{"reason":"solo reads docs/","contentPredicate":"forbidden","samples":["forbidden"]}}}}`,
		"docs/clean.txt":            "ordinary text\n",
		"docs/match.txt":            "contains forbidden token\n",
		"docs/oversize.txt":         strings.Repeat("a", affected.MaxSourceBytes+1),
	})
	affectedGit(t, root, "add", ".")
	affectedGit(t, root, "commit", "-qm", "declare predicate scope and clean probes")

	const soloID = "go:example.com/fixture/solo"
	selectedIDs := func(receipt map[string]any) []string {
		var ids []string
		for _, item := range receipt["plan"].(map[string]any)["selected"].([]any) {
			ids = append(ids, item.(map[string]any)["unitId"].(string))
		}
		return ids
	}
	predicateNotes := func(receipt map[string]any) []string {
		var notes []string
		advice := receipt["advice"].(map[string]any)
		for _, line := range anyStrings(advice["unknown"]) {
			if strings.Contains(line, "READ_SCOPE_PREDICATE_NOT_EVALUATED") {
				notes = append(notes, line)
			}
		}
		return notes
	}

	checkAll := func(label string) {
		t.Helper()
		// Clean path not matching the predicate: reader must not be selected.
		for _, options := range [][]string{
			{"--worktree", "--path", "docs/clean.txt", "--format", "json"},
			{"--full", "--worktree", "--path", "docs/clean.txt"},
		} {
			receipt, raw, stderr, code := runAffectedCLI(t, root, options...)
			if code != 0 {
				t.Fatalf("%s %v: exit %d: %s", label, options, code, stderr)
			}
			if slices.Contains(selectedIDs(receipt), soloID) {
				t.Fatalf("%s %v: non-matching clean path selected %s: %s", label, options, soloID, raw)
			}
			if notes := predicateNotes(receipt); len(notes) != 0 {
				t.Fatalf("%s %v: unexpected predicate-not-evaluated notes %v", label, options, notes)
			}
		}

		// Clean path matching the predicate: reader must be selected with no
		// predicate-not-evaluated note.
		for _, options := range [][]string{
			{"--worktree", "--path", "docs/match.txt", "--format", "json"},
			{"--full", "--worktree", "--path", "docs/match.txt"},
		} {
			receipt, raw, stderr, code := runAffectedCLI(t, root, options...)
			if code != 0 {
				t.Fatalf("%s %v: exit %d: %s", label, options, code, stderr)
			}
			if !slices.Contains(selectedIDs(receipt), soloID) {
				t.Fatalf("%s %v: matching clean path omitted %s: %s", label, options, soloID, raw)
			}
			if notes := predicateNotes(receipt); len(notes) != 0 {
				t.Fatalf("%s %v: evaluated match emitted predicate-not-evaluated notes %v", label, options, notes)
			}
		}

		// Clean oversize path and absent path whose content cannot be read:
		// reader stays selected and explicit predicate-not-evaluated witness
		// is printed in both JSON and text forms.
		for _, unreadablePath := range []string{"docs/oversize.txt", "docs/missing.txt"} {
			for _, options := range [][]string{
				{"--worktree", "--path", unreadablePath, "--format", "json"},
				{"--full", "--worktree", "--path", unreadablePath},
			} {
				receipt, raw, stderr, code := runAffectedCLI(t, root, options...)
				if code != 0 {
					t.Fatalf("%s %v: exit %d: %s", label, options, code, stderr)
				}
				if !slices.Contains(selectedIDs(receipt), soloID) {
					t.Fatalf("%s %v: unreadable path dropped %s: %s", label, options, soloID, raw)
				}
				notes := predicateNotes(receipt)
				if len(notes) != 1 || !strings.Contains(notes[0], unreadablePath) || !strings.Contains(notes[0], soloID) || !strings.Contains(notes[0], "predicate was not evaluated") {
					t.Fatalf("%s %v: want explicit predicate-not-evaluated note for %s, got %v", label, options, unreadablePath, notes)
				}
			}
			code, text, stderr := runCLI(t, "--root", root, "affected", "--worktree", "--path", unreadablePath, "--format", "text")
			if code != 0 {
				t.Fatalf("%s --format text %s: exit %d: %s", label, unreadablePath, code, stderr)
			}
			if !strings.Contains(text, "selected "+soloID) || !strings.Contains(text, "advice-unknown READ_SCOPE_PREDICATE_NOT_EVALUATED: "+unreadablePath) {
				t.Fatalf("%s --format text %s missing selection or predicate-not-evaluated line:\n%s", label, unreadablePath, text)
			}
		}
	}

	checkAll("clean worktree")
	appendAffectedLine(t, root, "README.md", "local unrelated edit")
	checkAll("dirty unrelated worktree")
}

// V1-5528: a probed path is no change, so equal listings and an unmodified
// trees declaration drop no reader, and every path a predicate was not
// evaluated on is reported whatever selected the reader.
func TestAffectedWorktreePathProbeKeepsUnprovedReaders_V15528(t *testing.T) {
	t.Parallel()
	root := affectedFixtureRepository(t)
	trees := `{"profile":"corvint-test-read-scope-trees/0","trees":{"solo":{"docs/":{"reason":"solo reads docs/","contentPredicate":"forbidden","samples":["forbidden"]}},"lister":{"docs/":{"reason":"lister lists docs/","listingOnly":true}}}}`
	writeAffectedFiles(t, root, map[string]string{
		"lister/lister.go":          "package lister\n",
		"lister/lister_test.go":     "package lister\n\nimport \"testing\"\n\nfunc TestLister(t *testing.T) {}\n",
		affected.ReadScopesPath:     `{"profile":"corvint-test-read-scopes/0","packages":{"solo":["docs/"],"lister":["docs/"]}}`,
		affected.ReadScopeTreesPath: trees,
		"docs/clean.txt":            "ordinary text\n",
		"docs/gone.txt":             "ordinary text\n",
		"docs/match.txt":            "forbidden\n",
	})
	affectedGit(t, root, "add", ".")
	affectedGit(t, root, "commit", "-qm", "declare scopes")
	if err := os.Remove(filepath.Join(root, "docs", "gone.txt")); err != nil {
		t.Fatal(err)
	}
	writeAffectedFiles(t, root, map[string]string{"docs/added.txt": "ordinary text\n"})
	affectedGit(t, root, "add", "-A")
	affectedGit(t, root, "commit", "-qm", "add and delete a child")

	const solo, lister = "go:example.com/fixture/solo", "go:example.com/fixture/lister"
	probe := func(paths ...string) (ids, notes []string) {
		t.Helper()
		options := []string{"--full", "--worktree"}
		for _, name := range paths {
			options = append(options, "--path", name)
		}
		receipt, _, stderr, code := runAffectedCLI(t, root, options...)
		if code != 0 {
			t.Fatalf("%v: exit %d: %s", options, code, stderr)
		}
		for _, item := range receipt["plan"].(map[string]any)["selected"].([]any) {
			ids = append(ids, item.(map[string]any)["unitId"].(string))
		}
		for _, line := range anyStrings(receipt["advice"].(map[string]any)["unknown"]) {
			if strings.Contains(line, "READ_SCOPE_PREDICATE_NOT_EVALUATED") {
				notes = append(notes, line)
			}
		}
		return ids, notes
	}
	for _, c := range []struct {
		paths []string
		want  []string
		notes []string // one substring per expected note
	}{
		{[]string{"docs/clean.txt"}, []string{lister}, nil},
		{[]string{"docs/absent.txt"}, []string{lister, solo}, []string{"docs/absent.txt ("}},
		{[]string{"docs/gone.txt"}, []string{lister, solo}, []string{"docs/gone.txt ("}},
		{[]string{"docs/added.txt"}, []string{lister}, nil},
		{[]string{affected.ReadScopeTreesPath}, []string{lister, solo}, nil},
		{[]string{"docs/match.txt", "docs/absent.txt"}, []string{lister, solo}, []string{"docs/absent.txt ("}},
		{[]string{"solo/solo.go", "docs/absent.txt"}, []string{lister, solo}, []string{"docs/absent.txt ("}},
		{[]string{"docs/absent.txt", "docs/gone.txt"}, []string{lister, solo}, []string{"docs/absent.txt and 1 more ("}},
	} {
		ids, notes := probe(c.paths...)
		for _, id := range []string{lister, solo} {
			if slices.Contains(ids, id) != slices.Contains(c.want, id) {
				t.Errorf("%v: selected %v, want of the two readers %v", c.paths, ids, c.want)
			}
		}
		if len(notes) != len(c.notes) {
			t.Errorf("%v: notes %v, want %d", c.paths, notes, len(c.notes))
			continue
		}
		for i, want := range c.notes {
			if !strings.Contains(notes[i], want) {
				t.Errorf("%v: note %q lacks %q", c.paths, notes[i], want)
			}
		}
	}

	// An uncommitted edit of one entry is a change the declaration shows.
	writeAffectedFiles(t, root, map[string]string{affected.ReadScopeTreesPath: strings.ReplaceAll(trees, "forbidden", "banned")})
	if ids, _ := probe(affected.ReadScopeTreesPath); !slices.Contains(ids, solo) || slices.Contains(ids, lister) {
		t.Errorf("edited solo entry: selected %v, want solo and not lister", ids)
	}
}

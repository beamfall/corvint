// SPDX-License-Identifier: Apache-2.0

package affected

import (
	"context"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// AFP-V0-9965: TreeSymlinks lists the links of the measured commit with
// their targets read from the tree, and each dirty path that is a link at
// either side; symlinkTargets makes each dirty path that is a link, lies
// below one, or lies at or below a resolved target UNKNOWN in a graph with
// the shell plugin.
func TestSymlinks_AFPV09965(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating a symbolic link needs a privilege Windows test hosts do not grant")
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not installed")
	}
	root := t.TempDir()
	recordGit(t, root, "init", "-q")
	for _, name := range []string{"real/a.sh", "real/sub/b.sh", "other/c.sh", "plain/d.sh", "flip/e.sh"} {
		recordWrite(t, root, name, "true\n")
	}
	for link, target := range map[string]string{
		"link":     "real",                        // a tracked link
		"chain":    "link/sub",                    // through another link
		"climb":    "link/../other",               // `..` after a link climbs from the target
		"escape":   "../outside",                  // leaves the repository
		"absolute": filepath.Join(root, "plain"),  // absolute, inside the tree
		"foreign":  "/nonexistent-corvint-v15368", // absolute, outside
		"dangle":   "missing",                     // dangling
		"retarget": "real",                        // retargeted in the worktree
		"gone":     "real",                        // deleted in the worktree
		"unread":   "flip",                        // a regular file in the worktree, not passed dirty
		"loop/a":   "b",                           // a cycle
		"loop/b":   "a",
	} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, link)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(root, filepath.FromSlash(link))); err != nil {
			t.Fatal(err)
		}
	}
	recordGit(t, root, "add", "-A")
	recordGit(t, root, "commit", "-q", "-m", "base")
	base := recordGit(t, root, "rev-parse", "HEAD")
	for _, name := range []string{"retarget", "gone", "unread"} {
		if err := os.Remove(filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("other", filepath.Join(root, "retarget")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("plain", filepath.Join(root, "fresh")); err != nil { // untracked
		t.Fatal(err)
	}
	recordWrite(t, root, "unread", "now a file\n")
	dirty := []string{"fresh", "gone", "retarget"}
	links := TreeSymlinks(context.Background(), git, root, root, base, dirty)
	wantTargets := map[string]string{
		"link": "real", "chain": "link/sub", "climb": "link/../other", "escape": "../outside",
		"absolute": "plain", "foreign": "", "dangle": "missing", "unread": ".",
		"loop/a": "loop/b", "loop/b": "loop/a", "retarget": "other", "fresh": "plain",
	}
	if !links.Listed || !maps.Equal(links.Targets, wantTargets) {
		t.Errorf("targets %v listed %v, want %v", links.Targets, links.Listed, wantTargets)
	}
	if want := []string{"fresh", "gone", "retarget"}; !slices.Equal(links.Changed, want) {
		t.Errorf("changed %v, want %v", links.Changed, want)
	}
	for start, want := range map[string]string{
		"link": "real", "chain": "real/sub", "climb": "other", "absolute": "plain",
		"dangle": "missing", "loop/a": ".", "link/sub/x": "real/sub/x",
	} {
		if got, inside := resolveSymlink(start, indexLinks(links.Targets), links.Root); !inside || got != want {
			t.Errorf("resolve %s: %q %v, want %q", start, got, inside, want)
		}
	}
	for _, start := range []string{"escape", "foreign", "../x"} {
		if got, inside := resolveSymlink(start, indexLinks(links.Targets), links.Root); inside {
			t.Errorf("resolve %s: %q inside, want outside", start, got)
		}
	}
	shell := (&Graph{languages: []string{"shell"}}).WithSymlinks(links)
	// "unread" resolves to the root, so every path is UNKNOWN; without it,
	// only the paths a link reaches are.
	if got := shell.symlinkTargets([]string{"elsewhere.txt"}); len(got) != 1 {
		t.Errorf("an unreadable target does not cover every path: %v", got)
	}
	narrow := links
	narrow.Targets = maps.Clone(links.Targets)
	delete(narrow.Targets, "unread")
	delete(narrow.Targets, "loop/a")
	delete(narrow.Targets, "loop/b")
	delete(narrow.Targets, "climb")
	shell = (&Graph{languages: []string{"shell"}}).WithSymlinks(narrow)
	for path, want := range map[string]bool{
		"real/a.sh":     true,  // below link's target
		"real/sub/b.sh": true,  // below chain's target
		"plain/d.sh":    true,  // below an absolute target inside the tree
		"missing/x.sh":  true,  // below a dangling target
		"other/c.sh":    true,  // below retarget's new target
		"gone":          true,  // a deleted link
		"fresh":         true,  // an untracked link
		"link/a.sh":     true,  // a path through a link
		"flip/e.sh":     false, // reached by no link
		"realm/x.sh":    false, // a sibling of a target, not below it
	} {
		got := shell.symlinkTargets([]string{path})
		if covered := len(got) == 1 && got[0] == (Unknown{Reason: UnknownLanguageFrontier, Detail: FrontierShellSymlinkTarget + ":" + path}); covered != want {
			t.Errorf("%s: %v, want covered %v", path, got, want)
		}
	}
	// Not listed: no commit, an unreadable commit, no Git.
	for name, unlisted := range map[string]Symlinks{
		"no commit":         TreeSymlinks(context.Background(), git, root, root, "", dirty),
		"unreadable commit": TreeSymlinks(context.Background(), git, root, root, "0000000000000000000000000000000000000000", dirty),
		"no git executable": TreeSymlinks(context.Background(), "", root, root, base, dirty),
	} {
		if unlisted.Listed {
			t.Errorf("%s: listed", name)
		}
		got := (&Graph{languages: []string{"shell"}}).WithSymlinks(unlisted).symlinkTargets([]string{"flip/e.sh"})
		if len(got) != 1 || got[0].Detail != FrontierShellSymlinkInventoryUnknown {
			t.Errorf("%s: %v", name, got)
		}
	}
	// No list, no shell plugin, or no dirty path: no unknown.
	for name, got := range map[string][]Unknown{
		"no list":         (&Graph{languages: []string{"shell"}}).symlinkTargets([]string{"real/a.sh"}),
		"no shell plugin": (&Graph{languages: []string{"go"}}).WithSymlinks(narrow).symlinkTargets([]string{"real/a.sh"}),
		"no dirty path":   (&Graph{languages: []string{"shell"}}).WithSymlinks(Symlinks{}).symlinkTargets(nil),
	} {
		if len(got) != 0 {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// AFP-V0-9965 (fix round, P2.4): a link whose target leaves the repository
// text-wise can still reach it: a relative target that climbs out and comes
// back by the repository's own name, an absolute target that names the tree
// through an alias of one of its ancestors (/tmp and /private/tmp), and a
// climb that comes back through a link outside the repository. Each row is
// one link to its own directory; a dirty path below that directory must be
// UNKNOWN, with the tree named by its physical path and by the alias. A
// target that stays outside covers nothing.
func TestSymlinksReenter_AFPV09965(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating a symbolic link needs a privilege Windows test hosts do not grant")
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not installed")
	}
	outer, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	physical := filepath.Join(outer, "phys", "repo")
	alias := filepath.Join(outer, "alias", "repo")
	recordWrite(t, physical, "plain/a.sh", "true\n")
	if err := os.Symlink(filepath.Join(outer, "phys"), filepath.Join(outer, "alias")); err != nil {
		t.Fatal(err)
	}
	rows := []struct{ link, text, dirty string }{
		{"reenter", "../repo/r1", "r1/a.sh"},
		{"deep/reenter", "../../repo/r2", "r2/a.sh"},
		{"chain", "reenter/sub", "r1/sub/a.sh"},
		{"absolute_physical", filepath.Join(physical, "r3"), "r3/a.sh"},
		{"absolute_alias", filepath.Join(alias, "r4"), "r4/a.sh"},
		{"climb_through_alias", "../../alias/repo/r5", "r5/a.sh"},
		{"climb_dangling", "../../alias/repo/r6/missing", "r6/missing/a.sh"},
		// outer/hop -> r7/deep: the `..` after it climbs from the link's target.
		{"climb_link_dotdot", "../../hop/../missing", "r7/missing/a.sh"},
		{"absolute_alias_climb", alias + "/../repo/r8", "r8/a.sh"},
		// hopin -> r9/deep: an absolute text through an in-tree link must not
		// be cleaned lexically; the kernel reaches r9/m9, not m9.
		{"hopin", "r9/deep", "r9/deep/a.sh"},
		{"absolute_link_dotdot", physical + "/hopin/../m9", "r9/m9/a.sh"},
	}
	recordWrite(t, physical, "r7/deep/keep", "x\n")
	recordWrite(t, physical, "r9/deep/keep", "x\n")
	if err := os.Symlink(filepath.Join(physical, "r7", "deep"), filepath.Join(outer, "hop")); err != nil {
		t.Fatal(err)
	}
	recordGit(t, physical, "init", "-q")
	for _, row := range rows {
		recordWrite(t, physical, strings.SplitN(row.dirty, "/", 2)[0]+"/keep", "x\n")
		if err := os.MkdirAll(filepath.Dir(filepath.Join(physical, row.link)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(row.text, filepath.Join(physical, filepath.FromSlash(row.link))); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("../elsewhere", filepath.Join(physical, "away")); err != nil {
		t.Fatal(err)
	}
	recordGit(t, physical, "add", "-A")
	recordGit(t, physical, "commit", "-q", "-m", "base")
	base := recordGit(t, physical, "rev-parse", "HEAD")
	for name, tree := range map[string]string{"physical": physical, "alias": alias} {
		links := TreeSymlinks(context.Background(), git, tree, tree, base, nil)
		if !links.Listed {
			t.Fatalf("%s: not listed", name)
		}
		shell := (&Graph{languages: []string{"shell"}}).WithSymlinks(links)
		for _, row := range rows {
			if got := shell.symlinkTargets([]string{row.dirty}); len(got) != 1 {
				t.Errorf("%s tree, %s -> %s: %s not covered (targets %v)", name, row.link, row.text, row.dirty, links.Targets)
			}
		}
		if got := shell.symlinkTargets([]string{"plain/a.sh"}); len(got) != 0 {
			t.Errorf("%s tree: plain/a.sh, reached by no link, covered: %v", name, got)
		}
	}
}

// AFP-V0-9965 (fix round 2): the edges of a target that names the repository
// root. An absolute text that is the tree or the repository with a trailing
// slash names the root, so it covers every dirty path. A target that reaches
// the tree's root only under a case fold (`../REPO/c1` beside repo, which a
// case-insensitive file system opens and EvalSymlinks leaves unnormalised) is
// read as the root, case-sensitive or not. In a snapshot plan (the tree is
// not the repository) a target that reaches the repository through its
// physical path or an alias of it is the repository path it reaches, as a
// target naming the repository literally is.
func TestSymlinksRootEdges_AFPV09965(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating a symbolic link needs a privilege Windows test hosts do not grant")
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not installed")
	}
	outer, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	physical := filepath.Join(outer, "phys", "repo")
	alias := filepath.Join(outer, "alias", "repo")
	snapshot := filepath.Join(outer, "snap")
	recordWrite(t, physical, "plain/a.sh", "true\n")
	recordWrite(t, snapshot, "plain/a.sh", "true\n")
	if err := os.Symlink(filepath.Join(outer, "phys"), filepath.Join(outer, "alias")); err != nil {
		t.Fatal(err)
	}
	links := map[string]string{
		"slash_physical": physical + "/",
		"slash_alias":    alias + "/",
		"case_rel":       "../REPO/c1",
		"case_abs":       filepath.Join(outer, "phys", "REPO", "c2"),
		"repo_physical":  physical + "/s1",
		"repo_alias":     alias + "/s2",
	}
	recordGit(t, physical, "init", "-q")
	for link, text := range links {
		for _, tree := range []string{physical, snapshot} {
			if err := os.Symlink(text, filepath.Join(tree, link)); err != nil {
				t.Fatal(err)
			}
		}
	}
	recordGit(t, physical, "add", "-A")
	recordGit(t, physical, "commit", "-q", "-m", "base")
	base := recordGit(t, physical, "rev-parse", "HEAD")
	for _, run := range []struct {
		name, repository, tree string
		want                   map[string]string
	}{
		{"physical", physical, physical, map[string]string{"slash_physical": ".", "slash_alias": ".", "case_rel": ".", "case_abs": "."}},
		{"alias", alias, alias, map[string]string{"slash_physical": ".", "slash_alias": ".", "case_rel": ".", "case_abs": "."}},
		{"snapshot", physical, snapshot, map[string]string{"slash_physical": ".", "slash_alias": ".", "repo_physical": "s1", "repo_alias": "s2"}},
		{"snapshot_alias", alias, snapshot, map[string]string{"slash_physical": ".", "slash_alias": ".", "repo_physical": "s1", "repo_alias": "s2"}},
	} {
		listed := TreeSymlinks(context.Background(), git, run.repository, run.tree, base, nil)
		if !listed.Listed {
			t.Fatalf("%s: not listed", run.name)
		}
		for link, want := range run.want {
			if got := listed.Targets[link]; got != want {
				t.Errorf("%s: %s -> %s: target %q, want %q", run.name, link, links[link], got, want)
			}
		}
	}
}

// AFP-V0-9965 (rescope): an evaluated target that holds a byte past ASCII,
// or is evaluated against a physical root that does, resolves to the
// repository root even where it lies below a root exactly, since its case-
// and normalization-insensitive form is not computed; the ASCII check runs
// before the exact match.
func TestSymlinksPhysicalTarget_AFPV09965(t *testing.T) {
	for _, row := range []struct {
		name, reached string
		roots         []string
		want          string
		ok            bool
	}{
		{"non_ascii_below", "/r/café.sh", []string{"/r"}, ".", true},
		{"non_ascii_root", "/ré/a.sh", []string{"/ré"}, ".", true},
		{"non_ascii_second_root", "/r/a.sh", []string{"/r", "/snapé"}, ".", true},
		{"exact_below", "/r/s/a.sh", []string{"/r"}, "s/a.sh", true},
		{"exact_root", "/r", []string{"/r"}, ".", true},
		{"second_root", "/q/a.sh", []string{"/r", "/q"}, "a.sh", true},
		{"case_fold", "/R/a.sh", []string{"/r"}, ".", true},
		{"outside", "/elsewhere/a.sh", []string{"/r"}, "", false},
		// Fails closed: a non-ASCII target outside every root still reads
		// as the root, a precision cost, not a miss.
		{"non_ascii_outside", "/elsewhere/é.sh", []string{"/r"}, ".", true},
	} {
		if got, ok := physicalTarget(row.reached, row.roots); got != row.want || ok != row.ok {
			t.Errorf("%s: physicalTarget(%q, %q) = %q, %v; want %q, %v", row.name, row.reached, row.roots, got, ok, row.want, row.ok)
		}
	}
}

func TestRelativeSymlinkAliases(t *testing.T) {
	for _, tc := range []struct {
		target, dirty string
		unknown       bool
	}{
		{"SRC/x.sh", "src/x.sh", true},
		{"caf\u00e9", "cafe\u0301/x.sh", true},
		{"src", "src/x.sh", true},
		{"src", "src2/x.sh", false},
	} {
		graph := (&Graph{languages: []string{"shell"}}).WithSymlinks(Symlinks{
			Listed: true, Targets: map[string]string{"l": tc.target}, Root: "/r",
		})
		got := graph.symlinkTargets([]string{tc.dirty})
		if (len(got) != 0) != tc.unknown {
			t.Errorf("target %q, dirty %q: unknowns %v", tc.target, tc.dirty, got)
		}
	}
}

// AFP-V0-9965: a component that names a link only in another case or Unicode
// form may be that link, so the plan widens as it does for the exact name.
func TestSymlinkAliasBeforeClimb_AFPV09965(t *testing.T) {
	for _, tc := range []struct {
		name, through, link, dirty string
		unknown                    bool
	}{
		{"exact", "b", "b", "deep/other.sh", true},
		{"exact leaves others", "b", "b", "far/other.sh", false},
		{"case", "B", "b", "deep/other.sh", true},
		{"normal form", "caf\u00e9", "cafe\u0301", "deep/other.sh", true},
		{"ignored rune", "b\u200d", "b", "deep/other.sh", true},
		{"folds to two letters", "strasse", "stra\u00dfe", "deep/other.sh", true},
		{"folds to two letters, link in ASCII", "STRA\u1e9eE", "strasse", "deep/other.sh", true},
		{"ligature", "file", "\ufb01le", "deep/other.sh", true},
		{"folds to one letter", "kit", "\u212ait", "deep/other.sh", true},
		{"other name", "c", "b", "deep/other.sh", false},
		{"other letters beside a ligature", "fold", "\ufb01le", "deep/other.sh", false},
		{"other name beside a link past ASCII", "c", "caf\u00e9", "deep/other.sh", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			graph := (&Graph{languages: []string{"shell"}}).WithSymlinks(Symlinks{Listed: true, Root: "/r", Targets: map[string]string{
				"a": tc.through + "/../other.sh", tc.link: "deep/src",
			}})
			if got := graph.symlinkTargets([]string{tc.dirty}); (len(got) != 0) != tc.unknown {
				t.Errorf("unknowns %v, want unknown %v", got, tc.unknown)
			}
		})
	}
	graph := (&Graph{languages: []string{"shell"}}).WithSymlinks(Symlinks{Listed: true, Root: "/r", Targets: map[string]string{"b": "deep/src"}})
	if got := graph.symlinkTargets([]string{"B/x.sh"}); len(got) == 0 {
		t.Error("a dirty path below another spelling of a link raised no unknown")
	}
}

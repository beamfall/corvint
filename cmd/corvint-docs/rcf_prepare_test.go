// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	rcfPrepareEnv = "CORVINT_RCF_PREPARE"
	// rcfInventoryTime is the manifest timestamp of the recorded RCF-V1-008 runs, so an unchanged
	// builder reproduces their artifacts.
	rcfInventoryTime = "2026-11-18T00:00:00Z"
	// rcfMarker names the file that marks what rcfPrepare made: one in the run directory and one in
	// each checkout's .git, which also lists every commit rcfPrepare put at HEAD, one a line.
	rcfMarker     = "corvint-rcf-qualify"
	rcfMarkerText = "Made by make rcf-qualify (RCF-V1-008).\n"
)

// rcfGeneratedInputs lists, for each pinned repository, the files of its scopes that carry a
// generated-output marker at the pinned commit. A corpus refuses them as source input
// (DCP-V1-607), so the manifest names every other file of those scopes. The list belongs to the
// pinned commit: a file missing from it stops the build with a refusal that names it, and a listed
// file the commit does not hold is an error.
var rcfGeneratedInputs = map[string][]string{
	"corvint": {
		"internal/doccorpus/compile.go",
		"internal/doccorpus/generated_refusal_test.go",
		"internal/doccorpus/render.go",
		"internal/doccorpus/testdata/evaluation.json",
		"internal/mcp/corpusbridge/testdata/search-ranking-gh1597/cases.json",
		"internal/mcp/corpusbridge/testdata/search-ranking-gh1665-leftovers/cases.json",
		"internal/mcp/corpusbridge/testdata/search-ranking-gh1665/cases.json",
	},
}

// TestRCFV1008Prepare sets up the owner-run qualification. `make rcf-qualify RCF_QUALIFY_DIR=DIR`
// runs it with CORVINT_RCF_PREPARE=DIR and then runs TestRCFV1008Qualification on the
// DIR/config.json it writes. It needs git, network access to the pinned repositories and disk space
// for their full history. A second run reuses the checkouts, moves an earlier report aside and
// replaces the rest. A directory that holds anything it did not make is refused unchanged.
func TestRCFV1008Prepare(t *testing.T) {
	dir := os.Getenv(rcfPrepareEnv)
	if dir == "" {
		t.Skip(rcfPrepareEnv + " is not set; the RCF-V1-008 qualification is owner-run")
	}
	set, _ := rcfLoadQuerySet(t)
	config, err := rcfPrepare(dir, set.Repositories, rcfGeneratedInputs)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s", config)
}

// rcfPrepare builds corvint-docs, checks out every repository at its commit under dir, builds each
// corpus artifact and writes the run configuration, whose path it returns.
func rcfPrepare(dir string, repositories []rcfRepository, generated map[string][]string) (string, error) {
	checkout, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(dir) {
		return "", fmt.Errorf("%s must be an absolute path: %q", rcfPrepareEnv, dir)
	}
	inside := func() error {
		if rel, err := filepath.Rel(checkout, dir); err == nil && filepath.IsLocal(rel) {
			return fmt.Errorf("%s must be outside this checkout: %s", rcfPrepareEnv, dir)
		}
		return nil
	}
	if err := inside(); err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if dir, err = filepath.EvalSymlinks(dir); err != nil {
		return "", err
	}
	if checkout, err = filepath.EvalSymlinks(checkout); err != nil {
		return "", err
	}
	if err := inside(); err != nil { // again, now that a symlink cannot hide it
		return "", err
	}
	targets := map[string]map[string]string{}
	for _, repo := range repositories {
		targets[repo.Name] = map[string]string{"root": filepath.Join(dir, repo.Name), "artifact": ".git/corpus.json"}
	}
	report, config := filepath.Join(dir, "report.json"), filepath.Join(dir, "config.json")
	raw, err := json.MarshalIndent(map[string]any{"report": report, "repositories": targets}, "", "  ")
	if err != nil {
		return "", err
	}
	raw = append(raw, '\n')
	if err := rcfOwned(dir, config, raw, repositories); err != nil {
		return "", fmt.Errorf("%w; nothing was changed: set RCF_QUALIFY_DIR to a new or empty directory", err)
	}
	if err := os.WriteFile(filepath.Join(dir, rcfMarker), []byte(rcfMarkerText), 0o600); err != nil {
		return "", err
	}
	if err := rcfSetAside(report); err != nil {
		return "", err
	}
	// An artifact is admitted only by the builder that made it. A test binary carries no VCS stamp,
	// so the builder must carry none either.
	binary := filepath.Join(dir, "corvint-docs")
	if _, err := rcfRun(".", "go", "build", "-buildvcs=false", "-o", binary, "."); err != nil {
		return "", err
	}
	for _, repo := range repositories {
		if err := rcfPrepareRepository(binary, filepath.Join(dir, repo.Name), repo, generated[repo.Name]); err != nil {
			return "", fmt.Errorf("%s: %w", repo.Name, err)
		}
	}
	return config, os.WriteFile(config, raw, 0o600)
}

// rcfOwned reports what in dir rcfPrepare did not make, without changing anything: any entry of an
// unmarked directory, and in a marked one a config.json other than want or a foreign or changed
// checkout.
func rcfOwned(dir, config string, want []byte, repositories []rcfRepository) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return nil
	}
	if marker, err := rcfReadMarker(filepath.Join(dir, rcfMarker)); err != nil {
		return err
	} else if marker == nil {
		return fmt.Errorf("%s holds %s, and make rcf-qualify did not make this directory", dir, entries[0].Name())
	}
	if raw, err := os.ReadFile(config); err == nil && !bytes.Equal(raw, want) {
		return fmt.Errorf("%s is not the file make rcf-qualify writes there", config)
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, repo := range repositories {
		if err := rcfOwnedCheckout(filepath.Join(dir, repo.Name)); err != nil {
			return err
		}
	}
	return nil
}

// rcfOwnedCheckout refuses a checkout that rcfPrepare did not make or that changed since: a missing
// marker, a branch, a commit it never checked out, or local changes.
func rcfOwnedCheckout(root string) error {
	if _, err := os.Lstat(root); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	for _, path := range []string{root, filepath.Join(root, ".git")} { // no symlink, no linked worktree
		if info, err := os.Lstat(path); err != nil || !info.IsDir() {
			return fmt.Errorf("%s is not a checkout make rcf-qualify made", root)
		}
	}
	commits, err := rcfReadMarker(filepath.Join(root, ".git", rcfMarker))
	if err != nil {
		return err
	}
	if commits == nil {
		return fmt.Errorf("%s is not a checkout make rcf-qualify made", root)
	}
	if _, err := os.Lstat(filepath.Join(root, ".git", "HEAD")); errors.Is(err, os.ErrNotExist) {
		// Stopped before git init: nothing but .git may be there.
		if entries, err := os.ReadDir(root); err != nil || len(entries) != 1 {
			return fmt.Errorf("%s holds files make rcf-qualify did not make", root)
		}
		return nil
	}
	if head, err := rcfRun(root, "git", "rev-parse", "-q", "--verify", "HEAD^{commit}"); err == nil {
		if _, err := rcfRun(root, "git", "symbolic-ref", "-q", "HEAD"); err == nil {
			return fmt.Errorf("the checkout %s is on a branch, which make rcf-qualify never leaves", root)
		}
		if commit := strings.TrimSpace(string(head)); !slices.Contains(commits, commit) {
			return fmt.Errorf("the checkout %s is at %s, which make rcf-qualify did not check out", root, commit)
		}
	}
	return rcfUnchanged(root)
}

// rcfReadMarker returns the lines of the marker at path, or nil when there is none.
func rcfReadMarker(path string) ([]string, error) {
	if info, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	} else if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(string(raw), rcfMarkerText) {
		return nil, fmt.Errorf("%s was not written by make rcf-qualify", path)
	}
	return strings.Split(string(raw), "\n"), nil
}

// rcfUnchanged refuses a checkout with local changes. It takes no lock, so it writes nothing.
func rcfUnchanged(root string) error {
	status, err := rcfRun(root, "git", "--no-optional-locks", "status", "--porcelain", "--untracked-files=normal")
	if err != nil {
		return err
	}
	if len(status) > 0 {
		return fmt.Errorf("the checkout %s has local changes", root)
	}
	return nil
}

// rcfSetAside renames an earlier report to the first free report.N.json, so no run deletes one.
func rcfSetAside(report string) error {
	if _, err := os.Lstat(report); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	for n := 1; ; n++ {
		aside := fmt.Sprintf("%s.%d.json", strings.TrimSuffix(report, ".json"), n)
		if _, err := os.Lstat(aside); errors.Is(err, os.ErrNotExist) {
			return os.Rename(report, aside)
		} else if err != nil {
			return err
		}
	}
}

// rcfPrepareRepository checks repo out in root with full history, which a corpus needs to identify
// the repository, and builds its artifact inside .git, where git status does not see it.
func rcfPrepareRepository(binary, root string, repo rcfRepository, generated []string) error {
	marker := filepath.Join(root, ".git", rcfMarker)
	if _, err := os.Lstat(filepath.Join(root, ".git", "HEAD")); errors.Is(err, os.ErrNotExist) {
		// Marked before git init, so a run that stops here is recognised by the next one.
		if err := os.MkdirAll(filepath.Dir(marker), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(marker, []byte(rcfMarkerText), 0o600); err != nil {
			return err
		}
		if _, err := rcfRun(".", "git", "init", "-q", root); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	if _, err := rcfRun(root, "git", "cat-file", "-e", repo.Commit+"^{commit}"); err != nil {
		if _, err := rcfRun(root, "git", "fetch", "-q", "--no-tags", repo.URL, repo.Commit); err != nil {
			return err
		}
	}
	commits, err := rcfReadMarker(marker)
	if err != nil {
		return err
	}
	if !slices.Contains(commits, repo.Commit) {
		if err := os.WriteFile(marker, []byte(rcfMarkerText+strings.Join(append(commits[1:len(commits)-1], repo.Commit), "\n")+"\n"), 0o600); err != nil {
			return err
		}
	}
	if _, err := rcfRun(root, "git", "checkout", "-q", "--no-overwrite-ignore", "--detach", repo.Commit); err != nil {
		return err
	}
	if err := rcfUnchanged(root); err != nil {
		return err
	}
	scopes := repo.Scopes
	if len(generated) > 0 {
		listed, err := rcfRun(root, "git", append([]string{"ls-tree", "-r", "-z", "--name-only", repo.Commit, "--"}, repo.Scopes...)...)
		if err != nil {
			return err
		}
		scopes = strings.Split(strings.TrimSuffix(string(listed), "\x00"), "\x00")
		for _, name := range generated {
			at := slices.Index(scopes, name)
			if at < 0 {
				return fmt.Errorf("the generated-file list names %s, which the scopes do not hold at %s", name, repo.Commit)
			}
			scopes = slices.Delete(scopes, at, at+1)
		}
	}
	arguments := []string{"--root", root, "docs", "corpus", "manifest", "--schema", "2", "--revision", repo.Commit, "--timestamp", rcfInventoryTime, "--no-workspace"}
	for _, scope := range scopes {
		arguments = append(arguments, "--scope", scope)
	}
	manifest, err := rcfRun(root, binary, arguments...)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(root, ".git", "manifest.json"), manifest, 0o600); err != nil {
		return err
	}
	artifact, err := rcfRun(root, binary, "--root", root, "docs", "corpus", "build", "--manifest", ".git/manifest.json")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(root, ".git", "corpus.json"), artifact, 0o600)
}

// rcfRun runs one command in dir and returns its standard output. A failure names the program, its
// first arguments and its standard error. Git does not look for a repository above dir, so a damaged
// checkout never makes a command act on one that holds the run directory. Git's inherited location
// variables are dropped for the same reason: a GIT_DIR from a Git hook would point every command at
// the caller's repository.
func rcfRun(dir, name string, arguments ...string) ([]byte, error) {
	command := exec.Command(name, arguments...)
	command.Dir = dir
	command.Env = append(fixtureGitEnvironment(), "GIT_TERMINAL_PROMPT=0", "GOTOOLCHAIN=local", "GIT_CEILING_DIRECTORIES="+filepath.Dir(dir))
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		return nil, fmt.Errorf("%s %s: %w: %s", filepath.Base(name), strings.Join(arguments[:min(len(arguments), 6)], " "), err, bytes.TrimSpace(stderr.Bytes()))
	}
	return stdout.Bytes(), nil
}

// RCF-V1-008: the prepared configuration alone is enough for a passing run: full checkouts at the
// pinned commits, artifacts the test binary admits, and the generated files left out. An unlisted
// generated file and a stale list entry both stop the preparation and name the file.
func TestRCFV1008PrepareMakesAQualifiableRun(t *testing.T) {
	source, repo := rcfFixtureRepository(t, "full")
	cemWrite(t, source, "docs/kept.md", "# Checkout\n\nCheckout is declared in proof.go.\n")
	cemWrite(t, source, "docs/generated.md", "<!-- corvint-corpus -->\n# Generated\n")
	cemGit(t, source, "add", "docs")
	cemGit(t, source, "commit", "-qm", "docs")
	repo.URL, repo.Commit, repo.Scopes = source, cemGit(t, source, "rev-parse", "HEAD"), []string{"docs", "proof.go"}
	repositories := []rcfRepository{repo}
	generated := map[string][]string{"fixture": {"docs/generated.md"}}
	dir := filepath.Join(t.TempDir(), "run")

	for _, pass := range []string{"first", "repeated"} {
		path, err := rcfPrepare(dir, repositories, generated)
		if err != nil {
			t.Fatalf("%s: %v", pass, err)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var config rcfRunConfig
		if err := json.Unmarshal(raw, &config); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Lstat(config.Report); !filepath.IsAbs(config.Report) || !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s: report %q: %v", pass, config.Report, err)
		}
		target := config.Repositories["fixture"]
		report := rcfQualify(t, repo, 20, target.Root, target.Artifact, nil)
		if report.Verdict != "PASS" || report.PassagesVerified == 0 {
			t.Fatalf("%s: %+v", pass, report)
		}
		if err := os.WriteFile(config.Report, []byte("{}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	_, err := rcfPrepare(dir, repositories, nil)
	if err == nil || !strings.Contains(err.Error(), "path=docs/generated.md") {
		t.Fatalf("unlisted generated file: %v", err)
	}
	_, err = rcfPrepare(dir, repositories, map[string][]string{"fixture": {"docs/gone.md"}})
	if err == nil || !strings.Contains(err.Error(), "docs/gone.md") {
		t.Fatalf("stale list entry: %v", err)
	}
	cemWrite(t, filepath.Join(dir, "fixture"), "stray.txt", "x\n")
	if _, err = rcfPrepare(dir, repositories, generated); err == nil || !strings.Contains(err.Error(), "local changes") {
		t.Fatalf("changed checkout: %v", err)
	}
	for _, refused := range []string{"relative", filepath.Join(mustAbs(t, "."), "inside")} {
		if _, err := rcfPrepare(refused, nil, nil); err == nil {
			t.Fatalf("directory %q was accepted", refused)
		}
	}
}

func mustAbs(t *testing.T, path string) string {
	t.Helper()
	abs, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

// RCF-V1-008: a run started where Git exported its location variables, as a hook does, still acts
// only on the checkouts it makes. The repository those variables name keeps its HEAD and its index.
func TestRCFV1008PrepareIgnoresInheritedGitLocation(t *testing.T) {
	source, repo := rcfFixtureRepository(t, "full")
	repo.URL, repo.Scopes = source, []string{"proof.go"}
	caller := t.TempDir()
	cemGit(t, caller, "init", "-q")
	cemWrite(t, caller, "kept.txt", "kept\n")
	cemGit(t, caller, "add", "kept.txt")
	cemGit(t, caller, "commit", "-qm", "kept")
	state := func() string {
		var out strings.Builder
		for _, name := range []string{"HEAD", "index", "config"} {
			raw, err := os.ReadFile(filepath.Join(caller, ".git", name))
			if err != nil {
				t.Fatal(err)
			}
			out.Write(raw)
		}
		return out.String()
	}
	before := state()
	t.Setenv("GIT_DIR", filepath.Join(caller, ".git"))
	t.Setenv("GIT_WORK_TREE", caller)
	t.Setenv("GIT_INDEX_FILE", filepath.Join(caller, ".git", "index"))

	dir := filepath.Join(t.TempDir(), "run")
	_, err := rcfPrepare(dir, []rcfRepository{repo}, nil)
	if state() != before {
		t.Fatal("the repository named by the inherited variables changed")
	}
	if err != nil {
		t.Fatal(err)
	}
	if head := cemGit(t, filepath.Join(dir, repo.Name), "rev-parse", "HEAD"); head != repo.Commit {
		t.Fatalf("prepared checkout is at %s, want %s", head, repo.Commit)
	}
}

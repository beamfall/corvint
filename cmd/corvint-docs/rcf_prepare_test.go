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
// for their full history. A second run reuses the checkouts and replaces everything else.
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
	// An artifact is admitted only by the builder that made it. A test binary carries no VCS stamp,
	// so the builder must carry none either.
	binary := filepath.Join(dir, "corvint-docs")
	if _, err := rcfRun(".", "go", "build", "-buildvcs=false", "-o", binary, "."); err != nil {
		return "", err
	}
	report := filepath.Join(dir, "report.json")
	if err := os.Remove(report); err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	targets := map[string]map[string]string{}
	for _, repo := range repositories {
		root := filepath.Join(dir, repo.Name)
		if err := rcfPrepareRepository(binary, root, repo, generated[repo.Name]); err != nil {
			return "", fmt.Errorf("%s: %w", repo.Name, err)
		}
		targets[repo.Name] = map[string]string{"root": root, "artifact": ".git/corpus.json"}
	}
	raw, err := json.MarshalIndent(map[string]any{"report": report, "repositories": targets}, "", "  ")
	if err != nil {
		return "", err
	}
	config := filepath.Join(dir, "config.json")
	return config, os.WriteFile(config, append(raw, '\n'), 0o600)
}

// rcfPrepareRepository checks repo out in root with full history, which a corpus needs to identify
// the repository, and builds its artifact inside .git, where git status does not see it.
func rcfPrepareRepository(binary, root string, repo rcfRepository, generated []string) error {
	if _, err := os.Lstat(filepath.Join(root, ".git")); errors.Is(err, os.ErrNotExist) {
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
	if _, err := rcfRun(root, "git", "checkout", "-q", "--detach", repo.Commit); err != nil {
		return err
	}
	if status, err := rcfRun(root, "git", "status", "--porcelain"); err != nil {
		return err
	} else if len(status) > 0 {
		return fmt.Errorf("the checkout %s has local changes; remove it and run again", root)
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
// first arguments and its standard error.
func rcfRun(dir, name string, arguments ...string) ([]byte, error) {
	command := exec.Command(name, arguments...)
	command.Dir = dir
	command.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GOTOOLCHAIN=local")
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

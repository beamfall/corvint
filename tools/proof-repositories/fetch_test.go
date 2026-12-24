// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// pinned returns an upstream repository and a hashed manifest that pins it.
func pinned(t *testing.T, edit func(*manifest)) (gitRepo, string) {
	t.Helper()
	up := newGitRepo(t)
	up.write("deps.lock", "locked 1\n")
	m := testManifest("rspec")
	m.Repository.SHA = up.commit("pin")
	m.Lockfiles[0].SHA256 = sha([]byte("locked 1\n"))
	up.write("deps.lock", "locked 2\n")
	up.commit("later")
	if edit != nil {
		edit(&m)
	}
	path := filepath.Join(t.TempDir(), "rspec.json")
	writeHashed(t, path, m)
	return up, path
}

func TestFetchAtPin_PRR_V1_003(t *testing.T) {
	up, path := pinned(t, nil)
	dest := filepath.Join(t.TempDir(), "source")
	code, out := cli("fetch", "--manifest", path, "--from", up.root, "--dest", dest)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	if body, err := os.ReadFile(filepath.Join(dest, "deps.lock")); err != nil || string(body) != "locked 1\n" {
		t.Fatalf("fetched %q: %v", body, err)
	}
	if code, out := cli("verify-checkout", "--manifest", path, "--checkout", dest); code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	if code, out := cli("fetch", "--manifest", path, "--from", up.root, "--dest", dest); code != 1 || !strings.Contains(out, "refused: destination-exists") {
		t.Fatalf("exit %d: %s", code, out)
	}
	// Drift after the fetch is refused when a run starts.
	if err := os.WriteFile(filepath.Join(dest, "deps.lock"), []byte("drift\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out := cli("verify-checkout", "--manifest", path, "--checkout", dest); code != 1 || !strings.Contains(out, "refused: pin-mismatch: deps.lock") {
		t.Fatalf("exit %d: %s", code, out)
	}
}

func TestPinMismatch_PRR_V1_003(t *testing.T) {
	up, path := pinned(t, func(m *manifest) { m.Lockfiles[0].SHA256 = strings.Repeat("0", 64) })
	dest := filepath.Join(t.TempDir(), "source")
	code, out := cli("fetch", "--manifest", path, "--from", up.root, "--dest", dest)
	if code != 1 || !strings.Contains(out, "refused: pin-mismatch: deps.lock") {
		t.Fatalf("exit %d: %s", code, out)
	}
	if _, err := os.Lstat(dest); !os.IsNotExist(err) {
		t.Fatal("a refused fetch left its destination")
	}
	missing := func(m *manifest) { m.Lockfiles[0].Path = "absent.lock" }
	up, path = pinned(t, missing)
	if code, out := cli("fetch", "--manifest", path, "--from", up.root, "--dest", dest); code != 1 || !strings.Contains(out, "refused: pin-mismatch: absent.lock") {
		t.Fatalf("exit %d: %s", code, out)
	}
}

func TestPinUnavailable_PRR_V1_003(t *testing.T) {
	up, path := pinned(t, func(m *manifest) { m.Repository.SHA = strings.Repeat("9", 40) })
	dest := filepath.Join(t.TempDir(), "source")
	code, out := cli("fetch", "--manifest", path, "--from", up.root, "--dest", dest)
	if code != 1 || !strings.Contains(out, "refused: pin-unavailable") {
		t.Fatalf("exit %d: %s", code, out)
	}
	if _, err := os.Lstat(dest); !os.IsNotExist(err) {
		t.Fatal("a refused fetch left its destination")
	}
}

func TestManifestHash_PRR_V1_003(t *testing.T) {
	_, path := pinned(t, nil)
	if _, err := loadManifest(path); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(body, ' '), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = loadManifest(path)
	wantRefusal(t, err, "manifest-hash-mismatch")
	if err := os.Remove(path + ".sha256"); err != nil {
		t.Fatal(err)
	}
	_, err = loadManifest(path)
	wantRefusal(t, err, "manifest-unhashed")
}

func TestManifestPaths_PRR_V1_003(t *testing.T) {
	for _, p := range []string{"", "/etc/passwd", "../x", "a/../b", `a\b`} {
		m := testManifest("go")
		m.Lockfiles[0].Path = p
		wantRefusal(t, m.validate(), "manifest-invalid", "lockfile")
	}
	// A lockfile that is a symbolic link is not read through.
	root := t.TempDir()
	if err := os.Symlink("/etc/hosts", filepath.Join(root, "deps.lock")); err != nil {
		t.Skip(err)
	}
	m := testManifest("go")
	wantRefusal(t, checkLockfiles(root, m), "pin-mismatch", "deps.lock")
}

func TestMirrorNotAssumed_PRR_V1_003(t *testing.T) {
	path := filepath.Join(t.TempDir(), "go.json")
	m := testManifest("go")
	writeHashed(t, path, m)
	code, out := cli("check-manifest", "--manifest", path)
	if code != 0 || !strings.Contains(out, "mirror: not created; no URL is assumed") || strings.Contains(out, "corvint-qual-go") {
		t.Fatalf("exit %d: %s", code, out)
	}
	if code, out := cli("check-manifest", "--manifest", path, "--complete"); code != 1 || !strings.Contains(out, "refused: manifest-incomplete") || !strings.Contains(out, "imageDigest") {
		t.Fatalf("exit %d: %s", code, out)
	}
	m.Mirror = "https://github.com/beamfall/corvint-qual-jest"
	wantRefusal(t, m.validate(), "manifest-invalid", "mirror")
	m.Mirror = "https://github.com/beamfall/corvint-qual-go"
	if err := m.validate(); err != nil {
		t.Fatal(err)
	}
}

func TestFlowFileFrozen_PRR_V1_003(t *testing.T) {
	dir := t.TempDir()
	path, flows := filepath.Join(dir, "playwright.json"), filepath.Join(dir, "flows.json")
	m := testManifest("playwright")
	writeHashed(t, path, m)
	if err := os.WriteFile(flows, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out := cli("check-flow-file", "--manifest", path, "--flow-file", flows); code != 1 || !strings.Contains(out, "refused: flow-file-not-frozen") || !strings.Contains(out, "flowFile.sha256") {
		t.Fatalf("exit %d: %s", code, out)
	}
	m.FlowFile = &flowFile{Path: ".corvint/flows.json", SHA256: sha([]byte("{}\n")), Flows: 10, AcceptedLinks: 40}
	writeHashed(t, path, m)
	if code, out := cli("check-flow-file", "--manifest", path, "--flow-file", flows); code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	if err := os.WriteFile(flows, []byte("{} \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out := cli("check-flow-file", "--manifest", path, "--flow-file", flows); code != 1 || !strings.Contains(out, "refused: flow-file-changed") {
		t.Fatalf("exit %d: %s", code, out)
	}
	other := testManifest("go")
	other.FlowFile = m.FlowFile
	wantRefusal(t, other.validate(), "manifest-invalid", "flowFile")
}

func TestGitEnvironment_PRR_V1_003(t *testing.T) {
	r := newGitRepo(t)
	r.write("a", "a\n")
	want := r.commit("a")
	t.Setenv("GIT_DIR", filepath.Join(t.TempDir(), "elsewhere"))
	if got, err := git(context.Background(), r.root, "rev-parse", "HEAD"); err != nil || got != want {
		t.Fatalf("an ambient GIT_DIR redirected git: %q %v", got, err)
	}
}

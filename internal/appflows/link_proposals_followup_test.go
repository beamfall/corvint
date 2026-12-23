// SPDX-License-Identifier: Apache-2.0

package appflows

import (
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"testing"

	"github.com/Beamfall/corvint/internal/cem/gitauth"
	"github.com/Beamfall/corvint/internal/gitrun"
	"github.com/Beamfall/corvint/internal/gitstatus"
	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/testinventory/reader"
)

type countingRevisionSource struct {
	revisionSource
	opens int
}

func (c *countingRevisionSource) OpenBounded(name string, limit int) (fs.File, error) {
	c.opens++
	return c.revisionSource.OpenBounded(name, limit)
}

// Paths that share a commit blob keep one backing array while keeping each path's own FileInfo,
// and distinct blobs stay distinct.
func TestFLPV1003SharedBlobKeepsOneBody(t *testing.T) {
	f := linkFixture(t)
	const shared = "export const shared = 1;\n"
	const other = "export const other = 2;\n"
	sharedPaths := []string{"dup/alpha.ts", "dup/sub/beta.ts", "other/gamma.ts"}
	for _, name := range sharedPaths {
		writeRaw(t, f.root, name, []byte(shared))
	}
	const extraShared = "other/delta.ts"
	writeRaw(t, f.root, extraShared, []byte(shared))
	const distinctPath = "dup/different.ts"
	writeRaw(t, f.root, distinctPath, []byte(other))
	f.head = commitAll(t, f.root, "duplicate blobs")

	tree, err := testinventory.NewCommitTree(t.Context(), testinventory.Git{Root: f.root, Executable: gitstatus.Executable()}, f.head)
	if err != nil {
		t.Fatal(err)
	}
	files, err := tree.Files()
	if err != nil {
		t.Fatal(err)
	}
	repo, err := gitauth.Open(f.root, gitrun.NewBudget(gitrun.DefaultOperations, gitrun.DefaultTotalBudget))
	if err != nil {
		t.Fatal(err)
	}
	defer repo.BeginObjectSession()()
	revision, err := repo.RevisionFS(t.Context(), f.head, affected.MaxSourceBytes)
	if err != nil {
		t.Fatal(err)
	}
	counter := &countingRevisionSource{revisionSource: revision.(revisionSource)}
	source := &proposalSource{
		revisionSource: counter,
		files:          files,
		blobs:          map[string][]byte{},
		bodies:         map[string]readBody{},
	}

	readCheck := func(name, want string) {
		t.Helper()
		file, err := source.Open(name)
		if err != nil {
			t.Fatalf("open %s: %v", name, err)
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil {
			t.Fatalf("stat %s: %v", name, err)
		}
		if info.Name() != path.Base(name) {
			t.Fatalf("stat name for %s = %q, want %q", name, info.Name(), path.Base(name))
		}
		got, err := io.ReadAll(file)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if string(got) != want {
			t.Fatalf("body for %s = %q, want %q", name, got, want)
		}
	}

	for _, name := range sharedPaths {
		readCheck(name, shared)
	}
	if counter.opens != 1 {
		t.Fatalf("underlying opens for shared blob = %d, want 1", counter.opens)
	}
	readCheck(distinctPath, other)
	if counter.opens != 2 {
		t.Fatalf("underlying opens after distinct blob = %d, want 2", counter.opens)
	}

	first := source.bodies[sharedPaths[0]].data
	if len(first) == 0 {
		t.Fatalf("missing kept body for %s", sharedPaths[0])
	}
	for _, name := range sharedPaths[1:] {
		body, ok := source.bodies[name]
		if !ok {
			t.Fatalf("missing kept body for %s", name)
		}
		if string(body.data) != shared {
			t.Fatalf("kept body for %s = %q, want %q", name, body.data, shared)
		}
		if &body.data[0] != &first[0] {
			t.Fatalf("%s kept a separate copy of the shared blob", name)
		}
		if body.info.Name() != path.Base(name) {
			t.Fatalf("kept FileInfo name for %s = %q, want %q", name, body.info.Name(), path.Base(name))
		}
	}

	diff, ok := source.bodies[distinctPath]
	if !ok {
		t.Fatalf("missing kept body for %s", distinctPath)
	}
	if string(diff.data) != other {
		t.Fatalf("kept body for %s = %q, want %q", distinctPath, diff.data, other)
	}
	if &diff.data[0] == &first[0] {
		t.Fatalf("%s shared a backing array with a different blob", distinctPath)
	}
	if len(source.blobs) != 2 {
		t.Fatalf("kept distinct blobs = %d, want 2", len(source.blobs))
	}

	// A shared blob still enforces a tighter limit before reusing its bytes.
	if _, err := source.OpenBounded(extraShared, len(shared)-1); err == nil {
		t.Fatalf("shared blob passed a smaller limit on %s", extraShared)
	}
	opensBefore := counter.opens
	file, err := source.OpenBounded(extraShared, len(shared))
	if err != nil {
		t.Fatalf("open %s at exact limit: %v", extraShared, err)
	}
	info, err := file.Stat()
	_ = file.Close()
	if err != nil {
		t.Fatalf("stat %s: %v", extraShared, err)
	}
	if info.Name() != path.Base(extraShared) {
		t.Fatalf("stat name for %s = %q, want %q", extraShared, info.Name(), path.Base(extraShared))
	}
	if counter.opens != opensBefore {
		t.Fatalf("shared blob at admitted limit triggered an extra open: %d -> %d", opensBefore, counter.opens)
	}
	extraBody, ok := source.bodies[extraShared]
	if !ok || len(extraBody.data) == 0 || &extraBody.data[0] != &first[0] {
		t.Fatalf("%s kept a separate copy of the shared blob", extraShared)
	}
}

// A non-tree parent directory (.corvint as symlink or submodule) reports that the parent is not a
// regular directory, while the plain uncommitted and non-regular file cases keep their messages.
func TestFLPV1001DeclarationParentAndLegacyMessages(t *testing.T) {
	const (
		wantParentNonDir = ".corvint is a symbolic link or submodule in the HEAD commit; flows are read from the commit, so commit it as a regular directory and retry"
		wantUncommitted  = FlowsDeclarationPath + " exists in the working tree but not in the HEAD commit; flows are read from the commit, so commit it and retry"
		wantNotRegular   = FlowsDeclarationPath + " is not a regular file in the HEAD commit; flows are read from the commit, so commit it as a regular file and retry"
	)

	assertMessage := func(t *testing.T, root, want string) {
		t.Helper()
		for _, flow := range []string{"", "checkout"} {
			_, err := ProposeLinks(t.Context(), root, flow, false)
			if err == nil || err.Error() != want {
				t.Fatalf("flow %q: got %v, want %q", flow, err, want)
			}
		}
	}

	t.Run("symlinked parent", func(t *testing.T) {
		f := linkFixture(t)
		corvintDir := filepath.Join(f.root, ".corvint")
		realDir := filepath.Join(f.root, "real-corvint")
		if err := os.Rename(corvintDir, realDir); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("real-corvint", corvintDir); err != nil {
			t.Skipf("no symlinks here: %v", err)
		}
		commitAll(t, f.root, "symlinked .corvint")
		assertMessage(t, f.root, wantParentNonDir)
	})

	t.Run("submodule parent", func(t *testing.T) {
		f := linkFixture(t)
		gitTest(t, f.root, "rm", "-rq", "--cached", ".corvint")
		gitTest(t, f.root, "update-index", "--add", "--cacheinfo", "160000,"+f.head+",.corvint")
		gitTest(t, f.root, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "commit", "-qm", "submodule .corvint")
		assertMessage(t, f.root, wantParentNonDir)
	})

	t.Run("plain uncommitted", func(t *testing.T) {
		f := linkFixture(t)
		declaration := readFile(t, f.root, FlowsDeclarationPath)
		if err := os.Remove(filepath.Join(f.root, filepath.FromSlash(FlowsDeclarationPath))); err != nil {
			t.Fatal(err)
		}
		commitAll(t, f.root, "remove declaration")
		writeRaw(t, f.root, FlowsDeclarationPath, []byte(declaration))
		assertMessage(t, f.root, wantUncommitted)
	})

	t.Run("non-regular file", func(t *testing.T) {
		f := linkFixture(t)
		declPath := filepath.Join(f.root, filepath.FromSlash(FlowsDeclarationPath))
		writeRaw(t, f.root, ".corvint/real.json", []byte(readFile(t, f.root, FlowsDeclarationPath)))
		if err := os.Remove(declPath); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("real.json", declPath); err != nil {
			t.Skipf("no symlinks here: %v", err)
		}
		commitAll(t, f.root, "symlinked declaration")
		assertMessage(t, f.root, wantNotRegular)
	})
}

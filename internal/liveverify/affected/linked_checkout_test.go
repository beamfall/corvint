// SPDX-License-Identifier: Apache-2.0
package affected

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestHiddenLinkedCheckout_AFPV0008(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	recordGit(t, root, "init", "-q")
	recordWrite(t, root, "go.mod", "module example.org/root\n")
	recordWrite(t, root, "main.go", "package main\n")
	recordWrite(t, root, ".github/helper.go", "package helper\n")
	recordGit(t, root, "add", ".")
	recordGit(t, root, "commit", "-qm", "initial")
	const lane = ".lanes/trees/one"
	recordGit(t, root, "worktree", "add", "-q", "--detach", lane, "HEAD")
	walk := func(skip bool) {
		t.Helper()
		src := DiskSourceContext(context.Background(), root)
		src.record = newRecording()
		files, bounded, err := src.FilesIncluding(func(_, name string) bool { return strings.HasSuffix(name, ".go") || name == "go.mod" }, ".")
		if err != nil || bounded || !slices.Contains(files, ".github/helper.go") || !slices.Contains(files, lane+"/go.mod") ||
			slices.Contains(files, lane+"/main.go") == skip || skip && src.record.uncacheable == "" {
			t.Fatalf("skip=%v files=%v bounded=%t err=%v cache=%s", skip, files, bounded, err, src.record.uncacheable)
		}
	}
	walk(true)
	recordWrite(t, root, lane+"/go.mod", "module example.org/other\nrequire example.org/root v1.0.0\n")
	walk(false)
	recordWrite(t, root, lane+"/go.mod", "module example.org/root\n")
	recordWrite(t, root, "go.mod", "module example.org/root\nreplace example.org/other => ./"+lane+"\n")
	walk(false)
	recordWrite(t, root, "go.mod", "module example.org/root\n")
	walk(true)
	recordWrite(t, root, "go.work", "go 1.27\nuse ./"+lane+"\n")
	walk(false)
	if err := os.Remove(filepath.Join(root, "go.work")); err != nil {
		t.Fatal(err)
	}
	blob := recordGit(t, root, "rev-parse", "HEAD:main.go")
	recordGit(t, root, "update-index", "--add", "--cacheinfo", "100644,"+blob+",.LANES/trees/one/main.go")
	walk(false)
	recordGit(t, root, "update-index", "--force-remove", ".LANES/trees/one/main.go")
	walk(true)
	recordGit(t, root, "update-index", "--add", "--cacheinfo", "100644,"+blob+","+lane+"/main.go")
	walk(false)
	recordGit(t, root, "commit", "-qm", "tracked inside checkout")
	recordGit(t, root, "rm", "-q", "--cached", lane+"/main.go")
	walk(false)
}

func TestHiddenMarkerAloneDoesNotHideSource_AFPV0008(t *testing.T) {
	root := t.TempDir()
	for _, file := range []string{".git", "go.mod", "file.go"} {
		recordWrite(t, root, ".lanes/ordinary/"+file, "")
	}
	files, bounded, err := SourceFilesIncluding(root, func(name string) bool { return name == "file.go" }, ".")
	if err != nil || bounded || !slices.Equal(files, []string{".lanes/ordinary/file.go"}) {
		t.Fatalf("%v %v %v", files, bounded, err)
	}
}

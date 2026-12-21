// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Beamfall/corvint/internal/gradlemodules"
	"github.com/Beamfall/corvint/internal/sessiontest"
)

// A unit whose file is a link out of the checkout is no file of the
// checkout, so its ID is kept and the module selection is Full.
func TestGMSV0013ObservedFileStaysInCheckout(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "OutsideTest.kt")
	root := t.TempDir()
	for _, name := range []string{outside, filepath.Join(root, "InsideTest.kt")} {
		if err := os.WriteFile(name, []byte("class T\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(root, "LinkTest.kt")); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	checkout, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = checkout.Close() }()
	input := sessiontest.Input{Selected: []string{"kotlin:InsideTest.kt", "kotlin:LinkTest.kt", "kotlin:../" + filepath.Base(filepath.Dir(outside)) + "/OutsideTest.kt"}}
	input.Declared.Gradle = &gradlemodules.Config{Languages: []string{"kotlin"}}
	want := []string{"InsideTest.kt", input.Selected[1], input.Selected[2]}
	if got := gradleObserved(input, checkout.FS()); !slices.Equal(got, want) {
		t.Fatalf("observed = %q, want %q", got, want)
	}
}

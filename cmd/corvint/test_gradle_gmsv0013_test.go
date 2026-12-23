// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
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

// GMS-V0-022: a Full selection says that the declared full command runs, and
// for which languages.
func TestGMSV0022FullNamesTheReplacingCommand(t *testing.T) {
	input := sessiontest.Input{}
	input.Declared.Gradle = &gradlemodules.Config{Languages: []string{"java", "kotlin"}}
	testGradleSelection(&input, t.TempDir(), []string{"gradle/libs.versions.toml"})
	want := "; the declared full command for java and kotlin runs instead of a module selection"
	if input.Gradle == nil || !input.Gradle.Full || !strings.HasSuffix(input.Gradle.Reason, want) {
		t.Fatalf("got %+v, want Full with a reason ending %q", input.Gradle, want)
	}
}

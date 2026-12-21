// SPDX-License-Identifier: Apache-2.0

package swift

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/execfile"
)

// SATS-V0-766: when swift on PATH is the /usr/bin shim, an in-place Xcode or
// Command Line Tools update changes neither the shim nor the xcode-select
// choice, so the identity must also change with the compiler xcrun finds.
func TestToolchainIdentityKeysTheCompilerBehindTheShim_SATSV0766(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	shim := filepath.Join(root, "bin", "swift")
	compiler := filepath.Join(root, "toolchain", "usr", "bin", "swift")
	frontend := filepath.Join(filepath.Dir(compiler), "swift-frontend")
	xcrun := filepath.Join(root, "xcrun")
	for _, directory := range []string{filepath.Dir(shim), filepath.Dir(compiler)} {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range map[string]string{
		shim:     "#!/bin/sh\nexit 1\n",
		compiler: "#!/bin/sh\nexit 1\n",
		frontend: "frontend 1",
		xcrun:    "#!/bin/sh\necho " + compiler + "\n",
	} {
		if err := execfile.WriteFile(name, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	previousShim, previousXcrun := toolchainShim, toolchainXcrun
	toolchainShim, toolchainXcrun = shim, xcrun
	t.Cleanup(func() { toolchainShim, toolchainXcrun = previousShim, previousXcrun })
	t.Setenv("PATH", filepath.Dir(shim))

	before := ToolchainIdentity()
	if !strings.Contains(before, "compiler="+compiler) || !strings.Contains(before, "compiler-file="+frontend) {
		t.Fatalf("identity does not name the compiler behind the shim:\n%s", before)
	}
	if err := execfile.WriteFile(frontend, []byte("frontend 2, updated in place"), 0o755); err != nil {
		t.Fatal(err)
	}
	if after := ToolchainIdentity(); after == before {
		t.Fatalf("identity unchanged after the compiler behind the shim was updated in place:\n%s", after)
	}

	// A swift that is not the shim is named by its own file; xcrun is not run.
	toolchainShim = filepath.Join(root, "not-the-shim")
	if identity := ToolchainIdentity(); strings.Contains(identity, "compiler=") {
		t.Fatalf("identity ran xcrun for a swift that is not the shim:\n%s", identity)
	}
}

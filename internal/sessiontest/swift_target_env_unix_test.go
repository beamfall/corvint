// SPDX-License-Identifier: Apache-2.0

//go:build darwin || linux

package sessiontest

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Beamfall/corvint/internal/execfile"
)

// STR-V0-8708: the documented `env NAME=VALUE… swift test` prefix runs the
// selected targets. Discovery probes swift through env under the assignments:
// the fake env rejects --version as BSD env does on macOS, and swift exists
// only on the declared PATH.
func TestSwiftTargetsEnvPrefixRuns_STRV08708(t *testing.T) {
	runner, m, _, dir := runnerFixture(t, "pass")
	fakeEnv := "#!/bin/sh\ncase \"$1\" in -*) echo \"env: illegal option -- ${1#-}\" >&2; exit 1;; esac\nexec /usr/bin/env \"$@\"\n"
	fakeSwift := "#!/bin/sh\n[ \"$1\" = --version ] && { [ \"$PROBE_SEEN\" = yes ] && echo 'Swift version 6.2'; exit 0; }\necho \"$PROBE_SEEN $*\" > \"$FAKE_DIR/swift-argv\"\n"
	toolchain := filepath.Join(dir, "toolchain")
	if err := os.Mkdir(toolchain, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"env": fakeEnv, "toolchain/swift": fakeSwift} {
		if err := execfile.WriteFile(filepath.Join(dir, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	runner.Declared = BuiltInDeclared()
	runner.Declared.SwiftTargets = &SwiftTargets{Argv: []string{"env", "PROBE_SEEN=yes", "PATH=" + toolchain + ":/usr/bin:/bin", "swift", "test"}}
	m.Units = []Unit{{Adapter: AdapterDeclared, Shard: 0, Slice: SliceWhole, Unit: SwiftTargetUnitPrefix + "./KitTests"}}
	digest, err := Digest(m)
	if err != nil {
		t.Fatal(err)
	}
	receipt := runner.Execute(context.Background(), m, digest, 0)
	if receipt.Result != ResultPass || len(receipt.Invocations) != 1 || receipt.Invocations[0].Version != "Swift version 6.2" ||
		receipt.Invocations[0].Runner != filepath.Join(dir, "env") {
		t.Fatalf("receipt %s incomplete %q invocations %+v", receipt.Result, receipt.Incomplete, receipt.Invocations)
	}
	argv, err := os.ReadFile(filepath.Join(dir, "swift-argv"))
	if err != nil || string(argv) != "yes test --filter ^(KitTests)\\.\n" {
		t.Fatalf("swift ran with %q (%v)", argv, err)
	}
}

// STR-V0-8708: two env-prefixed commands that start different executables,
// or the same one under a different PATH, are discovered apart.
func TestCommandNameSeparatesEnvPrefixes_STRV08708(t *testing.T) {
	names := map[string]bool{}
	for _, argv := range [][]string{
		{"env", "A=1", "swift", "test"},
		{"env", "A=1", "make", "test"},
		{"env", "PATH=/opt/swift/bin", "swift", "test"},
		{"swift", "test"},
	} {
		names[commandName(argv)] = true
	}
	if len(names) != 4 {
		t.Fatalf("command names collide: %v", names)
	}
}

func TestEnvPrefixed_STRV08708(t *testing.T) {
	for _, tc := range []struct {
		argv     []string
		name     string
		assigned int
		ok       bool
	}{
		{[]string{"env", "A=1", "B=", "swift", "test"}, "swift", 2, true},
		{[]string{"env", "swift"}, "swift", 0, true},
		{[]string{"env", "-i", "swift"}, "", 0, false},
		{[]string{"env", "A=1"}, "", 0, false},
		{[]string{"env", "=x", "swift"}, "=x", 0, true},
		{[]string{"swift", "test"}, "", 0, false},
	} {
		name, assignments, ok := envPrefixed(tc.argv)
		if name != tc.name || len(assignments) != tc.assigned || ok != tc.ok {
			t.Fatalf("envPrefixed(%q) = %q %q %v", tc.argv, name, assignments, ok)
		}
	}
}

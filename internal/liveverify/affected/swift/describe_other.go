// SPDX-License-Identifier: Apache-2.0

//go:build !darwin

package swift

// describeWritable is read only by the macOS sandbox.
var describeWritable []string

// describeUnconfined lets describe run without a sandbox; only tests set it,
// for a fake toolchain that runs no manifest.
var describeUnconfined bool

// describeSupported reports whether describe can run here: off macOS only
// in tests, so the caller writes no temporary copy it cannot describe.
func describeSupported() bool { return describeUnconfined }

// describeSandbox refuses describe off macOS: describe runs the repository's
// manifest code, and here no confinement keeps that code from the network or
// from writes outside the temporary directory, so the caller keeps the static
// scan and the package-wide fail-closed rule (SATS-V0-766).
func describeSandbox(swift string, arguments []string, _ string) (string, []string, bool) {
	if !describeUnconfined {
		return "", nil, false
	}
	return swift, arguments, true
}

// toolchainCompilerIdentity adds nothing off macOS, where swift on PATH is
// the compiler itself rather than a shim.
func toolchainCompilerIdentity(string) []string { return nil }

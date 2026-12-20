// SPDX-License-Identifier: Apache-2.0

//go:build !darwin

package swift

// describeWritable is read only by the macOS sandbox.
var describeWritable []string

// describeSandbox runs describe directly: off macOS, SwiftPM takes its home
// from HOME, which runDescribe points inside the temporary directory, and
// describe resolves no dependency, so it fetches nothing (SATS-V0-766).
func describeSandbox(swift string, arguments []string, _ string) (string, []string, bool) {
	return swift, arguments, true
}

// SPDX-License-Identifier: Apache-2.0

package corerelease

import "testing"

// TestAdmittedGoVersionIsTheStageCPin pins the release toolchain admission to exactly go1.27.5
// (stage C of decision 0602); the former go1.27.4 pin is refused.
func TestAdmittedGoVersionIsTheStageCPin(t *testing.T) {
	for version, want := range map[string]bool{
		"go1.27.5": true, "go1.27.4": false,
		"": false, "go1.27.3": false, "go1.27.6": false, "go1.27.5 ": false, "devel go1.28": false,
	} {
		if got := admittedGoVersion(version); got != want {
			t.Errorf("admittedGoVersion(%q) = %v, want %v", version, got, want)
		}
	}
}
